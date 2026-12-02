package engine

import (
	"fmt"
	"math"
	"runtime"
	"sort"
	"sync"
)

// Economy is an economy on a graph: its catalog (its goods, composites and
// needs), and its regions, each with its firms, people and markets, joined
// by links, along which its merchants' routes run.
type Economy struct {
	*Catalog
	Regions []*Region
	Traders []*Trader
	Links   []Link
	Tick    int
	// made is, per good, whether anyone in the world can make it or still
	// has some to sell; merchants leave the rest alone (refreshMade)
	made []bool
	// Rules, off unless switched on: firms invest in building levels,
	// people migrate between neighbouring tiles, and populations grow.
	Investment, Migration, Demography bool
	// Starvation: people short of a need's subsistence level die (see
	// StarvationRate); nothing starves in an economy whose needs have none.
	Starvation bool
	// TrackGDP keeps every tile's real GDP chain (Region.Real).
	TrackGDP bool
	// TransportCost scales every hop of every route the world was built
	// with (NewEconomy).
	TransportCost float64
	// TradePrices are the prices trade happened at in the last tick, per region.
	TradePrices [][]float64

	adj [][][2]int // per tile: (neighbour, link index)
}

// Link joins regions A and B (indices into the world's regions). Its
// Length is the transport a unit of bulk takes along it as built: the
// miles, and how hard they are to cross (a track, a river, open sea). Hop
// is what it takes now: it starts at the length and is a lever, which
// whoever runs the economy changes (a canal, a paved track, faster ships)
// before calling RefreshHops for the routes along it.
type Link struct {
	A, B   int
	Hop    float64
	Length float64
}

// Each tile's trading house starts with this much cash per route.
const houseCashPerRoute = 1.0

// assemble wires regions (already in the catalog's economy) and traders
// together: every route belongs to the trading house of the tile it leaves
// from.
func assemble(c *Catalog, regions []*Region, traders []*Trader, links []Link) *Economy {
	connect(traders)
	for _, r := range regions {
		h := r.House
		h.Cash = houseCashPerRoute * float64(len(h.Routes))
		h.CashBuffer = h.Cash
	}
	w := &Economy{Catalog: c, Regions: regions, Traders: traders, Links: links}
	for _, r := range regions {
		w.TradePrices = append(w.TradePrices, r.Prices())
	}
	w.adj = make([][][2]int, len(regions))
	for i, l := range links {
		w.adj[l.A] = append(w.adj[l.A], [2]int{l.B, i})
		w.adj[l.B] = append(w.adj[l.B], [2]int{l.A, i})
	}
	return w
}

// landNeighbours calls f for each land tile next to r.
func (w *Economy) landNeighbours(r *Region, f func(nb *Region) bool) {
	for _, x := range w.adj[r.ID] {
		if !f(w.Regions[x[0]]) {
			return
		}
	}
}

// Money is all cash in the world: its people's and firms', its trading
// houses', and what the tiles' accounts and outside buyers hold. Money only
// changes hands, so it is conserved, unless someone outside the economy
// takes it from the accounts or funds a buyer.
func (w *Economy) Money() float64 {
	s := 0.0
	for _, r := range w.Regions {
		s += r.Money()
	}
	for _, r := range w.Regions {
		s += r.House.Cash
	}
	for _, r := range w.Regions {
		s += r.Withheld + r.Duties
		for _, b := range r.Buyers {
			s += b.Account
		}
	}
	return s
}

// Step advances the world one tick: BeginTick, PlanTrade, Markets, Ship,
// Produce and EndTick, in turn. A caller that acts within the tick (to buy in
// the markets, or to collect what the tick's work owes it) runs the steps
// itself and acts between them. The tiles' own work runs in parallel (see
// eachRegion); what they owe each other is settled in order after.
func (w *Economy) Step() {
	w.BeginTick()
	w.PlanTrade()
	w.Markets()
	w.Ship()
	w.Produce()
	w.EndTick()
}

