package interval

// The pictures of the guide in docs/ are drawn from the real code: this
// file exports the example treaps and the traces of the algorithms as
// JSON, and docs/tools/genguide renders them, see docs/tools/README.md:
//
//	mkdir -p /tmp/guide
//	GUIDE_OUT=/tmp/guide go test -count=1 -run TestGuide .
//	(cd docs && go run ./tools/genguide /tmp/guide ..)
//
// A cached test writes no files, hence -count=1.
//
// Without GUIDE_OUT the tests still run their checks and skip only the
// export, so every go test notices if a copy gives another result.
//
// The treaps are built by the real insert, with fixed priorities instead
// of the hashes, so the pictures don't depend on the random seed.
//
// A trace is recorded by a copy of the algorithm that takes a snapshot at
// every step. Every test checks that the copy gives the same result as the
// real algorithm: the same treaps, for lookup the same node. The steps in
// between are not compared. After a change in split, join, lookup or build
// compare the copy with it, and generate the pictures and pages anew.

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"testing"
)

type guideNodeT = node[struct{}]

type guideSpec struct {
	lo, hi uint64
	prio   uint32
}

// guideExample is the example treap of the guide: nine intervals with small
// priorities for readability.
var guideExample = []guideSpec{
	{0, 30, 80},
	{5, 20, 60},
	{10, 15, 35},
	{22, 40, 90},
	{25, 30, 30},
	{45, 95, 50},
	{50, 55, 20},
	{70, 90, 70},
	{72, 75, 40},
}

func guideLeaf(s guideSpec) *guideNodeT {
	n := newNode(Uint128{0, s.lo}, Uint128{0, s.hi}, struct{}{})
	n.prio = s.prio
	return n
}

// guideBuild inserts the specs one by one and returns the root and all nodes.
func guideBuild(specs []guideSpec) (*guideNodeT, []*guideNodeT) {
	var root *guideNodeT
	var all []*guideNodeT
	for _, s := range specs {
		n := guideLeaf(s)
		all = append(all, n)
		root = insert(root, n, writer[struct{}]{})
	}
	return root, all
}

func guideID(n *guideNodeT) string {
	if n == nil {
		return ""
	}
	return fmt.Sprintf("%d,%d", n.lo.Lo, n.hi.Lo)
}

func guideKey(n *guideNodeT) string {
	if n == nil {
		return "nil"
	}
	return fmt.Sprintf("[%d, %d]", n.lo.Lo, n.hi.Lo)
}

// guideShape is a canonical text of a treap, to compare two treaps.
func guideShape(n *guideNodeT) string {
	if n == nil {
		return "."
	}
	return fmt.Sprintf("(%s %s p%d m%d c%d %s)", guideShape(n.left), guideID(n), n.prio, n.maxHi.Lo, n.count, guideShape(n.right))
}

func guideWrite(t *testing.T, name string, v any) {
	t.Helper()
	dir := os.Getenv("GUIDE_OUT")
	if dir == "" {
		t.Skip("GUIDE_OUT not set")
	}
	b, err := json.MarshalIndent(v, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), b, 0o644); err != nil {
		t.Fatal(err)
	}
}

// ---- export of a treap ----

type guideNodeJSON struct {
	ID    string `json:"id"`
	Lo    uint64 `json:"lo"`
	Hi    uint64 `json:"hi"`
	Prio  uint32 `json:"prio"`
	MaxHi uint64 `json:"maxhi"`
	Count uint32 `json:"count"`
	Left  string `json:"left"`
	Right string `json:"right"`
}

func guideNodes(root *guideNodeT) (out []guideNodeJSON) {
	var walk func(n *guideNodeT)
	walk = func(n *guideNodeT) {
		if n == nil {
			return
		}
		walk(n.left)
		out = append(out, guideNodeJSON{guideID(n), n.lo.Lo, n.hi.Lo, n.prio, n.maxHi.Lo, n.count, guideID(n.left), guideID(n.right)})
		walk(n.right)
	}
	walk(root)
	return out
}

