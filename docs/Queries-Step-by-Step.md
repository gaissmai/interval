# 7. Queries, Step by Step

> **In short:** every query walks the treap and skips what can't hold a
> result. Two facts decide what can be skipped: the sort order excludes
> intervals by where they start, `maxHi` by where they end. `Lookup` looks
> at the right subtree first, because the last covering interval in sort
> order wins, and stops at the first hit. The single-result queries take
> O(log n) expected time, allocate nothing, and visit only a few dozen nodes
> even in a million. The iterators yield their results in sort order,
> through Go's range-over-func.

## The rules

For a query `q = [lo, hi]`, five rules decide which parts of a treap a
query can skip:

| condition at node n | consequence | used by |
|---|---|---|
| `n.maxHi < hi` | no interval below reaches `hi`: none covers `q` | `Lookup`, `LookupOuter`, `Supersets` |
| `n.maxHi < lo` | no interval below reaches `lo`: none overlaps `q` | `Overlaps`, `Overlapping` |
| n sorts after `q` | n and its right subtree start later, or at `lo` but end before `hi`: none covers `q` | `Lookup`, `LookupOuter`, `Supersets` |
| n sorts before `q` | n and its left subtree start earlier, or at `lo` but end after `hi`: none is covered by `q` | `Subsets` |
| `n.lo > hi` | n and its right subtree start after `q` | `Overlaps`, `Overlapping`, `Subsets` |

The first two come from the [augmentation](Augmentation.md), the others from
the [sort order](Sorting-Intervals.md).

## Lookup

`Lookup` finds the most specific interval that covers `q`, the last
covering one in sort order. At every node it first asks `maxHi` whether
anything below can cover `q` at all. Then the sort order decides:

- if the node sorts **after** `q`, neither it nor its right subtree can
  cover `q`. The search goes on in its left subtree;
- if the node **is** `q`, it covers `q`, and nothing that sorts after it
  can. The search is done;
- if the node sorts **before** `q`, the answer may be in the right subtree,
  in the node itself, or in the left subtree. They are tried in this order,
  because later in sort order is more specific. First a recursive call
  searches the right subtree. Then the node is tested. Then the loop goes
  on with the left subtree.

The code, with its comments:

<!-- BEGIN generated: lookup code -->
```go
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
```
<!-- END generated: lookup code -->

### Lookup, step by step

The steps show `Lookup` on the example treap for `q = [91, 93]`. The
colors show what happens to each node: visited, visited but not covering,
skipped by `maxHi`, the result.

<!-- BEGIN generated: lookup steps -->
<div class="steps" markdown>

<div class="panel" markdown>

```go
func lookup[T any](n *node[T], lo, hi Uint128) *node[T] {
    for n != nil {
        if less(n.maxHi, hi) {
            return nil
        }

        c := cmpKey(n.lo, n.hi, lo, hi)
        if c > 0 {
            n = n.left
            continue
        }
        if c == 0 {
            return n
        }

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
```

</div>

<div data-lines="1-1" markdown>

### Step 1: The query

![Lookup of q = [91, 93]: the last interval in sort order that covers q](images/lookup-step-01.svg)

`Lookup` of the query `q = [91, 93]`: the most specific interval that
covers it, the last covering one in sort order, see
[chapter 2](Sorting-Intervals.md). Only one interval covers it, `[45, 95]`;
`[70, 90]` ends too early. The walk starts at the root.

</div>

<div data-lines="3-3" markdown>

### Step 2: maxHi of the root

![maxHi of [22, 40] is 95 >= 93: an interval below may cover q](images/lookup-step-02.svg)

```go
if less(n.maxHi, hi) {
```

The first test at every node: does anything in this subtree reach
`q.hi = 93`? The `maxHi` of the root is 95, so the search goes on.

</div>

<div data-lines="16-16" markdown>

### Step 3: Right first

![[22, 40] sorts before q: the right subtree sorts after it, search there first](images/lookup-step-03.svg)

```go
if r := lookup(n.right, lo, hi); r != nil {
```

