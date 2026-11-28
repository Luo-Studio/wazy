package wazy

import (
	"context"
	_ "embed"
	"errors"
	goruntime "runtime"
	"strings"
	"sync"
	"testing"

	"github.com/samyfodil/wazy/api"
	"github.com/samyfodil/wazy/internal/platform"
	"github.com/samyfodil/wazy/internal/testing/require"
	"github.com/samyfodil/wazy/sys"
)

//go:embed testdata/guard_pages.wasm
var guardPagesWasm []byte

//go:embed testdata/guard_pages_import.wasm
var guardPagesImportWasm []byte

func guardRuntimes(t *testing.T) map[string]Runtime {
	ctx := context.Background()
	rts := map[string]Runtime{
		"checked": NewRuntimeWithConfig(ctx, NewRuntimeConfigCompiler()),
		"guarded": NewRuntimeWithConfig(ctx, NewRuntimeConfigCompiler().WithMemoryGuardPages(true)),
		"interp":  NewRuntimeWithConfig(ctx, NewRuntimeConfigInterpreter().WithMemoryGuardPages(true)),
	}
	t.Cleanup(func() {
		for _, rt := range rts {
			_ = rt.Close(ctx)
		}
	})
	return rts
}

func requireOOB(t *testing.T, err error) {
	t.Helper()
	require.Error(t, err)
	require.True(t, strings.Contains(err.Error(), "out of bounds memory access"), err.Error())
}

// TestMemoryGuardPages runs the same accesses with explicit bounds checks,
// with guard pages, and in the interpreter: results and traps must agree.
func TestMemoryGuardPages(t *testing.T) {
	if !platform.CompilerSupported() {
		t.Skip()
	}
	ctx := context.Background()
	for name, rt := range guardRuntimes(t) {
		t.Run(name, func(t *testing.T) {
			mod, err := rt.Instantiate(ctx, guardPagesWasm)
			require.NoError(t, err)
			defer mod.Close(ctx)
			mem := mod.Memory()
			if name == "guarded" && platform.GuardPagesSupported() {
				require.True(t, mem.(interface{ IsGuarded() bool }).IsGuarded())
			}
			call := func(fn string, args ...uint64) (uint64, error) {
				r, err := mod.ExportedFunction(fn).Call(ctx, args...)
				if err != nil {
					return 0, err
				}
				if len(r) == 0 {
					return 0, nil
				}
				return r[0], nil
			}
			require.True(t, mem.WriteUint32Le(65532, 0xdeadbeef))
			v, err := call("load32", 65532)
			require.NoError(t, err)
			require.Equal(t, uint64(0xdeadbeef), v)

			// Straddling and past the end, every width.
			for _, c := range []struct {
				fn   string
				addr uint64
			}{
				{"load32", 65533}, {"load32", 65536}, {"load32", 0xffffffff}, {"load32", 1 << 31},
				{"load64", 65529}, {"load8", 65536}, {"loadv128", 65521},
				{"load32_off", 0}, {"load32_off", 0xffffffff},
			} {
				_, err := call(c.fn, c.addr)
				requireOOB(t, err)
			}
			// The instance stays usable after a trap.
			v, err = call("load8", 65535)
			require.NoError(t, err)
			require.Equal(t, uint64(0xde), v)

			// An out-of-bounds store traps and writes nothing.
			_, err = call("store32", 65536, 7)
			requireOOB(t, err)
			_, err = call("store64", 65530, ^uint64(0))
			requireOOB(t, err)
			b, _ := mem.Read(65528, 8)
			require.Equal(t, []byte{0, 0, 0, 0, 0xef, 0xbe, 0xad, 0xde}, b)

			// Grow: the new page is accessible, the one after it still traps.
			_, err = call("grow", 1)
			require.NoError(t, err)
			_, err = call("store32", 65536+65532, 42)
			require.NoError(t, err)
			v, err = call("load32", 65536+65532)
			require.NoError(t, err)
			require.Equal(t, uint64(42), v)
			_, err = call("load32", 2*65536)
			requireOOB(t, err)

			// A loop that never runs never faults.
			v, err = call("loop", 0xfffffff0, 0)
			require.NoError(t, err)
			require.Equal(t, uint64(0), v)
			_, err = call("loop", 0xfffffff0, 1)
			requireOOB(t, err)

			// A fault 50 calls deep unwinds every frame.
			_, err = call("deep", 3<<16, 50)
			requireOOB(t, err)
			v, err = call("deep", 0, 50)
			require.NoError(t, err)
			require.Equal(t, uint64(50), v)
		})
	}
}

