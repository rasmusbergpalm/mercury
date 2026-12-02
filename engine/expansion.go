package engine

import "math"

// Expansion is a level under construction for a firm, run by its method
// Method: a new one, or, with Refit, one of method From's refitted. Need is
// what it takes, Got what has been delivered of each.
type Expansion struct {
	Need     []Stock
	Got      []float64
	External bool // paid for from outside (else by the firm's owners)
	Levels   int  `json:",omitempty"` // the levels it builds (0: one)
	Opened   int  `json:",omitempty"` // of those, the levels already finished and working
	Method   int  `json:",omitempty"`
	Refit    bool `json:",omitempty"`
	From     int  `json:",omitempty"`
}

// refitShare is the share of a level's building work a refit takes: the
// building stays, the new machines are put in.
const refitShare = 0.4

// NewLevel is an expansion that builds a level of the firm's method-th
// method: all it is made of.
func NewLevel(f *Firm, method int, external bool) *Expansion {
	return NewLevels(f, method, 1, external)
}

// NewLevels is an expansion that builds n levels of the firm's method-th
// method at once.
func NewLevels(f *Firm, method, n int, external bool) *Expansion {
	need := make([]Stock, len(f.Methods[method].Capital))
	for i, s := range f.Methods[method].Capital {
		need[i] = Stock{s.Name, s.Good, s.Qty * float64(n)}
	}
	e := newExpansion(need, external, method)
	if n > 1 {
		e.Levels = n
	}
	return e
}

// NewRefit is an expansion that refits one of the firm's levels from its
// method from to its method to: the machines the new method has more of
// than the old, and refitShare of its building work.
func NewRefit(f *Firm, from, to int, external bool) *Expansion {
	old, new := f.Methods[from].Capital, f.Methods[to].Capital
	construction := f.cat.Construction
	var need []Stock
	for _, s := range new {
		q := s.Qty
		if s.Good == construction {
			q *= refitShare
		} else {
			for _, o := range old {
				if o.Good == s.Good {
					q -= o.Qty
				}
			}
		}
		if q > 0 {
			need = append(need, Stock{s.Name, s.Good, q})
		}
	}
	if len(need) == 0 {
		need = []Stock{{"construction", construction, refitShare * LevelCost}}
	}
	e := newExpansion(need, external, to)
	e.Refit, e.From = true, from
	return e
}

func newExpansion(need []Stock, external bool, method int) *Expansion {
	return &Expansion{Need: append([]Stock(nil), need...), Got: make([]float64, len(need)), External: external, Method: method}
}

// Copy is a copy of the expansion that shares nothing with it.
func (e *Expansion) Copy() *Expansion {
	c := *e
	c.Need, c.Got = append([]Stock(nil), e.Need...), append([]float64(nil), e.Got...)
	return &c
}

// Left is how much of good g the expansion still needs.
func (e *Expansion) Left(g GoodID) float64 {
	for i, s := range e.Need {
		if s.Good == g {
			return math.Max(0, s.Qty-e.Got[i])
		}
	}
	return 0
}

// Deliver puts qty of good g into the expansion.
func (e *Expansion) Deliver(g GoodID, qty float64) {
	for i, s := range e.Need {
		if s.Good == g {
			e.Got[i] += qty
			return
		}
	}
}

// Done reports whether everything the expansion needs has been delivered.
func (e *Expansion) Done() bool {
	for i, s := range e.Need {
		if e.Got[i] < s.Qty-1e-9 {
			return false
		}
	}
	return true
}

// ready is the share of the expansion that could stand: the least share
// delivered of any good it needs.
func (e *Expansion) ready() float64 {
	r := 1.0
	for i, s := range e.Need {
		if s.Qty > 0 {
			r = math.Min(r, e.Got[i]/s.Qty)
		}
	}
	return r
}

// Progress is the share of what it needs delivered, each good alike.
func (e *Expansion) Progress() float64 {
	p := 0.0
	for i, s := range e.Need {
		p += math.Min(1, e.Got[i]/s.Qty) / float64(len(e.Need))
	}
	return p
}

// Value is what is still to be delivered, at prices.
func (e *Expansion) Value(prices []float64) float64 {
	v := 0.0
	for i, s := range e.Need {
		v += math.Max(0, s.Qty-e.Got[i]) * prices[s.Good]
	}
	return v
}
