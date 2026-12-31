# 3. Search Trees and Their Worst Case

> **In short:** a binary search tree keeps keys in order and finds a key in
> as many steps as the tree is deep. Balanced, that is about `log₂(n)`, 20
> steps for a million keys. But a search tree takes the shape of its insert
> order, and sorted input turns it into a list with a million steps. IP
> data is sorted more often than not. Classic balanced trees like AVL and
> red-black trees fix this with rotations and bookkeeping. The treap fixes
> it with random numbers, without any rebalancing cases. All of them can
> maintain the extra field that interval queries need, see [chapter
> 5](Augmentation.md). But only in the treap does an update change nothing
> outside the paths it walks.

## Binary search trees

A binary search tree stores one key per node. Everything in the left
subtree of a node sorts before the node, everything in the right subtree
after it. To find a key, start at the root, compare, and go left or right,
until the key is found or the subtree is empty.

![A balanced binary search tree with a search path](images/bst.svg)

The picture shows the nine example intervals of the previous chapter in a
balanced tree. The search for <code>[<b>45</b>, 95]</code> compares with
<code>[<b>25</b>, 30]</code> and goes right. Then it compares with
<code>[<b>70</b>, 90]</code> and goes left, and so on. It visits one node
per level. A balanced tree with n keys has about `log₂(n)` levels: 10 for a
thousand keys, 20 for a million.

The pictures show the lower bound of a node in bold and the upper bound in
gray. Where the order of the tree matters, as in this chapter, the text
shows the lower bound in bold too: <code>[<b>45</b>, 95]</code>. The key of
a node is the whole interval, but `lo` does nearly all the ordering. `hi`
only decides between intervals with the same `lo`, see [chapter
2](Sorting-Intervals.md#why-hi-descending). In the example all lower bounds
differ, so `lo` alone gives the order. Everything left of a node has a
smaller `lo`, everything right of it a larger one.

An in-order walk visits first the left subtree, then the node, then the
right subtree. So it visits the keys in sort order. That is how the
iterators of `interval` work. `Backward` walks the other way round.

## The worst case: sorted input

A search tree has no shape of its own. A new key is put where the search
for it ends, so the shape is the result of the insert order. Insert the
same nine intervals in sort order. Then every new key is larger than all
before it, and it always becomes the right child of the last one.

![A search tree built from sorted input degenerates into a list](images/bst-sorted.svg)

The tree is a list. A search visits half of the keys on average, and an
insert all of them. For a million ranges that is a million steps instead
of twenty.

This is not a rare case. Data from an IPAM, from an ACL file or from a
registry is usually sorted by address, because that is how people read
it. A tree for IP ranges must handle sorted input as well as random input.

## The classic fixes

The classic answer is a search tree that rebalances itself on every
update:

- An **AVL tree** (Adelson-Velsky and Landis, 1962) keeps in every node the
  height of its subtree. If the heights of the two subtrees of a node
  differ by more than one, it restructures the node by rotations.
- A **red-black tree** (Guibas and Sedgewick, 1978) colors the nodes red or
  black and keeps a set of rules for the colors, which bound the depth to
  twice the minimum.

Both guarantee a depth of O(log n) in the worst case. The price is
complexity. After an insert or a delete, a fix-up works its way back up the
tree. It distinguishes many cases of heights or colors, each with its own
rotations. On the way it also changes nodes beside the search path. A
red-black tree recolors the uncle of a node, or the sibling and its
children. An AVL tree rotates the sibling after a delete.

## Randomness

There is another way. A search tree built from keys in **random** order is
balanced with high probability. Its expected depth is about
`2*ln(n) ≈ 1.39*log₂(n)`, 39% more than a perfectly balanced tree. Very
deep trees are extremely unlikely.

But a data structure can't choose the order of its updates: the input comes
sorted, or it comes in whatever order the user has. So the treap gives
every key a random number. It shapes the tree as if the keys had been
inserted in the order of these numbers, whatever the real order was. The
next chapter shows how.

## Which tree for interval

A tree for intervals must also maintain `maxHi`, the largest upper bound of
each subtree, see [chapter 5](Augmentation.md). All three trees can do that
in O(log n) per update, the treap in expectation. The interval tree of
Cormen et al. is a red-black tree. There `maxHi` changes on the search path
anyway. Recoloring doesn't change it, and each of the few rotations needs
two nodes recalculated. The difference lies elsewhere:

| | AVL tree | red-black tree | treap |
|---|---|---|---|
| depth | O(log n), guaranteed | O(log n), guaranteed | O(log n), expected |
| maintaining `maxHi` | O(log n) | O(log n) | O(log n), expected |
| nodes an update changes | the path, and nodes beside it | the path, and nodes beside it | only the paths it walks |
| rebalancing cases | 4 rotations | 3 for insert, 4 for delete, and their mirror images | none, the priorities decide |
| split, join, union | possible, more involved | possible, more involved | simple |
| one shape for one content | no | no | yes |

I chose the treap because every update is built from split and join. They
change only the nodes on the paths they walk. These nodes are recalculated
in one place, on the way back up. There are no rebalancing cases. That
keeps the code short. It also makes the persistent updates of [chapter
9](Persistence-and-Transactions.md) cheap: only these paths must be copied,
never a node beside them. And because the shape is unique, `Equal` can
compare two trees node by node. It skips the subtrees that both trees
share.

The price is the guarantee: the depth of a treap is O(log n) in
expectation, not in the worst case. [Chapter
4](Treaps.md#how-deep-is-a-treap) shows why that is no practical risk. A
treap of a million ranges, inserted in sort order, was about 26 levels deep
on average, and 50 at the deepest node.

---

Previous: [2. Sorting Intervals](Sorting-Intervals.md) ·
Next: [4. Treaps](Treaps.md)
