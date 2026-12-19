package interval_test

import (
	"encoding/binary"
	"fmt"
	"math/rand/v2"
	"net/netip"
	"testing"

	"github.com/gaissmai/interval"
)

// Benchmark data: 75% IPv4, 25% IPv6; 70% CIDR prefixes, 30% arbitrary
// ranges within a prefix. Queries are single addresses, half of them
// inside a stored range.

var benchSizes = []int{1_000, 10_000, 100_000, 1_000_000}

func u128ToAddr(k interval.Uint128, v4 bool) netip.Addr {
	if v4 {
		var b [4]byte
		binary.BigEndian.PutUint32(b[:], uint32(k.Lo))
		return netip.AddrFrom4(b)
	}
	var b [16]byte
	binary.BigEndian.PutUint64(b[:8], k.Hi)
	binary.BigEndian.PutUint64(b[8:], k.Lo)
	return netip.AddrFrom16(b)
}

func u128Less(a, b interval.Uint128) bool { return a.Hi < b.Hi || (a.Hi == b.Hi && a.Lo < b.Lo) }

// randIn returns a random value in [lo, hi].
func randIn(r *rand.Rand, lo, hi interval.Uint128) interval.Uint128 {
	if lo.Hi == hi.Hi {
		span := hi.Lo - lo.Lo + 1
		if span == 0 {
			return interval.Uint128{Hi: lo.Hi, Lo: r.Uint64()}
		}
		return interval.Uint128{Hi: lo.Hi, Lo: lo.Lo + r.Uint64N(span)}
	}
	k := interval.Uint128{Hi: lo.Hi + r.Uint64N(hi.Hi-lo.Hi+1), Lo: r.Uint64()}
	if k.Hi == lo.Hi && k.Lo < lo.Lo {
		k.Lo = lo.Lo
	}
	if k.Hi == hi.Hi && k.Lo > hi.Lo {
		k.Lo = hi.Lo
	}
	return k
}

func genRanges(r *rand.Rand, n int) []ipRange {
	out := make([]ipRange, n)
	for i := range out {
		v4 := r.IntN(4) != 0
		var k, m interval.Uint128 // address, host mask
		if v4 {
			host := 32 - (8 + r.IntN(25)) // /8 ... /32
			k.Lo = uint64(r.Uint32())
			if host > 0 {
				m.Lo = (uint64(1) << host) - 1
			}
		} else {
			host := 128 - (16 + r.IntN(49)) // /16 ... /64
			k = interval.Uint128{Hi: r.Uint64(), Lo: r.Uint64()}
			m.Lo = ^uint64(0)
			if host > 64 {
				m.Hi = (uint64(1) << (host - 64)) - 1
			}
		}
		lo := interval.Uint128{Hi: k.Hi &^ m.Hi, Lo: k.Lo &^ m.Lo}
		hi := interval.Uint128{Hi: lo.Hi | m.Hi, Lo: lo.Lo | m.Lo}
		if r.IntN(10) < 3 {
			a, b := randIn(r, lo, hi), randIn(r, lo, hi)
			if u128Less(b, a) {
				a, b = b, a
			}
			lo, hi = a, b
		}
		out[i] = ipRange{first: u128ToAddr(lo, v4), last: u128ToAddr(hi, v4)}
	}
	return out
}

func genQueries(r *rand.Rand, rs []ipRange, n int) []ipRange {
	out := make([]ipRange, n)
	for i := range out {
		var a netip.Addr
		switch {
		case r.IntN(2) == 0:
			x := rs[r.IntN(len(rs))]
			_, lo, hi := x.Bounds()
			a = u128ToAddr(randIn(r, lo, hi), x.first.Is4())
		case r.IntN(4) != 0:
			a = u128ToAddr(interval.Uint128{Lo: uint64(r.Uint32())}, true)
		default:
			a = u128ToAddr(interval.Uint128{Hi: r.Uint64(), Lo: r.Uint64()}, false)
		}
		out[i] = ipRange{first: a, last: a}
	}
	return out
}

type fixture struct {
	rules   []*Rule
	queries []ipRange
	tree    *interval.Tree[*Rule]
}

var fixtures = map[int]*fixture{}

