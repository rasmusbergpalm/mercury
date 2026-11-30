package europe1820

import (
	"fmt"
	"testing"
)

func TestNeighborsAreSymmetric(t *testing.T) {
	rows, cols := 6, 6
	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			nbs := Neighbors(r, c, rows, cols)
			interior := r > 0 && r < rows-1 && c > 0 && c < cols-1
			if interior && len(nbs) != 6 {
				t.Errorf("interior hex (%d,%d) has %d neighbours", r, c, len(nbs))
			}
			for _, nb := range nbs {
				back := false
				for _, x := range Neighbors(nb[0], nb[1], rows, cols) {
					back = back || x == [2]int{r, c}
				}
				if !back {
					t.Errorf("(%d,%d) -> %v is not symmetric", r, c, nb)
				}
			}
		}
	}
	if n := len(Neighbors(0, 0, rows, cols)); n != 2 {
		t.Errorf("corner (0,0) has %d neighbours, want 2", n)
	}
}

// Tiles on the grid's edge or by the sea are coastal, and have the coast's
// sites (its fishery) besides their terrain's; a cell finds its tile; the
// sea has none.
func TestCoastAndCells(t *testing.T) {
	m, err := NewHexMap([]string{
		"PPPP",
		"PP~P",
		"PPPP",
		"HPPP",
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Names) != 15 || m.At(1, 2) != -1 || m.At(9, 9) != -1 {
		t.Fatalf("%d tiles; sea at %d", len(m.Names), m.At(1, 2))
	}
	fishery := func(i int) bool {
		for _, s := range m.Sites[i] {
			if s.Firm == "Fishery" {
				return s.Terrain == Coast
			}
		}
		return false
	}
	for i := range m.Names {
		r, c := m.Cells[i][0], m.Cells[i][1]
		if m.At(r, c) != i {
			t.Errorf("tile %d at (%d,%d), but the cell holds %d", i, r, c, m.At(r, c))
		}
		edge := r == 0 || c == 0 || r == m.Rows-1 || c == m.Cols-1
		bySea := false
		for _, nb := range Neighbors(r, c, m.Rows, m.Cols) {
			bySea = bySea || nb == [2]int{1, 2}
		}
		coastal := edge || bySea
		if m.Coastal[i] != coastal || fishery(i) != coastal {
			t.Errorf("%s coastal %v, sites %v", m.Names[i], m.Coastal[i], m.Sites[i])
		}
	}
	if i := m.At(3, 0); m.Terrain[i] != "hills" || !fishery(i) || m.Sites[i][0].Terrain != "hills" {
		t.Errorf("(3,0) is %s, sites %v", m.Terrain[i], m.Sites[i])
	}
	if i := m.At(2, 1); m.Terrain[i] != "plains" || len(m.Sites[i]) != len(TerrainSites("plains")) {
		t.Errorf("(2,1), inland, is %s, sites %v", m.Terrain[i], m.Sites[i])
	}
}

// A producer two of a tile's terrains suit works the better site.
func TestTheBetterSiteWins(t *testing.T) {
	got := withSites(
		[]Site{{Firm: "Farm", Mult: 1.5, Terrain: "plains"}, {Firm: "Ranch", Mult: 1, Terrain: "plains"}},
		[]Site{{Firm: "Ranch", Mult: 2, Terrain: "coast"}, {Firm: "Fishery", Mult: 1.5, Terrain: "coast"}})
	want := []Site{{Firm: "Farm", Mult: 1.5, Terrain: "plains"}, {Firm: "Ranch", Mult: 2, Terrain: "coast"}, {Firm: "Fishery", Mult: 1.5, Terrain: "coast"}}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

// Transport past coastal cells is cheap: a link costs the average of its
// two cells' crossings, 1 over land and SeaMove by sea.
func TestLinksAreCheaperAlongTheCoast(t *testing.T) {
	m, err := NewHexMap([]string{"PPPP", "PPPP", "PPPP", "PPPP"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := map[[2]bool]float64{{true, true}: 0.25, {true, false}: 0.625, {false, true}: 0.625, {false, false}: 1}
	seen := map[[2]bool]bool{}
	for _, l := range m.Links {
		k := [2]bool{m.Coastal[l.A], m.Coastal[l.B]}
		seen[k] = true
		if l.Length != want[k] {
			t.Errorf("link %d-%d (coastal %v) length %v, want %v", l.A, l.B, k, l.Length, want[k])
		}
	}
	if len(seen) < 3 {
		t.Errorf("the grid lacks some kinds of link: %v", seen)
	}
	if got := m.Move(0, 0.15, 1); got != 0.15 {
		t.Errorf("a railway (0.15) beats the sea (0.25): got %v", got)
	}
}

func TestRejectsBadMaps(t *testing.T) {
	if _, err := NewHexMap([]string{"PX"}, nil); err == nil {
		t.Error("unknown terrain letter accepted")
	}
	if _, err := NewHexMap([]string{"PP", "P"}, nil); err == nil {
		t.Error("ragged map accepted")
	}
	if _, err := NewHexMap([]string{"~~"}, nil); err == nil {
		t.Error("a map with no land accepted")
	}
	if _, err := NewHexMap([]string{"PP"}, []string{"one"}); err == nil {
		t.Error("too few names accepted")
	}
}
