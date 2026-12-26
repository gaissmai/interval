package main

// Pictures of an algorithm on a treap, from a trace of guide_test.go.
//
// A trace is a list of frames; every frame holds the child pointers, maxHi
// and color of every node, the current nodes, the call stack, the code
// lines that run, and a caption. From a trace this file draws
//
//   - an animation: the treap, the code panel with the running lines, the
//     call stack and the caption, frame after frame;
//   - one picture per frame with the treap and the call stack only, for the
//     step by step pages, and the code excerpt of each step.
//
// Edges are pointers: the edge "right child of X" slides to its new target
// when the pointer changes, as in the code. A node may have two parents for
// a moment, e.g. in join; it then moves under its new parent at once, and
// the old pointer stretches to it until it changes too.

import (
	"fmt"
	"os"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Timing and geometry of the algorithm pictures.
const (
	hold, move, last = 2.8, 0.8, 5.0 // seconds: a step stands still, moves, the end stands still
	stepDX, stepDY   = 62, 64        // node distance by sort order, level distance
	nodeW, nodeH     = 54, 34        // node box
	partGap          = 20            // space between the parts of a result
	lineH            = 18            // code line height
)

// colorClass maps the color of a node in a trace to its box class. The
// colors are named by role, the trace decides what a role means; the
// legend of the trace explains it, e.g. "before the key" in split.
var colorClass = map[string]string{"": "bx", "before": "bxa", "after": "bxw", "mid": "bxh", "skip": "bxg"} //nolint:gochecknoglobals // a constant table

// frame is one step of a trace: the full state of the treap at that
// moment and what the code does. Nodes are named by their id "lo,hi".
type frame struct {
	Lines     []string             `json:"lines"`     // Lines[0] finds the running code lines, see findLines
	Cur       []string             `json:"cur"`       // the current nodes, drawn with a blue outline
	Stack     []string             `json:"stack"`     // the call stack, or another stack, outermost first
	Ptr       map[string][2]string `json:"ptr"`       // the left and right child of every node, "" for none
	MaxHi     map[string]int       `json:"maxhi"`     // maxHi of every node
	Color     map[string]string    `json:"color"`     // the role of a node, see colorClass
	Caption   string               `json:"caption"`   // one line below the animation
	Result    [][2]string          `json:"result"`    // the parts of the result: label and root id
	Park      []string             `json:"park"`      // nodes not linked yet, drawn on a level of their own
	HideMaxHi bool                 `json:"hidemaxhi"` // maxHi isn't computed yet: show "?"
}

// traceNode is a node of a trace; it never changes over the frames.
type traceNode struct {
	ID   string `json:"id"`
	Lo   int    `json:"lo"`
	Hi   int    `json:"hi"`
	Prio int    `json:"prio"`
}

// trace is the record of one run of an algorithm, written by
// guide_test.go.
type trace struct {
	Fn         string      `json:"fn"`         // the name of the function
	Title      string      `json:"title"`      // the title of the pictures
	Legend     [][2]string `json:"legend"`     // color and text of each legend entry
	Nodes      []traceNode `json:"nodes"`      // all nodes that appear in any frame
	Frames     []frame     `json:"frames"`     // the steps
	StackLabel string      `json:"stacklabel"` // the header of the stack, default "call stack"
	Show       []string    `json:"show"`       // the lines below the interval: "prio", "maxhi"; default maxhi
	parkLevel  int         // the level of the parked nodes, computed by loadTrace
}

// loadTrace reads a trace and fills in what the JSON leaves open: the
// default stack label, and the level for parked nodes.
func loadTrace(path string) *trace {
	t := &trace{}
	readJSON(path, t)
	if t.StackLabel == "" {
		t.StackLabel = "call stack"
	}
	// parked nodes: two levels below the deepest node of the final treap
	parked := false
	for _, f := range t.Frames {
		parked = parked || len(f.Park) > 0
	}
	if parked {
		ptr := t.Frames[len(t.Frames)-1].Ptr
		kids := map[string]bool{}
		for _, lr := range ptr {
			kids[lr[0]], kids[lr[1]] = true, true
		}
		var depth func(id string) int
		depth = func(id string) int {
			if id == "" {
				return -1
			}
			return 1 + max(depth(ptr[id][0]), depth(ptr[id][1]))
		}
		t.parkLevel = 0
		for id := range ptr {
			if !kids[id] {
				t.parkLevel = max(t.parkLevel, depth(id)+2)
			}
		}
	}
	return t
}

// ---- code ----
//
// The source of a function appears three times: in full with comments in
// the "FN code" part of a page, without comments in the code panel of
// the animation, and as a short excerpt per step. The trace names the
// running lines by a substring, so it doesn't depend on line numbers.

// runes returns the length of s in characters, as the width of text
// depends on characters, not bytes; the code holds e.g. "–".
func runes(s string) int { return utf8.RuneCountInString(s) }

// funcSource returns all lines of func fn in the Go file, with its doc
// comment, as is. A function is found by its "func" line at the start of
// a line, as a plain function, a method, or a generic function; it ends
// at the first line that is just "}", as gofmt writes it.
func funcSource(path, fn string) []string {
	b, err := os.ReadFile(path)
	if err != nil {
		fatal(err)
	}
	lines := strings.Split(string(b), "\n")
	pat := regexp.MustCompile(`^func (\([^)]*\) )?` + regexp.QuoteMeta(fn) + `[\[(]`)
	start := slices.IndexFunc(lines, pat.MatchString)
	if start < 0 {
		fatal(path + ": func " + fn + " not found")
	}
	end := start + slices.Index(lines[start:], "}")
	doc := start
	for doc > 0 && strings.HasPrefix(lines[doc-1], "//") {
		doc--
	}
	return lines[doc : end+1]
}

// panelCode returns the code for the panel: tabs as four spaces, no
// comment lines, and a long signature broken before its writer
// parameter, so the panel doesn't get too wide.
func panelCode(full []string) []string {
	var code []string
	for _, l := range full {
		if !strings.HasPrefix(strings.TrimSpace(l), "//") {
			code = append(code, strings.ReplaceAll(l, "\t", "    "))
		}
	}
	if runes(code[0]) > 62 && strings.Contains(code[0], " w writer") {
		head, tail, _ := strings.Cut(code[0], " w writer")
		code = append([]string{head, "        w writer" + tail}, code[1:]...)
	}
	return code
}

// findLines returns the first and last index of the code lines that match
// pattern: a unique substring, or substrings of consecutive lines
// separated by newlines. It stops the program unless the pattern matches
// exactly once, so a changed source can't highlight the wrong line. If
// the match is the first line of a signature on two lines, both lines
// count.
func findLines(code []string, pattern string) (int, int) {
	parts := strings.Split(pattern, "\n")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	var hits []int
	for i := 0; i <= len(code)-len(parts); i++ {
		ok := true
		for j, p := range parts {
			ok = ok && strings.Contains(code[i+j], p)
		}
		if ok {
			hits = append(hits, i)
		}
	}
	if len(hits) != 1 {
		fatal(fmt.Sprintf("pattern %q matches %d times", pattern, len(hits)))
	}
	first, lst := hits[0], hits[0]+len(parts)-1
	if first == 0 && strings.HasPrefix(code[1], "        ") {
		lst = max(lst, 1) // the signature has two lines
	}
	return first, lst
}

// indent returns the number of leading spaces and tabs of l.
func indent(l string) int { return len(l) - len(strings.TrimLeft(l, " \t")) }

// dedent removes the indentation that all non-blank lines have in common.
func dedent(lines []string) []string {
	ind := -1
	for _, l := range lines {
		if strings.TrimSpace(l) != "" && (ind < 0 || indent(l) < ind) {
			ind = indent(l)
		}
	}
	out := make([]string, len(lines))
	for i, l := range lines {
		if len(l) >= ind {
			out[i] = l[ind:]
		}
	}
	return out
}

// ---- layout ----

// layout returns the ids in sort order and the positions of the nodes
// per frame, relative to the top left node; dy is the level distance.
//
// x is fixed by the sort order of a node, so a node moves only up and
// down; in a result with several parts (split), each part shifts right
// by partGap. y is the depth of a node in the frame. The rules for nodes
// that are not part of one tree:
//
//   - a node with two parents (for a moment, in join) is placed under
//     the parent whose pointer is new, and stays there while no pointer
//     to it changes;
//   - the root of a detached subtree stays on its level of the frame
//     before, so it doesn't jump while the algorithm works elsewhere;
//   - in a frame with a result, and for a node just taken from the
//     parked ones, a root starts at the top;
//   - parked nodes stand on the level trace.parkLevel.
func layout(t *trace, dy int) ([]string, []map[string]xy) {
	order := slices.Clone(t.Nodes)
	sort.SliceStable(order, func(i, j int) bool {
		if order[i].Lo != order[j].Lo {
			return order[i].Lo < order[j].Lo
		}
		return order[i].Hi > order[j].Hi
	})
	rank := map[string]int{}
	var ids []string
	for i, n := range order {
		rank[n.ID] = i
		ids = append(ids, n.ID)
	}

	var pos []map[string]xy
	prevY, prevParent, prevPark := map[string]int{}, map[string]string{}, map[string]bool{}
	prevParents := map[string][]string{} // all parents, not only the one chosen
	for _, f := range t.Frames {
		// the parents of every node; children keeps their first appearance,
		// as the order of a map is random
		parents := map[string][]string{}
		var children []string
		for _, p := range ids {
			for _, c := range f.Ptr[p] {
				if c != "" {
					if _, ok := parents[c]; !ok {
						children = append(children, c)
					}
					parents[c] = append(parents[c], p)
				}
			}
		}
		// one parent per node for the layout: with two parents, the one
		// whose pointer is new in this frame; the old pointer then
		// stretches to the node's new place. If no pointer is new, the
		// node stays under the parent of the frame before.
		parent := map[string]string{}
		kids := map[string][]string{}
		for _, c := range children {
			ps := parents[c]
			parent[c] = ps[0]
			if slices.Contains(ps, prevParent[c]) {
				parent[c] = prevParent[c]
			}
			for _, p := range ps {
				if !slices.Contains(prevParents[c], p) {
					parent[c] = p
					break
				}
			}
			kids[parent[c]] = append(kids[parent[c]], c)
		}

		// part[n] is the result part that node n belongs to: given for
		// the roots of the parts, inherited by walk for the others
		part := map[string]int{}
		for k, r := range f.Result {
			if r[1] != "" {
				part[r[1]] = k
			}
		}

		// y[n] is the level of node n, set by walk from each root down
		y := map[string]int{}
		var walk func(n string, level, k int)
		walk = func(n string, level, k int) {
			y[n] = level
			if _, ok := part[n]; !ok {
				part[n] = k
			}
			for _, c := range kids[n] {
				walk(c, level+1, part[n])
			}
		}

		park := map[string]bool{}
		for _, p := range f.Park {
			park[p] = true
		}
		for _, r := range ids {
			if _, ok := parent[r]; ok || park[r] {
				continue
			}
			// a detached root stays where it was; the result, and a node
			// just taken from the parked ones, start at the top
			base := prevY[r]
			if len(f.Result) > 0 || prevPark[r] {
				base = 0
			}
			walk(r, base, part[r])
		}
		for r := range park {
			y[r] = t.parkLevel
		}

		fp := map[string]xy{}
		for _, n := range ids {
			gap := 0
			if len(f.Result) > 0 {
				gap = partGap * part[n]
			}
			fp[n] = xy{float64(stepDX*rank[n] + gap), float64(dy * y[n])}
		}
		pos = append(pos, fp)
		prevY, prevParent, prevPark = y, parent, park
		prevParents = parents
	}
	return ids, pos
}

// timeline is the timing of an animation with n frames: frame i stands
// still from start[i] to start[i]+hold[i], then moves to frame i+1 in
// move seconds; the last frame stands longer and moves back to frame 0.
// dur is the length of one loop.
type timeline struct {
	n           int
	hold, start []float64
	dur         float64
}

// newTimeline returns the timeline for n frames.
func newTimeline(n int) timeline {
	tl := timeline{n: n}
	t := 0.0
	for i := range n {
		h := hold
		if i == n-1 {
			h = last
		}
		tl.hold = append(tl.hold, h)
		tl.start = append(tl.start, t)
		t += h + move
	}
	tl.dur = t
	return tl
}

// keyTimes formats times in seconds as the keyTimes of SMIL: fractions
// of the loop, separated by semicolons.
func (tl timeline) keyTimes(kt []float64) string {
	s := make([]string, len(kt))
	for i, t := range kt {
		s[i] = strconv.FormatFloat(t/tl.dur, 'f', 5, 64)
	}
	return strings.Join(s, ";")
}

// smooth returns keyTimes, values and keySplines for an attribute that
// takes values[i] in frame i and moves between them: each value holds
// (a linear spline between equal values), then eases to the next one.
func (tl timeline) smooth(values []string) (string, string, string) {
	var kt []float64
	var vs, ks []string
	for i, v := range values {
		kt = append(kt, tl.start[i], tl.start[i]+tl.hold[i])
		vs = append(vs, v, v)
	}
	kt = append(kt, tl.dur)
	vs = append(vs, values[0])
	for i := range len(kt) - 1 {
		if i%2 == 0 {
			ks = append(ks, "0 0 1 1")
		} else {
			ks = append(ks, "0.42 0 0.58 1")
		}
	}
	return tl.keyTimes(kt), strings.Join(vs, ";"), strings.Join(ks, ";")
}

// discrete returns keyTimes and values for an attribute that jumps:
// values[i] takes effect when the move into frame i starts, so a node
// changes its color while it moves, not after. The same holds for the
// move back: values[0] takes effect when it starts.
func (tl timeline) discrete(values []string) (string, string) {
	kt := []float64{0}
	for i := 1; i < tl.n; i++ {
		kt = append(kt, tl.start[i]-move)
	}
	kt = append(kt, tl.dur-move)
	return tl.keyTimes(kt), strings.Join(append(slices.Clone(values), values[0]), ";")
}

// ---- drawing ----

// picture draws the treap part of the pictures of a trace: edges, nodes,
// stack, results and legend. With frame < 0 every element is animated
// over all frames; with frame >= 0 it is drawn in the state of that
// frame, without animation, and elements not visible there are left out.
//
// Each element is drawn once for the whole trace, not once per frame:
// an edge is a pointer that slides to its new target, a node box moves
// to its new position. That keeps the animation smooth and the SVG
// small. The helpers anim, translate and visible turn the per frame
// values of one attribute into either the value of one frame, or an
// attribute plus an <animate> element.
type picture struct {
	t      *trace
	frame  int
	frames []frame
	tl     timeline
	show   []string
	nh     int
	ids    []string
	pos    []map[string]xy
	nodes  map[string]traceNode
}

// newPicture lays out trace t for frame (or all frames, if frame < 0)
// with the top left node at (x0, y0).
func newPicture(t *trace, frame, x0, y0 int) *picture {
	p := &picture{t: t, frame: frame, frames: t.Frames, tl: newTimeline(len(t.Frames))}
	// what the boxes show below the interval: maxHi, or prio and maxHi
	p.show = t.Show
	if len(p.show) == 0 {
		p.show = []string{"maxhi"}
	}
	dy := stepDY
	p.nh = nodeH
	if len(p.show) > 1 {
		p.nh, dy = nodeH+14, stepDY+10
	}
	var rel []map[string]xy
	p.ids, rel = layout(t, dy)
	for _, r := range rel {
		m := map[string]xy{}
		for n, q := range r {
			m[n] = xy{float64(x0) + q.x, float64(y0) + q.y}
		}
		p.pos = append(p.pos, m)
	}
	p.nodes = map[string]traceNode{}
	for _, n := range t.Nodes {
		p.nodes[n.ID] = n
	}
	return p
}

// allSame reports whether all values are equal.
func allSame(vs []string) bool {
	for _, v := range vs {
		if v != vs[0] {
			return false
		}
	}
	return true
}

// anim returns the attribute name with its value, and an <animate>
// element if values changes over the frames; values[i] is the value in
// frame i.
func (p *picture) anim(name string, values []string) (string, string) {
	if p.frame >= 0 {
		return fmt.Sprintf(` %s="%s"`, name, values[p.frame]), ""
	}
	if allSame(values) {
		return fmt.Sprintf(` %s="%s"`, name, values[0]), ""
	}
	kt, vs, ks := p.tl.smooth(values)
	return fmt.Sprintf(` %s="%s"`, name, values[0]), fmt.Sprintf(
		`<animate attributeName="%s" dur="%.2fs" repeatCount="indefinite" calcMode="spline" keyTimes="%s" values="%s" keySplines="%s"/>`,
		name, p.tl.dur, kt, vs, ks)
}

// translate is anim for the position of a group: a transform attribute
// and an <animateTransform> element; values[i] is "x,y" in frame i.
func (p *picture) translate(values []string) (string, string) {
	if p.frame >= 0 {
		return fmt.Sprintf(` transform="translate(%s)"`, values[p.frame]), ""
	}
	kt, vs, ks := p.tl.smooth(values)
	return fmt.Sprintf(` transform="translate(%s)"`, values[0]), fmt.Sprintf(
		`<animateTransform attributeName="transform" type="translate" dur="%.2fs" repeatCount="indefinite" calcMode="spline" keyTimes="%s" values="%s" keySplines="%s"/>`,
		p.tl.dur, kt, vs, ks)
}

// visible returns an opacity attribute, and an <animate> element if the
// element shows in some frames only; flags[i] says whether it shows in
// frame i. Visibility jumps, it doesn't fade.
func (p *picture) visible(flags []bool) (string, string) {
	vals := make([]string, len(flags))
	for i, f := range flags {
		vals[i] = "0"
		if f {
			vals[i] = "1"
		}
	}
	if p.frame >= 0 {
		return fmt.Sprintf(` opacity="%s"`, vals[p.frame]), ""
	}
	if allSame(vals) {
		return fmt.Sprintf(` opacity="%s"`, vals[0]), ""
	}
	kt, vs := p.tl.discrete(vals)
	return fmt.Sprintf(` opacity="%s"`, vals[0]), fmt.Sprintf(
		`<animate attributeName="opacity" dur="%.2fs" repeatCount="indefinite" calcMode="discrete" keyTimes="%s" values="%s"/>`,
		p.tl.dur, kt, vs)
}

// hidden reports whether a picture of one frame can leave out an
// element with these flags, as it doesn't show in that frame.
func (p *picture) hidden(flags []bool) bool { return p.frame >= 0 && !flags[p.frame] }

// edges returns one line per child pointer, left and right of every
// node. The line follows the pointer: its ends move with the parent and
// the target, and it is hidden in frames where the pointer is nil.
func (p *picture) edges() []string {
	var out []string
	nh := float64(p.nh)
	for _, n := range p.ids {
		for side := range 2 {
			tgt := make([]string, len(p.frames))
			flags := make([]bool, len(p.frames))
			for i, f := range p.frames {
				tgt[i] = f.Ptr[n][side]
				flags[i] = tgt[i] != ""
			}
			if !slices.Contains(flags, true) || p.hidden(flags) {
				continue
			}
			// the ends of the line per frame: from the bottom of the parent
			// to the top of the target
			var x1, y1, x2, y2 []string
			for i := range tgt {
				c := tgt[i]
				// no edge in this frame: the line is hidden, but it gets the
				// ends of the next frame with an edge (or the last before),
				// so it doesn't fly in from elsewhere when it shows again
				if c == "" {
					k := slices.IndexFunc(tgt[i:], func(s string) bool { return s != "" })
					if k >= 0 {
						c = tgt[i+k]
					} else {
						for k = i; tgt[k] == ""; k-- {
						}
						c = tgt[k]
					}
				}
				pp, cp := p.pos[i][n], p.pos[i][c]
				x1 = append(x1, f1(pp.x))
				y1 = append(y1, f1(pp.y+nh/2))
				x2 = append(x2, f1(cp.x))
				y2 = append(y2, f1(cp.y-nh/2))
			}
			a, anims := "", ""
			for k, vals := range [][]string{x1, y1, x2, y2} {
				at, an := p.anim([]string{"x1", "y1", "x2", "y2"}[k], vals)
				a += at
				anims += an
			}
			op, an := p.visible(flags)
			out = append(out, fmt.Sprintf(`<line class="ln"%s%s>%s%s</line>`, a, op, anims, an))
		}
	}
	return out
}

// sortedSet returns the distinct values, sorted.
func sortedSet(vs []string) []string {
	s := slices.Clone(vs)
	slices.Sort(s)
	return slices.Compact(s)
}

// nodesSVG returns one group per node, moved by translate. A node has a
// box per color it takes (only the current one visible), the blue
// outline in frames where it is current, its interval, and the prio
// and maxHi lines that trace.Show asks for; maxHi again as one text per
// value, as it changes over the frames.
func (p *picture) nodesSVG() []string {
	var out []string
	two := len(p.show) > 1
	nhf := float64(p.nh)
	for _, n := range p.ids {
		var tvals []string
		for _, q := range p.pos {
			tvals = append(tvals, f1(q[n].x)+","+f1(q[n].y))
		}
		// the group moves; everything in it is relative to the node center
		tr, tan := p.translate(tvals)
		g := []string{"<g" + tr + ">" + tan}
		// the box: one rect per color, CSS classes can't be animated
		colors := make([]string, len(p.frames))
		for i, f := range p.frames {
			colors[i] = f.Color[n]
		}
		for _, col := range sortedSet(colors) {
			flags := make([]bool, len(colors))
			for i, c := range colors {
				flags[i] = c == col
			}
			if p.hidden(flags) {
				continue
			}
			op, an := p.visible(flags)
			g = append(g, fmt.Sprintf(`<rect class="%s" x="%s" y="%s" width="%d" height="%d" rx="6"%s>%s</rect>`,
				colorClass[col], num(-nodeW/2.0), num(-nhf/2), nodeW, p.nh, op, an))
		}
		// the outline of the current node
		flags := make([]bool, len(p.frames))
		for i, f := range p.frames {
			flags[i] = slices.Contains(f.Cur, n)
		}
		if slices.Contains(flags, true) && !p.hidden(flags) {
			op, an := p.visible(flags)
			g = append(g, fmt.Sprintf(`<rect class="ac" x="%s" y="%s" width="%d" height="%d" rx="9"%s>%s</rect>`,
				num(-nodeW/2.0-4), num(-nhf/2-4), nodeW+8, p.nh+8, op, an))
		}
		nd := p.nodes[n]
		// the text lines: the interval, then prio and/or maxHi
		ly, py, my := -2, 12, 12
		if two {
			ly, py, my = -9, 5, 18
		}
		g = append(g, fmt.Sprintf(`<text class="tn" x="0" y="%d" text-anchor="middle">%s</text>`, ly, nodeLabel(nd.Lo, nd.Hi)))
		if slices.Contains(p.show, "prio") {
			g = append(g, fmt.Sprintf(`<text class="tx" x="0" y="%d" text-anchor="middle">prio %d</text>`, py, nd.Prio))
		}
		if slices.Contains(p.show, "maxhi") {
			maxs := make([]string, len(p.frames))
			for i, f := range p.frames {
				if f.HideMaxHi {
					maxs[i] = "?"
				} else {
					maxs[i] = strconv.Itoa(f.MaxHi[n])
				}
			}
			for _, m := range sortedSet(maxs) {
				flags := make([]bool, len(maxs))
				for i, x := range maxs {
					flags[i] = x == m
				}
				if p.hidden(flags) {
					continue
				}
				op, an := p.visible(flags)
				g = append(g, fmt.Sprintf(`<text class="tx" x="0" y="%d" text-anchor="middle"%s>maxHi %s%s</text>`, my, op, m, an))
			}
		}
		g = append(g, "</g>")
		out = append(out, strings.Join(g, ""))
	}
	return out
}

// perFrame returns one group per frame, visible only in its frame; draw
// gives the elements of frame i.
func (p *picture) perFrame(draw func(i int, f frame) []string) []string {
	var out []string
	for i, f := range p.frames {
		flags := make([]bool, len(p.frames))
		flags[i] = true
		if p.hidden(flags) {
			continue
		}
		els := draw(i, f)
		if len(els) == 0 {
			continue
		}
		op, an := p.visible(flags)
		out = append(out, "<g"+op+">"+an+strings.Join(els, "")+"</g>")
	}
	return out
}

// stack returns the stack of every frame at (x, y): a header, then one
// line per entry, each indented a little more.
func (p *picture) stack(x, y int) []string {
	return p.perFrame(func(i int, f frame) []string {
		if len(f.Stack) == 0 {
			return nil
		}
		els := []string{fmt.Sprintf(`<text class="ts" x="%d" y="%d">%s</text>`, x, y, esc(p.t.StackLabel))}
		for d, s := range f.Stack {
			els = append(els, fmt.Sprintf(`<text class="tm" x="%d" y="%d">%s</text>`, x+14*d, y+18*(d+1), esc(s)))
		}
		return els
	})
}

// results returns the labels of the result parts, above their roots.
func (p *picture) results() []string {
	return p.perFrame(func(i int, f frame) []string {
		var els []string
		for _, r := range f.Result {
			if r[1] != "" {
				q := p.pos[i][r[1]]
				els = append(els, fmt.Sprintf(`<text class="tb" x="%s" y="%s" text-anchor="middle">%s</text>`,
					f1(q.x), f1(q.y-float64(p.nh)/2-10), r[0]))
			}
		}
		return els
	})
}

// legend returns the legend in one row from (x, y): a color box and
// its text per entry.
func (p *picture) legend(x, y int) []string {
	var out []string
	for _, l := range p.t.Legend {
		col, lab := l[0], l[1]
		out = append(out, fmt.Sprintf(`<rect class="%s" x="%d" y="%d" width="14" height="14" rx="3"/>`, colorClass[col], x, y-12))
		out = append(out, fmt.Sprintf(`<text class="ts" x="%d" y="%d">%s</text>`, x+20, y, esc(lab)))
		x += 26 + 7*runes(lab)
	}
	return out
}

// depth returns the largest y of any node in any frame.
func (p *picture) depth() int {
	d := 0.0
	for _, q := range p.pos {
		for _, v := range q {
			d = max(d, v.y)
		}
	}
	return int(d)
}

// right returns the right edge of the rightmost node in any frame.
func (p *picture) right() float64 {
	r := 0.0
	for _, q := range p.pos {
		for _, v := range q {
			r = max(r, v.x)
		}
	}
	return r + nodeW/2.0
}

// maxStack returns the deepest stack of all frames.
func (p *picture) maxStack() int {
	m := 0
	for _, f := range p.frames {
		m = max(m, len(f.Stack))
	}
	return m
}

// svgDoc is doc for the algorithm pictures: their size is rounded to
// whole pixels.
func svgDoc(w, h float64, title string, body []string) string {
	parts := []string{
		fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %s %s" width="%s" height="%s" role="img" aria-label="%s">`,
			f0(w), f0(h), f0(w), f0(h), esc(title)),
		"<title>" + esc(title) + "</title>",
		style,
	}
	parts = append(parts, body...)
	parts = append(parts, "</svg>")
	return strings.Join(parts, "\n") + "\n"
}