func TestGuideExample(t *testing.T) {
	root, _ := guideBuild(guideExample)

	// the shape must not depend on the order of the inserts
	rev := make([]guideSpec, len(guideExample))
	for i, s := range guideExample {
		rev[len(rev)-1-i] = s
	}
	r2, _ := guideBuild(rev)
	if guideShape(root) != guideShape(r2) {
		t.Fatal("shape depends on the insert order")
	}

	guideWrite(t, "example.json", map[string]any{"root": guideID(root), "nodes": guideNodes(root)})
}

// ---- traces ----

type guideFrame struct {
	Lines   []string             `json:"lines"`   // code lines to highlight, unique substrings
	Cur     []string             `json:"cur"`     // the current nodes
	Stack   []string             `json:"stack"`   // call stack, outermost first
	Ptr     map[string][2]string `json:"ptr"`     // left and right child per node
	MaxHi   map[string]uint64    `json:"maxhi"`   // maxHi per node
	Color   map[string]string    `json:"color"`   // color per node
	Caption string               `json:"caption"` // one line about the step
	Result  [][2]string          `json:"result,omitempty"`
	Park    []string             `json:"park,omitempty"` // nodes drawn below the treap

	// HideMaxHi: maxHi is not computed yet in this frame, the pictures
	// show it as unknown
	HideMaxHi bool `json:"hidemaxhi,omitempty"`
}

type guideTracer struct {
	fn         string   // the traced function
	stackLabel string   // heading of the stack, default "call stack"
	show       []string // what the boxes show: "maxhi" (default), "prio"
	all        []*guideNodeT
	stack      []string
	color      map[string]string
	frames     []guideFrame
}

func (t *guideTracer) snap(caption string, lines string, cur ...*guideNodeT) {
	f := guideFrame{
		Lines:   []string{lines},
		Stack:   append([]string(nil), t.stack...),
		Ptr:     map[string][2]string{},
		MaxHi:   map[string]uint64{},
		Color:   map[string]string{},
		Caption: caption,
	}
	for _, n := range cur {
		if n != nil {
			f.Cur = append(f.Cur, guideID(n))
		}
	}
	for _, n := range t.all {
		f.Ptr[guideID(n)] = [2]string{guideID(n.left), guideID(n.right)}
		f.MaxHi[guideID(n)] = n.maxHi.Lo
	}
	maps.Copy(f.Color, t.color)
	t.frames = append(t.frames, f)
}

func (t *guideTracer) paint(n *guideNodeT, c string) {
	if n == nil {
		return
	}
	t.color[guideID(n)] = c
	t.paint(n.left, c)
	t.paint(n.right, c)
}

// stale describes maxHi of n after a change of its children, before recalc.
func stale(n *guideNodeT) string {
	c := *n
	c.recalc()
	if c.maxHi == n.maxHi {
		return fmt.Sprintf("its maxHi %d is still right", n.maxHi.Lo)
	}
	return fmt.Sprintf("its maxHi %d is out of date now", n.maxHi.Lo)
}

// recalced describes maxHi of n after recalc, old is the value before.
func recalced(n *guideNodeT, old uint64) string {
	if n.maxHi.Lo == old {
		return fmt.Sprintf("recalc keeps maxHi of %s at %d", guideKey(n), old)
	}
	return fmt.Sprintf("recalc sets maxHi of %s to %d", guideKey(n), n.maxHi.Lo)
}

func (t *guideTracer) push(call string) { t.stack = append(t.stack, call) }
func (t *guideTracer) pop()             { t.stack = t.stack[:len(t.stack)-1] }

