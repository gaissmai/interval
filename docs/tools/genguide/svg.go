package main

// The shared base of all pictures: the CSS style, number formatting, the
// SVG elements, a treap drawn by depth, and number lines. Nothing here
// knows about traces or chapters.

import (
	"fmt"
	"strconv"
	"strings"
)

// The fonts of the style: the system UI font for text, a monospace font
// for code.
const (
	sans = `-apple-system, "Segoe UI", Helvetica, Arial, sans-serif`
	mono = "ui-monospace, SFMono-Regular, Menlo, Consolas, monospace"
)

// style is the CSS block of every picture. It follows the pictures of the
// guide of github.com/gaissmai/bart: GitHub colors, a transparent
// background, and a dark variant via prefers-color-scheme, so a picture
// fits the light and the dark GitHub theme.
//
// The classes by prefix:
//
//	t*   text: .t normal, .ts small, .tx tiny, .tb bold, .tn node label,
//	     .tnh the hi part of a node label, normal weight and gray,
//	     .tac/.th/.tw/.tr bold in blue/green/yellow/red,
//	     .tm code, .tmd line numbers
//	ln*  lines: .ln edge, .lnd dashed, .lnf faint grid line
//	ac*  outlines: .ac blue (the current node), .ach green
//	bx*  boxes: .bx plain, .bxg dashed gray, .bxa blue, .bxh green,
//	     .bxw yellow, .bxr red, .bxp purple
//	hl   the highlight of code lines and query ranges, pn the code panel
const style = `<style>
  .t   { font: 14px ` + sans + `; fill: #1f2328; }
  .ts  { font: 12px ` + sans + `; fill: #59636e; }
  .tx  { font: 11px ` + sans + `; fill: #59636e; }
  .tb  { font: bold 14px ` + sans + `; fill: #1f2328; }
  .tn  { font: bold 13px ` + sans + `; fill: #1f2328; }
  .tnh { font-weight: normal; fill: #59636e; }
  .tac { font: bold 14px ` + sans + `; fill: #0969da; }
  .th  { font: bold 14px ` + sans + `; fill: #1a7f37; }
  .tw  { font: bold 14px ` + sans + `; fill: #9a6700; }
  .tr  { font: bold 14px ` + sans + `; fill: #cf222e; }
  .tm  { font: 12.5px ` + mono + `; fill: #1f2328; white-space: pre; }
  .tmd { font: 12.5px ` + mono + `; fill: #8c959f; }
  .ln  { stroke: #59636e; stroke-width: 1.5; fill: none; }
  .lnd { stroke: #8c959f; stroke-width: 1.2; fill: none; stroke-dasharray: 4 3; }
  .lnf { stroke: #d0d7de; stroke-width: 1; fill: none; }
  .ac  { stroke: #0969da; stroke-width: 2.5; fill: none; }
  .ach { stroke: #1a7f37; stroke-width: 2.5; fill: none; }
  .bx  { fill: #f6f8fa; stroke: #8c959f; stroke-width: 1.2; }
  .bxg { fill: #f6f8fa; stroke: #d0d7de; stroke-width: 1; stroke-dasharray: 3 2; }
  .bxa { fill: #ddf4ff; stroke: #0969da; stroke-width: 1.5; }
  .bxh { fill: #dafbe1; stroke: #1a7f37; stroke-width: 2; }
  .bxw { fill: #fff8c5; stroke: #9a6700; stroke-width: 1.5; }
  .bxr { fill: #ffebe9; stroke: #cf222e; stroke-width: 1.5; }
  .bxp { fill: #fbefff; stroke: #8250df; stroke-width: 1.5; }
  .hl  { fill: #fff8c5; stroke: #d4a72c; stroke-width: 1; }
  .pn  { fill: none; stroke: #d0d7de; stroke-width: 1; }
  .dot { fill: #59636e; }
  .dota { fill: #0969da; }
  .doth { fill: #1a7f37; }
  .gray { opacity: 0.35; }
  @media (prefers-color-scheme: dark) {
    .t, .tb, .tn, .tm { fill: #e6edf3; }
    .ts, .tx, .tmd, .tnh { fill: #9198a1; }
    .tac { fill: #4493f8; }
    .th { fill: #3fb950; }
    .tw { fill: #d29922; }
    .tr { fill: #f85149; }
    .ln { stroke: #9198a1; }
    .lnd { stroke: #6e7681; }
    .lnf { stroke: #3d444d; }
    .ac { stroke: #4493f8; }
    .ach { stroke: #3fb950; }
    .bx { fill: #151b23; stroke: #6e7681; }
    .bxg { fill: #151b23; stroke: #3d444d; }
    .bxa { fill: #0d2a4a; stroke: #4493f8; }
    .bxh { fill: #12361f; stroke: #3fb950; }
    .bxw { fill: #3b2e00; stroke: #d29922; }
    .bxr { fill: #3c1618; stroke: #f85149; }
    .bxp { fill: #2e1f4d; stroke: #a371f7; }
    .hl { fill: #3b2e00; stroke: #9a6700; }
    .pn { stroke: #3d444d; }
    .dot { fill: #9198a1; }
    .dota { fill: #4493f8; }
    .doth { fill: #3fb950; }
  }
</style>`

