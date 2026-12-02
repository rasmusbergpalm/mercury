package engine

import "fmt"

// Snapshot is the economy, plain data made to be written as JSON: every
// region with its firms (their methods and settings), people, outside
// buyers and markets, every route, every link, and everything that carries
// from one tick to the next, the levers and accounts among it. Restore
// makes the world from it, which goes on exactly as the original would
// have. A series of them is a record of an experiment, tick by tick.
type Snapshot struct {
	TransportCost                               float64 // the world's (NewWorld)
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
	Output  GoodID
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

// Snapshot captures the economy.
func (w *World) Snapshot() *Snapshot {
	s := &Snapshot{TransportCost: w.TransportCost, Links: append([]Link(nil), w.Links...), Tick: w.Tick,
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

// Restore makes the world a snapshot holds: its regions, with their firms,
// people and outside buyers, its links and its routes, in the snapshot's
// state.
func Restore(s *Snapshot) (*World, error) {
	bad := func(what string) error { return fmt.Errorf("a bad snapshot: %s", what) }
	if len(s.Regions) == 0 {
		return nil, bad("no regions")
	}
	regions := make([]*Region, len(s.Regions))
	for i, rs := range s.Regions {
		var firms []*Firm
		for _, fs := range rs.Firms {
			if len(fs.Methods) == 0 || int(fs.Output) < 0 || int(fs.Output) >= NumGoods {
				return nil, bad("firm " + fs.Name + " in " + rs.Name)
			}
			m0 := fs.Methods[0]
			f := NewFirm(fs.Name, fs.Output, m0.BaseTFP, append([]Factor(nil), m0.Factors...), 0)
			for _, ms := range fs.Methods[1:] {
				f.Methods = append(f.Methods, NewMethod(ms.Name, ms.BaseTFP, append([]Factor(nil), ms.Factors...)))
			}
			for k, ms := range fs.Methods {
				f.Methods[k].Capital = append([]Stock(nil), ms.Capital...)
			}
			f.Sector, f.Payback, f.Fixed, f.Deposit = fs.Sector, fs.Payback, fs.Fixed, fs.Deposit
			firms = append(firms, f)
		}
		r := newRegion(i, rs.Name, firms, 0, 0, 0)
		for _, ps := range rs.Pops {
			p := NewPop(0, 0)
			p.Class = ps.Class
			r.addPop(p)
		}
		for range rs.Buyers {
			r.Buyers = append(r.Buyers, NewBuyer())
		}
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
			int(ts.Good) < 0 || int(ts.Good) >= NumGoods {
			return nil, bad("a route")
		}
		t := NewTrader(ts.Good, regions[ts.Origin], regions[ts.Dest], ts.Distance, ts.TransportCost)
		t.FixedDistance, t.link = ts.FixedDistance, ts.Link
		traders = append(traders, t)
	}
	w := join(regions, traders, links)
	w.TransportCost = s.TransportCost
	if err := w.SetState(s); err != nil {
		return nil, err
	}
	return w, nil
}

// SetState gives a world made as the snapshot's was (the same regions,
// firms, methods, outside buyers and routes, in the same order: rebuilt by
// whoever made it, as a game rebuilds its own) the snapshot's state.
func (w *World) SetState(s *Snapshot) error {
	bad := func(what string) error {
		return fmt.Errorf("snapshot doesn't fit the world: %s", what)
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
			if len(bs.Bid) != NumGoods || len(bs.Got) != NumGoods {
				return bad("buyer in " + r.Name)
			}
			copy(b.Bid, bs.Bid)
			copy(b.Got, bs.Got)
			b.Account, b.Hire, b.Hired = bs.Account, bs.Hire, bs.Hired
		}
		r.Real = rs.Real.Clone()
		if !r.Real.Valid() {
			return bad("real GDP in " + r.Name)
		}
		for g, m := range rs.Markets {
			r.Markets[g].Price, r.Markets[g].Supply, r.Markets[g].Demand, r.Markets[g].Trend = m.Price, m.Supply, m.Demand, m.Trend
		}
		for j, ps := range rs.Pops {
			p := r.Pops[j]
			if len(ps.Consumed) != NumGoods || ps.Class != p.Class {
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
		if len(s.TradePrices[i]) != NumGoods {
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
