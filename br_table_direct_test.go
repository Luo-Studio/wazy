package wazy

import (
	"context"
	_ "embed"
	"testing"

	"github.com/samyfodil/wazy/api"
	"github.com/samyfodil/wazy/internal/platform"
	"github.com/samyfodil/wazy/internal/testing/require"
)

//go:embed testdata/br_table_direct.wasm
var brTableDirectWasm []byte

// TestBrTableDirect compares the amd64 lowering of a br_table on a small
// masked value, with or without a constant added or subtracted (a jump table
// with an entry for each value, and neither arithmetic nor clamp), and of
// "x & 0xff" and "x & 0xffff" (a movzx) with the interpreter: every value the
// index can take and the shapes just outside the shortcut. It runs the
// compiler with and without guard pages.
func TestBrTableDirect(t *testing.T) {
	if !platform.CompilerSupported() {
		t.Skip()
	}
	ctx := context.Background()
	interp := NewRuntimeWithConfig(ctx, NewRuntimeConfigInterpreter())
	defer interp.Close(ctx)
	im, err := interp.Instantiate(ctx, brTableDirectWasm)
	require.NoError(t, err)

	var xs []uint64
	for x := uint64(0); x < 1100; x++ {
		xs = append(xs, x)
	}
	xs = append(xs, 0x7fffffff, 0x80000000, 0xfffffff8, 0xffffff00, 0xffffffff, 1<<32, 1<<32|7, 1<<32|0x105,
		0xffffffff_ffffffff, 0xffffffff_ffffff00, 0x12345678_9abcdef0, 0xfffffff0_00000008, 0xfedcba98_7654ff01)
	// Addresses for the functions that load: the data bytes, the last bytes of
	// the memory (an 8-byte load there is out of bounds) and beyond it.
	addrs := []uint64{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 100, 65528, 65529, 65532, 65533, 65535, 65536, 0xffffffff}

	for _, guard := range []bool{false, true} {
		comp := NewRuntimeWithConfig(ctx, NewRuntimeConfigCompiler().WithMemoryGuardPages(guard))
		cm, err := comp.Instantiate(ctx, brTableDirectWasm)
		require.NoError(t, err)
		check := func(fn string, arg uint64) {
			want, wantErr := im.ExportedFunction(fn).Call(ctx, arg)
			got, gotErr := cm.ExportedFunction(fn).Call(ctx, arg)
			if wantErr != nil {
				require.Error(t, gotErr, "%s(%#x) guard=%v", fn, arg, guard)
				require.Equal(t, wantErr.Error(), gotErr.Error(), "%s(%#x) guard=%v", fn, arg, guard)
				return
			}
			require.NoError(t, gotErr, "%s(%#x) guard=%v", fn, arg, guard)
			require.Equal(t, want, got, "%s(%#x) guard=%v", fn, arg, guard)
		}
		for _, fn := range []string{"dispatch", "and8", "and16", "and8w", "and16w"} {
			for _, x := range xs {
				check(fn, x)
			}
		}
		for _, fn := range []string{"addneg", "sub5", "add2", "submax", "wide", "mask1023", "twouses"} {
			for _, x := range xs {
				check(fn, api.EncodeU32(uint32(x)))
			}
		}
		for _, fn := range []string{"load8", "loadand8", "loadand16"} {
			for _, a := range addrs {
				check(fn, a)
			}
		}
		require.NoError(t, comp.Close(ctx))
	}
}
