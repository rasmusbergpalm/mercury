package engine

import (
	"math"
	"sort"
)

// settledMove is how far a good's price may move in a period for it to count
// towards that period's growth.
const settledMove = 2.0

// gdpWarmup is how many ticks the chain waits before it starts: every price
// starts at £1, and the first periods' prices are the markets finding their
// feet, not prices to measure by. Until then real GDP is the period's pounds.
const gdpWarmup = 90

// GDPChain measures a tile's real GDP: its value added at constant prices,
// in pounds of the first period. Each tick it adds up the tile's net output
// (what its firms made less the goods they and its merchants used up, plus
// the work of outside employers) and what the goods traded for; each period it links the period's
// average to the last one with a Fisher index, so the quantities are valued
// at both periods' prices and the result does not drift as relative prices
// change. Money only changes hands, so with a fixed money stock it is
// quantities, not pounds, that show growth.
//
// Only prices goods actually traded at count: a good nobody sells has a
// price that means nothing. A good counts towards a period's growth only if
// it traded in that period and the one before, and its price moved less than
// settledMove-fold against the typical good's.
type GDPChain struct {
	Level     float64   // real GDP per tick, in pounds of the first period
	PrevNet   []float64 `json:",omitempty"` // last period's average net output, per good
	PrevPrice []float64 `json:",omitempty"` // and its average traded prices (0: not traded)
	AccNet    []float64 `json:",omitempty"` // this period so far: summed per-tick net output
	AccValue  []float64 `json:",omitempty"` // summed value traded
	AccVolume []float64 `json:",omitempty"` // summed volume traded
	Ticks     int
	Group     int // the group that held the tile at the last link, plus one (0: none)
}

// gdpLink is one tile's part in a period's link: its net output valued at
// last period's and this period's prices, both periods' quantities (settled
// goods only), and this period's value at its own prices.
type gdpLink struct {
	l0, l1, q0, q1, now float64
}

// chain moves a real GDP level on by a period: by the Fisher index, the
// geometric mean of Laspeyres (last period's prices) and Paasche (this
// period's) growth. With nothing to chain from it starts at this period's
// pounds; a period that can't be measured (net output worth nothing at one
// period's prices) leaves it where it was.
func chain(level float64, k gdpLink) float64 {
	switch {
	case level <= 0:
		return k.now
	case k.l0 <= 0 || k.q0 <= 0 || k.l1 <= 0 || k.q1 <= 0:
		return level
	default:
		return level * math.Sqrt(k.l1/k.l0*k.q1/k.q0)
	}
}

// median of xs (1 if empty); xs is reordered.
func median(xs []float64) float64 {
	if len(xs) == 0 {
		return 1
	}
	sort.Float64s(xs)
	if n := len(xs); n%2 == 1 {
		return xs[n/2]
	} else {
		return (xs[n/2-1] + xs[n/2]) / 2
	}
}

func value(p, q []float64) float64 {
	s := 0.0
	for g := range p {
		s += p[g] * q[g]
	}
	return s
}

func (c GDPChain) Clone() GDPChain {
	cp := func(x []float64) []float64 { return append([]float64(nil), x...) }
	return GDPChain{c.Level, cp(c.PrevNet), cp(c.PrevPrice), cp(c.AccNet), cp(c.AccValue), cp(c.AccVolume), c.Ticks, c.Group}
}

// Valid says whether a restored chain fits an economy of n goods.
func (c GDPChain) Valid(n int) bool {
	for _, x := range [][]float64{c.PrevNet, c.PrevPrice, c.AccNet, c.AccValue, c.AccVolume} {
		if x != nil && len(x) != n+1 {
			return false
		}
	}
	return (c.PrevNet == nil) == (c.PrevPrice == nil) && (c.AccNet == nil) == (c.AccValue == nil) &&
		(c.AccNet == nil) == (c.AccVolume == nil) && c.Ticks >= 0 && c.Level >= 0
}
