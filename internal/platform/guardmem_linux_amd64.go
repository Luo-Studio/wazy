//go:build linux && amd64 && !tinygo

package platform

import (
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"

	"github.com/samyfodil/wazy/api"
)

// This file implements guard-page linear memories (see FeatureGuardPages) and
// the SIGSEGV handler that turns a fault in one of their guard regions into a
// WebAssembly out-of-bounds trap.
//
// The Go runtime owns SIGSEGV. A fault in code that is not Go's (wazy's
// generated code) would make it throw "unexpected fault address" and end the
// process. So wazy installs its own handler (guardSigHandler, assembly, no Go
// stack, async-signal-safe) in front of the runtime's, keeping the runtime's
// flags, mask and restorer, and forwards every signal that is not a fault in a
// guard region to the runtime's handler unchanged (a tail jump with the
// original arguments, as if the kernel had called it directly).
//
// For a fault in a guard region, the handler rewrites the interrupted context
// so that, when the kernel resumes the thread, it runs guardFaultStub instead
// of the faulting instruction, with the faulting pc in R11. The stub performs
// exactly what a trap island in a compiled function does (see emitTrapIslands
// in backend/isa/amd64): it reloads the execution context from the frame's
// reserved slot at [RSP+0], records RSP, RBP, the exit code and the pc, and
// returns to Go through the original stack pointer. The compiler reserves and
// fills that slot in every function that has an unchecked access
// (SetNeedsExecCtxSlot), and every function keeps a fixed RSP after its
// prologue, so [RSP+0] holds the execution context at any faulting access.

// The execution context offsets used by guardFaultStub. They must equal the
// nativeapi.ExecutionContextOffset* constants; a test in internal/engine/native
// checks that.
const (
	GuardExecCtxExitCode                 = 0
	GuardExecCtxOriginalFramePointer     = 16
	GuardExecCtxOriginalStackPointer     = 24
	GuardExecCtxGoCallReturnAddress      = 48
	GuardExecCtxStackPointerBeforeGoCall = 56
	GuardExecCtxFramePointerBeforeGoCall = 640
	GuardExitCodeMemoryOutOfBounds       = 4
)

// maxGuardRanges bounds the number of live guarded memories in one process
// (each one reserves GuardReservationBytes of address space, so 64Ki of them
// is 512 TiB, beyond the 128 TiB user address space anyway).
const maxGuardRanges = 1 << 16

// guardRanges holds [lo, hi) pairs of live reservations; the signal handler
// scans the first guardRangeCount pairs. A freed slot has lo = hi = 0 and is
// reused. Writers hold guardMu; the handler reads without locks, which is safe
// because a slot is cleared before its mapping is unmapped and filled after
// its mapping exists, and a stale read can only miss a range (the fault then
// reaches the Go runtime, which ends the process: the same as without guard
// pages) or match a range whose mapping is still reserved.
var (
	guardRanges     [maxGuardRanges][2]uintptr
	guardRangeCount uintptr
	guardMu         sync.Mutex
	guardFree       []int

	// goSigHandler is the Go runtime's SIGSEGV handler that guardSigHandler
	// forwards to.
	goSigHandler uintptr

	guardInstallOnce sync.Once
	guardInstallOK   bool
)

// Implemented in guardmem_linux_amd64.s. guardSigHandler and guardFaultStub
// are never called from Go; guardAddrs returns their entry addresses.
func guardSigHandler()
func guardFaultStub()
func guardAddrs() (handler, stub uintptr)

type kernelSigaction struct {
	handler  uintptr
	flags    uint64
	restorer uintptr
	mask     uint64
}

const (
	saSiginfo = 0x4
	saOnstack = 0x08000000
)

