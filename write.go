package interval

// This file holds the write path: the writer and the treap algorithms
// that change a treap.

// ---- writer ----

// writer decides what happens before a node of a treap is changed. It
// has three modes:
//
//	in place     the zero value: every change is done directly
//	persistent   persist: every node is copied before it is changed; the
//	             copies are the nodes on the changed paths, everything else
//	             is shared with the old version, which stays unchanged
//	transaction  owned != nil: like persistent, but each node is copied
//	             only once; the copies and the new nodes belong to the
//	             transaction and are changed in place afterwards
//
// All changes go through the methods below, so only the writer differs
// between these modes, not the algorithms. The rules for the algorithms:
//
//  1. Before a node is changed it is made writable, n = w.writable(n);
//     only the returned node may be changed.
//  2. If that gave a different node, the parent must point to it. The
//     algorithms are recursive and return the new root of the subtree,
//     the parent stores it in its child field on the way back; the parent
//     is writable then, see rule 1.
//  3. A new node is adopted when it becomes part of the treap, a node that
//     leaves the treap is released.
//
// The writer is passed by value: it is small, a flag and a map reference,
// and a pointer would make it escape to the heap on every update.
type writer[T any] struct {
	persist bool

	// owned holds the nodes the transaction created or copied, nil if
	// this is no transaction.
	owned map[*node[T]]struct{}
}

// writable returns the node to change instead of n: n itself in place or
// if the transaction owns it, otherwise a copy of n.
func (w writer[T]) writable(n *node[T]) *node[T] {
	switch {
	case w.owned != nil:
		if _, ok := w.owned[n]; ok {
			return n
		}
		c := *n
		w.owned[&c] = struct{}{}
		return &c
	case w.persist:
		c := *n
		return &c
	default:
		return n
	}
}

// adopt tells w that the new node n is now part of the treap. A
// transaction remembers it as its own, so later changes need no copy.
func (w writer[T]) adopt(n *node[T]) {
	if w.owned != nil {
		w.owned[n] = struct{}{}
	}
}

// release tells w that n is no longer part of the treap. A transaction
// removes it from its set: kept there, it would stay alive until the
// commit. In place and persistent there is nothing to do.
func (w writer[T]) release(n *node[T]) {
	if w.owned != nil {
		delete(w.owned, n)
	}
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
// All algorithms take a writer, which decides whether a node is changed
// in place or copied first, see writer. Persistent and in a transaction
// the copies are exactly the nodes on the changed paths, all other
// subtrees are shared between the old and the new treap.

// insert inserts the leaf m into the treap n and returns the new root. An
// item with the same bounds is replaced by the item of m. m must be a new
// node, not yet part of any treap.
func insert[T any](n, m *node[T], w writer[T]) *node[T] {
	if n == nil {
		w.adopt(m)
		return m
	}

	c := cmpKey(m.lo, m.hi, n.lo, n.hi)
	if c == 0 {
		// same bounds, same priority: the shape stays, only the item
		// changes; m is not used
		n = w.writable(n)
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
		m.left, _, m.right = split(n, m.lo, m.hi, w)
		m.recalc()
		w.adopt(m)
		return m
	}

	// n stays above m: descend into the side where m belongs by search
	// tree order, and recalculate n on the way back
	n = w.writable(n)
	if c < 0 {
		n.left = insert(n.left, m, w)
	} else {
		n.right = insert(n.right, m, w)
	}
	n.recalc()
	return n
}

// split splits the treap n into the treaps of the intervals before, equal
// to and after [lo, hi].
func split[T any](n *node[T], lo, hi Uint128, w writer[T]) (left, mid, right *node[T]) {
	if n == nil {
		return nil, nil, nil
	}

	n = w.writable(n)
	switch c := cmpKey(n.lo, n.hi, lo, hi); {
	case c < 0:
		// n and its left subtree are before the key. The cut runs through
		// the right subtree: its part before the key becomes the new right
		// child of n, its part after the key is returned as right.
		left, mid, right = split(n.right, lo, hi, w)
		n.right = left
		n.recalc()
		return n, mid, right
	case c > 0:
		// mirror image: n and its right subtree are after the key
		left, mid, right = split(n.left, lo, hi, w)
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
func join[T any](a, b *node[T], w writer[T]) *node[T] {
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
		a = w.writable(a)
		a.right = join(a.right, b, w)
		a.recalc()
		return a
	}

	b = w.writable(b)
	b.left = join(a, b.left, w)
	b.recalc()
	return b
}

// remove removes the interval [lo, hi] from the treap n, it returns the new
// root and whether the interval was found. If not, n is returned unchanged.
func remove[T any](n *node[T], lo, hi Uint128, w writer[T]) (*node[T], bool) {
	if n == nil {
		return nil, false
	}

	c := cmpKey(lo, hi, n.lo, n.hi)
	if c == 0 {
		// n is the interval: its subtrees, all left keys before all right
		// keys, are joined and take its place; n leaves the treap
		w.release(n)
		return join(n.left, n.right, w), true
	}

	// descend; the nodes on the path are copied and recalculated only if
	// the interval was found, a miss changes nothing
	var child *node[T]
	var found bool
	if c < 0 {
		child, found = remove(n.left, lo, hi, w)
	} else {
		child, found = remove(n.right, lo, hi, w)
	}
	if !found {
		return n, false
	}

	n = w.writable(n)
	if c < 0 {
		n.left = child
	} else {
		n.right = child
	}
	n.recalc()
	return n, true
}

// setItem replaces the item of the interval [lo, hi] in the treap n and
// returns the new root. The interval must exist in n. The path to it is
// made writable top down; the bounds stay, so neither the shape nor the
// augmentation changes.
func setItem[T any](n *node[T], lo, hi Uint128, item T, w writer[T]) *node[T] {
	n = w.writable(n)
	switch c := cmpKey(lo, hi, n.lo, n.hi); {
	case c < 0:
		n.left = setItem(n.left, lo, hi, item, w)
	case c > 0:
		n.right = setItem(n.right, lo, hi, item, w)
	default:
		n.item = item
	}
	return n
}

// union merges the treaps a and b. For an interval in both treaps the item
// of b is taken if bWins, else the item of a.
//
// In place both inputs are consumed. Persistent, the nodes of both inputs
// are copied before a change: the inputs stay unchanged, the result shares
// their unchanged subtrees. The same holds in a transaction, except for the
// nodes that the transaction owns, they are changed in place.
func union[T any](a, b *node[T], w writer[T], bWins bool) *node[T] {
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
	left, dupe, right := split(b, a.lo, a.hi, w)

	a = w.writable(a)
	if dupe != nil {
		if bWins {
			a.item = dupe.item
		}
		// the interval is a itself, the node of b leaves the treap
		w.release(dupe)
	}
	a.left = union(a.left, left, w, bWins)
	a.right = union(a.right, right, w, bWins)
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
