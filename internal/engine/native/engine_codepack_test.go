package native

import (
	"context"
	"testing"

	"github.com/samyfodil/wazy/internal/platform"
	"github.com/samyfodil/wazy/internal/testing/require"
	"github.com/samyfodil/wazy/internal/wasm"
)

// The code of a small module, and its entry preambles, are packed segments (see
// platform.AllocCodeSegment) for as long as the module has them: its code does not begin a page of
// its own, which is what makes many small modules that call each other slow.
func TestEngine_CompileModule_packsSmallCode(t *testing.T) {
	if !platform.CompilerSupported() {
		t.Skip()
	}
	probe, _, err := platform.AllocCodeSegment(1)
	require.NoError(t, err)
	packs := platform.IsPackedCodeSegment(probe)
	require.NoError(t, platform.MunmapCodeSegment(probe))
	if !packs {
		// Off after the first region could not be mapped, which is not a failure; on, the
		// segment had to be a packed one.
		require.False(t, platform.PacksCodeSegment(1), "code segments are packed here, and one of a byte was not")
		t.Skip("no packed code segments here")
	}

	ctx := context.Background()
	e := NewEngine(ctx, 0, nil).(*engine)
	ff := fakeFinalizer{}
	e.setFinalizer = ff.setFinalizer

	var all [][]byte
	for i := 0; i < 3; i++ {
		m := &wasm.Module{
			TypeSection:     []wasm.FunctionType{{}},
			FunctionSection: []wasm.Index{0, 0},
			// The functions call each other, so neither is copied into the other: the calls are
			// resolved in the code after it is copied, which must happen where the code is
			// writable too.
			CodeSection: []wasm.Code{
				{Body: []byte{wasm.OpcodeCall, 1, wasm.OpcodeEnd}},
				{Body: []byte{wasm.OpcodeCall, 0, wasm.OpcodeEnd}},
			},
			ExportSection: []wasm.Export{{Name: "f", Type: wasm.ExternTypeFunc, Index: 0}},
			ID:            wasm.ModuleID{byte(i + 1)},
		}
		m.BuildMemoryDefinitions()
		require.NoError(t, e.CompileModule(ctx, m, nil))
		cm := e.compiledModules[m.ID].compiledModule
		require.True(t, len(cm.executable) > 0 && len(cm.executable) <= platform.PackedCodeSegmentMax)
		require.True(t, platform.IsPackedCodeSegment(cm.executable))
		require.True(t, len(cm.entryPreambles) > 0)
		require.True(t, platform.IsPackedCodeSegment(cm.entryPreambles))
		all = append(all, cm.executable, cm.entryPreambles)
	}
	segments, _ := platform.PackedCodeSegments()
	require.True(t, segments >= len(all))

	// The code goes with the module.
	require.Equal(t, 3, len(ff))
	for k, v := range ff {
		v(k)
	}
	for _, code := range all {
		require.False(t, platform.IsPackedCodeSegment(code))
	}
}
