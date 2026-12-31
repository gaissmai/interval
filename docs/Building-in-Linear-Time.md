# 8. Building in Linear Time

> **In short:** `New` builds a tree from many items at once. It sorts them,
> and then builds each treap from the sorted nodes in linear time, without
> a single search. A new node always belongs on the right spine, the path
> from the root always to the right. `New` keeps this path on a stack. The
> result is the same treap that inserts one by one would give. For a
> million ranges, `New` takes 0.3 µs per range, the sort included.

## Why not insert one by one?

A tree for an ACL or an IPAM is usually loaded in one go: from a file, a
database, an API. Inserting n intervals one by one costs O(n log n): every
insert searches its place and splits a subtree. That works, but it does not
use one fact: when the intervals come **sorted**, their places are known in
advance.

## The right spine

Take the intervals in sort order, and the treap of the first k of them. The
next interval sorts after all of them, so it must be the **rightmost** node
of the search tree. It lies on the **right spine**, the path from the root
always to the right.

Where on the spine? The heap order decides. The spine runs from the root
downwards, so its priorities decrease. Between equal ones the sort order
decides, see [chapter 4](Treaps.md#equal-priorities). The new node must be
below every spine node with a higher priority, and above every spine node
with a lower one:

- the spine nodes with a **lower** priority than the new node form the
  lower end of the spine. They must be below the new node, and they all
  sort before it, so they become its **left** subtree. The highest of them
  brings the others with it, because they are already below it;
- the new node becomes the **right child** of the lowest remaining spine
  node, the one with a higher priority, or the new root if there is none.

So the spine is a **stack**: pop the nodes with a lower priority, link,
push the new node. This is the classic construction of a **Cartesian
tree** in linear time (Vuillemin, 1980). Every node is pushed once and
popped at most once, so all of it takes O(n), whatever the priorities.

## Build, step by step

The code, with its comments:

<!-- BEGIN generated: build code -->
```go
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
```
<!-- END generated: build code -->

### The steps

They build the example treap from its nine nodes in sort order. The stack
below the treap is the spine, root first.

<!-- BEGIN generated: build steps -->
<div class="steps" markdown>

<div class="panel" markdown>

```go
func build[T any](ns []*node[T]) *node[T] {
    if len(ns) == 0 {
        return nil
    }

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

    root := spine[0]
    recalcAll(root)
    return root
}
```

</div>

<div data-lines="1-1" markdown>

### Step 1: The nodes, in sort order

![the nodes arrive in sort order, none is built yet; the spine is empty](images/build-step-01.svg)

The nine nodes of the example arrive in sort order. Dashed nodes are not
built yet. Their priorities decide everything that follows. `maxHi` is
shown as unknown. `build` doesn't maintain it while the shape grows. It
computes it once at the end. The spine, the path from the root always to
the right, is empty.

</div>

<div data-lines="13-17" markdown>

### Step 2: [0, 30]: the first node

![[0, 30] is the first node: the root, and the whole spine](images/build-step-02.svg)

```go
n.left = last
if len(spine) > 0 {
    spine[len(spine)-1].right = n
}
spine = append(spine, n)
```

The first node is the whole treap so far: the root, and the whole spine.

</div>

<div data-lines="13-17" markdown>

### Step 3: [5, 20] goes below [0, 30]

![[5, 20] has a lower priority than [0, 30]: it becomes its right child](images/build-step-03.svg)

```go
n.left = last
if len(spine) > 0 {
    spine[len(spine)-1].right = n
}
spine = append(spine, n)
```

<code>[<b>5</b>, 20]</code> sorts after everything built so far, so it belongs on the right
spine. Its priority, 60, is lower than that of the spine end, <code>[<b>0</b>, 30]</code>
with 80, so nothing is popped: it becomes the right child of <code>[<b>0</b>, 30]</code>.

</div>

<div data-lines="13-17" markdown>

### Step 4: [10, 15] goes below [5, 20]

![[10, 15] has a lower priority than [5, 20]: it becomes its right child](images/build-step-04.svg)

```go
n.left = last
if len(spine) > 0 {
    spine[len(spine)-1].right = n
}
spine = append(spine, n)
```

The same again: priority 35 is lower than 60, <code>[<b>10</b>, 15]</code> becomes the
right child of the spine end and the new spine end.

</div>

<div data-lines="9-11" markdown>

### Step 5: [22, 40] pops the whole spine

![[22, 40] has a higher priority than the end of the spine: pop [10, 15], [5, 20], [0, 30]](images/build-step-05.svg)

```go
for len(spine) > 0 && above(n, spine[len(spine)-1]) {
    last = spine[len(spine)-1]
    spine = spine[:len(spine)-1]
```

<code>[<b>22</b>, 40]</code> has the priority 90, higher than every node on the spine. The
heap order puts all of them below it: the loop pops <code>[<b>10</b>, 15]</code>, <code>[<b>5</b>, 20]</code>
and <code>[<b>0</b>, 30]</code>. The last one popped, <code>[<b>0</b>, 30]</code>, is the highest of them, and
still holds the other two below it.

</div>

<div data-lines="13-17" markdown>

### Step 6: [22, 40] becomes the root

![[22, 40] takes [0, 30] as its left child and becomes the new root](images/build-step-06.svg)

```go
n.left = last
if len(spine) > 0 {
    spine[len(spine)-1].right = n
}
spine = append(spine, n)
```

The popped chain sorts before <code>[<b>22</b>, 40]</code>, so
<code>[<b>0</b>, 30]</code> with everything below it becomes the left child
of <code>[<b>22</b>, 40]</code>. The spine is empty, so
<code>[<b>22</b>, 40]</code> is the new root, and the spine is only
<code>[<b>22</b>, 40]</code>.

</div>

<div data-lines="13-17" markdown>

### Step 7: [25, 30] goes below [22, 40]

![[25, 30] has a lower priority than [22, 40]: it becomes its right child](images/build-step-07.svg)

```go
n.left = last
if len(spine) > 0 {
    spine[len(spine)-1].right = n
}
spine = append(spine, n)
```

Priority 30 is lower than 90: right child of <code>[<b>22</b>, 40]</code>.

</div>

<div data-lines="9-11" markdown>

### Step 8: [45, 95] pops [25, 30]

![[45, 95] has a higher priority than the end of the spine: pop [25, 30]](images/build-step-08.svg)

```go
for len(spine) > 0 && above(n, spine[len(spine)-1]) {
    last = spine[len(spine)-1]
    spine = spine[:len(spine)-1]
```

Priority 50 is higher than the 30 of the spine end <code>[<b>25</b>, 30]</code>, but lower
than the 90 of <code>[<b>22</b>, 40]</code>. Only <code>[<b>25</b>, 30]</code> is popped.

</div>

<div data-lines="13-17" markdown>

### Step 9: [45, 95] takes [25, 30]

![[45, 95] takes [25, 30] as its left child and becomes the right child of [22, 40]](images/build-step-09.svg)

```go
n.left = last
if len(spine) > 0 {
    spine[len(spine)-1].right = n
}
spine = append(spine, n)
```

<code>[<b>25</b>, 30]</code> becomes the left child of <code>[<b>45</b>, 95]</code>, and <code>[<b>45</b>, 95]</code> the new
right child of <code>[<b>22</b>, 40]</code>, in the place of <code>[<b>25</b>, 30]</code>.

</div>

<div data-lines="13-17" markdown>

### Step 10: [50, 55] goes below [45, 95]

![[50, 55] has a lower priority than [45, 95]: it becomes its right child](images/build-step-10.svg)

```go
n.left = last
if len(spine) > 0 {
    spine[len(spine)-1].right = n
}
spine = append(spine, n)
```

Priority 20 is lower than 50: right child of <code>[<b>45</b>, 95]</code>.

</div>

<div data-lines="9-11" markdown>

### Step 11: [70, 90] pops two nodes

![[70, 90] has a higher priority than the end of the spine: pop [50, 55], [45, 95]](images/build-step-11.svg)

```go
for len(spine) > 0 && above(n, spine[len(spine)-1]) {
    last = spine[len(spine)-1]
    spine = spine[:len(spine)-1]
```

Priority 70 is higher than 20 and 50: <code>[<b>50</b>, 55]</code> and <code>[<b>45</b>, 95]</code> are
popped, <code>[<b>22</b>, 40]</code> with 90 stays.

</div>

<div data-lines="13-17" markdown>

### Step 12: [70, 90] takes [45, 95]

![[70, 90] takes [45, 95] as its left child and becomes the right child of [22, 40]](images/build-step-12.svg)

```go
n.left = last
if len(spine) > 0 {
    spine[len(spine)-1].right = n
}
spine = append(spine, n)
```

<code>[<b>45</b>, 95]</code>, with <code>[<b>25</b>, 30]</code> and <code>[<b>50</b>, 55]</code> below it, becomes the left child
of <code>[<b>70</b>, 90]</code>, and <code>[<b>70</b>, 90]</code> the right child of <code>[<b>22</b>, 40]</code>.

</div>

<div data-lines="13-17" markdown>

### Step 13: [72, 75] goes below [70, 90]

![[72, 75] has a lower priority than [70, 90]: it becomes its right child](images/build-step-13.svg)

```go
n.left = last
if len(spine) > 0 {
    spine[len(spine)-1].right = n
}
spine = append(spine, n)
```

Priority 40 is lower than 70: right child of <code>[<b>70</b>, 90]</code>. All nine nodes
are in place.

</div>

<div data-lines="20-21" markdown>

### Step 14: recalcAll

![all nodes are built; recalcAll sets maxHi and count, children before parents](images/build-step-14.svg)

```go
root := spine[0]
recalcAll(root)
```

The shape is final, but `maxHi` and `count` are not computed yet: every
node still holds the values it got as a leaf, its own `hi` and 1.
`recalcAll` walks the treap once, children before parents, and calls
`recalc` on every node: now `maxHi` is known everywhere, and the root
knows that <code>[<b>45</b>, 95]</code> reaches 95.

</div>

<div data-lines="1-1" markdown>

### Step 15: The result

![the result: the same treap that the inserts give, built without a single search](images/build-step-15.svg)

The same treap that nine inserts give, see [chapter 4](Treaps.md), built
without a single search and without a single split: every node was
pushed once and popped at most once.

</div>

</div>
<!-- END generated: build steps -->

## Augmentation at the end

While the shape grows, `build` doesn't touch `maxHi` and `count`. A node on
the spine can still get new descendants. To keep the fields up to date,
every new node would need a walk up the spine. Instead, `recalcAll` sets
them once at the end, children before parents. That takes O(n) again.

## New

`New` puts it together. It reads the bounds of every item once and sorts
compact entries that hold the bounds. Of several items with equal bounds it
keeps the last one, as repeated inserts would. Then it builds one treap per
domain:

<!-- BEGIN generated: New code -->
```go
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
```
<!-- END generated: New code -->

Two details:

- **A private copy of the items.** `Bounds` is code of the caller. If it
  changed the slice while `New` runs, the nodes could get items whose
  bounds were never read. `New` works on its own copy.
- **Nodes in sort order.** The nodes are allocated in sort order, so
  neighbors in the order tend to be neighbors in memory. The iterators walk
  in sort order, so they touch fewer cache lines.

The cost is the sort, O(n log n), plus O(n) for the treaps. From the
[numbers on the home page](index.md#interval-in-numbers): 132 ns per range for
a thousand ranges, 302 ns for a million, one allocation per range, the
node.

And because a treap has [exactly one shape](Treaps.md#exactly-one-shape),
the result is the same treap that inserts one by one would give, in any
order. The tool that draws the pictures of this chapter checks that, see
[chapter 10](Testing-a-Treap.md#the-pictures-of-this-guide).

---

Previous: [7. Queries, Step by Step](Queries-Step-by-Step.md) ·
Next: [9. Persistence and Transactions](Persistence-and-Transactions.md)
