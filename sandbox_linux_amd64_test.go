//go:build linux && amd64

package wazy

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	goruntime "runtime"
	"syscall"
	"testing"
	"unsafe"

	"golang.org/x/sys/unix"

	"github.com/samyfodil/wazy/api"
	"github.com/samyfodil/wazy/internal/platform"
	"github.com/samyfodil/wazy/internal/testing/require"
)

// sandboxedChildEnv says that the test binary is the child of TestPackedCodeSegments_sandboxed.
const sandboxedChildEnv = "WAZY_TEST_SANDBOXED_CHILD"

// forbidFileCalls puts a seccomp filter on every thread of the process that kills the process on a
// system call that makes, opens or sizes a file. It cannot be taken off.
func forbidFileCalls() error {
	// The filter comes from this thread, which needs no_new_privs for it.
	goruntime.LockOSThread()
	if err := unix.Prctl(unix.PR_SET_NO_NEW_PRIVS, 1, 0, 0, 0); err != nil {
		return err
	}
	const (
		load   = 0x20 // BPF_LD | BPF_W | BPF_ABS
		jumpEq = 0x15 // BPF_JMP | BPF_JEQ | BPF_K
		ret    = 0x06 // BPF_RET | BPF_K
	)
	prog := []unix.SockFilter{
		{Code: load, K: 4}, // the architecture
		{Code: jumpEq, Jt: 1, K: unix.AUDIT_ARCH_X86_64},
		{Code: ret, K: unix.SECCOMP_RET_KILL_PROCESS},
		{Code: load, K: 0}, // the system call
	}
	for _, nr := range []uint32{
		unix.SYS_MEMFD_CREATE, unix.SYS_MEMFD_SECRET, unix.SYS_FTRUNCATE, unix.SYS_TRUNCATE, unix.SYS_FALLOCATE,
		unix.SYS_OPEN, unix.SYS_OPENAT, unix.SYS_OPENAT2, unix.SYS_CREAT, unix.SYS_SHMGET,
	} {
		prog = append(prog, unix.SockFilter{Code: jumpEq, Jf: 1, K: nr}, unix.SockFilter{Code: ret, K: unix.SECCOMP_RET_KILL_PROCESS})
	}
	prog = append(prog, unix.SockFilter{Code: ret, K: unix.SECCOMP_RET_ALLOW})
	fprog := unix.SockFprog{Len: uint16(len(prog)), Filter: &prog[0]}
	if _, _, errno := unix.RawSyscall(unix.SYS_SECCOMP, unix.SECCOMP_SET_MODE_FILTER, unix.SECCOMP_FILTER_FLAG_TSYNC, uintptr(unsafe.Pointer(&fprog))); errno != 0 {
		return errno
	}
	return nil
}

// A process that makes its runtime and then forbids itself to make, open or size a file goes on
// compiling: code that outgrows its regions gets new ones, and a region that empties is released.
// Such a process is an embedder's sandbox for one guest; a system call it forbids kills it.
func TestPackedCodeSegments_sandboxed(t *testing.T) {
	if os.Getenv(sandboxedChildEnv) != "" {
		sandboxedChild(t)
		return
	}
	exe, err := os.Executable()
	require.NoError(t, err)
	cmd := exec.Command(exe, "-test.run=^TestPackedCodeSegments_sandboxed$", "-test.v")
	cmd.Env = append(os.Environ(), sandboxedChildEnv+"=1")
	out, err := cmd.CombinedOutput()
	if bytes.Contains(out, []byte("SANDBOXED-SKIP")) {
		t.Skipf("%s", out)
	}
	// The child ends with a call the filter forbids, which shows that the filter was in force.
	var exit *exec.ExitError
	if !bytes.Contains(out, []byte("SANDBOXED-OK")) || !errors.As(err, &exit) ||
		!exit.Sys().(syscall.WaitStatus).Signaled() || exit.Sys().(syscall.WaitStatus).Signal() != syscall.SIGSYS {
		t.Fatalf("the sandboxed child: %v\n%s", err, out)
	}
}

func sandboxedChild(t *testing.T) {
	ctx := context.Background()
	r := NewRuntimeWithConfig(ctx, NewRuntimeConfigCompiler().WithMemoryGuardPages(true).
		WithCoreFeatures(api.CoreFeaturesV2|api.CoreFeatureTailCall))
	if _, regions := PackedCodeSegments(); regions == 0 {
		fmt.Println("SANDBOXED-SKIP: no code segment is packed here")
		return
	}
	// As a sandbox does that lets its guest write so much to a disk file and no more.
	signal.Ignore(syscall.SIGXFSZ)
	require.NoError(t, unix.Setrlimit(unix.RLIMIT_FSIZE, &unix.Rlimit{Cur: 1 << 20, Max: 1 << 20}))
	if err := forbidFileCalls(); err != nil {
		fmt.Println("SANDBOXED-SKIP: no seccomp filter:", err)
		return
	}

	// Modules compile and run.
	h := newHopChain(t, ctx, r, 16, 16, true)
	got, want := h.run(t, ctx, 16, 1000, 7, 0x9e3779b97f4a7c15, true)
	require.Equal(t, want, got)

	// Three regions of code and more, twice: the second time in the places the first left.
	const size = platform.PackedCodeSegmentMax
	_, regions := PackedCodeSegments()
	for round := 0; round < 2; round++ {
		var codes [][]byte
		for i := 0; ; i++ {
			code, w, err := platform.AllocCodeSegment(size)
			require.NoError(t, err)
			require.True(t, platform.IsPackedCodeSegment(code))
			w[0], w[size-1] = byte(i), byte(i+round)
			codes = append(codes, code)
			if _, now := PackedCodeSegments(); now >= regions+3 {
				break
			}
		}
		for i, code := range codes {
			require.Equal(t, byte(i), code[0])
			require.Equal(t, byte(i+round), code[size-1])
			require.NoError(t, platform.MunmapCodeSegment(code))
		}
		_, now := PackedCodeSegments()
		require.True(t, now <= regions, "%d regions after the code of %d is freed", now, regions+3)
	}

	// And the modules compiled before still run.
	got, want = h.run(t, ctx, 17, 1000, 9, 0x9e3779b97f4a7c15, true)
	require.Equal(t, want, got)

	fmt.Println("SANDBOXED-OK")
	_, _ = unix.MemfdCreate("forbidden", 0)
	fmt.Println("SANDBOXED-FILTER-NOT-IN-FORCE")
	syscall.Exit(3)
}