func (t *guideTracer) write(tb *testing.T, name string, legend [][2]string, title string) {
	guideWrite(tb, name, map[string]any{
		"fn":         t.fn,
		"stacklabel": t.stackLabel,
		"show":       t.show,
		"title":      title,
		"legend":     legend,
		"nodes": func() (ns []map[string]any) {
			for _, n := range t.all {
				ns = append(ns, map[string]any{"id": guideID(n), "lo": n.lo.Lo, "hi": n.hi.Lo, "prio": n.prio})
			}
			return
		}(),
		"frames": t.frames,
	})
}

// ---- split ----

// traceSplit is split with snapshots, in place.
func (t *guideTracer) traceSplit(n *guideNodeT, lo, hi Uint128) (left, mid, right *guideNodeT) {
	if n == nil {
		return nil, nil, nil
	}
	t.push(fmt.Sprintf("split(n = %s)", guideKey(n)))
	defer t.pop()

	k := fmt.Sprintf("[%d, %d]", lo.Lo, hi.Lo)
	switch c := cmpKey(n.lo, n.hi, lo, hi); {
	case c < 0:
		t.paint(n, "before")
		t.paint(n.right, "")
		t.snap(fmt.Sprintf("%s sorts before the key %s: it stays in the left part, with its left subtree", guideKey(n), k),
			"case c < 0:", n)
		t.snap(fmt.Sprintf("the cut runs through the right subtree of %s: split it", guideKey(n)),
			"left, mid, right = split(n.right, lo, hi, w)", n.right)
		left, mid, right = t.traceSplit(n.right, lo, hi)
		n.right = left
		t.snap(fmt.Sprintf("the part before the key becomes the new right child of %s, %s", guideKey(n), stale(n)),
			"n.right = left", n)
		old := n.maxHi.Lo
		n.recalc()
		t.snap(recalced(n, old)+", return it as the left part",
			"n.recalc()\nreturn n, mid, right", n)
		return n, mid, right
	case c > 0:
		t.paint(n, "after")
		t.paint(n.left, "")
		t.snap(fmt.Sprintf("%s sorts after the key %s: it stays in the right part, with its right subtree", guideKey(n), k),
			"case c > 0:", n)
		t.snap(fmt.Sprintf("the cut runs through the left subtree of %s: split it", guideKey(n)),
			"left, mid, right = split(n.left, lo, hi, w)", n.left)
		left, mid, right = t.traceSplit(n.left, lo, hi)
		n.left = right
		t.snap(fmt.Sprintf("the part after the key becomes the new left child of %s, %s", guideKey(n), stale(n)),
			"n.left = right", n)
		old := n.maxHi.Lo
		n.recalc()
		t.snap(recalced(n, old)+", return it as the right part",
			"n.recalc()\nreturn left, mid, n", n)
		return left, mid, n
	default:
		t.color[guideID(n)] = "mid"
		t.paint(n.left, "before")
		t.paint(n.right, "after")
		t.snap(fmt.Sprintf("%s is the key: its left subtree is all before, its right subtree all after it", guideKey(n)),
			"default:", n)
		left, right = n.left, n.right
		n.left, n.right = nil, nil
		t.snap("cut the key node loose, its subtrees are the two parts",
			"left, right = n.left, n.right\nn.left, n.right = nil, nil", n)
		n.recalc()
		t.snap("recalc: maxHi of the lone key node is its own hi; return the three parts",
			"n.recalc()\nreturn left, n, right", n)
		return left, n, right
	}
}

var guideSplitKey = [2]uint64{45, 95}

