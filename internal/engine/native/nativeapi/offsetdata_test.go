package nativeapi

import (
	"testing"

	"github.com/samyfodil/wazy/internal/testing/require"
	"github.com/samyfodil/wazy/internal/wasm"
)

func TestNewModuleContextOffsetData(t *testing.T) {
	for _, tc := range []struct {
		name         string
		m            *wasm.Module
		withListener bool
		exp          ModuleContextOffsetData
	}{
		{
			name: "empty",
			m:    &wasm.Module{},
			exp: ModuleContextOffsetData{
				MemoriesBegin:                       -1,
				ImportedFunctionsBegin:              -1,
				GlobalsBegin:                        -1,
				TypeIDsBegin:                        -1,
				TablesBegin:                         -1,
				TagsBegin:                           -1,
				BeforeListenerTrampolines1stElement: -1,
				AfterListenerTrampolines1stElement:  -1,
				DataInstances1stElement:             8,
				ElementInstances1stElement:          16,
				TotalSize:                           32, // 16 byte alignment.
			},
		},
		{
			name: "local mem",
			m:    &wasm.Module{MemorySection: []wasm.Memory{{}}},
			exp: ModuleContextOffsetData{
				MemoriesBegin:                       8,
				ImportedFunctionsBegin:              -1,
				GlobalsBegin:                        -1,
				TypeIDsBegin:                        -1,
				TablesBegin:                         -1,
				TagsBegin:                           -1,
				BeforeListenerTrampolines1stElement: -1,
				AfterListenerTrampolines1stElement:  -1,
				DataInstances1stElement:             32,
				ElementInstances1stElement:          40,
				TotalSize:                           48, // 16 byte alignment.
			},
		},
		{
			name: "imported mem",
			m:    &wasm.Module{ImportMemoryCount: 1},
			exp: ModuleContextOffsetData{
				MemoriesBegin:                       8,
				ImportedFunctionsBegin:              -1,
				GlobalsBegin:                        -1,
				TypeIDsBegin:                        -1,
				TablesBegin:                         -1,
				TagsBegin:                           -1,
				BeforeListenerTrampolines1stElement: -1,
				AfterListenerTrampolines1stElement:  -1,
				DataInstances1stElement:             32,
				ElementInstances1stElement:          40,
				TotalSize:                           48, // 16 byte alignment.
			},
		},
		{
			name: "imported func",
			m:    &wasm.Module{ImportFunctionCount: 10},
			exp: ModuleContextOffsetData{
				MemoriesBegin:                       -1,
				ImportedFunctionsBegin:              8,
				GlobalsBegin:                        -1,
				TypeIDsBegin:                        -1,
				TablesBegin:                         -1,
				TagsBegin:                           -1,
				BeforeListenerTrampolines1stElement: -1,
				AfterListenerTrampolines1stElement:  -1,
				DataInstances1stElement:             10*FunctionInstanceSize + 8,
				ElementInstances1stElement:          10*FunctionInstanceSize + 16,
				TotalSize:                           int(align16(Offset(10*FunctionInstanceSize + 24))),
			},
		},
		{
			name: "imported func/mem",
			m:    &wasm.Module{ImportMemoryCount: 1, ImportFunctionCount: 10},
			exp: ModuleContextOffsetData{
				MemoriesBegin:                       8,
				ImportedFunctionsBegin:              32,
				GlobalsBegin:                        -1,
				TypeIDsBegin:                        -1,
				TablesBegin:                         -1,
				TagsBegin:                           -1,
				BeforeListenerTrampolines1stElement: -1,
				AfterListenerTrampolines1stElement:  -1,
				DataInstances1stElement:             10*FunctionInstanceSize + 32,
				ElementInstances1stElement:          10*FunctionInstanceSize + 40,
				TotalSize:                           int(align16(Offset(10*FunctionInstanceSize + 48))),
			},
		},
		{
			name: "local mem / imported func / globals / tables",
			m: &wasm.Module{
				ImportGlobalCount:   10,
				ImportFunctionCount: 10,
				ImportTableCount:    5,
				TableSection:        make([]wasm.Table, 10),
				MemorySection:       []wasm.Memory{{}},
				GlobalSection:       make([]wasm.Global, 20),
			},
			exp: ModuleContextOffsetData{
				MemoriesBegin:          8,
				ImportedFunctionsBegin: 32,
				// Align to 16 bytes for globals.
				GlobalsBegin:                        32 + 10*FunctionInstanceSize,
				TablesBegin:                         32 + 10*FunctionInstanceSize + 16*30,
				TagsBegin:                           -1,
				BeforeListenerTrampolines1stElement: -1,
				AfterListenerTrampolines1stElement:  -1,
				DataInstances1stElement:             32 + 10*FunctionInstanceSize + 16*30 + 8*15,
				ElementInstances1stElement:          32 + 10*FunctionInstanceSize + 16*30 + 8*15 + 8,
				// No type, so no type ID.
				TypeIDsBegin: 32 + 10*FunctionInstanceSize + 16*30 + 8*15 + 16,
				TotalSize:    int(align16(Offset(32 + 10*FunctionInstanceSize + 16*30 + 8*15 + 16))),
			},
		},
		{
			name: "local mem / imported func / globals / tables / listener",
			m: &wasm.Module{
				TypeSection:         make([]wasm.FunctionType, 5),
				ImportGlobalCount:   10,
				ImportFunctionCount: 10,
				ImportTableCount:    5,
				TableSection:        make([]wasm.Table, 10),
				MemorySection:       []wasm.Memory{{}},
				GlobalSection:       make([]wasm.Global, 20),
			},
			withListener: true,
			exp: ModuleContextOffsetData{
				MemoriesBegin:          8,
				ImportedFunctionsBegin: 32,
				// Align to 16 bytes for globals.
				GlobalsBegin:                        32 + 10*FunctionInstanceSize,
				TablesBegin:                         32 + 10*FunctionInstanceSize + 16*30,
				TagsBegin:                           -1,
				BeforeListenerTrampolines1stElement: 32 + 10*FunctionInstanceSize + 16*30 + 8*15,
				AfterListenerTrampolines1stElement:  32 + 10*FunctionInstanceSize + 16*30 + 8*15 + 8,
				DataInstances1stElement:             32 + 10*FunctionInstanceSize + 16*30 + 8*15 + 16,
				ElementInstances1stElement:          32 + 10*FunctionInstanceSize + 16*30 + 8*15 + 24,
				// Four bytes for each of the five types, to a multiple of eight.
				TypeIDsBegin: 32 + 10*FunctionInstanceSize + 16*30 + 8*15 + 32,
				TotalSize:    int(align16(Offset(32 + 10*FunctionInstanceSize + 16*30 + 8*15 + 32 + 24))),
			},
		},
		{
			// A block of translated code: one function of the one type, with an imported memory, an
			// imported table and one global.
			name: "one type / one global / imported mem / imported table",
			m: &wasm.Module{
				TypeSection:       make([]wasm.FunctionType, 1),
				ImportMemoryCount: 1,
				ImportTableCount:  1,
				GlobalSection:     make([]wasm.Global, 1),
			},
			exp: ModuleContextOffsetData{
				MemoriesBegin:                       8,
				ImportedFunctionsBegin:              -1,
				GlobalsBegin:                        32,
				TablesBegin:                         48,
				TagsBegin:                           -1,
				BeforeListenerTrampolines1stElement: -1,
				AfterListenerTrampolines1stElement:  -1,
				DataInstances1stElement:             56,
				ElementInstances1stElement:          64,
				TypeIDsBegin:                        72,
				TotalSize:                           80,
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := NewModuleContextOffsetData(tc.m, tc.withListener)
			require.Equal(t, tc.exp, got)
		})
	}
}

// The ID of each type has four bytes of its own in the module context, and the last one is inside it.
func TestModuleContextOffsetData_TypeIDOffset(t *testing.T) {
	for _, types := range []int{1, 2, 3, 4, 5, 100, 1001} {
		m := &wasm.Module{
			TypeSection:   make([]wasm.FunctionType, types),
			TableSection:  make([]wasm.Table, 1),
			GlobalSection: make([]wasm.Global, 3),
		}
		for _, withListener := range []bool{false, true} {
			o := NewModuleContextOffsetData(m, withListener)
			require.True(t, o.TypeIDsBegin >= o.ElementInstances1stElement+8)
			require.Equal(t, 0, int(o.TypeIDsBegin%4))
			for i := 0; i < types; i++ {
				require.Equal(t, o.TypeIDsBegin+Offset(4*i), o.TypeIDOffset(wasm.Index(i)))
			}
			require.True(t, int(o.TypeIDOffset(wasm.Index(types-1)))+4 <= o.TotalSize)
			require.True(t, o.TotalSize-int(o.TypeIDsBegin) < 4*types+16)
		}
	}
}
