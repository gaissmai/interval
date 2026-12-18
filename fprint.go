package interval

import (
	"fmt"
	"io"
	"strings"
)

// String returns the hierarchy of the intervals as a string, see
// [Tree.Fprint].
func (t *Tree[T]) String() string {
	var b strings.Builder
	_ = t.Fprint(&b)
	return b.String()
}

// Fprint writes the hierarchy of the intervals to w: every interval is
// listed below the nearest interval that covers it, siblings in sort
// order, domains in ascending order. Items are formatted with %v.
//
// Example, IP ranges:
//
//	▼
//	├─ 10.0.0.0/8
//	│  ├─ 10.0.0.0/24
//	│  └─ 10.0.1.0/24
//	├─ 127.0.0.0/8
//	│  └─ 127.0.0.1
//	└─ ::/0
//	   ├─ ::1
//	   └─ 2000::/3
//	      └─ 2001:db8::/32
//
// An empty tree writes nothing.
func (t *Tree[T]) Fprint(w io.Writer) error {
	forest := t.hierarchy()
	if len(forest) == 0 {
		return nil
	}

	if _, err := io.WriteString(w, "▼\n"); err != nil {
		return err
	}
	return fprintLevel(w, forest, "")
}

// pcNode is a node of the hierarchy, an item and the items it covers.
type pcNode[T any] struct {
	n    *node[T]
	kids []*pcNode[T]
}

// hierarchy returns the intervals as a forest: the parent of an interval
// is the nearest interval before it in sort order that covers it.
func (t *Tree[T]) hierarchy() []*pcNode[T] {
	var forest []*pcNode[T]
	if t == nil {
		return forest
	}

	for _, root := range t.roots {
		// the chain of the current interval and its covering intervals
		var stack []*pcNode[T]

		root.walk(func(n *node[T]) {
			pc := &pcNode[T]{n: n}
			for len(stack) > 0 && !stack[len(stack)-1].n.covers(n.lo, n.hi) {
				stack = stack[:len(stack)-1]
			}
			if len(stack) == 0 {
				forest = append(forest, pc)
			} else {
				top := stack[len(stack)-1]
				top.kids = append(top.kids, pc)
			}
			stack = append(stack, pc)
		})
	}
	return forest
}

// walk calls fn for all nodes in sort order.
func (n *node[T]) walk(fn func(*node[T])) {
	if n == nil {
		return
	}
	n.left.walk(fn)
	fn(n)
	n.right.walk(fn)
}

// fprintLevel writes the pcNodes and, recursively, their kids.
func fprintLevel[T any](w io.Writer, level []*pcNode[T], pad string) error {
	for i, pc := range level {
		glyph, spacer := "├─ ", "│  "
		if i == len(level)-1 {
			glyph, spacer = "└─ ", "   "
		}
		if _, err := fmt.Fprintf(w, "%s%s%v\n", pad, glyph, pc.n.item); err != nil {
			return err
		}
		if err := fprintLevel(w, pc.kids, pad+spacer); err != nil {
			return err
		}
	}
	return nil
}
