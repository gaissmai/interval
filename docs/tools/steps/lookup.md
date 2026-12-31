The query
`Lookup` of the query `q = [91, 93]`: the most specific interval that
covers it, the last covering one in sort order, see
[chapter 2](Sorting-Intervals.md). Only one interval covers it, `[45, 95]`;
`[70, 90]` ends too early. The walk starts at the root.
%%
maxHi of the root
The first test at every node: does anything in this subtree reach
`q.hi = 93`? The `maxHi` of the root is 95, so the search goes on.
%%
Right first
`[22, 40]` sorts before `q`. Such a node can cover `q`; this one ends too
early, but lookup doesn't test that yet. The wanted interval is the **last**
covering one in sort order, and the right subtree sorts after `[22, 40]`: if
anything there covers `q`, it wins. So lookup calls itself on the right
subtree first, and keeps `[22, 40]` and its left subtree for later.
%%
maxHi of [70, 90]
Still 95: something below `[70, 90]` reaches 93.
%%
Right first, again
`[70, 90]` sorts before `q` as well. Again the right subtree comes first.
%%
Skip [72, 75]
The `maxHi` of `[72, 75]` is 75: nothing in this subtree reaches 93, so
nothing in it covers `q`. One comparison, and the subtree is done. The call
returns nil.
%%
[70, 90] doesn't cover q
Back at `[70, 90]`: its right subtree had nothing, so `[70, 90]` itself
would be next. But it ends at 90, before 93, so it doesn't cover `q`.
%%
Then the left subtree
Only the left subtree of `[70, 90]` is left. The loop goes on with it in
the same call, no new recursion: `n = n.left`.
%%
maxHi of [45, 95]
95 again, the search goes on.
%%
Right first
`[45, 95]` sorts before `q`, so its right subtree comes first.
%%
Skip [50, 55]
The `maxHi` of `[50, 55]` is 55, far below 93: skipped.
%%
[45, 95] covers q
Back at `[45, 95]`: nothing in its right subtree, and `[45, 95]` covers
`q`, 45 ≤ 91 and 95 ≥ 93. It is the last covering interval in sort order:
everything after it was in the subtrees searched before. Its left subtree
sorts before it and is never looked at.
%%
Back at the root
The call on the right subtree of the root returns `[45, 95]`. The root
returns it immediately. Everything in its left subtree sorts before
`[45, 95]`, so nothing there can be the last covering interval.
%%
The result
`[45, 95]`, after five nodes. The other four were never visited: the left
subtree of the root, because the answer was found on its right, and
`[25, 30]`, the left child of the result.
