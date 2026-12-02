package engine

import (
	"fmt"
	"math"
)

const (
	LaborFactor FactorKind = iota
	GoodFactor
	CompositeFactor
	// DepositFactor is a resource only the firm works (a coal seam, an oil
	// field, a fishing ground): a fixed amount of it (Firm.Deposit), shared
	// among its methods, never bought; its rent is part of the firm's profit.
	DepositFactor
)

// Sector classifies firms: land-bound producers, manufacturing, and services.
type Sector int

const (
	Industry Sector = iota
	Primary
	Service
)

var sectorNames = [...]string{"industry", "primary", "service"}

func (s Sector) String() string { return sectorNames[s] }

// Firm turns labor and inputs into one output good, on its levels, by its
// methods.
type Firm struct {
	Name   string
	Output string // the good it makes (Good: its index in its catalog)
	good   GoodID
	cat    *Catalog // its economy's
	// Methods are the ways it can make its good, its first one first.
	Methods []*Method
	// Levels of buildings, over all its methods. Output is constant-returns
	// in levels and the variable factors together. MaxLevels caps them where
	// something else is scarce; 0 is no cap (workshops and services grow
	// while a level pays for itself).
	Levels, MaxLevels int
	Expansion         *Expansion // a level under construction, or nil
	// Payback multiplies the ticks of profit its owners accept a new level
	// to repay (0: as any other firm's): houses were a safe, long-lived
	// asset, bought for a lower return than a works.
	Payback float64
	// Fixed: its levels are all it will have and don't wear (the tile's
	// land).
	Fixed bool
	// Deposit is how much of its deposit it works (a DepositFactor's
	// amount), and DepositRent what a unit of it earned the firm in the
	// last tick: the value its methods share it by.
	Deposit, DepositRent float64
	// Enabled: the firm works at all (one whose recipe StartsOff doesn't
	// until it is switched on).
	Enabled bool
	Sector  Sector
	// Agglom multiplies productivity for firms that gain from a city around
	// them (1 elsewhere).
	Agglom    float64
	Cash      float64
	Inventory float64   // stock of own output, for sale
	Inputs    []float64 // goods bought this tick, indexed by good
	Labor     float64   // labor employed this tick
	// Market power, off by default: every firm takes its market's price as
	// given, as one of many small producers would (the tile's farms, mills
	// or bakeries, together). A Monopoly is the tile's only maker of its
	// good, and reckons with how its own sales move the price, given the
	// Elasticity of the demand it faces (see worth).
	Monopoly   bool
	Elasticity float64
	share      float64 // its share of what the tile's market offered at the last clearing (a monopoly's)
	Mult       float64 // productivity from outside the economy (1: none)
	LastOutput float64
	// DesiredSpend is the unconstrained cost of the optimal plan.
	DesiredSpend float64

	// The current plan: labor and goods wanted. PlanHas marks goods in the plan.
	PlanLabor float64
	PlanQty   []float64
	PlanHas   []bool

	// ProfitEMA is a moving average of profit per tick; it drives investment.
	ProfitEMA             float64
	LossTicks, Age        int     // ticks of losses in a row; ticks alive
	Wear                  float64 // levels worn out and not yet made good by upkeep (see Good.Wear)
	Urge                  float64 // the owners' urge to refit a level (see refitDecideTicks)
	Planned               float64 // the levels the owners plan to build (see investQ)
	TickRevenue, TickCost float64
	tickInputs            float64   // what the goods it used up cost this tick
	Used                  []float64 // goods it used up producing this tick, by good
	// CapitalIn is what its owners bought for its capital this tick, by
	// good: upkeep, and their expansion.
	CapitalIn  []float64
	investWant []float64 // capital goods to buy this tick, by good: upkeep, and a private expansion
	upkeepWant []float64 // ...of which upkeep
	levelValue float64   // what an average level of it is worth at today's prices
}

// CapitalValue is what the firm's levels are made of, at prices.
func (f *Firm) CapitalValue(prices []float64) float64 {
	v := 0.0
	for i, m := range f.Methods {
		if l := f.MethodLevels(i); l > 0 {
			v += float64(l) * m.LevelValue(prices)
		}
	}
	return v
}

// wear is what the firm's levels wear out in a tick, at prices.
func (f *Firm) wear(prices []float64) float64 {
	v := 0.0
	for i, m := range f.Methods {
		if l := f.MethodLevels(i); l > 0 {
			for _, s := range m.Capital {
				v += float64(l) * s.Qty * f.cat.Goods[s.Good].Wear * prices[s.Good]
			}
		}
	}
	return v
}

