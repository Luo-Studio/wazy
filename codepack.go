package wazy

import "github.com/samyfodil/wazy/internal/platform"

// PackedCodeSegments returns how many segments of native code in this process are packed into
// regions that they share, and how many such regions there are.
//
// The compiler packs the code of small modules where it can, which is on linux/amd64 where a memfd
// can be mapped executable: many small modules that call each other all the time, such as the blocks
// an emulator translates, then run several times faster than with a mapping for the code of each.
// Where it cannot, every module's code is a mapping of its own, and nothing else says so: no region
// once a small module has been compiled means that.
func PackedCodeSegments() (segments, regions int) {
	return platform.PackedCodeSegments()
}
