package frontend

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/samyfodil/wazy/api"
	"github.com/samyfodil/wazy/internal/engine/native/nativeapi"
	"github.com/samyfodil/wazy/internal/engine/native/ssa"
	"github.com/samyfodil/wazy/internal/testing/require"
	"github.com/samyfodil/wazy/internal/wasm/binary"
)

// TestCompiler_importedGuardedMemoryBase pins where a function takes the base of an imported memory
// from: the importer's own module context when the memory is a guarded one, in one load, and the
// MemoryInstance otherwise, whose pointer is a load of its own.
func TestCompiler_importedGuardedMemoryBase(t *testing.T) {
	bin, err := os.ReadFile("../../../../testdata/tail_chain_block.wasm")
	require.NoError(t, err)
	features := api.CoreFeaturesV2 | api.CoreFeatureTailCall
	m, err := binary.DecodeModule(bin, features, 4, false, 0, false, false)
	require.NoError(t, err)
	require.NoError(t, m.Validate(features))
	for _, guard := range []bool{true, false} {
		t.Run(fmt.Sprintf("guard pages %v", guard), func(t *testing.T) {
			b := ssa.NewBuilder()
			offset := nativeapi.NewModuleContextOffsetData(m, false)
			fc := NewFrontendCompiler(m, b, &offset, false, false).WithGuardPages(guard)
			// The first function: memory work and a tail call through the table.
			code := &m.CodeSection[0]
			fc.Init(0, m.FunctionSection[0], &m.TypeSection[m.FunctionSection[0]], code.LocalTypes, code.Body, false, 0)
			fc.LowerToSSA()
			b.RunPasses()
			// v1 is the module context.
			text := fc.formatBuilder()
			record := offset.MemoryOffset(0)
			require.Equal(t, record+16, offset.ImportedGuardedMemoryBaseOffset(0))
			inContext := strings.Count(text, fmt.Sprintf("Load v1, %#x\n", uint32(record+16)))
			instance := strings.Count(text, fmt.Sprintf("Load v1, %#x\n", uint32(record)))
			if guard {
				require.Equal(t, 1, inContext, text)
				require.Equal(t, 0, instance, text)
			} else {
				require.Equal(t, 0, inContext, text)
				require.True(t, instance > 0, text)
			}
		})
	}
}
