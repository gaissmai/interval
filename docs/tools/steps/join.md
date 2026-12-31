Two treaps
join glues two treaps `a` and `b` together, where every interval of `a`
sorts before every interval of `b`. Here `a` and `b` are the left and the
right part of the split above, without the key: join puts the treap back
together, without <code>[<b>45</b>, 95]</code>. That is what a delete does, see below.
%%
[22, 40] wins
Both roots compete for the root of the result, and the higher priority
wins: <code>[<b>22</b>, 40]</code> with 90 against 70. All of `b` sorts
after `a`, so `b` belongs in the right subtree of
<code>[<b>22</b>, 40]</code>. Its left subtree stays as it is.
%%
Join b into the right subtree
join calls itself with the right subtree of <code>[<b>22</b>, 40]</code>, which is
<code>[<b>25</b>, 30]</code>, and `b`.
%%
[70, 90] wins
Now <code>[<b>70</b>, 90]</code> has the higher priority, 70 against 30,
and becomes the root of this join. `a` sorts before `b`, so `a` belongs in
the left subtree of <code>[<b>70</b>, 90]</code>.
%%
Join a into the left subtree
join calls itself with <code>[<b>25</b>, 30]</code> and the left subtree of <code>[<b>70</b>, 90]</code>,
which is <code>[<b>50</b>, 55]</code>.
%%
[25, 30] wins
<code>[<b>25</b>, 30]</code> wins, 30 against 20, and <code>[<b>50</b>, 55]</code> goes into its right
subtree.
%%
One treap is empty
<code>[<b>25</b>, 30]</code> has no right subtree, so the next call joins an empty treap
with <code>[<b>50</b>, 55]</code>.
%%
The other one is the result
If one treap is empty, the other one is the result. The recursion ends and
returns <code>[<b>50</b>, 55]</code>.
%%
[25, 30] takes the result
Back in the call on <code>[<b>25</b>, 30]</code> and
<code>[<b>50</b>, 55]</code>: the result becomes the right child of
<code>[<b>25</b>, 30]</code>. For a moment <code>[<b>50</b>, 55]</code> has
two parents, because <code>[<b>70</b>, 90]</code> still points to it. The
`maxHi` of <code>[<b>25</b>, 30]</code> is out of date.
%%
Recalculate [25, 30]
`recalc` sets the `maxHi` of <code>[<b>25</b>, 30]</code> to 55, the `hi` of its new child.
%%
[70, 90] takes the result
Back in the call on <code>[<b>25</b>, 30]</code> and
<code>[<b>70</b>, 90]</code>: the joined treap becomes the left child of
<code>[<b>70</b>, 90]</code>. <code>[<b>50</b>, 55]</code> has only one
parent again, but now <code>[<b>25</b>, 30]</code> has two:
<code>[<b>22</b>, 40]</code> still points to it, until the outermost call
takes its result. The `maxHi` of <code>[<b>70</b>, 90]</code> is still
correct, because nothing below it reaches beyond 90.
%%
Recalculate [70, 90]
`recalc` keeps the `maxHi` of <code>[<b>70</b>, 90]</code> at 90.
%%
[22, 40] takes the result
Back in the outermost call: the joined treap becomes the right child of
<code>[<b>22</b>, 40]</code>, whose `maxHi` of 40 is out of date now.
%%
Recalculate [22, 40]
`recalc` sets the `maxHi` of <code>[<b>22</b>, 40]</code> to 90, the `hi` of <code>[<b>70</b>, 90]</code>.
%%
The result
One treap with eight intervals, in search tree order and in heap order.
join walked down the right spine of `a`, <code>[<b>22</b>, 40]</code> and <code>[<b>25</b>, 30]</code>, and
the left spine of `b`, <code>[<b>70</b>, 90]</code> and <code>[<b>50</b>, 55]</code>, and merged the two by
priority. No node off these two spines was visited.
