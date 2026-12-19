package engine

import "math"

// FactorKind says what a production factor is.
type FactorKind int

// Factor is one input of a Cobb-Douglas production function. A good or a
// composite is named (Name); the economy a firm is in finds it in its
// catalog (Good, Composite).
type Factor struct {
	Kind      FactorKind
	Name      string `json:",omitempty"` // the good's or the composite's
	Good      GoodID `json:"-"`          // for GoodFactor, index into the catalog's goods
	Composite int    `json:"-"`          // for CompositeFactor, index into its composites
	Exp       float64
}

// Labor, Input, Comp and Deposit build factors: labour, a good, a
// composite, and the firm's deposit.
func Labor(exp float64) Factor { return Factor{Kind: LaborFactor, Exp: exp} }

func Input(good string, exp float64) Factor { return Factor{Kind: GoodFactor, Name: good, Exp: exp} }

func Comp(name string, exp float64) Factor {
	return Factor{Kind: CompositeFactor, Name: name, Exp: exp}
}

func Deposit(exp float64) Factor { return Factor{Kind: DepositFactor, Exp: exp} }

// Method is one way a firm makes its good: a Cobb-Douglas recipe
// q = TFP * L^(1-s) * prod f_i^a_i over the L levels the firm runs it on,
// with sum a_i = s < 1. Every firm has its first method; inventions add others
// (NewMethod), more productive and needing machinery or fuel the first
// doesn't. The firm runs each of its levels on one method, and its owners
// refit a level from one method to another when the difference pays.
type Method struct {
	Name    string
	Enabled bool // the firm may run it (a method not yet invented is off)
	// short: an input it needs is out of play (nobody can make it yet, as
	// engines before any engine works is switched on): it can't run, and owners don't build it
	short   bool
	Factors []Factor
	// TFP is productivity per level, a lever (an outside improvement to the
	// method raises it); BaseTFP is the recipe's.
	TFP, BaseTFP float64

	// Capital is what one of its levels is made of: the building
	// (construction) and the machines in it (engines, tools, vehicles).
	// Owners buy it to build a level and make good its wear (Good.Wear).
	Capital []Stock
	// levels it runs; the firm's first method runs the levels the others
	// don't (see MethodLevels)
	Levels int
	Output float64 // what it made today

	planLabor, labor float64   // today's plan, and what it got
	deposit          float64   // its share of the firm's deposit today
	planQty          []float64 // per good
	powLevels        int
	levelsPow        float64 // L^(1-s), cached
}

// checkInputs marks the method short when some input of it, or a good its
// levels are made of, is out of play.
func (m *Method) checkInputs(c *Catalog, made []bool) {
	m.short = false
	if made == nil {
		return
	}
	for _, s := range m.Capital {
		m.short = m.short || !made[s.Good]
	}
	for _, fc := range m.Factors {
		switch fc.Kind {
		case GoodFactor:
			m.short = m.short || !made[fc.Good]
		case CompositeFactor:
			any := false
			for _, g := range c.Composites[fc.Composite].Goods {
				any = any || made[g]
			}
			m.short = m.short || !any
		}
	}
}

// Runs reports whether the method can run: switched on, its inputs in play.
func (m *Method) Runs() bool { return m.Enabled && !m.short }

// SetExp sets the exponent of the method's j-th factor: an invention that
// changes how much each factor counts (machines that do the work of hands
// lower labour's), the rest of the output going to its levels.
func (m *Method) SetExp(j int, exp float64) {
	m.Factors[j].Exp = exp
	m.powLevels = 0
}

// exponentSum is s, the variable factors' share.
func (m *Method) exponentSum() float64 {
	s := 0.0
	for _, fc := range m.Factors {
		s += fc.Exp
	}
	return s
}

// Stock is a quantity of a good, named (Name) where it is declared (a
// method's capital), and found in the catalog (Good).
type Stock struct {
	Name string `json:",omitempty"`
	Good GoodID
	Qty  float64
}

// LevelCost is the construction a level takes where its recipe names no
// capital: priced so that a tile's capital is worth about three to four
// years of its output, as Europe's was in the 19th century.
const LevelCost = 1200.0

// LevelValue is what a level of the method is made of, at prices.
func (m *Method) LevelValue(prices []float64) float64 {
	v := 0.0
	for _, s := range m.Capital {
		v += s.Qty * prices[s.Good]
	}
	return v
}

// MethodSpec describes a way of making a firm's good.
type MethodSpec struct {
	Name    string // (the first method's: the firm's name if empty)
	TFP     float64
	Factors []Factor // goods and composites by name
	// Capital is what a level of it is made of, goods by name (none given:
	// LevelCost of construction; a fixed firm's levels are made of
	// nothing).
	Capital   []Stock `json:",omitempty"`
	StartsOff bool    `json:",omitempty"` // switched off until invented (Method.Enabled)
}

// holds reports whether the method works a deposit.
func (m *Method) holds() bool {
	for _, fc := range m.Factors {
		if fc.Kind == DepositFactor {
			return true
		}
	}
	return false
}

// factorAmount is how much of a factor a method has, of its labor, goods
// and its share of the deposit.
func factorAmount(c *Catalog, fc Factor, m *Method, labor float64, inputs []float64) float64 {
	switch fc.Kind {
	case LaborFactor:
		return labor
	case DepositFactor:
		return m.deposit
	case CompositeFactor:
		cp := c.Composites[fc.Composite]
		return Aggregate(inputs, cp.Goods, cp.Sigma)
	default:
		return math.Max(inputs[fc.Good], 0)
	}
}
