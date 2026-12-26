package main

// The static pictures of chapters 1 to 5 and 9: everything that is not
// the run of an algorithm. Each picture is one function that builds a
// list of SVG elements with the helpers of svg.go and saves it under
// images/. The pictures of the treaps are drawn from example.json, the
// treap that guide_test.go builds with the real insert, so they always
// show what the code does; the number lines of chapters 1 and 2 show
// fixed examples from the text.
//
//	chapter 1  Ranges-Not-Prefixes.md   ranges-vs-prefixes, range-as-prefixes, questions
//	chapter 2  Sorting-Intervals.md     sort-order, lookup-nested, lookup-overlap
//	chapter 3  Search-Trees-and-...md   bst, bst-sorted
//	chapter 4  Treaps.md                treap-plane, treap-example
//	chapter 5  Augmentation.md          maxhi-example, maxhi-prune, node-layout
//	chapter 9  Persistence-and-...md    persist-insert

import (
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
)

// fl is short for float64; the pictures convert int coordinates a lot.
type fl = float64

// loadTreap reads an exported treap and returns its root, the nodes by
// id, and the ids in sort order.
func loadTreap(path string) (string, map[string]*tnode, []string) {
	var t treap
	readJSON(path, &t)
	nodes, order := t.index()
	return t.Root, nodes, order
}

// ticks lists the tick values of an axis.
func ticks(vs ...int) []int { return vs }

// chapters1to4 draws all pictures of chapters 1 to 4.
func chapters1to4(example string) {
	root, nodes, order := loadTreap(example)
	rangesVsPrefixes()
	rangeAsPrefixes()
	questions()
	chapter2(nodes, order)
	chapter3(nodes, order)
	chapter4(root, nodes, order)
}

// out returns the path of picture name in the image directory.
func out(name string) string { return filepath.Join(images, name) }

// tenNet is the tick label of an address in 10.0.0.0/24; the end of the
// axis, 256, stays unlabeled.
func tenNet(v int) string {
	if v < 256 {
		return fmt.Sprintf("10.0.0.%d", v)
	}
	return ""
}

// bar is one labeled interval bar of a number line.
type bar struct {
	lo, hi   int
	cls, lab string
}

// ---- chapter 1 ----

// rangesVsPrefixes draws prefixes that nest above ranges that overlap.
func rangesVsPrefixes() {
	ax := axis{150, 700, 0, 256}
	b := []string{text(20, 30, "Prefixes nest", "tb", "")}
	y := 56
	for _, r := range []bar{
		{0, 255, "bxa", "10.0.0.0/24"},
		{0, 127, "bxa", "10.0.0.0/25"},
		{64, 95, "bxa", "10.0.0.64/27"},
		{128, 191, "bxa", "10.0.0.128/26"},
		{144, 159, "bxa", "10.0.0.144/28"},
	} {
		b = append(b, ax.bar(r.lo, r.hi, fl(y), 18, r.cls)...)
		b = append(b, text(140, fl(y+4), r.lab, "ts", "end"))
		y += 26
	}
	b = append(b, ax.draw(fl(y+2), ticks(0, 64, 128, 192, 256), tenNet)...)
	y0 := y + 56
	b = append(b, text(20, fl(y0), "Ranges overlap", "tb", ""))
	y = y0 + 26
	for _, r := range []bar{
		{3, 17, "bxw", "build servers"},
		{10, 40, "bxw", "monitoring"},
		{100, 199, "bxw", "DHCP pool"},
		{150, 250, "bxw", "printers"},
	} {
		b = append(b, ax.bar(r.lo, r.hi, fl(y), 18, r.cls)...)
		b = append(b, text(140, fl(y+4), r.lab, "ts", "end"))
		y += 26
	}
	b = append(b, ax.draw(fl(y+2), ticks(0, 64, 128, 192, 256), tenNet)...)
	b = append(b, text(20, fl(y+50), "Two prefixes are disjoint or one contains the other. Two ranges can overlap in part.", "ts", ""))
	save(out("ranges-vs-prefixes.svg"), doc(760, y+62, "Prefixes nest, ranges overlap", b))
}

