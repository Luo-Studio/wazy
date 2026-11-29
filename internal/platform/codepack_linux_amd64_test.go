package platform

import (
	"bufio"
	"fmt"
	"math/rand"
	"os"
	"strings"
	"testing"
	"unsafe"

	"github.com/samyfodil/wazy/internal/testing/require"
)

func addrOf(b []byte) uintptr { return uintptr(unsafe.Pointer(unsafe.SliceData(b))) }

// mappingOf returns the permissions and the name of the mapping addr is in, from /proc/self/maps.
func mappingOf(t *testing.T, addr uintptr) (perms, name string) {
	f, err := os.Open("/proc/self/maps")
	require.NoError(t, err)
	defer f.Close()
	for sc := bufio.NewScanner(f); sc.Scan(); {
		var lo, hi uintptr
		fields := strings.Fields(sc.Text())
		if _, err := fmt.Sscanf(fields[0], "%x-%x", &lo, &hi); err != nil || addr < lo || addr >= hi {
			continue
		}
		if len(fields) > 5 {
			name = fields[5]
		}
		return fields[1], name
	}
	t.Fatalf("no mapping at %#x", addr)
	return
}

// requirePacksCode skips the test where no region can be mapped, and fails it where one can and
// AllocCodeSegment packs nothing all the same.
func requirePacksCode(t *testing.T) {
	rx, w, err := mapCodeSlab(1 << 16)
	if err != nil {
		t.Skipf("no packed code segments here: %v", err)
	}
	unmapCodeSlab(rx, w)
	code, _, err := AllocCodeSegment(1)
	require.NoError(t, err)
	packed := IsPackedCodeSegment(code)
	require.NoError(t, MunmapCodeSegment(code))
	require.True(t, packed, "a region can be mapped, and a segment of one byte is not packed")
}

func TestAllocCodeSegment_packed(t *testing.T) {
	requirePacksCode(t)
	segments, _ := PackedCodeSegments()

	for _, size := range []int{1, 63, 64, 65, 4096, PackedCodeSegmentMax} {
		code, w, err := AllocCodeSegment(size)
		require.NoError(t, err)
		require.True(t, IsPackedCodeSegment(code), "size %d", size)
		require.Equal(t, size, len(code))
		require.Equal(t, size, cap(code))
		require.Equal(t, size, len(w))
		require.Equal(t, size, cap(w))
		require.Equal(t, uintptr(0), addrOf(code)%packedCodeUnit)

		// The code runs at one address and is written at another, and neither mapping is both
		// writable and executable.
		require.NotEqual(t, addrOf(code), addrOf(w))
		perms, name := mappingOf(t, addrOf(code))
		require.Equal(t, "r-xs", perms)
		require.True(t, strings.Contains(name, "memfd:wazy-code"), name)
		perms, _ = mappingOf(t, addrOf(w))
		require.Equal(t, "rw-s", perms)

		for i := range w {
			w[i] = byte(i*7 + size)
		}
		require.NoError(t, SealCodeSegment(code))
		for i := range code {
			if code[i] != byte(i*7+size) {
				t.Fatalf("size %d: byte %d is not what was written", size, i)
			}
		}
		n, _ := PackedCodeSegments()
		require.Equal(t, segments+1, n)
		require.NoError(t, MunmapCodeSegment(code))
		require.False(t, IsPackedCodeSegment(code))
		n, _ = PackedCodeSegments()
		require.Equal(t, segments, n)
	}
}

// A segment over PackedCodeSegmentMax is a mapping of its own, as every segment was.
func TestAllocCodeSegment_notPacked(t *testing.T) {
	segments, regions := PackedCodeSegments()
	code, w, err := AllocCodeSegment(PackedCodeSegmentMax + 1)
	require.NoError(t, err)
	require.False(t, IsPackedCodeSegment(code))
	require.False(t, PacksCodeSegment(PackedCodeSegmentMax+1))
	require.Equal(t, addrOf(code), addrOf(w))
	w[0], w[PackedCodeSegmentMax] = 0xc3, 0xc3
	require.NoError(t, SealCodeSegment(code))
	perms, name := mappingOf(t, addrOf(code))
	require.Equal(t, "r-xp", perms)
	require.Equal(t, "", name)
	n, r := PackedCodeSegments()
	require.Equal(t, segments, n)
	require.Equal(t, regions, r)
	require.NoError(t, MunmapCodeSegment(code))
}