// BeginTick opens the tick: the goods in play are noted, prices recorded,
// and firms and owners plan.
func (w *Economy) BeginTick() {
	w.refreshMade()
	w.eachRegion(func(r *Region) {
		copy(w.TradePrices[r.ID], r.refreshPrices())
		r.Plan()
		if w.Investment {
			r.planInvestment()
		}
	})
}

// PlanTrade has every trading house plan its routes.
func (w *Economy) PlanTrade() {
	w.eachRegion(func(r *Region) { r.House.Plan(w.Tick) })
}

// Markets clears the labour market and every goods market in every tile.
func (w *Economy) Markets() {
	w.eachRegion(func(r *Region) {
		r.LaborMarket()
		r.GoodsMarkets()
	})
	w.settleHouses()
}

// Ship sends what the merchants bought on its way.
func (w *Economy) Ship() {
	w.eachRegion(func(r *Region) { r.shipAll() })
}

// Produce has firms produce and pay their owners what they don't need.
func (w *Economy) Produce() {
	w.eachRegion(func(r *Region) {
		r.Produce()
		owners := r.owners()
		for _, f := range r.Firms {
			// keep cash for what the firm wants to spend, but no more than it
			// can grow into: twice what it actually spent today
			r.PayDividends(&f.Cash, firmCashBuffer, math.Min(f.DesiredSpend, 2*f.TickCost+firmCashBuffer), owners)
		}
		// like firms: hold what today's plans need, but no more than the
		// house can grow into (twice what it actually spent today)
		h := r.House
		r.PayDividends(&h.Cash, h.CashBuffer, math.Min(h.DesiredSpend, 2*h.Spent+h.CashBuffer), owners)
	})
	w.settleHouses()
}

// EndTick closes the tick: owners settle their projects, people move and
// multiply, and the tick advances.
func (w *Economy) EndTick() {
	if w.Investment {
		w.eachRegion((*Region).settleFirms)
	}
	if w.Migration {
		w.Migrate()
	}
	w.Tick++
	starving := w.Starvation && w.hasSubsistence()
	w.eachRegion(func(r *Region) {
		if w.Demography {
			r.grow()
		}
		if starving {
			r.starve()
		}
		if w.TrackGDP {
			r.accumulateGDP()
		}
	})
}

// refreshMade notes which goods are in play: those some enabled firm on
// the map makes. The rest (oil before any oil well is switched on) are left out of the economy
// entirely: no market clears for them, no merchant or state buys them, and
// they have no price.
func (w *Economy) refreshMade() {
	if w.made == nil {
		w.made = make([]bool, w.NumGoods)
	}
	for g := range w.made {
		w.made[g] = false
	}
	for _, r := range w.Regions {
		for _, f := range r.Firms {
			if f.Enabled {
				w.made[f.good] = true
			}
		}
	}
	for _, r := range w.Regions {
		r.made = w.made
	}
}

// Made reports whether good g is in play: someone can make it.
func (w *Economy) Made(g GoodID) bool {
	return w.made == nil || w.made[g]
}

// Migration rules (when Economy.Migration is on).
const (
	// share of a tile's people who move per tick per unit of relative utility
	// gap: a 10% gap draws about 7% of a tile's people in 365 ticks (with a
	// hop of 0; at a tick a day, a year). Ten times faster, a building boom
	// on a tile emptied its neighbours in a few dozen ticks, and the people
	// left again when it ended.
	MigrationRate  = 0.002
	migrationStart = 50 // ticks before anyone moves (utility records need to settle)
	MinPopulation  = 20 // a tile never empties below this
)

// MigrationShare is the share of from's people who move to to in a tick,
// for a relative gap in living standards and the hop between them. A border
// holds no one back: in the nineteenth century some fifty million Europeans
// left for the Americas and elsewhere, and millions more crossed into the
// industrial regions next door (the Irish into Britain, Poles into the
// Ruhr, Italians into France), going where wages were. So a country that
// lives well draws its neighbours' people.
func MigrationShare(from, to *Region, gap, hop float64) float64 {
	return MigrationRate * gap / (1 + hop)
}

