# Mercury

Mercury is a deterministic, spatial, agent-based economy engine, where
transport is a good like any other. It comes with an example economy, Europe
from 1820 (goods, needs, recipes and terrains as data, and example maps,
in `examples/europe1820`); the example is not the engine.
The repository also holds a strategy game built on it, not yet named, which
is an example of using the economy, not part of Mercury:

- `engine/`: the economy engine on its own (pops, firms, markets,
  merchants and transport, migration, investment, demography, real GDP).
  It holds no economy and no global state: whoever runs it builds one, a
  catalog of goods, composites and needs (`NewCatalog`); firms (`NewFirm`,
  from a `FirmSpec` that names its goods) and regions (`NewRegion`) of a
  catalog's goods, each working from the moment it is made; and an
  economy, regions joined by links, each with the transport a hop along it
  takes (`NewEconomy`). Economies share nothing. A snapshot holds the
  whole economy, and `Restore` makes it from it. Each file holds one main
  type and all its methods, and is named for it. It knows nothing of
  nations or of 1820 and never calls out: anything above it sets its
  levers and reads its accounts (listed in `engine/doc.go`), and runs its
  tick's steps itself when it must act within a tick.
- `examples/europe1820`: Europe from 1820, the example economy: its data
  files in `examples/europe1820/data/` (goods, needs, the recipe book and
  the terrains), read when the package loads into `europe1820.Catalog`,
  `europe1820.Recipes` and `europe1820.Terrains`, and its hex maps
  (`NewHexMap` makes a grid of terrain letters into regions and links:
  each tile the producers its terrain suits and every processing firm,
  and a coastal tile the coast's fishery and cheap shipping;
  `HexMap.Economy` makes the economy on it), with an example map and its
  tiles' names. Recipes, terrains, cells, the coast and the sea are the
  example's (and the game's), not the engine's.
- `game/`: the game on Europe 1820: nations, techs, public services,
  armies, wars, alliances and the computer player; its server
  (`game/server/`, `game/cmd/server/`), web client (`game/web/`) and tools
  (`game/tools/`).
- `experiments/`: the economy page's experiments, on the economy alone,
  each a `go generate` target writing to `experiments/data`
  (`go generate -run <name> ./experiments`); the page's sources are in
  `experiments/page/`, and `sh experiments/page/build.sh` builds it from
  those results (into `_site/index.html`), as GitHub Pages does to publish
  it. After a change to the economy, rerun them all and build the page:
  the build checks the page's sentences against the results.
- `examples/jsondata`: the example economies' data files (goods, needs and
  recipe books, JSON) and their reading: `ReadCatalog` makes a catalog,
  and `ReadRecipes` a recipe book, which makes firms.
- `examples/starlanes`: another economy on the engine, star systems on a
  graph map, trade fuelled by a single source of aether (the economy
  page's last experiment runs it).

Keep the split: nothing in `engine/` may refer to the game or to an
example economy. A game rule that changes the economy sets a lever (add
one, in economic terms, if none fits) or acts between the tick's steps.
`TestEngineKnowsNothingOfTheGame` guards it.

## Changing the economy

When a change alters how the economy behaves (production, investment,
prices, demography, technology, the state's budget), not when fixing a
small bug or tidying code, work in rounds:

1. **Implement** the change, with a reason rooted in how real economies
   worked, not an arbitrary limit. Write the reason in the code's comments.
2. **Run century games with fixed seeds**: one computer nation holding the
   classic map, no wars, from 1820 for a hundred years, seeds 1 and 2,
   before and after the change:

   ```bash
   CENTURY_OUT=/tmp/base CENTURY_SEEDS=1,2 go test ./game -run TestCentury -timeout 60m   # on main
   CENTURY_OUT=/tmp/run CENTURY_SEEDS=1,2 go test ./game -run TestCentury -timeout 60m    # with the change
   python3 game/tools/century_plot.py /tmp/run /tmp/base
   ```

   A run takes a couple of minutes. `CENTURY_MAP=small` (or `medium`)
   plays on a generated map. `CENTURY_ALLTECH=1 CENTURY_YEARS=20` grants
   every tech on the first day: under a minute, a quick check that the
   last methods work and where the whole tree settles, but not a stand-in
   for the century (which ends with a few techs still unknown, and with
   richer people). The same seed gives the same game, and
   the computer's random choices (its research, its whims) are
   keyed so that a change elsewhere doesn't re-roll them: before and after
   differ by the change, not by luck.
3. **Look at all the numbers**, not just the one the change was for: the
   decade table, people, GDP a head, investment, capital, returns, sector
   shares, techs, each production method's share, prices. A fix in one
   place often moves another.
4. **Aim for historical realism and stability.** Rough targets for
   Western Europe 1820-1913 (orders of magnitude, from Maddison, Feinstein,
   Crafts, Piketty): people ~0.7-1.2% a year, GDP a head ~1-1.3% a year,
   gross investment ~7-20% of output, capital ~2-5 years of output, a
   return on capital of ~5-10%, farms' share of jobs falling. Nothing may
   cycle, pile up unsold, empty or collapse.
5. **Show the graphs** to the user (`game/tools/century_plot.py` makes them:
   macro against history and the baseline, each method's share, prices),
   with what changed, what looks right, what doesn't and why, and iterate
   until it looks right.
6. **Run the health ladder** (`go test ./game -run TestHealth`, a few
   minutes; `go test -short ./...` skips it).
7. **Re-ship the server's starting game.** The server starts from snapshots
   of The Three Crowns and of the settled classic map, so it is ready at
   once; after a change to the economy `go test ./game/cmd/server` fails as they
   are stale, and `MERCURY_WRITE_SHIPPED=1 go test ./game/cmd/server` rewrites
   them.

## Merging

Nothing is merged to main while any test fails. Before a merge, run
`go vet ./...` and `go test ./...` (the health ladder included; the
century runs skip unless asked for) on the branch as it will land on
main, and both must pass. A failing test is fixed, or, if the economy
now behaves differently on purpose, its expectation is updated with the
reason; it is never skipped or deleted to get green.

## The health ladder

`game/health_ladder_test.go` runs worlds of rising complexity and checks
every important number against a bound. The bounds catch accidental damage
to the economy; they are signals, not laws. When a rung fails, find out
what moved and why: if a change broke something by accident, fix it; if
the economy now behaves differently on purpose and soundly, move the bound
and write why next to it.

## Conventions

- The engine is deterministic: the same scenario stepped the same number
  of times gives bit-identical state. Nothing in the economy is random;
  the game's random choices are hashes of the seed and stable keys (not the day, where a shifted day would re-roll
  every choice after it).
- No backwards compatibility for saves or old code paths: the game is in
  development.
- Writing (docs, comments, the economy page): say what things are. Stop
  writing what they are not, and what they were: when something changes
  (a mechanism, a measure, a result), describe it as it is now and drop
  the old account rather than setting the new one against it.
