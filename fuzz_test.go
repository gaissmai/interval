package interval

// Fuzz tests against the reference model, the sorted slice of
// model_test.go. go test runs only the seed corpus and the regressions in
// testdata/fuzz; fuzzing itself is started by hand, one target at a time:
//
//	go test -run='^$' -fuzz='^FuzzTreeOps$' -fuzztime=10m .
//	go test -run='^$' -fuzz='^FuzzTreeQueries$' -fuzztime=10m .
//
// # How it works
//
// The fuzzer knows nothing about intervals and trees: it generates and
// mutates byte slices and keeps those that reach new code. So every byte
// slice is read as a small program, a stream of instructions: insert this
// interval, delete that one, run a transaction. fuzzInput decodes the
// bytes, with two rules:
//
//   - every byte slice is valid: values are taken modulo, nothing is
//     rejected, the fuzzer wastes no time on inputs that are thrown away;
//   - if the data ends inside an instruction, the program just ends there,
//     without an error, and what was decoded so far is checked as usual.
//
// A changed operand byte, e.g. a bound or a sub instruction, often changes
// only one instruction; a changed header, length or count can shift the
// decoding of everything after it. Either way, most mutations keep most of
// the program, so the coverage feedback of the fuzzer can steer it to new
// cases. A fuzz target that only takes the seed of a random generator can't
// be steered: one flipped bit gives a completely different sequence.
//
// # Pools
//
// Random 128-bit bounds would almost never make two intervals touch, nest
// or share a bound. In pool mode every bound is one byte, mapped to one of
// a few values of a pool, pool[b % len(pool)]: then intervals collide,
// nest and meet all the time, and the extreme values appear. The header
// selects the pool, or raw mode with the bounds given byte by byte. See
// fuzzPools for what each pool is good for.
//
// # Example
//
// The bytes 00 | 00 00 01 05 | 02 00 02 03 as input of FuzzTreeOps, see
// TestFuzzInputExample:
//
//	00           header: pool mode, pool 0 = {0, 1, ..., 7}
//	00           instruction 0 % 10 = Insert
//	00 01 05     interval: flags 00 = domain 0, valid order;
//	             bounds 1 and 5: [1, 5]
//	02           instruction 2 = InsertPersist
//	00 02 03     interval: domain 0, [2, 3], covered by [1, 5]

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
)

// fuzzMaxOps bounds the instructions per input, fuzzMaxQueries the
// queries. The model scans all intervals for every query, the checks
// compare whole trees: the inputs must stay small to keep the fuzzer fast.
const (
	fuzzMaxOps     = 64
	fuzzMaxQueries = 64
)

const maxU64 = ^uint64(0)

// fuzzPools are the values of the bounds in pool mode, see Pools above.
// Each pool aims at other cases:
var fuzzPools = [][]Uint128{
	// small values: intervals nest densely, share bounds and meet,
	// [1, 3] and [3, 5] overlap in one point
	{{0, 0}, {0, 1}, {0, 2}, {0, 3}, {0, 4}, {0, 5}, {0, 6}, {0, 7}},

	// the extremes and the carry between the two words: 0 and 2^128-1,
	// the largest Lo below a Hi step and the first value after it
	{{0, 0}, {0, 1}, {0, maxU64}, {1, 0}, {1, 1}, {maxU64, maxU64 - 1}, {maxU64, maxU64}},

	// only the top bits of the words: intervals that differ in Hi alone,
	// in Lo alone, or in both
	{{0, 0}, {0, 1 << 63}, {1 << 63, 0}, {1 << 63, 1 << 63}, {maxU64, maxU64}},
}

// fuzzDoms are the domains, selected by the low bits of an interval's flags:
// the first ones, and 255, the largest, for the growth of the roots slice.
var fuzzDoms = []uint8{0, 1, 7, 255}