func TestGuideSplit(t *testing.T) {
	lo, hi := Uint128{0, guideSplitKey[0]}, Uint128{0, guideSplitKey[1]}

	root, _ := guideBuild(guideExample)
	wl, wm, wr := split(root, lo, hi, writer[struct{}]{})

	root, all := guideBuild(guideExample)
	tr := &guideTracer{fn: "split", all: all, color: map[string]string{}}
	tr.snap(fmt.Sprintf("split the treap at the key [%d, %d]", lo.Lo, hi.Lo), "func split", root)
	l, m, r := tr.traceSplit(root, lo, hi)
	tr.snap("the result: everything before the key, the key, everything after it", "func split")
	tr.frames[len(tr.frames)-1].Result = [][2]string{{"left", guideID(l)}, {"mid", guideID(m)}, {"right", guideID(r)}}

	if guideShape(l) != guideShape(wl) || guideShape(m) != guideShape(wm) || guideShape(r) != guideShape(wr) {
		t.Fatalf("traced split differs from split:\n%s %s %s\n%s %s %s",
			guideShape(l), guideShape(m), guideShape(r), guideShape(wl), guideShape(wm), guideShape(wr))
	}
	tr.write(t, "split.json", [][2]string{{"before", "before the key"}, {"mid", "the key"}, {"after", "after the key"}},
		fmt.Sprintf("split(n, lo, hi) with the key [%d, %d]", lo.Lo, hi.Lo))
}

// ---- join ----

// traceJoin is join with snapshots, in place.
func (t *guideTracer) traceJoin(a, b *guideNodeT) *guideNodeT {
	t.push(fmt.Sprintf("join(a = %s, b = %s)", guideKey(a), guideKey(b)))
	defer t.pop()

	if a == nil {
		t.snap(fmt.Sprintf("a is empty: the result is b, %s", guideKey(b)), "if a == nil {\nreturn b", b)
		return b
	}
	if b == nil {
		t.snap(fmt.Sprintf("b is empty: the result is a, %s", guideKey(a)), "if b == nil {\nreturn a", a)
		return a
	}

	if above(a, b) {
		t.snap(fmt.Sprintf("%s has the higher priority, %d > %d: it is the root of the result", guideKey(a), a.prio, b.prio),
			"if above(a, b) {", a, b)
		t.snap(fmt.Sprintf("b sorts after a and its left subtree: join b with the right subtree of %s", guideKey(a)),
			"a.right = join(a.right, b, w)", a.right, b)
		r := t.traceJoin(a.right, b)
		a.right = r
		t.snap(fmt.Sprintf("the joined treap becomes the right child of %s, %s", guideKey(a), stale(a)),
			"a.right = join(a.right, b, w)", a)
		old := a.maxHi.Lo
		a.recalc()
		t.snap(recalced(a, old)+", return it",
			"a.recalc()\nreturn a", a)
		return a
	}

	t.snap(fmt.Sprintf("%s has the higher priority, %d > %d: it is the root of the result", guideKey(b), b.prio, a.prio),
		"if above(a, b) {", a, b)
	t.snap(fmt.Sprintf("a sorts before b and its right subtree: join a with the left subtree of %s", guideKey(b)),
		"b.left = join(a, b.left, w)", a, b.left)
	l := t.traceJoin(a, b.left)
	b.left = l
	t.snap(fmt.Sprintf("the joined treap becomes the left child of %s, %s", guideKey(b), stale(b)),
		"b.left = join(a, b.left, w)", b)
	old := b.maxHi.Lo
	b.recalc()
	t.snap(recalced(b, old)+", return it",
		"b.recalc()\nreturn b", b)
	return b
}

func TestGuideJoin(t *testing.T) {
	key := func() (Uint128, Uint128) { return Uint128{0, guideSplitKey[0]}, Uint128{0, guideSplitKey[1]} }

	// the parts of the split, joined again without the key
	root, _ := guideBuild(guideExample)
	lo, hi := key()
	wl, _, wr := split(root, lo, hi, writer[struct{}]{})
	want := join(wl, wr, writer[struct{}]{})

	root, all := guideBuild(guideExample)
	l, m, r := split(root, lo, hi, writer[struct{}]{})
	var rest []*guideNodeT
	for _, n := range all {
		if n != m {
			rest = append(rest, n)
		}
	}
	tr := &guideTracer{fn: "join", show: []string{"prio", "maxhi"}, all: rest, color: map[string]string{}}
	tr.paint(l, "before")
	tr.paint(r, "after")
	tr.snap(fmt.Sprintf("join a = %s and b = %s, all of a sorts before all of b", guideKey(l), guideKey(r)), "func join", l, r)
	got := tr.traceJoin(l, r)
	tr.snap("the result: one treap, in search tree order and in heap order", "func join")
	tr.frames[len(tr.frames)-1].Result = [][2]string{{"result", guideID(got)}}

	if guideShape(got) != guideShape(want) {
		t.Fatalf("traced join differs from join:\n%s\n%s", guideShape(got), guideShape(want))
	}
	tr.write(t, "join.json", [][2]string{{"before", "treap a"}, {"after", "treap b"}},
		"join(a, b), the parts of the split without the key")
}

