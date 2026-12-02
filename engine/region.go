package engine

import (
	"fmt"
	"math"
)

// Region is a tile of the world, joined to others by links, with its own pops, firms, labor
// market and goods markets.
type Region struct {
	ID      int
	Name    string
	cat     *Catalog // its goods
	joined  bool     // in an economy (NewEconomy)
	Firms   []*Firm
	made    []bool // shared with the world (Economy.refreshMade)
	Pops    []*Pop
	Markets []*Market // indexed by good
	Wage    float64

	Real GDPChain // real GDP, linked each period (LinkGDP)
	warm bool     // past the real GDP chain's warm-up (set at each link)

	UtilityEMA float64 // smoothed utility per person; migration follows it

	// The levers (see the package doc), and the accounts.
	IncomeTax    float64  // the share withheld from every income paid here
	Withheld     float64  // taxes withheld, until someone takes them
	Duties       float64  // import duties collected here, until someone takes them
	Buyers       []*Buyer // outside buyers in its markets
	PaybackMult  float64  // scales the payback owners ask of a new level (1: as is)
	GrowthBonus  float64  // added to its people's growth a tick, beyond their natural growth
	SpoilageMult float64  // scales the spoilage of goods shipped from it (1: as is)
	SpendShare   float64  // the share of their cash its people spend a tick (DefaultSpendShare)

	House    *TradingHouse // the tile's merchants
	outbound [][]*Trader   // routes buying here, by good (transport: all of them)
	bidders  [][]*Trader   // those of them that may bid today (see listBidders)
	inbound  [][]*Trader   // traders selling here, by good

	soldHere []*Trader // routes that sold here today: their houses are owed (see settleHouses)

	prices, demandBuf []float64 // scratch
	// firms by the goods they may buy and the good they make (built once)
	firmsBuying, firmsMaking [][]int
	investBuying             [][]int // per good, the firms buying it for their capital this tick
	mkt                      marketScratch
	popDemand                [][]float64
}

// wageSpeed is how fast the wage moves with the labour market's excess
// demand.
const wageSpeed = 0.1

// newRegion makes a region of a catalog's goods, with its firms and no
// people: a market for each good, and its merchants.
func newRegion(c *Catalog, name string, firms []*Firm) *Region {
	n := c.NumGoods
	r := &Region{Name: name, cat: c, Firms: firms, Wage: 1, PaybackMult: 1, SpoilageMult: 1, SpendShare: DefaultSpendShare,
		outbound: make([][]*Trader, n), inbound: make([][]*Trader, n), bidders: make([][]*Trader, n), prices: make([]float64, n)}
	for g := range c.Goods {
		speed := priceSpeed
		if c.Goods[g].PriceSpeed > 0 {
			speed = c.Goods[g].PriceSpeed
		}
		r.Markets = append(r.Markets, &Market{Good: GoodID(g), Price: 1, Speed: speed, MinVolume: 0.1})
	}
	r.House = &TradingHouse{Region: r}
	return r
}

// AddFirm adds a firm of the region's catalog: a new trade set up in it.
func (r *Region) AddFirm(f *Firm) error {
	if f == nil || f.cat != r.cat {
		return fmt.Errorf("region %s: a firm of another catalog", r.Name)
	}
	for _, x := range r.Firms {
		if x.Name == f.Name {
			return fmt.Errorf("region %s: it has a firm named %q", r.Name, f.Name)
		}
	}
	r.Firms = append(r.Firms, f)
	r.firmsBuying, r.firmsMaking = nil, nil // (indexed again)
	return nil
}

// AddPop adds a pop of the region's catalog.
func (r *Region) AddPop(p *Pop) error {
	if p == nil || p.cat != r.cat {
		return fmt.Errorf("region %s: a pop of another catalog", r.Name)
	}
	r.Pops = append(r.Pops, p)
	r.popDemand = append(r.popDemand, make([]float64, r.cat.NumGoods))
	return nil
}

// NewBuyer makes an outside buyer for the region's markets, with no bids,
// and adds it.
func (r *Region) NewBuyer() *Buyer {
	b := &Buyer{Bid: make([]float64, r.cat.NumGoods), Got: make([]float64, r.cat.NumGoods)}
	r.Buyers = append(r.Buyers, b)
	return b
}

// connect hands each route to the trading house of the tile it leaves from
// and lists it with the markets it buys and sells in.
func connect(traders []*Trader) {
	for _, t := range traders {
		r := t.Origin
		t.House = r.House
		t.slot = len(r.House.Routes)
		r.House.Routes = append(r.House.Routes, t)
		r.outbound[t.Good] = append(r.outbound[t.Good], t)
		r.outbound[r.cat.Transport] = append(r.outbound[r.cat.Transport], t)
		t.Dest.inbound[t.Good] = append(t.Dest.inbound[t.Good], t)
	}
}

// Prices returns the current price of every good (a fresh slice).
func (r *Region) Prices() []float64 {
	out := make([]float64, len(r.Markets))
	for g, m := range r.Markets {
		out[g] = m.Price
	}
	return out
}

