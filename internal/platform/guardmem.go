package platform

import "github.com/samyfodil/wazy/api"

// FeatureGuardPages is an internal pseudo feature bit. The runtime sets it in
// the enabled features it hands to the engine and the store when the embedder
// turned guard pages on (RuntimeConfig.WithMemoryGuardPages) and the platform
// supports them (GuardPagesSupported). It is never a WebAssembly feature: it
// only travels with the feature set because the feature set already reaches
// every place that needs to know (the compiler, the store, the file cache key).
//
// With the bit set:
//   - every non-shared 32-bit linear memory is placed at the start of its own
//     GuardReservationBytes reservation of address space; only the memory's
//     current length is readable and writable, the rest faults, and the base
//     never moves;
//   - the compiler emits plain loads and stores of such memories with no
//     explicit bounds check: a 32-bit address plus a 32-bit offset plus the
//     access size always lands inside the reservation, so an out-of-bounds
//     access faults instead, and the fault handler (see guardmem_linux_amd64.go)
//     turns that fault into the usual out-of-bounds trap.
const FeatureGuardPages api.CoreFeatures = 1 << 62

// GuardReservationBytes is the address space reserved per guarded memory: the
// largest 32-bit address (2^32-1) plus the largest memarg offset (2^32-1) plus
// the widest access (16 bytes), rounded up to a 64 KiB page.
const GuardReservationBytes = 8<<30 + 64<<10
