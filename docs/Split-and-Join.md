# 6. Split and Join

> **In short:** split cuts a treap at a key into three parts: everything
> before the key, the key itself, and everything after it. join glues two
> treaps together, if all keys of the first sort before all keys of the
> second. Both walk down one or two paths and fix the nodes on the way back
> up, O(log n) in expectation. Insert, delete and union are built from
> them: insert splits the subtree that the new node takes over, delete
> joins the two subtrees of the removed node, union splits one treap at
> the root of the other. This chapter shows split and join step by step,
> with the code that runs.

## Split

split walks down from the root along the search path of the key. At every
node it asks one question: does this node sort before or after the key?

- **Before the key:** the node and its whole left subtree belong to the
  left part. Only its right subtree can still hold keys on both sides, so
  the cut continues there.
- **After the key:** the mirror image. The node and its right subtree
  belong to the right part, the cut continues in its left subtree.
- **The key itself:** its left subtree is the rest of the left part, its
  right subtree the rest of the right part. The walk ends.

On the way back up, every node on the path takes the piece for its side
as its new child, and `recalc` updates its `maxHi`, the largest `hi` in its
subtree, see [chapter 5](Augmentation.md). Between these two lines the
`maxHi` is out of date for a moment, which is why every change of a child
is followed by `recalc`.

The animation shows split on the example treap with the key <code>[<b>45</b>, 95]</code>.
The code panel holds the real code, without its comments, and highlights
the lines that run. Below the animation, the same steps follow one by one,
with the code of each step and what happens.

![split of the example treap at the key [45, 95], animated](images/split.svg)

The code, with its comments:

<!-- BEGIN generated: split code -->
```go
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
```
<!-- END generated: split code -->

`w.writable(n)` returns the node to change: `n` itself here, a copy for
the persistent updates of [chapter 9](Persistence-and-Transactions.md). The
pictures show the in place case.

### Step by step

<!-- BEGIN generated: split steps -->
### Step 1: The treap and the key

![split, step 1](images/split-step-01.svg)

The example treap of [chapter 4](Treaps.md), cut at the key <code>[<b>45</b>, 95]</code>. Every
node shows its interval and its `maxHi`, the largest `hi` in its subtree,
see [chapter 5](Augmentation.md). The key decides at every node; the
priorities play no role in split.

### Step 2: [22, 40] sorts before the key

![split, step 2](images/split-step-02.svg)

```go
switch c := cmpKey(n.lo, n.hi, lo, hi); {
case c < 0:
```

`cmpKey` compares the root with the key: <code>[<b>22</b>, 40]</code> starts earlier, so it
sorts before the key. Its whole left subtree sorts before <code>[<b>22</b>, 40]</code>, so
before the key as well. All these nodes end up in the left part, blue.
Only the right subtree of <code>[<b>22</b>, 40]</code> can hold intervals on both sides of
the key.

### Step 3: Cut through the right subtree

![split, step 3](images/split-step-03.svg)

```go
left, mid, right = split(n.right, lo, hi, w)
```

split calls itself on the right subtree of <code>[<b>22</b>, 40]</code>, the treap below
<code>[<b>70</b>, 90]</code>. The call stack below the tree shows the recursion: the call on
<code>[<b>22</b>, 40]</code> waits for the result.

### Step 4: [70, 90] sorts after the key

![split, step 4](images/split-step-04.svg)

```go
switch c := cmpKey(n.lo, n.hi, lo, hi); {
// ...
case c > 0:
```

<code>[<b>70</b>, 90]</code> starts after 45, so it and its whole right subtree belong to the
right part, yellow. The cut continues in its left subtree.

### Step 5: Cut through the left subtree

![split, step 5](images/split-step-05.svg)

```go
left, mid, right = split(n.left, lo, hi, w)
```

split calls itself on <code>[<b>45</b>, 95]</code>, the left child of <code>[<b>70</b>, 90]</code>. The walk
down follows the search path of the key, exactly as a lookup of the key
would.

