package wazy

import (
	"context"
	_ "embed"
	"fmt"
	"strings"
	"testing"

	"github.com/samyfodil/wazy/internal/platform"
	"github.com/samyfodil/wazy/internal/testing/require"
)

//go:embed testdata/extend_cse.wasm
var extendCSEWasm []byte

// TestExtendCSE runs every function of testdata/extend_cse.wat (a narrowing or a zero extension of one
// value in a block and again in blocks it dominates, in blocks it does not dominate, in loops, and far
// below it) under the compiler, with and without guard pages, and under the interpreter. The values
// have high halves that a lost narrowing would let through, and low halves that are addresses in the
// memory, at its end, and past it. Each call must return or trap the same way.
func TestExtendCSE(t *testing.T) {
	if !platform.CompilerSupported() {
		t.Skip()
	}
	ctx := context.Background()
	fns := []string{
		"dominated", "tlb", "siblings", "arm_then_after", "nested_in_arm", "loop", "far", "as_numbers",
		"extend_param", "br_table_paths",
	}
	xs := []uint64{
		0, 8, 1000, 65536 - 48, 65536 - 16, 65536 - 8, 65536, 1 << 32, 1<<32 | 64, 0xffffffff00000010,
		0x7ffffffffffffff8, 0x8000000000000100, 0xdeadbeef00000200, 0x00000001ffffff00,
	}
	ys := []uint64{0, 8, 24, 65536 - 40, 1 << 32, 0xfffffffffffffff8, 0xffffffff00000000, 0x1234567800000040, 0x80000000}
	type variant struct {
		name string
		cfg  RuntimeConfig
	}
	variants := []variant{{"compiler", NewRuntimeConfigCompiler()}}
	if platform.GuardPagesSupported() {
		variants = append(variants, variant{"compiler with guard pages", NewRuntimeConfigCompiler().WithMemoryGuardPages(true)})
	}
	pattern := make([]byte, 65536)
	for i := range pattern {
		pattern[i] = byte(i*7 + i>>8*13 + 3)
	}
	for _, v := range variants {
		t.Run(v.name, func(t *testing.T) {
			comp := NewRuntimeWithConfig(ctx, v.cfg)
			defer comp.Close(ctx)
			interp := NewRuntimeWithConfig(ctx, NewRuntimeConfigInterpreter())
			defer interp.Close(ctx)
			cm, err := comp.InstantiateWithConfig(ctx, extendCSEWasm, NewModuleConfig().WithName(""))
			require.NoError(t, err)
			im, err := interp.InstantiateWithConfig(ctx, extendCSEWasm, NewModuleConfig().WithName(""))
			require.NoError(t, err)
			require.True(t, cm.Memory().Write(0, pattern))
			require.True(t, im.Memory().Write(0, pattern))
			returned := 0
			for _, fn := range fns {
				for _, x := range xs {
					for _, y := range ys {
						for f := uint64(0); f < 8; f++ {
							what := fmt.Sprintf("%s(%#x, %#x, %d)", fn, x, y, f)
							want, werr := im.ExportedFunction(fn).Call(ctx, x, y, f)
							got, gerr := cm.ExportedFunction(fn).Call(ctx, x, y, f)
							if werr != nil || gerr != nil {
								if werr == nil || gerr == nil {
									t.Fatalf("%s: interpreter error %v, compiler error %v", what, werr, gerr)
								}
								const oob = "out of bounds memory access"
								if !strings.Contains(werr.Error(), oob) || !strings.Contains(gerr.Error(), oob) {
									t.Fatalf("%s: interpreter error %v, compiler error %v", what, werr, gerr)
								}
								continue
							}
							require.Equal(t, want, got, what)
							returned++
						}
					}
				}
			}
			// The values must not all trap: a test of traps alone would compare nothing.
			require.True(t, returned > 2000, "only %d calls returned", returned)
			t.Logf("%d calls returned", returned)
		})
	}
}
