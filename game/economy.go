package game

import (
	"github.com/rasmusbergpalm/mercury/engine"
	"github.com/rasmusbergpalm/mercury/examples/europe1820"
	"github.com/rasmusbergpalm/mercury/examples/jsondata"
)

// The game is played on Europe around 1820 (examples/europe1820), run by
// the engine. The engine holds the economy in use, so the game loads it
// before anything that names its goods, and then sets up its own tables
// that do: everything in the game that names a good is set up here, after
// the load, in this order.
func init() {
	if err := europe1820.Load(); err != nil {
		panic(err)
	}
	setUpEconomy()
}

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

// setUpEconomy sets up the game's tables that name the economy's goods and
// methods.
func setUpEconomy() {
	Goods, TierOf, NumGoods = engine.Goods, engine.TierOf, engine.NumGoods
	Transport, Construction = engine.Transport, engine.Construction
	ConsumerGoods, Tradable = engine.ConsumerGoods, engine.Tradable
	MethodRecipes = europe1820.Recipes.Methods
	Techs = makeTechs()
	techIndex, FirmTech = makeTechIndex(), makeFirmTech()
	Doctrines = makeDoctrines()
	InfraLevels = makeInfraLevels()
	PortMaterials = map[GoodID]float64{G("wood"): 60}
	describeTechMethods()
}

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

// The economy's goods, methods and terrains, as loaded (setUpEconomy).
var (
	Goods         []Good
	TierOf        []Tier
	NumGoods      int
	Transport     GoodID
	Construction  GoodID
	ConsumerGoods []GoodID
	Tradable      []GoodID
	MethodRecipes []jsondata.Method
)

var (
	DefaultMap   = europe1820.Map
	Terrains     = europe1820.Terrains
	G            = engine.G
	NewLevel     = engine.NewLevel
	NewRefit     = engine.NewRefit
	NewBuilding  = engine.NewBuilding
	Labor        = engine.Labor
	Input        = engine.Input
	NewFirm      = engine.NewFirm
	NewTrader    = engine.NewTrader
	NewPop       = engine.NewPop
	HexNeighbors = europe1820.Neighbors
	IsService    = engine.IsService
	sizeOf       = engine.SizeOf
	movable      = engine.Movable
)
