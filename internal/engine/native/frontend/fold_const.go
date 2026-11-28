package frontend

import (
	"math/bits"

	"github.com/samyfodil/wazy/internal/engine/native/ssa"
	"github.com/samyfodil/wazy/internal/wasm"
)

// foldIntBinary returns the result of the integer instruction op on x and y where it needs no code:
// a constant when both are constants, and x or y itself where the other is a constant that leaves it
// as it is (add or shift by 0, and with all ones). Producers fold these themselves; the constants here
// come out of memory, through knownMemory: a guest register an emulator's code generator keeps there,
// set to a constant by one of its instructions and worked on by the next.
func (c *Compiler) foldIntBinary(op wasm.Opcode, x, y ssa.Value) (ssa.Value, bool) {
	b := c.ssaBuilder
	xi, yi := b.InstructionOfValue(x), b.InstructionOfValue(y)
	xc := xi != nil && xi.Opcode() == ssa.OpcodeIconst
	yc := yi != nil && yi.Opcode() == ssa.OpcodeIconst
	if !xc && !yc {
		return ssa.ValueInvalid, false
	}
	is64 := x.Type() == ssa.TypeI64
	ones := uint64(0xffffffff)
	if is64 {
		ones = ^uint64(0)
	}
	if !xc || !yc {
		if yc {
			switch k := yi.ConstantVal() & ones; op {
			case wasm.OpcodeI32Add, wasm.OpcodeI64Add, wasm.OpcodeI32Sub, wasm.OpcodeI64Sub,
				wasm.OpcodeI32Or, wasm.OpcodeI64Or, wasm.OpcodeI32Xor, wasm.OpcodeI64Xor:
				if k == 0 {
					return x, true
				}
			case wasm.OpcodeI32Shl, wasm.OpcodeI64Shl, wasm.OpcodeI32ShrU, wasm.OpcodeI64ShrU,
				wasm.OpcodeI32ShrS, wasm.OpcodeI64ShrS:
				if is64 && k&63 == 0 || !is64 && k&31 == 0 {
					return x, true
				}
			case wasm.OpcodeI32And, wasm.OpcodeI64And:
				if k == ones {
					return x, true
				}
			}
			return ssa.ValueInvalid, false
		}
		switch k := xi.ConstantVal() & ones; op {
		case wasm.OpcodeI32Add, wasm.OpcodeI64Add, wasm.OpcodeI32Or, wasm.OpcodeI64Or,
			wasm.OpcodeI32Xor, wasm.OpcodeI64Xor:
			if k == 0 {
				return y, true
			}
		case wasm.OpcodeI32And, wasm.OpcodeI64And:
			if k == ones {
				return y, true
			}
		}
		return ssa.ValueInvalid, false
	}

	p, q := xi.ConstantVal(), yi.ConstantVal()
	var r uint64
	if is64 {
		switch op {
		case wasm.OpcodeI64Add:
			r = p + q
		case wasm.OpcodeI64Sub:
			r = p - q
		case wasm.OpcodeI64Mul:
			r = p * q
		case wasm.OpcodeI64And:
			r = p & q
		case wasm.OpcodeI64Or:
			r = p | q
		case wasm.OpcodeI64Xor:
			r = p ^ q
		case wasm.OpcodeI64Shl:
			r = p << (q & 63)
		case wasm.OpcodeI64ShrU:
			r = p >> (q & 63)
		case wasm.OpcodeI64ShrS:
			r = uint64(int64(p) >> (q & 63))
		case wasm.OpcodeI64Rotl:
			r = bits.RotateLeft64(p, int(q&63))
		case wasm.OpcodeI64Rotr:
			r = bits.RotateLeft64(p, -int(q&63))
		default:
			return ssa.ValueInvalid, false
		}
		return b.AllocateInstruction().AsIconst64(r).Insert(b).Return(), true
	}
	p32, q32 := uint32(p), uint32(q)
	var r32 uint32
	switch op {
	case wasm.OpcodeI32Add:
		r32 = p32 + q32
	case wasm.OpcodeI32Sub:
		r32 = p32 - q32
	case wasm.OpcodeI32Mul:
		r32 = p32 * q32
	case wasm.OpcodeI32And:
		r32 = p32 & q32
	case wasm.OpcodeI32Or:
		r32 = p32 | q32
	case wasm.OpcodeI32Xor:
		r32 = p32 ^ q32
	case wasm.OpcodeI32Shl:
		r32 = p32 << (q32 & 31)
	case wasm.OpcodeI32ShrU:
		r32 = p32 >> (q32 & 31)
	case wasm.OpcodeI32ShrS:
		r32 = uint32(int32(p32) >> (q32 & 31))
	case wasm.OpcodeI32Rotl:
		r32 = bits.RotateLeft32(p32, int(q32&31))
	case wasm.OpcodeI32Rotr:
		r32 = bits.RotateLeft32(p32, -int(q32&31))
	default:
		return ssa.ValueInvalid, false
	}
	return b.AllocateInstruction().AsIconst32(r32).Insert(b).Return(), true
}