// TestMemoryGuardPages_imported checks that code importing a guarded memory
// is compiled without checks and still traps, and that a module compiled for
// guard pages refuses an unguarded memory.
func TestMemoryGuardPages_imported(t *testing.T) {
	if !platform.CompilerSupported() || !platform.GuardPagesSupported() {
		t.Skip()
	}
	ctx := context.Background()
	rt := NewRuntimeWithConfig(ctx, NewRuntimeConfigCompiler().WithMemoryGuardPages(true))
	defer rt.Close(ctx)
	env, err := rt.InstantiateWithConfig(ctx, guardPagesWasm, NewModuleConfig().WithName("env"))
	require.NoError(t, err)
	defer env.Close(ctx)
	imp, err := rt.Instantiate(ctx, guardPagesImportWasm)
	require.NoError(t, err)
	defer imp.Close(ctx)
	_, err = imp.ExportedFunction("store32").Call(ctx, 100, 5)
	require.NoError(t, err)
	v, _ := env.Memory().ReadUint32Le(100)
	require.Equal(t, uint32(5), v)
	_, err = imp.ExportedFunction("load32").Call(ctx, 65535)
	requireOOB(t, err)

	// A guarded runtime's engine, shared through a cache with an unguarded
	// runtime, must not run its unchecked code on that runtime's memories.
	cache := NewCompilationCache()
	defer cache.Close(ctx)
	g := NewRuntimeWithConfig(ctx, NewRuntimeConfigCompiler().WithMemoryGuardPages(true).WithCompilationCache(cache))
	defer g.Close(ctx)
	_, err = g.CompileModule(ctx, guardPagesWasm)
	require.NoError(t, err)
	u := NewRuntimeWithConfig(ctx, NewRuntimeConfigCompiler().WithCompilationCache(cache))
	defer u.Close(ctx)
	_, err = u.Instantiate(ctx, guardPagesWasm)
	require.Error(t, err)
	require.True(t, strings.Contains(err.Error(), "guard"), err.Error())
}

// TestMemoryGuardPages_concurrent faults on many goroutines at once, while
// Go code keeps taking its own SIGSEGVs (nil dereferences turned into panics)
// through the chained runtime handler.
func TestMemoryGuardPages_concurrent(t *testing.T) {
	if !platform.CompilerSupported() || !platform.GuardPagesSupported() {
		t.Skip()
	}
	ctx := context.Background()
	rt := NewRuntimeWithConfig(ctx, NewRuntimeConfigCompiler().WithMemoryGuardPages(true))
	defer rt.Close(ctx)
	cm, err := rt.CompileModule(ctx, guardPagesWasm)
	require.NoError(t, err)
	var wg sync.WaitGroup
	errs := make(chan error, 64)
	for g := 0; g < 8; g++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			mod, err := rt.InstantiateModule(ctx, cm, NewModuleConfig().WithName(""))
			if err != nil {
				errs <- err
				return
			}
			defer mod.Close(ctx)
			f := mod.ExportedFunction("load32")
			for i := 0; i < 2000; i++ {
				if _, err := f.Call(ctx, 65536+uint64(i)); err == nil || !strings.Contains(err.Error(), "out of bounds") {
					errs <- errors.New("no trap")
					return
				}
				if i%100 == 0 {
					goruntime.Gosched()
				}
			}
		}()
		go func() {
			defer wg.Done()
			for i := 0; i < 2000; i++ {
				func() {
					defer func() {
						if r := recover(); r == nil {
							errs <- errors.New("no panic")
						}
					}()
					var p *int
					_ = *p
				}()
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
}

// TestMemoryGuardPages_exitCode makes sure an exit (sys.ExitError) still works
// next to guard traps; it is the other way a call leaves generated code early.
func TestMemoryGuardPages_exitCode(t *testing.T) {
	if !platform.CompilerSupported() || !platform.GuardPagesSupported() {
		t.Skip()
	}
	ctx := context.Background()
	rt := NewRuntimeWithConfig(ctx, NewRuntimeConfigCompiler().WithMemoryGuardPages(true))
	defer rt.Close(ctx)
	mod, err := rt.Instantiate(ctx, guardPagesWasm)
	require.NoError(t, err)
	_, err = mod.ExportedFunction("load32").Call(ctx, 1<<20)
	requireOOB(t, err)
	require.NoError(t, mod.CloseWithExitCode(ctx, 3))
	_, err = mod.ExportedFunction("load32").Call(ctx, 0)
	var ee *sys.ExitError
	require.True(t, errors.As(err, &ee))
	_ = api.ValueTypeI32
}
