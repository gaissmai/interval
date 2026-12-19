package interval

import (
	"cmp"
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"
)

// ival is the test interval: small bounds in Lo, optionally a large Hi to
// exercise the upper 64 bits, and a value that is not part of the key.
type ival struct {
	dom    uint8
	lo, hi Uint128
	val    int
}

func (i ival) Bounds() (uint8, Uint128, Uint128) { return i.dom, i.lo, i.hi }

func (i ival) String() string {
	if i.lo.Hi == 0 && i.hi.Hi == 0 {
		return fmt.Sprintf("%d:%d-%d", i.dom, i.lo.Lo, i.hi.Lo)
	}
	return fmt.Sprintf("%d:%x.%x-%x.%x", i.dom, i.lo.Hi, i.lo.Lo, i.hi.Hi, i.hi.Lo)
}

func mk(dom uint8, lo, hi uint64) ival {
	return ival{dom: dom, lo: Uint128{0, lo}, hi: Uint128{0, hi}}
}

// ---- reference model: a sorted slice ----

type model []ival

func cmpIval(a, b ival) int {
	if c := cmp.Compare(a.dom, b.dom); c != 0 {
		return c
	}
	return cmpKey(a.lo, a.hi, b.lo, b.hi)
}

func (m model) clone() model { return slices.Clone(m) }

func (m model) find(q ival) (int, bool) {
	return slices.BinarySearchFunc(m, q, cmpIval)
}

func (m *model) insert(it ival) {
	i, ok := m.find(it)
	if ok {
		(*m)[i] = it
		return
	}
	*m = slices.Insert(*m, i, it)
}

func (m *model) delete(q ival) {
	if i, ok := m.find(q); ok {
		*m = slices.Delete(*m, i, i+1)
	}
}

func (m model) filter(q ival, pred func(it ival) bool) []ival {
	var out []ival
	for _, it := range m {
		if it.dom == q.dom && pred(it) {
			out = append(out, it)
		}
	}
	return out
}

func covers(a, b ival) bool  { return !less(b.lo, a.lo) && !less(a.hi, b.hi) }
func overlap(a, b ival) bool { return !less(b.hi, a.lo) && !less(a.hi, b.lo) }

// ---- invariants ----

// checkInvariants verifies the treap: search tree order, heap order,
// canonical priorities and the augmented fields.
func checkInvariants[T Interval](tb testing.TB, t *Tree[T]) {
	tb.Helper()
	for dom, root := range t.roots {
		var prev *node[T]
		var check func(n *node[T]) (maxHi Uint128, count uint32)
		check = func(n *node[T]) (Uint128, uint32) {
			maxHi, count := n.hi, uint32(1)
			for _, c := range []*node[T]{n.left, n.right} {
				if c == nil {
					continue
				}
				if !above(n, c) {
					tb.Fatalf("dom %d: heap order violated at %v", dom, n.item)
				}
			}
			if n.left != nil {
				m, c := check(n.left)
				maxHi, count = maxOf(maxHi, m), count+c
			}
			if prev != nil && cmpKey(prev.lo, prev.hi, n.lo, n.hi) >= 0 {
				tb.Fatalf("dom %d: sort order violated at %v", dom, n.item)
			}
			prev = n
			if d, lo, hi := n.item.Bounds(); int(d) != dom || lo != n.lo || hi != n.hi {
				tb.Fatalf("dom %d: cached bounds differ from item %v", dom, n.item)
			}
			if n.prio != prio(n.lo, n.hi) {
				tb.Fatalf("dom %d: priority not canonical at %v", dom, n.item)
			}
			if n.right != nil {
				m, c := check(n.right)
				maxHi, count = maxOf(maxHi, m), count+c
			}
			if n.maxHi != maxHi || n.count != count {
				tb.Fatalf("dom %d: augmentation wrong at %v: maxHi %v/%v count %d/%d", dom, n.item, n.maxHi, maxHi, n.count, count)
			}
			return maxHi, count
		}
		if root != nil {
			check(root)
		}
	}
}

