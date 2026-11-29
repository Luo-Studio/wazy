package native

import (
	"context"
	"encoding/binary"
	"runtime"
	"strconv"
	"testing"
	"unsafe"

	"github.com/samyfodil/wazy/api"
	"github.com/samyfodil/wazy/internal/engine/native/nativeapi"
	"github.com/samyfodil/wazy/internal/testing/require"
	"github.com/samyfodil/wazy/internal/wasm"
)

func TestModuleEngine_setupOpaque(t *testing.T) {
	const importedGlobalBegin = 99
	for i, tc := range []struct {
		offset nativeapi.ModuleContextOffsetData
		m      *wasm.ModuleInstance
	}{
		{
			offset: nativeapi.ModuleContextOffsetData{
				MemoriesBegin:                       10,
				ImportedFunctionsBegin:              -1,
				TablesBegin:                         -1,
				BeforeListenerTrampolines1stElement: -1,
				AfterListenerTrampolines1stElement:  -1,
				GlobalsBegin:                        -1,
			},
			m: &wasm.ModuleInstance{
				Memories: []*wasm.MemoryInstance{{Buffer: make([]byte, 0xff)}},
				Source:   &wasm.Module{},
			},
		},
		{
			offset: nativeapi.ModuleContextOffsetData{
				MemoriesBegin:                       30,
				GlobalsBegin:                        -1,
				TablesBegin:                         -1,
				BeforeListenerTrampolines1stElement: -1,
				AfterListenerTrampolines1stElement:  -1,
				ImportedFunctionsBegin:              -1,
			},
			m: &wasm.ModuleInstance{
				Memories: []*wasm.MemoryInstance{{Buffer: make([]byte, 0xff)}},
				Source:   &wasm.Module{ImportMemoryCount: 1},
			},
		},
		{
			offset: nativeapi.ModuleContextOffsetData{
				MemoriesBegin:                       -1,
				ImportedFunctionsBegin:              -1,
				GlobalsBegin:                        30,
				TypeIDsBegin:                        400,
				TablesBegin:                         100,
				BeforeListenerTrampolines1stElement: 200,
				AfterListenerTrampolines1stElement:  208,
			},
			m: &wasm.ModuleInstance{
				Globals: []*wasm.GlobalInstance{
					{
						Me: &moduleEngine{
							parent: &compiledModule{offsets: nativeapi.ModuleContextOffsetData{GlobalsBegin: importedGlobalBegin}},
							opaque: make([]byte, 1000),
						},
					},
					{},
					{Val: 1},
					{Val: 1, ValHi: 1230},
				},
				Tables:  []*wasm.TableInstance{{}, {}, {}},
				TypeIDs: make([]wasm.FunctionTypeID, 50),
				Source:  &wasm.Module{ImportGlobalCount: 1},
			},
		},
	} {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			tc.offset.TotalSize = 1000 // arbitrary large number to ensure we don't panic.
			m := &moduleEngine{
				parent: &compiledModule{
					offsets:                   tc.offset,
					listenerBeforeTrampolines: make([]*byte, 100),
					listenerAfterTrampolines:  make([]*byte, 200),
				},
				module: tc.m,
				opaque: make([]byte, tc.offset.TotalSize),
			}
			m.setupOpaque()

			if tc.offset.MemoriesBegin >= 0 && tc.m.Source.ImportMemoryCount == 0 {
				actualPtr := uintptr(binary.LittleEndian.Uint64(m.opaque[tc.offset.MemoriesBegin:]))
				expPtr := uintptr(unsafe.Pointer(&tc.m.Memories[0].Buffer[0]))
				require.Equal(t, expPtr, actualPtr)
				actualLen := int(binary.LittleEndian.Uint64(m.opaque[tc.offset.MemoriesBegin+8:]))
				expLen := len(tc.m.Memories[0].Buffer)
				require.Equal(t, expLen, actualLen)
			}
			if tc.offset.MemoriesBegin >= 0 && tc.m.Source.ImportMemoryCount > 0 {
				imported := &moduleEngine{
					opaque: []byte{1, 2, 3},
					module: &wasm.ModuleInstance{Memories: []*wasm.MemoryInstance{tc.m.Memories[0]}, Source: &wasm.Module{}},
					parent: &compiledModule{offsets: nativeapi.ModuleContextOffsetData{MemoriesBegin: -1}},
				}
				imported.opaquePtr = &imported.opaque[0]
				m.ResolveImportedMemory(0, 0, imported)

				actualPtr := uintptr(binary.LittleEndian.Uint64(m.opaque[tc.offset.MemoriesBegin:]))
				expPtr := uintptr(unsafe.Pointer(tc.m.Memories[0]))
				require.Equal(t, expPtr, actualPtr)

				actualOpaquePtr := uintptr(binary.LittleEndian.Uint64(m.opaque[tc.offset.MemoriesBegin+8:]))
				require.Equal(t, uintptr(unsafe.Pointer(imported.opaquePtr)), actualOpaquePtr)
				runtime.KeepAlive(imported)
			}
			if tc.offset.GlobalsBegin >= 0 {
				for i, g := range tc.m.Globals {
					if i < int(tc.m.Source.ImportGlobalCount) {
						actualPtr := uintptr(binary.LittleEndian.Uint64(m.opaque[int(tc.offset.GlobalsBegin)+16*i:]))
						imported := g.Me.(*moduleEngine)
						expPtr := uintptr(unsafe.Pointer(&imported.opaque[importedGlobalBegin]))
						require.Equal(t, expPtr, actualPtr)
					} else {
						actual := binary.LittleEndian.Uint64(m.opaque[int(tc.offset.GlobalsBegin)+16*i:])
						actualHi := binary.LittleEndian.Uint64(m.opaque[int(tc.offset.GlobalsBegin)+16*i+8:])
						require.Equal(t, g.Val, actual)
						require.Equal(t, g.ValHi, actualHi)
					}
				}
			}
			if tc.offset.TablesBegin >= 0 {
				for i, id := range tc.m.TypeIDs {
					require.Equal(t, uint32(id), binary.LittleEndian.Uint32(m.opaque[int(tc.offset.TypeIDOffset(wasm.Index(i))):]))
				}

				for i, table := range tc.m.Tables {
					actualPtr := uintptr(binary.LittleEndian.Uint64(m.opaque[int(tc.offset.TablesBegin)+8*i:]))
					expPtr := uintptr(unsafe.Pointer(table))
					require.Equal(t, expPtr, actualPtr)
				}
			}
			if tc.offset.BeforeListenerTrampolines1stElement >= 0 {
				actualPtr := uintptr(binary.LittleEndian.Uint64(m.opaque[int(tc.offset.BeforeListenerTrampolines1stElement):]))
				expPtr := uintptr(unsafe.Pointer(&m.parent.listenerBeforeTrampolines[0]))
				require.Equal(t, expPtr, actualPtr)
			}
			if tc.offset.AfterListenerTrampolines1stElement >= 0 {
				actualPtr := uintptr(binary.LittleEndian.Uint64(m.opaque[int(tc.offset.AfterListenerTrampolines1stElement):]))
				expPtr := uintptr(unsafe.Pointer(&m.parent.listenerAfterTrampolines[0]))
				require.Equal(t, expPtr, actualPtr)
			}
		})
	}
}

