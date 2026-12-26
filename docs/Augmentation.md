# 5. Augmentation

> **In short:** the sort order tells where an interval starts, not where it
> ends. So every node also stores `maxHi`, the largest upper bound in its
> subtree. One comparison with `maxHi` tells whether any interval below a
> node reaches a given address; if not, the whole subtree is skipped. A
> second field, `count`, holds the size of the subtree, for `Size` in
> constant time. Both are kept up to date by `recalc`, which every
> algorithm calls on the way back up. A node is 80 bytes with a pointer
> as item.

## What the order doesn't tell

A search tree sorted by the lower bounds can exclude intervals by where
they **start**: everything right of a node starts at or after it. But a
query for the ranges that cover an address also needs to know where
intervals **end**. As [chapter 2](Sorting-Intervals.md#what-the-order-gives-and-what-it-doesnt)
showed, `[45, 95]` sorts before `[70, 90]` and still covers 93, which
`[70, 90]` doesn't: an interval far to the left in the order can reach far
to the right.

This is the classic problem of interval trees, and the classic answer is
to **augment** the search tree: every node stores a summary of its
subtree, here the largest upper bound. Every update must keep the summary
right; the next chapter shows how split and join do that.

## maxHi

![The example treap with maxHi](images/maxhi-example.svg)

`maxHi` of a node is the largest `hi` of all intervals in its subtree, the
node itself included. It is the maximum of three values: the `hi` of the
node and the `maxHi` of its two children.

That is why the boxes show `hi` at all, although the pictures set it in
gray: for the order of the tree it hardly counts, but it is exactly the
value that `maxHi` collects.

So `maxHi` answers one question for a whole subtree in one comparison:
**does any interval in here reach address x?** If `maxHi < x`, none does,
and the subtree can be skipped without visiting a single node of it. Two
rules of the queries follow, for a query `[lo, hi]`:

- `maxHi < hi`: no interval in the subtree reaches `hi`, so none covers the
  query. `Lookup`, `LookupOuter` and `Supersets` skip the subtree.
- `maxHi < lo`: no interval in the subtree even reaches `lo`, so none
  overlaps the query. `Overlaps` and `Overlapping` skip the subtree.

For the query `[91, 93]` of [chapter 7](Queries-Step-by-Step.md), four subtrees drop out at
once:

![Subtrees skipped by maxHi](images/maxhi-prune.svg)

## recalc

`maxHi` must be right in every node at all times. It changes only when
the subtree of a node changes, and that happens only on the paths that an
update walks. So every algorithm recalculates exactly the nodes whose
children it changed, on the way back up from the recursion, children
before parents:

<!-- BEGIN generated: recalc code -->
```go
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
```
<!-- END generated: recalc code -->

`recalc` takes constant time: it looks only at the node and its two
children, whose fields are already right. The steps of
[split and join](Split-and-Join.md) in the next chapter show it at work: after
every change of a child, `maxHi` is out of date for a moment, until the
next line calls `recalc`.

## What maxHi can't do

`maxHi` bounds the upper ends from above. Nothing bounds them from below.
So a query can't skip a subtree because all its intervals end **too
late**, and two queries suffer from that:

- `Subsets` of `q` wants the intervals that end at or before `q.hi`;
- `Before` of `q` wants the intervals that end before `q.lo`.

Both can only prune by the sort order, so in general by `lo`. They also
visit intervals that end too late: `Subsets` those that start inside `q`
and end after it, `Before` those that start before `q` and reach into it.
For IP data these are few: prefixes nest at most 33 levels deep for IPv4,
and real ranges rarely nest deeper. But deeply nested intervals are the
worst case: for the intervals `[i, 3n−i]`, 1 ≤ i ≤ n, `Subsets([0, n])`
visits all n intervals and returns none.

A second augmentation, the smallest `hi` of a subtree, would fix this. I
measured it: it helps only `Before` on strongly overlapping data, where a
million intervals take 0.3 µs with it instead of 1.4 µs, and it changes
nothing for IP data. It costs 16 bytes per node, a fifth more memory. So
`interval` doesn't have it, and the documentation of `Tree` states the cost
of these two queries.

## count

The second augmented field is `count`, the number of nodes in the
subtree. It is recalculated by `recalc` together with `maxHi`. It makes
`Size` a constant-time operation: the size of a tree is the sum of the
`count` of its roots, one per domain.

Without `count`, `Size` would have to walk the tree. A counter in the tree
itself would have to be kept right by every update, also by a union, which
doesn't know how many of the merged intervals are duplicates, and by every
persistent version of [chapter 9](Persistence-and-Transactions.md). In the
nodes, `recalc` keeps it right along with `maxHi`, and the versions share
it with the nodes.

`count` is a `uint32`, so a domain must not hold more than 2³²−1 intervals.
This is not checked: beyond it `count` overflows and `Size` is wrong. But
that many nodes take 320 GiB. With a pointer as item, or any other item
aligned to 8 bytes, the field itself costs nothing: it fills the four bytes
after the 32-bit priority that the alignment would waste anyway.

## The node

![The memory layout of a node](images/node-layout.svg)

```go
type node[T any] struct {
	left, right *node[T]

	lo, hi Uint128 // bounds of item, cached from Bounds at insert
	maxHi  Uint128 // largest hi in this subtree

	prio  uint32 // heap priority, hash of lo and hi
	count uint32 // number of nodes in this subtree

	item T
}
```

A node is 80 bytes with a pointer as item, 120 bytes with an
`iprange.IPRange` stored by value. The bounds are copied from the item at
insert, so the queries never call `Bounds` on a stored item: they call it
once, on the query, and then compare integers in the nodes.

---

Previous: [4. Treaps](Treaps.md) ·
Next: [6. Split and Join](Split-and-Join.md)
