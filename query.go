package interval

import (
	"iter"
	"slices"
)

// The queries take any type that implements Interval as argument, e.g. an
// iprange.IPRange for a tree of rules. Only the domain and the bounds of
// the argument are used. A query with invalid bounds, lo > hi, finds
// nothing.

// Get returns the item with the domain and bounds of q, and whether it
// exists.
func (t *Tree[T]) Get[Q Interval](q Q) (item T, ok bool) {
	dom, lo, hi := q.Bounds()
	if n := find(t.root(dom), lo, hi); n != nil {
		return n.item, true
	}
	return
}

// Lookup returns the most specific item that covers q, and whether one
// exists. An item covers q if item.lo <= q.lo and q.hi <= item.hi; an item
// with the bounds of q covers q.
//
// Most specific is the last covering item in the sort order: the one with
// the largest lo, and of those the one with the smallest hi. For nested
// intervals, e.g. IP prefixes, this is the smallest covering interval, the
// longest prefix match. For overlapping intervals it is not necessarily
// the shortest one: for q = [5, 6] and the items [1, 7] and [4, 100],
// Lookup returns [4, 100].
func (t *Tree[T]) Lookup[Q Interval](q Q) (item T, ok bool) {
	dom, lo, hi := q.Bounds()
	if less(hi, lo) {
		return
	}
	if n := lookup(t.root(dom), lo, hi); n != nil {
		return n.item, true
	}
	return
}

// LookupOuter returns the least specific item that covers q, and whether
// one exists: the first covering item in the sort order, the one with the
// smallest lo, and of those the one with the largest hi. For nested
// intervals this is the largest covering interval.
func (t *Tree[T]) LookupOuter[Q Interval](q Q) (item T, ok bool) {
	dom, lo, hi := q.Bounds()
	if less(hi, lo) {
		return
	}
	if n := lookupOuter(t.root(dom), lo, hi); n != nil {
		return n.item, true
	}
	return
}

// Overlaps reports whether any item overlaps q, i.e. shares at least one
// point with q. The bounds are inclusive, so [1, 3] and [3, 5] overlap.
func (t *Tree[T]) Overlaps[Q Interval](q Q) bool {
	dom, lo, hi := q.Bounds()
	if less(hi, lo) {
		return false
	}
	return overlaps(t.root(dom), lo, hi)
}

// Supersets returns an iterator over all items that cover q, in sort
// order: from the least to the most specific. An item with the bounds of q
// is included, as the last one.
func (t *Tree[T]) Supersets[Q Interval](q Q) iter.Seq[T] {
	dom, lo, hi := q.Bounds()
	return func(yield func(T) bool) {
		if !less(hi, lo) {
			t.root(dom).supersets(lo, hi, yield)
		}
	}
}

// Subsets returns an iterator over all items that are covered by q, in
// sort order. An item with the bounds of q is included, as the first one.
func (t *Tree[T]) Subsets[Q Interval](q Q) iter.Seq[T] {
	dom, lo, hi := q.Bounds()
	return func(yield func(T) bool) {
		if !less(hi, lo) {
			t.root(dom).subsets(lo, hi, yield)
		}
	}
}

// Overlapping returns an iterator over all items that overlap q, in sort
// order, see [Tree.Overlaps].
func (t *Tree[T]) Overlapping[Q Interval](q Q) iter.Seq[T] {
	dom, lo, hi := q.Bounds()
	return func(yield func(T) bool) {
		if !less(hi, lo) {
			t.root(dom).overlapping(lo, hi, yield)
		}
	}
}

// Before returns an iterator over all items that end before q starts,
// item.hi < q.lo, in sort order. In Allen's interval algebra: the items
// that precede q.
func (t *Tree[T]) Before[Q Interval](q Q) iter.Seq[T] {
	dom, lo, hi := q.Bounds()
	return func(yield func(T) bool) {
		if !less(hi, lo) {
			t.root(dom).before(lo, yield)
		}
	}
}

