package experiments

import (
	"container/heap"
	"math"

	. "github.com/rasmusbergpalm/mercury/economy"
)

func init() {
	register(Experiment{"gravity", "the gravity model of trade: what each tile buys from every other, against their sizes and the distance between them", runGravity})
}

// runGravity tests the gravity model of trade on the settled map: that
// what one place buys from another rises with both their incomes and
// falls with the distance between them (Tinbergen 1962),
//
//	log trade = a + b₁ log GDP of the maker + b₂ log GDP of the buyer − θ log distance.
//
// Merchants deal only with their neighbours: a good that travels further
// is bought and sold again at every tile on its way. So what each tile buys
// from each other is traced as input-output tables trace it: in a tile's
// market every buyer gets the same mix of the tile's own make and its
// imports, and each import carries the mix of the market it came from.
// Over a settled year, the share of each tile's supply of a good made in
// each other tile follows, and so what each tile uses of what each other
// made, at the price it pays. The distance between two tiles is the
// cheapest path between them in hops (each lane's cost of carriage).
//
// It runs at the usual cost of carriage and at cheaper ones, each on a map
// settled at that cost: how far trade reaches depends on what carriage
// costs.
func runGravity(o *Out) {
	var costs []float64 // 1 down to 1/128, by steps of √2
	for k := 0; k <= 14; k++ {
		costs = append(costs, math.Pow(2, -float64(k)/2))
	}
	sweep := func() []gravityRun {
		runs := make([]gravityRun, len(costs))
		var jobs []func()
		for i, c := range costs {
			jobs = append(jobs, func() { runs[i] = gravityAt(c) })
		}
		parallel(jobs...)
		return runs
	}
	usual := sweep()
	var fresh []gravityRun
	withoutSpoilage(func() { fresh = sweep() })
	// every route, at every fourth cost
	var allCosts []float64
	for k := 0; k <= 14; k += 4 {
		allCosts = append(allCosts, math.Pow(2, -float64(k)/2))
	}
	all := make([]gravityRun, len(allCosts))
	var jobs []func()
	for i, c := range allCosts {
		jobs = append(jobs, func() { all[i] = gravityAllRoutesAt(c) })
	}
	parallel(jobs...)
	o.Write("gravity.json", map[string]any{"usual": usual, "noSpoilage": fresh, "allRoutes": all})
}

// gravityPair is one ordered pair of tiles over a settled year: the value
// of what merchants on the route between them sold at its end (its trade),
// and what the second used of the first's make, traced through the relays.
type gravityPair struct {
	From, To       int
	Route          float64 // what the route's merchants sold at its end, £ a day
	Flow, Transit  float64 // what the buyer used of the maker's make: in proportion, and transit first
	GDPFrom, GDPTo float64
	Distance       float64
	Hops           int
}

// gravityRun is the gravity model at one cost of carriage.
type gravityRun struct {
	Cost     float64
	Pairs    []gravityPair
	Coef     []float64 // a constant, log GDP of maker and buyer, log distance
	R2       float64
	OwnShare float64 // the share of what the tiles use that they made themselves
}

// gravityAt traces a settled year's trade at a cost of carriage.
func gravityAt(cost float64) gravityRun { return gravityOn(settledAt(cost), cost) }

// gravityAllRoutesAt is gravityAt with a merchant route from every tile to
// every other, not only to its neighbours, each as long as the cheapest
// path between them: a cargo goes the whole way at once, as Canton's tea
// came to London, instead of being sold and bought again at every tile on
// the way. The map settles with them.
func gravityAllRoutesAt(cost float64) gravityRun {
	w := worldAt(cost)
	dist, _ := cheapest(w)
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
	for d := 0; d < settle; d++ {
		w.Step()
	}
	return gravityOn(w, cost)
}