// capitalStock adds up the goods the firm's levels are made of, by good.
func (f *Firm) capitalStock(out []float64) {
	for i, m := range f.Methods {
		if l := f.MethodLevels(i); l > 0 {
			for _, s := range m.Capital {
				out[s.Good] += float64(l) * s.Qty
			}
		}
	}
}

// MethodLevels is the levels the firm runs on its i-th method.
func (f *Firm) MethodLevels(i int) int {
	if i > 0 {
		return f.Methods[i].Levels
	}
	n := f.Levels
	for _, m := range f.Methods[1:] {
		n -= m.Levels
	}
	return max(0, n)
}

// addLevel gives the firm a level of its i-th method; removeLevel takes one
// away; refit moves one from method from to method to.
func (f *Firm) addLevel(i int) {
	if i > 0 {
		f.Methods[i].Levels++
	}
	f.Levels++
}
func (f *Firm) removeLevel(i int) {
	if f.MethodLevels(i) == 0 {
		return
	}
	if i > 0 {
		f.Methods[i].Levels--
	}
	f.Levels--
}
func (f *Firm) refit(from, to int) {
	if f.MethodLevels(from) == 0 {
		f.addLevel(to) // nothing left to refit: a level of its own
		return
	}
	f.removeLevel(from)
	f.addLevel(to)
}

// effectiveTFP is method i's TFP * L^(1-s) with the tile's multipliers: the
// productivity of its variable factors.
func (f *Firm) effectiveTFP(i int) float64 {
	m, l := f.Methods[i], f.MethodLevels(i)
	if m.powLevels != l || m.levelsPow == 0 {
		m.powLevels, m.levelsPow = l, math.Pow(float64(l), 1-m.exponentSum())
	}
	return m.TFP * m.levelsPow * f.Agglom * f.Mult
}

// depositRent is the rent of the firm's deposit a tick: what it is worth
// to it (DepositRent a unit), part of its profit.
func (f *Firm) depositRent() float64 { return f.DepositRent * f.Deposit }

// main is the method that runs most of the firm's levels (its first, at
// a tie): what its productivity breakdown describes.
func (f *Firm) Main() int {
	best := 0
	for i := range f.Methods {
		if f.MethodLevels(i) > f.MethodLevels(best) {
			best = i
		}
	}
	return best
}

// dropLevel closes a level of the method that earns least on it (wear the
// owners didn't make good, or losses).
func (f *Firm) dropLevel(r *Region) {
	if f.Levels <= 0 {
		return
	}
	w, _ := f.WorstMethod(r.prices, r.Wage)
	if w < 0 {
		w = 0
	}
	f.removeLevel(w)
}

// factors lists the factors of all the firm's methods (what it may buy).
func (f *Firm) factors() []Factor {
	if len(f.Methods) == 1 {
		return f.Methods[0].Factors
	}
	var out []Factor
	for _, m := range f.Methods {
		out = append(out, m.Factors...)
	}
	return out
}

// AtCap reports whether the firm can have no more levels.
func (f *Firm) AtCap() bool { return f.Fixed }

// BestMethod is the working method a level would earn most on at today's
// prices, of those with room for one more (-1 if none), and WorstMethod
// the one with levels that earns least (-1 if none).
func (f *Firm) BestMethod(prices []float64, wage float64) (int, float64) {
	best, top := -1, 0.0
	for i, m := range f.Methods {
		if !m.Runs() || f.AtCap() {
			continue
		}
		if p := f.LevelProfit(i, prices, wage); best < 0 || p > top {
			best, top = i, p
		}
	}
	return best, top
}
func (f *Firm) WorstMethod(prices []float64, wage float64) (int, float64) {
	worst, low := -1, 0.0
	for i, m := range f.Methods {
		if f.MethodLevels(i) == 0 {
			continue
		}
		p := 0.0 // a method the owner can't run (switched off, an input out of play) earns nothing
		if m.Runs() {
			p = f.LevelProfit(i, prices, wage)
		}
		if worst < 0 || p < low {
			worst, low = i, p
		}
	}
	return worst, low
}

// firmCashBuffer is the cash a firm keeps beyond what its plan needs.
const firmCashBuffer = 20.0

