package jsondata

import (
	"os"
	"testing"

	"github.com/rasmusbergpalm/mercury/engine"
)

// load reads a directory's catalog and recipe book.
func load(t *testing.T, dir string) (*engine.Catalog, *Book) {
	t.Helper()
	c, err := ReadCatalog(os.DirFS(dir))
	if err != nil {
		t.Fatalf("%s: %v", dir, err)
	}
	b, err := ReadRecipes(os.DirFS(dir), "recipes.json", c)
	if err != nil {
		t.Fatalf("%s: %v", dir, err)
	}
	return c, b
}

// Both examples' data files read, and their recipe books make every firm
// they name, with its later methods, which finds its goods in the catalog,
// and a region of them all.
func TestTheExamplesRead(t *testing.T) {
	for _, dir := range []string{"../europe1820/data", "../starlanes/data"} {
		c, b := load(t, dir)
		if c.NumGoods == 0 || len(c.Needs) == 0 || len(b.Raw) == 0 || len(b.Processing) == 0 {
			t.Fatalf("%s: %d goods, %d needs, %d raw and %d processing recipes", dir, c.NumGoods, len(c.Needs), len(b.Raw), len(b.Processing))
		}
		var firms []*engine.Firm
		for _, rs := range [][]Recipe{b.Raw, b.Processing} {
			for _, rc := range rs {
				spec, err := b.Spec(rc.Firm, 1)
				if err != nil {
					t.Fatal(err)
				}
				f, err := engine.NewFirm(c, spec)
				if err != nil {
					t.Fatalf("%s: %v", dir, err)
				}
				methods := 1
				for _, m := range b.Methods {
					if m.Base == rc.Firm {
						methods++
					}
				}
				if f.Name != rc.Firm || f.Output != rc.Output || len(f.Methods) != methods {
					t.Errorf("%s: firm %s makes %v with %d methods", dir, f.Name, f.Output, len(f.Methods))
				}
				firms = append(firms, f)
			}
		}
		if _, err := engine.NewRegion(c, "all", firms, 0); err != nil {
			t.Errorf("%s: %v", dir, err)
		}
	}
}

// A site's multiplier scales every method of the firm.
func TestFirmAtASite(t *testing.T) {
	c, b := load(t, "../europe1820/data")
	spec, err := b.Spec("Farm", 1.5)
	if err != nil {
		t.Fatal(err)
	}
	f, err := engine.NewFirm(c, spec)
	if err != nil {
		t.Fatal(err)
	}
	if rc := b.Recipe("Farm"); f.Methods[0].TFP != rc.TFP*1.5 || f.Sector != engine.Primary {
		t.Errorf("farm: tfp %v (recipe %v), sector %v", f.Methods[0].TFP, rc.TFP, f.Sector)
	}
	for i, m := range b.Methods {
		if m.Base == "Farm" {
			if got := f.Methods[1].TFP; got != m.TFP*1.5 {
				t.Errorf("method %d: tfp %v, want %v", i, got, m.TFP*1.5)
			}
			break
		}
	}
	if _, err := b.Spec("Moon mine", 1); err == nil {
		t.Error("a firm with no recipe made")
	}
}
