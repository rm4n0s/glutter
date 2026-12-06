package widgets

// smallOrdered is the most entries that an orderedSet or an orderedMap holds in a slice alone,
// searched in order; past it they also keep a map. Most hold one to three (the inherited widgets
// an element depends on, the aspects of a model it depends on): a map for each would be most of
// what a short Text keeps (step 72.6).
const smallOrdered = 8

// orderedSet is a set that keeps the order of insertion, so that the messages
// and the processing order of the framework do not depend on map iteration.
type orderedSet[T comparable] struct {
	items []T
	set   map[T]struct{} // when there are more than smallOrdered items
}

func (s *orderedSet[T]) add(v T) bool {
	if s.has(v) {
		return false
	}
	s.items = append(s.items, v)
	switch {
	case s.set != nil:
		s.set[v] = struct{}{}
	case len(s.items) > smallOrdered:
		s.set = make(map[T]struct{}, len(s.items))
		for _, x := range s.items {
			s.set[x] = struct{}{}
		}
	}
	return true
}

func (s *orderedSet[T]) has(v T) bool {
	if s.set != nil {
		_, ok := s.set[v]
		return ok
	}
	for _, x := range s.items {
		if x == v {
			return true
		}
	}
	return false
}

func (s *orderedSet[T]) len() int { return len(s.items) }

func (s *orderedSet[T]) clear() {
	s.items = nil
	s.set = nil
}

// orderedMap is a map that keeps the order in which keys were first put.
type orderedMap[K comparable, V any] struct {
	keys []K
	vals []V
	idx  map[K]int // the index of each key, when there are more than smallOrdered
	// stale is whether a key was removed since idx was made: idx is made again at the next
	// look-up, so that removing n keys one after the other (an inherited element that loses
	// its dependents when a tree is taken down) does not make n maps of n keys (step 73.4).
	stale bool
}

// index returns the index of the key in keys, or -1.
func (m *orderedMap[K, V]) index(k K) int {
	if m.stale {
		m.reindex()
	}
	if m.idx != nil {
		if i, ok := m.idx[k]; ok {
			return i
		}
		return -1
	}
	for i, x := range m.keys {
		if x == k {
			return i
		}
	}
	return -1
}

func (m *orderedMap[K, V]) get(k K) (V, bool) {
	if i := m.index(k); i >= 0 {
		return m.vals[i], true
	}
	var zero V
	return zero, false
}

func (m *orderedMap[K, V]) put(k K, v V) {
	if i := m.index(k); i >= 0 {
		m.vals[i] = v
		return
	}
	m.keys = append(m.keys, k)
	m.vals = append(m.vals, v)
	switch {
	case m.idx != nil:
		m.idx[k] = len(m.keys) - 1
	case len(m.keys) > smallOrdered:
		m.reindex()
	}
}

// reindex makes the map of the indices of the keys again, in the map it had when it had one.
func (m *orderedMap[K, V]) reindex() {
	if m.idx == nil {
		m.idx = make(map[K]int, len(m.keys))
	} else {
		clear(m.idx)
	}
	for i, x := range m.keys {
		m.idx[x] = i
	}
	m.stale = false
}

func (m *orderedMap[K, V]) remove(k K) {
	// A stale index is not made again for a removal: the keys are searched in order, which
	// finds at once the first key, the one that a tree taken down removes.
	i := -1
	if m.idx != nil && !m.stale {
		if j, ok := m.idx[k]; ok {
			i = j
		}
	} else {
		for j, x := range m.keys {
			if x == k {
				i = j
				break
			}
		}
	}
	if i < 0 {
		return
	}
	// The last places are cleared, so that the arrays do not keep what was removed.
	n := len(m.keys) - 1
	copy(m.keys[i:], m.keys[i+1:])
	copy(m.vals[i:], m.vals[i+1:])
	var zeroK K
	var zeroV V
	m.keys[n], m.vals[n] = zeroK, zeroV
	m.keys, m.vals = m.keys[:n], m.vals[:n]
	if m.idx != nil {
		if len(m.keys) <= smallOrdered {
			m.idx, m.stale = nil, false
		} else {
			m.stale = true
		}
	}
}

func (m *orderedMap[K, V]) len() int { return len(m.keys) }

func (m *orderedMap[K, V]) clear() {
	m.keys, m.vals, m.idx, m.stale = nil, nil, nil, false
}