// rangeAsPrefixes draws the range 10.0.0.6–10.0.0.99 and the six
// prefixes it splits into.
func rangeAsPrefixes() {
	ax := axis{170, 720, 0, 104}
	b := []string{text(20, 30, "The range 10.0.0.6–10.0.0.99 as prefixes", "tb", "")}
	y := 60
	b = append(b, ax.bar(6, 99, fl(y), 20, "bxw")...)
	b = append(b, text(160, fl(y+4), "10.0.0.6–10.0.0.99", "ts", "end"))
	y += 34
	for _, r := range []bar{
		{6, 7, "", "10.0.0.6/31"},
		{8, 15, "", "10.0.0.8/29"},
		{16, 31, "", "10.0.0.16/28"},
		{32, 63, "", "10.0.0.32/27"},
		{64, 95, "", "10.0.0.64/27"},
		{96, 99, "", "10.0.0.96/30"},
	} {
		b = append(b, ax.bar(r.lo, r.hi, fl(y), 18, "bxa")...)
		b = append(b, text(160, fl(y+4), r.lab, "ts", "end"))
		y += 26
	}
	b = append(b, ax.draw(fl(y+2), ticks(0, 16, 32, 48, 64, 80, 96), func(v int) string { return fmt.Sprintf(".%d", v) })...)
	b = append(b, text(20, fl(y+50), "One range, six prefixes. A prefix table returns a piece, not the range.", "ts", ""))
	save(out("range-as-prefixes.svg"), doc(760, y+62, "A range split into six prefixes", b))
}

// questions draws the relations of intervals to a query q = [40, 60]:
// superset, subset, overlapping, before and after. The column of q is
// highlighted behind the bars.
func questions() {
	ax := axis{180, 700, 0, 100}
	b := []string{text(20, 30, "The questions for a query q = [40, 60]", "tb", "")}
	qx1, qx2 := ax.x(40), ax.x(61)
	type row struct {
		lo, hi          int
		cls, what, name string
	}
	top := 52
	y := top + 14
	for _, r := range []row{
		{30, 70, "bxa", "covers q", "superset"},
		{40, 60, "bxh", "q itself", "superset and subset"},
		{45, 55, "bxp", "covered by q", "subset"},
		{20, 50, "bxw", "overlaps q in part", "overlapping"},
		{55, 80, "bxw", "overlaps q in part", "overlapping"},
		{5, 25, "bx", "ends before q starts", "before"},
		{75, 95, "bx", "starts after q ends", "after"},
	} {
		b = append(b, ax.bar(r.lo, r.hi, fl(y), 18, r.cls)...)
		b = append(b, text(170, fl(y+4), fmt.Sprintf("[%d, %d]", r.lo, r.hi), "ts", "end"))
		if r.hi < 90 {
			b = append(b, text(ax.x(fl(r.hi+1))+8, fl(y+4), r.name, "tn", "start"))
		} else {
			b = append(b, text(ax.x(fl(r.lo))-8, fl(y+4), r.name, "tn", "end"))
		}
		y += 30
	}
	b = slices.Insert(b, 1, rect(qx1, fl(top), qx2-qx1, fl(y-top-6), "hl", 2))
	b = append(b, ax.draw(fl(y+2), ticks(0, 20, 40, 60, 80, 100), strconv.Itoa)...)
	b = append(b, text(20, fl(y+48), "All of the first five overlap q. Supersets and subsets are the special cases.", "ts", ""))
	save(out("questions.svg"), doc(760, y+60, "Supersets, subsets, overlapping, before and after", b))
}

// ---- chapter 2 ----

// ival is an interval of a number line.
type ival struct{ lo, hi int }

