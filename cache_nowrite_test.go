package wazy_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/samyfodil/wazy"
	"github.com/samyfodil/wazy/api"
	"github.com/samyfodil/wazy/internal/testing/require"
)

func TestWithoutCompilationCache(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	cache, err := wazy.NewCompilationCacheWithDir(dir)
	require.NoError(t, err)
	r := wazy.NewRuntimeWithConfig(ctx, wazy.NewRuntimeConfigCompiler().WithCompilationCache(cache))
	defer r.Close(ctx)

	entries := func() int {
		n := 0
		_ = filepath.WalkDir(dir, func(_ string, d os.DirEntry, _ error) error {
			if d != nil && !d.IsDir() {
				n++
			}
			return nil
		})
		return n
	}
	_, err = r.CompileModule(api.WithoutCompilationCache(ctx), tsBlock(1))
	require.NoError(t, err)
	require.Equal(t, 0, entries())
	_, err = r.CompileModule(ctx, tsBlock(2))
	require.NoError(t, err)
	require.Equal(t, 1, entries())

	// A read-only cache refuses a module it does not hold, unless the compile bypasses it.
	ro, err := wazy.NewCompilationCacheWithDirReadOnly(dir)
	require.NoError(t, err)
	r2 := wazy.NewRuntimeWithConfig(ctx, wazy.NewRuntimeConfigCompiler().WithCompilationCache(ro))
	defer r2.Close(ctx)
	_, err = r2.CompileModule(ctx, tsBlock(3))
	require.True(t, errors.Is(err, wazy.ErrCompilationCacheMiss), "%v", err)
	_, err = r2.CompileModule(api.WithoutCompilationCache(ctx), tsBlock(3))
	require.NoError(t, err)
	require.Equal(t, 1, entries())
}
