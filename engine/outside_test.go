package engine_test

import (
	"testing"

	. "github.com/rasmusbergpalm/mercury/engine"
	"github.com/rasmusbergpalm/mercury/examples/europe1820"
	"github.com/rasmusbergpalm/mercury/examples/jsondata"
)

// The tests outside the package run on Europe around 1820, with its
// recipe book.
func init() {
	if err := europe1820.Load(); err != nil {
		panic(err)
	}
}

// worldOf is a world of regions, one of each of Europe 1820's terrains
// given (named A, B, ...), with that terrain's producers and every
// processing firm, joined by links.
func worldOf(t *testing.T, terrains []string, links []Link) *World {
	t.Helper()
	var regions []*Region
	for i, tn := range terrains {
		firms, err := europe1820.Firms(europe1820.TerrainSites(tn))
		if err != nil {
			t.Fatal(err)
		}
		r, err := NewRegion(string(rune('A'+i)), firms, 0)
		if err != nil {
			t.Fatal(err)
		}
		regions = append(regions, r)
	}
	w, err := NewWorld(1, regions, links)
	if err != nil {
		t.Fatal(err)
	}
	return w
}

// processing are Europe 1820's processing recipes.
func processing() []jsondata.Recipe { return europe1820.Recipes.Processing }
