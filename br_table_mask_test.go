package wazy

import (
	"context"
	_ "embed"
	"testing"

	"github.com/samyfodil/wazy/internal/platform"
	"github.com/samyfodil/wazy/internal/testing/require"
)

//go:embed testdata/br_table_mask.wasm
var brTableMaskWasm []byte

// TestBrTableMask checks the amd64 lowering's shortcuts for a value that is an
// AND with a small constant (a br_table without its index clamp, an i32
// narrowing without its move) and for the narrowing of a 64-bit add (a 32-bit
// LEA) against the interpreter, including the cases where the constant is one
// too large or too wide for the shortcut.
func TestBrTableMask(t *testing.T) {
	if !platform.CompilerSupported() {
		t.Skip()
	}
	ctx := context.Background()
	comp := NewRuntimeWithConfig(ctx, NewRuntimeConfigCompiler())
	defer comp.Close(ctx)
	interp := NewRuntimeWithConfig(ctx, NewRuntimeConfigInterpreter())
	defer interp.Close(ctx)
	cm, err := comp.Instantiate(ctx, brTableMaskWasm)
	require.NoError(t, err)
	im, err := interp.Instantiate(ctx, brTableMaskWasm)
	require.NoError(t, err)

	xs := []uint64{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 15, 16, 0x7fffffff, 0x80000000, 0xfffffff8, 0xffffffff,
		1 << 32, 1<<32 | 7, 0xffffffff_ffffffff, 0x12345678_9abcdef0, 0xfffffff0_00000008}
	for _, fn := range []string{"mask7", "mask8", "wrapmask3", "wrapand", "wrapandbig", "wrapaddk", "wrapaddwide"} {
		for _, x := range xs {
			arg := x
			if fn == "mask7" || fn == "mask8" {
				arg = uint64(uint32(x))
			}
			want, err := im.ExportedFunction(fn).Call(ctx, arg)
			require.NoError(t, err)
			got, err := cm.ExportedFunction(fn).Call(ctx, arg)
			require.NoError(t, err)
			require.Equal(t, want, got, "%s(%#x)", fn, arg)
		}
	}
	for _, x := range xs {
		for _, y := range xs {
			want, err := im.ExportedFunction("wrapadd").Call(ctx, x, y)
			require.NoError(t, err)
			got, err := cm.ExportedFunction("wrapadd").Call(ctx, x, y)
			require.NoError(t, err)
			require.Equal(t, want, got, "wrapadd(%#x, %#x)", x, y)
		}
	}
}
