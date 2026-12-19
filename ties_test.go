package interval

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
)

// Equal priorities of different intervals are ordered by the sort order,
// see above. With the 32-bit hash priorities such ties almost never occur,
// so the normal tests hardly reach that code, and a bug there would show
// only by chance, in a run whose seed happens to produce a tie.
//
// These tests set the priorities themselves: the algorithms call prio only
// in newNode, so the nodes are made here with a chosen priority function
// of few values, and the treap algorithms are called directly, in all
// three writer modes. The runs are deterministic and reproducible.

// tiePrios are priority functions with few distinct values: many ties.
var tiePrios = map[string]func(lo, hi Uint128) uint32{
	"all equal": func(Uint128, Uint128) uint32 { return 0 },
	"lo mod 4":  func(lo, _ Uint128) uint32 { return uint32(lo.Lo % 4) },
	"sum mod 3": func(lo, hi Uint128) uint32 { return uint32((lo.Lo + hi.Lo) % 3) },
}

// tieNode returns a leaf like newNode, but with the priority of prioOf.
func tieNode(it ival, prioOf func(lo, hi Uint128) uint32) *node[ival] {
	return &node[ival]{lo: it.lo, hi: it.hi, maxHi: it.hi, prio: prioOf(it.lo, it.hi), count: 1, item: it}
}

// checkTieTreap checks the treap n against the model m: search tree order,
// heap order with the tie-break of above, the priorities of prioOf, the
// augmented fields and the content.
func checkTieTreap(t *testing.T, n *node[ival], m model, prioOf func(lo, hi Uint128) uint32) {
	t.Helper()
	var got []ival
	var check func(n *node[ival]) (Uint128, uint32)
	check = func(n *node[ival]) (Uint128, uint32) {
		maxHi, count := n.hi, uint32(1)
		if n.prio != prioOf(n.lo, n.hi) {
			t.Fatalf("priority of %v not from prioOf", n.item)
		}
		if n.left != nil {
			if !above(n, n.left) {
				t.Fatalf("heap order violated: %v above %v", n.item, n.left.item)
			}
			mh, c := check(n.left)
			maxHi, count = maxOf(maxHi, mh), count+c
		}
		got = append(got, n.item)
		if n.right != nil {
			if !above(n, n.right) {
				t.Fatalf("heap order violated: %v above %v", n.item, n.right.item)
			}
			mh, c := check(n.right)
			maxHi, count = maxOf(maxHi, mh), count+c
		}
		if n.maxHi != maxHi || n.count != count {
			t.Fatalf("augmentation wrong at %v", n.item)
		}
		return maxHi, count
	}
	if n != nil {
		check(n)
	}
	if !sameIvals(got, m) {
		t.Fatalf("content:\n got  %v\n want %v", got, m)
	}
}

// shape returns the structure of the treap: the items in preorder with
// their depth.
func shape(n *node[ival]) string {
	var sb strings.Builder
	var walk func(n *node[ival], depth int)
	walk = func(n *node[ival], depth int) {
		if n == nil {
			return
		}
		fmt.Fprintf(&sb, "%d %v=%d\n", depth, n.item, n.item.val)
		walk(n.left, depth+1)
		walk(n.right, depth+1)
	}
	walk(n, 0)
	return sb.String()
}

// buildFrom returns the treap of the model, built with build: the
// reference for the canonical shape.
func buildFrom(m model, prioOf func(lo, hi Uint128) uint32) *node[ival] {
	ns := make([]*node[ival], len(m))
	for i, it := range m {
		ns[i] = tieNode(it, prioOf)
	}
	return build(ns)
}

func TestTies(t *testing.T) {
	t.Parallel()
	for name, prioOf := range tiePrios {
		for seed := range uint64(30) {
			t.Run(fmt.Sprintf("%s/%d", name, seed), func(t *testing.T) {
				t.Parallel()
				runTies(t, rand.New(rand.NewPCG(seed, 99)), prioOf)
			})
		}
	}
}