// FirmSpec describes a firm: what it makes, its ways of making it, and
// how it is held. Goods and composites are named; NewFirm finds them in a
// catalog.
type FirmSpec struct {
	Name    string
	Output  string       // the good it makes
	Methods []MethodSpec // its ways of making it, its first one first
	Sector  Sector
	// Payback multiplies the ticks of profit its owners accept a new level
	// to repay (0: as any other firm's).
	Payback float64 `json:",omitempty"`
	// Fixed: its levels are all it will ever have, and they don't wear (the
	// tile's land, which no one builds).
	Fixed   bool    `json:",omitempty"`
	Deposit float64 `json:",omitempty"` // the deposit it works, for a DepositFactor
	Levels  int     `json:",omitempty"` // the levels it starts with (0: one)
	Cash    float64 `json:",omitempty"` // its cash at the start
	// StartsOff: it doesn't work until whoever runs the economy switches it
	// on (an invention not yet made: Firm.Enabled).
	StartsOff bool `json:",omitempty"`
}

// NewFirm makes a firm of a catalog's goods, ready to plan and produce:
// its methods, with their goods and composites found in the catalog.
func NewFirm(c *Catalog, s FirmSpec) (*Firm, error) {
	if c == nil {
		return nil, fmt.Errorf("firm %s: no catalog", s.Name)
	}
	if len(s.Methods) == 0 {
		return nil, fmt.Errorf("firm %s: no method", s.Name)
	}
	g, ok := c.Good(s.Output)
	if !ok {
		return nil, fmt.Errorf("firm %s makes %q, which is no good", s.Name, s.Output)
	}
	n := c.NumGoods
	f := &Firm{Name: s.Name, Output: s.Output, good: g, cat: c, Cash: s.Cash,
		Levels: 1, Enabled: !s.StartsOff, Agglom: 1, Mult: 1,
		Sector: s.Sector, Payback: s.Payback, Deposit: s.Deposit,
		Inputs: make([]float64, n), CapitalIn: make([]float64, n),
		investWant: make([]float64, n), upkeepWant: make([]float64, n),
		PlanQty: make([]float64, n), PlanHas: make([]bool, n)}
	if s.Levels > 0 {
		f.Levels = s.Levels
	}
	for i, ms := range s.Methods {
		name := ms.Name
		if name == "" && i == 0 {
			name = s.Name
		}
		m := &Method{Name: name, Enabled: !ms.StartsOff, TFP: ms.TFP, BaseTFP: ms.TFP, planQty: make([]float64, n)}
		for _, fc := range ms.Factors {
			switch fc.Kind {
			case GoodFactor:
				if fc.Good, ok = c.Good(fc.Name); !ok {
					return nil, fmt.Errorf("firm %s, method %s: no good %q", s.Name, name, fc.Name)
				}
			case CompositeFactor:
				if fc.Composite = c.Composite(fc.Name); fc.Composite < 0 {
					return nil, fmt.Errorf("firm %s, method %s: no composite %q", s.Name, name, fc.Name)
				}
			}
			m.Factors = append(m.Factors, fc)
		}
		capital := ms.Capital
		if len(capital) == 0 {
			capital = []Stock{{Name: "construction", Qty: LevelCost}}
		}
		if !s.Fixed {
			for _, st := range capital {
				if st.Good, ok = c.Good(st.Name); !ok {
					return nil, fmt.Errorf("firm %s, method %s: capital of no good %q", s.Name, name, st.Name)
				}
				m.Capital = append(m.Capital, st)
			}
		}
		f.Methods = append(f.Methods, m)
	}
	if s.Fixed {
		f.Fixed, f.MaxLevels = true, f.Levels
	}
	return f, nil
}

// Good is the good the firm makes (Output), in its catalog.
func (f *Firm) Good() GoodID { return f.good }

// TFP is the productivity per level of the firm's first method.
func (f *Firm) TFP() float64 { return f.Methods[0].TFP }

func (f *Firm) unitCost(fc Factor, prices []float64, wage float64) float64 {
	switch fc.Kind {
	case LaborFactor:
		return wage
	case DepositFactor: // what a unit of its deposit earns it
		return math.Max(f.DepositRent, 1e-9)
	case CompositeFactor:
		c := f.cat.Composites[fc.Composite]
		return PriceIndex(prices, c.Goods, c.Sigma)
	default:
		return prices[fc.Good]
	}
}

// LevelProfit is what one level of the firm's i-th method would earn a tick
// at these prices, working at its best: with constant returns, a level's
// share of revenue, one less the exponents. Owners compare methods by it.
func (f *Firm) LevelProfit(i int, prices []float64, wage float64) float64 {
	m := f.Methods[i]
	p := f.worth(prices[f.good])
	k, s := m.TFP*f.Agglom*f.Mult, 0.0
	for _, fc := range m.Factors {
		k *= math.Pow(fc.Exp*p/f.unitCost(fc, prices, wage), fc.Exp)
		s += fc.Exp
	}
	return (1 - s) * p * math.Pow(k, 1/(1-s))
}