func maxOf(a, b Uint128) Uint128 {
	if less(a, b) {
		return b
	}
	return a
}

// ---- comparison of tree and model ----

func collect[T any](seq func(func(T) bool)) []T {
	var out []T
	for v := range seq {
		out = append(out, v)
	}
	return out
}

func sameIvals(a, b []ival) bool {
	return slices.Equal(a, b) || (len(a) == 0 && len(b) == 0)
}

// checkTree compares the content of the tree with the model.
func checkTree(tb testing.TB, t *Tree[ival], m model) {
	tb.Helper()
	checkInvariants(tb, t)
	if got := collect(t.All()); !sameIvals(got, m) {
		tb.Fatalf("All:\n got  %v\n want %v", got, m)
	}
	if t.Size() != len(m) {
		tb.Fatalf("Size: got %d, want %d", t.Size(), len(m))
	}
}

// checkQueries compares all queries for q with the model.
func checkQueries(tb testing.TB, t *Tree[ival], m model, q ival) {
	tb.Helper()

	sup := m.filter(q, func(it ival) bool { return covers(it, q) })
	sub := m.filter(q, func(it ival) bool { return covers(q, it) })
	ovl := m.filter(q, func(it ival) bool { return overlap(it, q) })
	bef := m.filter(q, func(it ival) bool { return less(it.hi, q.lo) })
	aft := m.filter(q, func(it ival) bool { return less(q.hi, it.lo) })
	if less(q.hi, q.lo) {
		// a query with invalid bounds finds nothing
		sup, sub, ovl, bef, aft = nil, nil, nil, nil, nil
	}

	check := func(name string, got, want []ival) {
		tb.Helper()
		if !sameIvals(got, want) {
			tb.Fatalf("%s(%v):\n got  %v\n want %v", name, q, got, want)
		}
	}
	check("Supersets", collect(t.Supersets(q)), sup)
	check("Subsets", collect(t.Subsets(q)), sub)
	check("Overlapping", collect(t.Overlapping(q)), ovl)
	check("Before", collect(t.Before(q)), bef)
	check("After", collect(t.After(q)), aft)

	got, ok := t.Lookup(q)
	if ok != (len(sup) > 0) || (ok && got != sup[len(sup)-1]) {
		tb.Fatalf("Lookup(%v): got %v %v, want %v", q, got, ok, sup)
	}
	got, ok = t.LookupOuter(q)
	if ok != (len(sup) > 0) || (ok && got != sup[0]) {
		tb.Fatalf("LookupOuter(%v): got %v %v, want %v", q, got, ok, sup)
	}
	if got, want := t.Overlaps(q), len(ovl) > 0; got != want {
		tb.Fatalf("Overlaps(%v): got %v, want %v", q, got, want)
	}

	i, found := m.find(q)
	got, ok = t.Get(q)
	if ok != found || (ok && got != m[i]) {
		tb.Fatalf("Get(%v): got %v %v", q, got, ok)
	}
}

// ---- random data ----

type gen struct {
	r     *rand.Rand
	width uint64 // range of the bounds
	wide  bool   // use the upper 64 bits too
	doms  int
}

func (g gen) ival() ival {
	a, b := g.r.Uint64N(g.width), g.r.Uint64N(g.width)
	if a > b {
		a, b = b, a
	}
	it := mk(uint8(g.r.IntN(g.doms)), a, b)
	if g.wide {
		// same small order in Hi, arbitrary Lo: exercises carries in the compare
		it.lo, it.hi = Uint128{a, g.r.Uint64()}, Uint128{b, g.r.Uint64()}
		if less(it.hi, it.lo) {
			it.lo, it.hi = it.hi, it.lo
		}
	}
	it.val = g.r.IntN(1000)
	return it
}

// ---- the model test ----