func (r *Region) refreshPrices() []float64 {
	for g, m := range r.Markets {
		r.prices[g] = m.Price
	}
	return r.prices
}

// Plan lets every firm plan at current prices.
func (r *Region) Plan() {
	for _, p := range r.Pops {
		p.Income = 0
	}
	r.UpdateAgglomeration()
	prices := r.refreshPrices()
	for _, f := range r.Firms {
		f.TickRevenue, f.TickCost, f.tickInputs = 0, 0, 0
		for g := range f.CapitalIn {
			f.CapitalIn[g], f.investWant[g], f.upkeepWant[g] = 0, 0, 0
		}
		if len(f.Methods) > 1 {
			for _, m := range f.Methods {
				m.checkInputs(r.cat, r.made)
			}
		}
		f.Plan(prices, r.Wage)
	}
}

// priceSpeed is how fast a market's price moves against excess demand in a
// tick, unless its good says otherwise (Good.PriceSpeed).
const priceSpeed = 0.1

// Investment rules (when Economy.Investment is on). The engine counts ticks;
// these are calibrated for a tick of a day, as in the example economy.
const (
	// a new level must repay its cost in 3650 ticks of profit: at a tick a
	// day, ten years, a return of 10% a year, about what 19th-century firms
	// asked of new works
	investPayback = 3650.0
	investMinAge  = 100 // ticks before a firm's profit record counts
	// a private level (or a refit) takes this long to build, at the
	// quickest: nine months, as a mill or a terrace of houses took most of
	// a year to put up. Its buying is spread over that time, so a boom's
	// building raises the demand for builders steadily rather than in bursts.
	buildTicks  = 270
	disinvestAt = 100 // ticks of losses before a firm closes a level
)

// investQ is how much of its capital a firm's owners plan to add in
// investYear ticks for each time over beyond once that a level repays what
// they ask: Tobin's q, in Hayashi's form, in which investment runs in
// proportion to q - 1, the margin by which new capital is worth more than
// it costs. A level that repays twice what they ask has them add a quarter
// of their capital in a year; one that barely repays it, hardly any. Each
// firm goes by its own profits and prices, so the clear winners grow soon
// and the marginal ones slowly, rather than every owner on the map at once,
// and when rents in a boomtown doubled its builders put up streets at a
// time, as Manchester's did in the 1830s.
const (
	investQ    = 0.1
	investYear = 365.0
)

// planLevels is the levels a firm's owners plan after a tick, from what
// they had planned, the levels they have and how many times over a level
// repays what they ask (pays). What no longer pays is not built. They plan
// no further ahead than a build's worth: what is underway is not yet
// earning, and plans made while it is built would build the same gap twice.
func planLevels(planned float64, levels int, pays float64) float64 {
	if pays <= 1 {
		return 0
	}
	rate := math.Max(investQ*float64(levels)/investYear, 1/investDecideTicks) * (pays - 1)
	return math.Min(planned+rate, math.Max(1, rate*buildTicks))
}

// investDecideTicks is how long owners take to plan a level that repays
// twice what they ask, at the least: a small trade, a works or two, adds a
// works at a time, not a share of what it has, and a new trade grows from
// its first works as fast as one that size could.
const investDecideTicks = 180.0

// refitDecideTicks is the same for refitting a working level to another
// method: owners are slower to tear out machinery that still runs than to
// build anew, so a better method spreads slowly, works one by one.
const refitDecideTicks = 365.0

