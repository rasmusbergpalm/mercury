package engine

import "testing"

// smallCatalog is a catalog for unit tests: the goods every economy has,
// grain, bread and coal, fuel (wood or coal), and the need for food.
func smallCatalog(t *testing.T) *Catalog {
	t.Helper()
	goods := []Good{
		{Name: "transport", Bulk: 0.1, Service: true},
		{Name: "construction", Service: true, Wear: 0.001},
		{Name: "grain", Bulk: 1.5, Spoilage: 0.05},
		{Name: "bread", Bulk: 1, Spoilage: 0.2},
		{Name: "coal", Bulk: 2},
		{Name: "wood", Bulk: 2},
	}
	c, err := NewCatalog(goods,
		[]Composite{{Name: "fuel", Goods: []GoodID{4, 5}, Sigma: 3}},
		[]Need{{Name: "food", Tier: Basic, Goods: []GoodID{3}, Sigma: 2, Weight: 1, Requirement: 0.5}})
	if err != nil {
		t.Fatal(err)
	}
	return c
}
