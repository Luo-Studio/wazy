package wazy

import (
	"bytes"
	"context"
	_ "embed"
	"fmt"
	"testing"

	"github.com/samyfodil/wazy/api"
	"github.com/samyfodil/wazy/internal/platform"
	"github.com/samyfodil/wazy/internal/testing/require"
)

var (
	//go:embed testdata/hop_kernel.wasm
	hopKernelWasm []byte
	//go:embed testdata/hop_block.wasm
	hopBlockWasm []byte
)

// hopBlock returns testdata/hop_block.wasm with slot for its global, so that every slot's module is
// compiled apart, as every translated block of an emulator is.
func hopBlock(tb testing.TB, slot int) []byte {
	// i64.const 0x12345678, and slot in as many bytes.
	was := []byte{0x42, 0xf8, 0xac, 0xd1, 0x91, 0x01}
	at := bytes.Index(hopBlockWasm, was)
	if at < 0 || bytes.Count(hopBlockWasm, was) != 1 || slot >= 1<<14 {
		tb.Fatal("hop_block.wasm: no place for the slot")
	}
	b := bytes.Clone(hopBlockWasm)
	copy(b[at+1:], []byte{byte(slot)&0x7f | 0x80, byte(slot>>7)&0x7f | 0x80, 0x80, 0x80, 0x00})
	return b
}

// hopChain is the owner of testdata/hop_kernel.wat with a module of testdata/hop_block.wat in each of
// the slots first to first+n-1 of its table.
type hopChain struct {
	kernel   api.Module
	first, n int
}

const (
	hopWork = 4096 // where in the memory the hops work
	hopKept = 256  // where the words are that the owner keeps over the chain
)

func newHopChain(tb testing.TB, ctx context.Context, r Runtime, first, n int, hint bool) *hopChain {
	kernel, err := r.InstantiateWithConfig(ctx, hopKernelWasm, NewModuleConfig().WithName("env"))
	require.NoError(tb, err)
	table := kernel.ExportedTable("table")
	cctx := ctx
	if hint {
		cctx = api.WithMemoryBaseHint(ctx)
	}
	for slot := first; slot < first+n; slot++ {
		c, err := r.CompileModule(cctx, hopBlock(tb, slot))
		require.NoError(tb, err)
		m, err := r.InstantiateModule(ctx, c, NewModuleConfig().WithName(""))
		require.NoError(tb, err)
		require.True(tb, table.SetFunction(uint32(slot), m.ExportedFunction("f")))
	}
	return &hopChain{kernel: kernel, first: first, n: n}
}

// run makes hops+1 hops from the slot start, to the next slot each time or to one the seed picks,
// and returns what the owner returns and what it must have returned.
func (h *hopChain) run(tb testing.TB, ctx context.Context, start int, hops, acc, seed uint64, random bool) (got, want uint64) {
	mem := h.kernel.Memory()
	mode := uint64(0)
	if random {
		mode = 1
	}
	kept := [4]uint64{seed ^ 0x1111, acc + 0x2222, seed>>7 | 1, ^acc}
	for i, v := range kept {
		require.True(tb, mem.WriteUint64Le(uint32(hopKept+8*i), v))
	}
	mask, first := uint64(h.n-1), uint64(h.first)
	counter, _ := mem.ReadUint64Le(hopWork)
	for i, v := range []uint64{mode, mask, first} {
		require.True(tb, mem.WriteUint64Le(uint32(hopWork+8+8*i), v))
	}
	res, err := h.kernel.ExportedFunction("run").Call(ctx, hopWork, hops, acc, seed, uint64(start))
	require.NoError(tb, err)

	slot := uint64(start)
	for left := hops; ; left-- {
		acc = acc*31 + slot
		if left == 0 {
			break
		}
		seed = seed*6364136223846793005 + 1442695040888963407
		next := slot - first + 1
		if random {
			next = seed >> 33
		}
		slot = next&mask + first
	}
	after, _ := mem.ReadUint64Le(hopWork)
	require.Equal(tb, counter+hops+1, after)
	return res[0], acc + kept[0] + 3*kept[1] + 5*kept[2] + 7*kept[3]
}