// planInvestment starts private expansions where a level would repay itself,
// and sets what each firm buys this tick for its capital: its upkeep (each
// good its levels are made of wears at its own rate, Good.Wear), and the
// next part of its expansion while what is left of it still pays at
// today's prices (when building costs rise, projects wait, as real ones did).
func (r *Region) planInvestment() {
	payback := float64(investPayback)
	payback *= r.PaybackMult
	if r.investBuying == nil {
		r.investBuying = make([][]int, r.cat.NumGoods)
	}
	for g := range r.investBuying {
		r.investBuying[g] = r.investBuying[g][:0]
	}
	for i, f := range r.Firms {
		if f.Levels < 1 || f.Fixed {
			continue
		}
		f.levelValue = f.CapitalValue(r.prices) / float64(f.Levels)
		// what a level earns, less its deposit's rent: a new level adds
		// what the levels earn, not the deposit, which it only shares
		perLevel := (f.ProfitEMA - f.depositRent()) / float64(f.Levels)
		payback := payback
		if f.Payback > 0 {
			payback *= f.Payback
		}
		// the method a level would earn most on, and the one whose levels
		// earn least: refitting one of the second to the first adds the
		// difference
		best, bestProfit := f.BestMethod(r.prices, r.Wage)
		if f.Monopoly && best >= 0 {
			// a monopoly builds on what a level more adds to its profit
			// (at its marginal revenue), not on the markup its levels earn
			// on average: more capacity would lower its price
			perLevel = math.Min(perLevel, bestProfit)
		}
		worst, worstProfit := f.WorstMethod(r.prices, r.Wage)
		refitGain := 0.0
		if best >= 0 && worst >= 0 && best != worst {
			refitGain = bestProfit - worstProfit
		}
		if f.Enabled && f.Age > investMinAge && best >= 0 {
			full := f.AtCap()
			// how many times over each project repays its cost within the payback
			var refit, build float64
			if refitGain > 0 {
				refit = refitGain * payback / NewRefit(f, worst, best, false).Value(r.prices)
			}
			if v := f.Methods[best].LevelValue(r.prices); v > 0 {
				build = perLevel * payback / v
			}
			var refitUrge float64
			if refit > 1 {
				refitUrge = math.Min(1, refit-1) / refitDecideTicks
				f.Urge = math.Min(f.Urge+refitUrge, 1)
			}
			// the levels the owners plan, while a level pays: they plan the
			// next while one is being built, as a booming trade's many
			// builders work side by side, and start what they have planned,
			// in whole levels, when nothing is underway
			if full {
				f.Planned = 0
			} else {
				f.Planned = planLevels(f.Planned, f.Levels, build)
			}
			if f.Expansion == nil {
				switch {
				case refitUrge > 0 && f.Urge >= 1:
					f.Urge = 0
					f.Expansion = NewRefit(f, worst, best, false)
				case f.Planned >= 1:
					n := int(f.Planned)
					f.Planned -= float64(n)
					f.Expansion = NewLevels(f, best, n, false)
				}
			}
		}
		want := f.investWant              // reset each tick in Plan
		if f.Enabled && f.ProfitEMA > 0 { // capital that loses money is left to wear out
			f.capitalStock(want)
			for g := range want {
				want[g] *= r.cat.Goods[g].Wear
				f.upkeepWant[g] = want[g]
			}
		}
		if e := f.Expansion; e != nil && !e.External {
			gain := perLevel * float64(max(1, e.Levels)-e.Opened) // what its unfinished levels add
			if e.Refit {                                          // what it still adds at today's prices
				gain = f.LevelProfit(e.Method, r.prices, r.Wage) - f.LevelProfit(e.From, r.prices, r.Wage)
			}
			if gain*payback >= e.Value(r.prices) {
				for k, s := range e.Need { // each good over buildTicks at the quickest (a refit takes as long to put in)
					want[s.Good] += math.Min(s.Qty/buildTicks, math.Max(0, s.Qty-e.Got[k]))
				}
			}
		}
		cost := 0.0
		for g, q := range want {
			cost += q * r.prices[g]
		}
		if cost <= 0 {
			continue
		}
		f.DesiredSpend += cost
		planned := f.PlanLabor * r.Wage
		for g, q := range f.PlanQty {
			planned += q * r.prices[g]
		}
		k := math.Max(0, math.Min(1, (0.9*f.Cash-planned)/cost)) // as far as its cash goes
		for g, q := range want {
			if q > 0 {
				want[g] = k * q
				f.upkeepWant[g] = math.Min(f.upkeepWant[g], want[g])
				if want[g] > 0 {
					r.investBuying[g] = append(r.investBuying[g], i)
				}
			}
		}
	}
}

// settleFirms updates profit records, finishes expansions and closes levels
// that keep losing money.
func (r *Region) settleFirms() {
	for _, f := range r.Firms {
		f.Age++
		f.ProfitEMA = 0.95*f.ProfitEMA + 0.05*(f.TickRevenue-f.TickCost)
		if f.Levels > 1 { // wear, less today's upkeep (made good at the market), in levels
			if v := f.CapitalValue(r.prices); v > 0 {
				f.Wear += f.wear(r.prices) * float64(f.Levels) / v
			}
			if f.Wear >= 1 {
				f.dropLevel(r)
				f.Wear--
			}
		}
		// a project of several levels opens each as it is finished, as a
		// street of houses is let house by house, not on the day the last
		// is roofed
		if e := f.Expansion; e != nil && !e.Refit && e.Levels > 1 {
			for done := int(e.ready()*float64(e.Levels) + 1e-9); e.Opened < min(done, e.Levels-1); e.Opened++ {
				f.addLevel(e.Method)
			}
		}
		if e := f.Expansion; e != nil && e.Done() {
			f.Expansion = nil
			if e.Refit {
				f.refit(e.From, e.Method)
			} else {
				for range max(1, e.Levels) - e.Opened {
					f.addLevel(e.Method)
				}
			}
		}
		if f.ProfitEMA < 0 && f.Levels > 1 {
			f.LossTicks++
			if f.LossTicks > disinvestAt {
				f.dropLevel(r)
				f.LossTicks = 0
			}
		} else {
			f.LossTicks = 0
		}
	}
}

