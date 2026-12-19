package interval

import (
	"cmp"
	"fmt"
	"iter"
	"slices"
	"sync"
)

// Uint128 is an unsigned 128-bit integer, the type of the interval bounds.
//
// It is an alias of an unnamed struct type, so a type can implement
// [Interval] without importing this package:
//
//	func (r MyRange) Bounds() (dom uint8, lo, hi struct{ Hi, Lo uint64 })
type Uint128 = struct{ Hi, Lo uint64 }

// Interval is implemented by the items of a [Tree] and by the arguments of
// its queries.
//
// Bounds returns the domain and the bounds of the interval. The bounds are
// inclusive, lo <= hi. Intervals of different domains are kept apart and
// never compared, e.g. IPv4 in domain 0 and IPv6 in domain 1.
//
// Bounds must be consistent: the same item must always return the same
// values. A Tree calls Bounds once per insert and once per query.
type Interval interface {
	Bounds() (dom uint8, lo, hi Uint128)
}

// Tree is a set of intervals, kept in an augmented treap per domain.
//
// The zero value is an empty tree, ready to use. Intervals are identified
// by their domain and bounds: an item with the bounds of a stored item
// replaces it.
//
// # Sort order
//
// Within a domain the intervals are sorted by lo ascending, then by hi
// descending: an interval comes before the intervals it covers. The
// iterators and [Tree.Fprint] use this order, domains in ascending order.
//
// # Persistence
//
// The methods Insert, Delete, Modify and Union update the tree in place.
// The methods InsertPersist, DeletePersist, ModifyPersist and UnionPersist
// leave the tree unchanged and return a new one. The new tree copies only
// the nodes on the path of the change and shares everything else with the
// old one, so an update costs a few allocations, O(log n). Old versions
// stay valid and unchanged as long as they are referenced.
//
// This allows lock-free readers with a single writer: the writer publishes
// each new version atomically, the readers use whatever version they
// loaded.
//
//	var current atomic.Pointer[interval.Tree[*Rule]]
//	current.Store(new(interval.Tree[*Rule]))
//
//	// writer, one goroutine
//	current.Store(current.Load().InsertPersist(rule))
//
//	// readers, any number of goroutines, no locks
//	rule, ok := current.Load().Lookup(iprange.FromAddr(ip))
//
// Items are not copied: all versions share them. If T is or contains a
// pointer, slice or map, never change a stored item in place; store a new
// item instead.
//
// Don't mix persistent updates with in place updates on versions that
// share nodes: an in place update would change the other versions too.
// [Tree.Clone] returns a tree that shares no nodes, in place updates are
// allowed on it again.
//
// Many updates at once are much cheaper in a transaction, see [Tree.Txn]:
// it copies each node only once and returns one new tree at the end,
// instead of a new version per update.
//
// # Copies
//
// A copy of a Tree by value shares all nodes with the original. Two checks
// catch copies: go vet's copylocks check reports them at compile time, and
// the in place updates panic on a copy at run time. The address of the
// tree is stored at its first in place update, so a copy made before is
// not caught.
//
// # Complexity
//
// The updates of a single interval (Insert, Delete, Modify and their
// persistent and transaction variants) and the queries Get, Lookup,
// LookupOuter and Overlaps take O(log n) expected time, the treap is
// balanced by its random priorities. Supersets and Overlapping take
// O((k+1) log n) for k results: apart from one search path, every subtree
// they enter holds a result.
//
// The operations on whole trees are not logarithmic. New sorts the items
// in O(n log n) and builds the treaps in O(n). Union and UnionPersist of
// trees with m and n intervals, m <= n, take O(m log(n/m + 1)) expected
// time for the merge; Union copies all nodes of its argument o first, which
// adds O(size(o)), whether o is the smaller or the larger tree. Clone,
// Equal, All and Backward take O(n), Equal less for versions that share
// nodes.
//
// Subsets, Before and After prune by lo only. Subsets also visits the
// intervals that start inside q but end after it, Before those that start
// before q and reach into it. For IP prefixes, whose nesting depth is
// bounded by the address length, these are few. Deeply nested intervals
// are the worst case: for [i, 3n-i], 1 <= i <= n, Before([n+1, n+1]) and
// Subsets([0, n]) visit all n intervals and return none.
//
// A domain holds at most 2^32-1 intervals.
type Tree[T Interval] struct {
	// used by the copylocks check of go vet
	_ [0]sync.Mutex

	// the address of this tree, stored by the first in place update; a
	// copy by value carries the address of the original, see copyCheck
	self *Tree[T]

	// the root of the treap per domain, nil while empty
	roots []*node[T]

	// set while Modify runs its callback, see copyCheck
	inModify bool
}

