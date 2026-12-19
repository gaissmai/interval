# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).
Versions before v0.11.0 are documented only in the git history.

## [Unreleased]

## [v0.11.0] - 2026-12-19

v0.11 is a redesign of the package for its main use case, IP ranges.
The API is not compatible with v0.10, see the migration table in the
README. Requires Go 1.27 (generic methods).

### Added

- `Interval`, the item contract: `Bounds() (dom uint8, lo, hi Uint128)`.
  `Uint128` is an alias of an unnamed struct, so a type can implement
  `Interval` without importing this package. Domains keep unrelated
  intervals apart, e.g. IPv4 and IPv6.
- Generic query methods: queries take any `Interval`, not only the item
  type. The single-result queries allocate nothing.
- Iterators: `Supersets`, `Subsets`, `Overlapping`, `Before`, `After`,
  `All` and `Backward` return `iter.Seq[T]`.
- Persistent updates `InsertPersist`, `DeletePersist`, `ModifyPersist`
  and `UnionPersist`, for lock-free readers with a single writer.
- `Txn`, transactions: many updates into one new tree, each node copied
  only once.
- `Modify` and `ModifyPersist` with `Op` (`OpKeep`, `OpStore`,
  `OpDelete`): read and change in one search.
- `New` and `FromSeq`: sort, then build the treaps in linear time.
- `Size`, `Equal`, `Clone` using a `Clone() T` method of the items.
- The zero value of `Tree` is ready to use.

### Changed

- `NewTree(cmp, items...)` → `New(items...)`, items implement
  `Interval`.
- `Insert` and `InsertPersist` take one item.
- Renamed: `Find` → `Get`, `CoverLCP`/`CoverSCP` → `Lookup`/
  `LookupOuter`, `Covers`/`CoveredBy` → `Supersets`/`Subsets`,
  `Intersects`/`Intersections` → `Overlaps`/`Overlapping`,
  `Precedes`/`PrecededBy` → `Before`/`After`, `*Immutable` →
  `*Persist`.
- `Union` and `UnionPersist` have no `overwrite` flag, the items of the
  argument win.
- `Delete` returns nothing, `DeletePersist` returns the receiver if the
  interval is missing.
- `Fprint` and `String` show the hierarchy per domain, each with a
  header and the count of its intervals.
- All methods have pointer receivers.
- `Insert` and `New` panic on invalid bounds, lo > hi.
- The heap priorities are a keyed hash (`hash/maphash`) of the bounds:
  within a process the shape of a tree depends only on its content.

### Removed

- `NewTreeConcurrent`, replaced by `New`.
- `Visit`, `Min` and `Max`, use `All` and `Backward`.
- `Statistics` and `FprintBST`.

### Fixed

- `Union` corrupted its argument; it no longer changes it, as long as
  the two trees share no nodes.
- `NewTreeConcurrent` kept the first of equal items, `NewTree` the last;
  now the last one wins everywhere.
- `Intersects` gave wrong results with a compare function that returned
  values other than -1, 0 and +1.

[Unreleased]: https://github.com/gaissmai/interval/compare/v0.11.0...HEAD
[v0.11.0]: https://github.com/gaissmai/interval/compare/v0.10.0...v0.11.0