// LaborMarket lets firms hire at the going wage. If they want more labor than
// exists, each gets the same fraction. Pops fill the jobs in turn (a pop's
// labor can be split across firms), and get paid by the firm that employs them.
func (r *Region) LaborMarket() {
	// a firm only claims the workers it can pay the full wage; the rest look
	// for work at firms that can. Outside employers (Buyer.Hire) hire after
	// the firms, and pay from their account.
	totalD := 0.0
	for _, f := range r.Firms {
		if r.Wage > 0 {
			f.PlanLabor = math.Min(f.PlanLabor, math.Max(f.Cash, 0)/r.Wage)
		}
		totalD += f.PlanLabor
	}
	for _, b := range r.Buyers {
		totalD += b.Hire
	}
	workers := r.ClassPops(Workers)
	supply := 0.0
	for _, p := range workers {
		supply += p.Size
	}
	scale := 0.0
	if totalD > 0 {
		scale = math.Min(1, supply/totalD)
	}
	for _, p := range r.Pops {
		p.Jobs = p.Jobs[:0]
	}
	pi := 0
	free := workers[0].Size
	// hire fills employer e's jobs (a firm's index, or len(Firms) on for a
	// buyer), paying from cash
	hire := func(e int, need float64, cash *float64) {
		wage := r.Wage
		for need > 1e-12 && pi < len(workers) {
			pop := workers[pi]
			take := math.Min(need, free)
			if n := len(pop.Jobs); n > 0 && pop.Jobs[n-1].Firm == e {
				pop.Jobs[n-1].Amount += take
			} else {
				pop.Jobs = append(pop.Jobs, Job{e, take})
			}
			r.PayIncome(pop, take*wage)
			*cash -= take * wage
			need -= take
			free -= take
			if free <= 1e-12 {
				pi++
				if pi < len(workers) {
					free = workers[pi].Size
				} else {
					free = 0
				}
			}
		}
	}
	for fi, f := range r.Firms {
		f.Labor = f.PlanLabor * scale
		cash0 := f.Cash
		hire(fi, f.Labor, &f.Cash)
		f.TickCost += cash0 - f.Cash
	}
	for bi, b := range r.Buyers {
		b.Hired = b.Hire * scale
		hire(len(r.Firms)+bi, b.Hired, &b.Account)
	}
	excess := (totalD - supply) / supply
	r.Wage = math.Max(MinPrice, math.Min(MaxPrice, r.Wage*math.Exp(wageSpeed*clip(excess)))) // bounded, like prices
}

type agentKind int

const (
	popAgent agentKind = iota
	firmAgent
	traderAgent
	buyerAgent
	investAgent
)

type agentRef struct {
	kind agentKind
	idx  int
}

// listBidders lists, per good, the routes leaving the tile that may place
// an order today: those buying (Active) or with stock waiting for transport.
// The rest (most routes, on a big map) bid nothing, so the markets skip them.
func (r *Region) listBidders(planned []*Trader) {
	if r.bidders == nil {
		r.bidders = make([][]*Trader, r.cat.NumGoods)
	}
	for g := range r.bidders {
		r.bidders[g] = r.bidders[g][:0]
	}
	// routes are in the house's order, as each good's outbound list is
	for _, t := range planned {
		if t.Active || t.StockOrigin > 0 {
			r.bidders[t.Good] = append(r.bidders[t.Good], t)
			r.bidders[r.cat.Transport] = append(r.bidders[r.cat.Transport], t)
		}
	}
}

// marketScratch are a tile's reusable buffers for clearing its markets.
type marketScratch struct {
	bids, asks         []Order
	bidRefs, askRefs   []agentRef
	bidFills, askFills []float64
}

// indexFirms lists, per good, the firms that may buy it (it is one of their
// inputs) and those that make it, in firm order.
func (r *Region) indexFirms() {
	r.firmsBuying, r.firmsMaking = make([][]int, r.cat.NumGoods), make([][]int, r.cat.NumGoods)
	for i, f := range r.Firms {
		r.firmsMaking[f.good] = append(r.firmsMaking[f.good], i)
		for _, fc := range f.factors() {
			switch fc.Kind {
			case GoodFactor:
				r.addBuyer(fc.Good, i)
			case CompositeFactor:
				for _, g := range r.cat.Composites[fc.Composite].Goods {
					r.addBuyer(g, i)
				}
			}
		}
	}
}

func (r *Region) addBuyer(g GoodID, firm int) {
	if l := r.firmsBuying[g]; len(l) == 0 || l[len(l)-1] != firm {
		r.firmsBuying[g] = append(l, firm)
	}
}

