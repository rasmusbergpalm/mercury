package engine

// Buyer is someone outside a tile's markets who buys in them: a state, a
// foreign merchant, an aid agency, or an employer from outside the tile's
// firms. Each tick it bids for goods (Bid, by good)
// and for workers (Hire); the markets charge its Account, which may run
// negative until its owner settles it, and note what it got (Got, Hired).
// Workers are hired after the firms, at the same wage.
type Buyer struct {
	Bid, Got    []float64
	Hire, Hired float64
	Account     float64
}
