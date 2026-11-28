package backend_test

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"strings"
	"testing"

	"github.com/samyfodil/wazy/api"
	"github.com/samyfodil/wazy/internal/engine/native/backend"
	"github.com/samyfodil/wazy/internal/engine/native/frontend"
	"github.com/samyfodil/wazy/internal/engine/native/nativeapi"
	"github.com/samyfodil/wazy/internal/engine/native/ssa"
	"github.com/samyfodil/wazy/internal/testing/require"
	"github.com/samyfodil/wazy/internal/wasm"
	"github.com/samyfodil/wazy/internal/wasm/binary"
)

// TestStackCheckOfTailCalls pins which functions of testdata/tail_chain_block.wat (see TestTailChain in
// the root package) start with a stack check: one whose only calls are tail calls with everything in
// registers needs none, as a leaf does, and one that calls anything that returns, or passes a tail
// call's arguments on the stack, keeps it.
func TestStackCheckOfTailCalls(t *testing.T) {
	if runtime.GOARCH != "amd64" {
		t.Skip("the arm64 backend checks in every function that has a tail call")
	}
	bin, err := os.ReadFile("../../../../testdata/tail_chain_block.wasm")
	require.NoError(t, err)
	features := api.CoreFeaturesV2 | api.CoreFeatureTailCall
	m, err := binary.DecodeModule(bin, features, 4, false, 0, false, false)
	require.NoError(t, err)
	require.NoError(t, m.Validate(features))
	// The check is the one place that calls the stack-growing trampoline.
	growCall := fmt.Sprintf("callq *%d(%%rax)", nativeapi.ExecutionContextOffsetStackGrowCallTrampolineAddress)
	for _, tc := range []struct {
		name  string
		index wasm.Index
		check bool
	}{
		{name: "memory work and a tail call through the table", index: 0},
		{name: "a call that returns, then a tail call", index: 2, check: true},
		{name: "a tail call with arguments on the stack", index: 3, check: true},
		{name: "tail calls with and without arguments on the stack", index: 4, check: true},
		{name: "memory.grow, then a tail call", index: 5, check: true},
		{name: "a loop, then a tail call", index: 6},
		{name: "a tail call to a named function", index: 7},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ssab := ssa.NewBuilder()
			offset := nativeapi.NewModuleContextOffsetData(m, false)
			fc := frontend.NewFrontendCompiler(m, ssab, &offset, false, false).WithGuardPages(true)
			fc.SetInlineLeaves(false)
			be := backend.NewCompiler(context.Background(), newMachine(), ssab)
			code := &m.CodeSection[tc.index]
			typeIndex := m.FunctionSection[tc.index]
			fc.Init(tc.index, typeIndex, &m.TypeSection[typeIndex], code.LocalTypes, code.Body, false, 0)
			fc.LowerToSSA()
			ssab.RunPasses()
			be.Lower()
			be.RegAlloc()
			require.NoError(t, be.Finalize(context.Background()))
			text := be.Format()
			require.Equal(t, tc.check, strings.Contains(text, growCall), text)
		})
	}
}

// TestIndirectCallThroughR11 pins which register an indirect call calls through: r11, which the address
// is moved to before the arguments are, unless the callee takes an argument there.
func TestIndirectCallThroughR11(t *testing.T) {
	if runtime.GOARCH != "amd64" {
		t.Skip()
	}
	features := api.CoreFeaturesV2 | api.CoreFeatureTailCall
	for _, tc := range []struct {
		name, file string
		index      wasm.Index
		r11        bool
	}{
		{name: "four parameters", file: "tail_chain_kernel.wasm", index: 1, r11: true},
		{name: "seven integer parameters: the last is in r11", file: "tail_call_r11.wasm", index: 13},
		{name: "eight integer parameters: the seventh is in r11", file: "tail_call_r11.wasm", index: 14},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bin, err := os.ReadFile("../../../../testdata/" + tc.file)
			require.NoError(t, err)
			m, err := binary.DecodeModule(bin, features, 4, false, 0, false, false)
			require.NoError(t, err)
			require.NoError(t, m.Validate(features))
			ssab := ssa.NewBuilder()
			offset := nativeapi.NewModuleContextOffsetData(m, false)
			fc := frontend.NewFrontendCompiler(m, ssab, &offset, false, false)
			be := backend.NewCompiler(context.Background(), newMachine(), ssab)
			code := &m.CodeSection[tc.index]
			typeIndex := m.FunctionSection[tc.index]
			fc.Init(tc.index, typeIndex, &m.TypeSection[typeIndex], code.LocalTypes, code.Body, false, 0)
			fc.LowerToSSA()
			ssab.RunPasses()
			be.Lower()
			be.RegAlloc()
			require.NoError(t, be.Finalize(context.Background()))
			text := be.Format()
			require.Equal(t, 1, strings.Count(text, "callq *%"), text)
			require.Equal(t, tc.r11, strings.Contains(text, "callq *%r11\n"), text)
		})
	}
}