// GoodsMarkets clears every goods market. Buyers: pops, firms (inputs),
// traders leaving from here. Sellers: local firms, traders arriving here.
func (r *Region) GoodsMarkets() {
	prices := r.refreshPrices()
	var plan demandPlan // the same prices for every pop here
	plan.prepare(r.cat.Needs, prices)
	for i, p := range r.Pops {
		p.demand(&plan, r.SpendShare, r.popDemand[i])
		for g := range p.Consumed {
			p.Consumed[g] = 0
		}
	}
	if r.firmsBuying == nil {
		r.indexFirms()
	}
	sc := &r.mkt
	bids, asks, bidRefs, askRefs := sc.bids, sc.asks, sc.bidRefs, sc.askRefs
	defer func() { sc.bids, sc.asks, sc.bidRefs, sc.askRefs = bids, asks, bidRefs, askRefs }()
	for g, market := range r.Markets {
		gid := GoodID(g)
		if r.made != nil && !r.made[g] { // not in play yet (Economy.refreshMade)
			market.Supply, market.Demand = 0, 0
			continue
		}
		bids, asks, bidRefs, askRefs = bids[:0], asks[:0], bidRefs[:0], askRefs[:0]
		for i, p := range r.Pops {
			if q := r.popDemand[i][g]; q > 0 {
				bids = append(bids, Order{&p.Cash, q})
				bidRefs = append(bidRefs, agentRef{popAgent, i})
			}
		}
		for _, i := range r.firmsBuying[g] {
			if f := r.Firms[i]; f.PlanHas[g] {
				bids = append(bids, Order{&f.Cash, f.PlanQty[g]})
				bidRefs = append(bidRefs, agentRef{firmAgent, i})
			}
		}
		for i, t := range r.bidders[g] {
			if q := t.Bid(gid); q > 0 {
				bids = append(bids, Order{&t.House.Cash, q})
				bidRefs = append(bidRefs, agentRef{traderAgent, i})
			}
		}
		if r.investBuying != nil {
			for _, i := range r.investBuying[g] {
				f := r.Firms[i]
				bids = append(bids, Order{&f.Cash, f.investWant[g]})
				bidRefs = append(bidRefs, agentRef{investAgent, i})
			}
		}
		for i, b := range r.Buyers {
			if b.Bid[g] > 0 {
				bids = append(bids, Order{&b.Account, b.Bid[g]})
				bidRefs = append(bidRefs, agentRef{buyerAgent, i})
			}
		}
		power := false // a monopoly in this market notes its share of it
		for _, i := range r.firmsMaking[g] {
			if f := r.Firms[i]; f.Inventory > 0 {
				asks = append(asks, Order{&f.Cash, f.Inventory})
				askRefs = append(askRefs, agentRef{firmAgent, i})
			}
			power = power || r.Firms[i].Monopoly
		}
		for i, t := range r.inbound[g] {
			if t.StockDest > 0 { // the house is another tile's: it is paid later
				asks = append(asks, Order{&t.proceeds, t.StockDest})
				askRefs = append(askRefs, agentRef{traderAgent, i})
			}
		}

		if power {
			offered := 0.0
			for _, a := range asks {
				offered += a.Qty
			}
			for _, i := range r.firmsMaking[g] {
				if f := r.Firms[i]; f.Monopoly {
					f.share = 0
					if offered > 0 {
						f.share = f.Inventory / offered
					}
				}
			}
		}
		price := market.Price // what trade happens at; Clear then moves the price
		var bidFills, askFills []float64
		bidFills, askFills = market.clearInto(bids, asks, sc.bidFills, sc.askFills)
		sc.bidFills, sc.askFills = bidFills, askFills

		for i, ref := range bidRefs {
			got := bidFills[i]
			switch ref.kind {
			case popAgent:
				r.Pops[ref.idx].Consumed[g] = got
			case firmAgent:
				r.Firms[ref.idx].Inputs[g] += got
				r.Firms[ref.idx].TickCost += got * price
				r.Firms[ref.idx].tickInputs += got * price
			case traderAgent:
				t := r.bidders[g][ref.idx]
				t.Receive(gid, got)
				t.House.Spent += got * price
			case buyerAgent:
				r.Buyers[ref.idx].Got[g] = got
			case investAgent: // upkeep first, then the expansion
				f := r.Firms[ref.idx]
				f.CapitalIn[g] += got
				upkeep := math.Min(got, f.upkeepWant[g])
				if f.levelValue > 0 {
					f.Wear = math.Max(0, f.Wear-upkeep*price/f.levelValue)
				}
				f.TickCost += upkeep * price
				if e := f.Expansion; e != nil && !e.External {
					e.Deliver(gid, got-upkeep)
				}
			}
		}
		for i, ref := range askRefs {
			sold := askFills[i]
			if ref.kind == firmAgent {
				r.Firms[ref.idx].Inventory -= sold
				r.Firms[ref.idx].TickRevenue += sold * price
			} else {
				t := r.inbound[g][ref.idx]
				t.StockDest -= sold
				r.soldHere = append(r.soldHere, t)
				if rate, _ := t.Border(); rate > 0 { // import tariff, paid on sale
					duty := sold * price * rate
					t.proceeds -= duty
					t.duty += duty
					r.Duties += duty
				}
			}
		}
	}
	r.capUnsuppliedPrices()
}

