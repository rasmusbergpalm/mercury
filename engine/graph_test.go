package engine_test

import (
	"encoding/json"
	. "github.com/rasmusbergpalm/mercury/engine"
	"math"
	"testing"
)

// Three regions in a line, with links of their own lengths. Trade and
// migration run along the links only, and a restored world goes on exactly
// as the original.
func TestGraphWorld(t *testing.T) {
	w := worldOf(t, []string{"plains", "hills", "forest"}, []Link{{A: 0, B: 1, Length: 2}, {A: 1, B: 2, Length: 0.5}})
	for _, tr := range w.Traders {
		if (tr.Origin.ID == 0 && tr.Dest.ID == 2) || (tr.Origin.ID == 2 && tr.Dest.ID == 0) {
			t.Fatalf("a route between regions with no link: %s", tr.Name())
		}
		if want := map[[2]int]float64{{0, 1}: 2, {1, 0}: 2, {1, 2}: 0.5, {2, 1}: 0.5}[[2]int{tr.Origin.ID, tr.Dest.ID}]; tr.Distance != want {
			t.Fatalf("%s: distance %v, want %v", tr.Name(), tr.Distance, want)
		}
	}
	w.Investment, w.Migration = true, true
	for i := 0; i < 200; i++ {
		w.Step()
	}
	r, err := Restore(w.Snapshot())
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 30; i++ {
		w.Step()
		r.Step()
	}
	a, _ := json.Marshal(w.Snapshot())
	b, _ := json.Marshal(r.Snapshot())
	if string(a) != string(b) {
		t.Error("a restored graph world plays differently")
	}

}

// A need's subsistence level: below it a living is worth less in
// proportion, and wholly without it worth nothing.
func TestSubsistence(t *testing.T) {
	needs := append([]Need(nil), Needs...)
	food := -1
	for k := range needs {
		if needs[k].Tier == Basic && food < 0 {
			food = k
			needs[k].Subsistence = 0.05
		}
	}
	c, err := NewCatalog(Goods, cat.Composites, needs)
	if err != nil {
		t.Fatal(err)
	}
	Needs := c.Needs
	plenty := make([]float64, NumGoods)
	for _, nd := range Needs {
		for _, g := range nd.Goods {
			plenty[g] = 1
		}
	}
	if m := c.SubsistenceMet(plenty); m != 1 {
		t.Errorf("met %v with plenty, want 1", m)
	}
	half := append([]float64(nil), plenty...)
	for _, g := range Needs[food].Goods {
		half[g] = 0
	}
	if u := c.Utility(half); u != 0 {
		t.Errorf("utility %v with no %s at all, want 0", u, Needs[food].Name)
	}
}

// Land is a good: each tile's Landowner makes a fixed amount a day, and its
// farms, forests and houses rent it at the price that clears it. When twice
// as many people, with their money, want houses and food, land dears, and
// what is let is still the land there is.
func TestLandIsRented(t *testing.T) {
	w := worldOf(t, []string{"plains"}, nil)
	r, land := w.Regions[0], G("land")
	var houses, owner *Firm
	for _, f := range r.Firms {
		switch {
		case f.Output == "housing":
			houses = f
		case f.Fixed:
			owner = f
		}
	}
	used := func(days int) (price, housesLand, let float64) {
		for range days {
			w.Step()
			price += r.Markets[land].Price / float64(days)
			housesLand += houses.Used[land] / float64(days)
			for _, f := range r.Firms {
				if f.Used != nil {
					let += f.Used[land] / float64(days)
				}
			}
		}
		return
	}
	used(400)
	p0, h0, l0 := used(100)
	if owner.LastOutput <= 0 || p0 <= 0 || math.Abs(l0-owner.LastOutput) > 0.05*owner.LastOutput {
		t.Fatalf("the landowner made %v land, at £%v, and %v was let", owner.LastOutput, p0, l0)
	}
	for _, p := range r.Pops { // twice the people, with their money
		p.Size *= 2
		p.Cash *= 2
	}
	used(400)
	p1, h1, l1 := used(100)
	if p1 <= p0 || math.Abs(l1-owner.LastOutput) > 0.05*owner.LastOutput {
		t.Errorf("land at £%.2f -> £%.2f (the houses renting %.2f -> %.2f a day), %v let of %v", p0, p1, h0, h1, l1, owner.LastOutput)
	}
}