// gravityOn traces a settled year's trade on w, settled at a cost of carriage.
func gravityOn(w *World, cost float64) gravityRun {
	n, days := len(w.Regions), 365
	type key struct{ g, j int }
	// what sold in each tile's market over the year, by good: its own
	// firms' make, and what merchants brought from each neighbour; and what
	// merchants bought there to carry on
	local := map[key]float64{}
	brought := map[key][]float64{}
	carried := map[key]float64{}
	sold := map[key]float64{}
	price := map[key]float64{}
	gdp := make([]float64, n)
	offered := make([]float64, len(w.Traders))
	route := make([][]float64, n)
	for i := range route {
		route[i] = make([]float64, n)
	}
	for d := 0; d < days; d++ {
		w.BeginTick()
		w.PlanTrade()
		// what each seller offers: a market sells the same share of every
		// offer (Market.Clear), so these are the weights of what it sells
		inv := map[key]float64{}
		for j, r := range w.Regions {
			for _, f := range r.Firms {
				inv[key{int(f.Output), j}] += math.Max(0, f.Inventory)
			}
		}
		for i, t := range w.Traders {
			offered[i] = t.StockDest
		}
		w.Markets()
		share := func(g GoodID, j int) float64 {
			m := w.Regions[j].Markets[g]
			if m.Supply <= 0 {
				return 0
			}
			return math.Min(1, m.Demand/m.Supply)
		}
		for j, r := range w.Regions {
			for _, f := range r.Firms {
				gdp[j] += f.ValueAdded(r.Markets[f.Output].Price) / float64(days)
			}
			for _, g := range Tradable {
				k := key{int(g), j}
				q := inv[k] * share(g, j) / float64(days)
				local[k] += q
				sold[k] += q
				price[k] += r.Markets[g].Price / float64(days)
			}
		}
		for i, t := range w.Traders {
			k := key{int(t.Good), t.Dest.ID}
			if brought[k] == nil {
				brought[k] = make([]float64, n)
			}
			q := offered[i] * share(t.Good, t.Dest.ID) / float64(days)
			brought[k][t.Origin.ID] += q
			route[t.Origin.ID][t.Dest.ID] += q * t.Dest.Markets[t.Good].Price
			sold[k] += q
			carried[key{int(t.Good), t.Origin.ID}] += t.Bought / float64(days)
		}
		w.Ship()
		w.Produce()
		w.EndTick()
	}
	// flow[o][j]: the value of what tile j uses, made in tile o. A good
	// sold in a market is the same whoever made it, so where what merchants
	// carry on came from is a convention: in proportion, every buyer gets
	// the market's mix; transit first, what merchants carry on is first
	// what the tile brought in, and only the rest its own make, the most a
	// convention can credit to trade from afar.
	flow, transit := make([][]float64, n), make([][]float64, n)
	for i := range flow {
		flow[i], transit[i] = make([]float64, n), make([]float64, n)
	}
	for _, g := range Tradable {
		at := func(m map[key]float64, j int) float64 { return m[key{int(g), j}] }
		// mix[j][o]: the share of what sells in tile j's market made in
		// tile o; out[j][o]: the same of what merchants carry from it,
		// transit first
		mix, out := make([][]float64, n), make([][]float64, n)
		for j := range n {
			mix[j], out[j] = make([]float64, n), make([]float64, n)
			mix[j][j], out[j][j] = 1, 1
		}
		for range 500 { // the mixes settle: each tile's own make anchors its own
			nextMix, nextOut := make([][]float64, n), make([][]float64, n)
			for j := range n {
				nextMix[j], nextOut[j] = make([]float64, n), make([]float64, n)
				s := at(sold, j)
				if s <= 0 {
					continue
				}
				nextMix[j][j] = at(local, j) / s
				in := make([]float64, n) // what came in, by where it was made (transit first)
				total := 0.0
				for k, x := range brought[key{int(g), j}] {
					if x > 0 {
						total += x
						for o := range n {
							nextMix[j][o] += x / s * mix[k][o]
							in[o] += x * out[k][o]
						}
					}
				}
				if c := at(carried, j); c > 0 {
					fromIn := math.Min(c, total) // carried on: what came in first
					for o := range n {
						if total > 0 {
							nextOut[j][o] += fromIn / c * in[o] / total
						}
					}
					nextOut[j][j] += (c - fromIn) / c
				} else {
					nextOut[j][j] = 1
				}
			}
			mix, out = nextMix, nextOut
		}
		for j := range n {
			p := at(price, j)
			use := math.Max(0, at(sold, j)-at(carried, j)) // what stays in tile j
			for o := range n {
				flow[o][j] += use * mix[j][o] * p
			}
			// transit first: what stays is the tile's own make, and what came
			// in beyond what merchants carried on
			in, total := make([]float64, n), 0.0
			for k, x := range brought[key{int(g), j}] {
				if x > 0 {
					total += x
					for o := range n {
						in[o] += x * out[k][o]
					}
				}
			}
			kept := math.Max(0, total-at(carried, j))
			for o := range n {
				if total > 0 {
					transit[o][j] += kept * in[o] / total * p
				}
			}
			transit[j][j] += math.Max(0, use-kept) * p
		}
	}
	dist, hops := cheapest(w)
	var pairs []gravityPair
	for a := range n {
		for b := range n {
			if a != b && (flow[a][b] > 1e-6 || route[a][b] > 1e-6) {
				pairs = append(pairs, gravityPair{a, b, route[a][b], flow[a][b], transit[a][b], gdp[a], gdp[b], dist[a][b], hops[a][b]})
			}
		}
	}
	// the gravity regression: least squares of log flow on a constant, the
	// two logs of GDP and the log of distance
	var X [][]float64
	var y []float64
	for _, p := range pairs {
		X = append(X, []float64{1, math.Log(p.GDPFrom), math.Log(p.GDPTo), math.Log(p.Distance)})
		y = append(y, math.Log(p.Flow))
	}
	b, r2 := ols(X, y)
	own := 0.0
	total := 0.0
	for a := range n {
		for c := range n {
			total += flow[a][c]
			if a == c {
				own += flow[a][c]
			}
		}
	}
	return gravityRun{Cost: cost, Pairs: pairs, Coef: b, R2: r2, OwnShare: own / total}
}

