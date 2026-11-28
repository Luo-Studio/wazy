package amd64

import (
	"strings"
	"testing"

	"github.com/samyfodil/wazy/internal/testing/require"
)

func TestMachine_dropDeadReloads(t *testing.T) {
	type env struct {
		m    *machine
		slot func(uint32) operand
		// label returns a new label and the instruction that binds it.
		label func() (*instruction, operand)
	}
	for _, tc := range []struct {
		name  string
		setup func(e env) []*instruction
		exp   string
	}{
		{
			name: "overwritten in the block",
			setup: func(e env) []*instruction {
				m := e.m
				return []*instruction{
					m.allocateInstr().asMovzxRmR(extModeLQ, e.slot(16), rcxVReg),
					m.allocateInstr().asAluRmiR(aluRmiROpcodeAdd, newOperandReg(rdxVReg), raxVReg, false),
					m.allocateInstr().asMovRR(rdxVReg, rcxVReg, false),
				}
			},
			exp: "add %edx, %eax\nmovl %edx, %ecx",
		},
		{
			name: "read first",
			setup: func(e env) []*instruction {
				m := e.m
				return []*instruction{
					m.allocateInstr().asMov64MR(e.slot(16), rcxVReg),
					m.allocateInstr().asAluRmiR(aluRmiROpcodeAdd, newOperandReg(rcxVReg), raxVReg, true),
					m.allocateInstr().asMovRR(rdxVReg, rcxVReg, true),
				}
			},
			exp: "movq 16(%rsp), %rcx\nadd %rcx, %rax\nmovq %rdx, %rcx",
		},
		{
			name: "read as the base of an address",
			setup: func(e env) []*instruction {
				m := e.m
				return []*instruction{
					m.allocateInstr().asMov64MR(e.slot(16), rcxVReg),
					m.allocateInstr().asMov64MR(newOperandMem(m.newAmodeImmReg(8, rcxVReg)), rcxVReg),
				}
			},
			exp: "movq 16(%rsp), %rcx\nmovq 8(%rcx), %rcx",
		},
		{
			name: "never overwritten",
			setup: func(e env) []*instruction {
				m := e.m
				return []*instruction{
					m.allocateInstr().asMovzxRmR(extModeLQ, e.slot(16), rcxVReg),
					m.allocateInstr().asAluRmiR(aluRmiROpcodeAdd, newOperandReg(rdxVReg), raxVReg, false),
				}
			},
			exp: "movzx.lq 16(%rsp), %rcx\nadd %edx, %eax",
		},
		{
			// An interpreter's back edge: the latch reloads r9 and r14, which the header had when the loop
			// was entered, and the dispatch block overwrites both before reading either. The preemption
			// check and its slow path are on the way.
			name: "dispatch loop",
			setup: func(e env) []*instruction {
				m := e.m
				header, toHeader := e.label()
				slow, toSlow := e.label()
				dispatch, toDispatch := e.label()
				return []*instruction{
					m.allocateInstr().asLEA(newOperandMem(m.newAmodeImmReg(16, r12VReg)), r12VReg, true),
					m.allocateInstr().asMovzxRmR(extModeLQ, e.slot(1700), r9VReg),
					m.allocateInstr().asMovzxRmR(extModeLQ, e.slot(1704), r14VReg),
					m.allocateInstr().asMov64MR(e.slot(1712), rdxVReg),
					m.allocateInstr().asJmp(toHeader),
					slow,
					m.allocateInstr().asMov64MR(e.slot(0), r11VReg),
					m.allocateInstr().asYield(m.newAmodeImmReg(88, r11VReg)),
					m.allocateInstr().asJmp(toDispatch),
					header,
					m.allocateInstr().asPreemptCheck(m.preemptWordTop()),
					m.allocateInstr().asJmpIf(condNZ, toSlow),
					dispatch,
					m.allocateInstr().asMovzxRmR(extModeLQ, newOperandReg(r12VReg), r11VReg),
					m.allocateInstr().asMov64MR(newOperandMem(m.newAmodeRegRegShift(0, r8VReg, r11VReg, 0)), r11VReg),
					m.allocateInstr().asMovzxRmR(extModeBL, newOperandReg(r11VReg), r9VReg),
					m.allocateInstr().asLEA(newOperandMem(m.newAmodeImmReg(64, rdxVReg)), r14VReg, true),
					m.allocateInstr().asJmp(newOperandReg(r14VReg)),
				}
			},
			// rdx is read by the dispatch block, so its reload stays. So does the slow path's reload of
			// r11, which the yield reads.
			exp: "lea 16(%r12), %r12\nmovq 1712(%rsp), %rdx\njmp L1\nL2:\nmovq (%rsp), %r11\nyield *88(%r11)\njmp L3\nL1:\ntestb $0x80, 7(%r13)\njnz L2\nL3:\n" +
				"movzx.lq %r12, %r11\nmovq (%r8,%r11,1), %r11\nmovzx.bl %r11, %r9\nlea 64(%rdx), %r14\njmp %r14",
		},
		{
			name: "one side of a conditional jump reads it",
			setup: func(e env) []*instruction {
				m := e.m
				other, toOther := e.label()
				return []*instruction{
					m.allocateInstr().asMovzxRmR(extModeLQ, e.slot(16), rcxVReg),
					m.allocateInstr().asCmpRmiR(true, newOperandReg(rdxVReg), raxVReg, false),
					m.allocateInstr().asJmpIf(condZ, toOther),
					m.allocateInstr().asImm(rcxVReg, 1, false),
					m.allocateInstr().asRet(),
					other,
					m.allocateInstr().asAluRmiR(aluRmiROpcodeAdd, newOperandReg(rcxVReg), raxVReg, false),
				}
			},
			exp: "movzx.lq 16(%rsp), %rcx\ncmpl %edx, %eax\njz L1\nmovl $1, %ecx\nret\nL1:\nadd %ecx, %eax",
		},
		{
			name: "both sides of a conditional jump overwrite it",
			setup: func(e env) []*instruction {
				m := e.m
				other, toOther := e.label()
				return []*instruction{
					m.allocateInstr().asMovzxRmR(extModeLQ, e.slot(16), rcxVReg),
					m.allocateInstr().asCmpRmiR(true, newOperandReg(rdxVReg), raxVReg, false),
					m.allocateInstr().asJmpIf(condZ, toOther),
					m.allocateInstr().asImm(rcxVReg, 1, false),
					m.allocateInstr().asRet(),
					other,
					m.allocateInstr().asMovRR(rdxVReg, rcxVReg, true),
				}
			},
			exp: "cmpl %edx, %eax\njz L1\nmovl $1, %ecx\nret\nL1:\nmovq %rdx, %rcx",
		},
		{
			name: "the compare reads it",
			setup: func(e env) []*instruction {
				m := e.m
				return []*instruction{
					m.allocateInstr().asMovzxRmR(extModeLQ, e.slot(16), rcxVReg),
					m.allocateInstr().asCmpRmiR(true, newOperandReg(rdxVReg), rcxVReg, false),
					m.allocateInstr().asImm(rcxVReg, 1, false),
				}
			},
			exp: "movzx.lq 16(%rsp), %rcx\ncmpl %edx, %ecx\nmovl $1, %ecx",
		},
		{
			name: "a return comes first",
			setup: func(e env) []*instruction {
				m := e.m
				return []*instruction{
					m.allocateInstr().asMov64MR(e.slot(16), raxVReg),
					m.allocateInstr().asRet(),
					m.allocateInstr().asImm(raxVReg, 1, false),
				}
			},
			exp: "movq 16(%rsp), %rax\nret\nmovl $1, %eax",
		},
		{
			name: "a partial write does not end the value",
			setup: func(e env) []*instruction {
				m := e.m
				return []*instruction{
					m.allocateInstr().asMovzxRmR(extModeLQ, e.slot(16), rcxVReg),
					m.allocateInstr().asSetcc(condNZ, rcxVReg),
					m.allocateInstr().asImm(rcxVReg, 1, false),
				}
			},
			exp: "movzx.lq 16(%rsp), %rcx\nsetnz %rcx\nmovl $1, %ecx",
		},
		{
			name: "a two-operand instruction reads its destination",
			setup: func(e env) []*instruction {
				m := e.m
				return []*instruction{
					m.allocateInstr().asMovzxRmR(extModeLQ, e.slot(16), rcxVReg),
					m.allocateInstr().asAluRmiR(aluRmiROpcodeXor, newOperandReg(rdxVReg), rcxVReg, false),
				}
			},
			exp: "movzx.lq 16(%rsp), %rcx\nxor %edx, %ecx",
		},
		{
			name: "a jump through a register",
			setup: func(e env) []*instruction {
				m := e.m
				return []*instruction{
					m.allocateInstr().asMovzxRmR(extModeLQ, e.slot(16), rcxVReg),
					m.allocateInstr().asJmp(newOperandReg(rdxVReg)),
					m.allocateInstr().asImm(rcxVReg, 1, false),
				}
			},
			exp: "movzx.lq 16(%rsp), %rcx\njmp %rdx\nmovl $1, %ecx",
		},
		{
			name: "a loop that never overwrites it",
			setup: func(e env) []*instruction {
				m := e.m
				loop, toLoop := e.label()
				return []*instruction{
					m.allocateInstr().asMovzxRmR(extModeLQ, e.slot(16), rcxVReg),
					loop,
					m.allocateInstr().asAluRmiR(aluRmiROpcodeAdd, newOperandReg(rdxVReg), raxVReg, false),
					m.allocateInstr().asJmp(toLoop),
				}
			},
			exp: "movzx.lq 16(%rsp), %rcx\nL1:\nadd %edx, %eax\njmp L1",
		},
		{
			name: "the yield reads it",
			setup: func(e env) []*instruction {
				m := e.m
				return []*instruction{
					m.allocateInstr().asMov64MR(e.slot(0), r11VReg),
					m.allocateInstr().asYield(m.newAmodeImmReg(88, r11VReg)),
					m.allocateInstr().asImm(r11VReg, 1, false),
				}
			},
			exp: "movq (%rsp), %r11\nyield *88(%r11)\nmovl $1, %r11d",
		},
		{
			name: "scalar float overwritten by a load",
			setup: func(e env) []*instruction {
				m := e.m
				return []*instruction{
					m.allocateInstr().asXmmUnaryRmR(sseOpcodeMovsd, e.slot(8), xmm1VReg),
					m.allocateInstr().asXmmUnaryRmR(sseOpcodeMovsd, e.slot(40), xmm1VReg),
				}
			},
			exp: "movsd 40(%rsp), %xmm1",
		},
		{
			name: "scalar float merged into by a register move",
			setup: func(e env) []*instruction {
				m := e.m
				return []*instruction{
					m.allocateInstr().asXmmUnaryRmR(sseOpcodeMovsd, e.slot(8), xmm1VReg),
					m.allocateInstr().asXmmUnaryRmR(sseOpcodeMovsd, newOperandReg(xmm0VReg), xmm1VReg),
				}
			},
			exp: "movsd 8(%rsp), %xmm1\nmovsd %xmm0, %xmm1",
		},
		{
			name: "too far away",
			setup: func(e env) []*instruction {
				m := e.m
				is := []*instruction{m.allocateInstr().asMovzxRmR(extModeLQ, e.slot(16), rcxVReg)}
				for i := 0; i < deadReloadBudget; i++ {
					is = append(is, m.allocateInstr().asAluRmiR(aluRmiROpcodeAdd, newOperandReg(rdxVReg), raxVReg, false))
				}
				return append(is, m.allocateInstr().asImm(rcxVReg, 1, false))
			},
			exp: "movzx.lq 16(%rsp), %rcx\n" + strings.Repeat("add %edx, %eax\n", deadReloadBudget) + "movl $1, %ecx",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, _, m := newSetupWithMockContext()
			m.StartLoweringFunction(0) // labels from L1 on are not blocks
			cur := m.allocateInstr().asUD2()
			m.rootInstr = cur
			e := env{
				m:    m,
				slot: func(off uint32) operand { return newOperandMem(m.newAmodeImmReg(off, rspVReg)) },
				label: func() (*instruction, operand) {
					nop, l := m.allocateBrTarget()
					return nop, newOperandLabel(l)
				},
			}
			for _, i := range tc.setup(e) {
				cur = linkInstr(cur, i)
			}
			linkInstr(cur, m.allocateInstr().asRet())
			m.dropDeadReloads()
			var got []string
			for _, l := range strings.Split(strings.TrimSpace(m.Format()), "\n") {
				got = append(got, strings.TrimSpace(l))
			}
			require.Equal(t, "ud2\n"+tc.exp+"\nret", strings.Join(got, "\n"))
		})
	}
}
