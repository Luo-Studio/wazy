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
