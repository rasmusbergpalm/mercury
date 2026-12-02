// Package europe1820 is an economy for the engine: Europe around 1820, its
// goods, composites and needs (Catalog), its recipe book (Recipes) and its
// maps, read from its data files: hex grids of terrains (plains, forest,
// hills, mountains, tropics, steppe, desert, tundra, and the coast;
// terrains.json), each the sites of the land-bound producers it suits,
// which NewHexMap makes into an economy's regions and links
// (HexMap.Economy), with a small example and the names of its tiles. A
// tile has the producers its sites suit and every processing firm. A tick
// is a day, from 1820. The strategy game in game/ is played on it.
package europe1820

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
// recipe book, and its terrains.
var Data = func() fs.FS {
	sub, err := fs.Sub(files, "data")
	if err != nil {
		panic(err)
	}
	return sub
}()

// The calendar: a tick is a day, from 1820.
const (
	TicksPerYear = 365
	StartYear    = 1820
)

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
		panic(fmt.Sprintf("europe1820: %v", err))
	}
	return v
}

// Site is a land-bound producer a tile may have: the firm, and how well
// the terrain suits it (a multiplier on its productivity: a farm on rich
// plains, a mine on a thin seam).
type Site struct {
	Firm    string
	Mult    float64
	Terrain string
}

// Firms are a tile's firms: a land-bound producer for each of its sites,
// in their order, and every processing firm, from the recipe book.
func Firms(sites []Site) ([]*engine.Firm, error) {
	var firms []*engine.Firm
	for _, s := range sites {
		if Recipes.Recipe(s.Firm) == nil || Recipes.Recipe(s.Firm).Sector != engine.Primary {
			return nil, fmt.Errorf("site %q: no land-bound producer of that name", s.Firm)
		}
		spec, err := Recipes.Spec(s.Firm, s.Mult)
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

// Terrain is a kind of land: the sites of the land-bound producers it
// suits.
type Terrain struct {
	Name  string
	Sites []Site
}

// Terrains are the kinds of land (terrains.json).
var Terrains = func() []Terrain {
	b, err := fs.ReadFile(Data, "terrains.json")
	if err != nil {
		panic(err)
	}
	var f struct {
		Terrains []struct {
			Name  string
			Sites [][2]any // [firm, multiplier]
		}
	}
	if err := json.Unmarshal(b, &f); err != nil {
		panic(fmt.Sprintf("terrains.json: %v", err))
	}
	var out []Terrain
	for _, t := range f.Terrains {
		tn := Terrain{Name: t.Name}
		for _, s := range t.Sites {
			firm, _ := s[0].(string)
			mult, ok := s[1].(float64)
			if firm == "" || !ok {
				panic(fmt.Sprintf("terrains.json: %s: a site is a producer and its multiplier", t.Name))
			}
			tn.Sites = append(tn.Sites, Site{Firm: firm, Mult: mult, Terrain: t.Name})
		}
		out = append(out, tn)
	}
	return out
}()

// TerrainSites are a terrain's sites (none for an unknown one).
func TerrainSites(name string) []Site {
	for _, t := range Terrains {
		if t.Name == name {
			return append([]Site(nil), t.Sites...)
		}
	}
	return nil
}

// Letters are the terrains' letters on a hex map (HexMap; Sea is the
// sea). The coast has none: it is the terrain of a tile on the sea,
// besides its own.
var Letters = map[byte]string{
	'P': "plains", 'F': "forest", 'H': "hills", 'M': "mountains",
	'T': "tropical", 'S': "steppe", 'D': "desert", 'U': "tundra",
}

// Coast is the terrain of a tile on the sea, with its fishery.
const Coast = "coast"

// SeaMove is what carrying goods past a tile on the sea costs, against 1
// over land: in 1820 a ton went about four times as far by ship as by
// cart for the same money.
const SeaMove = 0.25

// Map is a 6x6 hex map of the terrains' letters, "odd-r" offset layout
// (odd rows are shifted half a hex right), all land.
var Map = []string{
	"MMHFFP",
	"HHFPPP",
	"FFPPHP",
	"PPPTTH",
	"PPTTTP",
	"HPPTPF",
}

// Names are the names of Map's tiles, row by row.
var Names = []string{
	"Iverberg", "Inkport", "Moreness", "Maragrove", "Ravashaw", "Falobridge",
	"Baradon", "Dralencliffe", "Morhurst", "Torwick", "Elmworth", "Aleworth",
	"Elmness", "Valeden", "Ulford", "Carrofield", "Kelobury", "Halewick",
	"Corby", "Glenford", "Jorley", "Elara", "Morica", "Falwold",
	"Verford", "Dunoworth", "Dralara", "Dorana", "Dunenza", "Inkenby",
	"Yarencliffe", "Lisness", "Lanenton", "Thornora", "Iveraley", "Barobay",
}
