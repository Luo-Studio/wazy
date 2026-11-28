package amd64

import "github.com/samyfodil/wazy/internal/engine/native/backend/regalloc"

// foldReloads turns a reload from a spill slot into a register that the next instruction reads once and
// nothing reads after, into that instruction reading the slot itself: `imul $k, 32(%rsp), %r15d` in place
// of `movl 32(%rsp), %r15d; imul $k, %r15d, %r15d`. Register allocation places a reload right before the
// use it is for.
func (m *machine) foldReloads() {
	for cur := m.rootInstr; cur != nil; cur = cur.next {
		width, ok := reloadWidth(cur)
		if !ok {
			continue
		}
		use := cur.next
		if use == nil {
			continue
		}
		r := cur.op2.reg().RealReg()
		mem := cur.op1
		if !m.foldReloadInto(use, r, mem, width) {
			continue
		}
		cur.prev.next, use.prev = use, cur.prev
		cur = use
	}
}

// dropDeadReloads removes each reload from a spill slot into a register that every path from there
// overwrites before reading. Register allocation makes them where blocks meet: every edge into a block
// has to leave the registers as the block's first predecessor left them, so an edge reloads a value into
// its register even when the block goes on to use that register for something else first. On a loop's
// back edge that is a load on every iteration: an interpreter's dispatch block starts with the registers
// its temporaries will take holding values only some handlers read, and without this each handler
// reloads them on its way back.
//
// A reload reads a slot of this function's own frame, so removing one has no effect but on its register.
func (m *machine) dropDeadReloads() {
	for cur := m.rootInstr; cur != nil; cur = cur.next {
		if _, ok := reloadWidth(cur); !ok || cur.prev == nil || cur.next == nil {
			continue
		}
		budget := deadReloadBudget
		if !m.deadOnEveryPath(cur.next, cur.op2.reg().RealReg(), &budget, 2) {
			continue
		}
		cur.prev.next, cur.next.prev = cur.next, cur.prev
	}
}

// deadReloadBudget is how many instructions deadOnEveryPath looks at for one register, over all the
// paths it follows.
const deadReloadBudget = 40

// deadOnEveryPath reports whether every path from cur overwrites r before anything reads it. It goes
// through labels, follows jumps to labels, and takes both sides of up to branches conditional jumps in
// a row; budget bounds the instructions it looks at, which also ends a walk around a loop. Like
// deadAfter it trusts only instructions whose Uses and Defs name every register they touch, plus the
// preemption check and its slow path, which preserve every register (see yield), and answers false at
// anything else: a call, a return, a jump through a register, an exit.
func (m *machine) deadOnEveryPath(cur *instruction, r regalloc.RealReg, budget *int, branches int) bool {
	for ; cur != nil; cur = cur.next {
		if *budget--; *budget < 0 {
			return false
		}
		switch cur.kind {
		case nop0:
			continue
		case jmp, jmpIf:
			if cur.op1.kind != operandKindLabel {
				return false
			}
			pos := m.labelPositionPool.Get(int(cur.op1.label()))
			if pos == nil || pos.begin == nil || pos.begin.kind != nop0 {
				return false
			}
			if cur.kind == jmp {
				cur = pos.begin // a nop0: the loop moves on to what follows the label
				continue
			}
			if branches == 0 || !m.deadOnEveryPath(pos.begin, r, budget, branches-1) {
				return false
			}
			continue // the path that does not take the jump
		case preemptCheck, yield:
			// Their Uses name the one register each reads; neither writes one.
		default:
			if !explicitOperands(cur.kind) {
				return false
			}
		}
		for _, u := range cur.Uses(&m.foldRegs) {
			if u.RealReg() == r {
				return false
			}
		}
		for _, d := range cur.Defs(&m.foldRegs) {
			if d.RealReg() == r {
				return overwrites(cur)
			}
		}
	}
	return false
}

// reloadWidth reports whether instr loads a scalar from the stack into a register, and how many bytes.
func reloadWidth(instr *instruction) (byte, bool) {
	if instr.op1.kind != operandKindMem {
		return 0, false
	}
	if a := instr.op1.addressMode(); a.kind() != amodeImmReg || a.base != rspVReg {
		return 0, false
	}
	switch instr.kind {
	case movzxRmR:
		if extMode(instr.u1) == extModeLQ {
			return 4, true
		}
	case mov64MR:
		return 8, true
	case xmmUnaryRmR:
		switch sseOpcode(instr.u1) {
		case sseOpcodeMovss:
			return 4, true
		case sseOpcodeMovsd:
			return 8, true
		}
	}
	return 0, false
}

