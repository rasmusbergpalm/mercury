package engine

import "math"

// idleEvery is how many ticks apart an idle route is looked at.
const idleEvery = 10

// idle reports whether a route is doing nothing: not buying (its order at
// the floor and its margin, when it was last planned, well below paying), nothing bought
// waiting to ship, nothing unsold at the other end. Only what a save keeps
// decides it, so a restored world plans the same routes as one that ran on.
func (t *Trader) idle() bool {
	return t.Q <= qMin && t.RelMargin <= -idleMargin && t.StockOrigin == 0 && t.StockDest == 0
}

// idleMargin: a route this close to paying (its margin as a share of the
// price where it sells) is planned every tick, not in turn, so that it
// doesn't miss the ticks it pays.
const idleMargin = 0.05

// Trader is one route of a trading house (origin -> dest) for one good.
//
// It buys the good in the origin market, plus tau = cost * distance * bulk
// units of the origin's transport good per unit shipped. A fraction of
// perishable goods is lost on the way: (1 - spoilage)^distance arrives, next
// tick, and is sold in the destination market. The quantity bought each tick
// adapts to the margin per unit bought
//
//	p_dest * arriving - p_origin - tau * p_transport_origin
type Trader struct {
	// the fields the markets read every tick come first, to share a cache line
	Good        GoodID
	Active      bool    // false: at the floor with no margin, so don't buy at all
	Q           float64 // target purchase per tick
	buy         float64 // today's purchase: Q less the stock unsold at the destination
	Tau         float64
	ship        float64       // share of that stock the house can afford to ship today
	StockOrigin float64       // bought earlier, still waiting for transport
	StockDest   float64       // arrived, for sale in dest
	House       *TradingHouse // the origin's, which funds the route
	// sold in the destination today, and import duties paid there: owed to
	// the house, which belongs to another tile (see settleHouses)
	proceeds, duty float64
	slot           int // its place in its house's routes

	Origin, Dest   *Region
	TransportCost  float64 // multiplier on every hop
	FixedDistance  bool    // its distance is its own, not its link's hop (a sea route between ports, say)
	link           int     // the link it runs along (Economy.Links), or -1 for none
	Distance       float64
	Tariff         float64 // import duty, a share of the price, paid where it sells (into the destination's Duties)
	Closed         bool    // embargoed: it may not trade
	Arriving       float64
	Bought         float64 // bought this tick
	TransportQty   float64 // transport units bought this tick
	UsedTransport  float64 // transport units used up shipping today (for GDP: trade's input)
	Shipped        float64 // last tick's shipment (as loaded)
	Margin         float64
	RelMargin      float64
	DesiredSpend   float64
	stockTransport float64 // transport for stock already bought, part of DesiredSpend
	unit           float64 // cost of buying and shipping one more unit today
	spoilage       float64
}

// A route's target purchase moves at routeSpeed with the margin's signal,
// damped by how fast the margin moves (routeDamping), and never below qMin.
const (
	routeSpeed   = 0.1
	routeDamping = 10.0
	qMin         = 0.02
)

// backlogTicks is how many ticks a trader takes to work off stock unsold at
// its destination, by buying that much less each tick.
const backlogTicks = 5.0

// NewTrader makes a route for a good from origin to dest, regions of an
// economy, of its own distance (a sea route between ports, say: add it
// with Economy.AddTraders).
func NewTrader(good GoodID, origin, dest *Region, distance, transportCost float64) *Trader {
	t := &Trader{
		Good: good, Origin: origin, Dest: dest, TransportCost: transportCost,
		Q:        qMin,
		spoilage: origin.cat.Goods[good].Spoilage, link: -1,
	}
	t.SetDistance(distance)
	return t
}

// SetDistance changes the route's length (e.g. after its link's Hop changes): the
// transport needed per unit and the share of perishables that arrives.
func (t *Trader) SetDistance(d float64) {
	t.Distance = d
	t.Tau = t.TransportCost * d * t.Origin.cat.Goods[t.Good].Bulk
	spoil := t.spoilage
	spoil *= t.Origin.SpoilageMult
	t.Arriving = math.Pow(1-spoil, d)
}

// border returns the import tariff the route pays and whether an embargo
// closes it.
func (t *Trader) Border() (tariff float64, blocked bool) {
	return t.Tariff, t.Closed
}

