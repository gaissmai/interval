package main

// Pictures of an algorithm on a treap, from a trace of guide_test.go.
//
// A trace is a list of frames; every frame holds the child pointers, maxHi
// and color of every node, the current nodes, the call stack, the code
// lines that run, and a caption. For every frame this file draws one
// picture with the treap and the call stack, and finds the code of the
// step.
//
// Edges are pointers. A node may have two parents for a moment, e.g. in
// join; it then moves under its new parent at once, and the old pointer
// stretches to it until it changes too.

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

// Geometry of the algorithm pictures.
const (
	stepDX, stepDY = 62, 64 // node distance by sort order, level distance
	nodeW, nodeH   = 54, 34 // node box
	partGap        = 20     // space between the parts of a result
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
	Caption   string               `json:"caption"`   // one line about the step, the alt text of its picture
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
// the "FN code" part of a page, without comments in the code panel beside
// the pictures, and as a short excerpt per step. The trace names the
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
// comment lines and no blank lines that they leave behind, and a long
// signature broken before its writer parameter, so the panel doesn't get
// too wide.
func panelCode(full []string) []string {
	var code []string
	for _, l := range full {
		if strings.HasPrefix(strings.TrimSpace(l), "//") {
			continue
		}
		if l == "" && len(code) > 0 && code[len(code)-1] == "" {
			continue
		}
		code = append(code, strings.ReplaceAll(l, "\t", "    "))
	}
	if runes(code[0]) > 62 && strings.Contains(code[0], " w writer") {
		head, tail, _ := strings.Cut(code[0], " w writer")
		code = append([]string{head, "        w writer" + tail}, code[1:]...)
	}
	return code
}

// findLines returns the first and last index of the code lines that match
// pattern: a unique substring, or substrings of consecutive lines
// separated by newlines. A line with a leading ~ at the end of the pattern
// only helps to find the place, it doesn't belong to the result.
//
// It stops the program unless the pattern matches exactly once, so a
// changed source can't highlight the wrong line. If the match is the first
// line of a signature on two lines, both lines count.
func findLines(code []string, pattern string) (int, int) {
	parts := strings.Split(pattern, "\n")
	running := 0 // the lines without ~
	for i, p := range parts {
		part, context := strings.CutPrefix(p, "~")
		if !context {
			running = i + 1
		}
		parts[i] = strings.TrimSpace(part)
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
	first, lst := hits[0], hits[0]+running-1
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

// ---- drawing ----

// picture draws one frame of a trace: edges, nodes, stack, results and
// legend.
//
// docs/javascripts/steps.js moves the nodes from one picture to the next.
// For that a node carries its id in data-id, and an edge the ids of its two
// nodes in data-from and data-to.
type picture struct {
	t     *trace
	f     frame // the frame to draw
	show  []string
	nh    int
	ids   []string
	all   []map[string]xy // the positions in all frames, for the size
	pos   map[string]xy   // the positions in this frame
	nodes map[string]traceNode
}

// newPicture lays out trace t for frame i with the top left node at
// (x0, y0).
func newPicture(t *trace, i, x0, y0 int) *picture {
	p := &picture{t: t, f: t.Frames[i]}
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
	p.ids, p.all = layout(t, dy)
	for _, pos := range p.all {
		for n, q := range pos {
			pos[n] = xy{float64(x0) + q.x, float64(y0) + q.y}
		}
	}
	p.pos = p.all[i]
	p.nodes = map[string]traceNode{}
	for _, n := range t.Nodes {
		p.nodes[n.ID] = n
	}
	return p
}

// edges returns one line per child pointer, from the bottom of the parent
// to the top of the child.
func (p *picture) edges() []string {
	var out []string
	half := float64(p.nh) / 2
	for _, n := range p.ids {
		for _, c := range p.f.Ptr[n] {
			if c == "" {
				continue
			}
			a, b := p.pos[n], p.pos[c]
			out = append(out, fmt.Sprintf(`<line class="ln" data-from="%s" data-to="%s" x1="%s" y1="%s" x2="%s" y2="%s"/>`,
				n, c, f1(a.x), f1(a.y+half), f1(b.x), f1(b.y-half)))
		}
	}
	return out
}

// nodesSVG returns one group per node, everything in it is relative to the
// center of the node: the box in the color of its role, the blue outline if
// the node is current, its interval, and the prio and maxHi lines that
// trace.Show asks for.
func (p *picture) nodesSVG() []string {
	var out []string
	nhf := float64(p.nh)
	for _, n := range p.ids {
		q, nd := p.pos[n], p.nodes[n]
		g := fmt.Sprintf(`<g data-id="%s" transform="translate(%s,%s)">`, n, f1(q.x), f1(q.y))
		g += fmt.Sprintf(`<rect class="%s" x="%s" y="%s" width="%d" height="%d" rx="6"/>`,
			colorClass[p.f.Color[n]], num(-nodeW/2.0), num(-nhf/2), nodeW, p.nh)
		if slices.Contains(p.f.Cur, n) {
			g += fmt.Sprintf(`<rect class="ac" x="%s" y="%s" width="%d" height="%d" rx="9"/>`,
				num(-nodeW/2.0-4), num(-nhf/2-4), nodeW+8, p.nh+8)
		}
		// the text lines: the interval, then prio and/or maxHi
		ly, py, my := -2, 12, 12
		if len(p.show) > 1 {
			ly, py, my = -9, 5, 18
		}
		g += fmt.Sprintf(`<text class="tn" x="0" y="%d" text-anchor="middle">%s</text>`, ly, nodeLabel(nd.Lo, nd.Hi))
		if slices.Contains(p.show, "prio") {
			g += fmt.Sprintf(`<text class="tx" x="0" y="%d" text-anchor="middle">prio %d</text>`, py, nd.Prio)
		}
		if slices.Contains(p.show, "maxhi") {
			maxHi := "?"
			if !p.f.HideMaxHi {
				maxHi = strconv.Itoa(p.f.MaxHi[n])
			}
			g += fmt.Sprintf(`<text class="tx" x="0" y="%d" text-anchor="middle">maxHi %s</text>`, my, maxHi)
		}
		out = append(out, g+"</g>")
	}
	return out
}

// stack returns the stack at (x, y): a header, then one line per entry,
// each indented a little more.
func (p *picture) stack(x, y int) []string {
	if len(p.f.Stack) == 0 {
		return nil
	}
	out := []string{fmt.Sprintf(`<text class="ts" x="%d" y="%d">%s</text>`, x, y, esc(p.t.StackLabel))}
	for d, s := range p.f.Stack {
		out = append(out, fmt.Sprintf(`<text class="tm" x="%d" y="%d">%s</text>`, x+14*d, y+18*(d+1), esc(s)))
	}
	return out
}

// results returns the labels of the result parts, above their roots.
func (p *picture) results() []string {
	var out []string
	for _, r := range p.f.Result {
		if r[1] != "" {
			q := p.pos[r[1]]
			out = append(out, text(q.x, q.y-float64(p.nh)/2-10, r[0], "tb", "middle"))
		}
	}
	return out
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
	for _, q := range p.all {
		for _, v := range q {
			d = max(d, v.y)
		}
	}
	return int(d)
}

// right returns the right edge of the rightmost node in any frame.
func (p *picture) right() float64 {
	r := 0.0
	for _, q := range p.all {
		for _, v := range q {
			r = max(r, v.x)
		}
	}
	return r + nodeW/2.0
}

// maxStack returns the deepest stack of all frames.
func (p *picture) maxStack() int {
	m := 0
	for _, f := range p.t.Frames {
		m = max(m, len(f.Stack))
	}
	return m
}

// stepPicture returns the picture of frame i for the step by step
// section: the treap, the stack and the legend. All pictures of a trace
// have the same size.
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
	return doc(int(w), h, fmt.Sprintf("%s, step %d of %d", t.Title, i+1, len(t.Frames)), body)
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