// foldReloadInto makes use read mem, width bytes, where it reads r, if it can and r is dead after it.
func (m *machine) foldReloadInto(use *instruction, r regalloc.RealReg, mem operand, width byte) bool {
	if use.op1.kind != operandKindReg || use.op1.reg().RealReg() != r {
		return false
	}
	dst := use.op2.reg().RealReg()
	switch use.kind {
	case aluRmiR, cmpRmiR:
		if dst == r || use.b1 && width < 8 {
			return false
		}
	case imulImm, rorxImm:
		if use.b1 && width < 8 {
			return false
		}
	case shiftX:
		if regalloc.VReg(use.u1).RealReg() == r || use.b1 && width < 8 {
			return false
		}
	case xmmRmR:
		if dst == r || scalarWidth(sseOpcode(use.u1)) != width {
			return false
		}
	case xmmRmRVex:
		if regalloc.VReg(use.u1).RealReg() == r || scalarWidth(sseOpcode(use.u2)) != width {
			return false
		}
	default:
		return false
	}
	if dst != r && !m.deadAfter(use, r) {
		return false
	}
	use.op1 = mem
	return true
}

func scalarWidth(op sseOpcode) byte {
	switch op {
	case sseOpcodeAddss, sseOpcodeSubss, sseOpcodeMulss, sseOpcodeDivss:
		return 4
	case sseOpcodeAddsd, sseOpcodeSubsd, sseOpcodeMulsd, sseOpcodeDivsd:
		return 8
	}
	return 0
}

// deadAfter reports whether the instructions after instr overwrite r before anything reads it, without
// leaving the block. It looks only through instructions whose Uses and Defs name every register they
// touch, and gives up at anything else, a label, a branch or a call say.
func (m *machine) deadAfter(instr *instruction, r regalloc.RealReg) bool {
	const lookahead = 24
	cur := instr.next
	for n := 0; n < lookahead && cur != nil; n, cur = n+1, cur.next {
		if !explicitOperands(cur.kind) {
			return false
		}
		for _, u := range cur.Uses(&m.foldRegs) {
			if u.RealReg() == r {
				return false
			}
		}
		for _, d := range cur.Defs(&m.foldRegs) {
			if d.RealReg() == r {
				return overwrites(cur)
			}
		}
	}
	return false
}

// explicitOperands reports whether every register an instruction of kind k reads or writes is in its
// Uses or Defs.
func explicitOperands(k instructionKind) bool {
	switch k {
	case aluRmiR, cmpRmiR, imulImm, rorxImm, shiftX, imm, movRR, movzxRmR, movsxRmR, mov64MR, lea, movRM, xmmMovRM, shiftR,
		xmmRmR, xmmRmRVex, xmmUnaryRmR, xmmUnaryRmRImm, xmmRmRImm, xmmRmiReg, xmmCmpRmR, gprToXmm, xmmToGpr,
		cmove, zeros, sourceOffsetInfo:
		return true
	}
	return false
}

// overwrites reports whether instr, which defines a register, writes all of it, so nothing of what the
// register held before survives. A bsf whose source is zero leaves its destination as it was, and a
// scalar SSE operation keeps the upper lanes of its destination.
func overwrites(instr *instruction) bool {
	switch instr.kind {
	case imm, movRR, movzxRmR, movsxRmR, mov64MR, lea, imulImm, rorxImm, shiftX, zeros, xmmToGpr, xmmRmRVex:
		return true
	case gprToXmm:
		op := sseOpcode(instr.u1)
		return op == sseOpcodeMovd || op == sseOpcodeMovq
	case xmmUnaryRmR:
		switch sseOpcode(instr.u1) {
		case sseOpcodeMovaps, sseOpcodeMovapd, sseOpcodeMovdqa, sseOpcodeMovdqu, sseOpcodeMovups:
			return true
		case sseOpcodeMovss, sseOpcodeMovsd:
			return instr.op1.kind == operandKindMem
		}
	}
	return false
}