// Op is the operation returned by the callback of [Tree.Modify] and
// [Tree.ModifyPersist].
type Op int

const (
	// OpKeep leaves the tree unchanged: an existing interval keeps its
	// item, a missing one stays missing. It is the zero value, so a
	// callback that returns no Op changes nothing.
	OpKeep Op = iota

	// OpStore inserts the returned item, or replaces the existing one.
	OpStore

	// OpDelete deletes the interval if it exists; for a missing interval
	// it is the same as OpKeep.
	OpDelete
)

// String returns the name of the Op.
func (op Op) String() string {
	switch op {
	case OpKeep:
		return "OpKeep"
	case OpStore:
		return "OpStore"
	case OpDelete:
		return "OpDelete"
	default:
		return fmt.Sprintf("Op(%d)", int(op))
	}
}

// New returns a tree with the items. For items with equal bounds the last
// one wins, as with repeated inserts.
//
// New sorts the items, O(n log n), and builds the treaps from the sorted
// items in linear time, which is much faster than inserting the items one
// by one.
//
// New panics if the bounds of an item are invalid, lo > hi, as Insert
// does.
func New[T Interval](items ...T) *Tree[T] {
	t := new(Tree[T])
	if len(items) == 0 {
		return t
	}

	// a private copy: Bounds can't replace an item behind our back, the
	// nodes get exactly the items whose bounds were read
	items = slices.Clone(items)

	// sort compact entries with the bounds inline, the index breaks ties:
	// the last of equal items is the last in its run
	type entry struct {
		lo, hi Uint128
		idx    int
		dom    uint8
	}

	es := make([]entry, len(items))
	for i, item := range items {
		dom, lo, hi := item.Bounds()
		mustBeValid(lo, hi)
		es[i] = entry{lo: lo, hi: hi, idx: i, dom: dom}
	}

	slices.SortFunc(es, func(a, b entry) int {
		if c := cmp.Compare(a.dom, b.dom); c != 0 {
			return c
		}
		if c := cmpKey(a.lo, a.hi, b.lo, b.hi); c != 0 {
			return c
		}
		return cmp.Compare(a.idx, b.idx)
	})

	// the nodes are allocated in sort order, neighbors are close in memory
	ns := make([]*node[T], 0, len(es))
	for i := 0; i < len(es); {
		dom := es[i].dom
		ns = ns[:0]
		for ; i < len(es) && es[i].dom == dom; i++ {
			e := es[i]
			// of a run of equal intervals keep only the last one
			if i+1 < len(es) && es[i+1].dom == dom && es[i+1].lo == e.lo && es[i+1].hi == e.hi {
				continue
			}
			ns = append(ns, newNode(e.lo, e.hi, items[e.idx]))
		}
		*t.rootPtr(dom) = build(ns)
	}

	return t
}

// FromSeq returns a tree with the items of seq, see [New]. It panics if
// the bounds of an item are invalid, lo > hi.
func FromSeq[T Interval](seq iter.Seq[T]) *Tree[T] {
	return New(slices.Collect(seq)...)
}

// ---- in place updates ----

// Insert inserts item into the tree. An item with the same domain and
// bounds is replaced.
//
// Insert panics if the bounds of item are invalid, lo > hi.
func (t *Tree[T]) Insert(item T) {
	t.copyCheck()
	dom, lo, hi := item.Bounds()
	mustBeValid(lo, hi)

	rp := t.rootPtr(dom)
	*rp = insert(*rp, newNode(lo, hi, item), writer[T]{})
}

// Delete removes the interval with the domain and bounds of q, if it
// exists.
func (t *Tree[T]) Delete[Q Interval](q Q) {
	t.copyCheck()
	dom, lo, hi := q.Bounds()

	if root := t.root(dom); root != nil {
		t.roots[dom], _ = remove(root, lo, hi, writer[T]{})
	}
}

