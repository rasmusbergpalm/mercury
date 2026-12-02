package engine

import "fmt"

// Economy is what an economy is made of before any world: its goods, the
// composites firms may use (substitutable inputs), and the needs every pop
// has. A composite's and a need's goods are indices into Goods. Every
// economy has goods named "transport" (what merchants buy to carry goods)
// and "construction" (what owners build and maintain with). The engine
// holds none of its own: examples/europe1820 and examples/starlanes each
// read one from their data files.
type Economy struct {
	Goods      []Good
	Composites []Composite
	Needs      []Need
}

// SetEconomy makes e the economy in use, for the whole program: call it
// before building any world (one built under another no longer fits the
// goods).
func SetEconomy(e Economy) error {
	index := map[string]GoodID{}
	for i, g := range e.Goods {
		if g.Name == "" {
			return fmt.Errorf("economy: good %d has no name", i)
		}
		if _, dup := index[g.Name]; dup {
			return fmt.Errorf("economy: two goods named %q", g.Name)
		}
		index[g.Name] = GoodID(i)
	}
	for _, name := range []string{"transport", "construction"} {
		if _, ok := index[name]; !ok {
			return fmt.Errorf("economy: no good named %q", name)
		}
	}
	valid := func(gs []GoodID) bool {
		for _, g := range gs {
			if g < 0 || int(g) >= len(e.Goods) {
				return false
			}
		}
		return true
	}
	for _, c := range e.Composites {
		if !valid(c.Goods) || len(c.Goods) == 0 {
			return fmt.Errorf("economy: composite %s: its goods must be some of the economy's", c.Name)
		}
	}
	if len(e.Needs) > maxNeeds {
		return fmt.Errorf("economy: %d needs, at most %d", len(e.Needs), maxNeeds)
	}
	for _, n := range e.Needs {
		if !valid(n.Goods) || len(n.Goods) == 0 {
			return fmt.Errorf("economy: need %s: its goods must be some of the economy's", n.Name)
		}
		if len(n.Goods) > maxNeedGoods {
			return fmt.Errorf("economy: need %s has %d goods, at most %d", n.Name, len(n.Goods), maxNeedGoods)
		}
		if n.Tier < 0 || n.Tier >= NumTiers {
			return fmt.Errorf("economy: need %s: no tier %d", n.Name, n.Tier)
		}
	}
	Goods = append([]Good(nil), e.Goods...)
	NumGoods = len(Goods)
	goodIndex = index
	Transport, Construction = G("transport"), G("construction")
	Tradable = makeTradable()
	Composites = append([]Composite(nil), e.Composites...)
	Needs = append([]Need(nil), e.Needs...)
	ConsumerGoods, TierOf = makeConsumerGoods(), makeTierOf()
	publicSlot = NumGoods
	return nil
}
