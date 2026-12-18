package interval

import "math/rand/v2"

// node is a node of the augmented treap, one treap per domain.
//
// The treap is a binary search tree in the sort order of the intervals
// (lo ascending, hi descending) and a max-heap in the priorities. The
// priority is a hash of the bounds, so the shape of a treap depends only on
// the set of intervals, not on the order of the updates.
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

// cow returns n itself for in place updates and a shallow copy of n for
// persistent updates: copy on write.
func cow[T any](n *node[T], persist bool) *node[T] {
	if persist {
		c := *n
		return &c
	}
	return n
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

// seed makes the priorities unpredictable from outside the process, a
// protection against inputs crafted to unbalance the treaps. Within a
// process the priorities, and so the shapes, are deterministic.
//
// It must be global: Union and Equal rely on all trees of the process
// using the same priorities.
//
//nolint:gochecknoglobals // process-wide hash seed, set once, read only
var seed = rand.Uint64()

// mix is the 64-bit finalizer of MurmurHash3.
func mix(x uint64) uint64 {
	x ^= x >> 33
	x *= 0xff51afd7ed558ccd
	x ^= x >> 33
	x *= 0xc4ceb9fe1a85ec53
	x ^= x >> 33
	return x
}

// prio returns the heap priority of the interval [lo, hi].
func prio(lo, hi Uint128) uint32 {
	h := mix(seed ^ lo.Hi)
	h = mix(h ^ lo.Lo)
	h = mix(h ^ hi.Hi)
	h = mix(h ^ hi.Lo)
	return uint32(h >> 32)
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

// ---- treap algorithms ----
//
// A treap keeps two orders at once:
//
//   - search tree order: everything in the left subtree of a node sorts
//     before it, everything in the right subtree after it (cmpKey);
//   - heap order: a node has a higher priority than its children (above).
//
// For a given set of intervals and priorities exactly one tree satisfies
// both. Since the priorities are hashes, i.e. random-like, that tree is
// balanced with high probability: the expected depth is O(log n).
//
// The algorithms are built from two primitives:
//
//   - split cuts a treap at a key into the part before and the part after
//     it, walking down one path;
//   - join glues two treaps together, all keys of the first before all keys
//     of the second, walking down the right spine of the first and the left
//     spine of the second.
//
// After any change of the children, a node recalculates its augmented
// fields maxHi and count from its children (recalc). Every algorithm
// changes only the nodes on one or two paths, and recalculates them bottom
// up on the way back from the recursion.
//
// All algorithms take a persist flag: false updates the nodes in place,
// true copies every node it changes and leaves the input unchanged
// (cow, copy on write). The copies are exactly the nodes on the changed
// paths, all other subtrees are shared between the old and the new treap.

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

// insert inserts the leaf m into the treap n and returns the new root. An
// item with the same bounds is replaced by the item of m.
func insert[T any](n, m *node[T], persist bool) *node[T] {
	if n == nil {
		return m
	}

	c := cmpKey(m.lo, m.hi, n.lo, n.hi)
	if c == 0 {
		// same bounds, same priority: the shape stays, only the item changes
		n = cow(n, persist)
		n.item = m.item
		return n
	}

	if above(m, n) {
		// m has a higher priority than n, so heap order puts m here, as root
		// of this subtree. Its children are the intervals of the subtree
		// before and after m: split cuts the subtree at the key of m.
		//
		// The bounds of m are not in the subtree: an equal interval had the
		// priority of m and could not be below n.
		m.left, _, m.right = split(n, m.lo, m.hi, persist)
		m.recalc()
		return m
	}

	// n stays above m: descend into the side where m belongs by search
	// tree order, and recalculate n on the way back
	n = cow(n, persist)
	if c < 0 {
		n.left = insert(n.left, m, persist)
	} else {
		n.right = insert(n.right, m, persist)
	}
	n.recalc()
	return n
}

// split splits the treap n into the treaps of the intervals before, equal
// to and after [lo, hi].
func split[T any](n *node[T], lo, hi Uint128, persist bool) (left, mid, right *node[T]) {
	if n == nil {
		return nil, nil, nil
	}

	n = cow(n, persist)
	switch c := cmpKey(n.lo, n.hi, lo, hi); {
	case c < 0:
		// n and its left subtree are before the key. The cut runs through
		// the right subtree: its part before the key becomes the new right
		// child of n, its part after the key is returned as right.
		left, mid, right = split(n.right, lo, hi, persist)
		n.right = left
		n.recalc()
		return n, mid, right
	case c > 0:
		// mirror image: n and its right subtree are after the key
		left, mid, right = split(n.left, lo, hi, persist)
		n.left = right
		n.recalc()
		return left, mid, n
	default:
		// n is the key itself: its subtrees are the two parts
		left, right = n.left, n.right
		n.left, n.right = nil, nil
		n.recalc()
		return left, n, right
	}
}

// join joins the treaps a and b, all intervals of a sort before those of b.
func join[T any](a, b *node[T], persist bool) *node[T] {
	if a == nil {
		return b
	}
	if b == nil {
		return a
	}

	// The root with the higher priority becomes the root of the result.
	// If it is a, all of b sorts after a and its left subtree, so b is
	// joined into the right subtree of a; if it is b, a is joined into the
	// left subtree of b.
	if above(a, b) {
		a = cow(a, persist)
		a.right = join(a.right, b, persist)
		a.recalc()
		return a
	}

	b = cow(b, persist)
	b.left = join(a, b.left, persist)
	b.recalc()
	return b
}

// remove removes the interval [lo, hi] from the treap n, it returns the new
// root and whether the interval was found. If not, n is returned unchanged.
func remove[T any](n *node[T], lo, hi Uint128, persist bool) (*node[T], bool) {
	if n == nil {
		return nil, false
	}

	c := cmpKey(lo, hi, n.lo, n.hi)
	if c == 0 {
		// n is the interval: its subtrees, all left keys before all right
		// keys, are joined and take its place
		return join(n.left, n.right, persist), true
	}

	// descend; the nodes on the path are copied and recalculated only if
	// the interval was found, a miss changes nothing
	var child *node[T]
	var found bool
	if c < 0 {
		child, found = remove(n.left, lo, hi, persist)
	} else {
		child, found = remove(n.right, lo, hi, persist)
	}
	if !found {
		return n, false
	}

	n = cow(n, persist)
	if c < 0 {
		n.left = child
	} else {
		n.right = child
	}
	n.recalc()
	return n, true
}

// replace returns a copy of the treap n, in which the item of the interval
// [lo, hi] is replaced; only the path to it is copied. The interval must
// exist in n.
func replace[T any](n *node[T], lo, hi Uint128, item T) *node[T] {
	n = cow(n, true)
	switch c := cmpKey(lo, hi, n.lo, n.hi); {
	case c < 0:
		n.left = replace(n.left, lo, hi, item)
	case c > 0:
		n.right = replace(n.right, lo, hi, item)
	default:
		n.item = item
	}
	return n
}

// union merges the treaps a and b. For an interval in both treaps the item
// of b is taken if bWins, else the item of a.
//
// With persist both inputs stay unchanged, the result shares the unchanged
// subtrees with them. Without persist both inputs are consumed.
func union[T any](a, b *node[T], persist, bWins bool) *node[T] {
	if a == nil {
		return b
	}
	if b == nil {
		return a
	}

	// The root with the higher priority becomes the root of the result.
	// Swap so that it is a; then the item rule swaps too.
	if above(b, a) {
		a, b = b, a
		bWins = !bWins
	}

	// Cut b at the key of a. The part before the key belongs into the left
	// subtree of a, the part after it into the right subtree; both are
	// merged recursively. An interval of b equal to a (dupe) is dropped,
	// only its item may survive.
	left, dupe, right := split(b, a.lo, a.hi, persist)

	a = cow(a, persist)
	if dupe != nil && bWins {
		a.item = dupe.item
	}
	a.left = union(a.left, left, persist, bWins)
	a.right = union(a.right, right, persist, bWins)
	a.recalc()
	return a
}

// build returns the treap of the nodes ns, which must be leaves in sort
// order without duplicates. It runs in O(n): the treap is the Cartesian
// tree of the priorities, built with a stack of the right spine.
func build[T any](ns []*node[T]) *node[T] {
	if len(ns) == 0 {
		return nil
	}

	// The nodes arrive in sort order, so each new node is the rightmost
	// node so far: it ends up on the right spine, the path from the root
	// always to the right. spine holds that path, root first; priorities
	// decrease along it (heap order).
	//
	// For a new node n, the spine nodes with a lower priority than n must
	// be below n. They are the tail of the spine: pop them. The last
	// popped one, the highest of them, takes the rest of the popped chain
	// with it and becomes the left child of n (they all sort before n).
	// Then n becomes the right child of the new spine end and is pushed.
	//
	// Every node is pushed and popped at most once: O(n).
	spine := make([]*node[T], 0, 64)
	for _, n := range ns {
		var last *node[T]
		for len(spine) > 0 && above(n, spine[len(spine)-1]) {
			last = spine[len(spine)-1]
			spine = spine[:len(spine)-1]
		}
		n.left = last
		if len(spine) > 0 {
			spine[len(spine)-1].right = n
		}
		spine = append(spine, n)
	}

	// the first node of the spine is the root; the augmented fields are
	// set in one pass at the end, children before parents

	root := spine[0]
	recalcAll(root)
	return root
}

// recalcAll recalculates the augmented fields of all nodes, bottom up.
func recalcAll[T any](n *node[T]) {
	if n == nil {
		return
	}
	recalcAll(n.left)
	recalcAll(n.right)
	n.recalc()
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
// parallel walk is enough.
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
