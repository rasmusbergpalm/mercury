// Package economy is a deterministic, spatial, agent-based economy: a map
// of tiles, each with its own people, firms and markets, linked by
// merchants who pay to carry goods from tile to tile. It counts time in
// ticks and gives them no meaning; whoever runs it says what a tick is (in
// examples/europe1820, a day from 1820).
//
// Each tick, on every tile:
//
//   - firms plan with Cobb-Douglas recipes, hiring labour and buying inputs
//     up to where they pay (a firm's wage bill is its labour exponent times
//     its sales), and owners add building levels where a level would repay
//     its cost, and refit levels to better production methods;
//   - people spend their income on needs in tiers (basic, intermediate,
//     luxury), with goods within a need substituting at a constant
//     elasticity, as much as their budget and today's prices make worth it;
//   - one market clears for each good, and the labour market for work, and
//     prices move with the excess of demand over supply;
//   - each tile's trading house runs a route for every good to every
//     neighbour, buying where it is cheap and selling where it is dear while
//     the margin covers the transport (a service like any other, bought in
//     the market) its bulk and the distance take;
//   - firms produce, pay out what they don't need to their owners, and wear
//     out; people move towards the tiles where they live better, and grow
//     in number when they eat well.
//
// The same world stepped the same number of ticks gives bit-identical
// state: nothing in it is random, and the
// tiles' own work, which runs in parallel, settles what it owes others in a
// fixed order afterwards.
//
// What the economy makes and where is not the engine's. The goods and
// needs are data, two JSON files that LoadData reads, and the world is
// what its maker builds: firms (NewFirm, NewMethod), regions with their
// firms and people (NewRegion), and the links between them, each with the
// transport a hop along it takes (NewWorld). Package recipes makes firms
// from a recipe book, for an economy that wants one. The engine comes with
// no economy loaded; examples/europe1820 is Europe around 1820 on hex maps
// of terrains, and examples/starlanes star systems joined by lanes.
//
// Anything outside the economy (a model of policy, a strategy game) acts
// on it by setting its levers (see levers.go: taxes, tariffs and embargoes,
// outside buyers and employers, the cost of capital, productivity, the cost
// of transport, which recipes firms may use) and by reading the
// accounts where what it collects piles up. A caller that acts within a
// tick runs its steps (BeginTick, PlanTrade, Markets, Ship, Produce, EndTick)
// itself and acts between them. The economy never calls out.
package engine