// Migrate moves people along each link from the tile with lower (smoothed)
// utility to the one with higher. Cheaper hops mean more migration. People
// take their cash with them.
func (w *Economy) Migrate() {
	w.eachRegion(func(r *Region) {
		u := r.Utility()
		if w.Tick == 0 {
			r.UtilityEMA = u
		}
		r.UtilityEMA = 0.9*r.UtilityEMA + 0.1*u
	})
	if w.Tick < migrationStart {
		return
	}
	for _, l := range w.Links {
		from, to := w.Regions[l.A], w.Regions[l.B]
		if to.UtilityEMA < from.UtilityEMA {
			from, to = to, from
		}
		if from.UtilityEMA <= 0 {
			continue
		}
		gap := math.Min((to.UtilityEMA-from.UtilityEMA)/from.UtilityEMA, 0.3)
		pop := from.Population()
		n := math.Min(MigrationShare(from, to, gap, l.Hop)*pop, SizeOf(Movable(from))-MinPopulation) // never below MinPopulation workers
		if n > 1e-9 {
			MovePeople(from, to, n)
		}
	}
}

// Movable are the pops that move, get drafted and come home: the workers
// (or everyone, where there are no classes).
func Movable(r *Region) []*Pop {
	if w := r.ClassPops(Workers); len(w) > 0 && len(w) < len(r.Pops) {
		return w
	}
	return r.Pops
}

func SizeOf(pops []*Pop) float64 {
	s := 0.0
	for _, p := range pops {
		s += p.Size
	}
	return s
}

// MovePeople moves n workers (and their share of cash) between tiles,
// taking from and adding to every worker pop in proportion to its size.
func MovePeople(from, to *Region, n float64) {
	src, dst := Movable(from), Movable(to)
	fromPop, toPop := SizeOf(src), SizeOf(dst)
	n = math.Min(n, fromPop*0.5)
	cash := 0.0
	for _, p := range src {
		k := n * p.Size / fromPop
		c := p.Cash * k / p.Size
		p.Size -= k
		p.Cash -= c
		cash += c
	}
	for _, p := range dst {
		share := p.Size / toPop
		p.Size += n * share
		p.Cash += cash * share
	}
}

// Population is the number of people in the world.
func (w *Economy) Population() float64 {
	s := 0.0
	for _, r := range w.Regions {
		s += r.Population()
	}
	return s
}

// RefreshHops gives every route along a link the link's hop as its
// distance (after a Link.Hop changes). Routes of a fixed distance (a sea
// route between ports, say) keep theirs.
func (w *Economy) RefreshHops() {
	for _, t := range w.Traders {
		if !t.FixedDistance && t.link >= 0 {
			t.SetDistance(w.Links[t.link].Hop)
		}
	}
}

// RefreshHopsAt gives the routes touching r their links' hops.
func (w *Economy) RefreshHopsAt(r *Region) {
	for _, t := range w.Traders {
		if !t.FixedDistance && t.link >= 0 && (t.Origin == r || t.Dest == r) {
			t.SetDistance(w.Links[t.link].Hop)
		}
	}
}

// AddTraders opens new routes (sea routes between ports, say): each
// belongs to the trading house of the tile it leaves from.
func (w *Economy) AddTraders(ts []*Trader) {
	connect(ts)
	w.Traders = append(w.Traders, ts...)
}