// intConst returns the constant v is, when an Iconst defines it: an i32's in the low 32 bits, the rest zero.
func (c *Compiler) intConst(v ssa.Value) (uint64, bool) {
	instr := c.ssaBuilder.InstructionOfValue(v)
	if instr == nil || instr.Opcode() != ssa.OpcodeIconst {
		return 0, false
	}
	if v.Type() == ssa.TypeI64 {
		return instr.ConstantVal(), true
	}
	return uint64(uint32(instr.ConstantVal())), true
}

// foldIcmp returns the constant 1 or 0 that comparing the constants x and y by cond gives.
func (c *Compiler) foldIcmp(x, y ssa.Value, cond ssa.IntegerCmpCond) (ssa.Value, bool) {
	p, ok := c.intConst(x)
	if !ok {
		return ssa.ValueInvalid, false
	}
	q, ok := c.intConst(y)
	if !ok {
		return ssa.ValueInvalid, false
	}
	// As signed numbers: intConst leaves the high half of an i32 zero.
	sp, sq := int64(p), int64(q)
	if x.Type() != ssa.TypeI64 {
		sp, sq = int64(int32(p)), int64(int32(q))
	}
	var r bool
	switch cond {
	case ssa.IntegerCmpCondEqual:
		r = p == q
	case ssa.IntegerCmpCondNotEqual:
		r = p != q
	case ssa.IntegerCmpCondSignedLessThan:
		r = sp < sq
	case ssa.IntegerCmpCondSignedGreaterThanOrEqual:
		r = sp >= sq
	case ssa.IntegerCmpCondSignedGreaterThan:
		r = sp > sq
	case ssa.IntegerCmpCondSignedLessThanOrEqual:
		r = sp <= sq
	case ssa.IntegerCmpCondUnsignedLessThan:
		r = p < q
	case ssa.IntegerCmpCondUnsignedGreaterThanOrEqual:
		r = p >= q
	case ssa.IntegerCmpCondUnsignedGreaterThan:
		r = p > q
	case ssa.IntegerCmpCondUnsignedLessThanOrEqual:
		r = p <= q
	default:
		return ssa.ValueInvalid, false
	}
	var bit uint32
	if r {
		bit = 1
	}
	b := c.ssaBuilder
	return b.AllocateInstruction().AsIconst32(bit).Insert(b).Return(), true
}

// foldExtend returns the constant that extending the low from bits of the constant x to to bits gives.
func (c *Compiler) foldExtend(x ssa.Value, signed bool, from, to byte) (ssa.Value, bool) {
	p, ok := c.intConst(x)
	if !ok {
		return ssa.ValueInvalid, false
	}
	p &= 1<<from - 1
	if signed && p>>(from-1) != 0 {
		p |= ^uint64(0) << from
	}
	b := c.ssaBuilder
	if to == 64 {
		return b.AllocateInstruction().AsIconst64(p).Insert(b).Return(), true
	}
	return b.AllocateInstruction().AsIconst32(uint32(p)).Insert(b).Return(), true
}
