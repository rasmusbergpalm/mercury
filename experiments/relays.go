package experiments

import (
	"container/heap"
	"math"

	. "github.com/rasmusbergpalm/mercury/engine"
)

func init() {
	register(Experiment{"relays", "merchants trading only with their neighbours against a route between every two tiles", runRelays})
}

// runRelays settles the map twice at each of several costs of transport:
// once as it is, its merchants trading only with their neighbours, so a
// good bound further is sold and bought again at every tile on the way;
// and once with a route between every two tiles, as long as the cheapest
// path between them, so a cargo goes the whole way at once. Over a
// settled year it records what people live on, the price gaps between
// tiles, the work of transport, each good's price in each tile, and the
// trade: what merchants bring into each tile beyond what they carry on.
func runRelays(o *Out) {
	type result struct {
		Cost            float64
		Every           bool
		Routes          int
		Living, GDPHead float64
		PriceGap        float64 // the spread of each good's price across tiles (sd of its log), weighted by what is made of it
		Transport       float64 // transport's share of jobs
		// what merchants brought into each tile beyond what they sent on
		// from it, good by good, at its price, £ a day: each good counted
		// once, where its journey ends, however many tiles it passed
		Delivered         float64
		Largest, Smallest float64     // people in the largest and smallest tiles
		Prices            [][]float64 // each tile's price of each tradable good, averaged over the year
	}
	costs := []float64{1, 0.5, 0.25, 0.125, 0.0625}
	res := make([]result, 2*len(costs))
	var jobs []func()
	for i, c := range costs {
		for k, every := range []bool{false, true} {
			jobs = append(jobs, func() {
				w := worldAt(c)
				if every {
					everyRoute(w, c)
				}
				for d := 0; d < settle; d++ {
					w.Step()
				}
				r := result{Cost: c, Every: every, Routes: len(w.Traders)}
				n, days := len(w.Regions), 365.0
				offered := make([]float64, len(w.Traders))
				people := make([]float64, n)
				brought, sent := make([][]float64, n), make([][]float64, n)
				index := map[GoodID]int{}
				for k, g := range Tradable {
					index[g] = k
				}
				for j := range n {
					brought[j], sent[j] = make([]float64, len(Tradable)), make([]float64, len(Tradable))
				}
				r.Prices = make([][]float64, n)
				for j := range r.Prices {
					r.Prices[j] = make([]float64, len(Tradable))
				}
				var util, gdp, transporters, workers, pop float64
				for range int(days) {
					w.BeginTick()
					w.PlanTrade()
					for i, t := range w.Traders {
						offered[i] = t.StockDest
					}
					w.Markets()
					for i, t := range w.Traders { // a market sells the same share of every offer
						m := t.Dest.Markets[t.Good]
						if m.Supply > 0 {
							brought[t.Dest.ID][index[t.Good]] += offered[i] * math.Min(1, m.Demand/m.Supply) / days
						}
					}
					for _, t := range w.Traders {
						sent[t.Origin.ID][index[t.Good]] += t.Bought / days
					}
					w.Ship()
					w.Produce()
					for j, x := range w.Regions {
						for k, g := range Tradable {
							r.Prices[j][k] += x.Markets[g].Price / days
						}
						p := x.Population()
						people[j] += p / days
						pop += p / days
						util += x.Utility() * p / days
						for _, f := range x.Firms {
							gdp += f.ValueAdded(x.Markets[f.Good()].Price) / days
							workers += f.Labor / days
							if f.Good() == Transport {
								transporters += f.Labor / days
							}
						}
					}
					w.EndTick()
				}
				r.Living, r.GDPHead, r.Transport = util/pop, gdp/pop, transporters/workers
				for j := range n {
					for k := range Tradable {
						r.Delivered += math.Max(0, brought[j][k]-sent[j][k]) * r.Prices[j][k]
					}
				}
				r.Largest, r.Smallest = people[0], people[0]
				for _, p := range people {
					r.Largest, r.Smallest = math.Max(r.Largest, p), math.Min(r.Smallest, p)
				}
				spread, made := 0.0, 0.0
				for _, g := range Tradable {
					var logs []float64
					value := 0.0
					for _, x := range w.Regions {
						logs = append(logs, math.Log(x.Markets[g].Price))
						for _, f := range x.Firms {
							if f.Good() == g {
								value += f.LastOutput * x.Markets[g].Price
							}
						}
					}
					m, v := 0.0, 0.0
					for _, l := range logs {
						m += l / float64(n)
					}
					for _, l := range logs {
						v += (l - m) * (l - m) / float64(n)
					}
					spread += math.Sqrt(v) * value
					made += value
				}
				r.PriceGap = spread / made
				res[2*i+k] = r
			})
		}
	}
	parallel(jobs...)
	o.Write("relays.json", res)
}

// everyRoute opens a route for every good from every tile to every other
// it has none to yet, as long as the cheapest path between them.
func everyRoute(w *Economy, cost float64) {
	dist := cheapestPaths(w)
	near := map[[2]int]bool{}
	for _, l := range w.Links {
		near[[2]int{l.A, l.B}], near[[2]int{l.B, l.A}] = true, true
	}
	var added []*Trader
	for a, ra := range w.Regions {
		for b, rb := range w.Regions {
			if a == b || near[[2]int{a, b}] {
				continue
			}
			for _, g := range Tradable {
				t := NewTrader(g, ra, rb, dist[a][b], cost)
				t.FixedDistance = true
				added = append(added, t)
			}
		}
	}
	w.AddTraders(added)
}

// cheapestPaths is the cheapest path between every two tiles, in the
// lanes' costs of transport (Link.Hop).
func cheapestPaths(w *Economy) [][]float64 {
	n := len(w.Regions)
	nb := make([][]Link, n)
	for _, l := range w.Links {
		nb[l.A], nb[l.B] = append(nb[l.A], l), append(nb[l.B], l)
	}
	dist := make([][]float64, n)
	for s := range n {
		d := make([]float64, n)
		for i := range d {
			d[i] = math.Inf(1)
		}
		d[s] = 0
		q := &pathQueue{{s, 0}}
		for q.Len() > 0 {
			it := heap.Pop(q).(pathStep)
			if it.d > d[it.n] {
				continue
			}
			for _, l := range nb[it.n] {
				m := l.B
				if m == it.n {
					m = l.A
				}
				if nd := it.d + l.Hop; nd < d[m] {
					d[m] = nd
					heap.Push(q, pathStep{m, nd})
				}
			}
		}
		dist[s] = d
	}
	return dist
}

type pathStep struct {
	n int
	d float64
}

type pathQueue []pathStep

func (q pathQueue) Len() int           { return len(q) }
func (q pathQueue) Less(i, j int) bool { return q[i].d < q[j].d }
func (q pathQueue) Swap(i, j int)      { q[i], q[j] = q[j], q[i] }
func (q *pathQueue) Push(x any)        { *q = append(*q, x.(pathStep)) }
func (q *pathQueue) Pop() any {
	old := *q
	x := old[len(old)-1]
	*q = old[:len(old)-1]
	return x
}
