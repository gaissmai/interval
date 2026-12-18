package interval

import (
	"fmt"
	"slices"
	"sync"
)

// Txn is a transaction on a [Tree]: it batches many updates into one new
// tree, much cheaper than one persistent update per change.
//
// A persistent update copies the whole path of the interval, even if the
// previous update copied the same nodes and nobody sees that intermediate
// version. A transaction copies each node only once; its copies and new
// nodes are its own and are changed in place afterwards. After a burst of
// updates, e.g. the reload of an access list, most of them only cost the
// change itself.
//
//	tx := current.Load().Txn()
//	for _, u := range updates {
//		if u.remove {
//			tx.Delete(u.rule)
//		} else {
//			tx.Insert(u.rule)
//		}
//	}
//	current.Store(tx.Commit())
//
// The tree the transaction started from stays unchanged during and after
// the transaction, readers may keep using it. It must not be updated in
// place while the transaction is open or while the committed tree is in
// use: they share nodes, see Persistence in [Tree]. Get, Lookup and Size on
// the transaction see its current state.
//
// A Txn must only be used by one goroutine. Commit returns the new tree
// and ends the transaction; any further use panics. To discard a
// transaction, just drop it. A Txn must not be copied by value, see Copies
// below.
//
// Items are not copied: the committed tree shares them with the tree the
// transaction started from. If T is or contains a pointer, slice or map,
// never change an item from either tree in place, also not the old item in
// a Modify callback; store a new item instead.
//
// # Copies
//
// A Txn is used through the pointer that [Tree.Txn] returns and must not
// be copied by value: original and copy would share the nodes the
// transaction owns and change them in place.
//
// Two checks catch copies:
//
//   - At compile time, go vet's copylocks check reports a copy, because a
//     Txn contains a zero-length sync.Mutex array, as Tree does.
//   - At run time, every method panics on a copy.
//
// For the run time check, Tree.Txn stores the address of the new Txn in
// the Txn itself, and every method compares it with its receiver. A copy
// by value copies that field too, but lies at another address, so in a
// method called on the copy the stored address doesn't match. The
// original stays usable, only the copy is blocked. The zero value, a Txn
// not created by Tree.Txn, has no address stored and panics the same way.
type Txn[T Interval] struct {
	// used by the copylocks check of go vet, as in Tree
	_ [0]sync.Mutex

	// the address of this Txn, set by Tree.Txn; a copy by value carries
	// the address of the original, see Copies and mustBeOpen
	self *Txn[T]

	// the root of the treap per domain, as in Tree
	roots []*node[T]

	// the writer of the transaction, its owned set holds the nodes the
	// transaction created or copied; nil after Commit
	w writer[T]

	// set while Modify runs its callback, see mustBeWritable
	inModify bool
}

// Txn starts a transaction on t, see [Txn]. t may be nil, the
// transaction then starts from an empty tree.
func (t *Tree[T]) Txn() *Txn[T] {
	tx := &Txn[T]{
		w: writer[T]{owned: map[*node[T]]struct{}{}},
	}
	if t != nil {
		// the transaction replaces roots, the slice must be its own
		tx.roots = slices.Clone(t.roots)
	}
	tx.self = tx
	return tx
}

// Commit ends the transaction and returns the new tree. Any further use of
// the transaction panics: its nodes now belong to the returned tree.
func (tx *Txn[T]) Commit() *Tree[T] {
	tx.mustBeWritable()
	t := &Tree[T]{roots: tx.roots}
	tx.roots = nil
	tx.w.owned = nil // closed: mustBeOpen panics from now on
	return t
}

// Insert inserts item, see [Tree.Insert].
func (tx *Txn[T]) Insert(item T) {
	tx.mustBeWritable()
	dom, lo, hi := item.Bounds()
	tx.mustBeWritable() // Bounds is foreign code, it could have committed tx
	mustBeValid(lo, hi)

	rp := tx.rootPtr(dom)
	*rp = insert(*rp, newNode(lo, hi, item), tx.w)
}

// Delete removes the interval with the domain and bounds of q, see
// [Tree.Delete].
func (tx *Txn[T]) Delete[Q Interval](q Q) {
	tx.mustBeWritable()
	dom, lo, hi := q.Bounds()
	tx.mustBeWritable() // Bounds is foreign code, it could have committed tx

	if root := tx.root(dom); root != nil {
		tx.roots[dom], _ = remove(root, lo, hi, tx.w)
	}
}

