# 11. Using `interval`

> **In short:** items implement `Bounds`; with
> [`iprange`](https://github.com/gaissmai/iprange) an IP range does, and
> payload is added by embedding. Build a tree with `New`, ask with
> `Lookup` and the iterators, using `iprange.FromAddr` for an address.
> Readers that run while the tree changes load it from an atomic pointer,
> the writer publishes new versions with the persistent updates or a
> transaction. This chapter shows ACL and IPAM examples, which method
> answers which question, and the rules.

All examples on this page were run with `interval` v0.11.0 and `iprange`
v0.8.1; the output is real.

## Getting started

```sh
go get github.com/gaissmai/interval github.com/gaissmai/iprange
```

The `interval` package needs Go 1.27, for the generic methods of the queries.

An item is anything with a `Bounds` method. `iprange.IPRange` has one, so
a tree of plain ranges is simply `interval.Tree[iprange.IPRange]`. Payload
is added by embedding:

```go
type Rule struct {
	iprange.IPRange // provides Bounds
	Action          string
}

func (r *Rule) String() string { return r.IPRange.String() + " " + r.Action }

func rule(s, action string) *Rule { return &Rule{iprange.MustParse(s), action} }
```

Items are usually pointers, as here: a node is then 80 bytes, and the
rules can be shared with other data structures.

## An ACL

```go
acl := interval.New(
	rule("10.0.0.0/8", "allow"),
	rule("10.1.0.0/16", "deny"),
	rule("10.1.2.0-10.1.2.99", "allow"),
	rule("2001:db8::/32", "allow"),
)

for _, s := range []string{"10.1.2.3", "10.1.2.200", "10.9.9.9", "192.168.1.1", "2001:db8::1"} {
	ip := netip.MustParseAddr(s)
	if r, ok := acl.Lookup(iprange.FromAddr(ip)); ok {
		fmt.Printf("%-12s %s by %s\n", ip, r.Action, r.IPRange)
	} else {
		fmt.Printf("%-12s no rule\n", ip)
	}
}
```

```text
10.1.2.3     allow by 10.1.2.0-10.1.2.99
10.1.2.200   deny by 10.1.0.0/16
10.9.9.9     allow by 10.0.0.0/8
192.168.1.1  no rule
2001:db8::1  allow by 2001:db8::/32
```

The query is an `iprange.IPRange`, the items are `*Rule`: the queries
take any type with a `Bounds` method, see
[chapter 7](Queries-Step-by-Step.md#no-allocations). `FromAddr` turns an
address into a range of one address; it is cheap and allocates nothing.

The most specific rule wins here. If all matching rules are needed, for
example to evaluate them in a policy of your own, `Supersets` returns them
from the least to the most specific:

```go
for r := range acl.Supersets(iprange.FromAddr(netip.MustParseAddr("10.1.2.3"))) {
	fmt.Println(r)
}
```

```text
10.0.0.0/8 allow
10.1.0.0/16 deny
10.1.2.0-10.1.2.99 allow
```

`Fprint` shows the whole tree as the hierarchy of the intervals, per
domain:

```text
domain 0 (3 intervals)
└─ 10.0.0.0/8 allow
   └─ 10.1.0.0/16 deny
      └─ 10.1.2.0-10.1.2.99 allow

domain 1 (1 interval)
└─ 2001:db8::/32 allow
```

## IPAM

A tree of allocations, a pool, and the usual questions: what is allocated
in the pool, what is still free, and does a new allocation collide with
an existing one?

```go
allocs := interval.New(
	iprange.MustParse("10.0.0.0/24"),
	iprange.MustParse("10.0.1.0-10.0.1.99"),
	iprange.MustParse("10.0.3.0/24"),
	iprange.MustParse("10.0.8.0/22"),
)
pool := iprange.MustParse("10.0.0.0/22")

fmt.Println("in the pool:", slices.Collect(allocs.Subsets(pool)))

used := slices.Collect(allocs.Overlapping(pool))
fmt.Println("free:", pool.Remove(used))

want := iprange.MustParse("10.0.1.64/26")
fmt.Println(want, "collides:", allocs.Overlaps(want), slices.Collect(allocs.Overlapping(want)))
```

```text
in the pool: [10.0.0.0/24 10.0.1.0-10.0.1.99 10.0.3.0/24]
free: [10.0.1.100-10.0.2.255]
10.0.1.64/26 collides: true [10.0.1.0-10.0.1.99]
```

The `interval` package finds the ranges, `iprange` does the arithmetic on
them: `Remove` subtracts the allocations from the pool. For the free space
take `Overlapping`, not `Subsets`: an allocation that crosses the border of
the pool, or covers all of it, uses its addresses too.

## Which method answers which question

| question | method |
|---|---|
| the item with exactly these bounds | `Get` |
| the most specific item that covers q, the longest prefix match for prefixes | `Lookup` |
| the least specific item that covers q | `LookupOuter` |
| does any item overlap q? | `Overlaps` |
| all items that cover q, least specific first | `Supersets` |
| all items inside q | `Subsets` |
| all items that overlap q | `Overlapping` |
| all items that end before q starts, or start after it ends | `Before`, `After` |
| all items in sort order, or in reverse | `All`, `Backward` |
| the number of items | `Size` |
| the hierarchy, for people | `Fprint`, `String` |

The cost of each is in [chapter 7](Queries-Step-by-Step.md#the-iterators).
Note that `Subsets` and `Before` can be slow for deeply nested intervals,
see [chapter 5](Augmentation.md#what-maxhi-cant-do); for IP data they are
not.

## Updates while others read

If the tree is only built once and then read, there is nothing to do:
reads never change a tree, any number of goroutines may read it at once.

If it changes while others read, publish it through an atomic pointer,
and change it only with the persistent methods or a transaction, see
[chapter 9](Persistence-and-Transactions.md):

```go
var current atomic.Pointer[interval.Tree[*Rule]]
current.Store(acl)

// writer: one new version per update
current.Store(current.Load().InsertPersist(rule("192.168.0.0/16", "allow")))

// writer: many updates, one new version
tx := current.Load().Txn()
tx.Insert(rule("172.16.0.0/12", "deny"))
tx.Delete(iprange.MustParse("10.1.0.0/16"))
current.Store(tx.Commit())

// readers, any number, no locks
r, ok := current.Load().Lookup(iprange.FromAddr(ip))
```

For a complete reload, building a new tree with `New` and storing it is
the cheapest way: linear after the sort, see
[chapter 8](Building-in-Linear-Time.md).

`Modify` reads and changes an item in one step. A callback gets the old
item and returns the new one with an operation, `OpStore`, `OpDelete` or
`OpKeep`. Here it counts the hits per rule, in a second tree:

```go
type Hit struct {
	iprange.IPRange
	N int
}

hits := interval.New[*Hit]()
for _, ip := range addrs {
	r, ok := current.Load().Lookup(iprange.FromAddr(ip))
	if !ok {
		continue // no rule covers ip, r is nil
	}
	hits.Modify(r.IPRange, func(old *Hit, found bool) (*Hit, interval.Op) {
		if !found {
			return &Hit{r.IPRange, 1}, interval.OpStore
		}
		return &Hit{r.IPRange, old.N + 1}, interval.OpStore
	})
}
```

The callback returns a new `Hit` instead of incrementing `old.N`: the old
item may still be visible in other versions.

## The rules

- **Bounds must be consistent.** An item must always return the same
  domain and bounds; the tree reads them once, at insert. `lo <= hi`:
  `Insert` and `New` panic on invalid bounds, a query with invalid bounds
  finds nothing. The zero `iprange.IPRange` has invalid bounds on purpose.
- **Items with equal bounds are the same item.** An insert with the bounds
  of a stored item replaces it; `New` keeps the last of several.
- **Don't change stored items.** If an item is or contains a pointer, a
  slice or a map, store a new item instead of changing the old one: other
  versions may share it.
- **Don't copy a Tree by value.** Use pointers. `go vet` reports copies,
  and the in place updates panic on a copy, but only if it was made after
  the first in place update of the original. An update of an earlier copy
  changes the original too, without a panic.
- **Don't mix** in place updates with persistent ones or a transaction, as
  long as they share nodes. A transaction shares nodes with the tree it
  started from, while it is open and after `Commit`. `Clone` makes a tree
  that shares nothing.
- **Don't update the tree from a Modify callback.** It panics in place; for
  `ModifyPersist` it is not checked.
- **One goroutine per transaction**, and nothing after `Commit`.

## What to expect

From the [numbers on the home page](index.md#interval-in-numbers), for a
million ranges: a lookup in about half a microsecond without allocations,
a persistent insert in about two microseconds, `New` in 0.3 µs per range.
A range costs one node of 80 bytes with a pointer item, 120 bytes with an
`iprange.IPRange` stored by value, plus the item itself.

If all your ranges are prefixes, use BART instead: it is much faster and
smaller for them, see [chapter 1](Ranges-Not-Prefixes.md#and-for-prefixes).

---

Previous: [10. Testing a Treap](Testing-a-Treap.md) ·
Back to [How `interval` works](index.md)