// ---- lookup ----

// traceLookup is lookup with snapshots; it marks the visited nodes, the
// subtrees skipped by maxHi, and the result.
func (t *guideTracer) traceLookup(n *guideNodeT, lo, hi Uint128) *guideNodeT {
	t.push(fmt.Sprintf("lookup(n = %s)", guideKey(n)))
	defer t.pop()
	for n != nil {
		t.color[guideID(n)] = "before"
		if less(n.maxHi, hi) {
			t.paint(n, "skip")
			t.snap(fmt.Sprintf("maxHi of %s is %d < %d: no interval in this subtree reaches %d, skip it", guideKey(n), n.maxHi.Lo, hi.Lo, hi.Lo),
				"if less(n.maxHi, hi) {\nreturn nil", n)
			return nil
		}
		t.snap(fmt.Sprintf("maxHi of %s is %d >= %d: an interval below may cover q", guideKey(n), n.maxHi.Lo, hi.Lo),
			"if less(n.maxHi, hi) {", n)

		c := cmpKey(n.lo, n.hi, lo, hi)
		if c > 0 {
			t.snap(fmt.Sprintf("%s sorts after q: it and its right subtree can't cover q, go left", guideKey(n)),
				"if c > 0 {", n)
			n = n.left
			continue
		}
		if c == 0 {
			t.color[guideID(n)] = "mid"
			t.snap(fmt.Sprintf("%s is q itself: it covers q, and nothing after it can", guideKey(n)), "if c == 0 {\nreturn n", n)
			return n
		}

		t.snap(fmt.Sprintf("%s sorts before q: the right subtree sorts after it, search there first", guideKey(n)),
			"if r := lookup(n.right, lo, hi); r != nil {", n, n.right)
		if r := t.traceLookup(n.right, lo, hi); r != nil {
			t.snap(fmt.Sprintf("the right subtree of %s found %s: that is the last covering interval", guideKey(n), guideKey(r)),
				"if r := lookup(n.right, lo, hi); r != nil {\nreturn r", n, r)
			return r
		}
		if n.covers(lo, hi) {
			t.color[guideID(n)] = "mid"
			t.snap(fmt.Sprintf("nothing in the right subtree, but %s covers q: it is the result", guideKey(n)),
				"if n.covers(lo, hi) {\nreturn n", n)
			return n
		}
		t.color[guideID(n)] = "after"
		t.snap(fmt.Sprintf("nothing in the right subtree, and %s doesn't cover q: %d < %d", guideKey(n), n.hi.Lo, hi.Lo),
			"if n.covers(lo, hi) {", n)
		t.snap(fmt.Sprintf("only the left subtree of %s is left, it sorts before %s", guideKey(n), guideKey(n)),
			"n = n.left\n~}\n~return nil", n, n.left)
		n = n.left
	}
	return nil
}

var guideLookupQ = [2]uint64{91, 93}

