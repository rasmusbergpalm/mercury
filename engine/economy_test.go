package engine_test

import (
	"testing"

	. "github.com/rasmusbergpalm/mercury/engine"
)

// A bad economy is refused, and the one in use stays.
func TestSetEconomyRefusesBadEconomies(t *testing.T) {
	n := NumGoods
	good := func(names ...string) []Good {
		var out []Good
		for _, n := range names {
			out = append(out, Good{Name: n, Bulk: 1})
		}
		return out
	}
	for _, e := range []Economy{
		{Goods: good("transport")},                              // no construction
		{Goods: good("transport", "construction", "transport")}, // a name twice
		{Goods: good("transport", "construction"), Composites: []Composite{{Name: "fuel", Goods: []GoodID{5}, Sigma: 2}}},
		{Goods: good("transport", "construction"), Needs: []Need{{Name: "food", Tier: Basic, Goods: nil, Sigma: 2, Weight: 1, Requirement: 1}}},
		{Goods: good("transport", "construction"), Needs: []Need{{Name: "food", Tier: NumTiers, Goods: []GoodID{0}, Sigma: 2, Weight: 1, Requirement: 1}}},
	} {
		if err := SetEconomy(e); err == nil {
			t.Errorf("a bad economy accepted: %+v", e)
		}
	}
	if NumGoods != n || Goods[G("bread")].Name != "bread" {
		t.Error("a refused economy changed the one in use")
	}
}
