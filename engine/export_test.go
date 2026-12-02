package engine

// What the tests outside the package (engine_test) use from inside it.

// PriceSpeed is how fast a market's price moves, unless its good says.
const PriceSpeed = priceSpeed

// SettleFirms settles the region's firms' projects (what a tick does after
// production).
func (r *Region) SettleFirms() { r.settleFirms() }