// fuzzInput decodes the fuzz data, see the example at the top of this
// file.
//
//	header    1 byte: bit 0 set = raw bounds, else pool mode;
//	          bits 1.. select the pool, modulo the number of pools
//	interval  1 byte flags: bits 0-1 select the domain from fuzzDoms;
//	          bit 7 set = keep the order of the bounds, an interval with
//	          lo > hi is invalid then; else the bounds are swapped if needed.
//	          Then the two bounds, lo and hi:
//	          pool mode: 1 byte each, mapped to the pool;
//	          raw mode: 1 byte length, modulo 17, then that many bytes,
//	          big endian, the low bytes of the value.
type fuzzInput struct {
	data []byte
	pos  int
	raw  bool
	pool []Uint128
}

func newFuzzInput(data []byte) *fuzzInput {
	in := &fuzzInput{data: data, pool: fuzzPools[0]}
	if h, ok := in.next(); ok {
		in.raw = h&1 == 1
		in.pool = fuzzPools[int(h>>1)%len(fuzzPools)]
	}
	return in
}

// next returns the next byte, false at the end of the data.
func (in *fuzzInput) next() (byte, bool) {
	if in.pos >= len(in.data) {
		return 0, false
	}
	b := in.data[in.pos]
	in.pos++
	return b, true
}

// bound decodes one bound.
func (in *fuzzInput) bound() (Uint128, bool) {
	b, ok := in.next()
	if !ok {
		return Uint128{}, false
	}
	if !in.raw {
		return in.pool[int(b)%len(in.pool)], true
	}

	var v Uint128
	for range int(b) % 17 {
		c, ok := in.next()
		if !ok {
			return Uint128{}, false
		}
		// shift the 128-bit value left by 8 bits and append c
		v.Hi = v.Hi<<8 | v.Lo>>56
		v.Lo = v.Lo<<8 | uint64(c)
	}
	return v, true
}

// ival decodes one interval, with val 0.
func (in *fuzzInput) ival() (ival, bool) {
	flags, ok := in.next()
	if !ok {
		return ival{}, false
	}
	lo, ok := in.bound()
	if !ok {
		return ival{}, false
	}
	hi, ok := in.bound()
	if !ok {
		return ival{}, false
	}
	if flags&0x80 == 0 && less(hi, lo) {
		lo, hi = hi, lo
	}
	return ival{dom: fuzzDoms[flags&3], lo: lo, hi: hi}, true
}

// ---- checks ----

// dumpTree returns the structure of the tree: the nodes in preorder with
// depth, bounds, item and priority. A version must keep it exactly, not
// only its content.
func dumpTree(t *Tree[ival]) string {
	var sb strings.Builder
	for dom, root := range t.roots {
		var walk func(n *node[ival], depth int)
		walk = func(n *node[ival], depth int) {
			if n == nil {
				return
			}
			fmt.Fprintf(&sb, "%d %d %v %d %d %d\n", dom, depth, n.item, n.item.val, n.prio, n.count)
			walk(n.left, depth+1)
			walk(n.right, depth+1)
		}
		walk(root, 0)
	}
	return sb.String()
}

// lookupModel returns the last covering interval in sort order.
func (m model) lookup(q ival) (ival, bool) {
	if less(q.hi, q.lo) {
		return ival{}, false
	}
	sup := m.filter(q, func(it ival) bool { return covers(it, q) })
	if len(sup) == 0 {
		return ival{}, false
	}
	return sup[len(sup)-1], true
}

// wantFprint returns the expected output of Fprint for the model, computed
// the naive way: the parent of an interval is the last interval before it
// in sort order, in the same domain, that covers it; an interval is the
// last child if no later interval has the same parent.
func wantFprint(m model) string {
	var sb strings.Builder
	sep := ""
	for i := 0; i < len(m); {
		j := i
		for j < len(m) && m[j].dom == m[i].dom {
			j++
		}
		block := m[i:j] // one domain

		parent := make([]int, len(block))
		for k := range block {
			parent[k] = -1
			for p := k - 1; p >= 0; p-- {
				if covers(block[p], block[k]) {
					parent[k] = p
					break
				}
			}
		}
		last := make([]bool, len(block))
		for k := range block {
			last[k] = true
			for l := k + 1; l < len(block); l++ {
				if parent[l] == parent[k] {
					last[k] = false
					break
				}
			}
		}

		noun := "intervals"
		if len(block) == 1 {
			noun = "interval"
		}
		fmt.Fprintf(&sb, "%sdomain %d (%d %s)\n", sep, block[0].dom, len(block), noun)
		for k := range block {
			// the padding: one segment per ancestor, root first
			var chain []int
			for p := parent[k]; p >= 0; p = parent[p] {
				chain = append(chain, p)
			}
			slices.Reverse(chain)
			for _, a := range chain {
				if last[a] {
					sb.WriteString("   ")
				} else {
					sb.WriteString("│  ")
				}
			}
			if last[k] {
				sb.WriteString("└─ ")
			} else {
				sb.WriteString("├─ ")
			}
			fmt.Fprintf(&sb, "%v\n", block[k])
		}
		sep = "\n"
		i = j
	}
	return sb.String()
}