func TestGuideLookup(t *testing.T) {
	lo, hi := Uint128{0, guideLookupQ[0]}, Uint128{0, guideLookupQ[1]}
	root, all := guideBuild(guideExample)
	want := lookup(root, lo, hi)

	tr := &guideTracer{fn: "lookup", all: all, color: map[string]string{}}
	tr.snap(fmt.Sprintf("Lookup of q = [%d, %d]: the last interval in sort order that covers q", lo.Lo, hi.Lo), "func lookup", root)
	got := tr.traceLookup(root, lo, hi)
	tr.snap(fmt.Sprintf("the result is %s; the left subtree of the root was never visited", guideKey(got)), "func lookup")
	tr.frames[len(tr.frames)-1].Result = [][2]string{{"result", guideID(got)}}

	if got != want {
		t.Fatalf("traced lookup found %s, lookup %s", guideKey(got), guideKey(want))
	}
	tr.write(t, "lookup.json", [][2]string{{"before", "visited"}, {"after", "visited, doesn't cover q"}, {"skip", "skipped by maxHi"}, {"mid", "result"}},
		fmt.Sprintf("lookup(n, lo, hi) for q = [%d, %d]", lo.Lo, hi.Lo))
}

// ---- build ----

// traceBuild is build with snapshots. The stack shows the spine; the
// nodes not built yet are parked below the treap.
func (t *guideTracer) traceBuild(ns []*guideNodeT) *guideNodeT {
	park := map[string]bool{}
	for _, n := range ns {
		park[guideID(n)] = true
		t.color[guideID(n)] = "skip"
	}
	spineKeys := func(spine []*guideNodeT) []string {
		var out []string
		for _, s := range spine {
			out = append(out, guideKey(s))
		}
		return out
	}
	// snap colors the spine, the new node fresh and the parked nodes
	snap := func(spine []*guideNodeT, fresh *guideNodeT, caption, lines string, cur ...*guideNodeT) {
		for _, n := range ns {
			if !park[guideID(n)] {
				t.color[guideID(n)] = ""
			}
		}
		for _, s := range spine {
			t.color[guideID(s)] = "before"
		}
		if fresh != nil {
			t.color[guideID(fresh)] = "mid"
		}
		t.stack = spineKeys(spine)
		t.snap(caption, lines, cur...)
		f := &t.frames[len(t.frames)-1]
		for _, n := range ns {
			if park[guideID(n)] {
				f.Park = append(f.Park, guideID(n))
			}
		}
	}

	spine := make([]*guideNodeT, 0, 64)
	snap(spine, nil, "the nodes arrive in sort order, none is built yet; the spine is empty", "func build")
	for _, n := range ns {
		park[guideID(n)] = false
		var last *guideNodeT
		var popped []string
		for len(spine) > 0 && above(n, spine[len(spine)-1]) {
			last = spine[len(spine)-1]
			spine = spine[:len(spine)-1]
			popped = append(popped, guideKey(last))
		}
		if last != nil {
			snap(spine, n, fmt.Sprintf("%s has a higher priority than the end of the spine: pop %s", guideKey(n), joinKeys(popped)),
				"for len(spine) > 0 && above(n, spine[len(spine)-1]) {\nlast = spine[len(spine)-1]\nspine = spine[:len(spine)-1]", n, last)
		}
		n.left = last
		if len(spine) > 0 {
			spine[len(spine)-1].right = n
		}
		spine = append(spine, n)
		var caption string
		switch {
		case last != nil && len(spine) > 1:
			caption = fmt.Sprintf("%s takes %s as its left child and becomes the right child of %s", guideKey(n), guideKey(last), guideKey(spine[len(spine)-2]))
		case last != nil:
			caption = fmt.Sprintf("%s takes %s as its left child and becomes the new root", guideKey(n), guideKey(last))
		case len(spine) > 1:
			caption = fmt.Sprintf("%s has a lower priority than %s: it becomes its right child", guideKey(n), guideKey(spine[len(spine)-2]))
		default:
			caption = fmt.Sprintf("%s is the first node: the root, and the whole spine", guideKey(n))
		}
		snap(spine, n, caption, "n.left = last\nif len(spine) > 0 {\nspine[len(spine)-1].right = n\n}\nspine = append(spine, n)", n)
	}
	root := spine[0]
	recalcAll(root)
	snap(spine, nil, "all nodes are built; recalcAll sets maxHi and count, children before parents", "root := spine[0]\nrecalcAll(root)", root)
	return root
}