// After returns an iterator over all items that start after q ends,
// q.hi < item.lo, in sort order. In Allen's interval algebra: the items
// that are preceded by q.
func (t *Tree[T]) After[Q Interval](q Q) iter.Seq[T] {
	dom, lo, hi := q.Bounds()
	return func(yield func(T) bool) {
		if !less(hi, lo) {
			t.root(dom).after(hi, yield)
		}
	}
}

// All returns an iterator over all items, in sort order, domains in
// ascending order.
func (t *Tree[T]) All() iter.Seq[T] {
	return func(yield func(T) bool) {
		if t == nil {
			return
		}
		for _, root := range t.roots {
			if !root.all(yield) {
				return
			}
		}
	}
}

// Backward returns an iterator over all items in reverse sort order,
// domains in descending order.
func (t *Tree[T]) Backward() iter.Seq[T] {
	return func(yield func(T) bool) {
		if t == nil {
			return
		}
		for _, root := range slices.Backward(t.roots) {
			if !root.backward(yield) {
				return
			}
		}
	}
}

// ---- treap queries ----
//
// The queries walk the treap in sort order, or in reverse, and skip the
// subtrees that can't hold a result. Two facts make the skipping possible:
//
//   - the search tree order: the left subtree of a node sorts before it,
//     the right subtree after it; so a whole side can be excluded by the
//     lo of a single node;
//   - the augmentation maxHi, the largest hi in a subtree: if it is below
//     a bound of the query, no interval of the subtree reaches that far.
//
// The loops descend to the right (or left) child by iteration instead of
// recursion: the recursion is only needed for the side that must be
// visited first, the other side is the tail of the walk.
//
// The pruning rules, for a query [lo, hi]:
//
//   - maxHi < hi: no interval in the subtree reaches hi, none covers q.
//   - maxHi < lo: no interval in the subtree reaches lo, none overlaps q.
//   - n sorts after q: n and its right subtree can't cover q, they start
//     later, or at lo but end before hi.
//   - n sorts before q: n and its left subtree can't be covered by q.
//   - n.lo > hi: n and its right subtree start after q.

// lookup returns the last node in sort order that covers [lo, hi], or nil.
func lookup[T any](n *node[T], lo, hi Uint128) *node[T] {
	for n != nil {
		if less(n.maxHi, hi) {
			return nil
		}

		c := cmpKey(n.lo, n.hi, lo, hi)
		if c > 0 {
			// n sorts after q: neither n nor its right subtree can cover
			// q, only the left subtree remains
			n = n.left
			continue
		}
		if c == 0 {
			// equal bounds: n covers q, and nothing after n can
			return n
		}

		// n sorts before q. The wanted interval is the last covering one
		// in sort order, so search the right subtree first, it sorts after
		// n; then n itself; then the left subtree, it sorts before n.
		if r := lookup(n.right, lo, hi); r != nil {
			return r
		}
		if n.covers(lo, hi) {
			return n
		}
		n = n.left
	}
	return nil
}

// lookupOuter returns the first node in sort order that covers [lo, hi],
// or nil.
func lookupOuter[T any](n *node[T], lo, hi Uint128) *node[T] {
	for n != nil {
		if less(n.maxHi, hi) {
			return nil
		}

		if cmpKey(n.lo, n.hi, lo, hi) > 0 {
			// n sorts after q: neither n nor its right subtree can cover q
			n = n.left
			continue
		}

		// the mirror image of lookup: the first covering interval in sort
		// order is wanted, so the left subtree first, then n, then right
		if l := lookupOuter(n.left, lo, hi); l != nil {
			return l
		}
		if n.covers(lo, hi) {
			return n
		}
		n = n.right
	}
	return nil
}

// overlaps reports whether any node overlaps [lo, hi].
func overlaps[T any](n *node[T], lo, hi Uint128) bool {
	for n != nil {
		if less(n.maxHi, lo) {
			// no interval in this subtree reaches lo
			return false
		}
		if !less(hi, n.lo) && !less(n.hi, lo) {
			// n.lo <= hi and n.hi >= lo: n overlaps q
			return true
		}
		// the left subtree starts at or before n.lo; whether one of its
		// intervals reaches lo, only its maxHi can tell
		if overlaps(n.left, lo, hi) {
			return true
		}
		if less(hi, n.lo) {
			// n and its right subtree start after hi
			return false
		}
		n = n.right
	}
	return false
}