func TestModuleEngine_ResolveImportedFunction(t *testing.T) {
	var op1, op2 byte = 0xaa, 0xbb
	importing := &moduleEngine{
		opaquePtr: &op1,
		parent: &compiledModule{
			executables:     &executables{executable: make([]byte, 1000)},
			functionOffsets: []int{1, 5, 10},
		},
		module: &wasm.ModuleInstance{
			TypeIDs: []wasm.FunctionTypeID{0, 0, 0, 888, 111, 222, 333},
			Source:  &wasm.Module{FunctionSection: []wasm.Index{4, 5, 6}},
		},
	}
	imported := &moduleEngine{
		opaquePtr: &op2,
		parent: &compiledModule{
			executables:     &executables{executable: make([]byte, 1000)},
			functionOffsets: []int{50, 4},
		},
		module: &wasm.ModuleInstance{
			TypeIDs: []wasm.FunctionTypeID{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 999},
			Source:  &wasm.Module{FunctionSection: []wasm.Index{10}},
		},
	}

	const begin = 5000
	m := &moduleEngine{
		opaque:            make([]byte, 10000),
		importedFunctions: make([]importedFunction, 4),
		parent: &compiledModule{offsets: nativeapi.ModuleContextOffsetData{
			ImportedFunctionsBegin: begin,
		}},
		module: importing.module,
	}

	m.ResolveImportedFunction(0, 4, 0, importing)
	m.ResolveImportedFunction(1, 3, 0, imported)
	m.ResolveImportedFunction(2, 6, 2, importing)
	m.ResolveImportedFunction(3, 5, 1, importing)

	for i, tc := range []struct {
		index      int
		op         *byte
		executable *byte
		expTypeID  wasm.FunctionTypeID
	}{
		{index: 0, op: &op1, executable: &importing.parent.executable[1], expTypeID: 111},
		{index: 1, op: &op2, executable: &imported.parent.executable[50], expTypeID: 888},
		{index: 2, op: &op1, executable: &importing.parent.executable[10], expTypeID: 333},
		{index: 3, op: &op1, executable: &importing.parent.executable[5], expTypeID: 222},
	} {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			buf := m.opaque[begin+nativeapi.FunctionInstanceSize*tc.index:]
			actualExecutable := binary.LittleEndian.Uint64(buf)
			actualOpaquePtr := binary.LittleEndian.Uint64(buf[8:])
			actualTypeID := binary.LittleEndian.Uint64(buf[16:])
			expExecutable := uint64(uintptr(unsafe.Pointer(tc.executable)))
			expOpaquePtr := uint64(uintptr(unsafe.Pointer(tc.op)))
			require.Equal(t, expExecutable, actualExecutable)
			require.Equal(t, expOpaquePtr, actualOpaquePtr)
			require.Equal(t, uint64(tc.expTypeID), actualTypeID)
		})
	}
}

