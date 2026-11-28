package wazy

import (
	"context"
	"testing"

	"github.com/samyfodil/wazy/api"
	"github.com/samyfodil/wazy/internal/platform"
	"github.com/samyfodil/wazy/internal/testing/require"
)

// hintedMachine instantiates an owner of a memory and a table (testdata/tail_chain_kernel.wat, compiled
// as kernelC) under name, and the steps that import both from it (testdata/tail_chain_block.wat, compiled
// as blockC), and returns the owner.
func hintedMachine(t *testing.T, ctx context.Context, r Runtime, kernelC, blockC CompiledModule, name string) api.Module {
	kernel, err := r.InstantiateModule(ctx, kernelC, NewModuleConfig().WithName(name))
	require.NoError(t, err)
	ictx := api.WithImportResolver(ctx, func(string) api.Module { return kernel })
	_, err = r.InstantiateModule(ictx, blockC, NewModuleConfig().WithName(""))
	require.NoError(t, err)
	return kernel
}

// TestMemoryBaseHint runs the chains of TestTailChain with the steps compiled under
// api.WithMemoryBaseHint, which changes where a step takes the base of its memory from and nothing else:
// every call must return or trap as under the interpreter and leave the same memory.
//
// With two machines, one compiled module serves the steps of both, each machine with a memory and a table
// of its own, and a slot of each machine's table holds a step of the other: a chain then goes from one
// machine's steps to the other's and back within one call, so a step often finds the other memory's base
// where the last step left its own. Each step must still work on its own memory.
func TestMemoryBaseHint(t *testing.T) {
	if !platform.CompilerSupported() {
		t.Skip()
	}
	ctx := context.Background()
	features := api.CoreFeaturesV2 | api.CoreFeatureTailCall
	calls := tailChainCalls()
	for _, tc := range []struct {
		name string
		// guard is whether the memories are in guard reservations: the hint does something only then.
		// owner is whether the owner, whose memory is its own, is compiled under the hint too.
		guard, owner bool
		machines     int
	}{
		{name: "guard pages", guard: true, machines: 1},
		{name: "guard pages, the owner compiled the same way", guard: true, owner: true, machines: 1},
		{name: "guard pages, two machines", guard: true, machines: 2},
		{name: "guard pages, two machines, the owner compiled the same way", guard: true, owner: true, machines: 2},
		{name: "no guard pages", machines: 1},
		{name: "no guard pages, two machines", machines: 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.guard && !platform.GuardPagesSupported() {
				t.Skip()
			}
			comp := NewRuntimeWithConfig(ctx, NewRuntimeConfigCompiler().WithMemoryGuardPages(tc.guard).WithCoreFeatures(features))
			defer comp.Close(ctx)
			interp := NewRuntimeWithConfig(ctx, NewRuntimeConfigInterpreter().WithCoreFeatures(features))
			defer interp.Close(ctx)

			// machines returns the owners of a runtime's machines, their tables cross-wired.
			machines := func(r Runtime, hint bool) []api.Module {
				kctx, bctx := ctx, ctx
				if hint {
					bctx = api.WithMemoryBaseHint(ctx)
					if tc.owner {
						kctx = bctx
					}
				}
				kernelC, err := r.CompileModule(kctx, tailChainKernelWasm)
				require.NoError(t, err)
				blockC, err := r.CompileModule(bctx, tailChainBlockWasm)
				require.NoError(t, err)
				var ms []api.Module
				for i := 0; i < tc.machines; i++ {
					ms = append(ms, hintedMachine(t, ctx, r, kernelC, blockC, []string{"one", "two"}[i]))
				}
				if tc.machines == 2 {
					// Slot 1 of the first machine: the second machine's step that only works on memory.
					// Slot 5 of the second: the first machine's step with the loop.
					t1, t2 := ms[0].ExportedTable("table"), ms[1].ExportedTable("table")
					plain2, loop1 := t2.Function(1), t1.Function(5)
					require.True(t, t1.SetFunction(1, plain2))
					require.True(t, t2.SetFunction(5, loop1))
				}
				return ms
			}
			cms, ims := machines(comp, true), machines(interp, false)
			var mems []api.Memory
			for i := range cms {
				mems = append(mems, cms[i].Memory(), ims[i].Memory())
			}
			sameTailChainCalls(t, ctx, calls, cms[0], ims[0], mems...)
			if tc.machines == 2 {
				// Chains that start in the second machine, on what the first ones left.
				sameTailChainCalls(t, ctx, calls[:400], cms[1], ims[1], mems...)
				sameTailChainCalls(t, ctx, calls[:100], cms[0], ims[0], mems...)
			}
		})
	}
}

// TestMemoryBaseHint_compiledApart checks that a module compiled under api.WithMemoryBaseHint is not the
// one the runtime compiled without it, or the reverse: the two have different code, so neither the
// runtime's own copy nor a compilation cache may hand out one for the other.
func TestMemoryBaseHint_compiledApart(t *testing.T) {
	ctx := context.Background()
	r := NewRuntimeWithConfig(ctx, NewRuntimeConfigCompiler().WithCoreFeatures(api.CoreFeaturesV2|api.CoreFeatureTailCall))
	defer r.Close(ctx)
	plain, err := r.CompileModule(ctx, tailChainBlockWasm)
	require.NoError(t, err)
	hinted, err := r.CompileModule(api.WithMemoryBaseHint(ctx), tailChainBlockWasm)
	require.NoError(t, err)
	again, err := r.CompileModule(api.WithMemoryBaseHint(ctx), tailChainBlockWasm)
	require.NoError(t, err)
	p, h, a := plain.(*compiledModule).module, hinted.(*compiledModule).module, again.(*compiledModule).module
	require.False(t, p.MemoryBaseHint)
	require.True(t, h.MemoryBaseHint)
	require.NotEqual(t, p.ID, h.ID)
	require.Equal(t, h.ID, a.ID)
}