func joinKeys(ks []string) string {
	out := ""
	for i, k := range ks {
		if i > 0 {
			out += ", "
		}
		out += k
	}
	return out
}

func TestGuideBuild(t *testing.T) {
	leaves := func() []*guideNodeT {
		var ns []*guideNodeT
		for _, s := range guideExample {
			ns = append(ns, guideLeaf(s))
		}
		return ns // guideExample is in sort order
	}
	want := build(leaves())

	ns := leaves()
	tr := &guideTracer{fn: "build", stackLabel: "spine, root first", show: []string{"prio", "maxhi"}, all: ns, color: map[string]string{}}
	got := tr.traceBuild(ns)
	// before recalcAll, the last frame of traceBuild, maxHi isn't computed
	for i := range len(tr.frames) - 1 {
		tr.frames[i].HideMaxHi = true
	}
	tr.snap("the result: the same treap that the inserts give, built without a single search", "func build")
	tr.frames[len(tr.frames)-1].Result = [][2]string{{"result", guideID(got)}}

	if guideShape(got) != guideShape(want) {
		t.Fatalf("traced build differs from build:\n%s\n%s", guideShape(got), guideShape(want))
	}
	if r, _ := guideBuild(guideExample); guideShape(got) != guideShape(r) {
		t.Fatalf("build differs from the inserts:\n%s\n%s", guideShape(got), guideShape(r))
	}
	tr.write(t, "build.json", [][2]string{{"before", "on the spine"}, {"mid", "new node"}, {"skip", "not built yet"}},
		"build(ns): the example treap from its nodes in sort order")
}

// ---- persistence ----

// TestGuidePersist exports the example treap and a persistent insert into
// it: which nodes of the new version are copies, which are shared with
// the old one.
func TestGuidePersist(t *testing.T) {
	old, _ := guideBuild(guideExample)
	before := guideShape(old)
	oldNodes := map[*guideNodeT]bool{}
	var walk func(n *guideNodeT)
	walk = func(n *guideNodeT) {
		if n != nil {
			oldNodes[n] = true
			walk(n.left)
			walk(n.right)
		}
	}
	walk(old)

	fresh := guideLeaf(guideSpec{60, 65, 45})
	nu := insert(old, fresh, writer[struct{}]{persist: true})
	if guideShape(old) != before {
		t.Fatal("the persistent insert changed the old version")
	}

	kind := map[string]string{}
	var mark func(n *guideNodeT)
	mark = func(n *guideNodeT) {
		if n == nil {
			return
		}
		switch {
		case n == fresh:
			kind[guideID(n)] = "new"
		case oldNodes[n]:
			kind[guideID(n)] = "shared"
			return // all below is shared too
		default:
			kind[guideID(n)] = "copy"
		}
		mark(n.left)
		mark(n.right)
	}
	mark(nu)

	guideWrite(t, "persist.json", map[string]any{
		"old":  map[string]any{"root": guideID(old), "nodes": guideNodes(old)},
		"new":  map[string]any{"root": guideID(nu), "nodes": guideNodes(nu)},
		"kind": kind,
	})
}

// ---- dump ----

// TestGuideDump exports the dump of the example treap, with its fixed
// priorities, for chapter 10.
func TestGuideDump(t *testing.T) {
	var root *node[ival]
	for _, s := range guideExample {
		it := mk(0, s.lo, s.hi)
		n := &node[ival]{lo: it.lo, hi: it.hi, maxHi: it.hi, prio: s.prio, count: 1, item: it}
		root = insert(root, n, writer[ival]{})
	}
	tree := &Tree[ival]{roots: []*node[ival]{root}}
	guideWrite(t, "dump.json", tree.dumpString(dumpOptions[ival]{}))
}
