package wazy

import (
	"context"
	_ "embed"
	"fmt"
	"math"
	"testing"

	"github.com/samyfodil/wazy/api"
	"github.com/samyfodil/wazy/internal/platform"
	"github.com/samyfodil/wazy/internal/testing/require"
)

//go:embed testdata/tail_call_r11.wasm
var tailCallR11Wasm []byte

// TestTailCallLastArgumentRegister calls the functions of testdata/tail_call_r11.wat under the compiler
// and the interpreter: tail calls through a table whose callee takes its arguments in every integer
// argument register there is, in fewer, and in more. The callee must get each argument as it was
// passed.
func TestTailCallLastArgumentRegister(t *testing.T) {
	if !platform.CompilerSupported() {
		t.Skip()
	}
	ctx := context.Background()
	features := api.CoreFeaturesV2 | api.CoreFeatureTailCall
	comp := NewRuntimeWithConfig(ctx, NewRuntimeConfigCompiler().WithCoreFeatures(features))
	defer comp.Close(ctx)
	interp := NewRuntimeWithConfig(ctx, NewRuntimeConfigInterpreter().WithCoreFeatures(features))
	defer interp.Close(ctx)
	cm, err := comp.Instantiate(ctx, tailCallR11Wasm)
	require.NoError(t, err)
	im, err := interp.Instantiate(ctx, tailCallR11Wasm)
	require.NoError(t, err)
	f := func(x float64) uint64 { return math.Float64bits(x) }
	for _, tc := range []struct {
		fn   string
		args []uint64
	}{
		{"tail6", []uint64{1, 2, 3, 4, 5, 6}},
		{"tail7", []uint64{1, 2, 3, 4, 5, 6, 7}},
		{"tail7", []uint64{0x1111, 0x2222, 0x3333, 0x4444, 0x5555, 0x6666, 0x7777777777777777}},
		{"tail8", []uint64{1, 2, 3, 4, 5, 6, 7, 8}},
		{"tail7f", []uint64{1, 2, 3, f(4.5), 5, 6, 7, f(-8.25), 9}},
		{"tail7late", []uint64{1, 2, 3, 4, 5, 6, 7}},
		{"tail7r", []uint64{1, 2, 3, 4, 5, 6, 7}},
		{"direct7", []uint64{1, 2, 3, 4, 5, 6, 7}},
		{"call7", []uint64{1, 2, 3, 4, 5, 6, 7}},
		{"call8", []uint64{1, 2, 3, 4, 5, 6, 7, 8}},
		{"busy6", []uint64{1, 2, 3, 4, 5, 6}},
		{"busy6", []uint64{0x1111111111111111, 0x2222, 0x3333333333, 0x44, 0x5555555555555555, 0x666666}},
		{"busycall6", []uint64{1, 2, 3, 4, 5, 6}},
		{"busycall6", []uint64{0x1111111111111111, 0x2222, 0x3333333333, 0x44, 0x5555555555555555, 0x666666}},
		{"rec7", []uint64{0, 2, 3, 4, 5, 6, 7}},
		{"rec7", []uint64{9, 2, 3, 4, 5, 6, 7}},
		{"rec7", []uint64{100000, 2, 3, 4, 5, 6, 7}},
	} {
		what := fmt.Sprintf("%s(%#x)", tc.fn, tc.args)
		want, err := im.ExportedFunction(tc.fn).Call(ctx, tc.args...)
		require.NoError(t, err, what)
		got, err := cm.ExportedFunction(tc.fn).Call(ctx, tc.args...)
		require.NoError(t, err, what)
		require.Equal(t, want, got, what)
	}
}