// f0 formats x rounded to an integer.
func f0(x float64) string { return strconv.FormatFloat(x, 'f', 0, 64) }

// animation returns the animation of trace t: the treap on the left,
// the code panel on the right with a highlight that moves to the
// running lines, the stack below the treap, then the legend and the
// caption of the frame. code is the panel code from panelCode.
func animation(t *trace, code []string) string {
	p := newPicture(t, -1, 40, 96)
	codeX := p.right() + 40
	// wide enough for the longest line: 12.5px monospace is about 7.6px a char
	maxLen := 0
	for _, l := range code {
		maxLen = max(maxLen, runes(l))
	}
	w := codeX + max(470, 22+7.6*float64(maxLen)+24)
	// the stack below the deepest node; the height fits the code panel
	// or the stack, whichever is lower, plus legend and caption
	stackY := p.depth() + 70
	stackH := 18 * (p.maxStack() + 1)
	h := max(64+lineH*len(code)+20, stackY+stackH+20) + 70
	body := []string{fmt.Sprintf(`<text class="tb" x="20" y="28">%s</text>`, esc(t.Title))}
	body = append(body, p.edges()...)
	body = append(body, p.nodesSVG()...)
	body = append(body, p.results()...)

	// code panel and the highlight
	y0 := 64
	body = append(body, fmt.Sprintf(`<rect class="pn" x="%s" y="%d" width="%s" height="%d" rx="6"/>`,
		num(codeX-10), y0-lineH-4, num(w-codeX), lineH*len(code)+16))
	// the highlight: its y and height per frame cover the running lines
	var ys, hs []string
	for _, f := range p.frames {
		a, b := findLines(code, f.Lines[0])
		ys = append(ys, f1(float64(y0-lineH+4+lineH*a)))
		hs = append(hs, f1(float64(lineH*(b-a+1))))
	}
	ya, yan := p.anim("y", ys)
	ha, han := p.anim("height", hs)
	body = append(body, fmt.Sprintf(`<rect class="hl" x="%s" width="%s" rx="3"%s%s>%s%s</rect>`,
		num(codeX-6), num(w-codeX-8), ya, ha, yan, han))
	// line numbers right aligned, then the code
	for i, l := range code {
		body = append(body, fmt.Sprintf(`<text class="tmd" x="%s" y="%d" text-anchor="end">%d</text>`, num(codeX+12), y0+lineH*i, i+1))
		body = append(body, fmt.Sprintf(`<text class="tm" x="%s" y="%d">%s</text>`, num(codeX+22), y0+lineH*i, esc(l)))
	}

	body = append(body, p.stack(20, stackY)...)
	body = append(body, p.legend(20, h-52)...)
	// the caption: one text per frame, with the step number
	n := len(p.frames)
	body = append(body, p.perFrame(func(i int, f frame) []string {
		return []string{fmt.Sprintf(`<text class="t" x="20" y="%d">%d/%d  %s</text>`, h-22, i+1, n, esc(f.Caption))}
	})...)
	return svgDoc(w, float64(h), t.Title+", animated", body)
}

