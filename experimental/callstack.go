package experimental

import (
	"context"

	"github.com/samyfodil/wazy/api"
	"github.com/samyfodil/wazy/internal/expctxkeys"
)

// CallStack is the wasm stack of one call, seen from a host function that call is in.
//
// It answers whether the call still has a frame in a module's code, which an embedder needs before it lets a
// module be freed that guest code may still return into (see api.Table.Unpin).
//
// A CallStack is valid only while the call is inside the host function that got it. It may be used from another
// goroutine while that host function blocks (the call cannot change its stack then); it must not be used while
// the call runs.
type CallStack interface {
	// FramesIn sets in[i] to true when a frame of the call runs code compiled for mods[i] and leaves the other
	// entries as they are, so several stacks can be folded into one in. The match is by compiled code: two
	// instances of one compiled module are not told apart. len(in) must be at least len(mods).
	FramesIn(mods []api.Module, in []bool)
}

// WithCallStacks returns a context whose calls (the exported function calls made with it) let their host
// functions get their CallStack with GetCallStack.
func WithCallStacks(ctx context.Context) context.Context {
	expctxkeys.CallStackEnabled.Store(true)
	return context.WithValue(ctx, expctxkeys.EnableCallStackKey{}, struct{}{})
}

// GetCallStack returns the CallStack of the call a host function is in, or nil when the call was not made with
// a context from WithCallStacks.
func GetCallStack(ctx context.Context) CallStack {
	cs, _ := ctx.Value(expctxkeys.CallStackKey{}).(CallStack)
	return cs
}
