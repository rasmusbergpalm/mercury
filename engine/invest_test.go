package engine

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