func runTies(t *testing.T, r *rand.Rand, prioOf func(lo, hi Uint128) uint32) {
	g := gen{r: r, width: 30, doms: 1}
	var root *node[ival]
	var m model

	// versions from persistent updates, with their model and shape
	type version struct {
		root  *node[ival]
		m     model
		shape string
	}
	var versions []version

	for step := range 300 {
		it := g.ival()
		it.val = step

		switch r.IntN(6) {
		case 0: // insert, in place
			root = insert(root, tieNode(it, prioOf), writer[ival]{})
			m.insert(it)

		case 1: // insert, persistent
			versions = append(versions, version{root, m.clone(), shape(root)})
			root = insert(root, tieNode(it, prioOf), writer[ival]{persist: true})
			root = cloneNodes(root, nil) // decouple for in place updates
			m.insert(it)

		case 2: // remove, in place or persistent
			q := it
			if len(m) > 0 {
				q = m[r.IntN(len(m))]
			}
			w := writer[ival]{}
			if r.IntN(2) == 0 {
				versions = append(versions, version{root, m.clone(), shape(root)})
				w.persist = true
			}
			root, _ = remove(root, q.lo, q.hi, w)
			if w.persist {
				root = cloneNodes(root, nil)
			}
			m.delete(q)

		case 3: // union with a small treap, the items of b win
			var bm model
			for range r.IntN(8) {
				x := g.ival()
				x.val = 1000 + step
				bm.insert(x)
			}
			b := buildFrom(bm, prioOf)
			w := writer[ival]{}
			if r.IntN(2) == 0 {
				versions = append(versions, version{root, m.clone(), shape(root)})
				w.persist = true
			}
			bShape := shape(b)
			root = union(root, b, w, true)
			if w.persist {
				if shape(b) != bShape {
					t.Fatal("persistent union changed b")
				}
				root = cloneNodes(root, nil)
			}
			for _, x := range bm {
				m.insert(x)
			}

		case 4: // a burst of updates in a transaction
			start, startShape := root, shape(root)
			w := writer[ival]{owned: map[*node[ival]]struct{}{}}
			for range 1 + r.IntN(10) {
				x := g.ival()
				x.val = 2000 + step
				switch r.IntN(3) {
				case 0:
					root = insert(root, tieNode(x, prioOf), w)
					m.insert(x)
				case 1:
					if len(m) > 0 {
						x = m[r.IntN(len(m))]
					}
					root, _ = remove(root, x.lo, x.hi, w)
					m.delete(x)
				default:
					if len(m) > 0 {
						x = m[r.IntN(len(m))]
						x.val = 3000 + step
						root = setItem(root, x.lo, x.hi, x, w)
						m.insert(x)
					}
				}
			}
			if shape(start) != startShape {
				t.Fatal("transaction changed the start treap")
			}
			versions = append(versions, version{start, nil, startShape})
			root = cloneNodes(root, nil)

		default: // rebuild with build: same set, same shape
			nb := buildFrom(m, prioOf)
			if shape(nb) != shape(root) {
				t.Fatalf("step %d: build gives another shape than the updates\n build:\n%s\n updates:\n%s",
					step, shape(nb), shape(root))
			}
		}

		checkTieTreap(t, root, m, prioOf)
	}

	// the shape depends only on the set: build and the updates agree
	if shape(buildFrom(m, prioOf)) != shape(root) {
		t.Fatal("build gives another shape than the updates")
	}

	for i, v := range versions {
		if shape(v.root) != v.shape {
			t.Fatalf("version %d changed", i)
		}
		if v.m != nil {
			checkTieTreap(t, v.root, v.m, prioOf)
		}
	}
}

// TestTiesInsertOrder: with many equal priorities, every insertion order
// gives the same treap.
func TestTiesInsertOrder(t *testing.T) {
	t.Parallel()
	for name, prioOf := range tiePrios {
		g := gen{r: rand.New(rand.NewPCG(1, 2)), width: 40, doms: 1}
		var m model
		for range 60 {
			m.insert(g.ival())
		}
		want := shape(buildFrom(m, prioOf))

		for p := range 20 {
			order := slices.Clone(m)
			rand.New(rand.NewPCG(uint64(p), 3)).Shuffle(len(order), func(i, j int) {
				order[i], order[j] = order[j], order[i]
			})
			var root *node[ival]
			for _, it := range order {
				root = insert(root, tieNode(it, prioOf), writer[ival]{})
			}
			if got := shape(root); got != want {
				t.Fatalf("%s, order %d: other shape\n got:\n%s\nwant:\n%s", name, p, got, want)
			}
		}
	}
}