### Step 6: The key itself

![split, step 6](images/split-step-06.svg)

```go
switch c := cmpKey(n.lo, n.hi, lo, hi); {
// ...
default:
```

<code>[<b>45</b>, 95]</code> is the key. Everything in its left subtree sorts before it,
everything in its right subtree after it: <code>[<b>25</b>, 30]</code> is the rest of the
left part, <code>[<b>50</b>, 55]</code> the rest of the right part. The walk down ends here.

### Step 7: Cut the key node loose

![split, step 7](images/split-step-07.svg)

```go
left, right = n.left, n.right
n.left, n.right = nil, nil
```

The key node gives up its children, they are the left and the right part
of this call. The nodes above still point to the key node: nothing has
been relinked yet.

### Step 8: Return the three parts

![split, step 8](images/split-step-08.svg)

```go
n.recalc()
return left, n, right
```

`recalc` gives the lone key node its own `hi` as `maxHi`. The call returns
three treaps: left <code>[<b>25</b>, 30]</code>, mid <code>[<b>45</b>, 95]</code> and right <code>[<b>50</b>, 55]</code>. Now the
recursion unwinds, and every node on the search path takes the piece for
its side as its new child.

### Step 9: [70, 90] takes the right part

![split, step 9](images/split-step-09.svg)

```go
n.left = right
```

Back in the call on <code>[<b>70</b>, 90]</code>, which sorts after the key: the part after
the key, <code>[<b>50</b>, 55]</code>, becomes its new left child, the pointer slides from
<code>[<b>45</b>, 95]</code> to <code>[<b>50</b>, 55]</code>. The `maxHi` of <code>[<b>70</b>, 90]</code> still says 95, the `hi`
of the key, which is no longer below it.

### Step 10: Recalculate [70, 90]

![split, step 10](images/split-step-10.svg)

```go
n.recalc()
return left, mid, n
```

`recalc` sets the `maxHi` of <code>[<b>70</b>, 90]</code> to 90, the largest `hi` left in its
subtree. <code>[<b>70</b>, 90]</code> with its subtree is the right part of this call; the
left part, <code>[<b>25</b>, 30]</code>, is passed up unchanged.

### Step 11: [22, 40] takes the left part

![split, step 11](images/split-step-11.svg)

```go
n.right = left
```

Back in the outermost call: the part before the key, <code>[<b>25</b>, 30]</code>, becomes
the new right child of <code>[<b>22</b>, 40]</code>. <code>[<b>70</b>, 90]</code> is no longer below it, but
the `maxHi` of <code>[<b>22</b>, 40]</code> still says 95.

### Step 12: Recalculate [22, 40]

![split, step 12](images/split-step-12.svg)

```go
n.recalc()
return n, mid, right
```

`recalc` sets the `maxHi` of <code>[<b>22</b>, 40]</code> to 40, its own `hi`: nothing below
it reaches further any more. The outermost call returns <code>[<b>22</b>, 40]</code> as the
left part, the key, and <code>[<b>70</b>, 90]</code> as the right part.

### Step 13: The result

![split, step 13](images/split-step-13.svg)

Three treaps: everything before the key, the key, everything after it.
Each one is a valid treap, in search tree order and in heap order: every
node keeps only nodes that were below it before. split changed four
pointers and recalculated the three nodes on the search path; the rest of
the treap was never visited.
<!-- END generated: split steps -->

Notice what does *not* happen. Every node on the search path is compared
with the key only once, no subtree off the path is visited, and no
priority is looked at. The three parts keep the heap order, because every
node keeps only nodes that were below it before, or loses some of them.

## Join

join is the reverse of split without a key in the middle. It takes two
treaps `a` and `b`, all of `a` before all of `b`. The root of the result
must be the root with the higher priority. If that is the root of `a`, its
left subtree stays, and `b` is joined into its right subtree; if it is the
root of `b`, `a` is joined into the left subtree of `b`. The recursion
ends when one of the treaps is empty.