// mustPanicFuzz fails if fn doesn't panic with a message containing want.
func mustPanicFuzz(t *testing.T, what, want string, fn func()) {
	t.Helper()
	defer func() {
		t.Helper()
		r := recover()
		if s, _ := r.(string); !strings.Contains(s, want) {
			t.Fatalf("%s: panic %v, want %q", what, r, want)
		}
	}()
	fn()
}

// fuzzModify runs one Modify through call, with the Op selected by sel,
// and compares the callback arguments, the result and the model.
func fuzzModify(t *testing.T, what string, m *model, q ival, sel byte, hit func(string),
	call func(cb func(ival, bool) (ival, Op)) (ival, bool),
) {
	t.Helper()
	op := Op(sel % 3)

	if less(q.hi, q.lo) {
		hit(what + " invalid")
		item, exists := call(func(ival, bool) (ival, Op) {
			t.Fatalf("%s(%v): callback called for invalid bounds", what, q)
			return ival{}, OpKeep
		})
		if exists || item != (ival{}) {
			t.Fatalf("%s(%v) invalid: got %v %v", what, q, item, exists)
		}
		return
	}
	hit(fmt.Sprintf("%s Op%d", what, op))

	i, found := m.find(q)
	var cbOld ival
	var cbFound, called bool
	item, exists := call(func(old ival, f bool) (ival, Op) {
		cbOld, cbFound, called = old, f, true
		return q, op
	})

	if !called || cbFound != found || (found && cbOld != (*m)[i]) {
		t.Fatalf("%s(%v): callback got %v %v, want found=%v", what, q, cbOld, cbFound, found)
	}

	switch op {
	case OpKeep:
		if exists != found || (found && item != (*m)[i]) {
			t.Fatalf("%s(%v) OpKeep: got %v %v", what, q, item, exists)
		}
	case OpStore:
		m.insert(q)
		if !exists || item != q {
			t.Fatalf("%s(%v) OpStore: got %v %v", what, q, item, exists)
		}
	case OpDelete:
		m.delete(q)
		if exists {
			t.Fatalf("%s(%v) OpDelete: exists", what, q)
		}
	}
}

// checkTxnReads compares the reads of a transaction with the model.
func checkTxnReads(t *testing.T, tx *Txn[ival], m model, q ival) {
	t.Helper()
	i, found := m.find(q)
	if got, ok := tx.Get(q); ok != found || (ok && got != m[i]) {
		t.Fatalf("Txn.Get(%v) = %v %v, want found=%v", q, got, ok, found)
	}
	want, wok := m.lookup(q)
	if got, ok := tx.Lookup(q); ok != wok || got != want {
		t.Fatalf("Txn.Lookup(%v) = %v %v, want %v %v", q, got, ok, want, wok)
	}
	if tx.Size() != len(m) {
		t.Fatalf("Txn.Size() = %d, want %d", tx.Size(), len(m))
	}
}

// ---- seeds ----

// encBound encodes a bound in raw mode: the length, then the bytes.
func encBound(v Uint128) []byte {
	var b []byte
	for v != (Uint128{}) {
		b = append(b, byte(v.Lo))
		v.Lo = v.Lo>>8 | v.Hi<<56
		v.Hi >>= 8
	}
	slices.Reverse(b)
	return append([]byte{byte(len(b))}, b...)
}

