package adhoc

import (
	"context"
	_ "embed"
	"fmt"
	"math/bits"
	"regexp"
	"testing"

	"github.com/samyfodil/wazy"
	"github.com/samyfodil/wazy/api"
	"github.com/samyfodil/wazy/internal/engine/native/backend"
	"github.com/samyfodil/wazy/internal/engine/native/backend/isa/arm64"
	"github.com/samyfodil/wazy/internal/engine/native/frontend"
	"github.com/samyfodil/wazy/internal/engine/native/nativeapi"
	"github.com/samyfodil/wazy/internal/engine/native/ssa"
	"github.com/samyfodil/wazy/internal/testing/require"
	"github.com/samyfodil/wazy/internal/wasm"
	"github.com/samyfodil/wazy/internal/wasm/binary"
)

// tailCallIndirectRegWasm is testdata/tail_call_indirect_reg.wat: three
// functions whose indirect tail call has 8, 10 and 12 other values in registers.
//
//go:embed testdata/tail_call_indirect_reg.wasm
var tailCallIndirectRegWasm []byte

const tailCallFeatures = api.CoreFeaturesV2 | api.CoreFeatureTailCall

// TestTailCallIndirectCalleeAddress runs indirect tail calls from functions that
// keep many values in registers.
//
// On arm64 the compiler kept the callee's address in whatever register the
// allocator chose. The epilogue comes between the load of the address and the
// jump, and it reloads the callee-saved registers and the link register, so an
// address in one of those was replaced by the caller's value and the jump went
// there (a crash, about one function in a thousand in real code).
func TestTailCallIndirectCalleeAddress(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name string
		cfg  wazy.RuntimeConfig
	}{
		{"default", wazy.NewRuntimeConfig()},
		{"interpreter", wazy.NewRuntimeConfigInterpreter()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := wazy.NewRuntimeWithConfig(ctx, tc.cfg.WithCoreFeatures(tailCallFeatures))
			defer r.Close(ctx)

			mod, err := r.Instantiate(ctx, tailCallIndirectRegWasm)
			require.NoError(t, err)

			for _, n := range []int{8, 10, 12} {
				run := mod.ExportedFunction(fmt.Sprintf("run%d", n))
				require.NotNil(t, run)
				for _, in := range [][4]uint64{
					{0, 0, 0, 0},
					{1, 2, 3, 0},
					{2, 3, 5, 4},
					{7, 11, 13, 9},
					{0xfedcba9876543210, 0x0123456789abcdef, 1 << 63, 3},
				} {
					res, err := run.Call(ctx, in[0], in[1], in[2], in[3])
					require.NoError(t, err)
					require.Equal(t, tailCallIndirectRegWant(n, in), res[0], "run%d%v", n, in)
				}
			}
		})
	}
}

// tailCallIndirectRegWant is what run<n> of testdata/tail_call_indirect_reg.wat
// returns.
func tailCallIndirectRegWant(n int, p [4]uint64) uint64 {
	var acc uint64
	for round := uint64(0); round <= p[3]; round++ {
		for k := 0; k < n; k++ {
			acc = bits.RotateLeft64(acc, 7) + p[k%4]*uint64(2*k+3) + p[(k+1)%4]
		}
	}
	var leaf uint64
	if p[0]&1 == 0 {
		leaf = acc + 3*p[1] + 5*p[2] + 7*p[3]
	} else {
		leaf = acc + 11*p[1] - (13*p[2] + 17*p[3])
	}
	return leaf + 2*p[0] + 2*p[1] + p[2] + p[3] + 84
}

// TestTailCallIndirectCalleeAddress_arm64 compiles the same functions for arm64,
// on any host, and checks which register each tail jump goes through: it must
// not be one the epilogue before the jump writes.
func TestTailCallIndirectCalleeAddress_arm64(t *testing.T) {
	m, err := binary.DecodeModule(tailCallIndirectRegWasm, tailCallFeatures, wasm.MemoryLimitPages, false, 0, false, false)
	require.NoError(t, err)
	require.NoError(t, m.Validate(tailCallFeatures))

	// The epilogue reloads the callee-saved registers the function used
	// (x19..x26; x28 belongs to Go) and x30, and builds large stack offsets in
	// x27. x21 holds the address preemption checks read.
	unsafe := map[string]bool{"x30": true}
	for r := 19; r <= 28; r++ {
		unsafe[fmt.Sprintf("x%d", r)] = true
	}
	// An indirect tail jump prints as "b x<n>"; a branch to a label or to a
	// function prints something else after the "b".
	tailJump := regexp.MustCompile(`(?m)^\tb (x[0-9]+)$`)

	var jumps int
	for i := range m.CodeSection {
		ssab := ssa.NewBuilder()
		offset := nativeapi.NewModuleContextOffsetData(m, false)
		fc := frontend.NewFrontendCompiler(m, ssab, &offset, false, false)
		be := backend.NewCompiler(context.Background(), arm64.NewBackend(), ssab)

		typeIndex := m.FunctionSection[i]
		code := &m.CodeSection[i]
		fc.Init(wasm.Index(i), typeIndex, &m.TypeSection[typeIndex], code.LocalTypes, code.Body, false, 0)
		be.Init()
		fc.LowerToSSA()
		ssab.RunPasses()
		be.Lower()
		be.RegAlloc()
		require.NoError(t, be.Finalize(context.Background()))

		for _, j := range tailJump.FindAllStringSubmatch(be.Format(), -1) {
			jumps++
			if unsafe[j[1]] {
				t.Errorf("function %d: the tail jump goes through %s, which the epilogue before it writes", i, j[1])
			}
		}
	}
	// One per $busyN: fewer means the functions no longer compile to tail jumps
	// and this test checks nothing.
	require.Equal(t, 3, jumps)
}