// version is a persistent snapshot and its expected content.
type version struct {
	t *Tree[ival]
	m model
}

func TestModel(t *testing.T) {
	t.Parallel()
	for seed := range uint64(40) {
		g := gen{r: rand.New(rand.NewPCG(seed, 42)), width: 40, doms: 2}
		switch seed % 4 {
		case 1:
			g.width = 1000
		case 2:
			g.wide = true
		case 3:
			g.doms = 1
			g.width = 10
		}
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			t.Parallel()
			runModel(t, g, 400)
		})
	}
}

func runModel(t *testing.T, g gen, steps int) {
	tree := new(Tree[ival])
	var m model
	var versions []version

	for step := range steps {
		it := g.ival()
		switch op := g.r.IntN(13); op {
		case 0, 1, 2:
			tree.Insert(it)
			m.insert(it)
		case 3:
			tree.Delete(it)
			m.delete(it)
		case 4:
			// delete an existing one
			if len(m) > 0 {
				x := m[g.r.IntN(len(m))]
				tree.Delete(x)
				m.delete(x)
			}
		case 5:
			pt := tree.InsertPersist(it)
			versions = append(versions, version{tree, m.clone()})
			tree = pt.Clone() // decouple for further in place updates
			m.insert(it)
		case 6:
			q := it
			if len(m) > 0 && g.r.IntN(2) == 0 {
				q = m[g.r.IntN(len(m))]
			}
			pt := tree.DeletePersist(q)
			versions = append(versions, version{tree, m.clone()})
			tree = pt.Clone()
			m.delete(q)
		case 7:
			modifyStep(t, g, &tree, &m, it, false, &versions)
		case 8:
			modifyStep(t, g, &tree, &m, it, true, &versions)
		case 9:
			o, om := randomTree(g, g.r.IntN(30))
			tree.Union(o)
			for _, x := range om {
				m.insert(x)
			}
			checkTree(t, o, om) // o unchanged
		case 10:
			o, om := randomTree(g, g.r.IntN(30))
			pt := tree.UnionPersist(o)
			versions = append(versions, version{tree, m.clone()}, version{o, om})
			tree = pt.Clone()
			for _, x := range om {
				m.insert(x)
			}
		case 12:
			txnStep(t, g, &tree, &m, &versions)
		case 11:
			// rebuild with New: same set, same shape
			nt := New(collect(tree.All())...)
			if !nt.Equal(tree) {
				t.Fatalf("step %d: New(All()) differs", step)
			}
			tree = nt
		}

		checkTree(t, tree, m)
		for range 3 {
			checkQueries(t, tree, m, g.ival())
		}
		if len(m) > 0 {
			checkQueries(t, tree, m, m[g.r.IntN(len(m))])
		}
	}

	for i, v := range versions {
		checkTree(t, v.t, v.m)
		if i%5 == 0 {
			checkQueries(t, v.t, v.m, g.ival())
		}
	}
}

func modifyStep(t *testing.T, g gen, tree **Tree[ival], m *model, q ival, persist bool, versions *[]version) {
	t.Helper()
	if len(*m) > 0 && g.r.IntN(2) == 0 {
		q = (*m)[g.r.IntN(len(*m))]
	}
	op := Op(g.r.IntN(3))
	newVal := g.r.IntN(1000)

	i, found := m.find(q)
	var cbOld ival
	var cbFound bool
	cb := func(old ival, f bool) (ival, Op) {
		cbOld, cbFound = old, f
		n := q
		n.val = newVal
		return n, op
	}

	var item ival
	var exists bool
	if persist {
		var pt *Tree[ival]
		pt, item, exists = (*tree).ModifyPersist(q, cb)
		unchanged := op == OpKeep || (op == OpDelete && !found)
		if unchanged != (pt == *tree) {
			t.Fatalf("ModifyPersist %v: returned receiver %v, want %v", op, pt == *tree, unchanged)
		}
		*versions = append(*versions, version{*tree, m.clone()})
		*tree = pt.Clone()
	} else {
		item, exists = (*tree).Modify(q, cb)
	}

	if cbFound != found || (found && cbOld != (*m)[i]) {
		t.Fatalf("Modify callback got %v %v, want found=%v", cbOld, cbFound, found)
	}

	switch op {
	case OpKeep:
		if exists != found || (found && item != (*m)[i]) {
			t.Fatalf("Modify OpKeep returned %v %v", item, exists)
		}
	case OpStore:
		n := q
		n.val = newVal
		m.insert(n)
		if !exists || item != n {
			t.Fatalf("Modify OpStore returned %v %v", item, exists)
		}
	case OpDelete:
		m.delete(q)
		if exists {
			t.Fatalf("Modify OpDelete returned exists")
		}
	}
}

