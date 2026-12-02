package engine

import (
	"math"
	"testing"
)

// A region has the firms it is given, in their order, and people, a few
// of them owners; it works on its own.
func TestNewRegionTakesItsFirms(t *testing.T) {
	c := smallCatalog(t)
	firm := func(name, output string, factors ...Factor) *Firm {
		f, err := NewFirm(c, FirmSpec{Name: name, Output: output, Cash: 10, Methods: []MethodSpec{{TFP: 1, Factors: factors}}})
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	farm, mill := firm("Farm", "grain", Labor(0.6)), firm("Bakery", "bread", Labor(0.3), Input("grain", 0.5))
	r, err := NewRegion(c, "vale", []*Firm{farm, mill}, 50)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Firms) != 2 || r.Firms[0] != farm || r.Firms[1] != mill || len(r.Markets) != c.NumGoods {
		t.Errorf("firms %v, %d markets", r.Firms, len(r.Markets))
	}
	if math.Abs(r.Population()-50) > 1e-9 || len(r.ClassPops(Owners)) != 1 {
		t.Errorf("%v people, owners %v", r.Population(), r.ClassPops(Owners))
	}
	for range 30 { // alone: no economy, no links
		r.Plan()
		r.LaborMarket()
		r.GoodsMarkets()
		r.Produce()
	}
	if bread := r.Markets[c.G("bread")]; !(bread.Price > 0) || !(mill.LastOutput > 0) {
		t.Errorf("bread at %v, the bakery made %v", bread.Price, mill.LastOutput)
	}
	other := smallCatalog(t)
	stranger, _ := NewFirm(other, FirmSpec{Name: "Farm", Output: "grain", Methods: []MethodSpec{{TFP: 1, Factors: []Factor{Labor(0.6)}}}})
	for _, firms := range [][]*Firm{{farm, nil}, {farm, farm}, {stranger}} {
		if _, err := NewRegion(c, "bad", firms, 0); err == nil {
			t.Errorf("bad firms accepted: %v", firms)
		}
	}
	if _, err := NewRegion(c, "bad", nil, -1); err == nil {
		t.Error("negative people accepted")
	}
	if err := r.AddFirm(stranger); err == nil {
		t.Error("a firm of another catalog added")
	}
}