// Modify looks up the interval with the domain and bounds of q, and calls
// cb with its item and whether it exists. cb returns a new item and the
// operation to apply:
//
//	OpKeep    leave the tree unchanged, the returned item is ignored
//	OpStore   insert the returned item, or replace the existing one
//	OpDelete  delete the interval if it exists, the returned item is ignored
//
// Modify returns the item after the operation and whether the interval
// exists then. Replacing an existing item reuses the node found by the
// lookup; inserting a missing item or deleting an existing one searches
// again from the root.
//
// The item returned with OpStore must have the domain and bounds of q,
// Modify panics otherwise: its position in the tree is that of q.
//
// Examples:
//
//	// count the hits per range
//	tree.Modify(q, func(old *Rule, found bool) (*Rule, interval.Op) {
//		if !found {
//			return &Rule{IPRange: q, Hits: 1}, interval.OpStore
//		}
//		return &Rule{IPRange: q, Hits: old.Hits + 1}, interval.OpStore
//	})
//
//	// delete if expired
//	tree.Modify(q, func(r *Rule, found bool) (*Rule, interval.Op) {
//		if found && r.Expired() {
//			return r, interval.OpDelete
//		}
//		return r, interval.OpKeep
//	})
//
// cb must not update the tree: Insert, Delete, Modify or Union on t in cb
// panics, reads are allowed. The same holds for the Bounds method of the
// returned item, Modify calls it to check the bounds. Any other Op than
// the three above panics.
//
// A persistent version of t made in cb, e.g. with InsertPersist or a
// transaction, shares the node of q with t: replacing its item with
// OpStore changes that version too. Make persistent versions after
// Modify, see Persistence in [Tree].
//
// If the bounds of q are invalid, lo > hi, Modify doesn't call cb and
// returns the zero value and false.
func (t *Tree[T]) Modify[Q Interval](q Q, cb func(old T, found bool) (T, Op)) (item T, exists bool) {
	t.copyCheck()
	dom, lo, hi := q.Bounds()
	if less(hi, lo) {
		return item, false
	}

	n := find(t.root(dom), lo, hi)
	var old T
	if n != nil {
		old = n.item
	}

	newItem, op := t.callModify(cb, old, n != nil, dom, lo, hi)

	switch op {
	case OpKeep:
		return old, n != nil

	case OpStore:
		if n != nil {
			// same bounds, the position and the augmentation stay
			n.item = newItem
		} else {
			rp := t.rootPtr(dom)
			*rp = insert(*rp, newNode(lo, hi, newItem), writer[T]{})
		}
		return newItem, true

	case OpDelete:
		if n != nil {
			t.roots[dom], _ = remove(t.roots[dom], lo, hi, writer[T]{})
		}
		return item, false

	default:
		panic(fmt.Sprintf("interval: Modify callback returned invalid %v", op))
	}
}

// callModify calls the callback cb of Modify and, for OpStore, checks the
// bounds of the returned item. An in place update of t in cb or in the
// Bounds method of the item panics, see copyCheck. The flag is reset on
// every exit, also on a panic.
func (t *Tree[T]) callModify(cb func(old T, found bool) (T, Op), old T, found bool, dom uint8, lo, hi Uint128) (T, Op) {
	t.inModify = true
	defer func() { t.inModify = false }()

	newItem, op := cb(old, found)
	if op == OpStore {
		mustHaveBounds(newItem, dom, lo, hi)
	}
	return newItem, op
}

// Union inserts all items of o into t. For intervals in both trees the
// item of o wins. o is not changed, as long as it shares no nodes with t.
//
// The nodes of o are copied into t, so the merge adds no sharing: if t
// and o shared no nodes before, they share none afterwards.
//
// Sharing that already exists is not undone. Union changes the nodes of t
// in place: if o shares nodes with t, e.g. o comes from a persistent
// update of t or t from one of o, o would change too. A clone of o doesn't
// help, it is t whose nodes are changed. Use [Tree.UnionPersist] then, or
// Union on a clone of t, see Persistence in [Tree].
func (t *Tree[T]) Union(o *Tree[T]) {
	t.copyCheck()
	if o == nil || o == t {
		return
	}

	for dom, root := range o.roots {
		if root == nil {
			continue
		}
		rp := t.rootPtr(uint8(dom))
		*rp = union(*rp, cloneNodes(root, nil), writer[T]{}, true)
	}
}

// ---- persistent updates ----

// InsertPersist is like [Tree.Insert], but t isn't changed: it returns a
// new tree with the item inserted, t stays as it was.
//
// Only the nodes on the path of the item are copied, everything else is
// shared between t and the new tree, also the items.
func (t *Tree[T]) InsertPersist(item T) *Tree[T] {
	dom, lo, hi := item.Bounds()
	mustBeValid(lo, hi)

	pt := t.shallowCopy()
	rp := pt.rootPtr(dom)
	*rp = insert(*rp, newNode(lo, hi, item), writer[T]{persist: true})
	return pt
}

