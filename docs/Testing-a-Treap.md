# 10. Testing a Treap

> **In short:** a treap can be wrong in ways that the results don't show
> immediately: a wrong `maxHi` only matters for the one query it misleads.
> So the tests check twice. A model, a plain sorted slice, gives the
> expected answer to every query; an invariant check walks every treap and
> checks both orders, the priorities and the augmentation. Random tests and
> a fuzzer drive both through long sequences of updates, persistent
> versions and transactions. Equal priorities, too rare for random tests,
> have tests of their own.

## The model

The reference is as simple as possible: the intervals in a sorted slice.
Every update is a binary search and a slice operation, every query a scan
over all intervals with the definition of the query as filter:

- `Lookup` is the last interval in the slice that covers the query;
- `Supersets` all intervals that cover it, in slice order;
- `Overlapping` all intervals with `lo <= q.hi` and `hi >= q.lo`;

and so on. The model is slow, O(n) per operation. But it is easy to see
that it is correct, and that is its job. The tree must give the same
answers, in the same order.

## The invariants

The model compares results. The invariant check looks inside: after every
update it walks every treap and checks, for every node,

- the **search tree order**: an in-order walk is strictly increasing in the
  sort order;
- the **heap order**: every child is below its parent by `above`, the
  priority with the tie-break;
- the **canonical priority**: the stored priority is the hash of the
  bounds, so the shape is the only possible one for these intervals;
- the **cached bounds**: they equal the `Bounds` of the item;
- the **augmentation**: `maxHi` and `count` equal what the subtree really
  holds.

If no query of the test enters a subtree, the model doesn't notice a wrong
`maxHi` in it. This walk does.

## Random tests

`TestModel` runs 40 random sequences of 400 steps each. The steps are
inserts, deletes, replacements, `Modify` with all three operations, unions
and transactions, in place and persistent. Now and then the whole tree is
rebuilt with `New`. This must give an equal tree. After every step the tree
is checked against the model and the invariants, and queried. The
generators vary the width of the intervals and the number of domains:
narrow intervals that nest and collide all the time, wide ones, one domain
or two.

Every persistent update keeps the old version, together with a copy of the
model at that time. At the end, **all** kept versions are compared with
their models again. If a persistent update changed an older version by
mistake, it shows here, long after it happened. Transactions run a few
random updates and are checked after each one. They must leave the tree
they started from unchanged. The test also checks that every node a
transaction owns is really part of its treaps.

## Fuzzing

Random tests explore what their generator can produce. A fuzzer explores
what the code does: it mutates its inputs and keeps those that reach new
code. But it only knows byte slices, so `interval` reads every byte slice as
a small **program**: insert this interval, delete that one, make a
persistent version, run a transaction, ask these queries. Two rules make
this work well:

- **Every byte slice is valid.** Values are taken modulo the number of
  choices. Nothing is rejected, so no fuzzing time is lost on invalid
  inputs.
- **A program can end anywhere.** If the data ends inside an instruction,
  the program ends there, and what was decoded so far is checked as usual.

A mutation of one byte then mostly changes one instruction, and the
coverage feedback of the fuzzer can steer towards new cases. A fuzz target
that only took the seed of a random generator could not be steered: one
flipped bit would give a completely different sequence.

Random 128-bit bounds would almost never touch, nest or share a bound. So
in **pool mode** every bound is one byte that picks one of a few values:

- small numbers, where intervals nest and meet all the time;
- the extremes 0 and 2¹²⁸−1, and the carry from the low to the high 64-bit
  word;
- values that differ only in the top bits of a word.

A header byte selects the pool, or raw mode with full bounds.

There are two fuzz targets, one for sequences of updates and one for
queries on a fixed tree. `go test` runs their seed corpora and the
regressions in `testdata/fuzz` on every run. A test checks that the seeds
reach every instruction, so the corpus can't lose coverage without notice.

## Equal priorities

The tie-break of [chapter 4](Treaps.md#equal-priorities) runs only when two
intervals have the same 32-bit priority. In a test with a few hundred
intervals that hardly ever happens. A bug there would show only by chance,
when the random seed produces a tie.

The tie tests make ties happen. The algorithms compute a priority only in
one place, when a new node is made. So the tests make the nodes themselves.
Their priority functions have only a few values: all equal, `lo` modulo 4,
the sum of the bounds modulo 3. Then they call the treap algorithms
directly, in all three writer modes, and check the result against the model
and the invariants, with the tie-break of `above` instead of the hash.
These runs are deterministic. They don't depend on a seed.

## Looking inside: dump

For debugging there is an unexported `dump`. It prints the treaps node by
node, with priorities and augmentation. This is the example treap of the
guide, with its small priorities. The bounds are in hex, `0x16` is 22:

<!-- BEGIN generated: dump output -->
```text
domain 0  size 9  depth max 4  avg 2.89
[0x16, 0x28]  prio 0x0000005a  maxHi 0x5f  count 9
├─L [0x0, 0x1e]  prio 0x00000050  maxHi 0x1e  count 3
│  └─R [0x5, 0x14]  prio 0x0000003c  maxHi 0x14  count 2
│     └─R [0xa, 0xf]  prio 0x00000023  maxHi 0xf  count 1
└─R [0x46, 0x5a]  prio 0x00000046  maxHi 0x5f  count 5
   ├─L [0x2d, 0x5f]  prio 0x00000032  maxHi 0x5f  count 3
   │  ├─L [0x19, 0x1e]  prio 0x0000001e  maxHi 0x1e  count 1
   │  └─R [0x32, 0x37]  prio 0x00000014  maxHi 0x37  count 1
   └─R [0x48, 0x4b]  prio 0x00000028  maxHi 0x4b  count 1
```
<!-- END generated: dump output -->

The header has the statistics of the domain: the size, and the maximum and
average depth, where the root counts as 1. With real hash priorities the
shape differs from run to run, see [chapter
4](Treaps.md#priorities-from-a-hash). That is one reason why `dump` is not
exported. The exported `Fprint` shows the hierarchy of the intervals
instead, which does not depend on the priorities.

## The pictures of this guide

The pictures of the algorithms in this guide are tested too. They are not
drawn by hand: `guide_test.go` in the `interval` repository runs copies of
`split`, `join`, `lookup` and `build` that take a snapshot at every step.
Each test checks that its copy gives the same result as the real function:
exactly the same treaps, for `lookup` the same node. The example treap is
checked to have the same shape for inserts in sort order, in reverse order
and for `build`. These checks run with every `go test`.

The tests compare results, not the steps in between. If a function takes
another way to the same result, they don't notice it. Then I have to change
the copy by hand.

The code in the pages is read from the Go files. After a change, one
command in the top directory of the repository regenerates the pictures and
the generated parts of the pages. `git diff` then shows what was out of
date:

```sh
go generate
git diff docs
```

How it works is described in
[docs/tools](https://github.com/gaissmai/interval/tree/main/docs/tools).

---

Previous: [9. Persistence and Transactions](Persistence-and-Transactions.md) ·
Next: [11. Using `interval`](Using-interval.md)
