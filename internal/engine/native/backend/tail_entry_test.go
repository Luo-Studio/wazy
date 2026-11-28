package backend_test

import (
	"context"
	"fmt"
	"os"
	"regexp"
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

var contextLoad = regexp.MustCompile(`^\tmovq 8\(%(\w+)\), %(\w+)$`)

// TestIndirectCallContextFirst pins how an indirect call hands the callee its module context: read from
// the function instance and in rbx, the register the callee takes it in, with no stop on the stack between
// the two. The callee waits on it for everything it reads through it, the base of its memory first.
func TestIndirectCallContextFirst(t *testing.T) {
	if runtime.GOARCH != "amd64" {
		t.Skip()
	}
	features := api.CoreFeaturesV2 | api.CoreFeatureTailCall
	for _, tc := range []struct {
		name, file string
		index      wasm.Index
		guard      bool
	}{
		{name: "a call", file: "tail_chain_kernel.wasm", index: 1},
		{name: "a call below frames of its own", file: "tail_chain_kernel.wasm", index: 2},
		{name: "a tail call", file: "tail_chain_kernel.wasm", index: 0},
		{name: "a tail call, the memory imported", file: "tail_chain_block.wasm", index: 0, guard: true},
		{name: "a tail call after a call that returns", file: "tail_chain_block.wasm", index: 2, guard: true},
		{name: "a tail call after a loop", file: "tail_chain_block.wasm", index: 6, guard: true},
		{name: "a tail call with values waiting on the stack", file: "tail_call_r11.wasm", index: 16},
		{name: "a call with values waiting on the stack", file: "tail_call_r11.wasm", index: 17},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bin, err := os.ReadFile("../../../../testdata/" + tc.file)
			require.NoError(t, err)
			m, err := binary.DecodeModule(bin, features, 4, false, 0, false, false)
			require.NoError(t, err)
			require.NoError(t, m.Validate(features))
			ssab := ssa.NewBuilder()
			offset := nativeapi.NewModuleContextOffsetData(m, false)
			fc := frontend.NewFrontendCompiler(m, ssab, &offset, false, false).WithGuardPages(tc.guard)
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
			// The function instance's fields are the code's address, then the module context: the load of
			// the context is the one from offset 8 of the register the address was just read from.
			lines := strings.Split(text, "\n")
			var found int
			for i, l := range lines {
				ctx := contextLoad.FindStringSubmatch(l)
				if ctx == nil {
					continue
				}
				var afterAddress bool
				for j := i - 1; j >= 0 && j >= i-4; j-- {
					afterAddress = afterAddress || strings.HasPrefix(lines[j], "\tmovq (%"+ctx[1]+"), %")
				}
				if !afterAddress {
					continue
				}
				found++
				if ctx[2] != "rbx" {
					// Loaded into another register: then moved to rbx from there, not by way of the stack.
					require.Equal(t, "\tmovq %"+ctx[2]+", %rbx", lines[i+1], text)
				}
			}
			require.Equal(t, 1, found, text)
		})
	}
}