// UnsuppliedPriceCap is how far above the tile's typical price (the median
// price of the goods it has sellers for) a good nobody sells there may climb,
// and how far below it a good nobody buys there may fall. A shortage still
// pulls in imports and producers, but a good no one can make yet doesn't
// build up a price that means nothing, which the first producer and
// merchants would then take at face value. Likewise a good no one wants for
// now (war materiel in peacetime) doesn't sink to nothing, and needn't take
// a long time to climb back once buyers return.
const UnsuppliedPriceCap = 10.0

// capUnsuppliedPrices holds the price of goods with no supply here to at most
// UnsuppliedPriceCap times the tile's typical price, and of goods with no
// demand to speak of (below the market's MinVolume: merchants keep a
// trickle of bids open on every route) to at least that fraction of it.
func (r *Region) capUnsuppliedPrices() {
	var sold []float64
	for _, m := range r.Markets {
		if m.Supply > 0 {
			sold = append(sold, m.Price)
		}
	}
	if len(sold) == 0 {
		return
	}
	typical := median(sold)
	high, low := UnsuppliedPriceCap*typical, typical/UnsuppliedPriceCap
	for g, m := range r.Markets {
		if r.made != nil && !r.made[g] {
			continue // not in play: no price to speak of
		}
		if m.Supply <= 0 && m.Price > high {
			m.Price = high
		}
		if m.Demand < m.MinVolume && m.Price < low { // (merchants' standing bids are a trickle)
			m.Price = low
		}
	}
}

// Produce decays unsold stock, then lets every firm produce.
func (r *Region) Produce() {
	for _, f := range r.Firms {
		f.Inventory *= 1 - r.cat.Goods[f.good].Spoilage
		f.Produce()
	}
}

// ClassPops lists the tile's pops of a class.
func (r *Region) ClassPops(c Class) []*Pop {
	var out []*Pop
	for _, p := range r.Pops {
		if p.Class == c {
			out = append(out, p)
		}
	}
	return out
}

// owners are the pops that own the tile's firms and trading house. Where
// there is no owner class everyone owns a share.
func (r *Region) owners() []*Pop {
	if o := r.ClassPops(Owners); len(o) > 0 {
		return o
	}
	return r.Pops
}

// PayDividends settles a firm or trader with its owners. Cash is pulled
// toward a target that covers what the business wants to spend: excess is
// paid out as dividends, a shortfall is met by the owners investing (at most
// 10% of their cash per tick). Money is conserved.
func (r *Region) PayDividends(cash *float64, cashBuffer, desiredSpend float64, owners []*Pop) {
	const rate, maxCall = 0.5, 0.1
	target := cashBuffer + 1.2*desiredSpend
	div := (*cash - target) * rate
	ownCash, ownSize := 0.0, 0.0
	for _, p := range owners {
		ownCash += p.Cash
		ownSize += p.Size
	}
	if div < 0 {
		div = math.Max(div, -maxCall*ownCash)
	}
	*cash -= div
	for _, p := range owners {
		if div < 0 {
			p.Cash += div * (p.Cash / ownCash) // investment is not taxed
		} else {
			r.PayIncome(p, div*(p.Size/ownSize))
		}
	}
}

// Agglomeration: on every tile, industry and services are more productive the
// more people live there: (people / SizeBonusPop)^SizeBonusExp. Busy tiles pay
// better, draw migrants and grow further, so cities emerge where trade and
// resources concentrate people; thin tiles stay rural. The pull is mild (a
// tile twice the size is 9% more productive): at 0.45 (37%) a tile that
// grew drew people from its neighbours, which made it grow further, and
// small tiles emptied to the migration floor.
const (
	SizeBonusPop = 100.0 // a starting tile's people: bonus 1
	SizeBonusExp = 0.12
)

// SizeBonus is the productivity multiplier the tile's size gives its
// non-primary firms.
func (r *Region) SizeBonus() float64 {
	return math.Pow(math.Max(r.Population(), 1)/SizeBonusPop, SizeBonusExp)
}

// UpdateAgglomeration sets what the tile's size does to its industry and
// services.
func (r *Region) UpdateAgglomeration() {
	b := r.SizeBonus()
	for _, f := range r.Firms {
		if f.Sector != Primary {
			f.Agglom = b
		}
	}
}

// Population growth per tick: well-fed people multiply, hungry ones don't.
// Natural growth is PopGrowthSlope * (basic needs met - PopGrowthNeutral),
// within [PopGrowthMin, PopGrowthMax]: at a tick a day, as in the example
// economy, about 1.4% a year where people eat well, as in 1820. Anything
// else that moves births and deaths (medicine, sanitation) comes from
// outside as GrowthBonus.
const (
	PopGrowthSlope   = 0.035 / 365
	PopGrowthNeutral = 0.5
	PopGrowthMin     = -0.03 / 365
	PopGrowthMax     = 0.02 / 365
)

