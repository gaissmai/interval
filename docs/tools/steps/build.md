The nodes, in sort order
The nine leaves of the example arrive in sort order, dashed below: not
built yet. Their priorities decide everything that follows. `maxHi` is
shown as unknown: while the shape grows it isn't kept up to date, `build`
computes it once at the end. The spine, the path from the root always to
the right, is empty.
%%
[0, 30]: the first node
The first node is the whole treap so far: the root, and the whole spine.
%%
[5, 20] goes below [0, 30]
<code>[<b>5</b>, 20]</code> sorts after everything built so far, so it belongs on the right
spine. Its priority, 60, is lower than that of the spine end, <code>[<b>0</b>, 30]</code>
with 80, so nothing is popped: it becomes the right child of <code>[<b>0</b>, 30]</code>.
%%
[10, 15] goes below [5, 20]
The same again: priority 35 is lower than 60, <code>[<b>10</b>, 15]</code> becomes the
right child of the spine end and the new spine end.
%%
[22, 40] pops the whole spine
<code>[<b>22</b>, 40]</code> has the priority 90, higher than every node on the spine. The
heap order puts all of them below it: the loop pops <code>[<b>10</b>, 15]</code>, <code>[<b>5</b>, 20]</code>
and <code>[<b>0</b>, 30]</code>. The last one popped, <code>[<b>0</b>, 30]</code>, is the highest of them, and
still holds the other two below it.
%%
[22, 40] becomes the root
The popped chain sorts before <code>[<b>22</b>, 40]</code>, so <code>[<b>0</b>, 30]</code> with everything
below it becomes the left child of <code>[<b>22</b>, 40]</code>. The spine is empty, so
<code>[<b>22</b>, 40]</code> is the new root, and the spine is just <code>[<b>22</b>, 40]</code>.
%%
[25, 30] goes below [22, 40]
Priority 30 is lower than 90: right child of <code>[<b>22</b>, 40]</code>.
%%
[45, 95] pops [25, 30]
Priority 50 is higher than the 30 of the spine end <code>[<b>25</b>, 30]</code>, but lower
than the 90 of <code>[<b>22</b>, 40]</code>. Only <code>[<b>25</b>, 30]</code> is popped.
%%
[45, 95] takes [25, 30]
<code>[<b>25</b>, 30]</code> becomes the left child of <code>[<b>45</b>, 95]</code>, and <code>[<b>45</b>, 95]</code> the new
right child of <code>[<b>22</b>, 40]</code>, in the place of <code>[<b>25</b>, 30]</code>.
%%
[50, 55] goes below [45, 95]
Priority 20 is lower than 50: right child of <code>[<b>45</b>, 95]</code>.
%%
[70, 90] pops two nodes
Priority 70 is higher than 20 and 50: <code>[<b>50</b>, 55]</code> and <code>[<b>45</b>, 95]</code> are
popped, <code>[<b>22</b>, 40]</code> with 90 stays.
%%
[70, 90] takes [45, 95]
<code>[<b>45</b>, 95]</code>, with <code>[<b>25</b>, 30]</code> and <code>[<b>50</b>, 55]</code> below it, becomes the left child
of <code>[<b>70</b>, 90]</code>, and <code>[<b>70</b>, 90]</code> the right child of <code>[<b>22</b>, 40]</code>.
%%
[72, 75] goes below [70, 90]
Priority 40 is lower than 70: right child of <code>[<b>70</b>, 90]</code>. All nine nodes
are in place.
%%
recalcAll
The shape is final, but `maxHi` and `count` are not computed yet: every
node still holds the values it got as a leaf, its own `hi` and 1.
`recalcAll` walks the treap once, children before parents, and calls
`recalc` on every node: now `maxHi` is known everywhere, and the root
knows that <code>[<b>45</b>, 95]</code> reaches 95.
%%
The result
The same treap that nine inserts give, see [chapter 4](Treaps.md), built
without a single search and without a single split: every node was
pushed once and popped at most once.