// worth is what a unit of the firm's output is worth to it when it plans
// at price p. A firm that takes the price as given (the default) plans to
// make what it can sell at a profit at that price: it hires and buys until
// the last worker or input adds as much to its sales as it costs, so price
// equals its marginal cost. A monopoly knows that selling more lowers the
// price: a unit more earns only its marginal revenue, the price less what
// the lower price loses on the rest, p(1 - s/Elasticity) for a firm with a
// share s of its market. It plans on that, so it makes less, and the
// market's price is higher, by a markup over marginal cost. Its share is
// what it offered of all the tile's market offered, imports included (the
// merchants who bring the good from other tiles are its rivals), so cheap
// imports shrink its share and its markup with it.
func (f *Firm) worth(p float64) float64 {
	if !f.Monopoly {
		return p
	}
	return p * math.Max(0.05, 1-f.share/f.Elasticity)
}

// Plan sets the profit-maximising labor and goods demand at current prices,
// capped by cash: each method's, added up.
//
// With q = A prod f_i^a_i and s = sum a_i < 1:
//
//	q* = (A prod (a_i p / w_i)^a_i)^(1/(1-s)),   f_i* = a_i p q* / w_i
//
// Composite factors are then split into their cheapest goods mix.
func (f *Firm) Plan(prices []float64, wage float64) {
	f.PlanLabor, f.DesiredSpend = 0, 0
	for i := range f.PlanQty {
		f.PlanQty[i], f.PlanHas[i] = 0, false
	}
	for _, m := range f.Methods {
		m.planLabor = 0
		for g := range m.planQty {
			m.planQty[g] = 0
		}
	}
	if !f.Enabled {
		return
	}
	p := f.worth(prices[f.good])
	type plan struct {
		m    *Method
		want []float64
		cost []float64
		q, s float64
	}
	var plans []plan
	total := 0.0
	for i, m := range f.Methods {
		if !m.Runs() || f.MethodLevels(i) == 0 {
			continue
		}
		n := len(m.Factors)
		pl := plan{m: m, want: make([]float64, n), cost: make([]float64, n)}
		k := f.effectiveTFP(i)
		for j, fc := range m.Factors {
			pl.cost[j] = f.unitCost(fc, prices, wage)
			pl.s += fc.Exp
		}
		for j, fc := range m.Factors {
			k *= math.Pow(fc.Exp*p/pl.cost[j], fc.Exp)
		}
		pl.q = math.Pow(k, 1/(1-pl.s))
		for j, fc := range m.Factors {
			pl.want[j] = fc.Exp * p * pl.q / pl.cost[j]
		}
		total += pl.q
		plans = append(plans, pl)
	}
	// The firm's deposit is fixed: it shares it among its methods as each
	// would want it at what a unit of it earns, and each plans its other
	// inputs around its share.
	held := false
	for _, pl := range plans {
		held = held || pl.m.holds()
	}
	if held {
		deposit := 0.0
		for _, pl := range plans {
			for j, fc := range pl.m.Factors {
				if fc.Kind == DepositFactor {
					deposit += pl.want[j]
				}
			}
		}
		total = 0
		rent := 0.0 // what its methods' shares of the deposit earn
		for k := range plans {
			pl := &plans[k]
			pl.m.deposit = 0
			if !pl.m.holds() {
				total += pl.q
				continue
			}
			kk, s := f.effectiveTFP(f.methodIndex(pl.m)), 0.0
			for j, fc := range pl.m.Factors {
				switch {
				case fc.Kind == DepositFactor:
					pl.m.deposit = f.Deposit * pl.want[j] / math.Max(deposit, 1e-300)
					pl.want[j] = pl.m.deposit
					kk *= math.Pow(pl.want[j], fc.Exp)
				default:
					kk *= math.Pow(fc.Exp*p/pl.cost[j], fc.Exp)
					s += fc.Exp
				}
			}
			pl.q, pl.s = math.Pow(kk, 1/(1-s)), s
			for j, fc := range pl.m.Factors {
				switch {
				case fc.Kind == DepositFactor:
					rent += fc.Exp * p * pl.q
				default:
					pl.want[j] = fc.Exp * p * pl.q / pl.cost[j]
				}
			}
			total += pl.q
		}
		if f.Deposit > 0 {
			f.DepositRent = rent / f.Deposit
		}
	}
	// Stock beyond a tick's output is stock it failed to sell (when it
	// plans, its stock still holds yesterday's output, not yet offered): it
	// makes what it wants to sell less that excess, so goods nobody buys
	// stop being made instead of piling up. Scaling a method's every factor
	// by x^(1/s) scales its output by x.
	if over := f.Inventory - total; over > 0 && total > 0 {
		x := math.Max(0, total-over) / total
		for _, pl := range plans {
			scale := math.Pow(x, 1/pl.s)
			for j, fc := range pl.m.Factors {
				if fc.Kind != DepositFactor { // its deposit it keeps
					pl.want[j] *= scale
				}
			}
		}
	}
	spend := 0.0
	for _, pl := range plans {
		for j, fc := range pl.m.Factors {
			if fc.Kind != DepositFactor { // its own: nothing to pay
				spend += pl.want[j] * pl.cost[j]
			}
		}
	}
	f.DesiredSpend = spend
	budget := 0.9 * math.Max(f.Cash, 0)
	scale := 1.0
	if spend > budget { // liquidity constraint
		scale = budget / spend
	}
	for _, pl := range plans {
		for j, fc := range pl.m.Factors {
			w := pl.want[j] * scale
			switch fc.Kind {
			case LaborFactor:
				pl.m.planLabor += w
			case GoodFactor:
				pl.m.planQty[fc.Good] += w
				f.PlanHas[fc.Good] = true
			case CompositeFactor:
				c := f.cat.Composites[fc.Composite]
				for k, x := range Split(w, prices, c.Goods, c.Sigma) {
					pl.m.planQty[c.Goods[k]] += x
					f.PlanHas[c.Goods[k]] = true
				}
			}
		}
		f.PlanLabor += pl.m.planLabor
		for g, x := range pl.m.planQty {
			f.PlanQty[g] += x
		}
	}
}

