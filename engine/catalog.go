package engine

import (
	"fmt"
	"math"
)

// Catalog is what an economy trades and wants, before any region: its
// goods, the composites firms may use (substitutable inputs: fuel is wood
// or coal), and the needs every pop has, with what follows from them. A
// composite's and a need's goods are indices into Goods. Every catalog has
// goods named "transport" (what merchants buy to carry goods) and
// "construction" (what owners build and maintain with). The engine holds
// none of its own: examples/europe1820 and examples/starlanes each read
// one from their data files.
type Catalog struct {
	Goods      []Good
	Composites []Composite
	Needs      []Need

	NumGoods int // len(Goods)
	// Transport is the transport service good, which merchants buy to
	// carry goods; Construction is building work, which owners buy to
	// build and maintain their works, and outside buyers for whatever they
	// build.
	Transport, Construction GoodID
	// Tradable lists the goods merchants ship: every good but the services.
	Tradable []GoodID
	// ConsumerGoods lists the goods pops consume, in Needs order.
	ConsumerGoods []GoodID
	// TierOf maps a good to the tier of the need it satisfies, or -1 if
	// pops don't consume it.
	TierOf []Tier

	index map[string]GoodID
	// publicSlot is the extra entry after the goods in a GDPChain's
	// vectors: the work of outside employers (Buyer.Hire), which nobody
	// buys, counted at cost (their staff's wages).
	publicSlot int
}

// NewCatalog makes a catalog of goods, composites and needs.
func NewCatalog(goods []Good, composites []Composite, needs []Need) (*Catalog, error) {
	c := &Catalog{Goods: append([]Good(nil), goods...), Composites: append([]Composite(nil), composites...),
		Needs: append([]Need(nil), needs...), NumGoods: len(goods), index: map[string]GoodID{}}
	for i, g := range c.Goods {
		if g.Name == "" {
			return nil, fmt.Errorf("catalog: good %d has no name", i)
		}
		if _, dup := c.index[g.Name]; dup {
			return nil, fmt.Errorf("catalog: two goods named %q", g.Name)
		}
		c.index[g.Name] = GoodID(i)
	}
	for _, name := range []string{"transport", "construction"} {
		if _, ok := c.index[name]; !ok {
			return nil, fmt.Errorf("catalog: no good named %q", name)
		}
	}
	valid := func(gs []GoodID) bool {
		for _, g := range gs {
			if g < 0 || int(g) >= len(c.Goods) {
				return false
			}
		}
		return len(gs) > 0
	}
	names := map[string]bool{}
	for _, cp := range c.Composites {
		if !valid(cp.Goods) {
			return nil, fmt.Errorf("catalog: composite %s: its goods must be some of the catalog's", cp.Name)
		}
		if _, isGood := c.index[cp.Name]; isGood || names[cp.Name] {
			return nil, fmt.Errorf("catalog: composite %s: its name is taken", cp.Name)
		}
		names[cp.Name] = true
	}
	if len(c.Needs) > maxNeeds {
		return nil, fmt.Errorf("catalog: %d needs, at most %d", len(c.Needs), maxNeeds)
	}
	for _, n := range c.Needs {
		if !valid(n.Goods) {
			return nil, fmt.Errorf("catalog: need %s: its goods must be some of the catalog's", n.Name)
		}
		if len(n.Goods) > maxNeedGoods {
			return nil, fmt.Errorf("catalog: need %s has %d goods, at most %d", n.Name, len(n.Goods), maxNeedGoods)
		}
		if n.Tier < 0 || n.Tier >= NumTiers {
			return nil, fmt.Errorf("catalog: need %s: no tier %d", n.Name, n.Tier)
		}
	}
	c.Transport, c.Construction = c.index["transport"], c.index["construction"]
	for i, g := range c.Goods {
		if !g.Service {
			c.Tradable = append(c.Tradable, GoodID(i))
		}
	}
	c.TierOf = make([]Tier, c.NumGoods)
	for i := range c.TierOf {
		c.TierOf[i] = -1
	}
	for _, n := range c.Needs {
		c.ConsumerGoods = append(c.ConsumerGoods, n.Goods...)
		for _, g := range n.Goods {
			c.TierOf[g] = n.Tier
		}
	}
	c.publicSlot = c.NumGoods
	return c, nil
}

