package native_test

import (
	"context"
	"os"
	"testing"
	"unsafe"

	"github.com/samyfodil/wazy"
	"github.com/samyfodil/wazy/api"
	"github.com/samyfodil/wazy/internal/engine/native"
	"github.com/samyfodil/wazy/internal/engine/native/nativeapi"
	"github.com/samyfodil/wazy/internal/platform"
	"github.com/samyfodil/wazy/internal/testing/require"
)

// TestMemoryBaseHintSlot follows the slot of the execution context that functions compiled under
// api.WithMemoryBaseHint take the base of their memory from. It starts as a value no memory access can be
// made from (see nativeapi.MemoryBaseHintNone). The first such function that runs finds it different from
// its own base and leaves that there. Functions compiled without the hint, and all functions when the
// memories are not in guard reservations, leave the slot alone.
func TestMemoryBaseHintSlot(t *testing.T) {
	if !platform.CompilerSupported() {
		t.Skip()
	}
	kernelWasm, err := os.ReadFile("../../../testdata/tail_chain_kernel.wasm")
	require.NoError(t, err)
	blockWasm, err := os.ReadFile("../../../testdata/tail_chain_block.wasm")
	require.NoError(t, err)
	ctx := context.Background()
	for _, tc := range []struct {
		name               string
		guard, hint, wants bool
		// workers is how many goroutines compile the module: more than one take another way through
		// the engine.
		workers int
	}{
		{name: "guard pages and the hint", guard: true, hint: true, wants: true},
		{name: "guard pages and the hint, two compilation workers", guard: true, hint: true, wants: true, workers: 2},
		{name: "guard pages, no hint", guard: true},
		{name: "the hint, no guard pages", hint: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.guard && !platform.GuardPagesSupported() {
				t.Skip()
			}
			r := wazy.NewRuntimeWithConfig(ctx, wazy.NewRuntimeConfigCompiler().WithMemoryGuardPages(tc.guard).
				WithCoreFeatures(api.CoreFeaturesV2|api.CoreFeatureTailCall))
			defer r.Close(ctx)
			kernel, err := r.InstantiateWithConfig(ctx, kernelWasm, wazy.NewModuleConfig().WithName("env"))
			require.NoError(t, err)
			bctx := ctx
			if tc.hint {
				bctx = api.WithMemoryBaseHint(ctx)
			}
			if tc.workers > 0 {
				bctx = api.WithCompilationWorkers(bctx, tc.workers)
			}
			blockC, err := r.CompileModule(bctx, blockWasm)
			require.NoError(t, err)
			_, err = r.InstantiateModule(ctx, blockC, wazy.NewModuleConfig().WithName("block"))
			require.NoError(t, err)

			run := kernel.ExportedFunction("run")
			require.Equal(t, nativeapi.MemoryBaseHintNone, native.MemoryBaseHintForTest(run))
			// The owner's own step only (slot 0): its memory is not an imported one.
			_, err = run.Call(ctx, 16, 5, 1, 0)
			require.NoError(t, err)
			require.Equal(t, nativeapi.MemoryBaseHintNone, native.MemoryBaseHintForTest(run))
			// Steps of the module that imports the memory (slot 1).
			_, err = run.Call(ctx, 16, 5, 1, 0x9249249249249249)
			require.NoError(t, err)
			buf, ok := kernel.Memory().Read(0, 8)
			require.True(t, ok)
			base := uint64(uintptr(unsafe.Pointer(unsafe.SliceData(buf))))
			if tc.wants {
				require.Equal(t, base, native.MemoryBaseHintForTest(run))
			} else {
				require.Equal(t, nativeapi.MemoryBaseHintNone, native.MemoryBaseHintForTest(run))
			}
		})
	}
}

// TestMemoryBaseHintNone checks what makes nativeapi.MemoryBaseHintNone safe to find in the slot: a
// function that runs ahead of its comparison with it reaches no address a processor can map, whatever
// 32-bit index and offset the access adds.
func TestMemoryBaseHintNone(t *testing.T) {
	for _, reach := range []uint64{0, 1 << 32, 2<<32 + 1<<16} {
		top := (nativeapi.MemoryBaseHintNone + reach) >> 47
		// Bits 63 to 47 of an address that can be mapped are all equal (and bits 63 to 56 with
		// five-level paging, which this covers).
		require.True(t, top != 0 && top != 1<<17-1)
		require.True(t, (nativeapi.MemoryBaseHintNone+reach)>>56 != 0 && (nativeapi.MemoryBaseHintNone+reach)>>56 != 0xff)
	}
}