func installGuardHandler() bool {
	guardInstallOnce.Do(func() {
		var old kernelSigaction
		if _, _, e := syscall.RawSyscall6(syscall.SYS_RT_SIGACTION, uintptr(syscall.SIGSEGV), 0,
			uintptr(unsafe.Pointer(&old)), 8, 0, 0); e != 0 {
			return
		}
		// Only chain in front of a real handler that takes siginfo on the
		// signal stack: the Go runtime's. Anything else (SIG_DFL, SIG_IGN, a
		// foreign handler) means we do not know what owns SIGSEGV here.
		if old.handler <= 1 || old.flags&saSiginfo == 0 || old.flags&saOnstack == 0 {
			return
		}
		atomic.StoreUintptr(&goSigHandler, old.handler)
		nw := old
		nw.handler, _ = guardAddrs()
		if _, _, e := syscall.RawSyscall6(syscall.SYS_RT_SIGACTION, uintptr(syscall.SIGSEGV),
			uintptr(unsafe.Pointer(&nw)), 0, 8, 0, 0); e != 0 {
			return
		}
		guardInstallOK = true
	})
	return guardInstallOK
}

// GuardPagesSupported reports whether guard-page memories are available. The
// first call installs the fault handler.
func GuardPagesSupported() bool { return installGuardHandler() }

func registerGuardRange(lo, hi uintptr) int {
	guardMu.Lock()
	defer guardMu.Unlock()
	var i int
	if n := len(guardFree); n > 0 {
		i, guardFree = guardFree[n-1], guardFree[:n-1]
	} else {
		i = int(guardRangeCount)
		if i >= maxGuardRanges {
			return -1
		}
	}
	atomic.StoreUintptr(&guardRanges[i][1], hi)
	atomic.StoreUintptr(&guardRanges[i][0], lo)
	if uintptr(i) >= guardRangeCount {
		atomic.StoreUintptr(&guardRangeCount, uintptr(i)+1)
	}
	return i
}

func unregisterGuardRange(i int) {
	guardMu.Lock()
	defer guardMu.Unlock()
	atomic.StoreUintptr(&guardRanges[i][0], 0)
	atomic.StoreUintptr(&guardRanges[i][1], 0)
	guardFree = append(guardFree, i)
}

type guardAllocator struct{}

// GuardMemoryAllocator returns the allocator of guard-page memories, or nil
// when they are not supported.
func GuardMemoryAllocator() api.MemoryAllocator {
	if !GuardPagesSupported() {
		return nil
	}
	return guardAllocator{}
}

// IsGuardedMemory reports whether lm was allocated by GuardMemoryAllocator.
func IsGuardedMemory(lm api.LinearMemory) bool {
	g, ok := lm.(*guardedMemory)
	return ok && g.mem != nil
}

// guardedMemory is one reservation. Only [0, len(buf)) is readable and
// writable; the rest of the reservation is PROT_NONE.
type guardedMemory struct {
	mem  []byte // the whole reservation
	buf  []byte // the accessible prefix
	slot int
}

// Allocate implements api.MemoryAllocator. It ignores cap (pages are only
// backed once touched) and max (the reservation always covers every address a
// 32-bit memory can name).
func (guardAllocator) Allocate(_, max uint64) api.LinearMemory {
	if max > 1<<32 {
		return &guardedMemory{}
	}
	m, err := syscall.Mmap(-1, 0, GuardReservationBytes, syscall.PROT_NONE,
		syscall.MAP_PRIVATE|syscall.MAP_ANON|syscall.MAP_NORESERVE)
	if err != nil {
		return &guardedMemory{}
	}
	lo := uintptr(unsafe.Pointer(&m[0]))
	slot := registerGuardRange(lo, lo+GuardReservationBytes)
	if slot < 0 {
		_ = syscall.Munmap(m)
		return &guardedMemory{}
	}
	return &guardedMemory{mem: m, buf: m[:0], slot: slot}
}

// Reallocate implements api.LinearMemory: it makes [0, size) accessible. The
// base never moves.
func (g *guardedMemory) Reallocate(size uint64) []byte {
	if g.mem == nil || size > 1<<32 {
		return nil
	}
	if cur := uint64(len(g.buf)); size > cur {
		// Whole OS pages: wasm pages are 64 KiB, so size is page aligned.
		if err := syscall.Mprotect(g.mem[cur:size], syscall.PROT_READ|syscall.PROT_WRITE); err != nil {
			return nil
		}
	}
	g.buf = g.mem[:size]
	return g.buf
}

// Free implements api.LinearMemory.
func (g *guardedMemory) Free() {
	if g.mem == nil {
		return
	}
	unregisterGuardRange(g.slot)
	_ = syscall.Munmap(g.mem)
	g.mem, g.buf = nil, nil
}