func TestModuleEngine_ResolveImportedFunction_recursive(t *testing.T) {
	var importingOp, importedOp byte = 0xaa, 0xbb
	imported := &moduleEngine{
		opaquePtr: &importedOp,
		parent: &compiledModule{
			executables:     &executables{executable: make([]byte, 50)},
			functionOffsets: []int{10},
		},
		module: &wasm.ModuleInstance{
			TypeIDs: []wasm.FunctionTypeID{111},
			Source:  &wasm.Module{FunctionSection: []wasm.Index{0}},
		},
	}
	importing := &moduleEngine{
		opaquePtr: &importingOp,
		parent: &compiledModule{
			executables:     &executables{executable: make([]byte, 1000)},
			functionOffsets: []int{500},
		},
		importedFunctions: []importedFunction{{me: imported, indexInModule: 0}},
		module: &wasm.ModuleInstance{
			TypeIDs: []wasm.FunctionTypeID{999, 222, 0},
			Source:  &wasm.Module{FunctionSection: []wasm.Index{1}},
		},
	}

	const begin = 5000
	m := &moduleEngine{
		opaque:            make([]byte, 10000),
		importedFunctions: make([]importedFunction, 4),
		parent: &compiledModule{offsets: nativeapi.ModuleContextOffsetData{
			ImportedFunctionsBegin: begin,
		}},
		module: importing.module,
	}

	m.ResolveImportedFunction(0, 0, 0, importing)
	m.ResolveImportedFunction(1, 1, 1, importing)

	for i, tc := range []struct {
		index      int
		op         *byte
		executable *byte
		expTypeID  wasm.FunctionTypeID
	}{
		{index: 0, op: &importedOp, executable: &imported.parent.executable[10], expTypeID: 999},
		{index: 1, op: &importingOp, executable: &importing.parent.executable[500], expTypeID: 222},
	} {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			buf := m.opaque[begin+nativeapi.FunctionInstanceSize*tc.index:]
			actualExecutable := binary.LittleEndian.Uint64(buf)
			actualOpaquePtr := binary.LittleEndian.Uint64(buf[8:])
			actualTypeID := binary.LittleEndian.Uint64(buf[16:])
			expExecutable := uint64(uintptr(unsafe.Pointer(tc.executable)))
			expOpaquePtr := uint64(uintptr(unsafe.Pointer(tc.op)))
			require.Equal(t, expExecutable, actualExecutable)
			require.Equal(t, expOpaquePtr, actualOpaquePtr)
			require.Equal(t, uint64(tc.expTypeID), actualTypeID)
		})
	}
}

