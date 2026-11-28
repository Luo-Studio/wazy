package wazy

import (
	"context"
	_ "embed"
	"fmt"
	"testing"

	"github.com/samyfodil/wazy/internal/platform"
	"github.com/samyfodil/wazy/internal/testing/require"
)

//go:embed testdata/fold_const.wasm
var foldConstWasm []byte

// TestFoldConst runs every function of testdata/fold_const.wat (comparisons, extensions, selects and
// conditional branches whose operands are constants) under the compiler, with and without guard pages,
// and under the interpreter: each call must return the same and leave the same memory.
func TestFoldConst(t *testing.T) {
	if !platform.CompilerSupported() {
		t.Skip()
	}
	ctx := context.Background()
	fns := []string{
		"i32_eq", "i32_ne", "i32_lt_s", "i32_lt_u", "i32_gt_s", "i32_gt_u", "i32_le_s", "i32_le_u", "i32_ge_s",
		"i32_ge_u", "i32_eqz", "i64_eq", "i64_ne", "i64_lt_s", "i64_lt_u", "i64_gt_s", "i64_gt_u", "i64_le_s",
		"i64_le_u", "i64_ge_s", "i64_ge_u", "i64_eqz", "extends", "selects", "br_if_never", "br_if_always",
		"br_if_folded", "br_if_stores", "br_if_loop", "br_if_in_if", "br_if_return",
	}
	type variant struct {
		name string
		cfg  RuntimeConfig
	}
	variants := []variant{{"compiler", NewRuntimeConfigCompiler()}}
	if platform.GuardPagesSupported() {
		variants = append(variants, variant{"compiler with guard pages", NewRuntimeConfigCompiler().WithMemoryGuardPages(true)})
	}
	for _, v := range variants {
		t.Run(v.name, func(t *testing.T) {
			comp := NewRuntimeWithConfig(ctx, v.cfg)
			defer comp.Close(ctx)
			interp := NewRuntimeWithConfig(ctx, NewRuntimeConfigInterpreter())
			defer interp.Close(ctx)
			cm, err := comp.InstantiateWithConfig(ctx, foldConstWasm, NewModuleConfig().WithName(""))
			require.NoError(t, err)
			im, err := interp.InstantiateWithConfig(ctx, foldConstWasm, NewModuleConfig().WithName(""))
			require.NoError(t, err)
			require.Equal(t, len(fns), len(cm.ExportedFunctionDefinitions()))
			for _, fn := range fns {
				for n := uint64(0); n < 40; n++ {
					x := 0x0123456789abcdef * n
					y := uint64(uint32(n * 0x9e3779b9))
					if n < 8 {
						y = n
					}
					what := fmt.Sprintf("%s(%#x, %#x)", fn, x, y)
					want, err := im.ExportedFunction(fn).Call(ctx, x, y)
					require.NoError(t, err, what)
					got, err := cm.ExportedFunction(fn).Call(ctx, x, y)
					require.NoError(t, err, what)
					require.Equal(t, want, got, what)
					if !sameMemory(im.Memory(), cm.Memory()) {
						t.Fatalf("%s: memories differ", what)
					}
				}
			}
		})
	}
}
