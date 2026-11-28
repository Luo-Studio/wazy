//go:build linux && amd64 && !tinygo

package native

import (
	"testing"

	"github.com/samyfodil/wazy/internal/engine/native/nativeapi"
	"github.com/samyfodil/wazy/internal/platform"
	"github.com/samyfodil/wazy/internal/testing/require"
)

// TestGuardFaultStubOffsets pins the execution-context layout the guard fault
// stub (internal/platform/guardmem_linux_amd64.s) hard-codes to the real one.
func TestGuardFaultStubOffsets(t *testing.T) {
	require.Equal(t, nativeapi.ExecutionContextOffsetExitCodeOffset.I64(), int64(platform.GuardExecCtxExitCode))
	require.Equal(t, nativeapi.ExecutionContextOffsetOriginalFramePointer.I64(), int64(platform.GuardExecCtxOriginalFramePointer))
	require.Equal(t, nativeapi.ExecutionContextOffsetOriginalStackPointer.I64(), int64(platform.GuardExecCtxOriginalStackPointer))
	require.Equal(t, nativeapi.ExecutionContextOffsetGoCallReturnAddress.I64(), int64(platform.GuardExecCtxGoCallReturnAddress))
	require.Equal(t, nativeapi.ExecutionContextOffsetStackPointerBeforeGoCall.I64(), int64(platform.GuardExecCtxStackPointerBeforeGoCall))
	require.Equal(t, nativeapi.ExecutionContextOffsetFramePointerBeforeGoCall.I64(), int64(platform.GuardExecCtxFramePointerBeforeGoCall))
	require.Equal(t, int64(nativeapi.ExitCodeMemoryOutOfBounds), int64(platform.GuardExitCodeMemoryOutOfBounds))
	// The stub reloads execCtx from [RSP+0].
	execOff, _ := newMachine().EhCtxSlotOffsets()
	require.Equal(t, int64(0), execOff)
}
