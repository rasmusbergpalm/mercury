// Package experiments runs the economy's experiments: the runs behind the
// economy page (experiments/page), each a textbook result tested on
// the economy alone, with no nations (no state, armies, roads or new
// technology) and no population growth (a growing population moves
// everything, and the experiments compare like with like).
//
// Each experiment writes its results to data/<name>.json (and the
// transport sweep to data/sweep/), which experiments/page/build.sh turns
// into the page. Each has its own go generate target, so one can be rerun
// without the rest:
//
//	go generate ./experiments                  # every experiment
//	go generate -run corridor ./experiments    # one
//
// An experiment can also record its runs' whole economy as it goes, a
// snapshot every so many days, to read out afterwards whatever it didn't
// measure (see Out.Recorder):
//
//	go run ./experiments/run -out /tmp/money -record 30 money
//
// Most runs first settle the map for Settle years (owners build up their
// firms and people sort themselves between tiles), then run their
// experiment for Years more. The settled map is computed once per
// experiment and every run restores its own copy (engine.Snapshot).
package experiments

import (
	"compress/gzip"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"

	. "github.com/rasmusbergpalm/mercury/engine"
	"github.com/rasmusbergpalm/mercury/examples/europe1820"
)

// The runs settle for Settle years before each experiment, which then
// runs Years.
const (
	Settle = 15
	Years  = 5
)

// TicksPerYear: the economy counts ticks, and the 1820 economy's tick is a
// day.
const TicksPerYear = 365.0

var (
	days   = int(TicksPerYear)
	settle = Settle * days // the day each experiment starts
	end    = settle + Years*days
)

// An Experiment is one of the economy page's experiments.
type Experiment struct {
	Name, About string
	Run         func(o *Out)
}

var all = map[string]Experiment{}

func register(e Experiment) { all[e.Name] = e }

