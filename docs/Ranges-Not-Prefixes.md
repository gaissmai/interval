# 1. Ranges, Not Prefixes

> **In short:** IP address management and access control lists are full of
> address ranges that are not CIDR prefixes. Prefixes nest, ranges can also
> overlap in part. A prefix table like BART can't answer the questions
> about ranges well: a range falls apart into many prefixes, and a lookup
> returns a piece of a range instead of the range. The `interval` package
> keeps the ranges as they are. This chapter lists the questions it has to
> answer.

## Where ranges come from

In IP address management and in firewall ACLs, the address data comes in
two shapes. Routing and most allocations use **CIDR prefixes**,
`10.1.0.0/16`, and for them I use BART. But a lot of it is **ranges** with
arbitrary bounds:

- a DHCP pool from `10.0.0.100` to `10.0.0.199`,
- a block reserved for printers, `10.0.0.150-10.0.0.250`,
- a firewall address object for the build servers, `10.0.0.3-10.0.0.17`,
- the address ranges of a customer, imported from a spreadsheet,
- IANA and RIR registries, which list many blocks as ranges.

The questions are the same as for prefixes. Which rule matches this
address? Which allocation does this address belong to? But they are asked
about ranges.

## Prefixes nest, ranges overlap

A prefix covers an aligned block of addresses whose size is a power of two.
Two prefixes are either disjoint, or one lies completely inside the other.
They never overlap in part. Ranges have no such rule:

![Prefixes nest, ranges overlap](images/ranges-vs-prefixes.svg)

The DHCP pool and the printer block share `10.0.0.150` to `10.0.0.199`, but
neither contains the other. That is what makes ranges harder than prefixes.
For prefixes, "the most specific match" is the longest matching prefix. For
ranges it has to be defined first, see the [next
chapter](Sorting-Intervals.md).

## Why not split ranges into prefixes?

Every range can be written as a set of prefixes, the minimal set of CIDR
blocks that covers it exactly. Then a prefix table could store ranges too.
But even a small range falls apart into several prefixes:

![A range split into six prefixes](images/range-as-prefixes.svg)

How many prefixes can a single range take? The worst case is a range that
misses one address at each end of the address space, like
`0.0.0.1-255.255.255.254`. In the lower half of the address space the
prefixes grow: `0.0.0.1/32`, `0.0.0.2/31`, `0.0.0.4/30`, up to
`64.0.0.0/2`. In the upper half they shrink again, from `128.0.0.0/2` down
to `255.255.255.254/32`. That is 31 prefixes in each half. In general, a
range of w-bit addresses takes at most 2w − 2 prefixes, so **62 for IPv4
and 254 for IPv6**.

And the prefixes are only the first problem:

- A lookup in the prefix table returns a **piece**, say `10.0.0.32/27`, not
  the range `10.0.0.6-10.0.0.99`. Every piece needs a pointer back to its
  range.
- With **overlapping ranges**, the pieces of different ranges nest or even
  coincide. The same prefix can belong to two ranges, so the table must
  keep lists. And the longest match among the pieces says nothing useful
  about the ranges.
- Some questions are about the ranges themselves. Which ranges lie inside
  this pool? Does this new range collide with an existing one? They become
  searches over many pieces.

So `interval` keeps every range as one entry, with its two bounds.

## The questions

For a query range `q`, which may also be a single address, these are the
relations of a stored range to `q`:

![Supersets, subsets, overlapping, before and after](images/questions.svg)

These are the questions that `interval` answers, and its methods for them:

| question | answer | method |
|---|---|---|
| which rule matches this address? | the most specific range that covers `q` | `Lookup` |
| which is the outermost block around it? | the least specific range that covers `q` | `LookupOuter` |
| all blocks around it | all ranges that cover `q`, the supersets | `Supersets` |
| what is allocated inside this pool? | all ranges inside `q`, the subsets | `Subsets` |
| does a new range collide with anything? | is there a range that overlaps `q` | `Overlaps` |
| with what exactly? | all ranges that overlap `q` | `Overlapping` |
| what lies below, what above? | all ranges that end before `q` starts, or start after it ends | `Before`, `After` |
| is this exact range there? | the range with the bounds of `q` | `Get` |

For prefixes, `Lookup` is exactly the longest prefix match: `interval` can
hold prefixes too, as ranges with aligned bounds.

## And for prefixes?

The `interval` package answers the longest prefix match too, with the same
results as BART. I tested this on the full tier1 routing table of the BART
tests, 1.34 million prefixes: `Lookup` agrees with BART for all 54,000
probe addresses. But for prefixes BART is the better choice by far. I
measured both with the probes and the method of the BART benchmarks. For
addresses that a prefix covers, BART answers `Lookup` and `Contains` about
5 to 20 times faster. For addresses that no prefix covers, it is 9 to 40
times faster. It also needs 2.5 to 4.5 times less memory. A trie for
prefixes touches only a few nodes per lookup. In an interval tree of a
million entries it is about 25, spread over memory.

So I use both: BART for the prefixes, `interval` for the ranges.

## Domains

IPv4 and IPv6 ranges never mix. `10.0.0.0/8` and `::ffff:10.0.0.0/104`
cover numerically related addresses, but they belong to different address
families. A lookup for one must never find the other. The `interval`
package keeps unrelated intervals apart in **domains**. Each item reports
its domain and its bounds:

```go
type Interval interface {
	Bounds() (dom uint8, lo, hi Uint128)
}
```

The IP range type of [`iprange`](https://github.com/gaissmai/iprange) puts
IPv4 in domain 0 and IPv6 in domain 1. The bounds are unsigned 128-bit
integers, enough for every IPv6 address. An IPv4 address uses the lower 32
bits. Every domain gets its own treap, the kind of tree that the next
chapters explain. From here on this guide talks about the intervals of one
domain.

Nothing in the data structure knows about IP addresses. Anything whose
bounds map to unsigned integers in the right order works: ports, time
spans, version ranges. So this guide says *range* for IP addresses and
*interval* in general. An *item* is what the tree stores; its interval is
the *key*.

## What is needed

A data structure that

- answers a question with a single result in logarithmic time, for millions
  of ranges, without allocations on the read path;
- takes inserts and deletes in logarithmic time;
- lets many readers query while a writer changes it, without locks.

A list of results costs more. The cost depends on its length and on how
much of the data the search can skip, see [chapter
7](Queries-Step-by-Step.md#the-iterators).

The first step is an order of the intervals that serves all these
questions. That is the subject of the next chapter.

---

Next: [2. Sorting Intervals](Sorting-Intervals.md)
