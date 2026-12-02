package game

import (
	"github.com/rasmusbergpalm/mercury/examples/europe1820"
	"math"
	"sort"
	"testing"

	"github.com/rasmusbergpalm/mercury/engine"
)

func relDiff(a, b float64) float64 {
	return math.Abs(a-b) / math.Max(math.Max(math.Abs(a), math.Abs(b)), 1e-6)
}

// newTestWorld is the economy's world (engine.NewWorld) on DefaultMap as
// a game without nations.
func newTestWorld(t *testing.T, cost float64) *World {
	t.Helper()
	w, err := worldOn(cost, DefaultMap)
	if err != nil {
		t.Fatal(err)
	}
	return w
}

// worldOn is the economy's world on a hex map as a game without nations.
func worldOn(cost float64, rows []string) (*World, error) {
	m, err := europe1820.NewHexMap(rows, nil)
	if err != nil {
		return nil, err
	}
	e, err := m.World(cost)
	if err != nil {
		return nil, err
	}
	return wrap(e, m), nil
}

func testPrices() []float64 {
	p := make([]float64, NumGoods)
	for i := range p {
		p[i] = 1 + float64(i%7)*0.7
	}
	return p
}

// median of xs (1 if empty); xs is reordered.
func median(xs []float64) float64 {
	if len(xs) == 0 {
		return 1
	}
	sort.Float64s(xs)
	if n := len(xs); n%2 == 1 {
		return xs[n/2]
	}
	n := len(xs)
	return (xs[n/2-1] + xs[n/2]) / 2
}

// the economy's names the tests use
const (
	UnsuppliedPriceCap = engine.UnsuppliedPriceCap
	ParallelMin        = engine.ParallelMin
	PopGrowthSlope     = engine.PopGrowthSlope
	PopGrowthNeutral   = engine.PopGrowthNeutral
	MigrationRate      = engine.MigrationRate
	SizeBonusPop       = engine.SizeBonusPop
	SizeBonusExp       = engine.SizeBonusExp
	OwnerPeopleShare   = engine.OwnerPeopleShare
	LaborFactor        = engine.LaborFactor
	GoodFactor         = engine.GoodFactor
	CompositeFactor    = engine.CompositeFactor
	MinPrice           = engine.MinPrice
)

func MovePeople(from, to *Region, n float64) { engine.MovePeople(from.Region, to.Region, n) }
func MigrationShare(from, to *Region, gap, hop float64) float64 {
	return engine.MigrationShare(from.Region, to.Region, gap, hop)
}