func TestModuleEngine_ResolveImportedFunction_multilevel(t *testing.T) {
	var importingOp, midOp, originalOp byte = 0xaa, 0xbb, 0xcc
	original := &moduleEngine{
		opaquePtr: &originalOp,
		parent: &compiledModule{
			executables:     &executables{executable: make([]byte, 50)},
			functionOffsets: []int{10},
		},
		module: &wasm.ModuleInstance{
			TypeIDs: []wasm.FunctionTypeID{111},
			Source:  &wasm.Module{FunctionSection: []wasm.Index{0}},
		},
	}
	mid := &moduleEngine{
		opaquePtr: &midOp,
		parent: &compiledModule{
			executables:     &executables{executable: make([]byte, 50)},
			functionOffsets: []int{20},
		},
		importedFunctions: []importedFunction{{me: original, indexInModule: 0}},
		module: &wasm.ModuleInstance{
			TypeIDs: []wasm.FunctionTypeID{222},
			Source:  &wasm.Module{FunctionSection: []wasm.Index{0}},
		},
	}

	importing := &moduleEngine{
		opaquePtr: &importingOp,
		parent: &compiledModule{
			executables:     &executables{executable: make([]byte, 1000)},
			functionOffsets: []int{500},
		},
		importedFunctions: []importedFunction{
			{me: mid, indexInModule: 0},
			{me: mid, indexInModule: 1},
		},
		module: &wasm.ModuleInstance{
			TypeIDs: []wasm.FunctionTypeID{999, 333, 222},
			Source:  &wasm.Module{FunctionSection: []wasm.Index{1}},
		},
	}

	const begin = 5000
	m := &moduleEngine{
		opaque:            make([]byte, 10000),
		importedFunctions: make([]importedFunction, 4),
		parent: &compiledModule{offsets: nativeapi.ModuleContextOffsetData{
			ImportedFunctionsBegin: begin,
		}},
		module: importing.module,
	}

	m.ResolveImportedFunction(0, 0, 0, importing)
	m.ResolveImportedFunction(1, 1, 1, importing)
	m.ResolveImportedFunction(2, 2, 2, importing)

	for i, tc := range []struct {
		index               int
		op                  *byte
		executable          *byte
		expTypeID           wasm.FunctionTypeID
		expImportedFunction importedFunction
	}{
		{index: 0, op: &originalOp, executable: &original.parent.executable[10], expTypeID: 999, expImportedFunction: importedFunction{me: original, indexInModule: 0}},
		{index: 1, op: &midOp, executable: &mid.parent.executable[20], expTypeID: 333, expImportedFunction: importedFunction{me: mid, indexInModule: 1}},
		{index: 2, op: &importingOp, executable: &importing.parent.executable[500], expTypeID: 222, expImportedFunction: importedFunction{me: importing, indexInModule: 2}},
	} {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			buf := m.opaque[begin+nativeapi.FunctionInstanceSize*tc.index:]
			actualExecutable := binary.LittleEndian.Uint64(buf)
			actualOpaquePtr := binary.LittleEndian.Uint64(buf[8:])
			actualTypeID := binary.LittleEndian.Uint64(buf[16:])
			expExecutable := uint64(uintptr(unsafe.Pointer(tc.executable)))
			expOpaquePtr := uint64(uintptr(unsafe.Pointer(tc.op)))
			require.Equal(t, expExecutable, actualExecutable)
			require.Equal(t, expOpaquePtr, actualOpaquePtr)
			require.Equal(t, uint64(tc.expTypeID), actualTypeID)
			require.Equal(t, tc.expImportedFunction, m.importedFunctions[tc.index])
		})
	}
}

