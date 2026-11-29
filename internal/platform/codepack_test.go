package platform

import (
	"math/rand"
	"testing"

	"github.com/samyfodil/wazy/internal/testing/require"
)

func TestUnitSet_take(t *testing.T) {
	s := newUnitSet(8)
	first, ok := s.take(3)
	require.True(t, ok)
	require.Equal(t, 0, first)
	first, ok = s.take(3)
	require.True(t, ok)
	require.Equal(t, 3, first)
	require.Equal(t, 6, s.taken)

	_, ok = s.take(0)
	require.False(t, ok)
	_, ok = s.take(3)
	require.False(t, ok)

	// Units 0, 1, 6 and 7 are free now, and they are not four in a row: a segment does not go
	// around the end of its region.
	s.give(0, 2)
	_, ok = s.take(4)
	require.False(t, ok)
	_, ok = s.take(3)
	require.False(t, ok)
	require.Equal(t, 4, s.taken)

	// The search goes on from where the last one ended, and then from the beginning.
	first, ok = s.take(2)
	require.True(t, ok)
	require.Equal(t, 6, first)
	first, ok = s.take(1)
	require.True(t, ok)
	require.Equal(t, 0, first)
	first, ok = s.take(1)
	require.True(t, ok)
	require.Equal(t, 1, first)
	require.Equal(t, 8, s.taken)
	_, ok = s.take(1)
	require.False(t, ok)
}

// A run that begins before where the search began and ends after it is found.
func TestUnitSet_take_runOverWhereTheSearchBegan(t *testing.T) {
	s := newUnitSet(16)
	_, ok := s.take(16)
	require.True(t, ok)
	s.give(6, 4)
	s.next = 8
	first, ok := s.take(4)
	require.True(t, ok)
	require.Equal(t, 6, first)
	require.Equal(t, 10, s.next)

	// And one that begins at the beginning when the search began in the middle.
	s = newUnitSet(16)
	_, ok = s.take(8)
	require.True(t, ok)
	s.give(0, 8)
	require.Equal(t, 8, s.next)
	first, ok = s.take(12)
	require.True(t, ok)
	require.Equal(t, 0, first)
}

func TestUnitSet_give_notTaken(t *testing.T) {
	s := newUnitSet(8)
	_, ok := s.take(2)
	require.True(t, ok)
	require.Error(t, require.CapturePanic(func() { s.give(1, 2) }))
}

// take finds a run whenever there is one, never hands a unit out twice, and counts what is taken.
func TestUnitSet_model(t *testing.T) {
	for _, units := range []int{1, 63, 64, 65, 200, 1024} {
		rng := rand.New(rand.NewSource(int64(units)))
		s := newUnitSet(units)
		model := make([]bool, units)
		type run struct{ first, n int }
		var runs []run
		taken := 0
		for step := 0; step < 20000; step++ {
			if len(runs) > 0 && rng.Intn(5) < 2 {
				i := rng.Intn(len(runs))
				r := runs[i]
				runs[i] = runs[len(runs)-1]
				runs = runs[:len(runs)-1]
				s.give(r.first, r.n)
				for j := r.first; j < r.first+r.n; j++ {
					model[j] = false
				}
				taken -= r.n
			} else {
				n := 1 + rng.Intn(1+units/8)
				if rng.Intn(8) == 0 {
					n = 1 + rng.Intn(units)
				}
				fits := false
				for j, free := 0, 0; j < units && !fits; j++ {
					if model[j] {
						free = 0
					} else if free++; free == n {
						fits = true
					}
				}
				first, ok := s.take(n)
				require.Equal(t, fits, ok)
				if !ok {
					continue
				}
				require.True(t, first >= 0 && first+n <= units)
				for j := first; j < first+n; j++ {
					require.False(t, model[j])
					model[j] = true
				}
				runs = append(runs, run{first, n})
				taken += n
			}
			require.Equal(t, taken, s.taken)
		}
		for j := range model {
			require.Equal(t, model[j], s.isTaken(j))
		}
	}
}
