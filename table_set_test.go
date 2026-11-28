package wazy_test

import (
	"context"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"github.com/samyfodil/wazy"
	"github.com/samyfodil/wazy/api"
	"github.com/samyfodil/wazy/experimental"
	"github.com/samyfodil/wazy/internal/testing/require"
	"github.com/samyfodil/wazy/internal/wasm"
)

// Test modules, written out by hand. Types: 0 = () -> (), 1 = () -> i32, 2 = (i32) -> i32.
var tsTypes = sec(1, 0x03, 0x60, 0x00, 0x00, 0x60, 0x00, 0x01, 0x7f, 0x60, 0x01, 0x7f, 0x01, 0x7f)

// tsKernel imports h.park, owns table (4 funcrefs, exported), fills slot 0 with stub (returns 7) and exports
// call(slot) = call_indirect (type 1) slot.
var tsKernel = cat(
	[]byte{0x00, 0x61, 0x73, 0x6d, 0x01, 0x00, 0x00, 0x00}, tsTypes,
	sec(2, 0x01, 0x01, 'h', 0x04, 'p', 'a', 'r', 'k', 0x00, 0x00),
	sec(3, 0x02, 0x01, 0x02),
	sec(4, 0x01, 0x70, 0x01, 0x04, 0x04),
	sec(7, 0x02, 0x05, 't', 'a', 'b', 'l', 'e', 0x01, 0x00, 0x04, 'c', 'a', 'l', 'l', 0x00, 0x02),
	sec(9, 0x01, 0x00, 0x41, 0x00, 0x0b, 0x01, 0x01),
	sec(10, 0x02, 0x04, 0x00, 0x41, 0x07, 0x0b, 0x07, 0x00, 0x20, 0x00, 0x11, 0x01, 0x00, 0x0b),
)

// tsBlock returns a module that imports env.table and h.park and exports f() = park(); v.
func tsBlock(v byte) []byte {
	return cat(
		[]byte{0x00, 0x61, 0x73, 0x6d, 0x01, 0x00, 0x00, 0x00}, tsTypes,
		sec(2, 0x02, 0x03, 'e', 'n', 'v', 0x05, 't', 'a', 'b', 'l', 'e', 0x01, 0x70, 0x00, 0x04,
			0x01, 'h', 0x04, 'p', 'a', 'r', 'k', 0x00, 0x00),
		sec(3, 0x01, 0x01),
		sec(7, 0x01, 0x01, 'f', 0x00, 0x01),
		sec(10, 0x01, 0x06, 0x00, 0x10, 0x00, 0x41, v, 0x0b),
	)
}

func sec(id byte, body ...byte) []byte { return append([]byte{id, byte(len(body))}, body...) }

func cat(parts ...[]byte) []byte {
	var b []byte
	for _, p := range parts {
		b = append(b, p...)
	}
	return b
}

type tsEnv struct {
	ctx    context.Context
	r      wazy.Runtime
	host   api.Module
	kernel api.Module
	table  api.Table
	call   api.Function
	block  wazy.CompiledModule
	park   func(ctx context.Context)
}

func newTSEnv(t *testing.T, cfg wazy.RuntimeConfig) *tsEnv {
	e := &tsEnv{ctx: context.Background()}
	e.r = wazy.NewRuntimeWithConfig(e.ctx, cfg)
	t.Cleanup(func() { e.r.Close(e.ctx) })
	var err error
	e.host, err = e.r.NewHostModuleBuilder("h").NewFunctionBuilder().
		WithGoFunction(api.GoFunc(func(ctx context.Context, _ []uint64) {
			if e.park != nil {
				e.park(ctx)
			}
		}), nil, nil).Export("park").Instantiate(e.ctx)
	require.NoError(t, err)
	e.kernel, err = e.r.InstantiateWithConfig(e.ctx, tsKernel, wazy.NewModuleConfig().WithName("env"))
	require.NoError(t, err)
	e.table = e.kernel.ExportedTable("table")
	require.NotNil(t, e.table)
	e.call = e.kernel.ExportedFunction("call")
	e.block, err = e.r.CompileModule(e.ctx, tsBlock(42))
	require.NoError(t, err)
	return e
}

func (e *tsEnv) instantiateBlock(t testing.TB) api.Module {
	m, err := e.r.InstantiateModule(e.ctx, e.block, wazy.NewModuleConfig().WithName(""))
	require.NoError(t, err)
	return m
}

func tsEngines(t *testing.T, f func(t *testing.T, cfg wazy.RuntimeConfig)) {
	t.Run("compiler", func(t *testing.T) { f(t, wazy.NewRuntimeConfigCompiler()) })
	t.Run("interpreter", func(t *testing.T) { f(t, wazy.NewRuntimeConfigInterpreter()) })
}

