package wazy

import (
	"context"
	_ "embed"
	"fmt"
	"strings"
	"testing"

	"github.com/samyfodil/wazy/api"
	"github.com/samyfodil/wazy/internal/platform"
	"github.com/samyfodil/wazy/internal/testing/require"
)

var (
	//go:embed testdata/tail_chain_kernel.wasm
	tailChainKernelWasm []byte
	//go:embed testdata/tail_chain_block.wasm
	tailChainBlockWasm []byte
	//go:embed testdata/tail_chain_mid.wasm
	tailChainMidWasm []byte
)

// tailChain instantiates the owner of the memory and the table (testdata/tail_chain_kernel.wat) and the
// steps that import both (testdata/tail_chain_block.wat), from the owner itself or, with viaMid, from
// a module that hands them on, and returns the owner.
func tailChain(t *testing.T, ctx context.Context, r Runtime, viaMid bool) api.Module {
	kernelName := "env"
	if viaMid {
		kernelName = "kernel"
	}
	kernel, err := r.InstantiateWithConfig(ctx, tailChainKernelWasm, NewModuleConfig().WithName(kernelName))
	require.NoError(t, err)
	if viaMid {
		_, err = r.InstantiateWithConfig(ctx, tailChainMidWasm, NewModuleConfig().WithName("env"))
		require.NoError(t, err)
	}
	_, err = r.InstantiateWithConfig(ctx, tailChainBlockWasm, NewModuleConfig().WithName("block"))
	require.NoError(t, err)
	return kernel
}

// TestTailChain runs chains of functions that work on an imported memory and leave by a tail call
// through an imported table, as an emulator's translated blocks do, under the compiler, with and
// without guard pages, and under the interpreter. Every call must return or trap the same way and
// leave the same memory. The chains start at every distance from the end of the stack, grow the
// memory under way, read past its end, pass arguments on the stack, and run for long.
func TestTailChain(t *testing.T) {
	if !platform.CompilerSupported() {
		t.Skip()
	}
	ctx := context.Background()
	features := api.CoreFeaturesV2 | api.CoreFeatureTailCall
	type variant struct {
		name   string
		cfg    RuntimeConfig
		viaMid bool
	}
	variants := []variant{
		{"compiler", NewRuntimeConfigCompiler(), false},
		{"compiler, memory handed on", NewRuntimeConfigCompiler(), true},
	}
	if platform.GuardPagesSupported() {
		variants = append(variants,
			variant{"compiler with guard pages", NewRuntimeConfigCompiler().WithMemoryGuardPages(true), false},
			variant{"compiler with guard pages, memory handed on", NewRuntimeConfigCompiler().WithMemoryGuardPages(true), true})
	}

	calls := tailChainCalls()

	for _, v := range variants {
		t.Run(v.name, func(t *testing.T) {
			comp := NewRuntimeWithConfig(ctx, v.cfg.WithCoreFeatures(features))
			defer comp.Close(ctx)
			interp := NewRuntimeWithConfig(ctx, NewRuntimeConfigInterpreter().WithCoreFeatures(features))
			defer interp.Close(ctx)
			cm, im := tailChain(t, ctx, comp, v.viaMid), tailChain(t, ctx, interp, v.viaMid)
			sameTailChainCalls(t, ctx, calls, cm, im, cm.Memory(), im.Memory())
			require.Equal(t, uint32(4), cm.Memory().Size()/65536)
		})
	}
}

// tailChainCall is one call of an export of testdata/tail_chain_kernel.wat.
type tailChainCall struct {
	fn   string
	args []uint64
	// self is how often the step with its arguments on the stack calls itself.
	self uint64
}

// tailChainCalls returns the calls TestTailChain makes.
func tailChainCalls() []tailChainCall {
	type call = tailChainCall
	var calls []call
	seed := uint64(0x9e3779b97f4a7c15)
	next := func() uint64 {
		seed ^= seed << 13
		seed ^= seed >> 7
		seed ^= seed << 17
		return seed
	}
	for _, st := range []uint64{0, 8, 64, 1000, 65528} {
		for _, n := range []uint64{0, 1, 2, 3, 7, 20, 150} {
			for slot := uint64(0); slot < 8; slot++ {
				calls = append(calls, call{"run", []uint64{st, n, next(), next()&^7 | slot}, next() & 3})
			}
		}
	}
	for depth := uint64(0); depth <= 400; depth++ {
		calls = append(calls, call{"deep", []uint64{8 * (depth & 7), 6, next(), next(), depth}, depth & 1})
	}
	// The interpreter gives up at 2000 frames.
	for _, depth := range []uint64{1000, 1900} {
		calls = append(calls, call{"deep", []uint64{16, 9, next(), next(), depth}, 2})
	}
	calls = append(calls,
		call{"run", []uint64{16, 300000, 1, 0}, 0},                     // the owner's step only
		call{"run", []uint64{16, 300000, 2, 0x9249249249249249}, 0},    // steps without a call that returns
		call{"run", []uint64{24, 100000, 3, 0xb6db6db6db6db6db}, 1},    // the loop and the step with stack arguments among them
		call{"run", []uint64{48, 3, 5, 3 | 3<<3 | 3<<6 | 3<<9}, 30000}, // the step with stack arguments, calling itself 30000 times
		call{"deep", []uint64{48, 2, 5, 3 | 3<<3 | 3<<6, 1500}, 30000},
	)
	return calls
}

// sameTailChainCalls makes each of calls on the compiler's owner cm and the interpreter's im: each must
// return or trap the same way on both and leave the same memories. mems are the memories the calls work
// on, the compiler's and the interpreter's in turn; each gets the call's self count first.
func sameTailChainCalls(t *testing.T, ctx context.Context, calls []tailChainCall, cm, im api.Module, mems ...api.Memory) {
	for i, c := range calls {
		what := fmt.Sprintf("call %d: %s(%#x), self %d", i, c.fn, c.args, c.self)
		for _, mem := range mems {
			require.True(t, mem.WriteUint64Le(32, c.self), what)
		}
		want, werr := im.ExportedFunction(c.fn).Call(ctx, c.args...)
		got, gerr := cm.ExportedFunction(c.fn).Call(ctx, c.args...)
		if werr != nil || gerr != nil {
			if werr == nil || gerr == nil {
				t.Fatalf("%s: interpreter error %v, compiler error %v", what, werr, gerr)
			}
			const oob = "out of bounds memory access"
			if strings.Contains(werr.Error(), oob) != strings.Contains(gerr.Error(), oob) {
				t.Fatalf("%s: interpreter error %v, compiler error %v", what, werr, gerr)
			}
		} else {
			require.Equal(t, want, got, what)
		}
		for k := 0; k < len(mems); k += 2 {
			if !sameMemory(mems[k], mems[k+1]) {
				t.Fatalf("%s: memories %d differ", what, k/2)
			}
		}
	}
}
