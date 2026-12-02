package jsondata

import (
	"os"
	"testing"

	"github.com/rasmusbergpalm/mercury/engine"
)

// Both examples' data files read, their economies go into use, and their
// recipe books make every firm they name, with its later methods.
func TestTheExamplesRead(t *testing.T) {
	for _, dir := range []string{"../europe1820/data", "../starlanes/data"} {
		b, err := Load(os.DirFS(dir))
		if err != nil {
			t.Fatalf("%s: %v", dir, err)
		}
		if engine.NumGoods == 0 || len(engine.Needs) == 0 || len(b.Raw) == 0 || len(b.Processing) == 0 {
			t.Fatalf("%s: %d goods, %d needs, %d raw and %d processing recipes", dir, engine.NumGoods, len(engine.Needs), len(b.Raw), len(b.Processing))
		}
		for _, rs := range [][]Recipe{b.Raw, b.Processing} {
			for _, rc := range rs {
				f, err := b.Firm(rc.Firm, 1)
				if err != nil {
					t.Fatal(err)
				}
				methods := 1
				for _, m := range b.Methods {
					if m.Base == rc.Firm {
						methods++
					}
				}
				if f.Name != rc.Firm || f.Output != engine.G(rc.Output) || len(f.Methods) != methods {
					t.Errorf("%s: firm %s makes %v with %d methods", dir, f.Name, f.Output, len(f.Methods))
				}
			}
		}
	}
}

// A site's multiplier scales every method of the firm.
func TestFirmAtASite(t *testing.T) {
	b, err := Load(os.DirFS("../europe1820/data"))
	if err != nil {
		t.Fatal(err)
	}
	f, err := b.Firm("Farm", 1.5)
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
	if _, err := b.Firm("Moon mine", 1); err == nil {
		t.Error("a firm with no recipe made")
	}
}
