# 9. Persistence and Transactions

> **In short:** a persistent update leaves the tree unchanged and returns
> a new one. It copies only the nodes on the path of the change, O(log n),
> and shares everything else with the old version. Readers load the
> current version from an atomic pointer and never wait for a lock; a
> single writer publishes each new version. The algorithms are the same
> for in place and persistent updates, only a small `writer` decides
> whether a node is changed or copied first. A transaction batches many
> updates: once it has copied a node, it goes on with its copy.

## Readers and a writer

An ACL is read all the time: every packet, every request asks whether an
address is allowed. And now and then it changes: a rule is added, a list
is reloaded. With a lock, every lookup pays for the rare update, and a
long reload blocks all readers.

The answer, the same as in BART, is **copy-on-write**: never change a
tree that readers may be using. Build a new version next to it, and switch
the readers over in one atomic step. Readers that still hold the old
version finish their lookup on it, undisturbed.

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
are the very same nodes in both versions. The old version is not changed
at all. As long as someone holds it, it stays valid, and the garbage
collector frees its nodes when nobody does.

An `InsertPersist` costs 15 to 29 allocations, mostly one per copied node,
and
0.8 to 2.2 µs for one thousand to one million ranges, see
[the numbers](index.md#interval-in-numbers).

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
   algorithms are recursive and return the new root of their subtree, the
   parent stores it in its child field on the way back. The parent is
   writable by then, see rule 1.
3. A new node is **adopted** when it becomes part of the treap, a node that
   leaves it is **released**. Only a transaction keeps track of this.

In the step pictures of [split and join](Split-and-Join.md), `writable`
returns the node itself. Persistent, every node in the pictures that
changes would be a copy, and the input treaps would stay as they were.

## Transactions

A persistent update copies the whole path of the change, even if the
previous update has just copied the same nodes and nobody will ever see
that intermediate version. A burst of updates, like the reload of an ACL,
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

`Commit` returns the new tree and ends the transaction; any further use
of it panics, because its nodes now belong to a published tree. The tree
the transaction started from is never changed, readers keep using it until
the new one is published.

How much a transaction saves depends on how much the paths of its updates
overlap. One thousand inserts into a tree of the given size, as one
thousand persistent updates or as one transaction, in microseconds per
batch:

| | 1k | 10k | 100k | 1M |
|---|---:|---:|---:|---:|
| 1000 × `InsertPersist` | 881 | 1121 | 1548 | 1988 |
| one `Txn`, 1000 × `Insert` | 470 | 871 | 1529 | 2127 |
| allocations, persistent / `Txn` | 15648 / 1922 | 19148 / 4967 | 24947 / 9176 | 28067 / 13654 |

In a small tree, the thousand paths overlap a lot, and the transaction is
twice as fast. In a large tree, random updates rarely share more than the
top levels: the transaction still saves half of the allocations or more,
but no time, because every copy also costs an entry in the set of owned nodes.

## Union and sharing

`UnionPersist` merges two trees without changing either. The new tree
shares the unchanged nodes of both of them: union copies only the nodes it
changes.

`Union` in place changes `t`, and must not change `o`. So it copies all
nodes of `o` first, O(size(o)), and then merges in place. Sharing that
existed before is not undone: if `o` came from a persistent update of `t`,
the two share nodes, and an in place `Union` on `t` would change `o` too.
For trees that share nodes, use `UnionPersist`.

## Comparing versions

Versions share most of their nodes, and that makes comparing them cheap.
`Equal` walks two trees in parallel, which works because equal sets of
intervals have [the same shape](Treaps.md#exactly-one-shape). A subtree
that both versions share is the same pointer on both sides: equal, without
looking inside. So comparing two versions costs only the parts where they
differ.

## The rules

Persistence is safe only if nothing changes a node that a published
version can see. The package enforces what it can, and documents the rest:

- **Don't mix** persistent and in place updates on versions that share
  nodes: an in place update would change the other versions too. The same
  holds for a transaction: don't update the tree it started from in place,
  neither while it is open nor while the committed tree is in use. `Clone`
  returns a tree that shares nothing, in place updates are allowed on it
  again.
- **Items are shared,** not copied: all versions point to the same items.
  If an item is or contains a pointer, a slice or a map, never change it in
  place; store a new item instead.
- **A Tree must not be copied by value:** the copy would share the nodes
  of the original. `go vet` reports such copies, a zero-length
  `sync.Mutex` in the struct triggers its copylocks check, and the in place
  updates panic at run time on a copy. The run time check knows a tree by
  the address stored at its first in place update, so a copy made before
  that is not caught.
- **A Modify callback must not update the tree:** `Modify` changes the
  tree at the place it found before calling back, an update in between
  would make that place stale. In place this panics.

---

Previous: [8. Building in Linear Time](Building-in-Linear-Time.md) ·
Next: [10. Testing a Treap](Testing-a-Treap.md)
