package interval_test

import (
	"encoding/binary"
	"fmt"
	"net/netip"
	"strings"
	"sync/atomic"

	"github.com/gaissmai/interval"
)

// ipRange is a minimal IP range for the examples. A real application would
// use the IPRange type of github.com/gaissmai/iprange.
type ipRange struct {
	first, last netip.Addr
	name        string // for printing
}

// Bounds implements interval.Interval: IPv4 in domain 0, IPv6 in domain 1.
func (r ipRange) Bounds() (dom uint8, lo, hi interval.Uint128) {
	if r.first.Is4() {
		return 0, addrToUint128(r.first), addrToUint128(r.last)
	}
	return 1, addrToUint128(r.first), addrToUint128(r.last)
}

func (r ipRange) String() string { return r.name }

func addrToUint128(a netip.Addr) interval.Uint128 {
	if a.Is4() {
		b := a.As4()
		return interval.Uint128{Lo: uint64(binary.BigEndian.Uint32(b[:]))}
	}
	b := a.As16()
	return interval.Uint128{Hi: binary.BigEndian.Uint64(b[:8]), Lo: binary.BigEndian.Uint64(b[8:])}
}

// mustRange parses "10.0.0.0/8", "10.0.0.3-10.0.0.17" or a single address.
func mustRange(s string) ipRange {
	if first, last, ok := strings.Cut(s, "-"); ok {
		return ipRange{netip.MustParseAddr(first), netip.MustParseAddr(last), s}
	}
	if !strings.Contains(s, "/") {
		a := netip.MustParseAddr(s)
		return ipRange{a, a, s}
	}
	p := netip.MustParsePrefix(s).Masked()
	first := p.Addr()
	b := first.AsSlice()
	for i := p.Bits(); i < len(b)*8; i++ {
		b[i/8] |= 0x80 >> (i % 8)
	}
	last, _ := netip.AddrFromSlice(b)
	return ipRange{first, last, s}
}

// Rule is an item with a payload: it embeds the range and with it the
// method Bounds.
type Rule struct {
	ipRange
	Action string
}

func (r *Rule) String() string { return r.name + " " + r.Action }

func Example() {
	acl := interval.New(
		&Rule{mustRange("0.0.0.0/0"), "deny"},
		&Rule{mustRange("10.0.0.0/8"), "allow"},
		&Rule{mustRange("10.0.0.3-10.0.0.17"), "deny"},
		&Rule{mustRange("10.0.1.0/24"), "log"},
		&Rule{mustRange("::/0"), "deny"},
		&Rule{mustRange("2001:db8::/32"), "allow"},
	)

	fmt.Print(acl)

	// queries take any Interval, not only *Rule
	for _, ip := range []string{"10.0.0.5", "10.0.0.20", "192.168.1.1", "2001:db8::1"} {
		rule, _ := acl.Lookup(mustRange(ip))
		fmt.Printf("%-12s -> %s\n", ip, rule.Action)
	}

	fmt.Println("supersets of 10.0.0.5:")
	for rule := range acl.Supersets(mustRange("10.0.0.5")) {
		fmt.Println("  ", rule)
	}

	// Output:
	// domain 0 (4 intervals)
	// └─ 0.0.0.0/0 deny
	//    └─ 10.0.0.0/8 allow
	//       ├─ 10.0.0.3-10.0.0.17 deny
	//       └─ 10.0.1.0/24 log
	//
	// domain 1 (2 intervals)
	// └─ ::/0 deny
	//    └─ 2001:db8::/32 allow
	// 10.0.0.5     -> deny
	// 10.0.0.20    -> allow
	// 192.168.1.1  -> deny
	// 2001:db8::1  -> allow
	// supersets of 10.0.0.5:
	//    0.0.0.0/0 deny
	//    10.0.0.0/8 allow
	//    10.0.0.3-10.0.0.17 deny
}

func ExampleTree_Modify() {
	type counter struct {
		ipRange
		hits int
	}

	var stats interval.Tree[counter]
	for _, s := range []string{"10.0.0.0/8", "10.0.0.0/8", "::1", "10.0.0.0/8"} {
		q := mustRange(s)
		stats.Modify(q, func(old counter, found bool) (counter, interval.Op) {
			return counter{q, old.hits + 1}, interval.OpStore
		})
	}

	for c := range stats.All() {
		fmt.Println(c.name, c.hits)
	}

	// Output:
	// 10.0.0.0/8 3
	// ::1 1
}

func ExampleTree_InsertPersist() {
	var current atomic.Pointer[interval.Tree[*Rule]]
	current.Store(new(interval.Tree[*Rule]))

	// the writer publishes new versions
	current.Store(current.Load().InsertPersist(&Rule{mustRange("10.0.0.0/8"), "allow"}))
	snapshot := current.Load()
	current.Store(current.Load().InsertPersist(&Rule{mustRange("10.1.0.0/16"), "deny"}))

	// readers use the version they loaded, without locks
	q := mustRange("10.1.2.3")
	old, _ := snapshot.Lookup(q)
	now, _ := current.Load().Lookup(q)
	fmt.Println(old.Action, now.Action)

	// Output:
	// allow deny
}

func ExampleTree_Overlapping() {
	reservations := interval.New(
		mustRange("192.168.0.10-192.168.0.19"),
		mustRange("192.168.0.20-192.168.0.29"),
		mustRange("192.168.0.30-192.168.0.39"),
	)

	request := mustRange("192.168.0.25-192.168.0.32")
	for r := range reservations.Overlapping(request) {
		fmt.Println("conflict:", r)
	}

	// Output:
	// conflict: 192.168.0.20-192.168.0.29
	// conflict: 192.168.0.30-192.168.0.39
}

func ExampleTree_Txn() {
	var current atomic.Pointer[interval.Tree[*Rule]]
	current.Store(interval.New(&Rule{mustRange("10.0.0.0/8"), "allow"}))
	before := current.Load()

	// many updates, one new tree; the readers keep using the old one
	tx := current.Load().Txn()
	tx.Insert(&Rule{mustRange("10.1.0.0/16"), "deny"})
	tx.Insert(&Rule{mustRange("10.2.0.0/16"), "log"})
	tx.Delete(mustRange("10.0.0.0/8"))
	current.Store(tx.Commit())

	fmt.Print(before)
	fmt.Println("---")
	fmt.Print(current.Load())

	// Output:
	// domain 0 (1 interval)
	// └─ 10.0.0.0/8 allow
	// ---
	// domain 0 (2 intervals)
	// ├─ 10.1.0.0/16 deny
	// └─ 10.2.0.0/16 log
}