`[22, 40]` sorts before `q`. Such a node can cover `q`; this one ends too
early, but lookup doesn't test that yet. The wanted interval is the **last**
covering one in sort order, and the right subtree sorts after `[22, 40]`: if
anything there covers `q`, it wins. So lookup calls itself on the right
subtree first, and keeps `[22, 40]` and its left subtree for later.

</div>

<div data-lines="3-3" markdown>

### Step 4: maxHi of [70, 90]

![maxHi of [70, 90] is 95 >= 93: an interval below may cover q](images/lookup-step-04.svg)

```go
if less(n.maxHi, hi) {
```

Still 95: something below `[70, 90]` reaches 93.

</div>

<div data-lines="16-16" markdown>

### Step 5: Right first, again

![[70, 90] sorts before q: the right subtree sorts after it, search there first](images/lookup-step-05.svg)

```go
if r := lookup(n.right, lo, hi); r != nil {
```

`[70, 90]` sorts before `q` as well. Again the right subtree comes first.

</div>

<div data-lines="3-4" markdown>

### Step 6: Skip [72, 75]

![maxHi of [72, 75] is 75 < 93: no interval in this subtree reaches 93, skip it](images/lookup-step-06.svg)

```go
if less(n.maxHi, hi) {
    return nil
```

The `maxHi` of `[72, 75]` is 75: nothing in this subtree reaches 93, so
nothing in it covers `q`. One comparison, and the subtree is done. The call
returns nil.

</div>

<div data-lines="19-19" markdown>

### Step 7: [70, 90] doesn't cover q