// encIval encodes an interval in raw mode; domIdx selects from fuzzDoms,
// keep keeps the order of the bounds.
func encIval(domIdx byte, lo, hi Uint128, keep bool) []byte {
	flags := domIdx & 3
	if keep {
		flags |= 0x80
	}
	return slices.Concat([]byte{flags}, encBound(lo), encBound(hi))
}

func u(v uint64) Uint128 { return Uint128{0, v} }

func fuzzSeed(parts ...[]byte) []byte { return slices.Concat(parts...) }

// instructions of FuzzTreeOps, op % 10
const (
	opsInsert = iota
	opsDelete
	opsInsertPersist
	opsDeletePersist
	opsModify
	opsModifyPersist
	opsTxn
	opsClone
	opsUnion
	opsNew
)

// sub instructions of a transaction, sub % 4; for txnModify sub >> 2
// selects the Op
const (
	txnInsert = iota
	txnDelete
	txnModify
	txnUnion
)

// fuzzOpsSeeds are the seeds of FuzzTreeOps, together they reach every
// branch, see TestFuzzOpsSeeds.
func fuzzOpsSeeds() [][]byte {
	b := func(v ...byte) []byte { return v }
	raw := b(1)
	a, c, d := encIval(0, u(10), u(20), false), encIval(0, u(12), u(15), false), encIval(1, u(5), u(30), false)
	bad := encIval(0, u(9), u(3), true)
	huge := encIval(3, Uint128{}, Uint128{maxU64, maxU64}, false)

	// the layout of an instruction: op, interval, then the extra byte of
	// Modify (sel), Txn (cnt, then sub; further updates as interval, sub)
	// and Union (cnt, then further intervals)
	seeds := [][]byte{
		// all instructions once, raw mode
		fuzzSeed(raw, b(opsInsert), a, b(opsInsert), c, b(opsInsertPersist), d,
			b(opsDelete), c, b(opsDeletePersist), a, b(opsClone), huge,
			b(opsUnion), a, b(9), c, b(opsUnion), d, b(1), c, b(opsNew), a),
		// invalid intervals in every instruction that takes one
		fuzzSeed(raw, b(opsInsert), bad, b(opsDelete), bad, b(opsInsertPersist), bad,
			b(opsDeletePersist), bad, b(opsModify), bad, b(0), b(opsModifyPersist), bad, b(1),
			b(opsTxn), bad, b(1, txnInsert), bad, b(txnModify)),
		// a transaction with every sub instruction, 5%8+1 = 6 updates
		fuzzSeed(raw, b(opsInsert), a, b(opsTxn), c, b(5, txnInsert), d, b(txnDelete),
			a, b(txnModify|0<<2), c, b(txnModify|1<<2), d, b(txnModify|2<<2), huge, b(txnUnion)),
		// the pools, an interval is flags, lo, hi
		b(0, opsInsert, 0, 1, 5, opsInsertPersist, 0, 2, 3, opsTxn, 0, 0, 7, 1, txnInsert, 0, 3, 3, txnDelete),
		b(2, opsInsert, 3, 0, 6, opsUnion, 0, 1, 2, 0, opsNew, 0, 0, 1),
		b(4, opsInsert, 2, 1, 4, opsModify, 0, 0, 4, 1, opsDelete, 2, 1, 4),
	}
	// Modify, ModifyPersist and Txn Modify with every Op
	for op := range byte(3) {
		seeds = append(seeds,
			fuzzSeed(raw, b(opsInsert), a, b(opsModify), a, b(op), b(opsModify), c, b(op),
				b(opsModifyPersist), a, b(op), b(opsModifyPersist), d, b(op),
				b(opsTxn), a, b(1, txnModify|op<<2), c, b(txnModify|op<<2)))
	}
	return seeds
}