func TestModuleEngine_ResolveImportedMemory_reexported(t *testing.T) {
	m := &moduleEngine{
		parent: &compiledModule{offsets: nativeapi.ModuleContextOffsetData{
			MemoriesBegin: 50,
		}},
		opaque: make([]byte, 100),
	}

	importedME := &moduleEngine{
		parent: &compiledModule{offsets: nativeapi.ModuleContextOffsetData{
			MemoriesBegin: 1000,
		}},
		module: &wasm.ModuleInstance{Source: &wasm.Module{ImportMemoryCount: 1}},
		opaque: make([]byte, 2000),
	}
	binary.LittleEndian.PutUint64(importedME.opaque[1000:], 0x1234567890abcdef)
	binary.LittleEndian.PutUint64(importedME.opaque[1000+8:], 0xabcdef1234567890)

	m.ResolveImportedMemory(0, 0, importedME)
	require.Equal(t, uint64(0x1234567890abcdef), binary.LittleEndian.Uint64(m.opaque[50:]))
	require.Equal(t, uint64(0xabcdef1234567890), binary.LittleEndian.Uint64(m.opaque[50+8:]))
}

func Test_functionInstance_offsets(t *testing.T) {
	var fi functionInstance
	require.Equal(t, nativeapi.FunctionInstanceSize, int(unsafe.Sizeof(fi)))
	require.Equal(t, nativeapi.FunctionInstanceExecutableOffset, int(unsafe.Offsetof(fi.executable)))
	require.Equal(t, nativeapi.FunctionInstanceModuleContextOpaquePtrOffset, int(unsafe.Offsetof(fi.moduleContextOpaquePtr)))
	require.Equal(t, nativeapi.FunctionInstanceTypeIDOffset, int(unsafe.Offsetof(fi.typeID)))
	require.Equal(t, nativeapi.FunctionInstanceIndexInModuleOffset, int(unsafe.Offsetof(fi.indexInModule)))

	m := nativeapi.ModuleContextOffsetData{ImportedFunctionsBegin: 100}
	ptr, moduleCtx, typeID := m.ImportedFunctionOffset(10)
	require.Equal(t, 100+10*nativeapi.FunctionInstanceSize, int(ptr))
	require.Equal(t, moduleCtx, ptr+8)
	require.Equal(t, typeID, ptr+16)
}

func Test_newAlignedOpaque(t *testing.T) {
	for i := 0; i < 100; i++ {
		s := 16 * (i + 10)
		buf := newAlignedOpaque(s)
		require.Equal(t, s, len(buf))
		require.Equal(t, 0, int(uintptr(unsafe.Pointer(&buf[0]))&15))
	}
}

// Test_newModuleContext checks where a module context and its funcref records are in memory: the
// context is aligned as globals need it, the records end where it begins, and the record of slot 0
// shares a line of cache with the first 32 bytes of the context.
func Test_newModuleContext(t *testing.T) {
	const line = 64
	for _, funcrefs := range []int{0, 1, 2, 3, 100} {
		for i := 0; i < 50; i++ {
			size := 16 * (i + 1)
			opaque, records := newModuleContext(size, funcrefs)
			require.Equal(t, size, len(opaque))
			at := uintptr(unsafe.Pointer(&opaque[0]))
			require.Equal(t, 0, int(at%16))
			require.Equal(t, 32, int(at%line))
			require.Equal(t, funcrefs*nativeapi.FunctionInstanceSize, len(records))
			if funcrefs == 0 {
				continue
			}
			// The records are the memory right below the context, in the same allocation.
			require.Equal(t, at, uintptr(unsafe.Pointer(&records[0]))+uintptr(len(records)))
			m := &moduleEngine{opaque: opaque, opaquePtr: &opaque[0], funcrefs: records}
			for slot := 0; slot < funcrefs; slot++ {
				rec := m.funcrefRecord(uint32(slot))
				require.Equal(t, nativeapi.FunctionInstanceSize, len(rec))
				require.Equal(t, at-uintptr((slot+1)*nativeapi.FunctionInstanceSize), uintptr(unsafe.Pointer(&rec[0])))
			}
			rec := m.funcrefRecord(0)
			require.Equal(t, (at+31)/line, uintptr(unsafe.Pointer(&rec[0]))/line)
			// All of it is the collector's to keep while the context is reachable.
			for j := range records {
				records[j] = 0xa5
			}
			for j := range opaque {
				opaque[j] = 0x5a
			}
		}
	}
}

