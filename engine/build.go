package engine

import (
	"fmt"
	"math"
	"sort"
)

// NewRegion makes a region (a tile) named name, with its firms (in their
// order: the economy decides what a region makes and where) and people (0:
// a hundred), who start with 10 a head of spending a tick, in savings of a
// twentieth (DefaultSpendShare): one group of workers, a few of whom are
// made owners. NewWorld gives it its ID.
func NewRegion(name string, firms []*Firm, people float64) (*Region, error) {
	seen := map[string]bool{}
	for i, f := range firms {
		switch {
		case f == nil:
			return nil, fmt.Errorf("region %s: firm %d missing", name, i)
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
	r := newRegion(0, name, firms, 1, people, 10*people/DefaultSpendShare)
	addOwnerClasses(r)
	return r, nil
}

// NewWorld joins regions by links into a world. Each region gets its ID
// (its index), each link its Hop (its Length), and every link a route for
// every tradable good each way, at transportCost times the hop; +Inf means
// autarky (no trade). Merchants trade, and people move, only along the
// links; longer trade happens by re-export along a chain of regions.
func NewWorld(transportCost float64, regions []*Region, links []Link) (*World, error) {
	if math.IsNaN(transportCost) || transportCost < 0 {
		return nil, fmt.Errorf("transport cost must be a non-negative number")
	}
	if len(regions) == 0 {
		return nil, fmt.Errorf("the world has no regions")
	}
	given := map[*Region]bool{}
	for i, r := range regions {
		if r == nil || given[r] {
			return nil, fmt.Errorf("region %d: missing, or given twice", i)
		}
		given[r] = true
		r.ID = i
	}
	// each region's links, in order of the region at their other end
	incident := make([][]int, len(regions))
	seen := map[[2]int]bool{}
	links = append([]Link(nil), links...)
	for k, l := range links {
		if l.A < 0 || l.B < 0 || l.A >= len(regions) || l.B >= len(regions) || l.A == l.B {
			return nil, fmt.Errorf("link %d-%d: not two of the %d regions", l.A, l.B, len(regions))
		}
		if !(l.Length > 0) || math.IsInf(l.Length, 1) {
			return nil, fmt.Errorf("link %d-%d: length must be positive", l.A, l.B)
		}
		key := [2]int{min(l.A, l.B), max(l.A, l.B)}
		if seen[key] {
			return nil, fmt.Errorf("link %d-%d given twice", l.A, l.B)
		}
		seen[key] = true
		incident[l.A], incident[l.B] = append(incident[l.A], k), append(incident[l.B], k)
		links[k].Hop = l.Length
	}
	other := func(l Link, a int) int {
		if l.A == a {
			return l.B
		}
		return l.A
	}
	var traders []*Trader
	for a := range regions {
		ks := incident[a]
		sort.SliceStable(ks, func(i, j int) bool { return other(links[ks[i]], a) < other(links[ks[j]], a) })
		if math.IsInf(transportCost, 1) {
			continue
		}
		for _, k := range ks {
			b := regions[other(links[k], a)]
			for _, good := range Tradable {
				t := NewTrader(good, regions[a], b, 0, transportCost)
				t.link = k
				traders = append(traders, t)
			}
		}
	}
	w := join(regions, traders, links)
	w.TransportCost = transportCost
	w.RefreshHops()
	for _, r := range w.Regions {
		r.UpdateAgglomeration()
	}
	return w, nil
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
	p := NewPop(OwnerPeopleShare*pop, OwnerCashShare*cash)
	p.Class = Owners
	r.addPop(p)
}
