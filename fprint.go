package interval

import (
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// errNilWriter is returned by Fprint for a nil writer.
var errNilWriter = errors.New("interval: Fprint: nil writer")

// String returns the output of Fprint, see there, also for the rule that
// the tree must not be modified meanwhile.
func (t *Tree[T]) String() string {
	var sb strings.Builder
	_ = t.Fprint(&sb) // a strings.Builder never fails
	return sb.String()
}

// Fprint writes the intervals to w as a hierarchical tree: every interval
// below the nearest interval that covers it, siblings in sort order. Each
// domain that isn't empty gets a header with its number and the count of
// its intervals; the domains are separated by an empty line.
//
// Items are formatted with %v. Characters that aren't printable are
// escaped as in a Go string literal, e.g. \n or \x1b, so that an item stays
// on its line and can't send escape sequences to a terminal.
//
// Example, IP ranges, IPv4 in domain 0 and IPv6 in domain 1:
//
//	domain 0 (5 intervals)
//	└─ 0.0.0.0/0
//	   ├─ 10.0.0.0/8
//	   │  ├─ 10.0.0.3-10.0.0.17
//	   │  └─ 10.0.1.0/24
//	   └─ 127.0.0.1
//
//	domain 1 (2 intervals)
//	└─ ::/0
//	   └─ 2001:db8::/32
//
// An empty tree writes nothing. Fprint returns the first error of w, and
// an error for a nil w.
//
// The tree must not be modified while Fprint runs, as during any
// iteration: neither by another goroutine nor from w or from the
// formatting of an item, e.g. its String method. Persistent updates, which
// leave t unchanged, are fine.
func (t *Tree[T]) Fprint(w io.Writer) error {
	if w == nil {
		return errNilWriter
	}
	if t == nil {
		return nil
	}

	ew := &errWriter{w: w}
	sep := "" // the empty line between two domains

	for dom, root := range t.roots {
		if root == nil {
			continue // empty domain, no header
		}

		noun := "intervals"
		if root.count == 1 {
			noun = "interval"
		}
		fmt.Fprintf(ew, "%sdomain %d (%d %s)\n", sep, dom, root.count, noun)
		if ew.err != nil {
			break // w failed, don't build the lines
		}

		fprintTree(ew, treeLines(root))
		if ew.err != nil {
			break
		}
		sep = "\n"
	}
	return ew.err
}

// treeLine is one interval of the hierarchical tree, one line of output.
type treeLine[T any] struct {
	n     *node[T] // the treap node of the interval
	depth int      // number of intervals above it in the hierarchy
	last  bool     // last child of its parent: glyph └─ instead of ├─
}

// treeLines returns the intervals of a treap in sort order, each with its
// depth in the hierarchy and whether it is the last child of its parent.
//
// The parent of an interval is the nearest interval before it in sort
// order that covers it. In sort order (lo ascending, hi descending) every
// interval comes before the intervals it covers, so one pass with a stack
// finds the parents: the stack holds the chain of the current interval
// and the intervals above it. Before an interval is added, the stack is
// popped until its top covers the interval; that top is the parent, the
// stack height is the depth.
//
// Whether an interval is the last child of its parent is only known after
// its whole subtree has been seen. A second, backward pass fills it in:
// walking backwards, an interval is the last child if no sibling, an
// interval at the same depth under the same parent, followed it. Every
// interval ends the sibling runs of all deeper levels, because whatever
// follows it at a deeper level belongs to another parent.
func treeLines[T any](root *node[T]) []treeLine[T] {
	lines := make([]treeLine[T], 0, root.count)

	// forward pass: depth
	var stack []*node[T]
	root.walk(func(n *node[T]) {
		for len(stack) > 0 && !stack[len(stack)-1].covers(n.lo, n.hi) {
			stack = stack[:len(stack)-1]
		}
		lines = append(lines, treeLine[T]{n: n, depth: len(stack)})
		stack = append(stack, n)
	})

	// backward pass: last flags. siblingFollows[d] tells whether a later
	// interval at depth d has the same parent as the current one. Unlike IP
	// prefixes the nesting depth of intervals is unbounded, so the slice
	// grows as needed; maxDepth is the deepest level that may still be set.
	var siblingFollows []bool
	maxDepth := 0
	for i := len(lines) - 1; i >= 0; i-- {
		d := lines[i].depth
		for len(siblingFollows) <= d {
			siblingFollows = append(siblingFollows, false)
		}

		lines[i].last = !siblingFollows[d]

		// the deeper levels after this interval belong to its own
		// children or to other parents, not to its siblings
		for j := d + 1; j <= maxDepth; j++ {
			siblingFollows[j] = false
		}
		siblingFollows[d] = true
		maxDepth = d
	}

	return lines
}

// fprintTree writes the lines as hierarchical tree to w.
//
// The padding in front of a line has one segment per level above it:
// "│  " if the interval on that level has more siblings below, "   " if it
// was the last child. padEnd[d] is the length of the padding in front of
// an interval at depth d; after a line the segment for its children is
// appended, so the padding of the next line is a prefix of the current
// one plus at most one segment.
func fprintTree[T any](w io.Writer, lines []treeLine[T]) {
	// lines are collected in buf and written in blocks
	const flushSize = 64 << 10
	buf := make([]byte, 0, flushSize+1024)

	var pad []byte
	padEnd := []int{0}

	for _, ln := range lines {
		// back to the padding of this depth
		pad = pad[:padEnd[ln.depth]]
		padEnd = padEnd[:ln.depth+1]

		buf = append(buf, pad...)
		if ln.last {
			buf = append(buf, "└─ "...)
		} else {
			buf = append(buf, "├─ "...)
		}

		start := len(buf)
		buf = fmt.Append(buf, ln.n.item)
		if !isPrintable(buf[start:]) {
			escaped := appendEscaped(nil, buf[start:])
			buf = append(buf[:start], escaped...)
		}
		buf = append(buf, '\n')

		if len(buf) >= flushSize {
			if _, err := w.Write(buf); err != nil {
				return // the errWriter keeps the error for Fprint
			}
			buf = buf[:0]
		}

		// the segment for the children of this interval
		if ln.last {
			pad = append(pad, "   "...)
		} else {
			pad = append(pad, "│  "...)
		}
		padEnd = append(padEnd, len(pad))
	}
	if len(buf) > 0 {
		_, _ = w.Write(buf)
	}
}

// walk calls fn for all nodes of the treap in sort order.
func (n *node[T]) walk(fn func(*node[T])) {
	if n == nil {
		return
	}
	n.left.walk(fn)
	fn(n)
	n.right.walk(fn)
}

// errWriter keeps the first error of w and drops all writes after it.
type errWriter struct {
	w   io.Writer
	err error
}

func (ew *errWriter) Write(p []byte) (int, error) {
	if ew.err != nil {
		return 0, ew.err
	}
	n, err := ew.w.Write(p)
	ew.err = err
	return n, err
}

// isPrintable reports whether b is valid UTF-8 of printable characters.
func isPrintable(b []byte) bool {
	for len(b) > 0 {
		r, size := utf8.DecodeRune(b)
		if r == utf8.RuneError && size <= 1 || !unicode.IsPrint(r) {
			return false
		}
		b = b[size:]
	}
	return true
}

// appendEscaped appends b to dst, escaped as in a Go string literal but
// without the quotes; printable characters, also outside ASCII, stay.
func appendEscaped(dst, b []byte) []byte {
	q := strconv.Quote(string(b))
	return append(dst, q[1:len(q)-1]...)
}
