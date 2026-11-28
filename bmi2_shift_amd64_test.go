package wazy

import (
	"context"
	"fmt"
	"math/bits"
	"testing"

	"github.com/samyfodil/wazy/api"
	"github.com/samyfodil/wazy/internal/leb128"
	"github.com/samyfodil/wazy/internal/platform"
	"github.com/samyfodil/wazy/internal/testing/binaryencoding"
	"github.com/samyfodil/wazy/internal/testing/require"
	"github.com/samyfodil/wazy/internal/wasm"
)

// bmi2Case is one exported function of the test module and what it must return.
type bmi2Case struct {
	name string
	// typ indexes the module's type section: 0 is (i32, i32) -> i32 and 1 is (i64, i64) -> i64.
	typ  wasm.Index
	body []byte
	want func(x, n uint64) uint64
}

// bmi2Cases returns the functions of TestBMI2Shifts: every shift and rotate by a variable count, and
// "(x >> k) & mask" for constant k and mask, which is how a field is taken out of a word.
func bmi2Cases() (cases []bmi2Case) {
	get := func(i byte) []byte { return []byte{wasm.OpcodeLocalGet, i} }
	cat := func(parts ...[]byte) (b []byte) {
		for _, p := range parts {
			b = append(b, p...)
		}
		return
	}
	end := []byte{wasm.OpcodeEnd}
	const32 := func(v uint32) []byte { return append([]byte{wasm.OpcodeI32Const}, leb128.EncodeInt32(int32(v))...) }
	const64 := func(v uint64) []byte { return append([]byte{wasm.OpcodeI64Const}, leb128.EncodeInt64(int64(v))...) }
	u32 := func(v uint64) uint64 { return uint64(uint32(v)) }

	// Shifts and rotates by a variable count, the count taken modulo the width.
	for _, s := range []struct {
		name     string
		op32     wasm.Opcode
		op64     wasm.Opcode
		f32, f64 func(x, n uint64) uint64
	}{
		{
			"shl", wasm.OpcodeI32Shl, wasm.OpcodeI64Shl,
			func(x, n uint64) uint64 { return u32(x << (n & 31)) },
			func(x, n uint64) uint64 { return x << (n & 63) },
		},
		{
			"shr_u", wasm.OpcodeI32ShrU, wasm.OpcodeI64ShrU,
			func(x, n uint64) uint64 { return u32(x) >> (n & 31) },
			func(x, n uint64) uint64 { return x >> (n & 63) },
		},
		{
			"shr_s", wasm.OpcodeI32ShrS, wasm.OpcodeI64ShrS,
			func(x, n uint64) uint64 { return u32(uint64(int32(x) >> (n & 31))) },
			func(x, n uint64) uint64 { return uint64(int64(x) >> (n & 63)) },
		},
		{
			"rotl", wasm.OpcodeI32Rotl, wasm.OpcodeI64Rotl,
			func(x, n uint64) uint64 { return uint64(bits.RotateLeft32(uint32(x), int(n&31))) },
			func(x, n uint64) uint64 { return bits.RotateLeft64(x, int(n&63)) },
		},
		{
			"rotr", wasm.OpcodeI32Rotr, wasm.OpcodeI64Rotr,
			func(x, n uint64) uint64 { return uint64(bits.RotateLeft32(uint32(x), -int(n&31))) },
			func(x, n uint64) uint64 { return bits.RotateLeft64(x, -int(n&63)) },
		},
	} {
		f32, f64 := s.f32, s.f64
		cases = append(cases,
			bmi2Case{"i32." + s.name, 0, cat(get(0), get(1), []byte{s.op32}, end), f32},
			bmi2Case{"i64." + s.name, 1, cat(get(0), get(1), []byte{s.op64}, end), f64},
			// The value is also its own count.
			bmi2Case{"i32." + s.name + ".self", 0, cat(get(0), get(0), []byte{s.op32}, end),
				func(x, _ uint64) uint64 { return f32(x, x) }},
			bmi2Case{"i64." + s.name + ".self", 1, cat(get(0), get(0), []byte{s.op64}, end),
				func(x, _ uint64) uint64 { return f64(x, x) }},
			// The value and the count are both read again after the shift.
			bmi2Case{"i32." + s.name + ".reuse", 0,
				cat(get(0), get(1), []byte{s.op32}, get(0), []byte{wasm.OpcodeI32Xor}, get(1), []byte{wasm.OpcodeI32Add}, end),
				func(x, n uint64) uint64 { return u32((f32(x, n) ^ u32(x)) + u32(n)) }},
			bmi2Case{"i64." + s.name + ".reuse", 1,
				cat(get(0), get(1), []byte{s.op64}, get(0), []byte{wasm.OpcodeI64Xor}, get(1), []byte{wasm.OpcodeI64Add}, end),
				func(x, n uint64) uint64 { return (f64(x, n) ^ x) + n }},
		)
	}

	// (x >> k) & mask. For each k: masks that fit under the bits a rotate brings in at the top, the first
	// mask that does not, and masks with only high bits.
	for _, k := range []uint64{0, 1, 5, 7, 8, 12, 16, 24, 30, 31, 32, 33, 63} {
		k := k
		fit := uint64(1)<<(32-k&31) - 1
		for _, mask := range []uint64{1, 0x1f, 0xff, 0xffff, 0x3fc0, 0x7fffffff, 0x80000000, 0xffffffff, fit, fit + 1, fit>>1 + 1} {
			mask := u32(mask)
			cases = append(cases, bmi2Case{
				fmt.Sprintf("i32.field.%d.%#x", k, mask), 0,
				cat(get(0), const32(uint32(k)), []byte{wasm.OpcodeI32ShrU}, const32(uint32(mask)), []byte{wasm.OpcodeI32And}, end),
				func(x, _ uint64) uint64 { return u32(x) >> (k & 31) & mask },
			})
		}
	}
	for _, k := range []uint64{0, 1, 6, 8, 12, 14, 31, 32, 33, 48, 62, 63, 64, 65} {
		k := k
		fit := uint64(1)<<(64-k&63) - 1
		for _, mask := range []uint64{
			1, 0xff, 0xffff, 16320, 0x7fffffff, 0x80000000, 0xffffffff, 1 << 63, 0xffffffff_ffffffff,
			0xffffffff_fffffff0, fit, fit + 1, fit>>1 + 1,
		} {
			mask := mask
			cases = append(cases, bmi2Case{
				fmt.Sprintf("i64.field.%d.%#x", k, mask), 1,
				cat(get(0), const64(k), []byte{wasm.OpcodeI64ShrU}, const64(mask), []byte{wasm.OpcodeI64And}, end),
				func(x, _ uint64) uint64 { return x >> (k & 63) & mask },
			})
		}
	}
	cases = append(cases,
		// The shifted value has a second user, so the shift must stay a shift.
		bmi2Case{"i64.field.twouses", 1,
			cat(get(0), const64(8), []byte{wasm.OpcodeI64ShrU}, []byte{wasm.OpcodeLocalTee, 1}, const64(0xff), []byte{wasm.OpcodeI64And},
				get(1), []byte{wasm.OpcodeI64Add}, end),
			func(x, _ uint64) uint64 { return x>>8&0xff + x>>8 }},
		// x is read again after the field is taken.
		bmi2Case{"i64.field.xreused", 1,
			cat(get(0), const64(6), []byte{wasm.OpcodeI64ShrU}, const64(16320), []byte{wasm.OpcodeI64And}, get(0), []byte{wasm.OpcodeI64Xor}, end),
			func(x, _ uint64) uint64 { return x>>6&16320 ^ x }},
		// Two fields of one word, and a variable mask.
		bmi2Case{"i32.field.two", 0,
			cat(get(0), const32(5), []byte{wasm.OpcodeI32ShrU}, const32(0x1f), []byte{wasm.OpcodeI32And},
				get(0), const32(16), []byte{wasm.OpcodeI32ShrU}, const32(0x1f), []byte{wasm.OpcodeI32And},
				[]byte{wasm.OpcodeI32Shl}, end),
			func(x, _ uint64) uint64 { return u32((u32(x) >> 5 & 0x1f) << (u32(x) >> 16 & 0x1f)) }},
		bmi2Case{"i64.field.varmask", 1,
			cat(get(0), const64(12), []byte{wasm.OpcodeI64ShrU}, get(1), []byte{wasm.OpcodeI64And}, end),
			func(x, n uint64) uint64 { return x >> 12 & n }},
	)
	// An arithmetic shift under a mask: the sign copies survive only where the mask reaches the top k bits.
	for _, mask := range []uint64{0xfff, 1<<52 - 1, 1 << 52, 1 << 63, 0xffffffff_ffffffff} {
		mask := mask
		cases = append(cases, bmi2Case{
			fmt.Sprintf("i64.field.signed.%#x", mask), 1,
			cat(get(0), const64(12), []byte{wasm.OpcodeI64ShrS}, const64(mask), []byte{wasm.OpcodeI64And}, end),
			func(x, _ uint64) uint64 { return uint64(int64(x)>>12) & mask },
		})
	}
	for _, mask := range []uint64{0xff, 1<<24 - 1, 1 << 24, 1 << 31, 0xffffffff} {
		mask := mask
		cases = append(cases, bmi2Case{
			fmt.Sprintf("i32.field.signed.%#x", mask), 0,
			cat(get(0), const32(8), []byte{wasm.OpcodeI32ShrS}, const32(uint32(mask)), []byte{wasm.OpcodeI32And}, end),
			func(x, _ uint64) uint64 { return u32(uint64(int32(x)>>8)) & mask },
		})
	}
	return cases
}

