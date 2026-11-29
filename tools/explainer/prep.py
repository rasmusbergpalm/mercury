import csv, json, sys, collections
S = sys.argv[1]  # the experiments' results (experiments/data)
OUT = sys.argv[2]  # where the page's data goes
out = {}
# transport sweep
rows = list(csv.DictReader(open(f"{S}/sweep/sweep.csv")))
out["sweep"] = [{k: float(r[k]) for k in ("cost", "living", "people", "transportJobs", "gdpHead", "gdpHeadWithTransport", "priceGap")} for r in rows]
# map: tiles, prices and flows at x1
tiles = {}
prices = collections.defaultdict(dict)
made = collections.defaultdict(dict)
for r in csv.DictReader(open(f"{S}/sweep/map-prices.csv")):
    t = int(r["tile"])
    tiles[t] = {"id": t, "name": r["name"], "row": int(r["row"]), "col": int(r["col"]), "terrain": r["terrain"], "coastal": r["coastal"] == "true"}
    if r["active"] == "true":
        prices[r["good"]][t] = round(float(r["price"]), 3)
    made[r["good"]][t] = float(r["made"])
flows = collections.defaultdict(list)
for r in csv.DictReader(open(f"{S}/sweep/map-flows.csv")):
    q = float(r["shipped"])
    if q > 0.002:
        flows[r["good"]].append([int(r["from"]), int(r["to"]), round(q, 4)])
# goods worth showing: traded a lot, with prices in most tiles
vol = {g: sum(f[2] for f in fl) for g, fl in flows.items()}
goods = [g for g in sorted(vol, key=lambda g: -vol[g]) if len(prices[g]) >= 20][:10]
out["map"] = {"tiles": [tiles[i] for i in sorted(tiles)], "goods": goods,
              "prices": {g: prices[g] for g in goods}, "flows": {g: flows[g] for g in goods},
              "made": {g: {t: round(v, 3) for t, v in made[g].items() if v > 0} for g in goods}}
# tiles after five years
td = json.load(open(f"{S}/tiles.json"))
out["tiles"] = [{"id": t["ID"], "people": round(t["People"], 1), "wage": round(t["Wage"], 3), "utility": round(t["Utility"], 3),
                 "growth": round(t["Growth"], 5),
                 "land": round(t["Land"], 3), "housing": round(t["Housing"], 3),
                 "landHouses": round(t["LandHouses"], 3), "landOther": round(t["LandOther"], 3),
                 "firms": [{"name": f["Name"], "method": f["Method"], "good": f["Good"], "sector": f["Sector"],
                            "labor": round(f["Labor"], 2), "va": round(f["ValueAdded"], 2), "levels": f["Levels"]}
                           for f in t["Firms"] if f["Labor"] > 0.05][:8]} for t in td]
# migration shock
sh = json.load(open(f"{S}/shock.json"))
s, c, h = sh["shocked"], sh["control"], sh["hops"]
rings = sorted(set(h))
months = s["Months"]
out["shock"] = {"tile": sh["tile"], "shockMonth": sh["shockMonth"], "months": months, "hops": h,
                "rings": {str(k): [round(sum(s["People"][i][m] - c["People"][i][m] for i in range(len(h)) if h[i] == k), 2) for m in range(len(months))] for k in rings},
                "ringSize": {str(k): sum(1 for x in h if x == k) for k in rings},
                "utilShock": [round(x, 3) for x in s["Utility"][sh["tile"]]],
                "utilControl": [round(x, 3) for x in c["Utility"][sh["tile"]]],
                "utilNeighbours": [round(sum(s["Utility"][i][m] for i in range(len(h)) if h[i] == 1) / sum(1 for x in h if x == 1), 3) for m in range(len(months))],
                "final": [round(s["People"][i][-1] - c["People"][i][-1], 1) for i in range(len(h))],
                "peopleTile": [round(x, 1) for x in s["People"][sh["tile"]]], "peopleTileControl": [round(x, 1) for x in c["People"][sh["tile"]]]}