// esc escapes text for SVG: &, <, >, " and '. The entities are those of
// Python's html.escape, which wrote the first version of the pictures, so
// the output stayed byte for byte the same.
func esc(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&#x27;").Replace(s)
}

// num formats a number for an attribute: an int as is, a float64 as the
// shortest decimal that reads back exactly, with at least one digit after
// the point, e.g. 27 and 27.0, 489.8. The type keeps the distinction
// visible in the output: a size computed from floats stays 730.0.
func num(v any) string {
	switch x := v.(type) {
	case int:
		return strconv.Itoa(x)
	case float64:
		s := strconv.FormatFloat(x, 'f', -1, 64)
		if !strings.Contains(s, ".") {
			s += ".0"
		}
		return s
	}
	panic(fmt.Sprintf("num: %T", v))
}

// f1 formats x with one digit after the point, the format of all
// coordinates.
func f1(x float64) string { return strconv.FormatFloat(x, 'f', 1, 64) }

// doc returns a complete SVG document of size w×h: the title for screen
// readers, the style, the body elements one per line. w and h are int or
// float64, formatted by num.
func doc(w, h any, title string, body []string) string {
	parts := []string{
		fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %s %s" width="%s" height="%s" role="img" aria-label="%s">`,
			num(w), num(h), num(w), num(h), esc(title)),
		"<title>" + esc(title) + "</title>",
		style,
	}
	parts = append(parts, body...)
	parts = append(parts, "</svg>")
	return strings.Join(parts, "\n") + "\n"
}

// text returns a text element at (x, y) with class cls; s is escaped.
// anchor is "start" (or ""), "middle" or "end"; start is the SVG default
// and is left out.
func text(x, y float64, s, cls, anchor string) string {
	a := ""
	if anchor != "" && anchor != "start" {
		a = fmt.Sprintf(` text-anchor="%s"`, anchor)
	}
	return fmt.Sprintf(`<text class="%s" x="%s" y="%s"%s>%s</text>`, cls, f1(x), f1(y), a, esc(s))
}

// rect returns a rectangle with class cls and corner radius rx.
func rect(x, y, w, h float64, cls string, rx int) string {
	return fmt.Sprintf(`<rect class="%s" x="%s" y="%s" width="%s" height="%s" rx="%d"/>`, cls, f1(x), f1(y), f1(w), f1(h), rx)
}

// line returns a line from (x1, y1) to (x2, y2) with class cls.
func line(x1, y1, x2, y2 float64, cls string) string {
	return fmt.Sprintf(`<line class="%s" x1="%s" y1="%s" x2="%s" y2="%s"/>`, cls, f1(x1), f1(y1), f1(x2), f1(y2))
}

// ---- treaps exported by guide_test.go ----

// tnode is a node of a treap as guide_test.go exports it: the interval
// [Lo, Hi], the priority, maxHi of the subtree, and the ids of the
// children ("" for none). The id is "lo,hi".
type tnode struct {
	ID    string `json:"id"`
	Lo    int    `json:"lo"`
	Hi    int    `json:"hi"`
	Prio  int    `json:"prio"`
	MaxHi int    `json:"maxhi"`
	Left  string `json:"left"`
	Right string `json:"right"`
}

// treap is an exported treap: the id of the root and all nodes.
type treap struct {
	Root  string  `json:"root"`
	Nodes []tnode `json:"nodes"` // in sort order
}

// index returns the nodes by id and the ids in sort order.
func (t treap) index() (map[string]*tnode, []string) {
	m := map[string]*tnode{}
	var order []string
	for i := range t.Nodes {
		m[t.Nodes[i].ID] = &t.Nodes[i]
		order = append(order, t.Nodes[i].ID)
	}
	return m, order
}

// nodeLabel returns the markup of the text in a node box: lo in the bold
// of the label, "–hi" in a tspan of class tnh, normal weight and gray.
// lo stands out as the key that orders the tree; hi only decides between
// equal lo. The box shows the state of a node, the label never does, so
// the two don't get in each other's way.
func nodeLabel(lo, hi int) string {
	return fmt.Sprintf(`%d<tspan class="tnh">–%d</tspan>`, lo, hi)
}

