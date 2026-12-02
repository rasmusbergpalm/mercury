package engine_test

import (
	"math"
	"testing"

	. "github.com/rasmusbergpalm/mercury/engine"
	"github.com/rasmusbergpalm/mercury/examples/europe1820"
)

func newTestWorld(t *testing.T, cost float64) *World {
	t.Helper()
	w, err := hexWorld(cost, testMap, nil)
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func TestMoneyIsConserved(t *testing.T) {
	w := newTestWorld(t, 1)
	m0 := w.Money()
	for i := 0; i < 300; i++ {
		w.Step()
		if d := relDiff(w.Money(), m0); d > 1e-10 {
			t.Fatalf("tick %d: money %v, started with %v", w.Tick, w.Money(), m0)
		}
	}
}

func TestStepIsDeterministic(t *testing.T) {
	a, b := newTestWorld(t, 1), newTestWorld(t, 1)
	for i := 0; i < 300; i++ {
		a.Step()
		b.Step()
	}
	for i := range a.Regions {
		ra, rb := a.Regions[i], b.Regions[i]
		if ra.Wage != rb.Wage {
			t.Fatalf("region %s: wages differ", ra.Name)
		}
		for g := range ra.Markets {
			if ra.Markets[g].Price != rb.Markets[g].Price {
				t.Fatalf("region %s: %s prices differ", ra.Name, Goods[g].Name)
			}
		}
	}
	for i := range a.Traders {
		if a.Traders[i].Shipped != b.Traders[i].Shipped {
			t.Fatalf("trader %s differs", a.Traders[i].Name())
		}
	}
}

func TestStateStaysValid(t *testing.T) {
	w := newTestWorld(t, 1)
	for i := 0; i < 500; i++ {
		w.Step()
	}
	finite := func(x float64) bool { return !math.IsNaN(x) && !math.IsInf(x, 0) }
	for _, r := range w.Regions {
		if !finite(r.Wage) || r.Wage <= 0 || !finite(r.Utility()) {
			t.Errorf("region %s: wage %v utility %v", r.Name, r.Wage, r.Utility())
		}
		for g, m := range r.Markets {
			if !finite(m.Price) || m.Price <= 0 {
				t.Errorf("region %s: %s price %v", r.Name, Goods[g].Name, m.Price)
			}
		}
		for _, p := range r.Pops {
			if p.Cash < -1e-9 || p.Employed() > p.Size+1e-9 {
				t.Errorf("region %s: pop cash %v employed %v of %v", r.Name, p.Cash, p.Employed(), p.Size)
			}
		}
		for _, f := range r.Firms {
			if f.Inventory < -1e-9 || !finite(f.Cash) {
				t.Errorf("region %s %s: inventory %v cash %v", r.Name, f.Name, f.Inventory, f.Cash)
			}
		}
	}
	for _, tr := range w.Traders {
		if tr.StockDest < -1e-9 || tr.StockOrigin < -1e-9 {
			t.Errorf("trader %s: stocks %v %v", tr.Name(), tr.StockOrigin, tr.StockDest)
		}
	}
	for _, r := range w.Regions {
		if r.House.Cash < -1e-9 {
			t.Errorf("trading house %s: cash %v", r.Name, r.House.Cash)
		}
	}
}

// A region has the firms it is given, in their order, and people, a few
// of them owners.
func TestNewRegionTakesItsFirms(t *testing.T) {
	farm := NewFirm("Farm", G("grain"), 1, []Factor{Labor(0.6)}, 0)
	mill := NewFirm("Bakery", G("bread"), 1, []Factor{Labor(0.3), Input("grain", 0.5)}, 0)
	r, err := NewRegion("vale", []*Firm{farm, mill}, 50)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Firms) != 2 || r.Firms[0] != farm || r.Firms[1] != mill {
		t.Errorf("firms %v", r.Firms)
	}
	if math.Abs(r.Population()-50) > 1e-9 || len(r.ClassPops(Owners)) != 1 {
		t.Errorf("%v people, owners %v", r.Population(), r.ClassPops(Owners))
	}
	for _, firms := range [][]*Firm{{farm, nil}, {farm, farm}} {
		if _, err := NewRegion("bad", firms, 0); err == nil {
			t.Errorf("bad firms accepted: %v", firms)
		}
	}
	if _, err := NewRegion("bad", nil, -1); err == nil {
		t.Error("negative people accepted")
	}
}

