package widgets

import (
	"math/rand"
	"runtime"
	"slices"
	"testing"
)

// TestOrderedMapKeepsTheOrderOfAPlainList puts, removes and looks up keys at random, small and
// large maps, and compares every step with a plain list of the keys in the order they were put.
func TestOrderedMapKeepsTheOrderOfAPlainList(t *testing.T) {
	tests := []struct {
		name string
		keys int // the keys are 0 to keys-1
		ops  int
	}{
		{"a small map", 6, 2000},
		{"around the size of a map with an index", 12, 4000},
		{"a large map", 200, 20000},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rnd := rand.New(rand.NewSource(int64(tt.keys)))
			var m orderedMap[int, int]
			var keys, vals []int // the model
			for op := 0; op < tt.ops; op++ {
				k := rnd.Intn(tt.keys)
				at := slices.Index(keys, k)
				switch rnd.Intn(3) {
				case 0:
					m.put(k, op)
					if at < 0 {
						keys, vals = append(keys, k), append(vals, op)
					} else {
						vals[at] = op
					}
				case 1:
					m.remove(k)
					if at >= 0 {
						keys, vals = slices.Delete(keys, at, at+1), slices.Delete(vals, at, at+1)
					}
				default:
					v, ok := m.get(k)
					if ok != (at >= 0) || (ok && v != vals[at]) {
						t.Fatalf("op %d: get(%d) = %d, %v; want %v", op, k, v, ok, at >= 0)
					}
				}
				if !slices.Equal(m.keys, keys) || !slices.Equal(m.vals, vals) {
					t.Fatalf("op %d: keys %v vals %v; want %v %v", op, m.keys, m.vals, keys, vals)
				}
			}
		})
	}
}

// TestOrderedMapRemovesManyKeysWithoutAMapForEach takes all the keys of a large map away from the
// first, as an inherited element loses its dependents when a tree is taken down: no map is made
// for each removal (step 73.4: 4,000 removals took seconds in WebAssembly).
func TestOrderedMapRemovesManyKeysWithoutAMapForEach(t *testing.T) {
	tests := []struct {
		name  string
		first bool // remove from the first key, else from the last
	}{
		{"from the first", true},
		{"from the last", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var m orderedMap[int, int]
			const n = 2000
			for i := 0; i < n; i++ {
				m.put(i, i)
			}
			m.get(0) // the index is made
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			for i := 0; i < n; i++ {
				k := i
				if !tt.first {
					k = n - 1 - i
				}
				m.remove(k)
			}
			runtime.ReadMemStats(&after)
			// Before the step every removal made a map of the keys left: 2,000 maps.
			if allocs := after.Mallocs - before.Mallocs; allocs > 20 {
				t.Errorf("removing %d keys made %d allocations", n, allocs)
			}
			if m.len() != 0 {
				t.Errorf("%d keys are left", m.len())
			}
		})
	}
}