// sortOrder draws the example intervals in sort order, numbered.
func sortOrder(nodes map[string]*tnode, order []string) {
	ax := axis{150, 700, 0, 100}
	b := []string{text(20, 30, "The example intervals in sort order: lo ascending, hi descending", "tb", "")}
	y := 62
	for k, id := range order {
		n := nodes[id]
		b = append(b, ax.bar(n.Lo, n.Hi, fl(y), 18, "bxa")...)
		b = append(b, text(30, fl(y+4), fmt.Sprintf("%d.", k+1), "ts", ""))
		b = append(b, text(140, fl(y+4), fmt.Sprintf("[%d, %d]", n.Lo, n.Hi), "tm", "end"))
		y += 26
	}
	b = append(b, ax.draw(fl(y+2), ticks(0, 20, 40, 60, 80, 100), strconv.Itoa)...)
	b = append(b, text(20, fl(y+48), "An interval comes before the intervals it covers: [0, 30] before [5, 20] before [10, 15].", "ts", ""))
	save(out("sort-order.svg"), doc(760, y+60, "The example intervals in sort order", b))
}

// covering draws items, intervals in sort order, against a query q. The
// intervals that cover q are blue; the first is tagged as the answer of
// LookupOuter, the last, in green, as the answer of Lookup. A tag goes
// right of its bar, or inside the bar if there is no room.
func covering(name, title string, items []ival, q ival, note string) {
	ax := axis{150, 700, 0, 100}
	b := []string{text(20, 30, title, "tb", "")}
	var cov []ival
	for _, it := range items {
		if it.lo <= q.lo && q.hi <= it.hi {
			cov = append(cov, it)
		}
	}
	top := 52
	y := top + 14
	for k, it := range items {
		c, tag := "bx", ""
		if slices.Contains(cov, it) {
			c = "bxa"
			if it == cov[0] {
				tag = "first covering: LookupOuter"
			}
			if it == cov[len(cov)-1] {
				c, tag = "bxh", "last covering: Lookup"
			}
			if cov[0] == it && cov[len(cov)-1] == it {
				tag = "Lookup and LookupOuter"
			}
		}
		b = append(b, ax.bar(it.lo, it.hi, fl(y), 18, c)...)
		b = append(b, text(30, fl(y+4), fmt.Sprintf("%d.", k+1), "ts", ""))
		b = append(b, text(140, fl(y+4), fmt.Sprintf("[%d, %d]", it.lo, it.hi), "tm", "end"))
		if tag != "" {
			x := ax.x(fl(it.hi+1)) + 8
			if x > 560 {
				x = max(ax.x(fl(it.lo)), ax.x(fl(q.hi+1))) + 12 // inside the bar, right of q
			}
			b = append(b, text(x, fl(y+4), tag, "tn", ""))
		}
		y += 26
	}
	qx1, qx2 := ax.x(fl(q.lo)), ax.x(fl(q.hi+1))
	b = slices.Insert(b, 1, rect(qx1, fl(top), qx2-qx1, fl(y-top-8), "hl", 2))
	b = append(b, text((qx1+qx2)/2, fl(top-6), fmt.Sprintf("q = [%d, %d]", q.lo, q.hi), "ts", "middle"))
	b = append(b, ax.draw(fl(y+2), ticks(0, 20, 40, 60, 80, 100), strconv.Itoa)...)
	b = append(b, text(20, fl(y+48), note, "ts", ""))
	save(out(name+".svg"), doc(760, y+60, title, b))
}

// chapter2 draws the sort order and the two lookup pictures: nested
// intervals from the example, and two overlapping intervals where the
// last covering one is not the shortest.
func chapter2(nodes map[string]*tnode, order []string) {
	sortOrder(nodes, order)
	var ex []ival
	for _, id := range order {
		ex = append(ex, ival{nodes[id].Lo, nodes[id].Hi})
	}
	covering("lookup-nested", "Nested intervals: the last covering one is the smallest", ex, ival{12, 14},
		"For nested intervals, like prefixes, the most specific is the smallest covering interval.")
	covering("lookup-overlap", "Overlapping intervals: the last covering one in sort order",
		[]ival{{1, 7}, {4, 100}}, ival{5, 6},
		"[4, 100] starts later than [1, 7], so it is the most specific, although it is longer.")
}

