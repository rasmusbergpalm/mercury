package engine_test

import (
	"testing"

	. "github.com/rasmusbergpalm/mercury/engine"
	"github.com/rasmusbergpalm/mercury/examples/europe1820"
	"github.com/rasmusbergpalm/mercury/examples/jsondata"
)

// The tests outside the package run on Europe around 1820: its catalog,
// under the names the tests use, and its recipe book.
var (
	cat            = europe1820.Catalog
	G              = cat.G
	Goods          = cat.Goods
	NumGoods       = cat.NumGoods
	Needs          = cat.Needs
	Transport      = cat.Transport
	ConsumerGoods  = cat.ConsumerGoods
	TierOf         = cat.TierOf
	Demand         = cat.Demand
	Utility        = cat.Utility
	SubsistenceMet = cat.SubsistenceMet
)

// worldOf is an economy of regions, one of each of Europe 1820's terrains
// given (named A, B, ...), with that terrain's producers and every
// processing firm, joined by links.
func worldOf(t *testing.T, terrains []string, links []Link) *Economy {
	t.Helper()
	var regions []*Region
	for i, tn := range terrains {
		firms, err := europe1820.Firms(europe1820.TerrainSites(tn))
		if err != nil {
			t.Fatal(err)
		}
		r, err := NewRegion(cat, string(rune('A'+i)), firms, 0)
		if err != nil {
			t.Fatal(err)
		}
		regions = append(regions, r)
	}
	w, err := NewEconomy(regions, links, 1)
	if err != nil {
		t.Fatal(err)
	}
	return w
}

// processing are Europe 1820's processing recipes.
func processing() []jsondata.Recipe { return europe1820.Recipes.Processing }

// newFirm is a firm of Europe 1820's goods with one method.
func newFirm(name, output string, tfp float64, factors []Factor, cash float64) *Firm {
	f, err := NewFirm(cat, FirmSpec{Name: name, Output: output, Cash: cash, Methods: []MethodSpec{{TFP: tfp, Factors: factors}}})
	if err != nil {
		panic(err)
	}
	return f
}

// bareRegion is a region of Europe 1820's goods with no firms.
func bareRegion(name string) *Region {
	r, err := NewRegion(cat, name, nil, 0)
	if err != nil {
		panic(err)
	}
	return r
}