// RemoveTraders closes the routes gone reports, at the tiles touched
// reports (their ends): what they had bought or had in transit is lost.
func (w *Economy) RemoveTraders(gone func(t *Trader) bool, touched func(r *Region) bool) {
	keep := func(ts []*Trader) []*Trader {
		out := ts[:0]
		for _, t := range ts {
			if !gone(t) {
				out = append(out, t)
			}
		}
		return out
	}
	w.Traders = keep(w.Traders)
	for _, x := range w.Regions {
		if !touched(x) {
			continue
		}
		h := x.House
		h.Routes = keep(h.Routes)
		for i, t := range h.Routes {
			t.slot = i
		}
		h.busyKnown, h.today = false, h.today[:0]
		for g := range x.outbound {
			x.outbound[g] = keep(x.outbound[g])
			x.inbound[g] = keep(x.inbound[g])
			x.bidders[g] = x.bidders[g][:0]
		}
	}
}

// Adjacent lists a tile's neighbours over land: (neighbour, link index).
func (w *Economy) Adjacent(r int) [][2]int { return w.adj[r] }

// NewEconomy joins regions of one catalog by links into an economy. Each
// region gets its ID (its index), each link its Hop (its Length), and
// every link a route for every tradable good each way, at transportCost
// times the hop; +Inf means autarky (no trade). Merchants trade, and
// people move, only along the links; longer trade happens by re-export
// along a chain of regions. A region belongs to one economy.
func NewEconomy(regions []*Region, links []Link, transportCost float64) (*Economy, error) {
	if math.IsNaN(transportCost) || transportCost < 0 {
		return nil, fmt.Errorf("transport cost must be a non-negative number")
	}
	if len(regions) == 0 || regions[0] == nil {
		return nil, fmt.Errorf("an economy needs regions")
	}
	c := regions[0].cat
	given := map[*Region]bool{}
	for i, r := range regions {
		switch {
		case r == nil || given[r]:
			return nil, fmt.Errorf("region %d: missing, or given twice", i)
		case r.joined:
			return nil, fmt.Errorf("region %s: it is in another economy", r.Name)
		case r.cat != c:
			return nil, fmt.Errorf("region %s: of another catalog", r.Name)
		}
		given[r] = true
	}
	for i, r := range regions {
		r.ID, r.joined = i, true
	}
	// each region's links, in order of the region at their other end
	incident := make([][]int, len(regions))
	seen := map[[2]int]bool{}
	links = append([]Link(nil), links...)
	for k, l := range links {
		if l.A < 0 || l.B < 0 || l.A >= len(regions) || l.B >= len(regions) || l.A == l.B {
			return nil, fmt.Errorf("link %d-%d: not two of the %d regions", l.A, l.B, len(regions))
		}
		if !(l.Length > 0) || math.IsInf(l.Length, 1) {
			return nil, fmt.Errorf("link %d-%d: length must be positive", l.A, l.B)
		}
		key := [2]int{min(l.A, l.B), max(l.A, l.B)}
		if seen[key] {
			return nil, fmt.Errorf("link %d-%d given twice", l.A, l.B)
		}
		seen[key] = true
		incident[l.A], incident[l.B] = append(incident[l.A], k), append(incident[l.B], k)
		links[k].Hop = l.Length
	}
	other := func(l Link, a int) int {
		if l.A == a {
			return l.B
		}
		return l.A
	}
	var traders []*Trader
	for a := range regions {
		ks := incident[a]
		sort.SliceStable(ks, func(i, j int) bool { return other(links[ks[i]], a) < other(links[ks[j]], a) })
		if math.IsInf(transportCost, 1) {
			continue
		}
		for _, k := range ks {
			b := regions[other(links[k], a)]
			for _, good := range c.Tradable {
				t := NewTrader(good, regions[a], b, 0, transportCost)
				t.link = k
				traders = append(traders, t)
			}
		}
	}
	w := assemble(c, regions, traders, links)
	w.TransportCost = transportCost
	w.RefreshHops()
	for _, r := range w.Regions {
		r.UpdateAgglomeration()
	}
	return w, nil
}

