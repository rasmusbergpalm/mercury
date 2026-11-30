package engine

import (
	"math"
	"sort"
)

// TradingHouse is a tile's merchants: one purse that funds every route
// leaving the tile, by land and by sea. When money is short it goes to the
// routes with the best margins first. Its profits go to the tile's owners.
type TradingHouse struct {
	Region *Region
	Routes []*Trader
	// busy are the routes it plans every tick (see idle), in route order;
	// today those it plans today
	busy, today  []*Trader
	busyKnown    bool
	Cash         float64
	CashBuffer   float64 // kept on hand beyond today's needs
	DesiredSpend float64 // what today's plans would cost
	Spent        float64 // what it actually paid today: goods, transport, duties
}

// Plan plans every route at current prices, then fits the orders to the
// purse. If it can't pay for all of them, stock already bought is shipped
// first (as much as the purse allows), then routes are funded in order of
// their margin, each up to what its market offered last tick: every order
// the house places is paid for.
//
// Idle routes (see idle), most of them on a big map, are planned in turn,
// a tenth of them a tick, rather than every tick: a route that turns
// profitable starts buying within idleEvery ticks. They place no orders and
// ship nothing in between, so the markets and shipping skip them too.
func (h *TradingHouse) Plan(tick int) {
	h.plan(tick)
	h.Region.listBidders(h.today)
}

// planToday lists the routes to plan today, in route order: those that
// aren't idle, and the idle ones whose turn it is.
func (h *TradingHouse) planToday(tick int) {
	if !h.busyKnown {
		h.busy = h.busy[:0]
		for _, t := range h.Routes {
			if !t.idle() {
				h.busy = append(h.busy, t)
			}
		}
		h.busyKnown = true
	}
	// a route not planned yesterday was idle and has stayed so: the busy
	// ones today are among yesterday's
	today := h.today[:0]
	b := 0
	for i := tick % idleEvery; ; i += idleEvery {
		next := len(h.Routes)
		if i < len(h.Routes) {
			next = i
		}
		for ; b < len(h.busy) && h.busy[b].slot < next; b++ {
			if t := h.busy[b]; !t.idle() {
				today = append(today, t)
			}
		}
		if b < len(h.busy) && h.busy[b].slot == next {
			b++ // its turn anyway
		}
		if next == len(h.Routes) {
			break
		}
		today = append(today, h.Routes[next])
	}
	h.today = today
	h.busy = append(h.busy[:0], today...) // tomorrow's candidates
}

func (h *TradingHouse) plan(tick int) {
	h.planToday(tick)
	desired, full, stockTransport := 0.0, 0.0, 0.0
	h.Spent = 0
	for _, t := range h.today {
		t.Plan()
		t.ship = 1
		desired += t.DesiredSpend
		full += t.bidCost() + t.stockTransport
		stockTransport += t.stockTransport
	}
	h.DesiredSpend = desired
	budget := math.Max(0, 0.9*h.Cash)
	if full <= budget {
		return
	}
	if stockTransport > budget {
		for _, t := range h.today { // (only today's can have stock)
			t.ship = budget / stockTransport
		}
		budget = 0
	} else {
		budget -= stockTransport
	}
	order := make([]int, len(h.today))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool { return h.today[order[a]].RelMargin > h.today[order[b]].RelMargin })
	for _, i := range order {
		t := h.today[i]
		if !t.Active || t.unit <= 0 {
			continue
		}
		t.Q = math.Min(t.Q, t.Origin.Markets[t.Good].Supply)
		if cost := t.Q * t.unit; cost <= budget {
			budget -= cost
		} else {
			t.Q, budget = budget/t.unit, 0
		}
		t.buy = math.Min(t.buy, t.Q) // it bids what fits the purse
	}
}

// Today lists the house's routes that trade today (the rest are idle).
func (h *TradingHouse) Today() []*Trader { return h.today }