func randomTree(g gen, n int) (*Tree[ival], model) {
	var m model
	items := make([]ival, n)
	for i := range items {
		items[i] = g.ival()
		m.insert(items[i])
	}
	return New(items...), m
}

// txnStep runs a transaction with a few random updates on tree. The
// transaction is checked after every update, the tree it started from must
// stay unchanged; after the commit the new tree replaces it.
func txnStep(t *testing.T, g gen, tree **Tree[ival], m *model, versions *[]version) {
	t.Helper()
	start, startModel := *tree, m.clone()
	tx := start.Txn()

	for range 1 + g.r.IntN(20) {
		it := g.ival()
		switch g.r.IntN(5) {
		case 0, 1:
			tx.Insert(it)
			m.insert(it)
		case 2:
			q := it
			if len(*m) > 0 {
				q = (*m)[g.r.IntN(len(*m))]
			}
			tx.Delete(q)
			m.delete(q)
		case 3:
			q := it
			if len(*m) > 0 && g.r.IntN(2) == 0 {
				q = (*m)[g.r.IntN(len(*m))]
			}
			op := Op(g.r.IntN(3))
			n := q
			n.val = g.r.IntN(1000)
			tx.Modify(q, func(ival, bool) (ival, Op) { return n, op })
			switch op {
			case OpStore:
				m.insert(n)
			case OpDelete:
				m.delete(q)
			}
		case 4:
			o, om := randomTree(g, g.r.IntN(10))
			tx.Union(o)
			for _, x := range om {
				m.insert(x)
			}
		}

		checkTxn(t, tx, *m)
		if len(*m) > 0 {
			q := (*m)[g.r.IntN(len(*m))]
			if got, ok := tx.Get(q); !ok || got != q {
				t.Fatalf("Txn.Get(%v): got %v %v", q, got, ok)
			}
		}
	}

	committed := tx.Commit()
	checkTree(t, committed, *m)
	checkTree(t, start, startModel) // the tree the transaction started from
	*versions = append(*versions, version{start, startModel})
	*tree = committed.Clone() // decouple for further in place updates
}

// checkTxn compares the transaction with the model and checks its owned
// set: every owned node must be part of the current treaps. A node that
// left the treaps but stayed in the set would be kept alive until the
// commit, and a later writable call on a node that is no longer reachable
// would be a bug anyway.
func checkTxn(tb testing.TB, tx *Txn[ival], m model) {
	tb.Helper()
	view := &Tree[ival]{roots: tx.roots}
	checkInvariants(tb, view)
	if got := collect(view.All()); !sameIvals(got, m) {
		tb.Fatalf("Txn content:\n got  %v\n want %v", got, m)
	}
	if tx.Size() != len(m) {
		tb.Fatalf("Txn.Size: got %d, want %d", tx.Size(), len(m))
	}

	reachable := map[*node[ival]]bool{}
	for _, root := range tx.roots {
		root.walk(func(n *node[ival]) { reachable[n] = true })
	}
	for n := range tx.w.owned {
		if !reachable[n] {
			tb.Fatalf("Txn owns node %v, which is not part of the treaps", n.item)
		}
	}
}
