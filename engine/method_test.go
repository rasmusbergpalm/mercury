package engine

import (
	"math"
	"testing"
)

// A mine's deposit is a factor it holds, fixed: its methods share it as
// each would want it, and a method makes TFP * L^(1-s) * D^d * ...
func TestDepositIsShared(t *testing.T) {
	c := smallCatalog(t)
	facs := []Factor{Labor(0.6), Deposit(0.12)}
	f, err := NewFirm(c, FirmSpec{Name: "Coal mine", Output: "coal", Deposit: 4, Cash: 1e6,
		Methods: []MethodSpec{{TFP: 2, Factors: facs}, {Name: "Better mine", TFP: 3, Factors: facs}}})
	if err != nil {
		t.Fatal(err)
	}
	m := f.Methods[1]
	f.Levels, m.Levels = 4, 2
	prices := make([]float64, c.NumGoods)
	prices[c.G("coal")] = 10
	for range 5 { // the deposit's value settles
		f.Plan(prices, 1)
	}
	a, b := f.Methods[0].deposit, m.deposit
	if math.Abs(a+b-4) > 1e-9 || b <= a {
		t.Errorf("shares %v and %v of a deposit of 4: the more productive method should get more", a, b)
	}
	f.Labor = f.PlanLabor
	q := f.Produce()
	want := 0.0
	for i, x := range f.Methods {
		want += x.TFP * math.Pow(float64(f.MethodLevels(i)), 1-0.72) * math.Pow(x.planLabor, 0.6) * math.Pow(x.deposit, 0.12)
	}
	if math.Abs(q-want) > 1e-9*want {
		t.Errorf("made %v, want %v", q, want)
	}
}