// BasicNeedsMet is how far the tile's people satisfy their basic needs, on
// average: Q/(Q+r) per basic need group (0 = nothing, 1 = plenty).
func (r *Region) BasicNeedsMet() float64 {
	s, n := 0.0, 0
	for _, nd := range r.cat.Needs {
		if nd.Tier != Basic {
			continue
		}
		pop := r.Population()
		q := 0.0
		for _, p := range r.Pops {
			q += Aggregate(p.Consumed, nd.Goods, nd.Sigma)
		}
		q /= pop
		s += q / (q + nd.Requirement)
		n++
	}
	return s / float64(n)
}

// NaturalGrowth is the tile's population growth per tick at current
// consumption before its limits: what eating well or badly does.
func (r *Region) NaturalGrowth() float64 {
	return PopGrowthSlope * (r.BasicNeedsMet() - PopGrowthNeutral)
}

// GrowthRate is the tile's population growth per tick: its natural growth
// within its limits, and GrowthBonus.
func (r *Region) GrowthRate() float64 {
	return math.Max(PopGrowthMin, math.Min(PopGrowthMax, r.NaturalGrowth())) + r.GrowthBonus
}

// grow applies a tick of population growth. Newborns bring no cash.
func (r *Region) grow() {
	f := 1 + r.GrowthRate()
	for _, p := range r.Pops {
		p.Size *= f
	}
}

// Money is the cash held by the region's pops and firms.
func (r *Region) Money() float64 {
	s := 0.0
	for _, p := range r.Pops {
		s += p.Cash
	}
	for _, f := range r.Firms {
		s += f.Cash
	}
	return s
}

// Population is the number of people.
func (r *Region) Population() float64 {
	s := 0.0
	for _, p := range r.Pops {
		s += p.Size
	}
	return s
}

// Utility is average utility per person.
func (r *Region) Utility() float64 {
	s := 0.0
	for _, p := range r.Pops {
		s += p.Utility() * p.Size
	}
	return s / r.Population()
}

// TierSpend is what the pops spent on each tier this tick, at the given prices.
func (r *Region) TierSpend(prices []float64) [NumTiers]float64 {
	var out [NumTiers]float64
	for _, p := range r.Pops {
		for g, q := range p.Consumed {
			if t := r.cat.TierOf[g]; t >= 0 && q > 0 {
				out[t] += q * prices[g]
			}
		}
	}
	return out
}

// NewRegion makes a region (a tile) of a catalog's goods: a market for
// each, its firms (of the same catalog, in their order: the economy
// decides what a region makes and where), and people (0: a hundred), who
// start with 10 a head of spending a tick, in savings of a twentieth
// (DefaultSpendShare): one group of workers, a few of whom are made
// owners. It works on its own (its markets clear, its firms plan and
// produce) until NewEconomy joins it to others.
func NewRegion(c *Catalog, name string, firms []*Firm, people float64) (*Region, error) {
	if c == nil {
		return nil, fmt.Errorf("region %s: no catalog", name)
	}
	seen := map[string]bool{}
	for i, f := range firms {
		switch {
		case f == nil:
			return nil, fmt.Errorf("region %s: firm %d missing", name, i)
		case f.cat != c:
			return nil, fmt.Errorf("region %s: firm %s is of another catalog", name, f.Name)
		case seen[f.Name]:
			return nil, fmt.Errorf("region %s: two firms named %q", name, f.Name)
		}
		seen[f.Name] = true
	}
	if people == 0 {
		people = 100
	}
	if !(people > 0) || math.IsInf(people, 1) {
		return nil, fmt.Errorf("region %s: people must be positive", name)
	}
	r := newRegion(c, name, firms)
	r.AddPop(NewPop(c, people, 10*people/DefaultSpendShare))
	addOwnerClasses(r)
	return r, nil
}

// Owner classes: each is this share of a tile's people and
// starts with this share of its cash (so owners are much richer per head).
const (
	OwnerPeopleShare = 0.04
	OwnerCashShare   = 0.10
)

// addOwnerClasses turns part of a tile's people into an owner pop.
func addOwnerClasses(r *Region) {
	pop, cash := r.Population(), 0.0
	for _, p := range r.Pops {
		cash += p.Cash
	}
	for _, p := range r.Pops {
		p.Size *= 1 - OwnerPeopleShare
		p.Cash *= 1 - OwnerCashShare
	}
	p := NewPop(r.cat, OwnerPeopleShare*pop, OwnerCashShare*cash)
	p.Class = Owners
	r.AddPop(p)
}

// PayIncome splits an income payment to a pop into what the pop keeps and
// the tax withheld.
func (r *Region) PayIncome(p *Pop, amount float64) {
	if r.IncomeTax == 0 {
		p.Cash += amount
		p.Income += amount
		return
	}
	tax := amount * r.IncomeTax
	p.Cash += amount - tax
	p.Income += amount - tax
	r.Withheld += tax
}

// shipAll sends what each of the tile's routes can ship today.
func (r *Region) shipAll() {
	for _, t := range r.House.today { // the rest are idle: they ship nothing
		t.Ship()
	}
}

