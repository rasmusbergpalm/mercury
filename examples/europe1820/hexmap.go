// Europe around 1820 on hex maps: rows of the terrains' Letters, "odd-r"
// offset (odd rows are shifted half a hex right), with Sea for open water.
// Each land cell is a tile, linked to each neighbouring land cell. A tile
// has the sites of its terrain (Terrains); one next to the sea or the
// grid's edge is coastal: it has the Coast's sites besides (its fishery),
// and ships carry goods past it at SeaMove, more cheaply than over land.
// Crossing a cell costs 1 over land, or SeaMove for a coastal one, and a
// link's length is the average of its two cells'. The engine knows only
// the regions and links; the cells, terrains and coast are the map's.

package europe1820

import (
	"fmt"
	"math"

	"github.com/rasmusbergpalm/mercury/engine"
)

// Sea marks a cell with no tile: open water. Tiles next to it (or to the
// grid's edge) are coastal.
const Sea = '~'

// HexMap is a hex grid of tiles, by tile (row by row, skipping the sea).
type HexMap struct {
	Rows, Cols int
	Names      []string      // each tile's name
	Cells      [][2]int      // its cell (row, column)
	Terrain    []string      // its land's terrain
	Coastal    []bool        // whether it is by the sea or the grid's edge
	Sites      [][]Site      // its land-bound producers: its terrain's, and the coast's if coastal
	Links      []engine.Link // between neighbouring tiles, each as long as crossing them costs
	place      []int         // each cell's tile (row*Cols+column), or -1 for sea
}

// NewHexMap makes the map of a hex grid. names, if given, names the tiles
// in order (row by row, skipping the sea); otherwise a tile is named by its
// row and column.
func NewHexMap(rows []string, names []string) (*HexMap, error) {
	if len(rows) == 0 {
		return nil, fmt.Errorf("empty map")
	}
	nr, nc := len(rows), len(rows[0])
	for r, row := range rows {
		if len(row) != nc {
			return nil, fmt.Errorf("map row %d has %d columns, want %d", r, len(row), nc)
		}
	}
	m := &HexMap{Rows: nr, Cols: nc, place: make([]int, nr*nc)}
	for r := 0; r < nr; r++ {
		for c := 0; c < nc; c++ {
			m.place[r*nc+c] = -1
			if rows[r][c] == Sea {
				continue
			}
			terrain, ok := Letters[rows[r][c]]
			if !ok {
				return nil, fmt.Errorf("unknown terrain letter %q", rows[r][c])
			}
			land := 0
			for _, nb := range Neighbors(r, c, nr, nc) {
				if rows[nb[0]][nb[1]] != Sea {
					land++
				}
			}
			name := fmt.Sprintf("%d%d", r, c)
			if names != nil {
				if len(m.Names) >= len(names) {
					return nil, fmt.Errorf("the map has more tiles than names")
				}
				name = names[len(m.Names)]
			}
			coastal := land < 6
			sites := TerrainSites(terrain)
			if coastal {
				sites = withSites(sites, TerrainSites(Coast))
			}
			m.place[r*nc+c] = len(m.Names)
			m.Names = append(m.Names, name)
			m.Cells = append(m.Cells, [2]int{r, c})
			m.Terrain = append(m.Terrain, terrain)
			m.Coastal = append(m.Coastal, coastal)
			m.Sites = append(m.Sites, sites)
		}
	}
	if len(m.Names) == 0 {
		return nil, fmt.Errorf("the map has no land")
	}
	if names != nil && len(names) != len(m.Names) {
		return nil, fmt.Errorf("the map has %d tiles but %d names", len(m.Names), len(names))
	}
	for a, cell := range m.Cells {
		for _, nb := range Neighbors(cell[0], cell[1], nr, nc) {
			if b := m.place[nb[0]*nc+nb[1]]; b > a {
				m.Links = append(m.Links, engine.Link{A: a, B: b, Length: (m.Move(a, 1, 1) + m.Move(b, 1, 1)) / 2})
			}
		}
	}
	return m, nil
}

// withSites adds more sites to a tile's: a producer it has already works
// the better of its two sites.
func withSites(sites, more []Site) []Site {
	out := append([]Site(nil), sites...)
next:
	for _, s := range more {
		for i := range out {
			if out[i].Firm == s.Firm {
				if s.Mult > out[i].Mult {
					out[i] = s
				}
				continue next
			}
		}
		out = append(out, s)
	}
	return out
}

// World builds the economy's world on the map (engine.NewWorld): a region
// for each tile, with its firms (Firms) and a hundred people, and its
// links, at transportCost. Load the economy first.
func (m *HexMap) World(transportCost float64) (*engine.World, error) {
	regions := make([]*engine.Region, len(m.Names))
	for i, name := range m.Names {
		firms, err := Firms(m.Sites[i])
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		if regions[i], err = engine.NewRegion(name, firms, 0); err != nil {
			return nil, err
		}
	}
	return engine.NewWorld(transportCost, regions, m.Links)
}

// Move is what crossing a tile's cell costs: land over land (1, less with
// roads, say), or for a coastal tile the cheaper of that and sea times
// SeaMove (1 as is, less with faster ships).
func (m *HexMap) Move(tile int, land, sea float64) float64 {
	if !m.Coastal[tile] {
		return land
	}
	return math.Min(land, SeaMove*sea)
}

// At is the tile at a cell, or -1 for sea (or off the grid).
func (m *HexMap) At(row, col int) int {
	if row < 0 || row >= m.Rows || col < 0 || col >= m.Cols {
		return -1
	}
	return m.place[row*m.Cols+col]
}

// Neighbors lists the neighbours of (r, c) in an odd-r offset grid of rows
// by cols.
func Neighbors(r, c, rows, cols int) [][2]int {
	var deltas [][2]int
	if r%2 == 0 {
		deltas = [][2]int{{-1, -1}, {-1, 0}, {0, -1}, {0, 1}, {1, -1}, {1, 0}}
	} else {
		deltas = [][2]int{{-1, 0}, {-1, 1}, {0, -1}, {0, 1}, {1, 0}, {1, 1}}
	}
	var out [][2]int
	for _, d := range deltas {
		rr, cc := r+d[0], c+d[1]
		if rr >= 0 && rr < rows && cc >= 0 && cc < cols {
			out = append(out, [2]int{rr, cc})
		}
	}
	return out
}
