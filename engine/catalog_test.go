package engine_test

import (
	"testing"

	. "github.com/rasmusbergpalm/mercury/engine"
)

// A catalog's goods, composites and needs must fit together.
func TestNewCatalogRefusesBadCatalogs(t *testing.T) {
	good := func(names ...string) []Good {
		var out []Good
		for _, n := range names {
			out = append(out, Good{Name: n, Bulk: 1})
		}
		return out
	}
	base := good("transport", "construction", "bread")
	food := []Need{{Name: "food", Tier: Basic, Goods: []GoodID{2}, Sigma: 2, Weight: 1, Requirement: 1}}
	if c, err := NewCatalog(base, nil, food); err != nil || c.G("bread") != 2 || c.Transport != 0 || len(c.Tradable) != 3 {
		t.Fatalf("a good catalog refused (%v), or read wrong", err)
	}
	for _, c := range []struct {
		goods      []Good
		composites []Composite
		needs      []Need
	}{
		{good("transport"), nil, nil},                              // no construction
		{good("transport", "construction", "transport"), nil, nil}, // a name twice
		{base, []Composite{{Name: "fuel", Goods: []GoodID{5}, Sigma: 2}}, nil},
		{base, []Composite{{Name: "bread", Goods: []GoodID{2}, Sigma: 2}}, nil}, // a good's name
		{base, nil, []Need{{Name: "food", Tier: Basic, Goods: nil, Sigma: 2, Weight: 1, Requirement: 1}}},
		{base, nil, []Need{{Name: "food", Tier: NumTiers, Goods: []GoodID{2}, Sigma: 2, Weight: 1, Requirement: 1}}},
	} {
		if _, err := NewCatalog(c.goods, c.composites, c.needs); err == nil {
			t.Errorf("a bad catalog accepted: %+v", c)
		}
	}
}

// Two economies of different catalogs live side by side: neither's goods
// are the other's.
func TestEconomiesOfDifferentCatalogs(t *testing.T) {
	small, err := NewCatalog([]Good{{Name: "transport", Bulk: 0.1, Service: true}, {Name: "construction", Service: true}, {Name: "fish", Bulk: 1}},
		nil, []Need{{Name: "food", Tier: Basic, Goods: []GoodID{2}, Sigma: 2, Weight: 1, Requirement: 0.5}})
	if err != nil {
		t.Fatal(err)
	}
	fishery, err := NewFirm(small, FirmSpec{Name: "Fishery", Output: "fish", Cash: 10, Methods: []MethodSpec{{TFP: 2, Factors: []Factor{Labor(0.6)}}}})
	if err != nil {
		t.Fatal(err)
	}
	isle, err := NewRegion(small, "isle", []*Firm{fishery}, 0)
	if err != nil {
		t.Fatal(err)
	}
	a, err := NewEconomy([]*Region{isle}, nil, 1)
	if err != nil {
		t.Fatal(err)
	}
	b := worldOf(t, []string{"plains"}, nil)
	for range 50 {
		a.Step()
		b.Step()
	}
	if a.NumGoods != 3 || len(a.Regions[0].Markets) != 3 || b.NumGoods != NumGoods {
		t.Errorf("goods: %d and %d", a.NumGoods, b.NumGoods)
	}
	if p := a.Regions[0].Markets[a.G("fish")].Price; !(p > 0) {
		t.Errorf("fish at %v", p)
	}
	if _, err := NewFirm(small, FirmSpec{Name: "Mill", Output: "flour", Methods: []MethodSpec{{TFP: 1, Factors: []Factor{Labor(0.5)}}}}); err == nil {
		t.Error("a firm of a good the catalog lacks made")
	}
	other, _ := NewRegion(small, "other", nil, 0)
	if _, err := NewEconomy([]*Region{bareRegion("vale"), other}, nil, 1); err == nil {
		t.Error("an economy of regions of two catalogs made")
	}
}
