// Package interval provides a set of one-dimensional intervals with fast
// lookups: the most specific covering interval, all covering or covered
// intervals, overlaps, and more.
//
// It is designed for IP ranges, e.g. in access control lists or IP address
// management, where arbitrary ranges like 10.0.0.3-10.0.0.17 occur and a
// prefix table doesn't fit. It works for any interval type whose bounds
// map monotonically to unsigned 128-bit integers: time spans, port ranges,
// version ranges.
//
// # Items
//
// The items of a [Tree] implement [Interval]:
//
//	type Interval interface {
//		Bounds() (dom uint8, lo, hi Uint128)
//	}
//
// The bounds are inclusive. The domain keeps unrelated intervals apart,
// e.g. IPv4 and IPv6 ranges: intervals of different domains are never
// compared, each domain has its own treap. [Uint128] is an alias of an
// unnamed struct type, so a type can implement Interval without importing
// this package; the IPRange type of github.com/gaissmai/iprange does so.
//
// Payload is added by embedding:
//
//	type Rule struct {
//		iprange.IPRange // provides Bounds
//		Action string
//	}
//
//	var acl interval.Tree[*Rule]
//
// # Queries
//
// The queries are generic methods: they take any type that implements
// Interval, not only the item type, e.g. an IPRange for a tree of *Rule.
//
//	rule, ok := acl.Lookup(iprange.FromAddr(ip))
//
// Single results: [Tree.Get] (exact match), [Tree.Lookup] (most specific
// covering interval, the longest prefix match for prefixes),
// [Tree.LookupOuter] (least specific covering interval) and
// [Tree.Overlaps].
//
// Iterators, in sort order: [Tree.Supersets], [Tree.Subsets],
// [Tree.Overlapping], [Tree.Before], [Tree.After] and [Tree.All].
// [Tree.Backward] iterates in reverse sort order.
//
// # Updates
//
// In place: [Tree.Insert], [Tree.Delete], [Tree.Modify] and [Tree.Union].
// Persistent, returning a new tree and leaving the old one unchanged:
// [Tree.InsertPersist], [Tree.DeletePersist], [Tree.ModifyPersist] and
// [Tree.UnionPersist]. In a transaction, many updates at once and one new
// tree at the end: [Tree.Txn]. See [Tree] for the use with concurrent
// readers.
//
// # Implementation
//
// The intervals of a domain are kept in a treap, a randomized balanced
// binary search tree, sorted by lo ascending and hi descending, and
// augmented with the largest hi of each subtree. The priorities are hashes
// of the bounds with a random seed per process, so within a process the
// shape of a treap depends only on its content. The
// augmented treap supports in place and persistent updates in O(log n)
// expected time and queries that skip the subtrees that can't contribute.
//
// The API follows github.com/gaissmai/bart, the prefix table for IP
// routing, where the concepts are the same.
package interval
