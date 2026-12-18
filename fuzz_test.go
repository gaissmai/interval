package interval

import (
	"math/rand/v2"
	"testing"
)

// FuzzModel runs random sequences of updates and queries against the
// reference model, see runModel.
func FuzzModel(f *testing.F) {
	f.Add(uint64(1), uint64(2), uint16(40), uint8(2), false)
	f.Add(uint64(3), uint64(4), uint16(5), uint8(1), false)
	f.Add(uint64(5), uint64(6), uint16(1000), uint8(3), true)

	f.Fuzz(func(t *testing.T, s1, s2 uint64, width uint16, doms uint8, wide bool) {
		g := gen{
			r:     rand.New(rand.NewPCG(s1, s2)),
			width: uint64(width%2000) + 1,
			doms:  int(doms%4) + 1,
			wide:  wide,
		}
		runModel(t, g, 60)
	})
}
