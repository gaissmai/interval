# 2. Sorting Intervals

> **In short:** the `interval` package sorts the intervals by their lower
> bound ascending, and intervals with the same lower bound by their upper
> bound descending. In this order an interval comes before all intervals it
> covers. All supersets of a query sort before it, all subsets after it,
> and the most specific covering interval is simply the last covering one
> in the order. For nested intervals, like prefixes, that is the smallest
> one.

## One order

A search tree needs a total order of its keys. For intervals the natural
choice is the lower bound, `lo`. Intervals with the same `lo` need a
second key, and `interval` takes the upper bound, `hi`, **descending**:

```go
// cmpKey is the sort order of the intervals: lo ascending, then hi
// descending, so that an interval sorts before the intervals it covers.
func cmpKey(alo, ahi, blo, bhi Uint128) int {
	if c := cmp128(alo, blo); c != 0 {
		return c
	}
	return cmp128(bhi, ahi)
}
```

Two intervals are equal in this order only if both bounds are equal. So
the bounds identify an item: inserting an item with the bounds of a stored
item replaces it.

These nine intervals are the example of the next chapters:

![The example intervals in sort order](images/sort-order.svg)

`[45, 95]` comes after `[25, 30]` because it starts later, although it is
much longer; `[5, 20]` comes before `[10, 15]`, which it covers. The
iterators of `interval` return their results in this order, only
`Backward` returns them in reverse.

## Why hi descending

With `hi` descending, an interval sorts **before every interval it
covers**. If `a` covers `b`, then `a.lo <= b.lo`. Either `a` starts
earlier and comes first anyway, or both start at the same address and `a`
ends later, then `hi` descending puts `a` first.

This gives every query a direction. For a query `q`:

- a **superset** of `q` starts at or before `q.lo`, and if at `q.lo`, then
  it ends at or after `q.hi`. So every superset sorts **before `q` or is
  equal to it**;
- a **subset** of `q` sorts **after `q` or is equal to it**, by the same
  argument the other way round.

A search can therefore throw away half of the candidates by a single
comparison with `q`. When it looks for supersets, everything that sorts
after `q` is out, and when it looks for subsets, everything that sorts
before `q` is out. [Chapter 7](Queries-Step-by-Step.md) uses exactly this.

## The most specific interval

For prefixes the most specific match is the longest prefix. For ranges
`interval` defines:

> The **most specific** interval that covers `q` is the **last** covering
> interval in the sort order. The **least specific** is the first one.

For nested intervals this is the natural answer. Here the query
`[12, 14]` is covered by three nested intervals, and the last of them in
sort order is the smallest:

![Nested intervals: the last covering one is the smallest](images/lookup-nested.svg)

For prefixes, which always nest, `Lookup` is therefore exactly the longest
prefix match, and `LookupOuter` the shortest.

For ranges that overlap in part the definition decides something that the
intuition leaves open. The query `[5, 6]` is covered by `[1, 7]` and
`[4, 100]`. Which one is more specific, the shorter one, or the one that
starts closer to the query?

![Overlapping intervals: the last covering one in sort order](images/lookup-overlap.svg)

The `interval` package answers `[4, 100]`, the one that starts later. That
is a choice, and I made it for three reasons:

- It agrees with the longest prefix match wherever the intervals nest,
  which is the common case in IPAM and ACLs.
- It needs no extra order: the sort order of the tree already has it, and
  [chapter 7](Queries-Step-by-Step.md) shows how a search that looks right
  first finds it, in O(log n) expected time.
- "The shortest covering interval" would need a different order or more
  data in every node, to pay for a case that is rare and has no clear
  meaning anyway.

## Before and after

Two more relations follow from the bounds alone:

- an interval lies **before** `q` if it ends before `q` starts,
  `hi < q.lo`;
- it lies **after** `q` if it starts after `q` ends, `lo > q.hi`.

These are the relations "precedes" and "is preceded by" of Allen's
interval algebra (James F. Allen, *Maintaining Knowledge about Temporal
Intervals*, CACM 1983). Note that "before `q`" is not the same as "sorts before
`q`": `[0, 30]` sorts before `[12, 14]`, but covers it.

## What the order gives, and what it doesn't

In a sorted list, all of the questions could be answered by binary search
and a scan. But a sorted list takes linear time for every insert. A search
tree keeps the order with logarithmic updates, if it stays balanced, which
is the subject of the next chapter.

The order alone is not enough for the queries either. It tells where an
interval *starts*, not where it *ends*: an interval far to the left in the
order can still reach far to the right. In the example, which intervals
cover 93? `[70, 90]` doesn't, it ends at 90. But `[45, 95]`, which sorts
before it, does. So a search for the intervals that cover an address
can't stop at an interval that ends too early: any interval before it
might still reach the address. With the order alone, a search would have
to look at every interval that starts before 93, most of the tree. The
search tree needs one more piece of information per node, the subject of
[chapter 5](Augmentation.md).

---

Previous: [1. Ranges, Not Prefixes](Ranges-Not-Prefixes.md) ·
Next: [3. Search Trees and Their Worst Case](Search-Trees-and-Their-Worst-Case.md)