// fuzzQueriesSeeds are the seeds of FuzzTreeQueries.
func fuzzQueriesSeeds() [][]byte {
	b := func(v ...byte) []byte { return v }
	return [][]byte{
		// pool 0: dense nesting, every query a stored interval or a point
		b(0, 8, 0, 0, 7, 0, 0, 6, 0, 1, 7, 0, 1, 5, 0, 2, 4, 0, 3, 3, 1, 0, 7, 0, 6, 7,
			0, 3, 3, 0, 2, 5, 0, 7, 7, 0x80, 5, 2, 1, 0, 7, 3, 1, 1),
		// pool 1: extremes and carry
		b(2, 6, 0, 0, 6, 0, 2, 3, 0, 3, 4, 0, 1, 1, 3, 0, 6, 0, 5, 6,
			0, 0, 0, 0, 6, 6, 0, 2, 3, 0x80, 6, 0, 3, 0, 6),
		// pool 2, raw
		b(4, 4, 0, 1, 2, 0, 0, 4, 0, 3, 3, 1, 1, 2, 0, 0, 0, 0, 4, 4, 0, 1, 1),
		fuzzSeed(b(1, 3), encIval(0, u(10), u(20), false), encIval(0, u(12), u(13), false),
			encIval(2, u(1), u(1000), false), encIval(0, u(12), u(12), false),
			encIval(0, u(25), u(30), false), encIval(0, u(20), u(5), true), encIval(2, u(0), u(0), false)),
	}
}

// ---- FuzzTreeOps ----

// FuzzTreeOps runs a program of updates on a tree and the model: in place,
// persistent, transactions, clones, unions, rebuilds with New. At the end
// tree and model must agree, and every version kept on the way must be
// unchanged, in structure and content.
func FuzzTreeOps(f *testing.F) {
	for _, s := range fuzzOpsSeeds() {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		fuzzTreeOps(t, data, func(string) {})
	})
}