// stepPicture returns the picture of frame i for the step by step
// section: the treap, the stack and the legend. The code and the
// caption are left out; the page shows the code excerpt and the text.
func stepPicture(t *trace, i int) string {
	p := newPicture(t, i, 40, 60)
	w := max(p.right()+30, 560)
	stackY := p.depth() + 30 + 30
	stackH := 18 * (p.maxStack() + 1)
	h := stackY + stackH + 40
	body := p.edges()
	body = append(body, p.nodesSVG()...)
	body = append(body, p.results()...)
	body = append(body, p.stack(20, stackY)...)
	body = append(body, p.legend(20, h-14)...)
	return svgDoc(w, float64(h), fmt.Sprintf("%s, step %d of %d", t.Title, i+1, len(p.frames)), body)
}

// stepCode returns the code excerpt of frame f for the step by step
// section, dedented; "" for a frame on the signature, which needs no
// excerpt. A case line alone says little, so the switch above it is
// added, with "// ..." for the cases in between.
func stepCode(code []string, f frame) string {
	a, b := findLines(code, f.Lines[0])
	if a == 0 {
		return "" // the signature: no excerpt
	}
	lines := slices.Clone(code[a : b+1])
	head := strings.TrimSpace(lines[0])
	if strings.HasPrefix(head, "case ") || head == "default:" {
		// a case alone says little: show the switch above it
		sw := -1
		for i := range a {
			if strings.HasPrefix(strings.TrimSpace(code[i]), "switch ") {
				sw = i
			}
		}
		pre := []string{code[sw]}
		if sw+1 < a {
			pre = append(pre, "    // ...")
		}
		lines = append(pre, lines...)
		ind := strings.Repeat(" ", indent(code[sw]))
		for i := 1; i < len(lines); i++ {
			s := strings.TrimSpace(lines[i])
			if strings.HasPrefix(s, "case ") || strings.HasPrefix(s, "default:") || strings.HasPrefix(s, "// ...") {
				lines[i] = ind + s
			}
		}
	}
	return strings.Join(dedent(lines), "\n")
}