// Freeing a segment leaves its neighbours as they are and int3 where it was, and the memory is
// handed out again.
func TestMunmapCodeSegment_packed(t *testing.T) {
	requirePacksCode(t)
	const size = 200 // four units, of which the last is not full
	var codes, ws [3][]byte
	for i := range codes {
		var err error
		codes[i], ws[i], err = AllocCodeSegment(size)
		require.NoError(t, err)
		for j := range ws[i] {
			ws[i][j] = byte(i + 1)
		}
	}
	for i := range codes {
		for j := i + 1; j < len(codes); j++ {
			lo, hi := addrOf(codes[i]), addrOf(codes[j])
			if lo > hi {
				lo, hi = hi, lo
			}
			require.True(t, hi-lo >= 4*packedCodeUnit, "segments %d and %d overlap", i, j)
		}
	}

	packedCode.mu.Lock()
	slab, _, at := packedCodeSlabOf(codes[1])
	packedCode.mu.Unlock()
	require.NotNil(t, slab)
	require.True(t, slab.holds(at, size))
	require.False(t, slab.holds(at, size+packedCodeUnit))
	require.False(t, slab.holds(at+packedCodeUnit, size-packedCodeUnit))

	// Not the segment as it was allocated: nothing is freed.
	require.Error(t, require.CapturePanic(func() { _ = MunmapCodeSegment(codes[1][:size-packedCodeUnit]) }))
	require.Error(t, require.CapturePanic(func() { _ = MunmapCodeSegment(codes[1][packedCodeUnit:]) }))
	require.True(t, IsPackedCodeSegment(codes[1]))

	require.NoError(t, MunmapCodeSegment(codes[1]))
	require.False(t, IsPackedCodeSegment(codes[1]))
	// The region is still there: codes[0] or codes[2] is in it, or it is the only one.
	for _, b := range slab.rx[at : at+4*packedCodeUnit] {
		if b != packedCodeFree {
			t.Fatalf("a freed segment holds %#x", b)
		}
	}
	for _, i := range []int{0, 2} {
		for _, b := range codes[i] {
			if b != byte(i+1) {
				t.Fatalf("segment %d holds %#x after another was freed", i, b)
			}
		}
	}
	// A second free is a bug of the caller, and must not free what was allocated since.
	require.Error(t, require.CapturePanic(func() { _ = MunmapCodeSegment(codes[1]) }))

	// The freed units are handed out again once the search comes around.
	seen := false
	var again [][]byte
	for i := 0; i < 2*packedCodeSlabSize/packedCodeUnit/4 && !seen; i++ {
		code, _, err := AllocCodeSegment(size)
		require.NoError(t, err)
		again = append(again, code)
		seen = addrOf(code) == addrOf(codes[1])
	}
	require.True(t, seen)
	for _, code := range again {
		require.NoError(t, MunmapCodeSegment(code))
	}
	require.NoError(t, MunmapCodeSegment(codes[0]))
	require.NoError(t, MunmapCodeSegment(codes[2]))
}

// More segments than a region holds get more regions, and a region goes with its last segment,
// except the last region.
func TestAllocCodeSegment_regions(t *testing.T) {
	requirePacksCode(t)
	segments, regions := PackedCodeSegments()
	require.True(t, regions >= 1)

	const n = 3 * packedCodeSlabSize / PackedCodeSegmentMax
	codes := make([][]byte, n)
	for i := range codes {
		var w []byte
		var err error
		codes[i], w, err = AllocCodeSegment(PackedCodeSegmentMax)
		require.NoError(t, err)
		require.True(t, IsPackedCodeSegment(codes[i]))
		w[0], w[PackedCodeSegmentMax-1] = byte(i), byte(i)
	}
	gotSegments, gotRegions := PackedCodeSegments()
	require.Equal(t, segments+n, gotSegments)
	require.True(t, gotRegions >= 3 && gotRegions <= regions+3, "%d regions", gotRegions)
	for i, code := range codes {
		require.Equal(t, byte(i), code[0])
		require.Equal(t, byte(i), code[PackedCodeSegmentMax-1])
	}
	for _, code := range codes {
		require.NoError(t, MunmapCodeSegment(code))
	}
	gotSegments, gotRegions = PackedCodeSegments()
	require.Equal(t, segments, gotSegments)
	require.True(t, gotRegions >= 1 && gotRegions <= regions, "%d regions", gotRegions)
}

func TestPacksCodeSegment(t *testing.T) {
	requirePacksCode(t)
	require.False(t, PacksCodeSegment(0))
	require.True(t, PacksCodeSegment(1))
	require.True(t, PacksCodeSegment(PackedCodeSegmentMax))
	require.False(t, PacksCodeSegment(PackedCodeSegmentMax+1))
	require.False(t, IsPackedCodeSegment(nil))
	require.False(t, IsPackedCodeSegment(make([]byte, 64)))
}

// Segments are allocated, written and freed from many goroutines at once, as modules are compiled
// and collected: none overlaps another while both are allocated.
func TestAllocCodeSegment_concurrent(t *testing.T) {
	requirePacksCode(t)
	segments, _ := PackedCodeSegments()
	const workers, rounds = 8, 400
	errs := make(chan error, workers)
	for g := 0; g < workers; g++ {
		go func(g int) {
			rng := rand.New(rand.NewSource(int64(g)))
			type held struct {
				code []byte
				tag  byte
			}
			var mine []held
			check := func(h held) error {
				for i, b := range h.code {
					if b != h.tag {
						return fmt.Errorf("worker %d: byte %d of a segment of %d is %#x, not %#x", g, i, len(h.code), b, h.tag)
					}
				}
				return nil
			}
			for r := 0; r < rounds; r++ {
				if len(mine) > 0 && rng.Intn(3) == 0 {
					i := rng.Intn(len(mine))
					h := mine[i]
					mine[i] = mine[len(mine)-1]
					mine = mine[:len(mine)-1]
					if err := check(h); err != nil {
						errs <- err
						return
					}
					if err := MunmapCodeSegment(h.code); err != nil {
						errs <- err
						return
					}
					continue
				}
				size := 1 + rng.Intn(3000)
				if rng.Intn(20) == 0 {
					size = 1 + rng.Intn(PackedCodeSegmentMax)
				}
				code, w, err := AllocCodeSegment(size)
				if err != nil {
					errs <- err
					return
				}
				h := held{code: code, tag: byte(g*31 + r)}
				for i := range w {
					w[i] = h.tag
				}
				if err := SealCodeSegment(code); err != nil {
					errs <- err
					return
				}
				mine = append(mine, h)
			}
			for _, h := range mine {
				if err := check(h); err != nil {
					errs <- err
					return
				}
				if err := MunmapCodeSegment(h.code); err != nil {
					errs <- err
					return
				}
			}
			errs <- nil
		}(g)
	}
	for g := 0; g < workers; g++ {
		require.NoError(t, <-errs)
	}
	n, _ := PackedCodeSegments()
	require.Equal(t, segments, n)
}