// TestModuleEngine_localFuncref checks the funcref of a local function: a record below the module
// context for a function that an export or an element segment names, the same one each time, with
// the function's code, context, type and index; and a node of the list for any other function, or
// when the engine was built without records.
func TestModuleEngine_localFuncref(t *testing.T) {
	src := &wasm.Module{
		ImportFunctionCount: 2,
		FunctionSection:     []wasm.Index{3, 1, 2, 0},
		ExportSection: []wasm.Export{
			{Type: wasm.ExternTypeFunc, Index: 4},
			{Type: wasm.ExternTypeFunc, Index: 2},
			{Type: wasm.ExternTypeFunc, Index: 1}, // An imported one has no slot.
		},
	}
	code := make([]byte, 400)
	cm := &compiledModule{module: src, executables: &executables{executable: code}, functionOffsets: []int{0, 100, 200, 300}}
	slots := cm.funcrefSlotsOf()
	require.Equal(t, 2, len(slots))
	inst := &wasm.ModuleInstance{Source: src, TypeIDs: []wasm.FunctionTypeID{70, 71, 72, 73}}

	check := func(t *testing.T, m *moduleEngine, funcIndex wasm.Index) *functionInstance {
		ref := m.FunctionInstanceReference(funcIndex)
		require.Equal(t, ref, m.FunctionInstanceReference(funcIndex))
		fi := nativeapi.PtrFromUintptr[functionInstance](uintptr(ref))
		local := funcIndex - src.ImportFunctionCount
		require.Equal(t, &code[cm.functionOffsets[local]], fi.executable)
		require.Equal(t, m.opaquePtr, fi.moduleContextOpaquePtr)
		require.Equal(t, inst.TypeIDs[src.FunctionSection[local]], fi.typeID)
		require.Equal(t, funcIndex, fi.indexInModule)
		require.Equal(t, inst.TypeIDs[src.FunctionSection[local]], m.TypeIDOfReference(ref))
		require.True(t, m.ReferencesInstance(ref))
		return fi
	}
	below := func(m *moduleEngine, fi *functionInstance) int {
		return int(uintptr(unsafe.Pointer(m.opaquePtr)) - uintptr(unsafe.Pointer(fi)))
	}

	t.Run("records", func(t *testing.T) {
		m := &moduleEngine{parent: cm, module: inst}
		m.opaque, m.funcrefs = newModuleContext(64, len(slots))
		m.opaquePtr = &m.opaque[0]
		for funcIndex, slot := range slots {
			fi := check(t, m, funcIndex)
			require.Equal(t, int(slot+1)*nativeapi.FunctionInstanceSize, below(m, fi))
		}
		// Function 3 is in no export: its funcref is a node of the list, elsewhere.
		fi := check(t, m, 3)
		if d := below(m, fi); d > 0 && d <= len(m.funcrefs) {
			t.Fatalf("the funcref of a function without a slot is %d bytes below the context", d)
		}
		runtime.KeepAlive(m)
	})
	t.Run("no records", func(t *testing.T) {
		m := &moduleEngine{parent: cm, module: inst, opaque: make([]byte, 64)}
		m.opaquePtr = &m.opaque[0]
		for funcIndex := wasm.Index(2); funcIndex < 6; funcIndex++ {
			check(t, m, funcIndex)
		}
		runtime.KeepAlive(m)
	})
}