// DeletePersist is like [Tree.Delete], but t isn't changed: it returns a
// new tree without the interval. If the interval doesn't exist, it returns
// t itself.
func (t *Tree[T]) DeletePersist[Q Interval](q Q) *Tree[T] {
	dom, lo, hi := q.Bounds()

	root, found := remove(t.root(dom), lo, hi, writer[T]{persist: true})
	if !found {
		return t
	}

	pt := t.shallowCopy()
	pt.roots[dom] = root
	return pt
}

// ModifyPersist is like [Tree.Modify], but t isn't changed: it returns a
// new tree with the operation applied, plus the item after the operation
// and whether the interval exists then.
//
// If the callback returns OpKeep, or OpDelete for a missing interval, t
// itself is returned and no nodes are copied. If the bounds of q are
// invalid, lo > hi, ModifyPersist doesn't call cb and returns t itself.
//
// The callback gets the stored item itself, not a copy: t still holds it.
// If T is or contains a pointer, slice or map, the callback must not change
// the data behind it; it returns a new item instead.
//
// cb must not update t in place, nor must the Bounds method of the
// returned item, which ModifyPersist calls to check the bounds. Unlike
// Modify, this isn't checked at run time. Reads of t and persistent
// updates of t are fine.
func (t *Tree[T]) ModifyPersist[Q Interval](q Q, cb func(old T, found bool) (T, Op)) (pt *Tree[T], item T, exists bool) {
	dom, lo, hi := q.Bounds()
	if less(hi, lo) {
		return t, item, false
	}
	root := t.root(dom)

	n := find(root, lo, hi)
	var old T
	if n != nil {
		old = n.item
	}

	newItem, op := cb(old, n != nil)

	switch op {
	case OpKeep:
		return t, old, n != nil

	case OpStore:
		mustHaveBounds(newItem, dom, lo, hi)
		pt = t.shallowCopy()
		rp := pt.rootPtr(dom)
		if n != nil {
			*rp = setItem(root, lo, hi, newItem, writer[T]{persist: true})
		} else {
			*rp = insert(root, newNode(lo, hi, newItem), writer[T]{persist: true})
		}
		return pt, newItem, true

	case OpDelete:
		if n == nil {
			return t, item, false
		}
		pt = t.shallowCopy()
		pt.roots[dom], _ = remove(root, lo, hi, writer[T]{persist: true})
		return pt, item, false

	default:
		panic(fmt.Sprintf("interval: ModifyPersist callback returned invalid %v", op))
	}
}

// UnionPersist is like [Tree.Union], but t isn't changed: it returns a new
// tree with the items of t and o, for intervals in both trees the item of
// o wins. If o is empty, it returns t itself.
//
// The new tree shares the unchanged nodes with t and with o. Unlike Union,
// o may share nodes with t.
func (t *Tree[T]) UnionPersist(o *Tree[T]) *Tree[T] {
	if o.Size() == 0 {
		return t
	}

	pt := t.shallowCopy()
	for dom, root := range o.roots {
		if root == nil {
			continue
		}
		rp := pt.rootPtr(uint8(dom))
		*rp = union(*rp, root, writer[T]{persist: true}, true)
	}
	return pt
}

// ---- whole tree ----

// Size returns the number of intervals in the tree.
func (t *Tree[T]) Size() int {
	if t == nil {
		return 0
	}
	size := 0
	for _, root := range t.roots {
		if root != nil {
			size += int(root.count)
		}
	}
	return size
}

// Clone returns a deep copy of the tree: it shares no nodes with t or with
// any other version, later changes to either tree don't affect the other.
// It copies all nodes, so it costs O(n) in time and memory.
//
// If T implements a method Clone() T, it is used to copy the items;
// otherwise items are copied by assignment, which shares whatever they
// point to. If Clone has a pointer receiver, it should handle nil
// receivers.
//
// The decision is made on the type T, not on the dynamic type
// of an item: for an interface type T, e.g. any, items are always copied
// by assignment.
func (t *Tree[T]) Clone() *Tree[T] {
	c := new(Tree[T])
	if t == nil {
		return c
	}

	cloneFn := cloneFnFor[T]()
	c.roots = make([]*node[T], len(t.roots))
	for dom, root := range t.roots {
		c.roots[dom] = cloneNodes(root, cloneFn)
	}
	return c
}

