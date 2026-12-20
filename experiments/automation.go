package experiments

import (
	"math"
	"sync"

	. "github.com/rasmusbergpalm/mercury/engine"
)

func init() {
	register(Experiment{"automation", "machines that do the work of hands: labour's part in every method cut, dose by dose", runAutomation})
}

// automationRuns are the runs: the cut to labour's exponent (0, the
// baseline), and the tax on the profits firms pay out that goes back to
// workers as a basic income.
var automationRuns = []struct{ Dose, Tax float64 }{
	{0, 0}, {0.1, 0}, {0.2, 0}, {0.3, 0}, {0.4, 0}, {0.5, 0}, {0.6, 0}, {0.7, 0}, {0.8, 0}, {0.9, 0}, {1, 0},
	{1, 0.4},
}

// automationYears the runs go on after the change: owners take decades to
// build the capital the new methods reward.
const automationYears = 50

// runAutomation models machines that do the work of hands, as AI might:
// in every method of every firm (the land aside) labour's exponent a falls
// to a(1-x), its part of the output going to the firm's levels, its
// capital. Productivity is set so that each firm, working as it did the
// day before, makes what it made: the change is in what each factor earns
// at the margin, not a windfall. From the settled map, one run for each
// dose x, for fifty years with owners investing and people moving between
// tiles. Month 0 is the day before the change; each month after it, the
// month's daily averages: real output (net output at the prices of the
// day of the change), the living standard of workers and of owners (what
// they consume a head at those prices, and their utility), their real
// incomes a head, the wage, nominal and in the basket of the day of the
// change, the price level, labour's share of income, employment, capital
// (levels, and their worth at the prices of the change), gross
// investment, the return on capital, and each sector's share of the jobs.
//
// One run more takes the full cut with a state that shares the machines'
// income: a tax on the profits firms and merchants pay out to their
// owners (Region.IncomeTax; with no one hired, dividends are the only
// income it falls on), all of it paid each day to every worker on the map
// alike, a basic income (UBI: what it pays a worker a year, at the prices
// of the change).
func runAutomation(o *Out) {
	type run struct {
		Dose, Tax float64
		Months    []map[string]float64
	}
	runs := make([]run, len(automationRuns))
	var wg sync.WaitGroup
	for k, sc := range automationRuns {
		wg.Add(1)
		go func(k int, x, tax float64) {
			defer wg.Done()
			runs[k] = run{x, tax, automationRun(x, tax)}
		}(k, sc.Dose, sc.Tax)
	}
	wg.Wait()
	o.Write("automation.json", runs)
}

// automationRun runs the settled map for automationYears after cutting
// labour's exponent by x, with a tax of tax shared as a basic income,
// and gives its months.
func automationRun(x, tax float64) []map[string]float64 {
	w := settled()
	w.Step() // month 0: the day before the change
	base := make([][]float64, len(w.Regions))
	basket := make([][]float64, len(w.Regions))
	for i, r := range w.Regions {
		base[i] = r.Prices()
		basket[i] = make([]float64, NumGoods)
		for _, p := range r.Pops {
			for g, q := range p.Consumed {
				basket[i][g] += q
			}
		}
	}
	months := []map[string]float64{automationMeasure(w, base, basket)}
	automate(w, x)
	for _, r := range w.Regions {
		r.IncomeTax = tax
	}
	for m, d := 1, 0; m <= 12*automationYears; m++ {
		acc, n := map[string]float64{}, 0.0
		for ; d < m*days/12; d++ {
			w.Step()
			paid := basicIncome(w)
			s := automationMeasure(w, base, basket)
			s["UBI"] = paid * TicksPerYear / s["Prices"] / s["Workers"]
			for key, v := range s {
				acc[key] += v
			}
			n++
		}
		for key := range acc {
			acc[key] /= n
		}
		months = append(months, acc)
	}
	return months
}

