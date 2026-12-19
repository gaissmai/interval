package interval

import (
	"errors"
	"math"
	"math/rand/v2"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func mustPanic(t *testing.T, name, want string, fn func()) {
	t.Helper()
	defer func() {
		t.Helper()
		r := recover()
		if r == nil {
			t.Fatalf("%s: no panic", name)
		}
		if s, _ := r.(string); !strings.Contains(s, want) {
			t.Fatalf("%s: panic %q, want %q", name, r, want)
		}
	}()
	fn()
}

func TestZeroValueAndNil(t *testing.T) {
	t.Parallel()
	var tree Tree[ival]
	q := mk(0, 1, 2)

	if tree.Size() != 0 || tree.String() != "" || tree.Overlaps(q) {
		t.Fatal("zero tree not empty")
	}
	if _, ok := tree.Lookup(q); ok {
		t.Fatal("Lookup on zero tree")
	}
	tree.Delete(q) // no panic
	tree.Insert(q)
	if tree.Size() != 1 {
		t.Fatal("Insert on zero tree")
	}

	// read methods and persistent updates accept a nil tree
	var nilTree *Tree[ival]
	if nilTree.Size() != 0 || len(collect(nilTree.All())) != 0 || len(collect(nilTree.Backward())) != 0 {
		t.Fatal("nil tree not empty")
	}
	if _, ok := nilTree.Get(q); ok {
		t.Fatal("Get on nil tree")
	}
	if pt := nilTree.InsertPersist(q); pt.Size() != 1 {
		t.Fatal("InsertPersist on nil tree")
	}
	if nilTree.Clone().Size() != 0 || !nilTree.Equal(new(Tree[ival])) {
		t.Fatal("Clone/Equal on nil tree")
	}
}

func TestReplaceAndNewLastWins(t *testing.T) {
	t.Parallel()
	a, b := mk(0, 1, 5), mk(0, 1, 5)
	a.val, b.val = 1, 2

	tree := New(a, mk(1, 1, 5), b)
	if tree.Size() != 2 {
		t.Fatalf("Size %d, want 2", tree.Size())
	}
	if got, _ := tree.Get(mk(0, 1, 5)); got.val != 2 {
		t.Fatalf("New: got %v, want the last duplicate", got)
	}

	if !FromSeq(slices.Values([]ival{a, mk(1, 1, 5), b})).Equal(tree) {
		t.Fatal("FromSeq differs from New")
	}

	tree.Insert(a)
	if got, _ := tree.Get(mk(0, 1, 5)); got.val != 1 || tree.Size() != 2 {
		t.Fatalf("Insert: got %v, size %d", got, tree.Size())
	}
}

func TestInvalid(t *testing.T) {
	t.Parallel()
	bad := mk(0, 5, 1)
	tree := New(mk(0, 0, 10))

	mustPanic(t, "Insert", "invalid bounds", func() { tree.Insert(bad) })
	mustPanic(t, "InsertPersist", "invalid bounds", func() { tree.InsertPersist(bad) })
	mustPanic(t, "New", "invalid bounds", func() { New(bad) })

	// Modify with invalid bounds doesn't call the callback and stores nothing
	store := func(ival, bool) (ival, Op) {
		t.Fatal("Modify called the callback for invalid bounds")
		return bad, OpStore
	}
	if item, ok := tree.Modify(bad, store); ok || item != (ival{}) {
		t.Fatalf("Modify with invalid bounds returned %v %v", item, ok)
	}
	if pt, item, ok := tree.ModifyPersist(bad, store); pt != tree || ok || item != (ival{}) {
		t.Fatalf("ModifyPersist with invalid bounds returned %v %v, same tree %v", item, ok, pt == tree)
	}
	if tree.Size() != 1 {
		t.Fatalf("Size %d after Modify with invalid bounds", tree.Size())
	}

	// queries with invalid bounds find nothing
	if _, ok := tree.Lookup(bad); ok {
		t.Fatal("Lookup with invalid bounds")
	}
	if _, ok := tree.LookupOuter(bad); ok {
		t.Fatal("LookupOuter with invalid bounds")
	}
	if tree.Overlaps(bad) {
		t.Fatal("Overlaps with invalid bounds")
	}
	for name, seq := range map[string]func(func(ival) bool){
		"Supersets":   tree.Supersets(bad),
		"Subsets":     tree.Subsets(bad),
		"Overlapping": tree.Overlapping(bad),
		"Before":      tree.Before(bad),
		"After":       tree.After(bad),
	} {
		if len(collect(seq)) != 0 {
			t.Fatalf("%s with invalid bounds", name)
		}
	}
}

func TestCopyCheck(t *testing.T) {
	t.Parallel()
	tree := new(Tree[ival])
	tree.Insert(mk(0, 1, 2))

	cp := reflectCopy(tree)
	if cp.Size() != 1 {
		t.Fatal("reading a copy")
	}
	_ = cp.InsertPersist(mk(0, 3, 4)) // persistent updates of a copy are fine
	mustPanic(t, "Insert on copy", "copied by value", func() { cp.Insert(mk(0, 5, 6)) })
	mustPanic(t, "Delete on copy", "copied by value", func() { cp.Delete(mk(0, 1, 2)) })
	tree.Insert(mk(0, 5, 6)) // the original stays usable
}

func TestModifyRules(t *testing.T) {
	t.Parallel()
	q := mk(0, 1, 2)
	tree := New(q)

	mustPanic(t, "update in callback", "in a Modify callback", func() {
		tree.Modify(q, func(old ival, _ bool) (ival, Op) {
			tree.Insert(mk(0, 3, 4))
			return old, OpKeep
		})
	})
	// the flag is reset after the panic
	tree.Insert(mk(0, 3, 4))

	// reads in the callback are allowed
	tree.Modify(q, func(old ival, _ bool) (ival, Op) {
		_, _ = tree.Get(q)
		return old, OpKeep
	})

	other := func(ival, bool) (ival, Op) { return mk(0, 1, 3), OpStore }
	mustPanic(t, "Modify other bounds", "other bounds", func() { tree.Modify(q, other) })
	mustPanic(t, "ModifyPersist other bounds", "other bounds", func() { tree.ModifyPersist(q, other) })

	bad := func(old ival, _ bool) (ival, Op) { return old, Op(7) }
	mustPanic(t, "Modify invalid Op", "invalid Op(7)", func() { tree.Modify(q, bad) })
	mustPanic(t, "ModifyPersist invalid Op", "invalid Op(7)", func() { tree.ModifyPersist(q, bad) })

	for op, want := range map[Op]string{OpKeep: "OpKeep", OpStore: "OpStore", OpDelete: "OpDelete"} {
		if op.String() != want {
			t.Fatalf("String: %q", op.String())
		}
	}
}

func TestUnionSelfAndShared(t *testing.T) {
	t.Parallel()
	g := gen{r: rand.New(rand.NewPCG(1, 2)), width: 100, doms: 2}
	tree, m := randomTree(g, 200)

	tree.Union(tree) // no-op
	checkTree(t, tree, m)

	// UnionPersist with a version that shares nodes
	pt := tree.InsertPersist(mk(0, 500, 600))
	u := tree.UnionPersist(pt)
	m2 := m.clone()
	m2.insert(mk(0, 500, 600))
	checkTree(t, u, m2)
	checkTree(t, tree, m)

	if tree.UnionPersist(new(Tree[ival])) != tree {
		t.Fatal("UnionPersist with empty tree must return the receiver")
	}
}

func TestDeletePersistMissing(t *testing.T) {
	t.Parallel()
	tree := New(mk(0, 1, 2))
	if tree.DeletePersist(mk(0, 1, 3)) != tree || tree.DeletePersist(mk(7, 1, 2)) != tree {
		t.Fatal("DeletePersist of a missing interval must return the receiver")
	}
}

func TestShapeIsCanonical(t *testing.T) {
	t.Parallel()
	g := gen{r: rand.New(rand.NewPCG(3, 4)), width: 1000, doms: 2}
	_, m := randomTree(g, 500)

	a := New(m...)
	b := new(Tree[ival])
	for _, i := range rand.Perm(len(m)) {
		b.Insert(m[i])
	}
	if !a.Equal(b) {
		t.Fatal("same set, different shape")
	}

	b.Delete(m[0])
	if a.Equal(b) {
		t.Fatal("Equal after Delete")
	}
	changed := m[1]
	changed.val++
	c := New(m...)
	c.Insert(changed)
	if a.Equal(c) {
		t.Fatal("Equal with a changed item")
	}
}

// cloner has a Clone and an Equal method.
type cloner struct {
	ival
	data *[]int
}

func (c cloner) Clone() cloner {
	d := slices.Clone(*c.data)
	return cloner{c.ival, &d}
}

func (c cloner) Equal(o cloner) bool { return c.ival == o.ival && slices.Equal(*c.data, *o.data) }

func TestCloneAndEqualMethods(t *testing.T) {
	t.Parallel()
	tree := New(cloner{mk(0, 1, 2), &[]int{1}})
	c := tree.Clone()
	if !c.Equal(tree) {
		t.Fatal("clone not equal")
	}

	got, _ := tree.Get(mk(0, 1, 2))
	(*got.data)[0] = 99 // the clone has its own data
	if c.Equal(tree) {
		t.Fatal("Clone did not use the Clone method")
	}

	// a clone shares no nodes: in place updates are allowed again
	c.Insert(cloner{mk(0, 3, 4), &[]int{}})
	if tree.Size() != 1 {
		t.Fatal("Insert into clone changed the original")
	}
}

func TestIteratorsStopEarly(t *testing.T) {
	t.Parallel()
	var items []ival
	for i := range uint64(50) {
		items = append(items, mk(uint8(i%2), i, i+10), mk(uint8(i%2), 0, 100))
	}
	tree := New(items...)
	q := mk(0, 20, 25)

	for name, seq := range map[string]func(func(ival) bool){
		"All":         tree.All(),
		"Backward":    tree.Backward(),
		"Supersets":   tree.Supersets(q),
		"Subsets":     tree.Subsets(mk(0, 0, 100)),
		"Overlapping": tree.Overlapping(q),
		"Before":      tree.Before(q),
		"After":       tree.After(mk(0, 0, 1)),
	} {
		n := 0
		for range seq {
			n++
			if n == 2 {
				break
			}
		}
		if n != 2 {
			t.Fatalf("%s: got %d items before break", name, n)
		}
	}

	all := collect(tree.All())
	back := collect(tree.Backward())
	slices.Reverse(back)
	if !slices.Equal(all, back) {
		t.Fatal("Backward is not All reversed")
	}
}

func TestFprint(t *testing.T) {
	t.Parallel()
	tree := New(
		mk(0, 0, 6), mk(0, 0, 5), mk(0, 1, 8), mk(0, 1, 7), mk(0, 1, 5), mk(0, 1, 4),
		mk(0, 2, 8), mk(0, 2, 7), mk(0, 4, 8), mk(0, 6, 7), mk(0, 7, 9),
		mk(2, 0, 100), mk(2, 10, 20),
		mk(3, 1, 1),
	)
	want := `domain 0 (11 intervals)
├─ 0:0-6
│  └─ 0:0-5
├─ 0:1-8
│  ├─ 0:1-7
│  │  └─ 0:1-5
│  │     └─ 0:1-4
│  └─ 0:2-8
│     ├─ 0:2-7
│     └─ 0:4-8
│        └─ 0:6-7
└─ 0:7-9

domain 2 (2 intervals)
└─ 2:0-100
   └─ 2:10-20

domain 3 (1 interval)
└─ 3:1-1
`
	if got := tree.String(); got != want {
		t.Fatalf("Fprint:\n%s\nwant:\n%s", got, want)
	}

	if new(Tree[ival]).String() != "" || (*Tree[ival])(nil).String() != "" {
		t.Fatal("empty tree must print nothing")
	}
	if err := tree.Fprint(nil); err == nil {
		t.Fatal("Fprint to nil writer: no error")
	}
}

// failWriter fails after n writes.
type failWriter struct{ n int }

func (f *failWriter) Write(p []byte) (int, error) {
	if f.n == 0 {
		return 0, errors.New("write failed")
	}
	f.n--
	return len(p), nil
}

func TestFprintWriteError(t *testing.T) {
	t.Parallel()
	tree := New(mk(0, 1, 2), mk(1, 1, 2))
	for n := range 4 {
		err := tree.Fprint(&failWriter{n: n})
		if (n < 4) != (err != nil) {
			t.Fatalf("after %d writes: err %v", n, err)
		}
	}
	if err := tree.Fprint(&failWriter{n: 4}); err != nil {
		t.Fatalf("Fprint: %v", err)
	}
}

// strItem prints as its string, to test the escaping.
type strItem struct {
	ival
	s string
}

func (s strItem) String() string { return s.s }

func TestFprintEscapes(t *testing.T) {
	t.Parallel()
	tree := New(strItem{mk(0, 1, 2), "a\nb\x1b[31m"}, strItem{mk(0, 3, 4), "größer"})
	want := `domain 0 (2 intervals)
├─ a\nb\x1b[31m
└─ größer
`
	if got := tree.String(); got != want {
		t.Fatalf("Fprint:\n%s\nwant:\n%s", got, want)
	}
}

// reflectCopy copies *src by value, like a plain assignment; go vet's
// copylocks check would report a plain copy.
func reflectCopy[S any](src *S) *S {
	dst := new(S)
	reflect.ValueOf(dst).Elem().Set(reflect.ValueOf(src).Elem())
	return dst
}

// Item is an interface item type with Clone and Equal methods. The
// methods are detected on the type T, not on the dynamic type of an item:
// for an interface type T they are not used.
type Item interface {
	Interval
	Clone() Item
	Equal(Item) bool
}

type sliceItem struct {
	ival
	data []int
}

func (s *sliceItem) Clone() Item { return &sliceItem{s.ival, slices.Clone(s.data)} }

func (s *sliceItem) Equal(o Item) bool {
	x, ok := o.(*sliceItem)
	return ok && s.ival == x.ival && slices.Equal(s.data, x.data)
}

func TestInterfaceItemMethods(t *testing.T) {
	t.Parallel()
	orig := &sliceItem{mk(0, 1, 2), []int{1}}
	tree := New[Item](orig)

	// Clone copies by assignment: the item is shared
	c := tree.Clone()
	if got, _ := c.Get(mk(0, 1, 2)); got != Item(orig) {
		t.Fatal("Clone of an interface item type must copy by assignment")
	}

	// Equal compares with ==: equal content in another pointer differs
	other := New[Item](&sliceItem{mk(0, 1, 2), []int{1}})
	if !c.Equal(tree) || other.Equal(tree) {
		t.Fatal("Equal of an interface item type must compare with ==")
	}
}

// hookItem calls hook in Bounds, to update the tree from there.
type hookItem struct {
	ival
	hook func()
}

func (h hookItem) Bounds() (uint8, Uint128, Uint128) {
	if h.hook != nil {
		h.hook()
	}
	return h.ival.Bounds()
}

func TestModifyGuardCoversBounds(t *testing.T) {
	t.Parallel()
	q := hookItem{ival: mk(0, 1, 2)}
	tree := New(q)

	// Modify calls Bounds of the returned item to check it, within the guard
	mustPanic(t, "update in Bounds", "in a Modify callback", func() {
		tree.Modify(q, func(hookItem, bool) (hookItem, Op) {
			return hookItem{q.ival, func() { tree.Insert(hookItem{ival: mk(0, 5, 6)}) }}, OpStore
		})
	})

	// the guard is reset after the panic
	tree.Insert(hookItem{ival: mk(0, 5, 6)})
	if tree.Size() != 2 {
		t.Fatalf("Size %d, want 2", tree.Size())
	}
}

// slotItem replaces another slot of the input slice in Bounds.
type slotItem struct {
	ival
	slots []slotItem
}

func (s slotItem) Bounds() (uint8, Uint128, Uint128) {
	if len(s.slots) > 1 {
		s.slots[1] = slotItem{ival: mk(0, 7, 9)}
	}
	return s.ival.Bounds()
}

func TestNewBoundsSideEffect(t *testing.T) {
	t.Parallel()
	items := make([]slotItem, 2)
	items[0] = slotItem{ival: mk(0, 1, 2), slots: items}
	items[1] = slotItem{ival: mk(0, 3, 4)}

	tree := New(items...)
	checkInvariants(t, tree)
	if _, ok := tree.Get(mk(0, 3, 4)); !ok || tree.Size() != 2 {
		t.Fatalf("New used an item replaced by Bounds: %v", tree)
	}
}

func TestTxnRules(t *testing.T) {
	t.Parallel()
	q := mk(0, 1, 2)
	tree := New(q, mk(1, 1, 2))
	tx := tree.Txn()

	// copies and the zero value are blocked, the original stays usable
	cp := reflectCopy(tx)
	mustPanic(t, "Insert on copy", "copied by value", func() { cp.Insert(mk(0, 3, 4)) })
	mustPanic(t, "Get on copy", "copied by value", func() { cp.Get(q) })
	mustPanic(t, "zero Txn", "not created by Tree.Txn", func() { new(Txn[ival]).Insert(q) })
	tx.Insert(mk(0, 3, 4))

	// updates in a Modify callback panic, reads are fine
	mustPanic(t, "update in callback", "in a Modify callback", func() {
		tx.Modify(q, func(old ival, _ bool) (ival, Op) {
			_, _ = tx.Get(q)
			tx.Delete(q)
			return old, OpKeep
		})
	})
	mustPanic(t, "invalid Op", "invalid Op(7)", func() {
		tx.Modify(q, func(old ival, _ bool) (ival, Op) { return old, Op(7) })
	})

	// invalid bounds: callback not called
	if _, ok := tx.Modify(mk(0, 5, 1), func(ival, bool) (ival, Op) {
		t.Fatal("callback called for invalid bounds")
		return ival{}, OpKeep
	}); ok {
		t.Fatal("Modify with invalid bounds")
	}
	mustPanic(t, "Insert invalid", "invalid bounds", func() { tx.Insert(mk(0, 5, 1)) })

	if got, ok := tx.Lookup(mk(0, 3, 3)); !ok || got != mk(0, 3, 4) {
		t.Fatalf("Txn.Lookup: %v %v", got, ok)
	}

	// commit: the start tree is unchanged, the transaction is closed
	committed := tx.Commit()
	if tree.Size() != 2 || committed.Size() != 3 {
		t.Fatalf("Size: start %d, committed %d", tree.Size(), committed.Size())
	}
	mustPanic(t, "use after Commit", "used after Commit", func() { tx.Size() })
	mustPanic(t, "Commit twice", "used after Commit", func() { tx.Commit() })

	// a transaction from a nil tree
	var nilTree *Tree[ival]
	tx = nilTree.Txn()
	tx.Insert(q)
	if tx.Commit().Size() != 1 {
		t.Fatal("Txn from nil tree")
	}
}

func TestTxnCopiesEachNodeOnce(t *testing.T) {
	t.Parallel()
	g := gen{r: rand.New(rand.NewPCG(5, 6)), width: 1 << 30, doms: 1}
	tree, m := randomTree(g, 1000)
	tx := tree.Txn()

	// the same update again and again: after the first one, the path is
	// owned and nothing is copied any more
	it := m[len(m)/2]
	tx.Insert(it)
	owned := len(tx.w.owned)
	for range 100 {
		tx.Insert(it)
	}
	if len(tx.w.owned) != owned {
		t.Fatalf("owned nodes grew from %d to %d", owned, len(tx.w.owned))
	}
}

// txnHook commits a transaction in Bounds.
type txnHook struct {
	ival
	tx *Txn[txnHook]
}

func (h txnHook) Bounds() (uint8, Uint128, Uint128) {
	if h.tx != nil {
		h.tx.Commit()
	}
	return h.ival.Bounds()
}

func TestTxnBoundsCommits(t *testing.T) {
	t.Parallel()
	for name, op := range map[string]func(tx *Txn[txnHook], q txnHook){
		"Insert": func(tx *Txn[txnHook], q txnHook) { tx.Insert(q) },
		"Delete": func(tx *Txn[txnHook], q txnHook) { tx.Delete(q) },
		"Modify": func(tx *Txn[txnHook], q txnHook) {
			tx.Modify(q, func(o txnHook, _ bool) (txnHook, Op) { return o, OpKeep })
		},
		"Get":    func(tx *Txn[txnHook], q txnHook) { tx.Get(q) },
		"Lookup": func(tx *Txn[txnHook], q txnHook) { tx.Lookup(q) },
	} {
		tx := New(txnHook{ival: mk(0, 1, 2)}).Txn()
		q := txnHook{ival: mk(0, 1, 2), tx: tx}
		mustPanic(t, name, "used after Commit", func() { op(tx, q) })
	}
}

// nanItem is not equal to itself.
type nanItem struct {
	ival
	f float64
}

func TestEqualSharedNaN(t *testing.T) {
	t.Parallel()
	a := New(nanItem{mk(0, 1, 2), math.NaN()})
	if same := a; !a.Equal(same) {
		t.Fatal("t.Equal(t) must be true, shared parts are not compared")
	}
	b := New(nanItem{mk(0, 1, 2), math.NaN()})
	if a.Equal(b) {
		t.Fatal("NaN in unshared parts must be compared")
	}
}

// countWriter counts the writes.
type countWriter struct{ n int }

func (c *countWriter) Write(p []byte) (int, error) {
	if len(p) == 0 {
		panic("empty write")
	}
	c.n++
	return len(p), nil
}

func TestFprintNoEmptyWrite(t *testing.T) {
	t.Parallel()
	var cw countWriter
	if err := New(mk(0, 1, 2), mk(1, 3, 4)).Fprint(&cw); err != nil || cw.n != 4 {
		t.Fatalf("Fprint: err %v, %d writes", err, cw.n)
	}
}

func TestDump(t *testing.T) {
	t.Parallel()
	g := gen{r: rand.New(rand.NewPCG(7, 8)), width: 1000, doms: 2}
	tree, m := randomTree(g, 300)
	tree.Insert(mk(200, 1, 2)) // domain 200, the roots slice grows
	m.insert(mk(200, 1, 2))

	stats := tree.stats()
	if len(stats) != 3 || stats[2].dom != 200 {
		t.Fatalf("stats: %+v", stats)
	}
	for _, s := range stats {
		if s.size < 1 || s.maxDepth < 1 || s.avgDepth < 1 || s.avgDepth > float64(s.maxDepth) {
			t.Fatalf("stats inconsistent: %+v", s)
		}
	}

	out := tree.dumpString(dumpOptions[ival]{Item: func(x ival) string { return x.String() }})
	lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")

	// per domain one header, one line per node, empty lines between
	if want := len(m) + 3 + 2; len(lines) != want {
		t.Fatalf("dump has %d lines, want %d", len(lines), want)
	}

	// every item appears once, and the depth of the deepest line matches
	// the statistics. The prefix of a node at depth d >= 2 is d-2 segments
	// of 3 runes, then the 4 runes of the marker, e.g. "├─L ".
	seen := map[string]int{}
	maxDepth := map[int]int{}
	dom := -1
	for _, ln := range lines {
		if strings.HasPrefix(ln, "domain ") {
			dom++
			continue
		}
		if ln == "" {
			continue
		}
		f := strings.Fields(ln)
		seen[f[len(f)-1]]++
		before, _, _ := strings.Cut(ln, "[")
		depth := 1
		if n := len([]rune(before)); n > 0 {
			depth = 2 + (n-4)/3
		}
		maxDepth[dom] = max(maxDepth[dom], depth)
	}
	for _, x := range m {
		if seen[x.String()] != 1 {
			t.Fatalf("item %v appears %d times", x, seen[x.String()])
		}
	}
	for i, s := range stats {
		if maxDepth[i] != s.maxDepth {
			t.Fatalf("domain %d: dump depth %d, stats %d", s.dom, maxDepth[i], s.maxDepth)
		}
	}

	// without a formatter no items, items that aren't printable escaped
	if strings.Contains(tree.dumpString(dumpOptions[ival]{}), m[0].String()) {
		t.Fatal("dump without formatter shows items")
	}
	esc := New(mk(0, 1, 2)).dumpString(dumpOptions[ival]{Item: func(ival) string { return "a\nb" }})
	if !strings.HasSuffix(esc, `a\nb`+"\n") {
		t.Fatalf("not escaped: %q", esc)
	}

	// empty and nil trees dump nothing, a failing writer is reported
	if new(Tree[ival]).dumpString(dumpOptions[ival]{}) != "" || (*Tree[ival])(nil).dumpString(dumpOptions[ival]{}) != "" {
		t.Fatal("empty tree dumps something")
	}
	if err := tree.dump(&failWriter{n: 1}, dumpOptions[ival]{}); err == nil {
		t.Fatal("dump: write error not reported")
	}

	// hex128 across the two words
	if got := hex128(Uint128{1, 2}); got != "0x10000000000000002" {
		t.Fatalf("hex128: %s", got)
	}
}
