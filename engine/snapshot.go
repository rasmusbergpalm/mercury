package engine

import "fmt"

// Snapshot is the economy, plain data made to be written as JSON: its
// catalog (goods, composites, needs), every region with its firms (their
// methods and settings), people, outside buyers and markets, every route,
// every link, and everything that carries from one tick to the next, the
// levers and accounts among it. Restore makes the economy from it, which
// goes on exactly as the original would have. A series of them is a
// record of an experiment, tick by tick.
type Snapshot struct {
	Goods                                       []Good
	Composites                                  []Composite `json:",omitempty"`
	Needs                                       []Need
	TransportCost                               float64 // the economy's (NewEconomy)
	Links                                       []Link  // with their hops
	Tick                                        int
	Investment, Migration, Demography, TrackGDP bool
	Starvation                                  bool `json:",omitempty"`
	Regions                                     []RegionState
	Traders                                     []TraderState
	TradePrices                                 [][]float64
}

// RegionState is a region in a Snapshot.
type RegionState struct {
	Name                       string
	Wage, UtilityEMA           float64
	HouseCash, HouseCashBuffer float64
	// levers and accounts
	IncomeTax, PaybackMult, GrowthBonus float64
	SpoilageMult, SpendShare            float64
	Withheld, Duties                    float64
	Buyers                              []BuyerState `json:",omitempty"`
	Markets                             []MarketState
	Pops                                []PopState
	Firms                               []FirmState
	Real                                GDPChain // real GDP's chain
}

// MarketState is a market in a Snapshot (its good is its place in the
// region's markets).
type MarketState struct {
	Price, Supply, Demand, Trend float64
}

// PopState is a pop in a Snapshot.
type PopState struct {
	Class      Class
	Size, Cash float64
	Jobs       []Job
	Consumed   []float64
	Want       float64 `json:",omitempty"`
}

// FirmState is a firm in a Snapshot.
type FirmState struct {
	Name    string
	Output  string
	Methods []MethodState
	Sector  Sector
	Payback float64 `json:",omitempty"`
	Fixed   bool    `json:",omitempty"`
	Deposit float64 `json:",omitempty"`

	Cash, Inventory, Labor, LastOutput, ProfitEMA float64
	Levels, MaxLevels, LossTicks, Age             int
	Expansion                                     *Expansion
	Wear, Urge, Planned, Mult                     float64
	Monopoly                                      bool    `json:",omitempty"`
	Elasticity, Share                             float64 `json:",omitempty"`
	Enabled                                       bool
	// what a unit of its deposit earned it
	DepositRent float64 `json:",omitempty"`
}

// MethodState is a firm's method in a Snapshot.
type MethodState struct {
	Name         string
	Factors      []Factor
	TFP, BaseTFP float64
	Capital      []Stock
	Enabled      bool
	Levels       int `json:",omitempty"`
}

// TraderState is a route in a Snapshot: its good, the regions it joins
// (by index), the link it runs along (-1: none, a distance of its own),
// and its state.
type TraderState struct {
	Good                 GoodID
	Origin, Dest, Link   int
	TransportCost        float64
	FixedDistance        bool `json:",omitempty"`
	Q, RelMargin, Margin float64
	Distance             float64
	// zero on idle routes, most of them on a big map: left out
	StockOrigin, StockDest, Shipped, Tariff float64 `json:",omitempty"`
	Closed                                  bool    `json:",omitempty"`
}

// BuyerState is an outside buyer in a Snapshot.
type BuyerState struct {
	Bid, Got    []float64
	Hire, Hired float64 `json:",omitempty"`
	Account     float64
}

// Restore makes the economy a snapshot holds: its catalog, its regions,
// with their firms, people and outside buyers, its links and its routes,
// in the snapshot's state.
func Restore(s *Snapshot) (*Economy, error) {
	bad := func(what string) error { return fmt.Errorf("a bad snapshot: %s", what) }
	if len(s.Regions) == 0 {
		return nil, bad("no regions")
	}
	c, err := NewCatalog(s.Goods, s.Composites, s.Needs)
	if err != nil {
		return nil, err
	}
	regions := make([]*Region, len(s.Regions))
	for i, rs := range s.Regions {
		var firms []*Firm
		for _, fs := range rs.Firms {
			spec := FirmSpec{Name: fs.Name, Output: fs.Output, Sector: fs.Sector, Payback: fs.Payback, Fixed: fs.Fixed, Deposit: fs.Deposit}
			for _, ms := range fs.Methods {
				spec.Methods = append(spec.Methods, MethodSpec{Name: ms.Name, TFP: ms.BaseTFP, Factors: ms.Factors, Capital: ms.Capital})
			}
			f, err := NewFirm(c, spec)
			if err != nil {
				return nil, err
			}
			for k, ms := range fs.Methods { // as it was (a fixed firm's, none)
				f.Methods[k].Capital = nil
				for _, st := range ms.Capital {
					g, ok := c.Good(st.Name)
					if !ok {
						return nil, bad("capital of firm " + fs.Name)
					}
					f.Methods[k].Capital = append(f.Methods[k].Capital, Stock{st.Name, g, st.Qty})
				}
			}
			firms = append(firms, f)
		}
		r := newRegion(c, rs.Name, firms)
		for _, ps := range rs.Pops {
			p := NewPop(c, 0, 0)
			p.Class = ps.Class
			r.AddPop(p)
		}
		for range rs.Buyers {
			r.NewBuyer()
		}
		r.ID, r.joined = i, true
		regions[i] = r
	}
	links := append([]Link(nil), s.Links...)
	for _, l := range links {
		if l.A < 0 || l.B < 0 || l.A >= len(regions) || l.B >= len(regions) {
			return nil, bad("a link")
		}
	}
	var traders []*Trader
	for _, ts := range s.Traders {
		if ts.Origin < 0 || ts.Dest < 0 || ts.Origin >= len(regions) || ts.Dest >= len(regions) || ts.Link >= len(links) ||
			int(ts.Good) < 0 || int(ts.Good) >= c.NumGoods {
			return nil, bad("a route")
		}
		t := NewTrader(ts.Good, regions[ts.Origin], regions[ts.Dest], ts.Distance, ts.TransportCost)
		t.FixedDistance, t.link = ts.FixedDistance, ts.Link
		traders = append(traders, t)
	}
	w := assemble(c, regions, traders, links)
	w.TransportCost = s.TransportCost
	if err := w.SetState(s); err != nil {
		return nil, err
	}
	return w, nil
}
