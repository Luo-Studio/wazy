package platform

import (
	"sync"
	"unsafe"
)

// Small code segments are packed: AllocCodeSegment places one of at most PackedCodeSegmentMax bytes in
// a region it shares with the others, in whole lines of cache, where a mapping of its own would start
// each at the beginning of a page.
//
// It matters when many small modules are live at once and control moves between them all the time, as
// between the blocks an emulator translates and installs one module at a time. With a page each, the
// first lines of every module's code compete for the few sets of the instruction cache and of the
// second-level cache that the beginning of a page maps to, whatever the size of those caches, and each
// module needs an entry of its own in the instruction TLB. A thousand modules of one function that
// tail-call each other through a table took 112 ns for each call that way and take 25 ns packed
// (BenchmarkHopChain in the root package); sixteen take 9 ns either way.
//
// A region is mapped twice, once to write code to and once to run it from, so no page of it is ever
// writable and executable at the same address, and code is written next to code that runs. That needs
// an object to map twice, which is a memfd, and nothing that tells the processor that code changed,
// which only amd64 goes without: so regions exist on linux/amd64 and nowhere else (see mapCodeSlab),
// and where one cannot be mapped every segment gets a mapping of its own, as before.
//
// The memfd is made with the first segment, and an engine allocates one when it is made (the code its
// modules share). From then on packing calls mmap, munmap and madvise and nothing else, so a process
// may make its engine and then forbid itself to make or to size files (see codeFile).

// PackedCodeSegmentMax is the size up to which AllocCodeSegment packs a segment.
const PackedCodeSegmentMax = 64 << 10

const (
	// packedCodeUnit is what packed segments are sized and aligned in: a line of cache, which is
	// also at least the alignment the amd64 backend lays functions out against (see
	// amd64/jcc_erratum.go).
	packedCodeUnit = 64
	// packedCodeSlabSize is the size of a region.
	packedCodeSlabSize = 2 << 20
	// packedCodeFree is what the memory of a freed segment holds: int3, so that a jump to code that
	// is gone stops there instead of running what was left or what came next.
	packedCodeFree = 0xcc
)

// unitSet says which units of a region are taken.
type unitSet struct {
	bits []uint64
	// n is the number of units, taken how many of them are taken, and next where the last search
	// ended, which is where the next one begins.
	n, taken, next int
}

func newUnitSet(n int) unitSet {
	return unitSet{bits: make([]uint64, (n+63)/64), n: n}
}

func (s *unitSet) isTaken(i int) bool { return s.bits[i>>6]&(1<<(i&63)) != 0 }

// take finds n units in a row that are not taken, takes them, and returns the first.
func (s *unitSet) take(n int) (first int, ok bool) {
	if n <= 0 || n > s.n-s.taken {
		return 0, false
	}
	// From where the last search ended to the end, then from the beginning, as far as a run goes
	// that begins before where the first pass began.
	for pass, lo, hi := 0, s.next, s.n; pass < 2; pass, lo, hi = pass+1, 0, min(s.next+n-1, s.n) {
		run := 0
		for i := lo; i < hi; i++ {
			if run == 0 && i&63 == 0 && i+64 <= hi && s.bits[i>>6] == ^uint64(0) {
				i += 63
				continue
			}
			if s.isTaken(i) {
				run = 0
				continue
			}
			if run++; run < n {
				continue
			}
			first = i - n + 1
			for j := first; j <= i; j++ {
				s.bits[j>>6] |= 1 << (j & 63)
			}
			s.taken += n
			s.next = (i + 1) % s.n
			return first, true
		}
	}
	return 0, false
}

// give returns n units from first, which must all be taken.
func (s *unitSet) give(first, n int) {
	for j := first; j < first+n; j++ {
		if !s.isTaken(j) {
			panic("BUG: a unit of packed code is given back that is not taken")
		}
		s.bits[j>>6] &^= 1 << (j & 63)
	}
	s.taken -= n
}

// codeSlab is a region of packed code segments.
type codeSlab struct {
	// rx is the region as code runs from it and w the same memory as code is written to.
	rx, w []byte
	units unitSet
	// sizes has, by the first unit of each segment, how many units the segment has.
	sizes map[int]int
}

var packedCode struct {
	mu    sync.Mutex
	slabs []*codeSlab
	// off is set when the first region could not be mapped: no segment is packed from then on.
	off bool
}