// Parallel ticks: the tiles' own work (firms planning, the labour and goods
// markets, merchants planning and shipping, production, dividends) runs on
// every core at once. Each tile touches only its own state while it does;
// what it owes others (merchants' sales on behalf of another tile's
// trading house) is written into ledgers that are settled one by one, in a
// fixed order, afterwards; what it collects in taxes and duties stays in
// its own accounts.
// So a tick's result doesn't depend on how the work was shared out, and the
// simulation stays deterministic.

// ParallelMin is the fewest tiles worth spreading over several cores.
const ParallelMin = 64

// eachRegion runs f for every tile, on all cores in big worlds.
func (w *Economy) eachRegion(f func(r *Region)) {
	n := len(w.Regions)
	workers := runtime.GOMAXPROCS(0)
	if n < ParallelMin || workers < 2 {
		for _, r := range w.Regions {
			f(r)
		}
		return
	}
	// small chunks, handed out in turn, keep the cores evenly busy
	chunk := max(1, n/(workers*8))
	var next int
	var mu sync.Mutex
	var wg sync.WaitGroup
	for k := 0; k < workers; k++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				mu.Lock()
				lo := next
				next += chunk
				mu.Unlock()
				if lo >= n {
					return
				}
				for _, r := range w.Regions[lo:min(lo+chunk, n)] {
					f(r)
				}
			}
		}()
	}
	wg.Wait()
}

// settleHouses pays every route's sales and duties to its trading house,
// in tile and route order.
func (w *Economy) settleHouses() {
	for _, r := range w.Regions {
		for _, t := range r.soldHere {
			t.House.Cash += t.proceeds
			t.House.Spent += t.duty
			t.proceeds, t.duty = 0, 0
		}
		r.soldHere = r.soldHere[:0]
	}
}

// Snapshot captures the economy.
func (w *Economy) Snapshot() *Snapshot {
	s := &Snapshot{Goods: w.Goods, Composites: w.Composites, Needs: w.Needs, TransportCost: w.TransportCost, Links: append([]Link(nil), w.Links...), Tick: w.Tick,
		Investment: w.Investment, Migration: w.Migration, Demography: w.Demography, TrackGDP: w.TrackGDP, Starvation: w.Starvation}
	for _, r := range w.Regions {
		rs := RegionState{Name: r.Name, Wage: r.Wage, UtilityEMA: r.UtilityEMA, HouseCash: r.House.Cash, HouseCashBuffer: r.House.CashBuffer,
			IncomeTax: r.IncomeTax, PaybackMult: r.PaybackMult, GrowthBonus: r.GrowthBonus, SpoilageMult: r.SpoilageMult, SpendShare: r.SpendShare,
			Withheld: r.Withheld, Duties: r.Duties, Real: r.Real.Clone()}
		for _, b := range r.Buyers {
			rs.Buyers = append(rs.Buyers, BuyerState{append([]float64(nil), b.Bid...), append([]float64(nil), b.Got...), b.Hire, b.Hired, b.Account})
		}
		for _, m := range r.Markets {
			rs.Markets = append(rs.Markets, MarketState{m.Price, m.Supply, m.Demand, m.Trend})
		}
		for _, p := range r.Pops {
			rs.Pops = append(rs.Pops, PopState{p.Class, p.Size, p.Cash, append([]Job(nil), p.Jobs...),
				append([]float64(nil), p.Consumed...), p.Want})
		}
		for _, f := range r.Firms {
			fs := FirmState{Name: f.Name, Output: f.Output, Sector: f.Sector, Payback: f.Payback, Fixed: f.Fixed, Deposit: f.Deposit,
				Cash: f.Cash, Inventory: f.Inventory, Labor: f.Labor, LastOutput: f.LastOutput, ProfitEMA: f.ProfitEMA,
				Levels: f.Levels, MaxLevels: f.MaxLevels, LossTicks: f.LossTicks, Age: f.Age,
				Wear: f.Wear, Urge: f.Urge, Planned: f.Planned, Mult: f.Mult, Enabled: f.Enabled,
				Monopoly: f.Monopoly, Elasticity: f.Elasticity, Share: f.share, DepositRent: f.DepositRent}
			for _, m := range f.Methods {
				fs.Methods = append(fs.Methods, MethodState{Name: m.Name, Factors: append([]Factor(nil), m.Factors...),
					TFP: m.TFP, BaseTFP: m.BaseTFP, Capital: append([]Stock(nil), m.Capital...), Enabled: m.Enabled, Levels: m.Levels})
			}
			if f.Expansion != nil {
				fs.Expansion = f.Expansion.Copy()
			}
			rs.Firms = append(rs.Firms, fs)
		}
		s.Regions = append(s.Regions, rs)
	}
	for _, t := range w.Traders {
		s.Traders = append(s.Traders, TraderState{Good: t.Good, Origin: t.Origin.ID, Dest: t.Dest.ID, Link: t.link,
			TransportCost: t.TransportCost, FixedDistance: t.FixedDistance,
			Q: t.Q, RelMargin: t.RelMargin, Margin: t.Margin, Distance: t.Distance,
			StockOrigin: t.StockOrigin, StockDest: t.StockDest, Shipped: t.Shipped, Tariff: t.Tariff, Closed: t.Closed})
	}
	for _, p := range w.TradePrices {
		s.TradePrices = append(s.TradePrices, append([]float64(nil), p...))
	}
	return s
}

