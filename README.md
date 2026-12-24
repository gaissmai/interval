# package interval

[![Go Reference](https://pkg.go.dev/badge/github.com/gaissmai/interval.svg)](https://pkg.go.dev/github.com/gaissmai/interval#section-documentation)
![GitHub release (latest SemVer)](https://img.shields.io/github/v/release/gaissmai/interval)
[![CodeRabbit Pull Request Reviews](https://img.shields.io/coderabbit/prs/github/gaissmai/interval)](https://coderabbit.ai)
[![Greptile](https://img.shields.io/badge/reviewed%20by-Greptile-2f855a)](https://www.greptile.com)
[![CI](https://github.com/gaissmai/interval/actions/workflows/go.yml/badge.svg)](https://github.com/gaissmai/interval/actions/workflows/go.yml)
[![Coverage Status](https://coveralls.io/repos/github/gaissmai/interval/badge.svg)](https://coveralls.io/github/gaissmai/interval)
[![Stand With Ukraine](https://raw.githubusercontent.com/vshymanskyy/StandWithUkraine/main/badges/StandWithUkraine.svg)](https://stand-with-ukraine.pp.ua)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](https://opensource.org/licenses/MIT)

## Overview

`package interval` is a set of one-dimensional intervals with fast lookups:
the most specific covering interval, all covering or covered intervals,
overlaps, and more.

It is designed for IP ranges, e.g. in access control lists or IP address management,
where arbitrary ranges like `10.0.0.3-10.0.0.17` occur and a prefix table doesn't fit.

For IP prefixes alone, use [github.com/gaissmai/bart](https://github.com/gaissmai/bart).

If you only need to know whether an address is in a fixed set of ranges, with no payload
and no updates, use [github.com/oschwald/netipz](https://github.com/oschwald/netipz): it
merges the ranges into a sorted array of boundaries with a jump table, a lookup there
reads two or three cache lines, where a tree follows a pointer per level.

`interval` works for any interval type whose bounds map monotonically to unsigned 128-bit integers:
time spans, port ranges, version ranges.

How `interval` works, from treaps to persistent updates, is explained step by
step in the [interval wiki](https://github.com/gaissmai/interval/wiki).

- in place and persistent (immutable) updates, lock-free readers with a
  single writer
- transactions: many updates at once, each node copied only once
- generic query methods; the lookups allocate nothing, the iterators a
  few small objects per call
- iterators for all set queries
- the zero value is ready to use
- the API follows [github.com/gaissmai/bart](https://github.com/gaissmai/bart)

Requires Go 1.27 (generic methods).

## Usage

Items implement one method:

```go
type Interval interface {
	Bounds() (dom uint8, lo, hi Uint128)
}
```

The bounds are inclusive. The domain keeps unrelated intervals apart, e.g.
IPv4 in domain 0 and IPv6 in domain 1. `Uint128` is an alias of the unnamed
type `struct{ Hi, Lo uint64 }`, so a type can implement `Interval` without
importing this package. The `IPRange` type of
[iprange](https://github.com/gaissmai/iprange) does so.

Payload is added by embedding:

```go
type Rule struct {
	iprange.IPRange // provides Bounds
	Action string
}

var acl interval.Tree[*Rule]
acl.Insert(&Rule{r, "deny"})

// queries take any Interval, not only the item type
rule, ok := acl.Lookup(iprange.FromAddr(ip))

for rule := range acl.Supersets(r) {
	fmt.Println(rule)
}
```

Lock-free readers with a single writer:

```go
var current atomic.Pointer[interval.Tree[*Rule]]
current.Store(new(interval.Tree[*Rule]))

// writer, one goroutine
current.Store(current.Load().InsertPersist(rule))

// readers, any number of goroutines, no locks
rule, ok := current.Load().Lookup(q)
```

Many updates at once, e.g. the reload of an access list, in one
transaction: each node is copied only once, and the readers see either
the old or the new tree.

```go
tx := current.Load().Txn()
for _, rule := range changed {
	tx.Insert(rule)
}
current.Store(tx.Commit())
```

## API

```go
import "github.com/gaissmai/interval"

type Uint128 = struct{ Hi, Lo uint64 }
type Interval interface{ Bounds() (dom uint8, lo, hi Uint128) }
type Op int // OpKeep, OpStore, OpDelete

type Tree[T Interval] struct{ ... }

func New[T Interval](items ...T) *Tree[T]
func FromSeq[T Interval](seq iter.Seq[T]) *Tree[T]

func (t *Tree[T]) Insert(item T)
func (t *Tree[T]) Delete[Q Interval](q Q)
func (t *Tree[T]) Modify[Q Interval](q Q, cb func(old T, found bool) (T, Op)) (item T, exists bool)
func (t *Tree[T]) Union(o *Tree[T])

func (t *Tree[T]) InsertPersist(item T) *Tree[T]
func (t *Tree[T]) DeletePersist[Q Interval](q Q) *Tree[T]
func (t *Tree[T]) ModifyPersist[Q Interval](q Q, cb func(old T, found bool) (T, Op)) (pt *Tree[T], item T, exists bool)
func (t *Tree[T]) UnionPersist(o *Tree[T]) *Tree[T]

func (t *Tree[T]) Txn() *Txn[T]
func (tx *Txn[T]) Insert(item T)
func (tx *Txn[T]) Delete[Q Interval](q Q)
func (tx *Txn[T]) Modify[Q Interval](q Q, cb func(old T, found bool) (T, Op)) (item T, exists bool)
func (tx *Txn[T]) Union(o *Tree[T])
func (tx *Txn[T]) Get[Q Interval](q Q) (item T, ok bool)
func (tx *Txn[T]) Lookup[Q Interval](q Q) (item T, ok bool)
func (tx *Txn[T]) Size() int
func (tx *Txn[T]) Commit() *Tree[T]

func (t *Tree[T]) Get[Q Interval](q Q) (item T, ok bool)
func (t *Tree[T]) Lookup[Q Interval](q Q) (item T, ok bool)
func (t *Tree[T]) LookupOuter[Q Interval](q Q) (item T, ok bool)
func (t *Tree[T]) Overlaps[Q Interval](q Q) bool

func (t *Tree[T]) Supersets[Q Interval](q Q) iter.Seq[T]
func (t *Tree[T]) Subsets[Q Interval](q Q) iter.Seq[T]
func (t *Tree[T]) Overlapping[Q Interval](q Q) iter.Seq[T]
func (t *Tree[T]) Before[Q Interval](q Q) iter.Seq[T]
func (t *Tree[T]) After[Q Interval](q Q) iter.Seq[T]

func (t *Tree[T]) All() iter.Seq[T]
func (t *Tree[T]) Backward() iter.Seq[T]
func (t *Tree[T]) Size() int
func (t *Tree[T]) Clone() *Tree[T]
func (t *Tree[T]) Equal(o *Tree[T]) bool
func (t *Tree[T]) Fprint(w io.Writer) error
func (t *Tree[T]) String() string
```

`Lookup` returns the last covering interval in sort order (lo ascending, hi
descending). For nested intervals like IP prefixes this is the smallest
covering interval, the longest prefix match. For overlapping intervals it is
not necessarily the shortest one, see the documentation.

## Migration from v0.10

v0.11 is a redesign, the API is not compatible. All changes are listed
in the [CHANGELOG](CHANGELOG.md).

| v0.10 | v0.11 |
|---|---|
| `NewTree(cmp, items...)` with a four-value `cmp` | `New(items...)`, items implement `Interval`; the zero value is ready to use |
| `NewTreeConcurrent(jobs, cmp, items...)` | `New(items...)`, sorts in O(n log n), then builds the treap in O(n) |
| `Insert(items ...T)` | `Insert(item T)`, one item; `New` or a `Txn` for many |
| `InsertImmutable(items ...T)` | `InsertPersist(item T)`, one item; a `Txn` for many |
| `Delete(item) bool` | `Delete(q)`, or `Modify` to get the old item |
| `DeleteImmutable(item) (*Tree, bool)` | `DeletePersist(q) *Tree`, returns the receiver if q is missing |
| `Union(other, overwrite)` | `Union(o)`, the items of o always win; o is not changed, see below |
| `UnionImmutable(other, overwrite)` | `UnionPersist(o)`, the items of o always win |
| `Find` | `Get` |
| `CoverLCP` / `CoverSCP` | `Lookup` / `LookupOuter` |
| `Covers` / `CoveredBy` (slices) | `Supersets` / `Subsets` (iterators) |
| `Intersects` / `Intersections` | `Overlaps` / `Overlapping` |
| `Precedes` / `PrecededBy` | `Before` / `After` |
| `Visit(start, stop, fn)` | no range variant: `All` or `Backward` with `break`, or `Subsets`, `Before`, `After` for ranges by bounds |
| `Min` / `Max` | the first item of `All` / `Backward` |
| `Clone` | `Clone`, uses a method `Clone() T` of the items if T has one |
| `Fprint`, `String` | `Fprint`, `String`, new format: a header per domain with the count, no ▼ line |
| `Statistics`, `FprintBST` | removed |
| query methods with value receiver `Tree[T]` | all methods with pointer receiver `*Tree[T]` |
| – | `Interval`, `Uint128`, `Op`; `Modify`, `ModifyPersist`, `Txn`, `Size`, `Equal`, `FromSeq` |

Behavior changes:

- `Union` no longer changes its argument, as long as the argument shares
  no nodes with the receiver.
- For equal intervals the last item wins everywhere, also in `New`.
- `Insert` and `New` panic on invalid bounds, lo > hi.
- Within a process, the shape of a tree depends only on its content, not
  on the order of the updates. Across processes the same intervals may
  give other shapes: the hash seed is random per process.

## Implementation

The intervals of a domain are kept in a treap, a randomized balanced binary
search tree, sorted by lo ascending and hi descending and augmented with the
largest hi of each subtree. The priorities are hashes of the bounds with a
random seed per process, so within a process the shape depends only on the
content. A node is 72 bytes plus the item, on a 64-bit architecture and
subject to alignment; with a pointer as item it is 80 bytes.

The wiki explains each part, with pictures generated from the code:
[Treaps](https://github.com/gaissmai/interval/wiki/Treaps),
[Split and Join](https://github.com/gaissmai/interval/wiki/Split-and-Join),
[Augmentation](https://github.com/gaissmai/interval/wiki/Augmentation),
[Queries, Step by Step](https://github.com/gaissmai/interval/wiki/Queries-Step-by-Step)
and [Persistence and Transactions](https://github.com/gaissmai/interval/wiki/Persistence-and-Transactions).

To familiarize yourself with treaps, see the extraordinarily good lectures
from Pavel Mavrin about algorithms and data structures, e.g.
"[Treaps, implicit keys]", or follow [some links about treaps] from one of
the inventors. Especially useful is the paper
"[Fast Set Operations Using Treaps]" by Guy E. Blelloch and Margaret
Reid-Miller.

[Treaps, implicit keys]: https://youtu.be/svAHk-FAQgM
[some links about treaps]: http://faculty.washington.edu/aragon/treaps.html
[Fast Set Operations Using Treaps]: https://www.cs.cmu.edu/~scandal/papers/treaps-spaa98.pdf

## Benchmarks

Random IP ranges, 75% IPv4 and 25% IPv6, 70% prefixes and 30% arbitrary
ranges. Lookup, LookupOuter, Overlaps and Supersets query single
addresses, half of them inside a stored range; Get queries the stored
ranges themselves, so every Get is an exact hit. Insert replaces stored
ranges, the shape stays; Delete + Insert removes and inserts again, a
real structural insert; InsertPersist inserts new ranges. Items are
pointers. Median ns/op of six runs, Go 1.27 on an AMD EPYC 9275F:

| | 1k | 10k | 100k | 1M | allocs/op |
|---|---:|---:|---:|---:|---:|
| Get, exact hit | 39 | 89 | 167 | 494 | 0 |
| Lookup | 75 | 121 | 213 | 535 | 0 |
| LookupOuter | 73 | 106 | 163 | 266 | 0 |
| Overlaps | 63 | 86 | 120 | 194 | 0 |
| Supersets, all | 147 | 219 | 616 | 3850 | 3 |
| Insert, replace | 165 | 234 | 366 | 712 | 1 |
| Delete + Insert | 298 | 488 | 679 | 1393 | 1 |
| InsertPersist | 847 | 1154 | 1705 | 2171 | 15–29 |
| New, per item | 132 | 212 | 262 | 302 | 1 per item |

1000 inserts into a tree of the given size, as 1000 persistent updates or
as one transaction, µs per batch:

| | 1k | 10k | 100k | 1M |
|---|---:|---:|---:|---:|
| 1000× InsertPersist | 881 | 1121 | 1548 | 1988 |
| one Txn, 1000× Insert | 470 | 871 | 1529 | 2127 |
| allocs, persistent / Txn | 15648 / 1922 | 19148 / 4967 | 24947 / 9176 | 28067 / 13654 |

A transaction pays off most when the updates are close together and share
their paths; for random updates in a large tree it saves allocations, not
time.

Run `go test -bench .` for your machine.
