//go:build !(linux && amd64)

package platform

import "errors"

// packsCode says that small code segments are packed here: they are not. A region needs an object to
// map twice, and on arm64 code written while its neighbours run needs the instruction cache told.
// See codepack.go.
const packsCode = false

func mapCodeSlab(int) (rx, w []byte, err error) {
	return nil, nil, errors.New("no packed code segments on this platform")
}

func unmapCodeSlab(rx, w []byte) error { return nil }