So join walks down the right spine of `a` and the left spine of `b` at
the same time, and merges the two spines by priority.

![join of the two parts without the key, animated](images/join.svg)

The code, with its comments:

<!-- BEGIN generated: join code -->
```go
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
```
<!-- END generated: join code -->

### Step by step

<!-- BEGIN generated: join steps -->
### Step 1: Two treaps

![join, step 1](images/join-step-01.svg)

join glues two treaps `a` and `b` together, where every interval of `a`
sorts before every interval of `b`. Here `a` and `b` are the left and the
right part of the split above, without the key: join puts the treap back
together, without <code>[<b>45</b>, 95]</code>. That is what a delete does, see below.

### Step 2: [22, 40] wins

![join, step 2](images/join-step-02.svg)

```go
if above(a, b) {
```

Both roots compete for the root of the result, and the higher priority
wins: <code>[<b>22</b>, 40]</code> with 90 against 70. All of `b` sorts after `a`, so `b`
belongs into the right subtree of <code>[<b>22</b>, 40]</code>. Its left subtree stays as it
is.

### Step 3: Join b into the right subtree

![join, step 3](images/join-step-03.svg)

```go
a.right = join(a.right, b, w)
```

join calls itself with the right subtree of <code>[<b>22</b>, 40]</code>, which is
<code>[<b>25</b>, 30]</code>, and `b`.

### Step 4: [70, 90] wins

![join, step 4](images/join-step-04.svg)

```go
if above(a, b) {
```

Now <code>[<b>70</b>, 90]</code> has the higher priority, 70 against 30, and becomes the root
of this join. `a` sorts before `b`, so `a` belongs into the left subtree of
<code>[<b>70</b>, 90]</code>.

### Step 5: Join a into the left subtree

![join, step 5](images/join-step-05.svg)

```go
b.left = join(a, b.left, w)
```

join calls itself with <code>[<b>25</b>, 30]</code> and the left subtree of <code>[<b>70</b>, 90]</code>,
which is <code>[<b>50</b>, 55]</code>.

### Step 6: [25, 30] wins

![join, step 6](images/join-step-06.svg)

```go
if above(a, b) {
```

<code>[<b>25</b>, 30]</code> wins, 30 against 20, and <code>[<b>50</b>, 55]</code> goes into its right
subtree.

### Step 7: One treap is empty

![join, step 7](images/join-step-07.svg)

```go
a.right = join(a.right, b, w)
```

<code>[<b>25</b>, 30]</code> has no right subtree, so the next call joins an empty treap
with <code>[<b>50</b>, 55]</code>.

### Step 8: The other one is the result

![join, step 8](images/join-step-08.svg)

```go
if a == nil {
    return b
```

If one treap is empty, the other one is the result. The recursion ends and
returns <code>[<b>50</b>, 55]</code>.

### Step 9: [25, 30] takes the result

![join, step 9](images/join-step-09.svg)

```go
a.right = join(a.right, b, w)
```

Back in the call on <code>[<b>25</b>, 30]</code> and <code>[<b>50</b>, 55]</code>: the result becomes the
right child of <code>[<b>25</b>, 30]</code>. For a moment <code>[<b>50</b>, 55]</code> has two parents,
<code>[<b>70</b>, 90]</code> still points to it. The `maxHi` of <code>[<b>25</b>, 30]</code> is out of date.

### Step 10: Recalculate [25, 30]

![join, step 10](images/join-step-10.svg)

```go
a.recalc()
return a
```

`recalc` sets the `maxHi` of <code>[<b>25</b>, 30]</code> to 55, the `hi` of its new child.

### Step 11: [70, 90] takes the result

![join, step 11](images/join-step-11.svg)

```go
b.left = join(a, b.left, w)
```

Back in the call on <code>[<b>25</b>, 30]</code> and <code>[<b>70</b>, 90]</code>: the joined treap becomes the
left child of <code>[<b>70</b>, 90]</code>. <code>[<b>50</b>, 55]</code> has only one parent again, but now
<code>[<b>25</b>, 30]</code> has two: <code>[<b>22</b>, 40]</code> still points to it, until the outermost call
takes its result. The `maxHi` of <code>[<b>70</b>, 90]</code> is still right, nothing below
it reaches beyond 90.

