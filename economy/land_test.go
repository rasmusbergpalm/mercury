package economy

import (
	"math"
	"testing"
)

// landTile is a lone plains tile, its markets settled.
func landTile(t *testing.T) (*World, *Region, *Firm) {
	t.Helper()
	w, err := BuildWorld(1, Graph{Places: []Place{{Name: "A", Terrain: "plains"}}})
	if err != nil {
		t.Fatal(err)
	}
	for range 2 * 365 {
		w.Step()
	}
	var owner *Firm
	for _, f := range w.Regions[0].Firms {
		if f.Fixed {
			owner = f
		}
	}
	return w, w.Regions[0], owner
}

// used is how much land the tile's firms used the last tick.
func used(r *Region) float64 {
	u := 0.0
	for _, f := range r.Firms {
		if f.Used != nil {
			u += f.Used[G("land")]
		}
	}
	return u
}

// The land a tile's firms use is never more than the tile has, even in a
// boom, and its price moves steadily.
func TestLandUsedIsTheLandThereIs(t *testing.T) {
	w, r, owner := landTile(t)
	for _, p := range r.Pops { // a boom: twice the people, with their money
		p.Size *= 2
		p.Cash *= 2
	}
	land := r.Markets[G("land")]
	for d := range 2 * 365 {
		before := land.Price
		w.Step()
		if u := used(r); u > 1.0001*owner.LastOutput {
			t.Fatalf("day %d of the boom: the tile's firms use %.2f land of %.2f", d, u, owner.LastOutput)
		}
		if math.Abs(math.Log(land.Price/before)) > 0.11 {
			t.Fatalf("day %d: land's price jumped %v -> %v", d, before, land.Price)
		}
	}
}

// Only the land itself is full: a firm that rents land, or works a
// deposit, may build as long as a level pays, its land making each add
// less. Limits on levels once stopped a growing town's houses at ten
// times their land while they still paid twice what their owners asked.
func TestOnlyLandIsFull(t *testing.T) {
	_, r, owner := landTile(t)
	for _, f := range r.Firms {
		if f == owner {
			continue
		}
		f.Levels = 1000
		if f.AtCap() {
			t.Errorf("%s is full at %d levels", f.Name, f.Levels)
		}
	}
	if !owner.AtCap() {
		t.Error("the tile's land could be built")
	}
}