// ---- chapter 3 ----

// cmpIval compares [lo1, hi1] and [lo2, hi2] in sort order: < 0, 0 or > 0.
func cmpIval(lo1, hi1, lo2, hi2 int) int {
	switch {
	case lo1 != lo2:
		return lo1 - lo2
	default:
		return hi2 - hi1
	}
}

// chapter3 draws the example keys as a balanced search tree with the
// path of a search for [45, 95], and as the list that sorted inserts
// make of an unbalanced tree.
func chapter3(nodes map[string]*tnode, order []string) {
	// a perfectly balanced search tree over the ids in sort order
	nd := map[string]*tnode{}
	for _, id := range order {
		nd[id] = &tnode{ID: id, Lo: nodes[id].Lo, Hi: nodes[id].Hi}
	}
	var build func(a, b int) string
	build = func(a, b int) string {
		if a >= b {
			return ""
		}
		m := (a + b) / 2
		nd[order[m]].Left = build(a, m)
		nd[order[m]].Right = build(m+1, b)
		return order[m]
	}
	r := build(0, len(order))

	const key = "45,95"
	path := map[string]bool{}
	for i := r; i != ""; {
		path[i] = true
		n := nd[i]
		c := cmpIval(45, 95, n.Lo, n.Hi)
		switch {
		case c < 0:
			i = n.Left
		case c > 0:
			i = n.Right
		default:
			i = "" // found
		}
	}
	els, _ := drawTreap(r, nd, order, 50, 70, 74, 66, treapStyle{
		cls: func(i string) string {
			switch {
			case i == key:
				return "bxh"
			case path[i]:
				return "bxa"
			}
			return "bx"
		},
		edgeCls: func(p, c string) string {
			if path[p] && path[c] {
				return "ac"
			}
			return "ln"
		},
	})
	b := append([]string{text(20, 30, "A balanced search tree: the search for [45, 95] visits 4 nodes", "tb", "")}, els...)
	save(out("bst.svg"), doc(700, 320, "A balanced binary search tree with a search path", b))

	// sorted inserts: a chain to the right
	chain := map[string]*tnode{}
	for k, id := range order {
		n := &tnode{ID: id, Lo: nodes[id].Lo, Hi: nodes[id].Hi}
		if k+1 < len(order) {
			n.Right = order[k+1]
		}
		chain[id] = n
	}
	ki := slices.Index(order, key)
	els, _ = drawTreap(order[0], chain, order, 50, 70, 74, 40, treapStyle{
		cls: func(i string) string {
			switch {
			case i == key:
				return "bxh"
			case slices.Index(order, i) < ki:
				return "bxa"
			}
			return "bx"
		},
		edgeCls: func(p, c string) string {
			if slices.Index(order, c) <= ki {
				return "ac"
			}
			return "ln"
		},
	})
	b = append([]string{text(20, 30, "The same keys inserted in sort order: a list, the search for [45, 95] visits 6 nodes", "tb", "")}, els...)
	save(out("bst-sorted.svg"), doc(700, 70+40*8+40, "A search tree built from sorted input degenerates into a list", b))
}

// ---- chapter 4 ----