// fuzzTreeOps is the body of FuzzTreeOps. It calls hit with the name of
// each branch it takes, for TestFuzzOpsSeeds.
func fuzzTreeOps(t *testing.T, data []byte, hit func(branch string)) {
	in := newFuzzInput(data)

	type version struct {
		t    *Tree[ival]
		m    model
		dump string
	}
	var versions []version

	tree, m := new(Tree[ival]), model{}
	shared := false // tree shares nodes with a version, no in place updates
	val := 0

	keep := func() {
		versions = append(versions, version{tree, m.clone(), dumpTree(tree)})
	}
	decouple := func() {
		if shared {
			tree, shared = tree.Clone(), false
		}
	}

LOOP:
	for ops := 0; ; ops++ {
		if ops == fuzzMaxOps {
			// at the cap the input is complete only if it is used up
			// exactly, the last instruction ended on its last byte
			if in.pos == len(in.data) {
				hit("complete")
			}
			break
		}
		op, ok := in.next()
		if !ok {
			hit("complete") // the data ended on an instruction border
			break
		}
		it, ok := in.ival()
		if !ok {
			break
		}
		val++
		it.val = val
		valid := !less(it.hi, it.lo)
		if valid {
			hit(fmt.Sprintf("domain %d", it.dom))
		} else {
			hit("invalid")
		}

		switch op % 10 {
		case opsInsert:
			hit("Insert")
			decouple()
			if !valid {
				mustPanicFuzz(t, "Insert", "invalid bounds", func() { tree.Insert(it) })
				break
			}
			tree.Insert(it)
			m.insert(it)

		case opsDelete:
			hit("Delete")
			decouple()
			tree.Delete(it)
			m.delete(it)

		case opsInsertPersist:
			hit("InsertPersist")
			if !valid {
				mustPanicFuzz(t, "InsertPersist", "invalid bounds", func() { tree.InsertPersist(it) })
				break
			}
			keep()
			tree, shared = tree.InsertPersist(it), true
			m.insert(it)

		case opsDeletePersist:
			hit("DeletePersist")
			keep()
			pt := tree.DeletePersist(it)
			if _, found := m.find(it); !found && pt != tree {
				t.Fatalf("DeletePersist(%v) of a missing interval: not the receiver", it)
			}
			tree, shared = pt, true
			m.delete(it)

		case opsModify, opsModifyPersist:
			sel, ok := in.next()
			if !ok {
				break LOOP
			}
			if op%10 == opsModify {
				decouple()
				fuzzModify(t, "Modify", &m, it, sel, hit, func(cb func(ival, bool) (ival, Op)) (ival, bool) {
					return tree.Modify(it, cb)
				})
			} else {
				keep()
				fuzzModify(t, "ModifyPersist", &m, it, sel, hit, func(cb func(ival, bool) (ival, Op)) (ival, bool) {
					var item ival
					var exists bool
					tree, item, exists = tree.ModifyPersist(it, cb)
					return item, exists
				})
				shared = true
			}

		case opsTxn:
			hit("Txn")
			// a transaction of 1..8 updates, the first one with it
			cnt, ok := in.next()
			if !ok {
				break LOOP
			}
			keep()
			tx := tree.Txn()
			// A transaction cut off by the end of the data commits the
			// updates decoded so far and ends the input; it doesn't end
			// on an instruction border, so it is not "complete".
			truncated := false
			for i := range int(cnt%8) + 1 {
				if i > 0 {
					if it, ok = in.ival(); !ok {
						truncated = true
						break
					}
					val++
					it.val = val
					valid = !less(it.hi, it.lo)
				}
				sub, ok := in.next()
				if !ok {
					truncated = true
					break
				}
				switch sub % 4 {
				case txnInsert:
					hit("Txn Insert")
					if !valid {
						mustPanicFuzz(t, "Txn.Insert", "invalid bounds", func() { tx.Insert(it) })
						break
					}
					tx.Insert(it)
					m.insert(it)
				case txnDelete:
					hit("Txn Delete")
					tx.Delete(it)
					m.delete(it)
				case txnModify:
					fuzzModify(t, "Txn Modify", &m, it, sub>>2, hit, func(cb func(ival, bool) (ival, Op)) (ival, bool) {
						return tx.Modify(it, cb)
					})
				default:
					hit("Txn Union")
					if valid {
						o := New(it)
						tx.Union(o)
						m.insert(it)
					}
				}
				// the transaction sees its own updates
				checkTxnReads(t, tx, m, it)
			}
			tree, shared = tx.Commit(), true
			if truncated {
				break LOOP
			}

		case opsClone:
			hit("Clone")
			// Clone, then change the clone in place
			keep()
			tree, shared = tree.Clone(), false
			if valid {
				tree.Insert(it)
				m.insert(it)
			}

		case opsUnion:
			// a tree of 1..8 intervals, the first one it; bit 3 of cnt
			// selects UnionPersist
			cnt, ok := in.next()
			if !ok {
				break LOOP
			}
			items := []ival{it}
			for range int(cnt % 8) {
				x, ok := in.ival()
				if !ok {
					break LOOP
				}
				val++
				x.val = val
				items = append(items, x)
			}
			var valids []ival
			for _, x := range items {
				if !less(x.hi, x.lo) {
					valids = append(valids, x)
				}
			}
			o := New(valids...)
			oDump := dumpTree(o)

			if cnt&8 != 0 {
				hit("UnionPersist")
				keep()
				tree, shared = tree.UnionPersist(o), true
			} else {
				hit("Union")
				decouple()
				tree.Union(o)
			}
			if dumpTree(o) != oDump {
				t.Fatal("Union changed its argument")
			}
			// New and the model agree: the last of equal items wins, and
			// the items of o win over those of the tree
			for _, x := range valids {
				m.insert(x)
			}

		default: // opsNew
			hit("New")
			nt := New(collect(tree.All())...)
			if !nt.Equal(tree) {
				t.Fatal("New(All()) is not Equal to the tree")
			}
			// the shape depends only on the content
			if dumpTree(nt) != dumpTree(tree) {
				t.Fatalf("New(All()) has another shape\n got:\n%s\nwant:\n%s", dumpTree(nt), dumpTree(tree))
			}
			tree, shared = nt, false
		}
	}

	checkTree(t, tree, m)
	for _, q := range m {
		checkQueries(t, tree, m, q)
	}

	for i, v := range versions {
		if got := dumpTree(v.t); got != v.dump {
			t.Fatalf("version %d: structure changed\n got:\n%s\nwant:\n%s", i, got, v.dump)
		}
		checkTree(t, v.t, v.m)
	}
}

