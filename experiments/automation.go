package experiments

import (
	"math"
	"sync"

	. "github.com/rasmusbergpalm/mercury/engine"
)

func init() {
	register(Experiment{"automation", "machines that do the work of hands: labour's part in every method cut, dose by dose", runAutomation})
}

// automationDoses are the cuts to labour's exponent, 0 the baseline.
var automationDoses = []float64{0, 0.1, 0.2, 0.3, 0.4, 0.5, 0.6, 0.7, 0.8, 0.9}

// automationYears the runs go on after the change: owners take years to
// build the capital the new methods reward.
const automationYears = 60

// runAutomation models machines that do the work of hands, as AI might:
// in every method of every firm (the land aside) labour's exponent a falls
// to a(1-x), its part of the output going to the firm's levels, its
// capital. Productivity is set so that each firm, working as it did the
// day before, makes what it made: the change is in what each factor earns
// at the margin, not a windfall. From the settled map, one run for each
// dose x, for sixty years with owners investing and people moving between
// tiles. Each year's averages: real output (net output at the prices of
// the day of the change), the living standard of workers and of owners
// (what they consume a head at those prices, and their utility), the
// wage, nominal and in the basket of the day of the change, the price
// level, labour's share of income, employment, capital (levels, and their
// worth at the prices of the change), gross investment, the return on
// capital, and each sector's share of the jobs.
func runAutomation(o *Out) {
	type run struct {
		Dose  float64
		Years []map[string]float64 // each year's daily averages
	}
	runs := make([]run, len(automationDoses))
	var wg sync.WaitGroup
	for k, x := range automationDoses {
		wg.Add(1)
		go func(k int, x float64) {
			defer wg.Done()
			w := settled()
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
				for _, f := range r.Firms {
					if f.Fixed {
						continue
					}
					perLevel := 1.0 // labour per level, where the firm works as before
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
			ys := make([]map[string]float64, automationYears)
			for y := range ys {
				ys[y] = map[string]float64{}
				for d := 0; d < days; d++ {
					w.Step()
					s := map[string]float64{}
					for i, r := range w.Regions {
						for g, q := range basket[i] {
							s["basketNow"] += q * r.Markets[g].Price
							s["basketBase"] += q * base[i][g]
						}
						for _, p := range r.Pops {
							c := 0.0
							for g, q := range p.Consumed {
								c += q * base[i][g]
							}
							s["income"] += p.Income
							s["Money"] += p.Cash
							if p.Class == Owners {
								s["Owners"] += p.Size
								s["OwnersConsumption"] += c
								s["OwnersUtility"] += p.Utility() * p.Size
							} else {
								s["Workers"] += p.Size
								s["WorkersConsumption"] += c
								s["WorkersUtility"] += p.Utility() * p.Size
								s["employed"] += p.Employed()
								s["wages"] += p.Income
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
					jobs := s["industry"] + s["primary"] + s["service"]
					for _, k := range []string{"industry", "primary", "service"} {
						s[k] /= jobs
					}
					people := s["Workers"] + s["Owners"]
					s["Consumption"] = (s["WorkersConsumption"] + s["OwnersConsumption"]) / people
					s["WorkersConsumption"] /= s["Workers"]
					s["OwnersConsumption"] /= s["Owners"]
					s["WorkersUtility"] /= s["Workers"]
					s["OwnersUtility"] /= s["Owners"]
					s["Wage"] /= s["Workers"]
					s["Prices"] = s["basketNow"] / s["basketBase"]
					s["RealWage"] = s["Wage"] / s["Prices"]
					s["LaborShare"] = s["wages"] / s["income"]
					s["Employment"] = s["employed"] / s["Workers"]
					s["OwnersIncome"] = (s["income"] - s["wages"]) * TicksPerYear / s["Prices"]
					s["WorkersIncome"] = s["wages"] * TicksPerYear / s["Prices"]
					s["Return"] = s["OwnersIncome"] / s["Capital"]
					s["Output"] *= TicksPerYear
					s["Investment"] *= TicksPerYear
					s["HeldShare"] = s["Money"] / w.Money()
					for k, v := range s {
						ys[y][k] += v / float64(days)
					}
				}
			}
			runs[k] = run{x, ys}
		}(k, x)
	}
	wg.Wait()
	o.Write("automation.json", runs)
}