// cheapest is the cheapest path between every two tiles, in the lanes'
// costs of carriage (Link.Hop), and its number of hops.
func cheapest(w *World) ([][]float64, [][]int) {
	n := len(w.Regions)
	nb := make([][]Link, n)
	for _, l := range w.Links {
		nb[l.A], nb[l.B] = append(nb[l.A], l), append(nb[l.B], l)
	}
	dist, hops := make([][]float64, n), make([][]int, n)
	for s := range n {
		d, h := make([]float64, n), make([]int, n)
		for i := range d {
			d[i] = math.Inf(1)
		}
		d[s] = 0
		q := &pq{{s, 0}}
		for q.Len() > 0 {
			it := heap.Pop(q).(item)
			if it.d > d[it.n] {
				continue
			}
			for _, l := range nb[it.n] {
				m := l.B
				if m == it.n {
					m = l.A
				}
				if nd := it.d + l.Hop; nd < d[m] {
					d[m], h[m] = nd, h[it.n]+1
					heap.Push(q, item{m, nd})
				}
			}
		}
		dist[s], hops[s] = d, h
	}
	return dist, hops
}

type item struct {
	n int
	d float64
}
type pq []item

func (q pq) Len() int           { return len(q) }
func (q pq) Less(i, j int) bool { return q[i].d < q[j].d }
func (q pq) Swap(i, j int)      { q[i], q[j] = q[j], q[i] }
func (q *pq) Push(x any)        { *q = append(*q, x.(item)) }
func (q *pq) Pop() any          { old := *q; x := old[len(old)-1]; *q = old[:len(old)-1]; return x }

// ols is the least-squares fit of y on the columns of X, and its R².
func ols(X [][]float64, y []float64) ([]float64, float64) {
	k := len(X[0])
	A := make([][]float64, k)
	for i := range A {
		A[i] = make([]float64, k+1)
	}
	for r, x := range X {
		for i := range k {
			for j := range k {
				A[i][j] += x[i] * x[j]
			}
			A[i][k] += x[i] * y[r]
		}
	}
	for c := range k { // Gauss-Jordan on the normal equations
		p := c
		for r := c + 1; r < k; r++ {
			if math.Abs(A[r][c]) > math.Abs(A[p][c]) {
				p = r
			}
		}
		A[c], A[p] = A[p], A[c]
		for r := range k {
			if r != c {
				f := A[r][c] / A[c][c]
				for j := c; j <= k; j++ {
					A[r][j] -= f * A[c][j]
				}
			}
		}
	}
	b := make([]float64, k)
	for i := range k {
		b[i] = A[i][k] / A[i][i]
	}
	mean, ss, res := 0.0, 0.0, 0.0
	for _, v := range y {
		mean += v / float64(len(y))
	}
	for r, x := range X {
		fit := 0.0
		for i := range k {
			fit += b[i] * x[i]
		}
		ss += (y[r] - mean) * (y[r] - mean)
		res += (y[r] - fit) * (y[r] - fit)
	}
	return b, 1 - res/ss
}