// allocPackedCodeSegment returns a packed segment of size bytes: code is the memory as it will run and
// w the same memory to write the code to. It returns nil when it packs no segment of that size.
func allocPackedCodeSegment(size int) (code, w []byte) {
	if !packsCode || size <= 0 || size > PackedCodeSegmentMax {
		return nil, nil
	}
	n := (size + packedCodeUnit - 1) / packedCodeUnit
	p := &packedCode
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.off {
		return nil, nil
	}
	for _, s := range p.slabs {
		if first, ok := s.units.take(n); ok {
			return s.segment(first, n, size)
		}
	}
	rx, rw, err := mapCodeSlab(packedCodeSlabSize)
	if err != nil {
		// With no region at all there will be none later either. With some, this is memory
		// running out: the segment gets a mapping of its own, and the next one may fit again.
		p.off = len(p.slabs) == 0
		return nil, nil
	}
	s := &codeSlab{rx: rx, w: rw, units: newUnitSet(packedCodeSlabSize / packedCodeUnit), sizes: map[int]int{}}
	p.slabs = append(p.slabs, s)
	first, _ := s.units.take(n)
	return s.segment(first, n, size)
}

func (s *codeSlab) segment(first, n, size int) (code, w []byte) {
	s.sizes[first] = n
	at := first * packedCodeUnit
	return s.rx[at : at+size : at+size], s.w[at : at+size : at+size]
}

// packedCodeSlabOf returns the region code is in, and where in it, or nil when code is not packed.
// The caller holds packedCode.mu.
func packedCodeSlabOf(code []byte) (s *codeSlab, index, at int) {
	if len(code) == 0 {
		return nil, 0, 0
	}
	addr := uintptr(unsafe.Pointer(unsafe.SliceData(code)))
	for i, s := range packedCode.slabs {
		if base := uintptr(unsafe.Pointer(unsafe.SliceData(s.rx))); addr >= base && addr < base+uintptr(len(s.rx)) {
			return s, i, int(addr - base)
		}
	}
	return nil, 0, 0
}

// IsPackedCodeSegment reports whether code is a packed segment that is allocated: one that
// AllocCodeSegment returned and MunmapCodeSegment has not freed.
func IsPackedCodeSegment(code []byte) bool {
	if !packsCode {
		return false
	}
	packedCode.mu.Lock()
	defer packedCode.mu.Unlock()
	s, _, at := packedCodeSlabOf(code)
	return s != nil && s.holds(at, len(code))
}

// holds reports whether size bytes at the offset at are a segment of s.
func (s *codeSlab) holds(at, size int) bool {
	n, ok := s.sizes[at/packedCodeUnit]
	return ok && at%packedCodeUnit == 0 && (size+packedCodeUnit-1)/packedCodeUnit == n
}

// freePackedCodeSegment frees code if it is a packed segment, and reports whether it was one. The
// memory then holds packedCodeFree, and the region goes when it was the last segment of a region that
// is not the only one and its memory can be given back.
func freePackedCodeSegment(code []byte) bool {
	if !packsCode {
		return false
	}
	p := &packedCode
	p.mu.Lock()
	defer p.mu.Unlock()
	s, index, at := packedCodeSlabOf(code)
	if s == nil {
		return false
	}
	if !s.holds(at, len(code)) {
		panic("BUG: a packed code segment is freed that is not allocated as it is")
	}
	first := at / packedCodeUnit
	n := s.sizes[first]
	delete(s.sizes, first)
	gone := s.w[at : at+n*packedCodeUnit]
	for i := range gone {
		gone[i] = packedCodeFree
	}
	s.units.give(first, n)
	if s.units.taken == 0 && len(p.slabs) > 1 && unmapCodeSlab(s.rx, s.w) == nil {
		p.slabs = append(p.slabs[:index], p.slabs[index+1:]...)
	}
	return true
}

// PackedCodeSegments returns how many packed code segments are allocated, and in how many regions.
func PackedCodeSegments() (segments, regions int) {
	packedCode.mu.Lock()
	defer packedCode.mu.Unlock()
	for _, s := range packedCode.slabs {
		segments += len(s.sizes)
	}
	return segments, len(packedCode.slabs)
}

// PacksCodeSegment reports whether AllocCodeSegment packs a segment of size bytes, as far as is known
// before one is allocated: the first allocation finds out whether a region can be mapped here.
func PacksCodeSegment(size int) bool {
	if !packsCode || size <= 0 || size > PackedCodeSegmentMax {
		return false
	}
	packedCode.mu.Lock()
	defer packedCode.mu.Unlock()
	return !packedCode.off
}
