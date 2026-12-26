# 4. Treaps

> **In short:** a treap gives every key a priority and is a search tree by
> the keys and a heap by the priorities at the same time. For given keys
> and priorities exactly one such tree exists: the key with the highest
> priority is the root, and so on down. With random priorities it is the
> tree that random insert order would give, expected depth about `2*ln(n)`,
> whatever the real order of the updates. The `interval` package takes the
> priorities from a hash of the bounds, so the shape of a treap depends
> only on its content.

## A search tree and a heap

A **treap**, a tree and a heap at once (Aragon and Seidel, 1989), stores a
key and a priority in every node and keeps two orders:

- **search tree order** by the keys: everything in the left subtree of a
  node sorts before it, everything in the right subtree after it;
- **heap order** by the priorities: every node has a higher priority than
  its children.

Here is the example treap: the nine intervals of
[chapter 2](Sorting-Intervals.md), with small priorities for readability. The
real priorities are 32-bit numbers, see below.

![The example treap with its priorities](images/treap-example.svg)

Read it as a search tree, and <code>[<b>0</b>, 30]</code> with its subtree sorts before the
root <code>[<b>22</b>, 40]</code>, <code>[<b>70</b>, 90]</code> with its subtree after it. Read it as a heap,
and every priority is lower than the one above it.

## Exactly one shape

For a set of keys with distinct priorities, there is **exactly one** treap.
The heap order forces the key with the highest priority to the root. The
search tree order then forces all smaller keys into the left subtree and
all larger keys into the right one. Within each subtree the same argument
picks the root, and so on down to the leaves.

This is easiest to see in the plane: put every key at its position in the
sort order to the right, and at its priority upwards.

![A treap drawn in the plane of sort order and priority](images/treap-plane.svg)

The highest point is the root. Left of it lie the keys of the left
subtree, and their highest point is the left child; right of it the same.
A treap is the tree you get by repeatedly taking the highest point of a
range of keys. Jean Vuillemin described this tree in 1980 as the
**Cartesian tree** of a sequence.

There is a second way to see the same tree: it is the search tree that you
get by **inserting the keys in descending order of their priorities** into
a plain search tree. The first inserted key, the one with the highest
priority, becomes the root and stays there, and so on.

So a treap with **random** priorities has exactly the shape of a search
tree built from a **random insert order**, no matter in which order the
keys really arrived. That is the whole trick: the priorities simulate the
random order of chapter 3.

## How deep is a treap?

Why is a search tree from random order shallow? There is a short argument
for it, which shows the treap property at work.

**When is x an ancestor of y?** Take two keys x and y, and all keys that
sort between them, x and y included. x is an ancestor of y exactly if x
has the **highest priority** of all these keys. If a key between them had
a higher priority, it would be a common ancestor of both and split them,
x on one side, y on the other. In the plane picture: x is an ancestor of y
if x is the highest point of the stretch from x to y.

With random priorities, each key of the stretch is the highest one with
the same probability. If x and y are d positions apart in the sort order,
the stretch holds d+1 keys, so

> P(x is an ancestor of y) = 1 / (d + 1).

Summing over all keys x, at distance 1, 2, 3, … on both sides of y:

> expected number of ancestors of y ≤ 2 · (1/2 + 1/3 + … + 1/(n+1)) < 2 ln(n+1).

The depth of y is that number plus one, for y itself. For a million keys, 2
ln n is about 27.6. The real treaps of `interval` agree with this. These
are the treaps of n ranges, inserted one by one **in sort order**, the
worst case of the plain search tree:

| n | log₂ n | 2 ln n | average depth | maximum depth |
|---:|---:|---:|---:|---:|
| 1,000 | 10.0 | 13.8 | 12.0 | 21 |
| 10,000 | 13.3 | 18.4 | 17.1 | 31 |
| 100,000 | 16.6 | 23.0 | 21.4 | 39 |
| 1,000,000 | 19.9 | 27.6 | 25.9 | 50 |

The depth counts the root as 1. The values come from one run, with the hash
seed of that run; other runs differ a little. A plain search tree would
have the depth n here.

The search for a key visits one node per level, so it costs O(log n) in
expectation. Very deep treaps are possible, but extremely unlikely, and
hard to provoke on purpose, see the next section.

## Priorities from a hash

The priorities need not be truly random, and `interval` computes them from
the bounds:

```go
// prio returns the heap priority of the interval [lo, hi]: the upper 32
// bits of a keyed hash of its bounds.
func prio(lo, hi Uint128) uint32 {
	return uint32(maphash.Comparable(seed, [4]uint64{lo.Hi, lo.Lo, hi.Hi, hi.Lo}) >> 32)
}

var seed = maphash.MakeSeed()
```

`hash/maphash` is the hash of Go's own hash maps. It is built to resist
inputs crafted to collide, and the seed is random per process. A hash
instead of a random number has three consequences:

- **The shape depends only on the content.** Within one process, a set of
  intervals always gives the same treap, no matter how it was built: by
  inserts in any order, by deletes, by `New` from a slice. In the table
  above, inserting the ranges one by one and building them with `New` give
  exactly the same depths. Two trees with the same intervals can be
  compared node by node, in parallel, which `Equal` does.
- **A bad shape is hard to provoke.** To craft input that produces a deep
  treap, one would have to know the priorities, and they depend on a seed
  that never leaves the process. But `hash/maphash` is not a cryptographic
  hash: this is a protection, not a guarantee.
- **Different processes have different shapes.** The seed changes with
  every start. That makes debugging output differ from run to run, but it
  never changes a result, only the time to get it.

The hash takes about 10 nanoseconds, once per insert. The queries never
compute a priority, they only compare intervals.

## Equal priorities

A 32-bit priority is small enough to fit into the node next to the
subtree size of [chapter 5](Augmentation.md). But with a million intervals,
about half a million million pairs share the 2³² possible values: a tree
of that size has about a hundred pairs of intervals with equal priority.

Then the shape would not be unique any more: either of the two could be
above the other. So `interval` breaks the tie with the sort order:

```go
// above reports whether a belongs above b in the heap. Equal priorities of
// different intervals are ordered by the sort order, so the shape stays
// unique.
func above[T any](a, b *node[T]) bool {
	if a.prio != b.prio {
		return a.prio > b.prio
	}
	return cmpKey(a.lo, a.hi, b.lo, b.hi) < 0
}
```

So the order "above" is a strict total order on the intervals, and all
the arguments of this chapter hold with it. Ties are rare enough that the
normal tests hardly ever meet one; [chapter 10](Testing-a-Treap.md) shows how
they are tested anyway.

## How the treap changes

The classic treap of Aragon and Seidel inserts a key at the bottom, as a
plain search tree does, and then rotates it upwards until the heap order
holds again. The `interval` package doesn't rotate. It builds all updates
from two other operations, **split** and **join**, which cut a treap in two
and glue two treaps together, see [chapter 6](Split-and-Join.md). Every
update must also keep one more field of the nodes right, which the queries
need; the next chapter shows which, and why.

---

Previous: [3. Search Trees and Their Worst Case](Search-Trees-and-Their-Worst-Case.md) ·
Next: [5. Augmentation](Augmentation.md)