// chapter4 draws the example treap twice: in the plane of sort order
// and priority, where the heap order is visible as height, and as a
// tree with the priorities in the boxes.
func chapter4(root string, nodes map[string]*tnode, order []string) {
	// the treap in the plane: x = sort order, y = priority
	const W, H, X0, DX = 760, 470, 110, 74
	Y := func(p int) fl { return 420 - 3.6*fl(p) } // priority 0..100 to y
	b := []string{text(20, 30, "The example treap in the plane: sort order to the right, priority upwards", "tb", "")}
	b = append(b, line(70, Y(0), 70, Y(100), "ln"))
	for p := 0; p <= 100; p += 20 {
		b = append(b, line(66, Y(p), 70, Y(p), "ln"))
		b = append(b, text(60, Y(p)+4, strconv.Itoa(p), "ts", "end"))
		b = append(b, line(72, Y(p), W-20, Y(p), "lnf"))
	}
	b = append(b, text(26, Y(100)-16, "priority", "ts", ""))
	pos := map[string]xy{}
	for k, id := range order {
		pos[id] = xy{fl(X0 + DX*k), Y(nodes[id].Prio)}
	}
	const nh = 30.0
	for _, id := range order {
		p := pos[id]
		for _, c := range []string{nodes[id].Left, nodes[id].Right} {
			if c != "" {
				cp := pos[c]
				b = append(b, line(p.x, p.y+nh/2, cp.x, cp.y-nh/2, "ln"))
			}
		}
	}
	for k, id := range order {
		p, n := pos[id], nodes[id]
		b = append(b, line(p.x, p.y+nh/2, p.x, Y(0), "lnd"))
		cls := "bx"
		if id == root {
			cls = "bxa"
		}
		b = append(b, rect(p.x-29, p.y-nh/2, 58, nh, cls, 6))
		b = append(b, labelText(p.x, p.y+5, n))
		b = append(b, text(p.x, Y(0)+18, fmt.Sprintf("%d.", k+1), "ts", "middle"))
	}
	b = append(b, text(X0+DX*4, Y(0)+40, "sort order →", "ts", "middle"))
	save(out("treap-plane.svg"), doc(W, H+10, "A treap drawn in the plane of sort order and priority", b))

	els, _ := drawTreap(root, nodes, order, 50, 70, 74, 66, treapStyle{
		sub: func(n *tnode) string { return fmt.Sprintf("prio %d", n.Prio) },
		cls: func(i string) string {
			if i == root {
				return "bxa"
			}
			return "bx"
		},
	})
	b = append([]string{text(20, 30, "The example treap: a search tree by interval, a heap by priority", "tb", "")}, els...)
	save(out("treap-example.svg"), doc(700, 320, "The example treap with its priorities", b))
}

// ---- chapter 5 ----

// chapter5 draws the example treap with maxHi, the subtrees that maxHi
// lets a query skip, and the memory layout of a node.
func chapter5(example string) {
	root, nodes, order := loadTreap(example)
	maxhi := func(n *tnode) string { return fmt.Sprintf("maxHi %d", n.MaxHi) }

	// the example treap with maxHi
	els, _ := drawTreap(root, nodes, order, 50, 70, 74, 66, treapStyle{sub: maxhi})
	b := append([]string{text(20, 30, "The example treap with maxHi, the largest hi in each subtree", "tb", "")}, els...)
	save(out("maxhi-example.svg"), doc(700, 320, "The example treap with maxHi", b))

	// the subtrees that can't reach hi = 93
	const HI = 93
	skip := map[string]bool{}
	var mark func(i string, inside bool)
	mark = func(i string, inside bool) {
		if i == "" {
			return
		}
		n := nodes[i]
		inside = inside || n.MaxHi < HI
		if inside {
			skip[i] = true
		}
		mark(n.Left, inside)
		mark(n.Right, inside)
	}
	mark(root, false)
	var tops []string
	for _, i := range order {
		if !skip[i] {
			continue
		}
		top := true
		for p := range skip {
			if nodes[p].Left == i || nodes[p].Right == i {
				top = false
			}
		}
		if top {
			tops = append(tops, i)
		}
	}
	els, pos := drawTreap(root, nodes, order, 50, 70, 74, 66, treapStyle{
		sub: maxhi,
		cls: func(i string) string {
			if skip[i] {
				return "bxg"
			}
			return "bx"
		},
	})
	b = append([]string{text(20, 30, fmt.Sprintf("For any query that must reach %d: the dashed subtrees can be skipped", HI), "tb", "")}, els...)
	for _, i := range tops {
		p := pos[i]
		b = append(b, text(p.x, p.y+34, fmt.Sprintf("%d < %d", nodes[i].MaxHi, HI), "tr", "middle"))
	}
	save(out("maxhi-prune.svg"), doc(700, 330, "Subtrees skipped by maxHi", b))

	// the memory layout of a node
	type field struct {
		name string
		size int
	}
	const X0, S, Y = 20, 8.5, 60
	b = []string{text(20, 30, "A node with a pointer as item: 80 bytes", "tb", "")}
	x := fl(X0)
	for _, f := range []field{{"left", 8}, {"right", 8}, {"lo", 16}, {"hi", 16}, {"maxHi", 16}, {"prio", 4}, {"count", 4}, {"item", 8}} {
		cls := "bx"
		switch f.name {
		case "maxHi", "count":
			cls = "bxa"
		case "item":
			cls = "bxw"
		}
		w := fl(f.size) * S
		b = append(b, rect(x, Y, w, 40, cls, 3))
		tc := "tx"
		if f.size > 4 {
			tc = "tn"
		}
		b = append(b, text(x+w/2, Y+25, f.name, tc, "middle"))
		b = append(b, text(x+w/2, Y+58, strconv.Itoa(f.size), "ts", "middle"))
		x += w
	}
	b = append(b, text(20, Y+90, "Blue: the augmentation. count fills the 4 bytes after prio that alignment would waste.", "ts", ""))
	save(out("node-layout.svg"), doc(x+30, Y+104, "The memory layout of a node", b))
}