// Equal reports whether t and o hold the same intervals with equal items.
//
// Items are compared with their method Equal(T) bool, if T has one, else
// with ==. Equal panics if T is neither comparable nor has an Equal
// method, as soon as two items are compared.
//
// The decision is made on the type T, not on the dynamic type
// of an item: for an interface type T, e.g. any, it is always ==.
//
// Versions from persistent updates or transactions share most of their
// nodes. Shared parts are equal without comparing them, so comparing two
// versions costs only the parts where they differ; t.Equal(t) is true at
// once. For items that are not equal to themselves, e.g. with a NaN, or
// that are not comparable, the result then depends on the sharing: a
// shared item counts as equal and does not panic, the same item in an
// unshared part is compared.
func (t *Tree[T]) Equal(o *Tree[T]) bool {
	if t == o {
		return true
	}
	if t.Size() != o.Size() {
		return false
	}

	eq := equalFnFor[T]()
	for dom := range max(t.numRoots(), o.numRoots()) {
		if !equalNodes(t.root(uint8(dom)), o.root(uint8(dom)), eq) {
			return false
		}
	}
	return true
}

// ---- helpers ----

// copyCheck panics if t is a copy by value of a Tree that was updated in
// place before, see Copies in [Tree]. The first in place update stores the
// address of t, later ones compare it.
//
// It also panics on an in place update from a Modify callback: Modify
// changes the tree at the position it found before the callback, an
// update in between would make that position stale.
func (t *Tree[T]) copyCheck() {
	if t.inModify {
		panic("interval: Tree updated in a Modify callback")
	}
	if t.self == nil {
		t.self = t
		// a copy made before shares the slice of the roots
		t.roots = slices.Clone(t.roots)
	} else if t.self != t {
		panic("interval: Tree copied by value")
	}
}

// root returns the root of the domain, nil if empty.
func (t *Tree[T]) root(dom uint8) *node[T] {
	if t == nil || int(dom) >= len(t.roots) {
		return nil
	}
	return t.roots[dom]
}

// numRoots returns the length of the slice of the roots.
func (t *Tree[T]) numRoots() int {
	if t == nil {
		return 0
	}
	return len(t.roots)
}

// rootPtr returns a pointer to the root of the domain, the slice of the
// roots grows as needed.
func (t *Tree[T]) rootPtr(dom uint8) **node[T] {
	if n := int(dom) + 1; n > len(t.roots) {
		t.roots = append(t.roots, make([]*node[T], n-len(t.roots))...)
	}
	return &t.roots[dom]
}

// shallowCopy returns a new tree that shares the roots with t. The
// persistent updates then replace the root they changed.
func (t *Tree[T]) shallowCopy() *Tree[T] {
	if t == nil {
		return new(Tree[T])
	}
	return &Tree[T]{roots: slices.Clone(t.roots)}
}

// mustBeValid panics if lo > hi.
func mustBeValid(lo, hi Uint128) {
	if less(hi, lo) {
		panic(fmt.Sprintf("interval: invalid bounds, lo %v > hi %v", lo, hi))
	}
}

// mustHaveBounds panics if item doesn't have the domain and bounds.
func mustHaveBounds[T Interval](item T, dom uint8, lo, hi Uint128) {
	d, l, h := item.Bounds()
	if d != dom || l != lo || h != hi {
		panic("interval: Modify callback stored an item with other bounds than the query")
	}
}

// cloneFnFor returns the Clone method of T as a function, or nil.
//
// The decision is made on the type T, not on the dynamic type
// of an item: for an interface type T the zero value is nil, so items are
// always copied by assignment.
func cloneFnFor[T any]() func(T) T {
	var zero T
	if _, ok := any(zero).(interface{ Clone() T }); ok {
		return func(v T) T { return any(v).(interface{ Clone() T }).Clone() }
	}
	return nil
}

// equalFnFor returns the Equal method of T as a function, or a comparison
// with ==. The decision is made on the type T, see cloneFnFor: for an
// interface type T it is always ==.
func equalFnFor[T any]() func(T, T) bool {
	var zero T
	if _, ok := any(zero).(interface{ Equal(T) bool }); ok {
		return func(a, b T) bool { return any(a).(interface{ Equal(T) bool }).Equal(b) }
	}
	return func(a, b T) bool { return any(a) == any(b) }
}