// Names lists the experiments.
func Names() []string {
	var out []string
	for n := range all {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// Run runs the named experiment, writing its results into dir. With every
// above 0 its runs also record the economy every that many days (see
// Out.Recorder).
func Run(name, dir string, every int) error {
	e, ok := all[name]
	if !ok {
		return fmt.Errorf("no experiment %q (there are %v)", name, Names())
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	e.Run(&Out{Dir: dir, Every: every, experiment: name})
	return nil
}

// Out is where an experiment writes its results.
type Out struct {
	Dir        string
	Every      int // record the economy every this many days (0: not at all)
	experiment string
}

// Recorder records a run's economy, if the experiment was asked to:
// call it every day, and it writes a snapshot of the whole economy
// (engine.Snapshot) every o.Every days, one JSON line each, to
// records/<experiment>-<run>.jsonl.gz. Every number about every tile,
// firm, market and route is in each line, to read out afterwards whatever
// the experiment didn't. A line is about 1 MB on the classic map (a
// quarter of it compressed): a day a line, five years would take some
// 450 MB, so record every month or so unless the days matter. The
// returned close must be called once the run is done.
func (o *Out) Recorder(run string) (record func(w *Economy), close func()) {
	if o.Every <= 0 {
		return func(*Economy) {}, func() {}
	}
	dir := filepath.Join(o.Dir, "records")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		panic(err)
	}
	f, err := os.Create(filepath.Join(dir, o.experiment+"-"+run+".jsonl.gz"))
	if err != nil {
		panic(err)
	}
	z := gzip.NewWriter(f)
	enc := json.NewEncoder(z)
	record = func(w *Economy) {
		if w.Tick%o.Every == 0 {
			if err := enc.Encode(w.Snapshot()); err != nil {
				panic(err)
			}
		}
	}
	close = func() {
		if err := z.Close(); err != nil {
			panic(err)
		}
		if err := f.Close(); err != nil {
			panic(err)
		}
	}
	return record, close
}

// Write writes v as JSON to the file name.
func (o *Out) Write(name string, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	if err := os.WriteFile(filepath.Join(o.Dir, name), b, 0o644); err != nil {
		panic(err)
	}
	fmt.Println("wrote", filepath.Join(o.Dir, name))
}

// The experiments run on Europe around 1820 (examples/europe1820), on its
// example map with its names.
var theMap = func() *europe1820.HexMap {
	m, err := europe1820.NewHexMap(europe1820.Map, europe1820.Names)
	if err != nil {
		panic(err)
	}
	return m
}()

// rowOf and colOf are a tile's cell on the map, terrainOf its land's
// terrain, and coastalOf whether it is by the sea (or the map's edge).
func rowOf(r *Region) int        { return theMap.Cells[r.ID][0] }
func colOf(r *Region) int        { return theMap.Cells[r.ID][1] }
func terrainOf(r *Region) string { return theMap.Terrain[r.ID] }
func coastalOf(r *Region) bool   { return theMap.Coastal[r.ID] }

// Europe 1820's catalog, and the names from it the experiments use (all
// but starlanes, which runs an economy of its own).
var (
	cat        = europe1820.Catalog
	G          = cat.G
	Goods      = cat.Goods
	NumGoods   = cat.NumGoods
	Tradable   = cat.Tradable
	Transport  = cat.Transport
	Needs      = cat.Needs
	Composites = cat.Composites
)

// worldAt is the full world on the map at a transport cost, with owners
// investing and people free to move, and no population growth.
func worldAt(cost float64) *Economy {
	w, err := theMap.Economy(cost)
	if err != nil {
		panic(err)
	}
	w.Migration, w.Investment, w.Demography = true, true, false
	return w
}

// world is the map at the normal cost of transport.
func world() *Economy { return worldAt(1) }

var (
	settledMu    sync.Mutex
	settledSnaps = map[float64]*Snapshot{}
	settledOnces = map[float64]*sync.Once{}
)

// settled is a copy of the map settled for Settle years.
func settled() *Economy { return settledAt(1) }

// settledAt is a copy of the map at a cost of transport, settled for Settle
// years (computed once for each cost).
func settledAt(cost float64) *Economy {
	settledMu.Lock()
	once := settledOnces[cost]
	if once == nil {
		once = &sync.Once{}
		settledOnces[cost] = once
	}
	settledMu.Unlock()
	once.Do(func() {
		w := worldAt(cost)
		for d := 0; d < settle; d++ {
			w.Step()
		}
		settledMu.Lock()
		settledSnaps[cost] = w.Snapshot()
		settledMu.Unlock()
	})
	settledMu.Lock()
	s := settledSnaps[cost]
	settledMu.Unlock()
	w, err := Restore(s)
	if err != nil {
		panic(err)
	}
	return w
}

// withSpoilage runs f with a good's spoilage set to s: its stock and its
// shipments keep as well as that (0: not at all lost). The maps settled
// before and after are the usual ones, settled afresh.
func withSpoilage(good string, s float64, f func()) {
	g := G(good)
	was := Goods[g].Spoilage
	reset := func() {
		settledMu.Lock()
		settledSnaps, settledOnces = map[float64]*Snapshot{}, map[float64]*sync.Once{}
		settledMu.Unlock()
	}
	Goods[g].Spoilage = s
	reset()
	defer func() {
		Goods[g].Spoilage = was
		reset()
	}()
	f()
}

// parallel runs the jobs four at a time.
func parallel(jobs ...func()) {
	var wg sync.WaitGroup
	sem := make(chan struct{}, 4)
	for _, j := range jobs {
		wg.Add(1)
		go func(j func()) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			j()
		}(j)
	}
	wg.Wait()
}

// basics are the goods that meet basic needs: what living costs.
func basics() []GoodID {
	var out []GoodID
	for _, nd := range Needs {
		if nd.Tier == Basic {
			out = append(out, nd.Goods...)
		}
	}
	return out
}

// hopsFrom is every tile's distance in hops from tile.
func hopsFrom(w *Economy, tile int) []int {
	dist := make([]int, len(w.Regions))
	for i := range dist {
		dist[i] = -1
	}
	dist[tile] = 0
	q := []int{tile}
	for len(q) > 0 {
		x := q[0]
		q = q[1:]
		for _, nb := range w.Adjacent(x) {
			if dist[nb[0]] < 0 {
				dist[nb[0]] = dist[x] + 1
				q = append(q, nb[0])
			}
		}
	}
	return dist
}

// windfall makes a tile's firms k times as productive, those for which
// which says so (nil: all of them), as a find or an invention would. Its
// land is as it was: no windfall makes more of it.
func windfall(r *Region, k float64, which func(*Firm) bool) {
	for _, f := range r.Firms {
		if f.Fixed || (which != nil && !which(f)) {
			continue
		}
		for _, m := range f.Methods {
			m.TFP *= k
		}
	}
}
