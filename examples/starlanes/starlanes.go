// Package starlanes is an economy far from Mercury's 1820 example, to show
// the engine's range: twelve star systems joined by a sparse web of lanes,
// in which every ship between systems burns aether, a fuel found in only
// one of them. Nothing in the engine changes; the goods, needs, recipes
// and kinds of system are this directory's data files, and the map is a
// graph of systems and lanes.
//
// Freight, the transport merchants buy, is made from labour and aether. A
// system with no aether can still receive goods but can't send any, so the
// systems' trade, and with it their living standards, hang on the aether
// trade out of Cinder, the one system with aether wells.
//
// The economy counts ticks. Its people and owners are calibrated for a
// tick of a day (they spend a twentieth of their savings a tick, and take
// 90 ticks to build), so here a tick is a standard day, from 2300.
//
//	go run ./examples/starlanes/run
package starlanes

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"

	"github.com/rasmusbergpalm/mercury/engine"
	"github.com/rasmusbergpalm/mercury/examples/jsondata"
)

//go:embed data/*.json
var files embed.FS

// Data is the economy's data files (package jsondata): its goods, needs and
// recipe book, and its kinds of system (terrains.json).
var Data = func() fs.FS {
	sub, err := fs.Sub(files, "data")
	if err != nil {
		panic(err)
	}
	return sub
}()

// The calendar: a tick is a day, from 2300.
const (
	TicksPerYear = 365
	StartYear    = 2300
)

// PeopleUnit is how many people one of the economy's people stands for.
// The engine's unit of people is arbitrary (one supplies a unit of labour),
// and the economy on top says what it is, as it says what a tick is: here,
// a billion, so that the empire holds hundreds of billions.
const PeopleUnit = 1e9

// System is a star system: its name, its kind (terrains.json: the
// producers its main world suits) and its people at the start.
type System struct {
	Name, Kind string
	People     float64
}

// Systems are the star systems, and Lanes the lanes between them (a lane's
// length scales the aether it takes to cross). Cinder, a barren world, has
// the only aether wells.
var (
	Systems = []System{
		{"Cinder", "barren", 54},
		{"Halcyon", "garden", 54},
		{"Tamsin", "ocean", 54},
		{"Vey", "forge", 54},
		{"Corran", "ice", 54},
		{"Pellam", "garden", 54},
		{"Drace", "forge", 54},
		{"Mirrow", "ocean", 54},
		{"Saltreach", "ice", 54},
		{"Umber", "garden", 54},
		{"Quillon", "forge", 54},
		{"Isk", "ocean", 54},
	}
	Lanes = []engine.Link{
		{A: 0, B: 1, Length: 1.5}, {A: 0, B: 3, Length: 2},
		{A: 1, B: 2, Length: 1}, {A: 1, B: 5, Length: 2},
		{A: 2, B: 4, Length: 1.5}, {A: 3, B: 6, Length: 1},
		{A: 5, B: 6, Length: 1.5}, {A: 5, B: 7, Length: 1},
		{A: 4, B: 8, Length: 2}, {A: 7, B: 9, Length: 1.5},
		{A: 8, B: 9, Length: 1}, {A: 9, B: 10, Length: 2},
		{A: 6, B: 10, Length: 2.5}, {A: 10, B: 11, Length: 1.5},
	}
	// Layout is where each system is drawn, in a unit square (x right, y down).
	Layout = [][2]float64{
		{0.10, 0.48}, {0.28, 0.24}, {0.47, 0.08}, {0.27, 0.74}, {0.68, 0.10}, {0.47, 0.44},
		{0.47, 0.78}, {0.66, 0.40}, {0.89, 0.20}, {0.85, 0.47}, {0.72, 0.80}, {0.93, 0.88},
	}
)

// Source is Cinder, the system with the aether wells.
const Source = 0