### Step 12: Recalculate [70, 90]

![join, step 12](images/join-step-12.svg)

```go
b.recalc()
return b
```

`recalc` keeps the `maxHi` of <code>[<b>70</b>, 90]</code> at 90.

### Step 13: [22, 40] takes the result

![join, step 13](images/join-step-13.svg)

```go
a.right = join(a.right, b, w)
```

Back in the outermost call: the joined treap becomes the right child of
<code>[<b>22</b>, 40]</code>, whose `maxHi` of 40 is out of date now.

### Step 14: Recalculate [22, 40]

![join, step 14](images/join-step-14.svg)

```go
a.recalc()
return a
```

`recalc` sets the `maxHi` of <code>[<b>22</b>, 40]</code> to 90, the `hi` of <code>[<b>70</b>, 90]</code>.

### Step 15: The result

![join, step 15](images/join-step-15.svg)

One treap with eight intervals, in search tree order and in heap order.
join walked down the right spine of `a`, <code>[<b>22</b>, 40]</code> and <code>[<b>25</b>, 30]</code>, and
the left spine of `b`, <code>[<b>70</b>, 90]</code> and <code>[<b>50</b>, 55]</code>, and merged the two by
priority. No node off these two spines was visited.
<!-- END generated: join steps -->

## Built from split and join

### Insert

A new node belongs where the heap order puts it: below every node with a
higher priority, above every node with a lower one. insert walks down the
search path of the new interval as long as the nodes on it have a higher
priority. At the first node with a lower priority, the new node takes its
place, and split cuts the subtree of that node at the new interval: the
part before becomes the left child of the new node, the part after its
right child.

If an interval with the same bounds already exists, it has the same
priority, so the walk reaches it first; then only the item is replaced,
and the shape stays.

<!-- BEGIN generated: insert code -->
```go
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
```
<!-- END generated: insert code -->

### Delete

A node to remove has two subtrees, all of the left one before all of the
right one: exactly the input of join. The joined subtrees take the place
of the node, and the nodes on the path above recalculate. If the interval
doesn't exist, nothing changes, not even in the persistent case: the path
is copied only on the way back from a hit.

<!-- BEGIN generated: remove code -->
```go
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
```
<!-- END generated: remove code -->

### Union

Two treaps of the same domain, with keys in any order, are merged by
union. The root with the higher priority becomes the root of the result.
split cuts the other treap at its key, and the two parts are merged
recursively into its left and right subtree. If the other treap holds the
same interval, split returns it as the middle part; one of the two items
survives, the other node is dropped.

<!-- BEGIN generated: union code -->
```go
// union merges the treaps a and b. For an interval in both treaps the item
// of b is taken if bWins, else the item of a.
//
// In place both inputs are consumed. Persistent and in a transaction, the
// nodes of both inputs are made writable before a change: the inputs
// stay unchanged, the result shares their unchanged subtrees.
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
```
<!-- END generated: union code -->

For trees of m and n intervals, m ≤ n, union takes O(m log(n/m + 1))
expected time (Blelloch and Reid-Miller, 1998). That is O(m log n) for a
small tree merged into a large one, and O(n) for two trees of the same
size, better than inserting one tree into the other interval by interval.
`Union`, `UnionPersist` and `Txn.Union` all use it.

### The cost

Every one of these operations changes only the nodes on one or two paths
from the root, and recalculates them on the way back up. With the expected
depth of [chapter 4](Treaps.md), each costs O(log n) in expectation. This is
also what makes the persistent updates of
[chapter 9](Persistence-and-Transactions.md) cheap: only the nodes on these
paths must be copied.

---

Previous: [5. Augmentation](Augmentation.md) ·
Next: [7. Queries, Step by Step](Queries-Step-by-Step.md)
