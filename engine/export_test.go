package engine

// What the tests outside the package (engine_test) use from inside it.

// PriceSpeed is how fast a market's price moves, unless its good says.
const PriceSpeed = priceSpeed

// SettleFirms settles the region's firms' projects (what a tick does after
// production).
func (r *Region) SettleFirms() { r.settleFirms() }

// Deposit and PlannedLabor are a method's share of its firm's deposit
// today, and the labour it plans.
func (m *Method) Deposit() float64      { return m.deposit }
func (m *Method) PlannedLabor() float64 { return m.planLabor }

// BareRegion is a region of one pop of ten people with ten in cash, and
// no firms.
func BareRegion(name string) *Region { return newRegion(0, name, nil, 1, 10, 10) }

// LinkWarmGDP links the region's real GDP chain past its warm-up.
func (r *Region) LinkWarmGDP() {
	r.warm = true
	r.linkGDP()
}
