package jsondata

import (
	"encoding/json"
	"fmt"
	"io/fs"

	"github.com/rasmusbergpalm/mercury/engine"
)

// Recipe is a firm template: its output, its productivity and its
// Cobb-Douglas factors.
type Recipe struct {
	Firm    string
	Output  string
	TFP     float64
	Factors []engine.Factor
	// StartsOff: the firm or method starts switched off (Firm.Enabled,
	// Method.Enabled), an invention not yet made, until whoever runs the
	// economy switches it on.
	StartsOff bool
	Sector    engine.Sector
	// Capital is what a level of it is made of: its buildings
	// (construction) and the machines in them. None given: LevelCost of
	// construction.
	Capital []engine.Stock
	// Payback multiplies the ticks of profit its owners accept a new level
	// to repay (0: as any other).
	Payback float64
	// Fixed: its levels are all it will ever have, and they don't wear:
	// the tile's land, which no one builds.
	Fixed bool
	// Levels it starts with (0: one).
	Levels int
}

// Method is a later way of making what a firm makes, usually starting
// switched off until it is invented (StartsOff): more productive, it needs
// machinery and fuel the old one doesn't, so it spreads as owners find it
// worth building (and the old one comes back where the machinery is dear).
// The firm's methods share its land and its deposit.
type Method struct {
	Base string // the firm whose method it is
	Recipe
}

// Book is a set of recipes: the land-bound producers (Raw, in the primary
// sector), the processing firms, every firm's later methods, and the
// deposit a mine, well or fishery works.
type Book struct {
	Raw, Processing []Recipe
	Methods         []Method
	Deposit         float64
}

// ReadRecipes reads a recipe book (recipes.json; its "about" says what its
// fields mean). Read it after the economy is in use (engine.SetEconomy):
// its recipes name its goods.
func ReadRecipes(fsys fs.FS, name string) (b *Book, err error) {
	defer func() {
		if r := recover(); r != nil {
			b, err = nil, fmt.Errorf("%s: %v", name, r)
		}
	}()
	data, err := fs.ReadFile(fsys, name)
	if err != nil {
		return nil, err
	}
	var f struct {
		Raw, Processing, Methods []recipeData
		Deposit                  float64
	}
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("%s: %v", name, err)
	}
	b = &Book{Deposit: f.Deposit}
	for _, d := range f.Raw {
		rc := d.recipe()
		rc.Sector = engine.Primary
		b.Raw = append(b.Raw, rc)
	}
	for _, d := range f.Processing {
		b.Processing = append(b.Processing, d.recipe())
	}
	for _, d := range f.Methods {
		b.Methods = append(b.Methods, Method{d.Base, d.recipe()})
	}
	return b, nil
}

// Recipe is the raw or processing recipe of a firm, or nil.
func (b *Book) Recipe(firm string) *Recipe {
	for _, rs := range [][]Recipe{b.Raw, b.Processing} {
		for i := range rs {
			if rs[i].Firm == firm {
				return &rs[i]
			}
		}
	}
	return nil
}

// Firm makes a firm from its recipe, with its later methods, mult times as
// productive as the recipes say (a site's: a farm on rich plains).
func (b *Book) Firm(name string, mult float64) (*engine.Firm, error) {
	rc := b.Recipe(name)
	if rc == nil {
		return nil, fmt.Errorf("no recipe for %q", name)
	}
	f := engine.NewFirm(rc.Firm, engine.G(rc.Output), rc.TFP*mult, rc.Factors, 50)
	if len(rc.Capital) > 0 {
		f.Methods[0].Capital = rc.Capital
	}
	f.Sector, f.Payback = rc.Sector, rc.Payback
	if rc.Levels > 0 { // built up from the start: a town's houses
		f.Levels = rc.Levels
	}
	for _, fc := range rc.Factors {
		if fc.Kind == engine.DepositFactor {
			f.Deposit = b.Deposit
		}
	}
	if rc.Fixed { // the tile's land: nothing to build, nothing to wear
		f.Fixed, f.Sector, f.MaxLevels, f.Methods[0].Capital = true, engine.Primary, f.Levels, nil
	}
	if rc.Sector == engine.Service {
		f.Sector = engine.Service
	}
	f.Enabled = !rc.StartsOff
	for _, mr := range b.Methods {
		if mr.Base != rc.Firm {
			continue
		}
		m := engine.NewMethod(mr.Firm, mr.TFP*mult, mr.Factors)
		if len(mr.Capital) > 0 {
			m.Capital = mr.Capital
		}
		m.Enabled = !mr.StartsOff
		f.Methods = append(f.Methods, m)
	}
	return f, nil
}

// recipeData is a recipe as the file gives it: its factors and capital are
// pairs of a name and a number.
type recipeData struct {
	Firm, Output string
	TFP          float64
	Factors      [][2]any
	Sector       string
	Enabled      *bool
	Base         string
	Capital      [][2]any
	Payback      float64
	Fixed        bool
	Levels       int
}

func (d recipeData) recipe() Recipe {
	r := Recipe{Firm: d.Firm, Output: d.Output, TFP: d.TFP, Payback: d.Payback, Fixed: d.Fixed, Levels: d.Levels, StartsOff: d.Enabled != nil && !*d.Enabled}
	if d.Sector == "service" {
		r.Sector = engine.Service
	}
	isComposite := func(name string) bool {
		for _, c := range engine.Composites {
			if c.Name == name {
				return true
			}
		}
		return false
	}
	engine.G(d.Output) // (panics on an unknown good)
	for _, f := range d.Factors {
		name, _ := f[0].(string)
		exp, ok := f[1].(float64)
		if !ok {
			panic(fmt.Sprintf("%s: a factor's exponent must be a number", d.Firm))
		}
		switch {
		case name == "labor":
			r.Factors = append(r.Factors, engine.Labor(exp))
		case name == "deposit": // the firm's own, fixed, not bought
			r.Factors = append(r.Factors, engine.Factor{Kind: engine.DepositFactor, Exp: exp})
		case isComposite(name):
			r.Factors = append(r.Factors, engine.Comp(name, exp))
		default:
			r.Factors = append(r.Factors, engine.Input(name, exp))
		}
	}
	for _, c := range d.Capital {
		name, _ := c[0].(string)
		qty, ok := c[1].(float64)
		if !ok {
			panic(fmt.Sprintf("%s: a capital good's quantity must be a number", d.Firm))
		}
		r.Capital = append(r.Capital, engine.Stock{Good: engine.G(name), Qty: qty})
	}
	return r
}
