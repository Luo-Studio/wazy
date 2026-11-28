package api

import (
	"context"

	"github.com/samyfodil/wazy/internal/expctxkeys"
)

// WithoutCompilationCache returns a context whose Runtime.CompileModule calls bypass the runtime's compilation
// cache: the module is neither looked up in it nor added to it, so it also compiles with a read-only cache that
// does not hold it. It is for modules made at run time that will not be seen again, such as the output of a
// guest's own JIT, which would otherwise fill a directory cache with an entry per module, or fail to compile
// against a read-only one. Modules compiled in the same runtime still share its in-memory copy.
func WithoutCompilationCache(ctx context.Context) context.Context {
	return context.WithValue(ctx, expctxkeys.NoCompilationCacheKey{}, struct{}{})
}

// WithMemoryBaseHint returns a context whose Runtime.CompileModule calls compile a module for being entered
// through tables: by call_indirect and return_call_indirect from modules that import the same memory. The
// translated blocks of an emulator's JIT are such modules.
//
// A function entered through a table gets its module context from the table's entry, and reads the base of an
// imported memory through that context. Every memory access of the function then waits on a chain of loads
// that starts again at each entry. Under this context a function reads the base from a slot of the call's
// execution context instead, where the last such function left it, and compares it with its own. Only the
// comparison waits on the chain. When the two differ, as on the first entry of a call, the function uses its
// own base and leaves it in the slot.
//
// It never changes a result. It has an effect only for an imported memory in a guard reservation (see
// RuntimeConfig.WithMemoryGuardPages). Each function of the module pays a load and a compare for it, and
// where functions of modules with different memories enter each other in turn, each such entry pays a
// mispredicted branch. The module is compiled and cached apart from the same module compiled without it.
//
// A processor that predicts the comparison can run the first instructions of a function on the base that is in
// the slot before it finds that the function's own base is another, and discards them. The slot holds either
// no base (a value no address can be made from) or the base of a memory that an earlier function of the same
// call used. So use it only where every module one call can enter may read the memories of all of them.
func WithMemoryBaseHint(ctx context.Context) context.Context {
	return context.WithValue(ctx, expctxkeys.MemoryBaseHintKey{}, struct{}{})
}