// StarvationRate is the share of a group of people who die a tick when
// they have been wholly without their subsistence needs for a while;
// short of that, the share is StarvationRate * Want^2 (Pop.Want, the
// running average of 1 - SubsistenceMet), so a slight shortfall kills few
// and a famine many. At a tick a day, with nothing at all, about half die
// in two months, as in the worst famines; nobody starves in an economy
// whose needs have no subsistence level.
const StarvationRate = 0.01

// starveFloor is the fewest people a famine leaves on a tile.
const starveFloor = 1.0

// wantTicks is about how many ticks of want Pop.Want averages over: people
// get through a bad day or week on what they have put by, not through a
// month (at a tick a day).
const wantTicks = 30.0

// starve applies a tick of deaths from want, whether or not the people
// otherwise grow (Economy.Demography). A famine can take a tile far below
// MinPopulation, the floor migration keeps, but never empties it
// (starveFloor). The dead's savings stay with the living.
func (r *Region) starve() {
	deaths := make([]float64, len(r.Pops))
	total := 0.0
	for i, p := range r.Pops {
		if p.Size <= 0 {
			continue
		}
		for g, q := range p.Consumed {
			p.perPerson[g] = q / p.Size
		}
		p.Want += (1 - r.cat.SubsistenceMet(p.perPerson) - p.Want) / wantTicks
		deaths[i] = p.Size * StarvationRate * p.Want * p.Want
		total += deaths[i]
	}
	if total <= 0 {
		return
	}
	scale := math.Min(1, math.Max(0, r.Population()-starveFloor)/total)
	for i, p := range r.Pops {
		p.Size -= deaths[i] * scale
	}
}

// accumulateGDP adds today's net output and trade to the period's sums.
func (r *Region) accumulateGDP() {
	c, n, public := &r.Real, r.cat.NumGoods, r.cat.publicSlot
	if c.AccNet == nil {
		c.AccNet, c.AccValue, c.AccVolume = make([]float64, n+1), make([]float64, n+1), make([]float64, n+1)
	}
	for _, f := range r.Firms {
		c.AccNet[f.good] += f.LastOutput
		for g, q := range f.Used {
			c.AccNet[g] -= q
		}
	}
	// work for outside employers, at what it costs
	for _, b := range r.Buyers {
		c.AccNet[public] += b.Hired
		c.AccValue[public] += b.Hired * r.Wage
		c.AccVolume[public] += b.Hired
	}
	// the transport the tile's merchants used up moving goods is an input
	// to trade, like a firm's coal, not a product anyone consumes: hauling
	// adds to GDP only through the goods it brings where they are worth more
	for _, t := range r.House.today {
		c.AccNet[r.cat.Transport] -= t.UsedTransport
	}
	for g, m := range r.Markets {
		if v := math.Min(m.Supply, m.Demand); v > 1e-9 {
			c.AccValue[g] += m.Price * v
			c.AccVolume[g] += v
		}
	}
	c.Ticks++
}

// linkGDP closes the period: it links the period's average net output to the
// last period's, starts a new period, and returns the tile's part in the link
// for its group's chain (see LinkGDP).
func (r *Region) linkGDP() gdpLink {
	c := &r.Real
	if c.Ticks == 0 {
		r.accumulateGDP() // a sample before the first tick ends: use today
	}
	net, price := make([]float64, r.cat.NumGoods+1), make([]float64, r.cat.NumGoods+1)
	for g := range net {
		net[g] = c.AccNet[g] / float64(c.Ticks)
		if c.AccVolume[g] > 0 {
			price[g] = c.AccValue[g] / c.AccVolume[g]
		}
	}
	k := gdpLink{now: math.Max(0, value(price, net))}
	if c.PrevNet != nil {
		// only goods that traded in both periods at settled prices link the
		// chain: a new good's first prices are wild (it had drifted while
		// nobody sold any) and fall fast as it comes in, so it joins once
		// its price moves by less than settledMove-fold in a period against
		// the typical good's (so a general inflation or deflation doesn't
		// unsettle every good at once)
		var moves []float64
		for g := range net {
			if a, b := c.PrevPrice[g], price[g]; a > 0 && b > 0 {
				moves = append(moves, b/a)
			}
		}
		typical := median(moves)
		p0, p1 := make([]float64, len(net)), make([]float64, len(net))
		for g := range net {
			if a, b := c.PrevPrice[g], price[g]; a > 0 && b > 0 {
				if m := b / a / typical; m < settledMove && m > 1/settledMove {
					p0[g], p1[g] = a, b
				}
			}
		}
		k.l0, k.l1 = value(p0, c.PrevNet), value(p0, net)
		k.q0, k.q1 = value(p1, c.PrevNet), value(p1, net)
	}
	if r.warm {
		c.Level = chain(c.Level, k)
	} else {
		c.Level = k.now
	}
	c.PrevNet, c.PrevPrice = net, price
	for g := range c.AccNet {
		c.AccNet[g], c.AccValue[g], c.AccVolume[g] = 0, 0, 0
	}
	c.Ticks = 0
	return k
}