// ---- FuzzTreeQueries ----

// FuzzTreeQueries builds a tree with New from the start of the input and
// asks the rest of it as queries: all queries of Tree, the reads of a
// transaction, and Fprint against a naive rendering.
//
//	header  as in FuzzTreeOps
//	count   1 byte, the number of intervals, modulo 33; invalid ones are
//	        skipped
//	        then the intervals, then queries up to the end of the data
func FuzzTreeQueries(f *testing.F) {
	for _, s := range fuzzQueriesSeeds() {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		fuzzTreeQueries(t, data, func(string) {})
	})
}

func fuzzTreeQueries(t *testing.T, data []byte, hit func(branch string)) {
	in := newFuzzInput(data)
	cnt, ok := in.next()
	if !ok {
		return
	}

	var items []ival
	m := model{}
	allItems := true // all declared intervals were decoded
	for i := range int(cnt % 33) {
		it, ok := in.ival()
		if !ok {
			// the data ended before all declared intervals: check what
			// was decoded, but the input is not complete
			hit("partial")
			allItems = false
			break
		}
		if less(it.hi, it.lo) {
			continue
		}
		it.val = i
		items = append(items, it)
		m.insert(it)
	}

	tree := New(items...)
	checkTree(t, tree, m)
	if got, want := tree.String(), wantFprint(m); got != want {
		t.Fatalf("Fprint:\n%s\nwant:\n%s", got, want)
	}

	if !allItems {
		return
	}

	tx := tree.Txn()
	for queries := 0; ; queries++ {
		if queries == fuzzMaxQueries {
			// at the cap complete only if the input is used up exactly
			if in.pos == len(in.data) {
				hit("complete")
			}
			break
		}
		start := in.pos
		q, ok := in.ival()
		if !ok {
			// complete only at a query border; a query cut off after its
			// flags or its first bound is a partial record
			if in.pos == start {
				hit("complete")
			} else {
				hit("partial")
			}
			break
		}
		if less(q.hi, q.lo) {
			hit("invalid query")
		} else if _, found := m.find(q); found {
			hit("stored query")
		} else {
			hit("query")
		}
		checkQueries(t, tree, m, q)
		checkTxnReads(t, tx, m, q)
	}
}

// ---- tests of the fuzz setup ----

// TestFuzzInputExample decodes the example at the top of this file, so the
// example can't go stale, and runs it through FuzzTreeOps.
func TestFuzzInputExample(t *testing.T) {
	t.Parallel()
	data := []byte{0x00, 0x00, 0x00, 0x01, 0x05, 0x02, 0x00, 0x02, 0x03}

	in := newFuzzInput(data)
	if in.raw || !slices.Equal(in.pool, fuzzPools[0]) {
		t.Fatalf("header: raw %v, pool %v, want pool mode with pool 0", in.raw, in.pool)
	}
	for _, want := range []struct {
		op byte
		it ival
	}{
		{opsInsert, mk(0, 1, 5)},
		{opsInsertPersist, mk(0, 2, 3)},
	} {
		op, ok := in.next()
		if !ok || op%10 != want.op {
			t.Fatalf("instruction %d, %v, want %d", op, ok, want.op)
		}
		it, ok := in.ival()
		if !ok || it != want.it {
			t.Fatalf("interval %v, %v, want %v", it, ok, want.it)
		}
	}
	if _, ok := in.next(); ok {
		t.Fatal("bytes left after the example")
	}

	fuzzTreeOps(t, data, func(string) {})
}

// TestFuzzRawBound checks the raw encoding of the bounds, also across the
// two words.
func TestFuzzRawBound(t *testing.T) {
	t.Parallel()
	for _, v := range []Uint128{{}, {0, 1}, {0, maxU64}, {1, 0}, {0x0102, 0x030405060708090a}, {maxU64, maxU64}} {
		in := newFuzzInput(append([]byte{1}, encBound(v)...))
		if got, ok := in.bound(); !ok || got != v {
			t.Errorf("bound %x: got %x %v", v, got, ok)
		}
	}
}

