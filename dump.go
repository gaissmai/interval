package interval

import (
	"fmt"
	"io"
	"strings"
)

// This file holds tools for development and debugging: they show the
// treaps themselves, not the hierarchy of the intervals that Fprint
// shows. They are not exported: the output follows the internal
// structure, which may change at any time, and the shape of a treap
// depends on the random hash seed of the process, so two runs with the
// same data give different dumps.
//
// Use them from a test or a debugger, e.g.
//
//	t.Log("\n" + tree.dumpString(dumpOptions[*Rule]{Item: (*Rule).String}))

// dumpOptions controls dump.
type dumpOptions[T any] struct {
	// Item formats the items, nil shows no items, only the bounds.
	// Characters in the result that aren't printable are escaped, as in
	// Fprint, so every node stays on one line.
	Item func(T) string
}

// domStats are the structural statistics of the treap of one domain.
type domStats struct {
	dom      uint8
	size     int     // number of nodes
	maxDepth int     // depth of the deepest node, the root has depth 1
	avgDepth float64 // average depth of the nodes
}

// stats returns the statistics of every domain that isn't empty, in
// ascending order of the domains. It walks the whole tree.
func (t *Tree[T]) stats() []domStats {
	var out []domStats
	if t == nil {
		return out
	}
	for dom, root := range t.roots {
		if root == nil {
			continue
		}
		s := domStats{dom: uint8(dom), size: int(root.count)}
		sum := 0
		var walk func(n *node[T], depth int)
		walk = func(n *node[T], depth int) {
			if n == nil {
				return
			}
			sum += depth
			s.maxDepth = max(s.maxDepth, depth)
			walk(n.left, depth+1)
			walk(n.right, depth+1)
		}
		walk(root, 1)
		s.avgDepth = float64(sum) / float64(s.size)
		out = append(out, s)
	}
	return out
}

// dump writes the treap of every domain that isn't empty to w: a header
// with the statistics, then the nodes in preorder, each below its parent,
// the left child marked L, the right child R. Per node: the bounds as
// [lo, hi], the priority, the augmented fields maxHi and count, and the
// item, if opts.Item is set. Bounds are in hex. Example, without items:
//
//	domain 0  size 3  depth max 2  avg 1.67
//	[0xa, 0x14]  prio 0x9c3e01f2  maxHi 0x1e  count 3
//	├─L [0x5, 0x7]  prio 0x51d0aa13  maxHi 0x7  count 1
//	└─R [0x1e, 0x1e]  prio 0x0e7b44c9  maxHi 0x1e  count 1
//
// It returns the first error of w.
func (t *Tree[T]) dump(w io.Writer, opts dumpOptions[T]) error {
	ew := &errWriter{w: w}
	sep := ""
	for _, s := range t.stats() {
		fmt.Fprintf(ew, "%sdomain %d  size %d  depth max %d  avg %.2f\n",
			sep, s.dom, s.size, s.maxDepth, s.avgDepth)
		dumpNode(ew, t.roots[s.dom], "", "", opts)
		if ew.err != nil {
			break
		}
		sep = "\n"
	}
	return ew.err
}

// dumpString returns the output of dump as a string.
func (t *Tree[T]) dumpString(opts dumpOptions[T]) string {
	var sb strings.Builder
	_ = t.dump(&sb, opts) // a strings.Builder never fails
	return sb.String()
}

// dumpNode writes n and, recursively, its subtrees. prefix is written in
// front of the line of n, pad in front of the lines of its children: the
// segments of the levels above.
func dumpNode[T any](w io.Writer, n *node[T], prefix, pad string, opts dumpOptions[T]) {
	line := fmt.Sprintf("%s[%s, %s]  prio 0x%08x  maxHi %s  count %d",
		prefix, hex128(n.lo), hex128(n.hi), n.prio, hex128(n.maxHi), n.count)
	if opts.Item != nil {
		item := []byte(opts.Item(n.item))
		if !isPrintable(item) {
			item = appendEscaped(nil, item)
		}
		line += "  " + string(item)
	}
	if _, err := io.WriteString(w, line+"\n"); err != nil {
		return
	}

	// the left child gets ├─ if a right child follows, else └─
	switch {
	case n.left != nil && n.right != nil:
		dumpNode(w, n.left, pad+"├─L ", pad+"│  ", opts)
		dumpNode(w, n.right, pad+"└─R ", pad+"   ", opts)
	case n.left != nil:
		dumpNode(w, n.left, pad+"└─L ", pad+"   ", opts)
	case n.right != nil:
		dumpNode(w, n.right, pad+"└─R ", pad+"   ", opts)
	}
}

// hex128 formats v in hex, without leading zeros.
func hex128(v Uint128) string {
	if v.Hi == 0 {
		return fmt.Sprintf("%#x", v.Lo)
	}
	return fmt.Sprintf("%#x%016x", v.Hi, v.Lo)
}