// SetState gives a world made as the snapshot's was (the same regions,
// firms, methods, outside buyers and routes, in the same order: rebuilt by
// whoever made it, as a game rebuilds its own) the snapshot's state.
func (w *Economy) SetState(s *Snapshot) error {
	bad := func(what string) error {
		return fmt.Errorf("snapshot doesn't fit the world: %s", what)
	}
	if len(s.Goods) != w.NumGoods {
		return bad("goods")
	}
	for g, good := range s.Goods {
		if good.Name != w.Goods[g].Name {
			return bad("goods")
		}
	}
	if len(s.Regions) != len(w.Regions) || len(s.TradePrices) != len(w.Regions) || len(s.Traders) != len(w.Traders) || len(s.Links) != len(w.Links) {
		return bad("counts")
	}
	for i, l := range s.Links {
		if l.A != w.Links[i].A || l.B != w.Links[i].B {
			return bad("links")
		}
		w.Links[i].Hop = l.Hop
	}
	w.Tick, w.Investment, w.Migration, w.Demography, w.TrackGDP = s.Tick, s.Investment, s.Migration, s.Demography, s.TrackGDP
	w.Starvation = s.Starvation
	for i, rs := range s.Regions {
		r := w.Regions[i]
		if len(rs.Markets) != len(r.Markets) || len(rs.Pops) != len(r.Pops) || len(rs.Firms) != len(r.Firms) || len(rs.Buyers) != len(r.Buyers) {
			return bad("tile " + r.Name)
		}
		r.Wage, r.UtilityEMA, r.House.Cash, r.House.CashBuffer = rs.Wage, rs.UtilityEMA, rs.HouseCash, rs.HouseCashBuffer
		r.IncomeTax, r.PaybackMult, r.GrowthBonus = rs.IncomeTax, rs.PaybackMult, rs.GrowthBonus
		r.SpoilageMult = rs.SpoilageMult
		r.SpendShare = rs.SpendShare
		r.Withheld, r.Duties = rs.Withheld, rs.Duties
		for j, bs := range rs.Buyers {
			b := r.Buyers[j]
			if len(bs.Bid) != w.NumGoods || len(bs.Got) != w.NumGoods {
				return bad("buyer in " + r.Name)
			}
			copy(b.Bid, bs.Bid)
			copy(b.Got, bs.Got)
			b.Account, b.Hire, b.Hired = bs.Account, bs.Hire, bs.Hired
		}
		r.Real = rs.Real.Clone()
		if !r.Real.Valid(w.NumGoods) {
			return bad("real GDP in " + r.Name)
		}
		for g, m := range rs.Markets {
			r.Markets[g].Price, r.Markets[g].Supply, r.Markets[g].Demand, r.Markets[g].Trend = m.Price, m.Supply, m.Demand, m.Trend
		}
		for j, ps := range rs.Pops {
			p := r.Pops[j]
			if len(ps.Consumed) != w.NumGoods || ps.Class != p.Class {
				return bad("people in " + r.Name)
			}
			p.Size, p.Cash, p.Jobs, p.Want = ps.Size, ps.Cash, append([]Job(nil), ps.Jobs...), ps.Want // (copies: one snapshot may restore many worlds)
			copy(p.Consumed, ps.Consumed)
		}
		for j, fs := range rs.Firms {
			f := r.Firms[j]
			if fs.Name != f.Name || len(fs.Methods) != len(f.Methods) {
				return bad("firm " + fs.Name + " in " + r.Name)
			}
			f.Cash, f.Inventory, f.Labor, f.LastOutput, f.ProfitEMA = fs.Cash, fs.Inventory, fs.Labor, fs.LastOutput, fs.ProfitEMA
			for k, m := range f.Methods {
				m.TFP, m.Enabled, m.Levels = fs.Methods[k].TFP, fs.Methods[k].Enabled, fs.Methods[k].Levels
			}
			f.Levels, f.MaxLevels, f.LossTicks, f.Age, f.Expansion = fs.Levels, fs.MaxLevels, fs.LossTicks, fs.Age, nil
			if fs.Expansion != nil {
				f.Expansion = fs.Expansion.Copy()
			}
			f.Wear, f.Urge, f.Planned, f.Mult = fs.Wear, fs.Urge, fs.Planned, fs.Mult
			f.DepositRent = fs.DepositRent
			f.Enabled = fs.Enabled
			f.Monopoly, f.Elasticity, f.share = fs.Monopoly, fs.Elasticity, fs.Share
		}
		if len(s.TradePrices[i]) != w.NumGoods {
			return bad("trade prices")
		}
		copy(w.TradePrices[i], s.TradePrices[i])
	}
	for i, ts := range s.Traders {
		t := w.Traders[i]
		t.Q, t.StockOrigin, t.StockDest, t.RelMargin, t.Shipped, t.Margin = ts.Q, ts.StockOrigin, ts.StockDest, ts.RelMargin, ts.Shipped, ts.Margin
		t.Tariff, t.Closed = ts.Tariff, ts.Closed
		t.SetDistance(ts.Distance)
	}
	for _, r := range w.Regions {
		r.UpdateAgglomeration()
	}
	w.RefreshHops()
	return nil
}

