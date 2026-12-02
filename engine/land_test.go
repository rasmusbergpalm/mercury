package engine_test

import (
	. "github.com/rasmusbergpalm/mercury/engine"
	"math"
	"testing"
)

// landTile is a lone plains tile, its markets settled.
func landTile(t *testing.T) (*Economy, *Region, *Firm) {
	t.Helper()
	w := worldOf(t, []string{"plains"}, nil)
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

// A project of several levels opens each as it is finished, and the last
// when it is done: a street of houses is let house by house.
func TestProjectsOpenLevelByLevel(t *testing.T) {
	_, r, _ := landTile(t)
	var f *Firm
	for _, x := range r.Firms {
		if !x.Fixed && len(x.Methods[0].Capital) > 0 && x.Expansion == nil {
			f = x
			break
		}
	}
	if f == nil {
		t.Fatal("no firm with capital")
	}
	f.Wear, f.LossTicks, f.ProfitEMA = 0, 0, math.Abs(f.ProfitEMA)+1
	l0 := f.Levels
	e := NewLevels(f, 0, 4, true)
	f.Expansion = e
	deliver := func(share float64) {
		for _, s := range e.Need {
			e.Deliver(s.Good, share*s.Qty)
		}
		r.SettleFirms()
	}
	deliver(0.3)
	if f.Levels != l0+1 {
		t.Errorf("with 30%% delivered of four levels, %d are open, want 1", f.Levels-l0)
	}
	deliver(0.45)
	if f.Levels != l0+3 {
		t.Errorf("with 75%% delivered, %d are open, want 3", f.Levels-l0)
	}
	deliver(0.25)
	if f.Levels != l0+4 || f.Expansion != nil {
		t.Errorf("when done, %d are open (want 4) and the project is %v", f.Levels-l0, f.Expansion)
	}
}

// A good's market moves its price at the good's own speed: housing's
// slowly, as rents do, others at the usual one.
func TestRentsMoveSlowly(t *testing.T) {
	_, r, _ := landTile(t)
	housing, grain := G("housing"), G("grain")
	if Goods[housing].PriceSpeed <= 0 || Goods[housing].PriceSpeed >= PriceSpeed {
		t.Fatalf("housing's price speed is %v, the usual %v", Goods[housing].PriceSpeed, PriceSpeed)
	}
	if got := r.Markets[housing].Speed; got != Goods[housing].PriceSpeed {
		t.Errorf("housing's market moves at %v, its good says %v", got, Goods[housing].PriceSpeed)
	}
	if got := r.Markets[grain].Speed; got != PriceSpeed {
		t.Errorf("grain's market moves at %v, want the usual %v", got, PriceSpeed)
	}
}