![nothing in the right subtree, and [70, 90] doesn't cover q: 90 < 93](images/lookup-step-07.svg)

```go
if n.covers(lo, hi) {
```

Back at `[70, 90]`: its right subtree had nothing, so `[70, 90]` itself
would be next. But it ends at 90, before 93, so it doesn't cover `q`.

</div>

<div data-lines="22-22" markdown>

### Step 8: Then the left subtree

![only the left subtree of [70, 90] is left, it sorts before [70, 90]](images/lookup-step-08.svg)

```go
n = n.left
```

Only the left subtree of `[70, 90]` is left. The loop goes on with it in
the same call, no new recursion: `n = n.left`.

</div>

<div data-lines="3-3" markdown>

### Step 9: maxHi of [45, 95]

![maxHi of [45, 95] is 95 >= 93: an interval below may cover q](images/lookup-step-09.svg)

```go
if less(n.maxHi, hi) {
```

95 again, the search goes on.

</div>

<div data-lines="16-16" markdown>

### Step 10: Right first

![[45, 95] sorts before q: the right subtree sorts after it, search there first](images/lookup-step-10.svg)

```go
if r := lookup(n.right, lo, hi); r != nil {
```

`[45, 95]` sorts before `q`, so its right subtree comes first.

</div>

<div data-lines="3-4" markdown>

### Step 11: Skip [50, 55]

![maxHi of [50, 55] is 55 < 93: no interval in this subtree reaches 93, skip it](images/lookup-step-11.svg)

```go
if less(n.maxHi, hi) {
    return nil
```

The `maxHi` of `[50, 55]` is 55, far below 93: skipped.

</div>

<div data-lines="19-20" markdown>

### Step 12: [45, 95] covers q

![nothing in the right subtree, but [45, 95] covers q: it is the result](images/lookup-step-12.svg)

```go
if n.covers(lo, hi) {
    return n
```

Back at `[45, 95]`: nothing in its right subtree, and `[45, 95]` covers
`q`, 45 ≤ 91 and 95 ≥ 93. It is the last covering interval in sort order:
everything after it was in the subtrees searched before. Its left subtree
sorts before it and is never looked at.

</div>

<div data-lines="16-17" markdown>

### Step 13: Back at the root

![the right subtree of [22, 40] found [45, 95]: that is the last covering interval](images/lookup-step-13.svg)

```go
if r := lookup(n.right, lo, hi); r != nil {
    return r
```

The call on the right subtree of the root returns `[45, 95]`. The root
returns it immediately. Everything in its left subtree sorts before
`[45, 95]`, so nothing there can be the last covering interval.

</div>

<div data-lines="1-1" markdown>

### Step 14: The result

![the result is [45, 95]; the left subtree of the root was never visited](images/lookup-step-14.svg)

`[45, 95]`, after five nodes. The other four were never visited: the left
subtree of the root, because the answer was found on its right, and
`[25, 30]`, the left child of the result.

</div>

</div>
<!-- END generated: lookup steps -->

### How many nodes?

At first the walk follows the search path of `q`, at most down to the place
where `q` would be. If there is no result yet, it goes back up. At every
node that sorts before `q` it tests the node itself and then its left
subtree. Everything in such a subtree sorts before `q`, so its `maxHi`
decides immediately. If nothing in it reaches `hi`, this one comparison is
enough. Otherwise it holds a result, and the walk goes straight down to it
and stops.

So `Lookup` walks two paths at most, with one more node beside each step,
like `[72, 75]` and `[50, 55]` above. That makes O(log n) nodes in
expectation. In a treap of a million ranges it touches a few dozen nodes
and takes about half a microsecond. At that size the time goes into
fetching nodes from memory, not into the comparisons.

## LookupOuter

`LookupOuter` finds the least specific covering interval, the first one in
sort order. It is the mirror image: the left subtree first, then the node,
then the right subtree.

<!-- BEGIN generated: lookupOuter code -->
```go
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
```
<!-- END generated: lookupOuter code -->

## Overlaps

`Overlaps` reports whether any interval overlaps `q`. An interval overlaps
`q` if it starts at or before `hi` and ends at or after `lo`. The subtree
test is `maxHi < lo`. Any hit will do, so the node itself is tested first,
then the left subtree. The right subtree is only searched if the node
doesn't start after `hi`.

<!-- BEGIN generated: overlaps code -->
```go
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
```
<!-- END generated: overlaps code -->

## The iterators

`Supersets`, `Subsets`, `Overlapping`, `Before`, `After`, `All` and
`Backward` return an `iter.Seq[T]`, for a `range` loop:

```go
for rule := range acl.Supersets(iprange.FromAddr(ip)) {
	fmt.Println(rule) // from the least to the most specific
}
```

Internally, each is an in-order walk: left subtree, node, right subtree. It
skips by the rules above and passes every result to `yield`. When the loop
breaks, `yield` returns false, and every level of the walk returns
immediately. The results come in sort order. `Backward` walks the other way
round.

`Supersets` is `Lookup` without the stop at the first hit:

<!-- BEGIN generated: supersets code -->
```go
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
```
<!-- END generated: supersets code -->

The cost of an iterator depends on how well it can skip:

| iterator | skips by | expected cost for k results |
|---|---|---|
| `Supersets` | `maxHi` and the sort order | O((k+1) log n) |
| `Overlapping` | `maxHi` and `lo` | O((k+1) log n) |
| `After` | `lo` | O(log n + k) |
| `Subsets` | the sort order only | can visit intervals that start inside `q` but end after it |
| `Before` | `lo` only | can visit intervals that start before `q` and reach into it |
| `All`, `Backward` | nothing | O(n) |

For `Supersets` and `Overlapping`, every subtree the walk enters holds a
result, apart from one search path. `Subsets` and `Before` can't skip by
the upper bounds, see [chapter 5](Augmentation.md#what-maxhi-cant-do). For
IP data that costs little. For deeply nested intervals it can cost a walk
over all of them.

## No allocations

The queries are **generic methods**, new in Go 1.27:

```go
func (t *Tree[T]) Lookup[Q Interval](q Q) (item T, ok bool)
```

The query `q` can be any type with a `Bounds` method, not only the item
type, for example an `iprange.IPRange` for a tree of `*Rule`. With an
interface parameter, `Lookup(q Interval)`, a value like an `IPRange` would
be boxed into an interface. That usually costs one allocation per query,
unless the compiler can avoid it. As a type parameter it stays a plain
value. `Get`, `Lookup`, `LookupOuter` and `Overlaps` allocate nothing. An
iterator allocates a few closures, once per loop, not per result.

---

Previous: [6. Split and Join](Split-and-Join.md) ·
Next: [8. Building in Linear Time](Building-in-Linear-Time.md)
