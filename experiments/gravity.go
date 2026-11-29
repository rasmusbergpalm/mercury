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
	runs := make([]gravityRun, len(costs))
	var jobs []func()
	for i, c := range costs {
		jobs = append(jobs, func() { runs[i] = gravityAt(c) })
	}
	parallel(jobs...)
	o.Write("gravity.json", runs)
}

// gravityPair is what one tile used of another's make in a settled year.
type gravityPair struct {
	From, To             int
	Flow, GDPFrom, GDPTo float64
	Distance             float64
	Hops                 int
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
func gravityAt(cost float64) gravityRun {
	w := settledAt(cost)
	n, days := len(w.Regions), 365
	type key struct{ g, j int }
	made := map[key]float64{}     // a tile's own make of a good
	arrive := map[key][]float64{} // by good and destination: what arrives from each tile
	leave := map[key]float64{}    // what leaves a tile for its neighbours
	price := map[key]float64{}
	gdp := make([]float64, n)
	for d := 0; d < days; d++ {
		w.Step()
		for j, r := range w.Regions {
			for _, f := range r.Firms {
				gdp[j] += f.ValueAdded(r.Markets[f.Output].Price) / float64(days)
				made[key{int(f.Output), j}] += f.LastOutput / float64(days)
			}
			for _, g := range Tradable {
				price[key{int(g), j}] += r.Markets[g].Price / float64(days)
			}
		}
		for _, t := range w.Traders {
			k := key{int(t.Good), t.Dest.ID}
			if arrive[k] == nil {
				arrive[k] = make([]float64, n)
			}
			arrive[k][t.Origin.ID] += t.Shipped * t.Arriving / float64(days)
			leave[key{int(t.Good), t.Origin.ID}] += t.Shipped / float64(days)
		}
	}
	// flow[o][j]: the value of what tile j uses, made in tile o
	flow := make([][]float64, n)
	for i := range flow {
		flow[i] = make([]float64, n)
	}
	for _, g := range Tradable {
		// mix[j][o]: the share of tile j's supply made in tile o
		mix := make([][]float64, n)
		supply := make([]float64, n)
		for j := range mix {
			mix[j] = make([]float64, n)
			mix[j][j] = 1
			supply[j] = made[key{int(g), j}]
			for _, x := range arrive[key{int(g), j}] {
				supply[j] += x
			}
		}
		for range 500 { // the mixes settle: each tile's own make anchors its own
			next := make([][]float64, n)
			for j := range next {
				next[j] = make([]float64, n)
				if supply[j] <= 0 {
					continue
				}
				next[j][j] = made[key{int(g), j}] / supply[j]
				for k, x := range arrive[key{int(g), j}] {
					if x > 0 {
						for o := range n {
							next[j][o] += x / supply[j] * mix[k][o]
						}
					}
				}
			}
			mix = next
		}
		for j := range n {
			use := math.Max(0, supply[j]-leave[key{int(g), j}]) // what stays in tile j
			for o := range n {
				flow[o][j] += use * mix[j][o] * price[key{int(g), j}]
			}
		}
	}
	dist, hops := cheapest(w)
	var pairs []gravityPair
	for a := range n {
		for b := range n {
			if a != b && flow[a][b] > 1e-6 {
				pairs = append(pairs, gravityPair{a, b, flow[a][b], gdp[a], gdp[b], dist[a][b], hops[a][b]})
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