// G looks a good up by name and panics if there is none (Good says
// whether there is).
func (c *Catalog) G(name string) GoodID {
	id, ok := c.index[name]
	if !ok {
		panic(fmt.Sprintf("unknown good %q", name))
	}
	return id
}

// Good looks a good up by name.
func (c *Catalog) Good(name string) (GoodID, bool) {
	id, ok := c.index[name]
	return id, ok
}

// IsService reports whether a good is a local service that can't be shipped.
func (c *Catalog) IsService(g GoodID) bool { return c.Goods[g].Service }

// Composite looks a composite up by name: its index in Composites, or -1.
func (c *Catalog) Composite(name string) int {
	for i, cp := range c.Composites {
		if cp.Name == name {
			return i
		}
	}
	return -1
}

// NewBuilding is an expansion that takes qty of construction alone.
func (c *Catalog) NewBuilding(qty float64, external bool) *Expansion {
	return newExpansion([]Stock{{"construction", c.Construction, qty}}, external, 0)
}

// GoodID indexes Goods.
type GoodID int

// Good is a tradable good (or a service) and its physical traits.
type Good struct {
	Name string
	// Bulk is transport units needed per unit shipped per unit of distance.
	Bulk float64
	// Spoilage is the fraction of unsold stock lost per tick, and per unit of
	// distance in transit.
	Spoilage float64
	// Service marks a good made and used where it is (transport, building
	// work): it is never shipped.
	Service bool
	// Wear is the share of it, held as a firm's capital, worn out per tick:
	// buildings slowly, machines and vehicles faster. The owners make it
	// good with the same good, or lose capital.
	Wear float64
	// PriceSpeed is how fast its price moves against excess demand in a
	// tick (0: priceSpeed). Rents are let for a quarter or a year and move
	// slowly: even today about a third of flats' rents are unchanged from
	// one year to the next (Genesove 2003). A rent that moved by the day
	// with each firm's and family's wants would hunt about its level.
	PriceSpeed float64
}

// Composite is a set of substitutable production inputs, e.g. fuel = wood or coal.
type Composite struct {
	Name  string
	Goods []GoodID
	Sigma float64 // elasticity of substitution (≠ 1)
}

// Tier of a need.
type Tier int

const (
	Basic Tier = iota
	Intermediate
	Luxury
	NumTiers
)

var tierNames = [...]string{"basic", "intermediate", "luxury"}

func (t Tier) String() string { return tierNames[t] }

// Need is a need group.
type Need struct {
	Name        string
	Tier        Tier
	Goods       []GoodID
	Sigma       float64 // elasticity of substitution between the goods (≠ 1)
	Weight      float64
	Requirement float64
	Subsistence float64 // per person per tick; below it every need is worth less (0: none)
}

// Demand writes into out (indexed by good; other entries zeroed) the
// utility-maximising purchases of one person with the given budget.
//
// Spending E_k on group k buys Q_k = E_k / P_k. The FOC
//
//	w_k / (r_k P_k + E_k) = lambda
//
// gives E_k = max(0, w_k/lambda - r_k P_k): water-filling. Groups enter in
// order of w_k / (r_k P_k); solve for lambda over the active set.
func (c *Catalog) Demand(prices []float64, budget float64, out []float64) {
	var d demandPlan
	d.prepare(c.Needs, prices)
	d.demand(budget, out)
}

// Utility of one person consuming consumed (indexed by good).
func (c *Catalog) Utility(consumed []float64) float64 {
	u := 0.0
	for _, nd := range c.Needs {
		u += nd.Weight * math.Log1p(Aggregate(consumed, nd.Goods, nd.Sigma)/nd.Requirement)
	}
	return u * c.SubsistenceMet(consumed)
}

// SubsistenceMet is how far one person consuming consumed meets the needs
// that have a subsistence level: the product over them of min(1, Q / s),
// 1 when every one is met (or none has a level), 0 when one is wholly
// unmet.
func (c *Catalog) SubsistenceMet(consumed []float64) float64 {
	met := 1.0
	for _, nd := range c.Needs {
		if nd.Subsistence <= 0 {
			continue
		}
		if q := Aggregate(consumed, nd.Goods, nd.Sigma); q < nd.Subsistence {
			met *= q / nd.Subsistence
		}
	}
	return met
}

// hasSubsistence: some need has a subsistence level, so people can starve.
func (c *Catalog) hasSubsistence() bool {
	for _, nd := range c.Needs {
		if nd.Subsistence > 0 {
			return true
		}
	}
	return false
}
