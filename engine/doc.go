// Package engine is a deterministic, spatial, agent-based economy engine:
// an economy (Economy) is a graph of regions, each with its own people,
// firms and markets, linked by merchants who pay for the transport that moves
// goods from region to region. It counts time in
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
// The same economy stepped the same number of ticks gives bit-identical
// state: nothing in it is random, and the tiles' own work, which runs in
// parallel, settles what it owes others in a fixed order afterwards.
//
// What an economy makes and where is not the engine's: its maker builds
// it. A Catalog holds its goods, the composites firms may use and the
// needs every pop has (NewCatalog), and everything else is made of a
// catalog's goods, working from the moment it is made: a firm, from a
// FirmSpec that names its goods (NewFirm), which plans and produces on its
// own; a region, with its firms and people (NewRegion), whose markets
// clear on their own; and an economy, regions of one catalog joined by
// links, each with the transport a hop along it takes, and the merchants'
// routes along them (NewEconomy). Economies share nothing, and any number
// live side by side. examples/europe1820 is Europe around 1820
// on hex maps of terrains, and examples/starlanes star systems joined by
// lanes, each read from its data files (examples/jsondata).
//
// Anything outside the economy (a model of policy, a strategy game) acts
// on it by setting its levers (below: taxes, tariffs and embargoes,
// outside buyers and employers, the cost of capital, productivity, the cost
// of transport, which recipes firms may use) and by reading the
// accounts where what it collects piles up. A caller that acts within a
// tick runs its steps (BeginTick, PlanTrade, Markets, Ship, Produce, EndTick)
// itself and acts between them. The economy never calls out.
//
// # Levers
//
// Levers are what someone outside the economy may set to change it, and the
// accounts where what it collects piles up. They are economics, not
// politics: a tax is a wedge between what an employer pays and what a
// worker keeps, a tariff a wedge on a route, and a buyer anyone who buys
// in a tile's markets without being one of its people, firms or merchants.
// The economy reads the levers as it goes and never calls out; whoever
// sets them (a model of policy, a strategy game) takes what piles up in
// the accounts whenever it likes.
//
// On a tile (Region):
//
//   - IncomeTax: the share withheld from each income paid to its people
//     (wages and dividends), into Withheld;
//   - Buyers: outside buyers in its markets;
//   - Duties: the import duties collected on sales there (see Trader.Tariff);
//   - PaybackMult: scales the ticks of profit owners ask a new level to
//     repay (below 1: they build sooner, as with cheaper credit);
//   - GrowthBonus: added to its people's growth a tick, beyond their
//     natural growth;
//   - SpoilageMult: scales how much of a perishable good shipped from it is
//     lost on the way;
//   - SpendShare: the share of their cash its people spend a tick, the
//     velocity of their money (DefaultSpendShare);
//
// On a link (Economy.Links): Hop, the transport a unit of bulk takes
// along it (then RefreshHops). On a route (Trader): Tariff and Closed. On a
// firm: Mult (its productivity), Enabled and each method's Enabled (which
// methods it may use), TFP and its factors' exponents (SetExp), Expansion
// with External set (a level paid for from outside, its construction
// delivered by whoever pays), and Monopoly and Elasticity for a firm with market power (none has any
// unless it is given).
package engine