// The engine of an instance has the records of the module's funcrefs right below its module context,
// and the context half way into a line of cache: an indirect call to the function of a module that is
// one function reads one line for the function's record and the head of its context. See
// newModuleContext.
func TestEngine_NewModuleEngine_funcrefBesideContext(t *testing.T) {
	ctx := context.Background()
	e := NewEngine(ctx, 0, nil).(*engine)
	m := &wasm.Module{
		TypeSection:     []wasm.FunctionType{{}},
		FunctionSection: []wasm.Index{0},
		CodeSection:     []wasm.Code{{Body: []byte{wasm.OpcodeEnd}}},
		ExportSection:   []wasm.Export{{Name: "f", Type: wasm.ExternTypeFunc, Index: 0}},
		TableSection:    make([]wasm.Table, 1),
		ID:              wasm.ModuleID{0xf1},
	}
	m.BuildMemoryDefinitions()
	require.NoError(t, e.CompileModule(ctx, m, nil))
	inst := &wasm.ModuleInstance{Source: m, TypeIDs: []wasm.FunctionTypeID{7}}
	me, err := e.NewModuleEngine(m, inst)
	require.NoError(t, err)
	eng := me.(*moduleEngine)

	at := uintptr(unsafe.Pointer(eng.opaquePtr))
	require.Equal(t, moduleContextLead, int(at%moduleContextLine))
	ref := eng.FunctionInstanceReference(0)
	require.Equal(t, at-nativeapi.FunctionInstanceSize, uintptr(ref))
	fi := nativeapi.PtrFromUintptr[functionInstance](uintptr(ref))
	require.Equal(t, eng.opaquePtr, fi.moduleContextOpaquePtr)
	require.Equal(t, &eng.parent.executable[eng.parent.functionOffsets[0]], fi.executable)
	require.Equal(t, wasm.FunctionTypeID(7), fi.typeID)

	// The type ID that the module's own indirect calls compare against is in the context.
	eng.setupOpaque()
	require.Equal(t, uint32(7), binary.LittleEndian.Uint32(eng.opaque[eng.parent.offsets.TypeIDOffset(0):]))
	runtime.KeepAlive(eng)
}

// A host module's funcrefs have records too, one for each function it exports: the list that serves
// a function without one is searched from its head for every reference taken.
func TestEngine_NewModuleEngine_hostModuleFuncrefs(t *testing.T) {
	ctx := context.Background()
	e := NewEngine(ctx, 0, nil).(*engine)
	fn := func(context.Context, []uint64) {}
	m, err := wasm.NewHostModule("env", []string{"a", "b", "c"}, map[string]*wasm.HostFunc{
		"a": {ExportName: "a", Code: wasm.Code{GoFunc: api.GoFunc(fn)}},
		"b": {ExportName: "b", Code: wasm.Code{GoFunc: api.GoFunc(fn)}},
		"c": {ExportName: "c", Code: wasm.Code{GoFunc: api.GoFunc(fn)}},
	}, nil, api.CoreFeaturesV2)
	require.NoError(t, err)
	m.ID = wasm.ModuleID{0xf2}
	require.NoError(t, e.CompileModule(ctx, m, nil))
	inst := &wasm.ModuleInstance{Source: m, TypeIDs: []wasm.FunctionTypeID{9}}
	me, err := e.NewModuleEngine(m, inst)
	require.NoError(t, err)
	eng := me.(*moduleEngine)
	require.Equal(t, 3*nativeapi.FunctionInstanceSize, len(eng.funcrefs))

	lo := uintptr(unsafe.Pointer(&eng.funcrefs[0]))
	seen := map[wasm.Reference]bool{}
	for funcIndex := wasm.Index(0); funcIndex < 3; funcIndex++ {
		ref := eng.FunctionInstanceReference(funcIndex)
		require.Equal(t, ref, eng.FunctionInstanceReference(funcIndex))
		require.False(t, seen[ref])
		seen[ref] = true
		require.True(t, uintptr(ref) >= lo && uintptr(ref) < lo+uintptr(len(eng.funcrefs)))
		fi := nativeapi.PtrFromUintptr[functionInstance](uintptr(ref))
		require.Equal(t, eng.opaquePtr, fi.moduleContextOpaquePtr)
		require.Equal(t, &eng.parent.executable[eng.parent.functionOffsets[funcIndex]], fi.executable)
		require.Equal(t, wasm.FunctionTypeID(9), fi.typeID)
		require.Equal(t, funcIndex, fi.indexInModule)
	}
	require.Nil(t, eng.localFunctionInstances.Load())
	runtime.KeepAlive(eng)
}