// Modify reads, changes or deletes the item of q, see [Tree.Modify] for
// the callback.
//
// cb must not change the transaction: Insert, Delete, Modify, Union or
// Commit on tx in cb panics, reads are allowed. The same holds for the
// Bounds method of the returned item.
//
// As with [Tree.ModifyPersist], the callback gets the stored item itself,
// which may still be shared with the tree the transaction started from:
// don't change data it points to, return a new item instead.
func (tx *Txn[T]) Modify[Q Interval](q Q, cb func(old T, found bool) (T, Op)) (item T, exists bool) {
	tx.mustBeWritable()
	dom, lo, hi := q.Bounds()
	tx.mustBeWritable() // Bounds is foreign code, it could have committed tx
	if less(hi, lo) {
		return item, false
	}

	root := tx.root(dom)
	n := find(root, lo, hi)
	var old T
	if n != nil {
		old = n.item
	}

	newItem, op := tx.callModify(cb, old, n != nil, dom, lo, hi)

	switch op {
	case OpKeep:
		return old, n != nil

	case OpStore:
		rp := tx.rootPtr(dom)
		if n != nil {
			// the found node may be shared: replace along the path, the
			// writer copies what the transaction doesn't own yet
			*rp = setItem(root, lo, hi, newItem, tx.w)
		} else {
			*rp = insert(root, newNode(lo, hi, newItem), tx.w)
		}
		return newItem, true

	case OpDelete:
		if n != nil {
			tx.roots[dom], _ = remove(root, lo, hi, tx.w)
		}
		return item, false

	default:
		panic(fmt.Sprintf("interval: Txn.Modify callback returned invalid %v", op))
	}
}

// Union inserts all items of o, for intervals in both the item of o wins,
// see [Tree.Union]. o is not changed and may share nodes with the
// transaction, e.g. o is the tree it started from.
func (tx *Txn[T]) Union(o *Tree[T]) {
	tx.mustBeWritable()
	if o == nil {
		return
	}

	// the nodes of o are not owned by the transaction: the writer copies
	// each of them before a change, o stays unchanged
	for dom, root := range o.roots {
		if root == nil {
			continue
		}
		rp := tx.rootPtr(uint8(dom))
		*rp = union(*rp, root, tx.w, true)
	}
}

// Get returns the item with the domain and bounds of q in the current
// state of the transaction, see [Tree.Get].
func (tx *Txn[T]) Get[Q Interval](q Q) (item T, ok bool) {
	tx.mustBeOpen()
	dom, lo, hi := q.Bounds()
	tx.mustBeOpen() // Bounds is foreign code, it could have committed tx
	if n := find(tx.root(dom), lo, hi); n != nil {
		return n.item, true
	}
	return
}

// Lookup returns the most specific item that covers q in the current
// state of the transaction, see [Tree.Lookup].
func (tx *Txn[T]) Lookup[Q Interval](q Q) (item T, ok bool) {
	tx.mustBeOpen()
	dom, lo, hi := q.Bounds()
	tx.mustBeOpen() // Bounds is foreign code, it could have committed tx
	if less(hi, lo) {
		return
	}
	if n := lookup(tx.root(dom), lo, hi); n != nil {
		return n.item, true
	}
	return
}

// Size returns the number of intervals in the current state of the
// transaction.
func (tx *Txn[T]) Size() int {
	tx.mustBeOpen()
	size := 0
	for _, root := range tx.roots {
		if root != nil {
			size += int(root.count)
		}
	}
	return size
}

// ---- helpers ----

// root returns the root of the domain, nil if empty.
func (tx *Txn[T]) root(dom uint8) *node[T] {
	if int(dom) >= len(tx.roots) {
		return nil
	}
	return tx.roots[dom]
}

// rootPtr returns a pointer to the root of the domain, the slice of the
// roots grows as needed.
func (tx *Txn[T]) rootPtr(dom uint8) **node[T] {
	if n := int(dom) + 1; n > len(tx.roots) {
		tx.roots = append(tx.roots, make([]*node[T], n-len(tx.roots))...)
	}
	return &tx.roots[dom]
}

// callModify calls the callback cb of Modify and, for OpStore, checks the
// bounds of the returned item, see Tree.callModify.
func (tx *Txn[T]) callModify(cb func(old T, found bool) (T, Op), old T, found bool, dom uint8, lo, hi Uint128) (T, Op) {
	tx.inModify = true
	defer func() { tx.inModify = false }()

	newItem, op := cb(old, found)
	if op == OpStore {
		mustHaveBounds(newItem, dom, lo, hi)
	}
	return newItem, op
}

// mustBeWritable panics if the transaction can't be changed now: it is
// closed, a copy, or the change comes from a Modify callback.
func (tx *Txn[T]) mustBeWritable() {
	tx.mustBeOpen()
	if tx.inModify {
		panic("interval: Txn updated in a Modify callback")
	}
}

// mustBeOpen panics if tx is a copy by value or the zero value, see
// Copies in [Txn], or if the transaction is committed: a closed writer
// would fall back to in place changes on nodes that may be published
// already.
func (tx *Txn[T]) mustBeOpen() {
	if tx.self != tx {
		panic("interval: Txn copied by value or not created by Tree.Txn")
	}
	if tx.w.owned == nil {
		panic("interval: Txn used after Commit")
	}
}
