# 9. Persistence and Transactions

> **In short:** a persistent update leaves the tree unchanged and returns a
> new one. It copies only the nodes on the path of the change, O(log n),
> and shares everything else with the old version. Readers load the current
> version from an atomic pointer and never wait for a lock; a single writer
> publishes each new version. The algorithms are the same for in-place and
> persistent updates. Only a small `writer` decides whether a node is
> changed directly or copied first. A transaction batches many updates:
> once it has copied a node, it goes on with its copy.

## Readers and a writer

An ACL is read all the time: every packet, every request asks whether an
address is allowed. And now and then it changes: a rule is added, a list
is reloaded. With a lock, every lookup pays for the rare update, and a
long reload blocks all readers.

The answer, the same as in BART, is **copy-on-write**: never change a tree
that readers may be using. Build a new version next to it, and switch the
readers over in one atomic step. Readers that still hold the old version
finish their lookup on it.

## Path copying

Copying the whole tree for every change would cost O(n). But an update
changes only the nodes on one or two paths from the root, see
[chapter 6](Split-and-Join.md#the-cost). Only these need copies. Every
other subtree is unchanged and can be **shared** by the old and the new
version:

![Path copying: a persistent insert copies one path](images/persist-insert.svg)

The persistent insert of `[60, 65]` copies the four nodes on its path. The
new node lands between `[45, 95]` and `[50, 55]`, because its priority, 45,
lies between theirs. The subtrees of `[0, 30]`, `[25, 30]` and `[72, 75]`
are the same nodes in both versions. The old version is not changed at all.
It stays valid as long as someone holds it. After that the garbage
collector frees the nodes that no other version uses.

An `InsertPersist` costs 15 to 29 allocations, mostly one per copied node.
For one thousand to one million ranges it takes 0.8 to 2.2 µs, see [the
numbers](index.md#interval-in-numbers).

## Lock-free readers

With persistent updates, a single writer and any number of readers need
nothing but an atomic pointer:

```go
var current atomic.Pointer[interval.Tree[*Rule]]
current.Store(new(interval.Tree[*Rule]))

// writer, one goroutine
current.Store(current.Load().InsertPersist(rule))

// readers, any number of goroutines, no locks
rule, ok := current.Load().Lookup(iprange.FromAddr(ip))
```

A reader that loaded a version uses it for the whole lookup, even if the
writer publishes a new one in between. Two writers would need a lock
between them, or a compare-and-swap loop; the readers never do.

## One set of algorithms, three writers

The algorithms of [chapter 6](Split-and-Join.md) are written once. Before
they change a node, they ask a **writer** for the node to change:

| mode | the writer | used by |
|---|---|---|
| in place | returns the node itself | `Insert`, `Delete`, `Modify`, `Union` |
| persistent | returns a copy of the node | `InsertPersist`, `DeletePersist`, `ModifyPersist`, `UnionPersist` |
| transaction | returns the node if the transaction owns it, otherwise a copy, which it then owns | `Txn` |

<!-- BEGIN generated: writable code -->
```go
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
```
<!-- END generated: writable code -->

Three rules make this work for every algorithm:

1. Before a node is changed, it is made writable, `n = w.writable(n)`, and
   only the returned node is changed.
2. If that returned a copy, the parent must point to the copy. The
   algorithms are recursive and return the new root of their subtree. The
   parent stores it in its child field on the way back. The parent is
   writable by then, see rule 1.
3. A new node is **adopted** when it becomes part of the treap, a node that
   leaves it is **released**. Only a transaction keeps track of this.

In the step pictures of [split and join](Split-and-Join.md), `writable`
returns the node itself. In a persistent update, every node that changes in
the pictures would be a copy, and the input treaps would stay as they were.

## Transactions

A persistent update copies the whole path of the change. It does so even if
the previous update has just copied the same nodes, and nobody will ever
see the version in between. A burst of updates, like the reload of an ACL,
copies the same upper levels of the tree again and again.

A **transaction** copies a node only for the first change, and then goes on
with its copy. It keeps a set of the nodes it owns: the copies it made and
the nodes it created. A node it owns belongs to no published version, so it
can be changed in place:

```go
tx := current.Load().Txn()
for _, u := range updates {
	if u.remove {
		tx.Delete(u.rule)
	} else {
		tx.Insert(u.rule)
	}
}
current.Store(tx.Commit())
```

`Commit` returns the new tree and ends the transaction. Any further use of
it panics, because its nodes now belong to a published tree. The tree the
transaction started from is never changed. Readers keep using it until the
new one is published.

How much a transaction saves depends on how much the paths of its updates
overlap. The table shows one thousand inserts into a tree of the given
size, as one thousand persistent updates and as one transaction. The times
are in microseconds per batch:

| | 1k | 10k | 100k | 1M |
|---|---:|---:|---:|---:|
| 1000 × `InsertPersist` | 881 | 1121 | 1548 | 1988 |
| one `Txn`, 1000 × `Insert` | 470 | 871 | 1529 | 2127 |
| allocations, persistent / `Txn` | 15648 / 1922 | 19148 / 4967 | 24947 / 9176 | 28067 / 13654 |

In a small tree, the thousand paths overlap a lot, and the transaction is
twice as fast. In a large tree, random updates rarely share more than the
top levels. The transaction still saves half of the allocations or more. It
saves no time, because every copy also costs an entry in the set of owned
nodes.

## Union and sharing

`UnionPersist` merges two trees without changing either. The new tree
shares the unchanged nodes of both of them: union copies only the nodes it
changes.

`Union` in place changes `t`, and must not change `o`. So it copies all
nodes of `o` first, O(size(o)), and then merges in place. But it does not
separate nodes that `t` and `o` already share. If `o` came from a
persistent update of `t`, the two share nodes, and an in-place `Union` on
`t` would change `o` too. For trees that share nodes, use `UnionPersist`.

## Comparing versions

Versions share most of their nodes, and `Equal` makes use of that. It walks
two trees in parallel. This works because equal sets of intervals have [the
same shape](Treaps.md#exactly-one-shape). A subtree that both versions
share is the same pointer on both sides, so it is equal without looking
inside. So comparing two versions costs only the parts where they differ.

## The rules

Persistence is safe only if nothing changes a node that a published
version can see. The package enforces what it can, and documents the rest:

- **Don't mix** persistent and in-place updates on versions that share
  nodes: an in-place update would change the other versions too. The same
  holds for a transaction: don't update the tree it started from in place,
  neither while it is open nor while the committed tree is in use. `Clone`
  returns a tree that shares nothing. In-place updates are allowed on it
  again.
- **Items are shared,** not copied: all versions point to the same items.
  If an item is or contains a pointer, a slice or a map, never change it in
  place; store a new item instead.
- **A Tree must not be copied by value:** the copy would share the nodes of
  the original. `go vet` reports such copies: a zero-length `sync.Mutex` in
  the struct triggers its copylocks check. In-place updates also panic at
  run time on a copy. At its first in-place update, a tree stores its own
  address. The run-time check compares with this address. So it does not
  catch a copy made before that update.
- **A Modify callback must not update the tree:** `Modify` finds the place
  in the tree, calls the callback, and then changes the tree at that place.
  After an update in between, the place would no longer be valid. An
  in-place `Modify` panics in this case.

---

Previous: [8. Building in Linear Time](Building-in-Linear-Time.md) ·
Next: [10. Testing a Treap](Testing-a-Treap.md)
