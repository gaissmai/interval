The treap and the key
The example treap of [chapter 4](Treaps.md), cut at the key <code>[<b>45</b>, 95]</code>. Every
node shows its interval and its `maxHi`, the largest `hi` in its subtree,
see [chapter 5](Augmentation.md). The key decides at every node; the
priorities play no role in split.
%%
[22, 40] sorts before the key
`cmpKey` compares the root with the key: <code>[<b>22</b>, 40]</code>
starts earlier, so it sorts before the key. Its whole left subtree sorts
before <code>[<b>22</b>, 40]</code>, and so before the key as well. All
these nodes go into the left part, shown in blue. Only the right subtree of
<code>[<b>22</b>, 40]</code> can hold intervals on both sides of the key.
%%
Cut through the right subtree
split calls itself on the right subtree of <code>[<b>22</b>, 40]</code>, the treap below
<code>[<b>70</b>, 90]</code>. The call stack below the tree shows the recursion: the call on
<code>[<b>22</b>, 40]</code> waits for the result.
%%
[70, 90] sorts after the key
<code>[<b>70</b>, 90]</code> starts after 45, so it and its whole right
subtree belong to the right part, shown in yellow. The cut continues in its
left subtree.
%%
Cut through the left subtree
split calls itself on <code>[<b>45</b>, 95]</code>, the left child of
<code>[<b>70</b>, 90]</code>. The walk down follows the search path of the
key, as a search for the key would.
%%
The key itself
<code>[<b>45</b>, 95]</code> is the key. Everything in its left subtree sorts before it,
everything in its right subtree after it: <code>[<b>25</b>, 30]</code> is the rest of the
left part, <code>[<b>50</b>, 55]</code> the rest of the right part. The walk down ends here.
%%
Cut the key node loose
The key node gives up its children. They are the left and the right part of
this call. The nodes above still point to the key node: nothing has been
relinked yet.
%%
Return the three parts
`recalc` gives the lone key node its own `hi` as `maxHi`. The call returns
three treaps: left <code>[<b>25</b>, 30]</code>, mid <code>[<b>45</b>, 95]</code> and right <code>[<b>50</b>, 55]</code>. Now the
recursion unwinds, and every node on the search path takes the piece for
its side as its new child.
%%
[70, 90] takes the right part
Back in the call on <code>[<b>70</b>, 90]</code>, which sorts after the
key. The part after the key, <code>[<b>50</b>, 55]</code>, becomes its new
left child: the pointer moves from <code>[<b>45</b>, 95]</code> to
<code>[<b>50</b>, 55]</code>. The `maxHi` of <code>[<b>70</b>, 90]</code>
still says 95, the `hi` of the key, which is no longer below it.
%%
Recalculate [70, 90]
`recalc` sets the `maxHi` of <code>[<b>70</b>, 90]</code> to 90, the largest `hi` left in its
subtree. <code>[<b>70</b>, 90]</code> with its subtree is the right part of this call; the
left part, <code>[<b>25</b>, 30]</code>, is passed up unchanged.
%%
[22, 40] takes the left part
Back in the outermost call: the part before the key, <code>[<b>25</b>, 30]</code>, becomes
the new right child of <code>[<b>22</b>, 40]</code>. <code>[<b>70</b>, 90]</code> is no longer below it, but
the `maxHi` of <code>[<b>22</b>, 40]</code> still says 95.
%%
Recalculate [22, 40]
`recalc` sets the `maxHi` of <code>[<b>22</b>, 40]</code> to 40, its own `hi`: nothing below
it reaches further any more. The outermost call returns <code>[<b>22</b>, 40]</code> as the
left part, the key, and <code>[<b>70</b>, 90]</code> as the right part.
%%
The result
Three treaps: everything before the key, the key, everything after it.
Each one is a valid treap, in search tree order and in heap order: every
node keeps only nodes that were below it before. split changed four
pointers and recalculated the three nodes on the search path; the rest of
the treap was never visited.