// LinkGDP closes the period in every tile (see GDPChain) and links the real
// GDP of groups of tiles (countries, say): group(r) is the tile's group
// plus one (0: none), and levels[k] is group k's real GDP, moved on in
// place. A group's tiles' values are added up before the index is taken,
// so each tile weighs by its share of the group's output: a tile with a
// little oil at a wild price can't run away with the total. Last period's
// values come from the tiles the group held then, this period's from those
// it holds now, so gaining a tile grows the group's GDP.
func (w *Economy) LinkGDP(group func(r *Region) int, levels []float64) {
	links := make([]gdpLink, len(w.Regions))
	for i, r := range w.Regions {
		r.warm = w.Tick > gdpWarmup
		links[i] = r.linkGDP()
	}
	for n := range levels {
		var sum gdpLink
		for i, r := range w.Regions {
			k := links[i]
			if r.Real.Group == n+1 {
				sum.l0 += k.l0
				sum.q0 += k.q0
			}
			if group(r) == n+1 {
				sum.l1 += k.l1
				sum.q1 += k.q1
				sum.now += k.now
			}
		}
		if w.Tick > gdpWarmup {
			levels[n] = chain(levels[n], sum)
		} else {
			levels[n] = sum.now
		}
	}
	for _, r := range w.Regions {
		r.Real.Group = group(r)
	}
}
