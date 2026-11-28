package expctxkeys

import "sync/atomic"

// EnableCallStackKey marks a context whose calls expose their stack to host functions; CallStackKey holds it.
type EnableCallStackKey struct{}

type CallStackKey struct{}

// CallStackEnabled is set once any context enables call stacks, so calls skip the lookup until then.
var CallStackEnabled atomic.Bool