// ---- chapter 9 ----

// chapter9 draws a persistent insert: the old version above the new
// one, both on the x scale of the new one. The colors in the new version
// say which nodes were copied, which is new, and which are shared with
// the old version.
func chapter9(persist string) {
	var d struct {
		Kind map[string]string `json:"kind"`
		New  treap             `json:"new"`
		Old  treap             `json:"old"`
	}
	readJSON(persist, &d)
	prio := func(n *tnode) string { return fmt.Sprintf("prio %d", n.Prio) }

	// both versions on the same x scale, by the sort order of all intervals
	nNew, oNew := d.New.index()
	nOld, _ := d.Old.index()
	const DX, X0 = 60, 40
	b := []string{text(20, 30, "A persistent insert of [60, 65] copies one path", "tb", "")}

	b = append(b, text(20, 62, "old version", "ts", ""))
	var oOld []string
	for _, i := range oNew {
		if _, ok := nOld[i]; ok {
			oOld = append(oOld, i)
		}
	}
	els, _ := drawTreap(d.Old.Root, nOld, oOld, X0, 90, DX, 58, treapStyle{nw: 52, sub: prio})
	b = append(b, els...)

	const Y1 = 90 + 58*4 + 50
	b = append(b, text(20, Y1-28, "new version", "ts", ""))
	cls := func(i string) string {
		switch d.Kind[i] {
		case "copy":
			return "bxa"
		case "new":
			return "bxh"
		}
		return "bxg"
	}
	els, _ = drawTreap(d.New.Root, nNew, oNew, X0, Y1, DX, 58, treapStyle{nw: 52, sub: prio, cls: cls})
	b = append(b, els...)
	y := Y1 + 58*5 + 10
	for _, l := range [][2]string{
		{"bxa", "copied: the path of the insert"},
		{"bxh", "the new node"},
		{"bxg", "shared: the very nodes of the old version"},
	} {
		b = append(b, fmt.Sprintf(`<rect class="%s" x="20" y="%d" width="14" height="14" rx="3"/>`, l[0], y-12))
		b = append(b, text(40, fl(y), l[1], "ts", ""))
		y += 22
	}
	save(out("persist-insert.svg"), doc(X0+DX*len(oNew)+20, y+4, "Path copying: a persistent insert copies one path", b))
}