// TestBMI2Shifts runs every shift and rotate by a variable count, and "(x >> k) & mask" for many
// constants, through the compiler with BMI2 (shlx, shrx, sarx and rorx; only where the CPU has it) and
// without it, and compares each result with the same computation in Go.
func TestBMI2Shifts(t *testing.T) {
	if !platform.CompilerSupported() {
		t.Skip()
	}
	saved := platform.CpuFeatures
	t.Cleanup(func() { platform.CpuFeatures = saved })

	cases := bmi2Cases()
	i32, i64 := wasm.ValueTypeI32, wasm.ValueTypeI64
	m := &wasm.Module{TypeSection: []wasm.FunctionType{
		{Params: []wasm.ValueType{i32, i32}, Results: []wasm.ValueType{i32}},
		{Params: []wasm.ValueType{i64, i64}, Results: []wasm.ValueType{i64}},
	}}
	seen := map[string]bool{}
	for i, c := range cases {
		if seen[c.name] {
			// Two of the masks chosen for one k can be the same number.
			c.name = fmt.Sprintf("%s.%d", c.name, i)
			cases[i].name = c.name
		}
		seen[c.name] = true
		m.FunctionSection = append(m.FunctionSection, c.typ)
		m.CodeSection = append(m.CodeSection, wasm.Code{Body: c.body})
		m.ExportSection = append(m.ExportSection, wasm.Export{Name: c.name, Type: wasm.ExternTypeFunc, Index: wasm.Index(i)})
	}
	bin := binaryencoding.EncodeModule(m)

	xs := []uint64{
		0, 1, 2, 0xff, 0x100, 0x8000, 0xffff, 0x7fffffff, 0x80000000, 0xffffffff, 1 << 32, 1<<32 | 1, 1 << 62, 1 << 63,
		0xffffffff_ffffffff, 0x7fffffff_ffffffff, 0xffffffff_00000000, 0x12345678_9abcdef0, 0xfedcba98_76543210,
		0xaaaaaaaa_aaaaaaaa, 0x55555555_55555555, 0x80000000_00000001, 0x00000001_80000000, 0xdeadbeef_cafef00d,
	}
	var ns []uint64
	for n := uint64(0); n < 70; n++ {
		ns = append(ns, n)
	}
	ns = append(ns, 127, 128, 255, 256, 0x7fffffff, 0x80000000, 0xffffffff, 1<<32, 1<<32|3, 0xffffffff_ffffffff)

	ctx := context.Background()
	for _, bmi2 := range []bool{true, false} {
		if bmi2 && !saved.Has(platform.CpuFeatureAmd64BMI2) {
			continue
		}
		platform.CpuFeatures = saved &^ platform.CpuFeatureAmd64BMI2
		if bmi2 {
			platform.CpuFeatures = saved
		}
		r := NewRuntimeWithConfig(ctx, NewRuntimeConfigCompiler())
		mod, err := r.Instantiate(ctx, bin)
		require.NoError(t, err)
		for _, c := range cases {
			f := mod.ExportedFunction(c.name)
			for _, x := range xs {
				for _, n := range ns {
					ax, an := x, n
					if c.typ == 0 {
						ax, an = api.EncodeU32(uint32(x)), api.EncodeU32(uint32(n))
					}
					got, err := f.Call(ctx, ax, an)
					require.NoError(t, err)
					if want := c.want(ax, an); got[0] != want {
						t.Fatalf("bmi2=%v %s(%#x, %#x) = %#x, want %#x", bmi2, c.name, ax, an, got[0], want)
					}
				}
			}
		}
		require.NoError(t, r.Close(ctx))
	}
}