// TestHopChain runs chains over many modules of one function each, which leave by a tail call
// through the table of the module that started the chain by a call, as an emulator's translated
// blocks do. The chain must make every hop, in the order asked for, and the module that started it
// must find the values it kept in registers over the call as it left them.
func TestHopChain(t *testing.T) {
	if !platform.CompilerSupported() {
		t.Skip()
	}
	ctx := context.Background()
	features := api.CoreFeaturesV2 | api.CoreFeatureTailCall
	for _, tc := range []struct {
		name        string
		guard, hint bool
	}{
		{name: "compiler"},
		{name: "compiler with guard pages", guard: true},
		{name: "compiler with guard pages and the memory base hint", guard: true, hint: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.guard && !platform.GuardPagesSupported() {
				t.Skip()
			}
			r := NewRuntimeWithConfig(ctx, NewRuntimeConfigCompiler().WithMemoryGuardPages(tc.guard).WithCoreFeatures(features))
			defer r.Close(ctx)
			const first, n = 5, 64
			h := newHopChain(t, ctx, r, first, n, tc.hint)
			seed := uint64(0x9e3779b97f4a7c15)
			for _, hops := range []uint64{0, 1, 2, 63, 64, 65, 1000, 200000} {
				for _, random := range []bool{false, true} {
					for _, start := range []int{first, first + 1, first + n - 1} {
						seed = seed*0x2545f4914f6cdd1d + 1
						got, want := h.run(t, ctx, start, hops, seed>>3, seed, random)
						require.Equal(t, want, got, fmt.Sprintf("%d hops from slot %d, random %v", hops, start, random))
					}
				}
			}
		})
	}
}

// BenchmarkHopChain measures a hop between modules of one function each, of which there are as many
// as an emulator keeps translated blocks: to the next slot each time, which a processor learns, and
// to a slot the seed picks, which it cannot.
func BenchmarkHopChain(b *testing.B) {
	if !platform.CompilerSupported() || !platform.GuardPagesSupported() {
		b.Skip()
	}
	ctx := context.Background()
	const first = 8
	for _, n := range []int{16, 128, 1024} {
		r := NewRuntimeWithConfig(ctx, NewRuntimeConfigCompiler().WithMemoryGuardPages(true).
			WithCoreFeatures(api.CoreFeaturesV2|api.CoreFeatureTailCall))
		defer r.Close(ctx)
		h := newHopChain(b, ctx, r, first, n, true)
		for _, random := range []bool{false, true} {
			name := fmt.Sprintf("%d modules, next slot", n)
			if random {
				name = fmt.Sprintf("%d modules, random slot", n)
			}
			b.Run(name, func(b *testing.B) {
				const hops = 1 << 20
				for i := 0; i < b.N; i++ {
					got, want := h.run(b, ctx, first, hops, uint64(i), 0x9e3779b97f4a7c15, random)
					if got != want {
						b.Fatalf("got %#x, want %#x", got, want)
					}
				}
				b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N)/hops, "ns/hop")
			})
		}
	}
}

// PackedCodeSegments counts the code of small compiled modules where code is packed.
func TestPackedCodeSegments(t *testing.T) {
	if !platform.CompilerSupported() {
		t.Skip()
	}
	ctx := context.Background()
	r := NewRuntimeWithConfig(ctx, NewRuntimeConfigCompiler().WithCoreFeatures(api.CoreFeaturesV2|api.CoreFeatureTailCall))
	defer r.Close(ctx)
	_, err := r.CompileModule(ctx, hopBlock(t, 1))
	require.NoError(t, err)
	segments, regions := PackedCodeSegments()
	if !platform.PacksCodeSegment(len(hopBlockWasm)) {
		// Not here, or not after the first region could not be mapped.
		require.Equal(t, 0, regions)
		require.Equal(t, 0, segments)
		return
	}
	require.True(t, regions >= 1, "%d regions", regions)
	// The module's code and its entry preambles, at least.
	require.True(t, segments >= 2, "%d segments", segments)
}