// ---- iterators ----
//
// The iterators walk the treap in order: left subtree, node, right
// subtree; Backward the other way round. They return false as soon as
// yield returns false, i.e. the caller broke out of its range loop; every
// level then returns at once, the walk stops.

func (n *node[T]) all(yield func(T) bool) bool {
	return n == nil || (n.left.all(yield) && yield(n.item) && n.right.all(yield))
}

func (n *node[T]) backward(yield func(T) bool) bool {
	return n == nil || (n.right.backward(yield) && yield(n.item) && n.left.backward(yield))
}

// supersets yields the nodes that cover [lo, hi]: n.lo <= lo, n.hi >= hi.
func (n *node[T]) supersets(lo, hi Uint128, yield func(T) bool) bool {
	for n != nil {
		if less(n.maxHi, hi) {
			// no interval in this subtree reaches hi
			return true
		}
		if cmpKey(n.lo, n.hi, lo, hi) > 0 {
			// n sorts after q: neither n nor its right subtree covers q
			n = n.left
			continue
		}
		if !n.left.supersets(lo, hi, yield) {
			return false
		}
		if n.covers(lo, hi) && !yield(n.item) {
			return false
		}
		n = n.right
	}
	return true
}

// subsets yields the nodes covered by [lo, hi]: lo <= n.lo, n.hi <= hi.
// There is no augmentation to skip subtrees by hi, see the complexity in
// the documentation of Tree.
func (n *node[T]) subsets(lo, hi Uint128, yield func(T) bool) bool {
	for n != nil {
		if cmpKey(n.lo, n.hi, lo, hi) < 0 {
			// n sorts before q: n starts before lo, or at lo but ends
			// after hi; the same holds for its left subtree
			n = n.right
			continue
		}
		if less(hi, n.lo) {
			// n and its right subtree start after hi
			n = n.left
			continue
		}
		// n starts inside q; it is a subset if it also ends inside
		if !n.left.subsets(lo, hi, yield) {
			return false
		}
		if !less(hi, n.hi) && !yield(n.item) {
			return false
		}
		n = n.right
	}
	return true
}

// overlapping yields the nodes that overlap [lo, hi]: n.lo <= hi and
// n.hi >= lo.
func (n *node[T]) overlapping(lo, hi Uint128, yield func(T) bool) bool {
	for n != nil {
		if less(n.maxHi, lo) {
			// no interval in this subtree reaches lo
			return true
		}
		if less(hi, n.lo) {
			// n and its right subtree start after hi
			n = n.left
			continue
		}
		// n starts at or before hi; it overlaps if it reaches lo
		if !n.left.overlapping(lo, hi, yield) {
			return false
		}
		if !less(n.hi, lo) && !yield(n.item) {
			return false
		}
		n = n.right
	}
	return true
}

// before yields the nodes with n.hi < lo, those that end before q starts.
// Only lo of the nodes can prune, there is no augmentation for a smallest
// hi, see the complexity in the documentation of Tree.
func (n *node[T]) before(lo Uint128, yield func(T) bool) bool {
	for n != nil {
		if !less(n.lo, lo) {
			// n and its right subtree start at or after lo
			n = n.left
			continue
		}
		if !n.left.before(lo, yield) {
			return false
		}
		if less(n.hi, lo) && !yield(n.item) {
			return false
		}
		n = n.right
	}
	return true
}

// after yields the nodes with n.lo > hi, those that start after q ends.
func (n *node[T]) after(hi Uint128, yield func(T) bool) bool {
	for n != nil {
		if !less(hi, n.lo) {
			// n and its left subtree start at or before hi
			n = n.right
			continue
		}
		if !n.left.after(hi, yield) || !yield(n.item) {
			return false
		}
		// all of the right subtree starts after n
		return n.right.all(yield)
	}
	return true
}
