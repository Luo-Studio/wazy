//go:build !(linux && amd64) || tinygo

package platform

import "github.com/samyfodil/wazy/api"

// GuardPagesSupported reports whether guard-page memories are available.
func GuardPagesSupported() bool { return false }

// GuardMemoryAllocator returns nil where guard pages are not supported.
func GuardMemoryAllocator() api.MemoryAllocator { return nil }

// IsGuardedMemory reports whether lm was allocated by GuardMemoryAllocator.
func IsGuardedMemory(api.LinearMemory) bool { return false }