// A link's length is the transport a hop along it takes, and its Hop a
// lever: the routes along it follow it.
func TestHopIsALever(t *testing.T) {
	a, _ := NewRegion("a", nil, 0)
	b, _ := NewRegion("b", nil, 0)
	w, err := NewWorld(1, []*Region{a, b}, []Link{{A: 0, B: 1, Length: 0.5}})
	if err != nil {
		t.Fatal(err)
	}
	if w.Links[0].Hop != 0.5 {
		t.Fatalf("hop %v, want the link's length", w.Links[0].Hop)
	}
	for _, tr := range w.Traders {
		if tr.Distance != 0.5 {
			t.Fatalf("route %s: distance %v", Goods[tr.Good].Name, tr.Distance)
		}
	}
	w.Links[0].Hop = 2
	w.RefreshHops()
	for _, tr := range w.Traders {
		if tr.Distance != 2 {
			t.Errorf("route %s after the hop changed: distance %v", Goods[tr.Good].Name, tr.Distance)
		}
	}
}

func TestNewWorldRejectsBadMaps(t *testing.T) {
	two := func() []*Region {
		a, _ := NewRegion("a", nil, 0)
		b, _ := NewRegion("b", nil, 0)
		return []*Region{a, b}
	}
	a := two()[0]
	bad := []struct {
		regions []*Region
		links   []Link
	}{
		{nil, nil},
		{[]*Region{a, a}, nil},
		{two(), []Link{{A: 0, B: 2, Length: 1}}},
		{two(), []Link{{A: 0, B: 0, Length: 1}}},
		{two(), []Link{{A: 0, B: 1}}},
		{two(), []Link{{A: 0, B: 1, Length: 1}, {A: 1, B: 0, Length: 1}}},
	}
	for _, c := range bad {
		if _, err := NewWorld(1, c.regions, c.links); err == nil {
			t.Errorf("a bad map accepted: %d regions, links %v", len(c.regions), c.links)
		}
	}
	w, err := hexWorld(math.Inf(1), testMap, nil)
	if err != nil || len(w.Traders) != 0 {
		t.Errorf("autarky world should have no traders (err %v)", err)
	}
}

// Economic sanity: cheaper transport means more trade, and trade beats autarky.
func TestTransportCostShapesTrade(t *testing.T) {
	if testing.Short() {
		t.Skip("long")
	}
	run := func(cost float64) (volume, utility float64) {
		w := newTestWorld(t, cost)
		const ticks, window = 600, 50
		for i := 0; i < ticks; i++ {
			w.Step()
			if i >= ticks-window {
				for _, tr := range w.Traders {
					volume += tr.Shipped / window
				}
				for _, r := range w.Regions {
					utility += r.Utility() / window / float64(len(w.Regions))
				}
			}
		}
		return volume, utility
	}
	vCheap, uCheap := run(0.5)
	vDear, uDear := run(2)
	_, uAutarky := run(math.Inf(1))
	t.Logf("volume %.1f (cost 0.5) vs %.1f (cost 2); utility %.3f / %.3f / %.3f (autarky)",
		vCheap, vDear, uCheap, uDear, uAutarky)
	if vCheap <= vDear {
		t.Errorf("cheaper transport should mean more trade: %v vs %v", vCheap, vDear)
	}
	if !(uCheap > uDear && uDear > uAutarky) {
		t.Errorf("utility should fall with transport cost: %v, %v, autarky %v", uCheap, uDear, uAutarky)
	}
}

func BenchmarkStep(b *testing.B) {
	w, _ := hexWorld(1, testMap, nil)
	for i := 0; i < 200; i++ {
		w.Step()
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		w.Step()
	}
}

// testMap is examples/europe1820's 6x6 hex map.
var testMap = europe1820.Map

// hexWorld builds a world on a hex map of Europe 1820's terrains.
func hexWorld(cost float64, rows, names []string) (*World, error) {
	m, err := europe1820.NewHexMap(rows, names)
	if err != nil {
		return nil, err
	}
	return m.World(cost)
}

func relDiff(a, b float64) float64 {
	return math.Abs(a-b) / math.Max(math.Max(math.Abs(a), math.Abs(b)), 1e-6)
}

// A trading house short of cash fits its routes' orders to its purse and
// never spends more than it has: it once cut each route's planned quantity
// but bid for the uncut one, and went into debt whenever its cash ran low.
func TestTradingHouseBidsWithinItsCash(t *testing.T) {
	w := newTestWorld(t, 1)
	for range 200 {
		w.Step()
	}
	for _, r := range w.Regions {
		r.House.Cash = 0.01 * r.House.Cash
	}
	w.BeginTick()
	w.PlanTrade()
	for _, r := range w.Regions {
		h, cost := r.House, 0.0
		for _, tr := range h.Today() { // what its orders cost if filled in full
			po := tr.Origin.Markets
			cost += tr.Bid(tr.Good)*po[tr.Good].Price + tr.Bid(Transport)*po[Transport].Price
		}
		if cost > h.Cash+1e-9 {
			t.Errorf("trading house %s bids £%.2f with £%.2f", r.Name, cost, h.Cash)
		}
	}
}
