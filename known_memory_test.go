package wazy

import (
	"bytes"
	"context"
	_ "embed"
	"fmt"
	"strings"
	"testing"

	"github.com/samyfodil/wazy/api"
	"github.com/samyfodil/wazy/internal/platform"
	"github.com/samyfodil/wazy/internal/testing/require"
)

//go:embed testdata/known_memory.wasm
var knownMemoryWasm []byte

// TestKnownMemory runs every function of testdata/known_memory.wat (loads after stores and loads of
// their address, with what may and may not come between, and constants met by integer instructions)
// under the compiler, with and without guard pages, and under the interpreter, on addresses that are
// equal, overlap, are apart, and are at the end of the memory. Each call must return or trap the same
// way and leave the same memory.
func TestKnownMemory(t *testing.T) {
	if !platform.CompilerSupported() {
		t.Skip()
	}
	ctx := context.Background()
	fns := []string{
		"store_load", "same_base_other_offsets", "overlap_same_base", "overlap_from_below", "byte_into_known",
		"other_base", "load_load", "narrow_loads", "other_type", "if_arm_writes", "if_arm_leaves", "if_else",
		"if_else_then_leaves", "if_else_else_leaves", "nested_if", "br_if_paths", "block_ends", "loop_writes",
		"br_table_paths", "call_between", "bulk_between", "grow_between", "wrapped_bases", "wider_load_traps",
		"dropped_load_traps", "many_facts", "fold64", "fold32", "fold_identities",
	}
	bases := []uint32{0, 8, 1000, 65536 - 216, 65536 - 16, 65536 - 12, 65536 - 8, 65536 - 4, 65536, 131072 - 8}
	deltas := []int32{0, 4, -4, 8, -8, 3, 1, 16, 96, 100, 2048}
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
			for _, fn := range fns {
				// One instance pair per function: a memory.grow in one does not move what the next
				// one's addresses mean.
				cm, err := comp.InstantiateWithConfig(ctx, knownMemoryWasm, NewModuleConfig().WithName(""))
				require.NoError(t, err)
				im, err := interp.InstantiateWithConfig(ctx, knownMemoryWasm, NewModuleConfig().WithName(""))
				require.NoError(t, err)
				n := 0
				for _, b := range bases {
					for _, d := range deltas {
						for f := uint64(0); f < 8; f++ {
							n++
							c := uint32(int32(b) + d)
							x := 0x0123456789abcdef*uint64(n) ^ uint64(b)<<32
							y := 0xfedcba9876543210 + uint64(n)*0x9e3779b97f4a7c15
							args := []uint64{uint64(b), uint64(c), x, y, f}
							what := fmt.Sprintf("%s(%#x, %#x, %#x, %#x, %d)", fn, b, c, x, y, f)
							want, werr := im.ExportedFunction(fn).Call(ctx, args...)
							got, gerr := cm.ExportedFunction(fn).Call(ctx, args...)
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
							if !sameMemory(im.Memory(), cm.Memory()) {
								t.Fatalf("%s: memories differ", what)
							}
						}
					}
				}
				require.NoError(t, cm.Close(ctx))
				require.NoError(t, im.Close(ctx))
			}
		})
	}
}

func sameMemory(a, b api.Memory) bool {
	if a.Size() != b.Size() {
		return false
	}
	x, _ := a.Read(0, a.Size())
	y, _ := b.Read(0, b.Size())
	return bytes.Equal(x, y)
}
