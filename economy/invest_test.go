package economy

import (
	"math"
	"testing"
)

// Owners plan new levels at Tobin's q: in proportion to how far a level
// repays what they ask beyond once, and to their capital, at least a level
// per investDecideTicks for each time over for a small trade; nothing when
// a level doesn't repay it; and no further ahead than a build's worth.
func TestOwnersPlanAtTobinsQ(t *testing.T) {
	day := func(levels int, pays float64) float64 { return planLevels(0, levels, pays) }
	if got := day(100, 1); got != 0 {
		t.Errorf("a level that just repays its cost is planned at %v a day", got)
	}
	if got := planLevels(5, 100, 0.8); got != 0 {
		t.Errorf("plans for a level that no longer pays are kept: %v", got)
	}
	if a, b := day(400, 1.5), day(400, 2); math.Abs(b/a-2) > 1e-9 {
		t.Errorf("twice the margin over the hurdle plans %v times as much", b/a)
	}
	if a, b := day(400, 2), day(800, 2); math.Abs(b/a-2) > 1e-9 {
		t.Errorf("twice the capital plans %v times as much", b/a)
	}
	if got, want := 365*day(400, 2), investQ*400; math.Abs(got-want) > 1e-9 {
		t.Errorf("a level repaying twice what is asked: a year plans %v levels of 400, want %v", got, want)
	}
	if got, want := day(1, 2), 1/investDecideTicks; math.Abs(got-want) > 1e-12 {
		t.Errorf("a one-level trade plans %v a day, want a level per %v ticks", got, investDecideTicks)
	}
	p := 0.0
	for range 10 * 365 {
		p = planLevels(p, 400, 3)
	}
	if want := investQ * 400 / investYear * 2 * buildTicks; math.Abs(p-want) > 1e-6 {
		t.Errorf("ten years of plans with nothing built: %v levels, want a build's worth %v", p, want)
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
		r.settleFirms()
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
	if Goods[housing].PriceSpeed <= 0 || Goods[housing].PriceSpeed >= priceSpeed {
		t.Fatalf("housing's price speed is %v, the usual %v", Goods[housing].PriceSpeed, priceSpeed)
	}
	if got := r.Markets[housing].Speed; got != Goods[housing].PriceSpeed {
		t.Errorf("housing's market moves at %v, its good says %v", got, Goods[housing].PriceSpeed)
	}
	if got := r.Markets[grain].Speed; got != priceSpeed {
		t.Errorf("grain's market moves at %v, want the usual %v", got, priceSpeed)
	}
}
