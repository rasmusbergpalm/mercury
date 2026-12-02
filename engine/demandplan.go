package engine

import "math"

// Pop needs: tiers of need groups; goods within a group substitute.
//
// Utility per person:  U = sum_k w_k * log(1 + Q_k / r_k)
//
//	Q_k  CES composite of the goods in need group k
//	r_k  the 'requirement' that scales the group
//	w_k  weight
//
// A group may have a subsistence level s_k, a quantity below which a person
// can't live well however much else they have (food, water): then U is
// multiplied by min(1, Q_k / s_k), so that someone with no food gets
// nothing from their furniture. This is the idea of Stone-Geary
// preferences, where utility collapses below subsistence. It changes what
// a living is worth, not what people buy: they already meet their basic
// needs first (see Demand). Groups without one (s_k = 0) leave U alone.
//
// The marginal utility of a group at zero is w_k / r_k, so a pop only starts
// spending on a group once its budget is big enough. Basic needs have small
// requirements (high value at first, quickly satisfied), luxuries large ones
// (only worth buying once the basics are covered, but never satiated). As
// income grows, spending shares tend to the ratio of the weights.

// maxNeeds bounds len(Needs), so Demand can keep its scratch on the stack.
const maxNeeds = 16

// demandPlan is the part of Demand that depends only on prices, worked out
// once for every pop facing them: each group's unit price and floor, the
// order the groups enter in, and how a group's quantity splits into goods.
type demandPlan struct {
	needs       []Need
	unit, floor [maxNeeds]float64
	order       [maxNeeds]int
	split       [maxNeeds][maxNeedGoods]float64 // goods per unit of the group
}

// maxNeedGoods bounds the goods in one need group.
const maxNeedGoods = 4

func (d *demandPlan) prepare(needs []Need, prices []float64) {
	d.needs = needs
	n := len(needs)
	unit, floor, order := d.unit[:n], d.floor[:n], d.order[:n]
	for k, nd := range needs {
		unit[k] = PriceIndex(prices, nd.Goods, nd.Sigma)
		floor[k] = nd.Requirement * unit[k]
		order[k] = k
		for i, g := range nd.Goods { // as Split does it
			if len(nd.Goods) == 1 {
				d.split[k][i] = 1
			} else {
				d.split[k][i] = math.Pow(prices[g]/unit[k], -nd.Sigma)
			}
		}
	}
	// a stable insertion sort (a handful of groups): by value at zero, best first
	for i := 1; i < n; i++ {
		for j := i; j > 0; j-- {
			a, b := order[j], order[j-1]
			if !(needs[a].Weight/floor[a] > needs[b].Weight/floor[b]) {
				break
			}
			order[j], order[j-1] = b, a
		}
	}
}

// demand writes one person's purchases with the given budget into out.
func (d *demandPlan) demand(budget float64, out []float64) {
	for i := range out {
		out[i] = 0
	}
	budget = math.Max(budget, 0)
	needs := d.needs
	n := len(needs)
	unit, floor, order := d.unit[:n], d.floor[:n], d.order[:n]
	var m int
	var invLambda float64
	for m = 1; m <= n; m++ {
		sf, sw := 0.0, 0.0
		for _, k := range order[:m] {
			sf += floor[k]
			sw += needs[k].Weight
		}
		invLambda = (budget + sf) / sw
		if m == n || needs[order[m]].Weight*invLambda <= floor[order[m]] {
			break
		}
	}
	for _, k := range order[:m] {
		nd := needs[k]
		spend := math.Max(0, nd.Weight*invLambda-floor[k])
		q := spend / unit[k]
		for i, g := range nd.Goods {
			out[g] = q * d.split[k][i]
		}
	}
}
