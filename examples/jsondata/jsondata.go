// Package jsondata is the data files of the example economies
// (examples/europe1820, examples/starlanes): their goods and needs
// (goods.json, needs.json: ReadEconomy, for engine.SetEconomy) and their
// recipe books (recipes.json: ReadRecipes, which makes firms). Each file
// starts with an "about" saying what its fields mean. The engine knows
// none of it: an economy may describe itself any other way.
package jsondata

import (
	"encoding/json"
	"fmt"
	"io/fs"

	"github.com/rasmusbergpalm/mercury/engine"
)

// ReadEconomy reads an economy's goods, composites and needs from
// goods.json and needs.json.
func ReadEconomy(fsys fs.FS) (engine.Economy, error) {
	var gf struct {
		Goods []struct {
			Name                             string
			Bulk, Spoilage, Wear, PriceSpeed float64
			Service                          bool
		}
		Composites []struct {
			Name  string
			Goods []string
			Sigma float64
		}
	}
	var nf struct {
		Needs []struct {
			Name                       string
			Tier                       string
			Goods                      []string
			Sigma, Weight, Requirement float64
			Subsistence                float64
		}
	}
	if err := readJSON(fsys, "goods.json", &gf); err != nil {
		return engine.Economy{}, err
	}
	if err := readJSON(fsys, "needs.json", &nf); err != nil {
		return engine.Economy{}, err
	}
	var e engine.Economy
	index := map[string]engine.GoodID{}
	for i, g := range gf.Goods {
		e.Goods = append(e.Goods, engine.Good{Name: g.Name, Bulk: g.Bulk, Spoilage: g.Spoilage, Service: g.Service, Wear: g.Wear, PriceSpeed: g.PriceSpeed})
		index[g.Name] = engine.GoodID(i)
	}
	goods := func(file, of string, names []string) ([]engine.GoodID, error) {
		var out []engine.GoodID
		for _, n := range names {
			g, ok := index[n]
			if !ok {
				return nil, fmt.Errorf("%s: %s: unknown good %q", file, of, n)
			}
			out = append(out, g)
		}
		return out, nil
	}
	for _, c := range gf.Composites {
		gs, err := goods("goods.json", c.Name, c.Goods)
		if err != nil {
			return engine.Economy{}, err
		}
		e.Composites = append(e.Composites, engine.Composite{Name: c.Name, Goods: gs, Sigma: c.Sigma})
	}
	for _, n := range nf.Needs {
		tier := engine.Tier(-1)
		for t := engine.Tier(0); t < engine.NumTiers; t++ {
			if t.String() == n.Tier {
				tier = t
			}
		}
		if tier < 0 {
			return engine.Economy{}, fmt.Errorf("needs.json: %s: unknown tier %q", n.Name, n.Tier)
		}
		gs, err := goods("needs.json", n.Name, n.Goods)
		if err != nil {
			return engine.Economy{}, err
		}
		e.Needs = append(e.Needs, engine.Need{Name: n.Name, Tier: tier, Goods: gs, Sigma: n.Sigma, Weight: n.Weight,
			Requirement: n.Requirement, Subsistence: n.Subsistence})
	}
	return e, nil
}

// Load makes the economy of a set of data files the one in use
// (engine.SetEconomy) and reads its recipe book.
func Load(fsys fs.FS) (*Book, error) {
	e, err := ReadEconomy(fsys)
	if err != nil {
		return nil, err
	}
	if err := engine.SetEconomy(e); err != nil {
		return nil, err
	}
	return ReadRecipes(fsys, "recipes.json")
}

func readJSON(fsys fs.FS, name string, v any) error {
	b, err := fs.ReadFile(fsys, name)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(b, v); err != nil {
		return fmt.Errorf("%s: %v", name, err)
	}
	return nil
}
