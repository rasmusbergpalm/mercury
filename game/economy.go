package game

import (
	"github.com/rasmusbergpalm/mercury/engine"
	"github.com/rasmusbergpalm/mercury/examples/europe1820"
	"github.com/rasmusbergpalm/mercury/examples/jsondata"
)

// The game is played on Europe around 1820 (examples/europe1820), run by
// the engine: every game world is an economy of its catalog.

// TerrainLetter is a terrain's letter on the game's hex maps
// (europe1820.Letters).
func TerrainLetter(name string) byte {
	for l, n := range europe1820.Letters {
		if n == name {
			return l
		}
	}
	return '?'
}

// A tech's description lists the production methods it brings.
func init() { describeTechMethods() }

// These are the names from the engine and the economy the game uses most,
// under their own names.

type (
	GoodID    = engine.GoodID
	Good      = engine.Good
	Firm      = engine.Firm
	Method    = engine.Method
	Factor    = engine.Factor
	Expansion = engine.Expansion
	Sector    = engine.Sector
	Pop       = engine.Pop
	Class     = engine.Class
	Job       = engine.Job
	Trader    = engine.Trader
	Market    = engine.Market
	GDPChain  = engine.GDPChain
	Recipe    = jsondata.Recipe
	Terrain   = europe1820.Terrain
	Need      = engine.Need
	Tier      = engine.Tier
	Composite = engine.Composite
	Link      = engine.Link
)

const (
	Sea           = europe1820.Sea
	NumClasses    = engine.NumClasses
	Workers       = engine.Workers
	Owners        = engine.Owners
	Primary       = engine.Primary
	Industry      = engine.Industry
	Service       = engine.Service
	Basic         = engine.Basic
	NumTiers      = engine.NumTiers
	Luxury        = engine.Luxury
	LevelCost     = engine.LevelCost
	MinPopulation = engine.MinPopulation
	minPopulation = engine.MinPopulation
)

// Europe 1820's catalog, recipes and terrains, and the names from them the
// game uses most.
var (
	Catalog       = europe1820.Catalog
	Goods         = Catalog.Goods
	TierOf        = Catalog.TierOf
	NumGoods      = Catalog.NumGoods
	Transport     = Catalog.Transport
	Construction  = Catalog.Construction
	ConsumerGoods = Catalog.ConsumerGoods
	Tradable      = Catalog.Tradable
	MethodRecipes = europe1820.Recipes.Methods
	G             = Catalog.G
	IsService     = Catalog.IsService
	NewBuilding   = Catalog.NewBuilding
)

var (
	DefaultMap   = europe1820.Map
	Terrains     = europe1820.Terrains
	NewLevel     = engine.NewLevel
	NewRefit     = engine.NewRefit
	Labor        = engine.Labor
	Input        = engine.Input
	NewTrader    = engine.NewTrader
	HexNeighbors = europe1820.Neighbors
	sizeOf       = engine.SizeOf
	movable      = engine.Movable
)