func getFixture(n int) *fixture {
	if f, ok := fixtures[n]; ok {
		return f
	}
	r := rand.New(rand.NewPCG(uint64(n), 7))
	rs := genRanges(r, n)
	f := &fixture{queries: genQueries(r, rs, 1<<16)}
	for _, x := range rs {
		f.rules = append(f.rules, &Rule{ipRange: x})
	}
	f.tree = interval.New(f.rules...)
	fixtures[n] = f
	return f
}

var (
	sinkRule *Rule
	sinkBool bool
	sinkTree *interval.Tree[*Rule]
)

func BenchmarkNew(b *testing.B) {
	for _, n := range benchSizes {
		f := getFixture(n)
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				sinkTree = interval.New(f.rules...)
			}
			b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N*n), "ns/item")
		})
	}
}

func BenchmarkInsert(b *testing.B) {
	for _, n := range benchSizes {
		f := getFixture(n)
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			b.ReportAllocs()
			tree := f.tree.Clone()
			i := 0
			for b.Loop() {
				// the rules are stored already: Insert replaces them,
				// the tree size and shape stay; see BenchmarkDeleteInsert
				// for a structural insert
				tree.Insert(f.rules[i%n])
				i++
			}
		})
	}
}

func BenchmarkInsertPersist(b *testing.B) {
	for _, n := range benchSizes {
		f := getFixture(n)
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			b.ReportAllocs()
			r := rand.New(rand.NewPCG(1, 2))
			extra := genRanges(r, 1<<12)
			i := 0
			for b.Loop() {
				sinkTree = f.tree.InsertPersist(&Rule{ipRange: extra[i&(1<<12-1)]})
				i++
			}
		})
	}
}

func BenchmarkDeleteInsert(b *testing.B) {
	for _, n := range benchSizes {
		f := getFixture(n)
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			b.ReportAllocs()
			tree := f.tree.Clone()
			i := 0
			for b.Loop() {
				rule := f.rules[i%n]
				tree.Delete(rule)
				tree.Insert(rule)
				i++
			}
		})
	}
}

func BenchmarkLookup(b *testing.B) {
	for _, n := range benchSizes {
		f := getFixture(n)
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			b.ReportAllocs()
			i := 0
			for b.Loop() {
				sinkRule, sinkBool = f.tree.Lookup(f.queries[i&0xffff])
				i++
			}
		})
	}
}

func BenchmarkLookupOuter(b *testing.B) {
	for _, n := range benchSizes {
		f := getFixture(n)
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			b.ReportAllocs()
			i := 0
			for b.Loop() {
				sinkRule, sinkBool = f.tree.LookupOuter(f.queries[i&0xffff])
				i++
			}
		})
	}
}

func BenchmarkGet(b *testing.B) {
	for _, n := range benchSizes {
		f := getFixture(n)
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			b.ReportAllocs()
			i := 0
			for b.Loop() {
				sinkRule, sinkBool = f.tree.Get(f.rules[i%n])
				i++
			}
		})
	}
}

func BenchmarkOverlaps(b *testing.B) {
	for _, n := range benchSizes {
		f := getFixture(n)
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			b.ReportAllocs()
			i := 0
			for b.Loop() {
				sinkBool = f.tree.Overlaps(f.queries[i&0xffff])
				i++
			}
		})
	}
}

func BenchmarkSupersets(b *testing.B) {
	for _, n := range benchSizes {
		f := getFixture(n)
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			b.ReportAllocs()
			i := 0
			for b.Loop() {
				for r := range f.tree.Supersets(f.queries[i&0xffff]) {
					sinkRule = r
				}
				i++
			}
		})
	}
}

// BenchmarkBatch applies 1000 inserts to a tree, as a chain of persistent
// updates and as one transaction; per op is the whole batch.
func BenchmarkBatch(b *testing.B) {
	const batch = 1000
	for _, n := range benchSizes {
		f := getFixture(n)
		r := rand.New(rand.NewPCG(3, 4))
		extra := make([]*Rule, batch)
		for i, x := range genRanges(r, batch) {
			extra[i] = &Rule{ipRange: x}
		}

		b.Run(fmt.Sprintf("InsertPersist/%d", n), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				t := f.tree
				for _, rule := range extra {
					t = t.InsertPersist(rule)
				}
				sinkTree = t
			}
		})
		b.Run(fmt.Sprintf("Txn/%d", n), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				tx := f.tree.Txn()
				for _, rule := range extra {
					tx.Insert(rule)
				}
				sinkTree = tx.Commit()
			}
		})
	}
}