func TestTableSetFunction(t *testing.T) {
	tsEngines(t, func(t *testing.T, cfg wazy.RuntimeConfig) {
		e := newTSEnv(t, cfg)
		b := e.instantiateBlock(t)
		stub := e.table.Function(0)
		require.NotNil(t, stub)

		require.True(t, e.table.SetFunction(1, b.ExportedFunction("f")))
		res, err := e.call.Call(e.ctx, 1)
		require.NoError(t, err)
		require.Equal(t, uint64(42), res[0])

		// A function taken out of the table goes back in.
		require.True(t, e.table.SetFunction(2, stub))
		res, err = e.call.Call(e.ctx, 2)
		require.NoError(t, err)
		require.Equal(t, uint64(7), res[0])

		// Null, out of range, a host function, another runtime.
		require.True(t, e.table.SetFunction(3, nil))
		_, err = e.call.Call(e.ctx, 3)
		require.Error(t, err)
		require.False(t, e.table.SetFunction(4, stub))
		other := newTSEnv(t, cfg)
		require.False(t, e.table.SetFunction(1, other.table.Function(0)))
		res, err = e.call.Call(e.ctx, 1)
		require.NoError(t, err)
		require.Equal(t, uint64(42), res[0])
	})
}

func TestTableUnpin(t *testing.T) {
	tsEngines(t, func(t *testing.T, cfg wazy.RuntimeConfig) {
		e := newTSEnv(t, cfg)
		stub := e.table.Function(0)
		b := e.instantiateBlock(t)
		require.True(t, e.table.SetFunction(1, b.ExportedFunction("f")))

		require.False(t, e.table.Unpin(b)) // open
		require.NoError(t, b.Close(e.ctx))
		require.False(t, e.table.Unpin(b)) // slot 1 still holds f
		require.True(t, e.table.SetFunction(1, stub))
		require.True(t, e.table.Unpin(b))
		require.True(t, e.table.Unpin(b)) // again: nothing to do
		require.False(t, e.table.Unpin(e.kernel))
	})
}

// TestTableUnpinFrees shows that an unpinned module is collected, and that without Unpin the table keeps every
// module that imported it.
func TestTableUnpinFrees(t *testing.T) {
	tsEngines(t, func(t *testing.T, cfg wazy.RuntimeConfig) {
		for _, unpin := range []bool{false, true} {
			e := newTSEnv(t, cfg)
			stub := e.table.Function(0)
			const n = 200
			var freed atomic.Int32
			for i := 0; i < n; i++ {
				b := e.instantiateBlock(t)
				runtime.AddCleanup(b.(*wasm.ModuleInstance), func(*atomic.Int32) { freed.Add(1) }, &freed)
				require.True(t, e.table.SetFunction(1, b.ExportedFunction("f")))
				res, err := e.call.Call(e.ctx, 1)
				require.NoError(t, err)
				require.Equal(t, uint64(42), res[0])
				require.True(t, e.table.SetFunction(1, stub))
				require.NoError(t, b.Close(e.ctx))
				if unpin {
					require.True(t, e.table.Unpin(b))
				}
			}
			for i := 0; i < 20 && freed.Load() < n*9/10; i++ {
				runtime.GC()
				time.Sleep(10 * time.Millisecond)
			}
			if unpin {
				require.True(t, freed.Load() >= n*9/10, "freed %d of %d", freed.Load(), n)
			} else {
				require.Equal(t, int32(0), freed.Load())
			}
			runtime.KeepAlive(e.table)
		}
	})
}

func TestCallStackFramesIn(t *testing.T) {
	tsEngines(t, func(t *testing.T, cfg wazy.RuntimeConfig) {
		e := newTSEnv(t, cfg)
		b := e.instantiateBlock(t)
		otherCode, err := e.r.Instantiate(e.ctx, tsBlock(43))
		require.NoError(t, err)
		mods := []api.Module{e.kernel, b, otherCode}
		require.True(t, e.table.SetFunction(1, b.ExportedFunction("f")))

		// Inside the host function itself.
		var got []bool
		e.park = func(ctx context.Context) {
			cs := experimental.GetCallStack(ctx)
			require.NotNil(t, cs)
			got = make([]bool, len(mods))
			cs.FramesIn(mods, got)
		}
		ctx := experimental.WithCallStacks(e.ctx)
		_, err = e.call.Call(ctx, 1)
		require.NoError(t, err)
		require.Equal(t, []bool{true, true, false}, got)

		_, err = b.ExportedFunction("f").Call(ctx)
		require.NoError(t, err)
		require.Equal(t, []bool{false, true, false}, got)

		// From another goroutine, while the call is parked in the host function.
		parked := make(chan experimental.CallStack)
		release := make(chan struct{})
		e.park = func(ctx context.Context) {
			parked <- experimental.GetCallStack(ctx)
			<-release
		}
		done := make(chan error)
		go func() {
			_, err := e.call.Call(ctx, 1)
			done <- err
		}()
		cs := <-parked
		got = make([]bool, len(mods))
		cs.FramesIn(mods, got)
		close(release)
		require.NoError(t, <-done)
		require.Equal(t, []bool{true, true, false}, got)

		// Not enabled: nil.
		e.park = func(ctx context.Context) { require.Nil(t, experimental.GetCallStack(ctx)) }
		_, err = e.call.Call(e.ctx, 1)
		require.NoError(t, err)
	})
}