# production functions
rc = json.load(open(f"{S}/recipes.json"))
keep = ["Farm", "Potato farm", "Iron mine", "Coal mine", "Forestry", "Mill", "Smelter", "Tailor", "Transport", "Toolmaker", "Brewery"]
out["firms"] = [f for f in rc["firms"] if f["Name"] in keep]
out["growth"] = rc["growth"]
out["migration"] = rc["migration"]
# trade routes: each route's landed cost against its destination price, and
# the busiest routes' first year
rt = json.load(open(f"{S}/routes.json"))
busy = [r for r in rt["routes"] if r["Shipped"] > 0.01 and r["Landed"] > 0]
# (a market where the good never changes hands keeps its starting price of 1: not a price)
idle = [r for r in rt["routes"] if r["Shipped"] < 1e-4 and r["Landed"] > 0 and r["Dest"] > 0 and abs(r["Dest"] - 1) > 1e-6]
idle = idle[:: max(1, len(idle) // 500)]  # a sample: there are thousands
out["routes"] = {"busy": [[round(r["Landed"], 3), round(r["Dest"], 3)] for r in busy],
                 "idle": [[round(r["Landed"], 3), round(r["Dest"], 3)] for r in idle],
                 "everyDays": rt["everyDays"],
                 "converging": [{"good": c["Route"]["Good"], "from": c["Route"]["From"], "to": c["Route"]["To"],
                                 "ratio": [round(a / b, 4) for a, b in zip(c["Path"]["Dest"], c["Path"]["Landed"])]} for c in rt["converging"]]}
# the Alchian-Allen runs: every good's place, and the goods moved by their bulk
aa = json.load(open(f"{S}/aa.json"))
pt = lambda g: {"good": g["Good"], "bulk": g["Bulk"], "vpb": round(g["Price"] / g["Bulk"], 3), "hops": round(g["HopsPerUnit"], 4)}
out["aa"] = {"base": [pt(g) for g in aa["base"]], "moves": {k: [pt(g) for g in v] for k, v in aa["moves"].items()}}
# substitution: the potato blight
bl = json.load(open(f"{S}/blight.json"))
out["blight"] = {"day": bl["blightDay"], "sigma": bl["sigma"],
                 "runs": {k: {kk: [round(x, 4) for x in vv] for kk, vv in v.items()} for k, v in (("blight", bl["blight"]), ("control", bl["control"]))}}
# evening out: the struck tile against its neighbours, with and without migration
def even(run):
    r = sh[run]
    nb = [i for i, x in enumerate(sh["hops"]) if x == 1]
    t = sh["tile"]
    avg = lambda key, m: sum(r[key][i][m] for i in nb) / len(nb)
    n = len(r["Months"])
    return {"gap": [round(r["Utility"][t][m] / avg("Utility", m) - 1, 4) for m in range(n)],
            "wage": [round(r["Wage"][t][m] / avg("Wage", m), 4) for m in range(n)],
            "prices": [round(r["Prices"][t][m] / avg("Prices", m), 4) for m in range(n)],
            "people": [round(r["People"][t][m], 1) for m in range(n)]}
out["even"] = {"move": even("shocked"), "stay": even("shockedStill"), "control": even("control")}
# trade across transport costs: wages and specialisation, and each tile's farm share
tr = json.load(open(f"{S}/trade.json"))["runs"]
out["trade"] = [{"cost": r["Cost"], "migration": r["Migration"], "wageSpread": round(r["WageSpread"], 4),
                 "spec": round(r["Specialisation"], 4), "farm": [round(x, 4) for x in r["FarmShare"]]} for r in tr]
# Engel's law: each tile's share of spending on basic needs against its income a head
en = json.load(open(f"{S}/engel.json"))
out["engel"] = [{"tile": int(r["Day"]), "basic": round(r["BasicShare"], 4), "income": round(r["IncomeHead"], 3)} for r in en["tiles"]]
# a coal boom: the boom tile at each dose of coal, with and without migration
bo = json.load(open(f"{S}/boom.json"))["runs"]
# (the carters hauling the tile's coal away count as coal work, not services)
for r in bo:
    r["CoalAll"], r["OtherService"] = r["Coal"] + r["Haul"], r["Service"] - r["Haul"]
out["boom"] = [{k: (round(v, 3) if isinstance(v, float) else v) for k, v in r.items()} for r in bo]
# a corridor across the map: the trade over each link and each tile's people, on the map as it is
# (cheap coasts) and with the route instead
co = json.load(open(f"{S}/corridor.json"))
run = {r["Name"]: r for r in co["runs"]}
out["corridor"] = {"route": co["route"],
                   "trade": {k: [[int(a), int(b), round(v, 2)] for a, b, v in run[k]["Trade"]] for k in run},
                   "people": {k: [round(x, 1) for x in run[k]["People"]] for k in run}}
# merchants trading with their neighbours only, against a route between every two tiles
relays = json.load(open(f"{S}/relays.json"))
out["relays"] = [{k: (round(v, 5) if isinstance(v, float) else v) for k, v in r.items() if k != "Prices"} for r in relays]
# every tile's price of every good at the usual cost of carriage, both ways
usual = {r["Every"]: r["Prices"] for r in relays if r["Cost"] == 1}
out["relayPrices"] = [[round(a, 4), round(b, 4)] for ra, rb in zip(usual[False], usual[True]) for a, b in zip(ra, rb) if a > 0 and b > 0 and not (abs(a - 1) < 1e-9 and abs(b - 1) < 1e-9)]  # (a good nobody makes yet keeps its starting price)

# a boomtown and its twin
bt = json.load(open(f"{S}/boomtown.json"))
out["boomtown"] = {"tile": bt["tile"], **{run: {k: [round(x, 4) for x in v] for k, v in bt[run].items()} for run in ("control", "built")}}
# money: the quantity theory and Hume's price-specie flow
mo = json.load(open(f"{S}/money.json"))
r3 = lambda xs: [round(x, 4) for x in xs] if xs else xs
out["money"] = {"humeTile": mo["humeTile"], "runs": [{"factor": r["Factor"], "tile": r["Tile"], "months": r["Months"],
                 "prices": r3(r["Prices"]), "wage": r3(r["Wage"]), "real": r3(r["Real"]), "money": r3(r["Money"]),
                 "tilePrices": r3(r.get("TilePrices")), "tileMoney": r3(r.get("TileMoney")), "nearPrices": r3(r.get("NearPrices"))}
                for r in mo["runs"]]}
# the Corn Laws
cl = json.load(open(f"{S}/cornlaws.json"))
out["cornlaws"] = {"britain": cl["britain"], "runs": [{k: (round(v, 4) if isinstance(v, float) else v) for k, v in r.items()} for r in cl["runs"]]}
# a hard Brexit
bx = json.load(open(f"{S}/brexit.json"))
r4 = lambda xs: [round(x, 4) for x in xs]
out["brexit"] = {"britain": bx["britain"], "runs": {r["Name"]: {"months": r["Months"],
                 "britain": {k: r4(v) for k, v in r["Britain"].items()}, "continent": {k: r4(v) for k, v in r["Continent"].items()},
                 "trade": r4(r["Trade"]), "jobs": {k: round(v, 2) for k, v in r["Jobs"].items()}} for r in bx["runs"]}}
# every price and wage doubled overnight, the money unchanged
db = json.load(open(f"{S}/doubling.json"))
out["doubling"] = {k: [round(x, 4) for x in v] for k, v in db.items()}
# people spend twice as fast
vl = json.load(open(f"{S}/velocity.json"))
out["velocity"] = {k: [round(x, 4) for x in v] for k, v in vl.items()}
# every firm twice as productive
pr = json.load(open(f"{S}/productivity.json"))
out["productivity"] = {k: [round(x, 4) for x in v] for k, v in pr.items()}
# a monopoly brewer
mn = json.load(open(f"{S}/monopoly.json"))
out["monopoly"] = {"tile": mn["tile"], "elasticity": mn["elasticity"], "runs": [{k: (round(v, 5) if isinstance(v, float) else v) for k, v in r.items()} for r in mn["runs"]]}
# another economy: star lanes, and riots on the one aether world
sl = json.load(open(f"{S}/starlanes.json"))
r3 = lambda xs: [round(x, 3) for x in xs]
out["starlanes"] = {k: sl[k] for k in ("systems", "lanes", "start", "riotFrom", "riotTo", "riot", "peopleUnit")}
for run in ("control", "riots"):
    out["starlanes"][run] = {k: ([r3(x) for x in v] if k != "Output" else r3(v)) for k, v in sl[run].items()}
# The page's sentences that aren't filled in from the data: each is checked
# against it here, so that a change to the economy that breaks one stops the
# build instead of leaving the page saying what is no longer so.
def claim(ok, sentence):
    if not ok:
        raise SystemExit(f"economy.html no longer holds: {sentence}")

sw = sorted(out["sweep"], key=lambda r: r["cost"])
by_cost = {}
for r in sw:
    by_cost.setdefault(r["cost"], []).append(r)
mean = lambda c, k: sum(r[k] for r in by_cost[c]) / len(by_cost[c])
costs = sorted(by_cost)
jobs = [mean(c, "transportJobs") for c in costs[:-1]]  # (the last is autarky)
peak = jobs.index(max(jobs))
claim(0 < peak < len(jobs) - 1, "transport's share of workers first rises with its cost, then falls (Plate X's hump)")
claim(mean(costs[-1], "priceGap") < max(mean(c, "priceGap") for c in costs[:-1]),
      "the price gap narrows again near autarky")
spec = [r for r in out["trade"] if not r["migration"]]
spec.sort(key=lambda r: r["cost"])
lo = min(range(len(spec) - 1), key=lambda i: spec[i]["spec"])
claim(0 < lo < len(spec) - 2 and max(r["spec"] for r in spec[lo + 1:-1]) > spec[lo]["spec"],
      "Krugman's index falls as carriage gets dear, then rises a little near autarky")
coal = sorted((r for r in out["boom"] if not r["Migration"]), key=lambda r: r["Boom"])
c0 = coal[0]["Coal"] + coal[0]["Haul"]
gain = [(r["Boom"], (r["Coal"] + r["Haul"]) / c0) for r in coal]
top = max(gain, key=lambda x: x[1])[0]
claim(3 <= top <= 6 and gain[-1][1] <= max(g for _, g in gain), "the coal boom levels off beyond about four times")
rank = lambda key: sorted(out["aa"]["base"], key=lambda g: -g[key]).index(next(g for g in out["aa"]["base"] if g["good"] == "tea"))
claim(rank("vpb") <= 2 and rank("hops") <= 2, "tea is among the goods worth the most for their bulk, and already travels about as far as any")
for c in sorted({r["Cost"] for r in out["relays"]}):
    nb, ev = [next(r for r in out["relays"] if r["Cost"] == c and r["Every"] == e) for e in (False, True)]
    claim(abs(ev["Living"] / nb["Living"] - 1) < 0.01 and abs(ev["PriceGap"] / nb["PriceGap"] - 1) < 0.1 and abs(ev["Delivered"] / nb["Delivered"] - 1) < 0.05 and ev["Trade"] < nb["Trade"],
          "a route between every two tiles changes living standards, price gaps and the trade delivered little, and trade along the routes falls")
by_people = sorted(out["tiles"], key=lambda t: t["people"])
fifth = max(1, round(len(by_people) / 5))
claim(sum(t["land"] for t in by_people[-fifth:]) > 2 * sum(t["land"] for t in by_people[:fifth]), "crowded tiles have dear land")

json.dump(out, open(OUT, "w"), separators=(",", ":"))
print(f"{len(json.dumps(out))} bytes of data; goods {goods}")