// labelText returns a text element of class tn with the label of n.
func labelText(x, y float64, n *tnode) string {
	return fmt.Sprintf(`<text class="tn" x="%s" y="%s" text-anchor="middle">%s</text>`, f1(x), f1(y), nodeLabel(n.Lo, n.Hi))
}

// xy is a position in the picture.
type xy struct{ x, y float64 }

// treapStyle says how drawTreap draws a treap. All fields are optional:
// nw and nh are the size of a node box (default 58×34), sub gives the
// small second line of a node (none if nil), cls the class of its box
// (default bx), edgeCls the class of the edge from parent to child
// (default ln).
type treapStyle struct {
	nw, nh  float64
	sub     func(*tnode) string
	cls     func(id string) string
	edgeCls func(parent, child string) string
}

// drawTreap draws the static treap below root: a node's x is x0 plus dx
// times its index in order, its y is y0 plus dy times its depth. Nodes
// in order but not below root are left out, so several versions of a
// treap can share one x scale (see chapter9). It returns the elements,
// all edges first so the boxes cover their ends, and the positions of
// the nodes.
func drawTreap(root string, nodes map[string]*tnode, order []string, x0, y0, dx, dy float64, st treapStyle) ([]string, map[string]xy) {
	if st.nw == 0 {
		st.nw = 58
	}
	if st.nh == 0 {
		st.nh = 34
	}
	// the depth of every node below root
	dep := map[string]int{}
	var walk func(id string, d int)
	walk = func(id string, d int) {
		if id == "" {
			return
		}
		dep[id] = d
		walk(nodes[id].Left, d+1)
		walk(nodes[id].Right, d+1)
	}
	walk(root, 0)

	// positions; ids keeps the sort order, as maps have none
	pos := map[string]xy{}
	var ids []string // drawn ids in sort order
	for k, id := range order {
		if d, ok := dep[id]; ok {
			pos[id] = xy{x0 + dx*float64(k), y0 + dy*float64(d)}
			ids = append(ids, id)
		}
	}

	var out []string
	for _, id := range ids {
		p := pos[id]
		for _, c := range []string{nodes[id].Left, nodes[id].Right} {
			if c == "" {
				continue
			}
			cp := pos[c]
			ec := "ln"
			if st.edgeCls != nil {
				ec = st.edgeCls(id, c)
			}
			out = append(out, line(p.x, p.y+st.nh/2, cp.x, cp.y-st.nh/2, ec))
		}
	}
	for _, id := range ids {
		p, n := pos[id], nodes[id]
		out = append(out, "<g>")
		cls := "bx"
		if st.cls != nil {
			cls = st.cls(id)
		}
		out = append(out, rect(p.x-st.nw/2, p.y-st.nh/2, st.nw, st.nh, cls, 6))
		if st.sub != nil {
			out = append(out, labelText(p.x, p.y-2, n))
			out = append(out, text(p.x, p.y+12, st.sub(n), "tx", "middle"))
		} else {
			out = append(out, labelText(p.x, p.y+5, n))
		}
		out = append(out, "</g>")
	}
	return out, pos
}

// ---- number lines ----

// axis is a horizontal number line: the values v0 to v1 are drawn from
// x0 to x1. The pictures of chapters 1 and 2 put interval bars above it.
type axis struct{ x0, x1, v0, v1 float64 }

// x returns the x coordinate of value v.
func (a axis) x(v float64) float64 { return a.x0 + (a.x1-a.x0)*(v-a.v0)/(a.v1-a.v0) }

// draw returns the axis line at height y with a tick and a label below
// it for every value in ticks; format gives the label of a value.
func (a axis) draw(y float64, ticks []int, format func(int) string) []string {
	out := []string{line(a.x0, y, a.x1, y, "ln")}
	for _, v := range ticks {
		x := a.x(float64(v))
		out = append(out, line(x, y-4, x, y+4, "ln"))
		out = append(out, text(x, y+18, format(v), "ts", "middle"))
	}
	return out
}

// bar returns a bar of height h centered at y for the inclusive interval
// [lo, hi]: it reaches to the end of the unit hi, so [5, 5] has width one
// unit. A bar is at least 3 pixels wide, to stay visible.
func (a axis) bar(lo, hi int, y, h float64, cls string) []string {
	x1, x2 := a.x(float64(lo)), a.x(float64(hi+1))
	return []string{rect(x1, y-h/2, max(x2-x1, 3), h, cls, 4)}
}