// TestFuzzOpsSeeds: the seeds of FuzzTreeOps end on an instruction border,
// and together they reach every branch.
func TestFuzzOpsSeeds(t *testing.T) {
	t.Parallel()
	all := map[string]bool{}
	for i, data := range fuzzOpsSeeds() {
		seen := map[string]bool{}
		fuzzTreeOps(t, data, func(branch string) { seen[branch] = true })
		if !seen["complete"] {
			t.Errorf("seed %d: ends inside an instruction", i)
		}
		maps.Copy(all, seen)
	}

	want := []string{
		"domain 0", "domain 1", "domain 255", "invalid",
		"Insert", "Delete", "InsertPersist", "DeletePersist", "Txn", "Clone",
		"Union", "UnionPersist", "New",
		"Txn Insert", "Txn Delete", "Txn Union",
		"Modify invalid", "ModifyPersist invalid", "Txn Modify invalid",
	}
	for op := range 3 {
		want = append(want,
			fmt.Sprintf("Modify Op%d", op),
			fmt.Sprintf("ModifyPersist Op%d", op),
			fmt.Sprintf("Txn Modify Op%d", op))
	}
	for _, branch := range want {
		if !all[branch] {
			t.Errorf("no seed reaches %q", branch)
		}
	}
}

// TestFuzzQueriesSeeds: the seeds of FuzzTreeQueries end on a query
// border and reach every kind of query.
func TestFuzzQueriesSeeds(t *testing.T) {
	t.Parallel()
	all := map[string]bool{}
	for i, data := range fuzzQueriesSeeds() {
		seen := map[string]bool{}
		fuzzTreeQueries(t, data, func(branch string) { seen[branch] = true })
		if !seen["complete"] {
			t.Errorf("seed %d: ends inside a query", i)
		}
		maps.Copy(all, seen)
	}
	for _, branch := range []string{"invalid query", "stored query", "query"} {
		if !all[branch] {
			t.Errorf("no seed reaches %q", branch)
		}
	}
}

// TestFuzzCap: at the instruction or query cap, an input is complete if
// the last permitted record used it up exactly, and not if bytes remain.
func TestFuzzCap(t *testing.T) {
	t.Parallel()
	insert := encIval(0, u(1), u(2), false)
	ops := []byte{1}
	for range fuzzMaxOps {
		ops = append(ops, opsInsert)
		ops = append(ops, insert...)
	}

	queries := []byte{1, 1}
	queries = append(queries, insert...)
	for range fuzzMaxQueries {
		queries = append(queries, insert...)
	}

	for _, tc := range []struct {
		name     string
		run      func(t *testing.T, data []byte, hit func(string))
		data     []byte
		complete bool
		partial  bool // a cut record, reported apart from complete
	}{
		{"ops exactly at the cap", fuzzTreeOps, ops, true, false},
		{"ops with a byte after the cap", fuzzTreeOps, append(slices.Clone(ops), 0), false, false},
		{"ops cut in the last record", fuzzTreeOps, ops[:len(ops)-1], false, false},
		{"queries exactly at the cap", fuzzTreeQueries, queries, true, false},
		{"queries with a byte after the cap", fuzzTreeQueries, append(slices.Clone(queries), 0), false, false},
		{"queries cut in the last record", fuzzTreeQueries, queries[:len(queries)-1], false, true},
		{"queries cut after the flags of a query", fuzzTreeQueries, queries[:2+len(insert)+1], false, true},
		{"intervals cut, two declared, one given", fuzzTreeQueries, fuzzSeed([]byte{1, 2}, insert), false, true},
		{"intervals cut inside the first", fuzzTreeQueries, fuzzSeed([]byte{1, 2}, insert[:2]), false, true},
	} {
		seen := map[string]bool{}
		tc.run(t, tc.data, func(branch string) { seen[branch] = true })
		if seen["complete"] != tc.complete || seen["partial"] != tc.partial {
			t.Errorf("%s: complete = %v, partial = %v, want %v, %v",
				tc.name, seen["complete"], seen["partial"], tc.complete, tc.partial)
		}
	}
}
