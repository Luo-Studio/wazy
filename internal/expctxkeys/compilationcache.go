package expctxkeys

// NoCompilationCacheKey marks a context whose compiles bypass the runtime's compilation cache.
type NoCompilationCacheKey struct{}

// MemoryBaseHintKey marks a context whose compiles take the base of an imported guarded memory from the
// execution context's hint (see api.WithMemoryBaseHint).
type MemoryBaseHintKey struct{}
