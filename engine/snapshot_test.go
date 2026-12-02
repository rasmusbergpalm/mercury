package engine_test

import (
	"encoding/json"
	"testing"

	. "github.com/rasmusbergpalm/mercury/engine"
)

// A world restored from a snapshot (written as JSON and read back) goes on
// exactly as the original does.
func TestSnapshotRestoresExactly(t *testing.T) {
	w, err := hexWorld(1, testMap, nil)
	if err != nil {
		t.Fatal(err)
	}
	w.Investment, w.Migration, w.Demography, w.TrackGDP = true, true, true, true
	w.Regions[3].IncomeTax, w.Traders[7].Tariff = 0.1, 0.2
	for d := 0; d < 200; d++ {
		w.Step()
	}
	b, err := json.Marshal(w.Snapshot())
	if err != nil {
		t.Fatal(err)
	}
	var s Snapshot
	if err := json.Unmarshal(b, &s); err != nil {
		t.Fatal(err)
	}
	v, err := Restore(&s)
	if err != nil {
		t.Fatal(err)
	}
	for d := 0; d < 100; d++ {
		w.Step()
		v.Step()
	}
	a, _ := json.Marshal(w.Snapshot())
	c, _ := json.Marshal(v.Snapshot())
	if string(a) != string(c) {
		t.Error("the restored world went its own way")
	}
}

// Worlds restored from one snapshot share nothing: run side by side, they
// stay identical.
func TestSnapshotRestoresIndependentWorlds(t *testing.T) {
	w, err := hexWorld(1, testMap, nil)
	if err != nil {
		t.Fatal(err)
	}
	w.Investment, w.Migration = true, true
	for d := 0; d < 300; d++ {
		w.Step()
	}
	s := w.Snapshot()
	a, _ := Restore(s)
	b, _ := Restore(s)
	done := make(chan bool)
	for _, x := range []*Economy{a, b} {
		go func(x *Economy) {
			for d := 0; d < 200; d++ {
				x.Step()
			}
			done <- true
		}(x)
	}
	<-done
	<-done
	ja, _ := json.Marshal(a.Snapshot())
	jb, _ := json.Marshal(b.Snapshot())
	if string(ja) != string(jb) {
		t.Error("two worlds restored from one snapshot went different ways")
	}
}

// A snapshot holds the whole economy, whatever was added to it after it
// was built: a sea route of its own distance between two tiles with no
// link, a firm of a new kind, and an outside buyer. The restored world
// goes on exactly as the original does.
func TestSnapshotHoldsWhatWasAdded(t *testing.T) {
	w, err := hexWorld(1, testMap, nil)
	if err != nil {
		t.Fatal(err)
	}
	w.Investment, w.Migration = true, true
	a, b := w.Regions[0], w.Regions[len(w.Regions)-1]
	sea := NewTrader(G("grain"), a, b, 3, 1)
	sea.FixedDistance = true
	w.AddTraders([]*Trader{sea})
	mine, err := NewFirm(cat, FirmSpec{Name: "Gold mine", Output: "tools", Cash: 10, Methods: []MethodSpec{
		{TFP: 0.5, Factors: []Factor{Labor(0.5)}},
		{Name: "Deep gold mine", TFP: 0.8, Factors: []Factor{Labor(0.4), Input("coal", 0.2)}, StartsOff: true}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := b.AddFirm(mine); err != nil {
		t.Fatal(err)
	}
	a.NewBuyer().Bid[G("bread")] = 5
	for d := 0; d < 100; d++ {
		w.Step()
	}
	data, err := json.Marshal(w.Snapshot())
	if err != nil {
		t.Fatal(err)
	}
	var s Snapshot
	if err := json.Unmarshal(data, &s); err != nil {
		t.Fatal(err)
	}
	v, err := Restore(&s)
	if err != nil {
		t.Fatal(err)
	}
	for d := 0; d < 100; d++ {
		w.Step()
		v.Step()
	}
	x, _ := json.Marshal(w.Snapshot())
	y, _ := json.Marshal(v.Snapshot())
	if string(x) != string(y) {
		t.Error("the restored world went its own way")
	}
	if n := len(v.Regions[len(v.Regions)-1].Firms); n != len(b.Firms) || v.Regions[0].Buyers[0].Bid[G("bread")] != 5 {
		t.Errorf("restored: %d firms (want %d), buyers %v", n, len(b.Firms), v.Regions[0].Buyers)
	}
}