// basicIncome pays what the map's tiles withheld today to its workers,
// the same to each, and says how much it paid.
func basicIncome(w *Economy) float64 {
	pot, workers := 0.0, 0.0
	for _, r := range w.Regions {
		pot += r.Withheld
		r.Withheld = 0
		for _, p := range r.Pops {
			if p.Class == Workers {
				workers += p.Size
			}
		}
	}
	if pot == 0 {
		return 0
	}
	for _, r := range w.Regions {
		for _, p := range r.Pops {
			if p.Class == Workers {
				p.Cash += pot * p.Size / workers
			}
		}
	}
	return pot
}

// automate cuts labour's exponent a in every method of every firm but the
// land to a(1-x), and sets the method's productivity so that the firm,
// working with the labour a level it has today, makes what it makes today.
func automate(w *Economy, x float64) {
	for _, r := range w.Regions {
		for _, f := range r.Firms {
			if f.Fixed {
				continue
			}
			perLevel := 1.0
			if f.Levels > 0 && f.Labor > 0 {
				perLevel = f.Labor / float64(f.Levels)
			}
			for _, m := range f.Methods {
				for j, fc := range m.Factors {
					if fc.Kind == LaborFactor {
						a := fc.Exp * (1 - x)
						m.TFP *= math.Pow(perLevel, fc.Exp-a)
						m.SetExp(j, a)
					}
				}
			}
		}
	}
}

// automationMeasure reads the economy's day: output, consumption, incomes
// and capital at the prices of the day before the change (base), and the
// price level in the basket people bought then.
func automationMeasure(w *Economy, base, basket [][]float64) map[string]float64 {
	s := map[string]float64{}
	var now, then, income, wages, employed float64
	for i, r := range w.Regions {
		for g, q := range basket[i] {
			now += q * r.Markets[g].Price
			then += q * base[i][g]
		}
		for _, p := range r.Pops {
			c := 0.0
			for g, q := range p.Consumed {
				c += q * base[i][g]
			}
			income += p.Income
			if p.Class == Owners {
				s["Owners"] += p.Size
				s["OwnersConsumption"] += c
				s["OwnersUtility"] += p.Utility() * p.Size
			} else {
				s["Workers"] += p.Size
				s["WorkersConsumption"] += c
				s["WorkersUtility"] += p.Utility() * p.Size
				employed += p.Employed()
				wages += p.Income
				s["Wage"] += r.Wage * p.Size
			}
		}
		for _, f := range r.Firms {
			s["Output"] += f.LastOutput * base[i][f.Good()]
			for g, q := range f.Used {
				s["Output"] -= q * base[i][g]
			}
			for g, q := range f.CapitalIn {
				s["Investment"] += q * base[i][g]
			}
			s["Levels"] += float64(f.Levels)
			s["Capital"] += f.CapitalValue(base[i])
			s[f.Sector.String()] += f.Labor
		}
	}
	if jobs := s["industry"] + s["primary"] + s["service"]; jobs > 0 { // none, when no method takes labour
		for _, k := range []string{"industry", "primary", "service"} {
			s[k] /= jobs
		}
	}
	s["Consumption"] = (s["WorkersConsumption"] + s["OwnersConsumption"]) / (s["Workers"] + s["Owners"])
	s["WorkersConsumption"] /= s["Workers"]
	s["OwnersConsumption"] /= s["Owners"]
	s["WorkersUtility"] /= s["Workers"]
	s["OwnersUtility"] /= s["Owners"]
	s["Wage"] /= s["Workers"]
	s["Prices"] = now / then
	s["RealWage"] = s["Wage"] / s["Prices"]
	s["LaborShare"] = wages / income
	s["Employment"] = employed / s["Workers"]
	s["WorkersIncome"] = wages * TicksPerYear / s["Prices"] / s["Workers"] // real, a head, a year
	s["OwnersIncome"] = (income - wages) * TicksPerYear / s["Prices"] / s["Owners"]
	s["Return"] = (income - wages) * TicksPerYear / s["Prices"] / s["Capital"]
	s["Output"] *= TicksPerYear
	s["Investment"] *= TicksPerYear
	return s
}
