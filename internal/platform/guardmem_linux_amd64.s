//go:build linux && amd64 && !tinygo

#include "textflag.h"
#include "go_asm.h"

// Offsets in the kernel's siginfo_t and ucontext_t (x86-64).
#define SI_ADDR 16
#define UC_R11 64   // uc_mcontext.gregs[REG_R11]: 40 + 3*8
#define UC_RIP 168  // uc_mcontext.gregs[REG_RIP]: 40 + 16*8

// guardSigHandler is installed as the SIGSEGV handler (sa_sigaction). The
// kernel calls it on the thread's signal stack with the System V arguments
// DI = signal, SI = *siginfo_t, DX = *ucontext_t, and the restorer as the
// return address. It uses no stack.
//
// If the fault address lies in a registered guard reservation and the faulting
// pc is not in the Go binary's text, it redirects the thread to guardFaultStub
// (with the faulting pc in R11) and returns, which resumes the thread there.
// Otherwise it tail-jumps to the Go runtime's handler with DI/SI/DX and the
// stack untouched.
TEXT ·guardSigHandler(SB), NOSPLIT|NOFRAME, $0-0
	MOVQ SI_ADDR(SI), AX
	MOVQ ·guardRangeCount(SB), CX
	LEAQ ·guardRanges(SB), R8

loop:
	TESTQ CX, CX
	JZ    forward
	MOVQ  0(R8), R9
	MOVQ  8(R8), R10
	CMPQ  AX, R9
	JB    next
	CMPQ  AX, R10
	JAE   next

	// The fault is in a guard reservation. Only generated code accesses the
	// reservation without a bounds check; a fault at a pc in Go's own text is
	// not ours to handle.
	MOVQ UC_RIP(DX), R9
	MOVQ $runtime·text(SB), R10
	CMPQ R9, R10
	JB   redirect
	MOVQ $runtime·etext(SB), R10
	CMPQ R9, R10
	JB   forward

redirect:
	MOVQ R9, UC_R11(DX)
	MOVQ $·guardFaultStub(SB), R9
	MOVQ R9, UC_RIP(DX)
	RET

next:
	ADDQ $16, R8
	DECQ CX
	JMP  loop

forward:
	MOVQ ·goSigHandler(SB), AX
	JMP  AX

// guardFaultStub runs on the faulting wasm frame (RSP and RBP as they were at
// the faulting instruction) with the faulting pc in R11. It is the trap island
// of emitTrapIslands (backend/isa/amd64) for ExitCodeMemoryOutOfBounds, with
// the faulting pc as the recorded return address: everything after it is dead.
TEXT ·guardFaultStub(SB), NOSPLIT|NOFRAME, $0-0
	MOVQ 0(SP), AX // the execution context, from the frame's reserved slot
	MOVQ SP, const_GuardExecCtxStackPointerBeforeGoCall(AX)
	MOVQ BP, const_GuardExecCtxFramePointerBeforeGoCall(AX)
	MOVL $const_GuardExitCodeMemoryOutOfBounds, const_GuardExecCtxExitCode(AX)
	MOVQ R11, const_GuardExecCtxGoCallReturnAddress(AX)
	MOVQ const_GuardExecCtxOriginalFramePointer(AX), BP
	MOVQ const_GuardExecCtxOriginalStackPointer(AX), SP
	RET

// func guardAddrs() (handler, stub uintptr) returns the ABI0 entry addresses
// of the two functions above (a Go func value of an assembly function would
// name its ABIInternal wrapper instead).
TEXT ·guardAddrs(SB), NOSPLIT, $0-16
	MOVQ $·guardSigHandler(SB), AX
	MOVQ AX, handler+0(FP)
	MOVQ $·guardFaultStub(SB), AX
	MOVQ AX, stub+8(FP)
	RET
