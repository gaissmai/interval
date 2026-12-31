> **Applies to `interval` v0.11.0 and later.**

# How `interval` works

The Go package **`interval`** is for sets of intervals. You store many
ranges. For a given range or address you can then find the most specific
range that covers it, all ranges that cover it, all ranges inside it, or
all ranges that overlap it. A single answer takes a few hundred
nanoseconds, even for a million ranges.

I need it next to my prefix table [BART](https://github.com/gaissmai/bart)
for IP address management and access control lists. BART answers the
classic question of routing, the longest prefix match, for CIDR prefixes.
But IPAM and ACLs are full of ranges that are not prefixes, like
`10.0.0.3-10.0.0.17`, and ranges can overlap in part, which prefixes never
do. For those I wrote `interval`. Its data structure is an augmented treap,
a randomized balanced search tree. It works for any interval type, not only
IP ranges: ports, time spans, version ranges.

The `interval` package is much simpler than BART. All the building blocks
are known from the textbooks. This guide shows how they fit together, and
why each piece is there. It is written for:

- **Network engineers** who know ranges and ACLs, but not the data
  structures behind them. No prior knowledge of balanced trees is assumed,
  every idea comes with a picture.
- **Go developers** who want to know how the package works inside, or who
  want to port it. Nothing in the data structure is tied to Go.
- **Myself,** when I come back to the code in a year and have forgotten why
  it is the way it is.

The chapters build on each other, but each one starts with a short
summary, so you can jump in anywhere.

## Contents

**[How `interval` works](index.md)**

**Part I: The data structure**

1. [Ranges, Not Prefixes](Ranges-Not-Prefixes.md): the problem, and why a
   prefix table doesn't solve it
2. [Sorting Intervals](Sorting-Intervals.md): one order for all questions,
   and what "most specific" means for overlapping ranges
3. [Search Trees and Their Worst
   Case](Search-Trees-and-Their-Worst-Case.md): why a plain search tree
   fails on sorted input, and the classic fixes
4. [Treaps](Treaps.md): a search tree and a heap in one, balanced by chance
5. [Augmentation](Augmentation.md): one extra field per node that lets the
   queries skip whole subtrees
6. [Split and Join](Split-and-Join.md): the two operations everything else
   is built on, step by step
7. [Queries, Step by Step](Queries-Step-by-Step.md): the lookups and the
   iterators, and what they skip

**Part II: Beyond the data structure**

8. [Building in Linear Time](Building-in-Linear-Time.md): a treap from
   sorted input without a single search
9. [Persistence and Transactions](Persistence-and-Transactions.md):
   lock-free readers, copy-on-write updates, many updates at once
10. [Testing a Treap](Testing-a-Treap.md): how to know that it is correct
11. [Using `interval`](Using-interval.md): ACLs and IPAM with
    [`iprange`](https://github.com/gaissmai/iprange), which method answers
    which question, the rules

## `interval` in numbers

Random IP ranges, 75% IPv4 and 25% IPv6, 70% prefixes and 30% arbitrary
ranges; the items are pointers. Median of six runs, Go 1.27 on an AMD EPYC
9275F, nanoseconds per operation:

| | 1k ranges | 10k | 100k | 1M | allocations |
|---|---:|---:|---:|---:|---:|
| `Lookup`, most specific | 75 | 121 | 213 | 535 | 0 |
| `LookupOuter`, least specific | 73 | 106 | 163 | 266 | 0 |
| `Overlaps` | 63 | 86 | 120 | 194 | 0 |
| `Get`, exact match | 39 | 89 | 167 | 494 | 0 |
| `Insert`, replacing an item | 165 | 234 | 366 | 712 | 1 |
| `Delete` + `Insert` | 298 | 488 | 679 | 1393 | 1 |
| `InsertPersist`, a new version | 847 | 1154 | 1705 | 2171 | 15–29 |
| `New`, per range | 132 | 212 | 262 | 302 | 1 per range |

A range takes one node of 80 bytes, plus whatever the item points to. A
treap of a million ranges is about 26 levels deep on average, also for
sorted input. The deepest node was on level 50 in the run that I measured.
Chapter 4 explains why.

## Credits

The `interval` package builds on the work of:

* Cecilia R. Aragon and Raimund Seidel, who invented the treap,
  *Randomized Search Trees*, FOCS 1989; Cecilia Aragon keeps
  [a page of links about treaps](http://faculty.washington.edu/aragon/treaps.html)
* Guy E. Blelloch and Margaret Reid-Miller, *Fast Set Operations Using
  Treaps*, SPAA 1998, for split, join and union
* Jean Vuillemin, *A Unifying Look at Data Structures*, CACM 1980, for the
  Cartesian tree and its construction in linear time
* Thomas H. Cormen, Charles E. Leiserson, Ronald L. Rivest and Clifford
  Stein, *Introduction to Algorithms*, for the interval tree as an
  augmented search tree
* James F. Allen, *Maintaining Knowledge about Temporal Intervals*, CACM
  1983, for the names of the relations "before" and "after"
* Pavel Mavrin, for his extraordinarily good video lectures on algorithms
  and data structures, which got me into treaps, e.g.
  [Treaps, implicit keys](https://youtu.be/svAHk-FAQgM)

Claude, the AI assistant by [Anthropic](https://www.anthropic.com), helped
me with the wording of this guide, since I am not a native English speaker.
The diagrams were drawn by Claude, in close consultation with me and
corrected by me. The pictures of the algorithms are generated from the
code, see [The pictures of this guide](Testing-a-Treap.md#the-pictures-of-this-guide).