// Name is "good:origin->dest".
func (t *Trader) Name() string {
	return t.Origin.cat.Goods[t.Good].Name + ":" + t.Origin.Name + "->" + t.Dest.Name
}

func clip(x float64) float64 { return math.Max(-1, math.Min(1, x)) }

// Plan updates the quantity to buy this tick from current prices (its house
// then fits it to the purse).
func (t *Trader) Plan() {
	po, pd := t.Origin.Markets, t.Dest.Markets
	pOrig, pDest, pT := po[t.Good].Price, pd[t.Good].Price, po[t.Origin.cat.Transport].Price
	tariff, blocked := t.Border()
	if m := t.Origin.made; m != nil && !m[t.Good] {
		blocked = true // nobody can make it yet: there's nothing to deal in
	}
	if blocked {
		t.stockTransport, t.unit = t.StockOrigin*t.Tau*pT, 0
		t.Q, t.Active, t.RelMargin, t.Margin, t.DesiredSpend, t.buy = qMin, false, 0, 0, t.stockTransport, 0
		return
	}
	t.Margin = pDest*t.Arriving*(1-tariff) - pOrig - t.Tau*pT
	rel := clip(t.Margin / pDest)
	// grow with the margin, but brake when the margin is shrinking (damps cycles)
	signal := rel + routeDamping*(rel-t.RelMargin)
	t.RelMargin = rel
	if t.Q <= qMin && signal <= 0 {
		t.Q = qMin // at the floor and not growing (most idle routes): spare the exp
	} else {
		t.Q = math.Max(qMin, t.Q*math.Exp(routeSpeed*clip(signal)))
	}
	t.Active = t.Margin > 0 || t.Q > qMin
	q := 0.0
	if t.Active {
		// stock still unsold at the destination (beyond what arrives today) is
		// stock it failed to sell: it buys less, working the backlog off over
		// backlogTicks, so goods stop piling up there instead of the route
		// swinging between gluts and shortages
		backlog := math.Max(0, t.StockDest-t.Shipped*t.Arriving)
		q = math.Max(0, t.Q-backlog/backlogTicks)
	}
	t.buy = q
	t.stockTransport = t.StockOrigin * t.Tau * pT
	t.unit = pOrig + t.Tau*pT
	// it can't buy more than the market offered (a standing bid for a good
	// nobody sells costs nothing and mustn't make the owners fund it)
	t.DesiredSpend = math.Min(q, po[t.Good].Supply)*t.unit + t.stockTransport
}

// bidCost is what today's order costs if it is filled in full.
func (t *Trader) bidCost() float64 {
	return t.buy * t.unit
}

// Bid is how much of good the trader wants to buy in its origin market.
func (t *Trader) Bid(good GoodID) float64 {
	q := t.buy
	switch good {
	case t.Good:
		return q
	case t.Origin.cat.Transport:
		return t.Tau * (q + t.ship*t.StockOrigin)
	}
	return 0
}

// Receive takes delivery of what the trader bought.
func (t *Trader) Receive(good GoodID, qty float64) {
	switch good {
	case t.Good:
		t.Bought += qty
	case t.Origin.cat.Transport:
		t.TransportQty += qty
	}
}

// Ship sends what transport allows. Stock that has already waited a tick
// (unsold at dest, or stuck at origin) spoils; fresh purchases don't, except
// for what is lost in transit.
func (t *Trader) Ship() {
	t.UsedTransport = t.TransportQty
	if t.StockDest == 0 && t.StockOrigin == 0 && t.Bought == 0 && t.TransportQty == 0 {
		t.Shipped = 0 // an idle route (most of them): nothing moves
		return
	}
	t.StockDest *= 1 - t.spoilage
	t.StockOrigin = t.StockOrigin*(1-t.spoilage) + t.Bought
	t.Bought = 0
	n := t.StockOrigin
	if t.Tau != 0 {
		n = math.Min(t.StockOrigin, t.TransportQty/t.Tau)
	}
	t.StockOrigin -= n
	t.StockDest += n * t.Arriving // arrives next tick
	t.Shipped = n
	t.TransportQty = 0 // transport is a service: unused capacity is lost
}