// methodIndex is m's index among the firm's methods.
func (f *Firm) methodIndex(m *Method) int {
	for i, x := range f.Methods {
		if x == m {
			return i
		}
	}
	return -1
}

// methodInputs is method m's share of what the firm got today: of each
// good, its planned share (all of it, for a firm's only method).
func (f *Firm) methodInputs(m *Method, out []float64) {
	for g, got := range f.Inputs {
		switch {
		case f.PlanQty[g] > 0:
			out[g] = got * m.planQty[g] / f.PlanQty[g]
		case len(f.Methods) == 1:
			out[g] = got
		default:
			out[g] = 0
		}
	}
}

// Produce turns this tick's labor and inputs into output: each method's
// share of them (its share of the plan) into its output.
func (f *Firm) Produce() float64 {
	q := 0.0
	var share []float64
	for i, m := range f.Methods {
		m.Output, m.labor = 0, 0
		if !m.Runs() || f.MethodLevels(i) == 0 {
			continue
		}
		in := f.Inputs
		m.labor = f.Labor
		if len(f.Methods) > 1 {
			if share == nil {
				share = make([]float64, len(f.Inputs))
			}
			f.methodInputs(m, share)
			in = share
			if f.PlanLabor > 0 {
				m.labor = f.Labor * m.planLabor / f.PlanLabor
			}
		}
		x := f.effectiveTFP(i)
		for _, fc := range m.Factors {
			x *= math.Pow(factorAmount(f.cat, fc, m, m.labor, in), fc.Exp)
		}
		m.Output = x
		q += x
	}
	f.Inventory += q
	if f.Used == nil {
		f.Used = make([]float64, len(f.Inputs))
	}
	copy(f.Used, f.Inputs)
	for i := range f.Inputs {
		f.Inputs[i] = 0
	}
	f.LastOutput = q
	return q
}

// CrowdingMult is how much one more level would multiply the firm's
// output from the same workers, inputs and deposit:
// ((n+1)/n)^(1-s). Output is constant-returns in levels and the variable
// factors together, so the gain depends only on the number of levels.
func (f *Firm) CrowdingMult() float64 {
	n := float64(max(f.Levels, 1))
	return math.Pow((n+1)/n, 1-f.Methods[f.Main()].exponentSum())
}

// NextLevelMult is how much one more level would multiply the firm's
// output from the same workers, inputs and deposit.
func (f *Firm) NextLevelMult() float64 { return f.CrowdingMult() }

// ValueAdded is what the firm added today: its output at the given price,
// less the goods it used up (wages and profits are the value it added).
func (f *Firm) ValueAdded(price float64) float64 {
	return f.LastOutput*price - f.tickInputs
}