// Catalog is the economy's goods, composites and needs (goods.json,
// needs.json), and Recipes its recipe book (recipes.json), which names
// them.
var (
	Catalog = must(jsondata.ReadCatalog(Data))
	Recipes = must(jsondata.ReadRecipes(Data, "recipes.json", Catalog))
)

// must is a value read from the data files built into the package, which
// read.
func must[T any](v T, err error) T {
	if err != nil {
		panic(fmt.Sprintf("starlanes: %v", err))
	}
	return v
}

// Build makes the economy: the systems and lanes, at the normal cost of
// transport, with owners investing and people free to move.
func Build() (*engine.Economy, error) {
	regions := make([]*engine.Region, len(Systems))
	for i, s := range Systems {
		firms, err := systemFirms(s.Kind)
		if err != nil {
			return nil, err
		}
		if regions[i], err = engine.NewRegion(Catalog, s.Name, firms, s.People); err != nil {
			return nil, err
		}
	}
	w, err := engine.NewEconomy(regions, Lanes, 1)
	if err != nil {
		return nil, err
	}
	w.Investment, w.Migration = true, true
	return w, nil
}

// Riot sets the productivity of Cinder's aether wells to mult of what it
// was (riots: 0.15 is 85% less; 1 when they end).
func Riot(w *engine.Economy, mult float64) {
	for _, f := range w.Regions[Source].Firms {
		if f.Output == "aether" {
			f.Mult = mult
		}
	}
}

// Hops counts the lanes between each system and Cinder.
func Hops() []int {
	hops := make([]int, len(Systems))
	for i := range hops {
		hops[i] = -1
	}
	hops[Source] = 0
	for queue := []int{Source}; len(queue) > 0; queue = queue[1:] {
		a := queue[0]
		for _, l := range Lanes {
			for _, e := range [][2]int{{l.A, l.B}, {l.B, l.A}} {
				if e[0] == a && hops[e[1]] < 0 {
					hops[e[1]] = hops[a] + 1
					queue = append(queue, e[1])
				}
			}
		}
	}
	return hops
}

// systemFirms are a system's firms: the producers its kind's main world
// suits (terrains.json), as productive as it suits them, and every
// processing firm.
func systemFirms(kind string) ([]*engine.Firm, error) {
	sites, err := kindSites(kind)
	if err != nil {
		return nil, err
	}
	var firms []*engine.Firm
	for _, s := range sites {
		spec, err := Recipes.Spec(s.firm, s.mult)
		if err != nil {
			return nil, err
		}
		f, err := engine.NewFirm(Catalog, spec)
		if err != nil {
			return nil, err
		}
		firms = append(firms, f)
	}
	for _, rc := range Recipes.Processing {
		spec, err := Recipes.Spec(rc.Firm, 1)
		if err != nil {
			return nil, err
		}
		f, err := engine.NewFirm(Catalog, spec)
		if err != nil {
			return nil, err
		}
		firms = append(firms, f)
	}
	return firms, nil
}

// site is a producer a kind of system suits, and how well.
type site struct {
	firm string
	mult float64
}

// kindSites are the sites of a kind of system (terrains.json).
func kindSites(kind string) ([]site, error) {
	b, err := fs.ReadFile(Data, "terrains.json")
	if err != nil {
		return nil, err
	}
	var f struct {
		Terrains []struct {
			Name  string
			Sites [][2]any // [producer, multiplier]
		}
	}
	if err := json.Unmarshal(b, &f); err != nil {
		return nil, fmt.Errorf("terrains.json: %v", err)
	}
	for _, t := range f.Terrains {
		if t.Name != kind {
			continue
		}
		var out []site
		for _, x := range t.Sites {
			firm, _ := x[0].(string)
			mult, ok := x[1].(float64)
			if firm == "" || !ok {
				return nil, fmt.Errorf("terrains.json: %s: a site is a producer and its multiplier", t.Name)
			}
			out = append(out, site{firm, mult})
		}
		return out, nil
	}
	return nil, fmt.Errorf("no kind of system %q", kind)
}
