package experiments

import . "github.com/rasmusbergpalm/mercury/engine"

func init() {
	register(Experiment{"boomtown", "a boomtown: one tile's trades half again as productive, and how its land is shared out", runBoomtown})
}

// runBoomtown watches a boom through a town's land and houses. One inland
// tile's trades (its industry and services, not its farms, mines or
// houses) become half again as productive, as Manchester's mills did,
// against a twin without the windfall, with people free to move. Month by
// month for ten years: the tile's people, the price of its land, its
// housing, its grain and its building, its houses, and how its land is
// shared out.
//
// Transport costs a tenth of the usual, as it did for a town on canals and
// railways (Manchester had the Bridgewater Canal from 1761 and the railway
// to Liverpool from 1830): the town's food comes in from afar, and its
// fields are worth what their crops fetch on the wider market, so the
// town's houses can outbid them for the land.
func runBoomtown(o *Out) {
	const tile = 14  // the strike experiment's tile
	const cost = 0.1 // of transport
	years := 10
	type series struct {
		Months                     []int
		People, Land, Rent, Houses []float64
		LandHouses, LandFarms      []float64 // the tile's land held by houses and by farms, forests and the rest
		Grain, Construction        []float64
	}
	housing, land := G("housing"), G("land")
	run := func(boom bool, out *series) func() {
		return func() {
			w := settledAt(cost)
			r := w.Regions[tile]
			for d := settle; d < settle+years*days; d++ {
				if d == settle && boom { // its trades: industry and services
					windfall(r, 1.5, func(f *Firm) bool { return f.Sector != Primary && f.Good() != housing })
				}
				w.Step()
				if (d-settle)%30 != 0 {
					continue
				}
				out.Months = append(out.Months, (d-settle)/30)
				out.People = append(out.People, r.Population())
				out.Land = append(out.Land, r.Markets[land].Price)
				out.Rent = append(out.Rent, r.Markets[housing].Price)
				out.Grain = append(out.Grain, r.Markets[G("grain")].Price)
				out.Construction = append(out.Construction, r.Markets[G("construction")].Price)
				var houses, lh, lf float64
				for _, f := range r.Firms {
					if f.Good() == housing {
						houses = float64(f.Levels)
					}
					if f.Used != nil {
						if f.Good() == housing {
							lh += f.Used[land]
						} else {
							lf += f.Used[land]
						}
					}
				}
				out.Houses, out.LandHouses, out.LandFarms = append(out.Houses, houses), append(out.LandHouses, lh), append(out.LandFarms, lf)
			}
		}
	}
	var control, built series
	parallel(run(false, &control), run(true, &built))
	o.Write("boomtown.json", map[string]any{"tile": tile, "control": control, "built": built})
}
