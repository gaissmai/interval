package interval

import "hash/maphash"

// node is a node of the augmented treap, one treap per domain.
//
// The treap is a binary search tree in the sort order of the intervals
// (lo ascending, hi descending) and a max-heap in the priorities. The
// priority is a hash of the bounds, so within a process the shape of a
// treap depends only on the set of intervals, not on the order of the
// updates; the seed of the hash is random per process.
//
// The augmentation maxHi, the largest hi in the subtree, lets the queries
// skip subtrees that end before the query starts. count is the number of
// nodes in the subtree; it fills the padding after prio and gives Size in
// O(1), also for persistent versions.
type node[T any] struct {
	left, right *node[T]

	lo, hi Uint128 // bounds of item, cached from Bounds at insert
	maxHi  Uint128 // largest hi in this subtree

	prio  uint32 // heap priority, hash of lo and hi
	count uint32 // number of nodes in this subtree

	item T
}

// newNode returns a leaf with the given bounds and item.
func newNode[T any](lo, hi Uint128, item T) *node[T] {
	return &node[T]{lo: lo, hi: hi, maxHi: hi, prio: prio(lo, hi), count: 1, item: item}
}

// recalc updates the augmented fields of n from its children, after a
// change of the children.
func (n *node[T]) recalc() {
	n.maxHi = n.hi
	n.count = 1
	if l := n.left; l != nil {
		if less(n.maxHi, l.maxHi) {
			n.maxHi = l.maxHi
		}
		n.count += l.count
	}
	if r := n.right; r != nil {
		if less(n.maxHi, r.maxHi) {
			n.maxHi = r.maxHi
		}
		n.count += r.count
	}
}

// ---- Uint128 and sort order ----

// less reports whether a < b.
func less(a, b Uint128) bool {
	return a.Hi < b.Hi || (a.Hi == b.Hi && a.Lo < b.Lo)
}

// cmp128 compares a and b, -1, 0 or +1.
func cmp128(a, b Uint128) int {
	switch {
	case a.Hi < b.Hi:
		return -1
	case a.Hi > b.Hi:
		return 1
	case a.Lo < b.Lo:
		return -1
	case a.Lo > b.Lo:
		return 1
	}
	return 0
}

// cmpKey is the sort order of the intervals: lo ascending, then hi
// descending, so that an interval sorts before the intervals it covers.
func cmpKey(alo, ahi, blo, bhi Uint128) int {
	if c := cmp128(alo, blo); c != 0 {
		return c
	}
	return cmp128(bhi, ahi)
}

// covers reports whether the interval of n covers [lo, hi].
func (n *node[T]) covers(lo, hi Uint128) bool {
	return !less(lo, n.lo) && !less(n.hi, hi)
}

// ---- priorities ----

// seed is the key of the hash for the priorities. It makes the priorities
// unpredictable from outside the process, a protection against inputs
// crafted to unbalance the treaps. Within a process the priorities, and so
// the shapes, are deterministic.
//
// It must be global: Union and Equal rely on all trees of the process
// using the same priorities.
//
//nolint:gochecknoglobals // process-wide hash seed, set once, read only
var seed = maphash.MakeSeed()

// prio returns the heap priority of the interval [lo, hi]: the upper 32
// bits of a keyed hash of its bounds. hash/maphash is a hash for hash
// tables, resistant to inputs crafted to collide; it costs about 10 ns,
// once per insert, the queries never compute it.
func prio(lo, hi Uint128) uint32 {
	return uint32(maphash.Comparable(seed, [4]uint64{lo.Hi, lo.Lo, hi.Hi, hi.Lo}) >> 32)
}

// above reports whether a belongs above b in the heap. Equal priorities of
// different intervals are ordered by the sort order, so the shape stays
// unique. a and b must have different bounds.
func above[T any](a, b *node[T]) bool {
	if a.prio != b.prio {
		return a.prio > b.prio
	}
	return cmpKey(a.lo, a.hi, b.lo, b.hi) < 0
}

// ---- reading ----

// find returns the node with the bounds [lo, hi], or nil.
func find[T any](n *node[T], lo, hi Uint128) *node[T] {
	for n != nil {
		switch c := cmpKey(lo, hi, n.lo, n.hi); {
		case c < 0:
			n = n.left
		case c > 0:
			n = n.right
		default:
			return n
		}
	}
	return nil
}

// cloneNodes returns a deep copy of the treap n. Items are copied with
// cloneFn, or by assignment if cloneFn is nil.
func cloneNodes[T any](n *node[T], cloneFn func(T) T) *node[T] {
	if n == nil {
		return nil
	}
	c := *n
	if cloneFn != nil {
		c.item = cloneFn(c.item)
	}
	c.left = cloneNodes(n.left, cloneFn)
	c.right = cloneNodes(n.right, cloneFn)
	return &c
}

// equalNodes reports whether the treaps a and b hold the same intervals
// with equal items. Equal sets of intervals have the same shape, so a
// parallel walk is enough. A shared subtree, a == b, is equal without
// comparing its items, see Tree.Equal.
func equalNodes[T any](a, b *node[T], eq func(T, T) bool) bool {
	if a == b {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	if a.lo != b.lo || a.hi != b.hi || a.count != b.count || !eq(a.item, b.item) {
		return false
	}
	return equalNodes(a.left, b.left, eq) && equalNodes(a.right, b.right, eq)
}
