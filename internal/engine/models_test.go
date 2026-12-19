package engine

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ravager/internal/env"
	"ravager/internal/rank"
	"ravager/tools/mkfixture/fixture"
)

// fakeRanker gives the same answer for each folder.
type fakeRanker struct {
	safe  float64
	probs []float64
}

func (f fakeRanker) Models() string { return "fake" }

func (f fakeRanker) Rank(rank.Input) rank.Result {
	return rank.Result{Probs: f.probs, Class: "cache", Safe: f.safe, Want: 1, Reasons: []string{"model:p_cache:+"}}
}

// hostile says that each folder is a cache and safe: the worst model for the gates.
var hostile = fakeRanker{safe: 1, probs: []float64{1, 0, 0, 0, 0, 0, 0, 0, 0}}

// doubter says that no folder is safe.
var doubter = fakeRanker{safe: 0, probs: []float64{0, 0, 0, 0, 0, 1, 0, 0, 0}}

func embedded(t *testing.T) Ranker {
	t.Helper()
	r, err := rank.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func withRanker(r Ranker) func(*Engine) { return func(e *Engine) { e.Ranker = r } }

// TestModelsNeverMakeSafe is the test of section 9.3: whatever a model says, an item is safe only when its rule
// or detector makes it safe without the models; a find of the network is always review with the category
// unknown; and the Protected check runs after the models.
func TestModelsNeverMakeSafe(t *testing.T) {
	f := build(t)
	base := runScan(t, f, f.Env, Options{}, nil)
	if !strings.Contains(base.raw, `"models":"none"`) {
		t.Fatal("a scan without a ranker must say models none")
	}
	for name, r := range map[string]Ranker{"hostile": hostile, "doubter": doubter, "embedded": embedded(t)} {
		res := runScan(t, f, f.Env, Options{}, withRanker(r))
		if !strings.Contains(res.raw, `"models":"`+r.Models()+`"`) {
			t.Errorf("%s: the hello line does not name the models", name)
		}
		for p, c := range res.cands {
			if c.Group == "safe" {
				b, ok := base.cands[p]
				if !ok || b.Group != "safe" || b.Rule != c.Rule {
					t.Errorf("%s: %s is safe with the models, but not without them (%+v)", name, p, b)
				}
			}
			if c.Rule == "network" && (c.Group != "review" || c.Category != "unknown") {
				t.Errorf("%s: a find of the network is %s/%s", name, c.Group, c.Category)
			}
			if c.Rule != "network" {
				if _, ok := base.cands[p]; !ok {
					t.Errorf("%s: %s is a candidate only with the models (rule %s)", name, p, c.Rule)
				}
			}
		}
	}
	pf, err := fixture.BuildProtected(filepath.Join(t.TempDir(), "p"))
	if err != nil {
		t.Fatal(err)
	}
	for _, opts := range []Options{{}, {Paths: []string{pf.Root}}} {
		if res := runScan(t, pf, pf.Env, opts, withRanker(hostile)); len(res.cands) != 0 {
			t.Fatalf("a hostile model made Protected items candidates: %v", keys(res.cands))
		}
	}
}

// TestModelDoubt checks gate 2: a safe item with a score_safe of less than 0.5 becomes review with the reason
// model_doubt, except the folders of a rule with packages: true.
func TestModelDoubt(t *testing.T) {
	f := build(t)
	base := runScan(t, f, f.Env, Options{}, nil)
	res := runScan(t, f, f.Env, Options{}, withRanker(doubter))
	eng := newEngine(t, f.Env, nil)
	packages := map[string]bool{}
	for _, r := range eng.Pack.Rules {
		packages[r.ID] = r.Packages
	}
	n := 0
	for p, b := range base.cands {
		if b.Group != "safe" {
			continue
		}
		c := res.cands[p]
		doubt := has(c.Reasons, ReasonModelDoubt)
		switch {
		case packages[b.Rule]:
			if c.Group != "safe" || doubt {
				t.Errorf("%s (packages): %s %v", p, c.Group, c.Reasons)
			}
		case c.Group != "review" || !doubt:
			t.Errorf("%s: group %s reasons %v, want review with model_doubt", p, c.Group, c.Reasons)
		default:
			n++
		}
		if c.ScoreSafe != 0 {
			t.Errorf("%s: score_safe %v, the model said 0", p, c.ScoreSafe)
		}
	}
	if n == 0 {
		t.Fatal("no safe item of the fixture got model_doubt")
	}
}

// byName is a fake ranker that says "cache" for the folders with a name in the set, and "user_work" for the
// other folders. The tests of the network detector use it, so they do not depend on the trained model.
type byName map[string]bool

func (b byName) Models() string { return "byname" }

func (b byName) Rank(in rank.Input) rank.Result {
	if b[in.Segments[len(in.Segments)-1]] {
		return hostile.Rank(in)
	}
	return doubter.Rank(in)
}

func writeFiles(t *testing.T, dir string, names ...string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, n := range names {
		if err := os.WriteFile(filepath.Join(dir, n), make([]byte, 5000), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// TestNetworkFindsUnknownFolder checks gate 3: a folder of an app that no rule knows and that the network sees
// as a cache becomes a review candidate with the category unknown, and explain (and thus clean) finds the same
// item. The folder of an app is a candidate only when it has no sub folder, so the network never offers the
// settings of an app with its cache.
func TestNetworkFindsUnknownFolder(t *testing.T) {
	f := build(t)
	var place string
	for _, p := range f.Env.Folders(env.SetOrphan) {
		if p != "" {
			place = p
			break
		}
	}
	files := []string{"data_0", "data_1", "index", "f_000a1b", "f_000a1c"}
	// Fooviewer: a cache two levels below, and settings next to it.
	writeFiles(t, filepath.Join(place, "Fooviewer", "TileStore", "blobs"), files...)
	writeFiles(t, filepath.Join(place, "Fooviewer", "Settings"), "settings.json")
	// Barviewer: only files, all of a cache.
	writeFiles(t, filepath.Join(place, "Barviewer"), files...)
	// Bazviewer: the network sees the whole folder as a cache, but it has a sub folder with settings.
	writeFiles(t, filepath.Join(place, "Bazviewer"), files...)
	writeFiles(t, filepath.Join(place, "Bazviewer", "Settings"), "settings.json")
	r := byName{"TileStore": true, "Barviewer": true, "Bazviewer": true, "Fooviewer": true}
	res := runScan(t, f, f.Env, Options{}, withRanker(r))
	rel := func(p ...string) string {
		x, _ := filepath.Rel(f.Root, filepath.Join(append([]string{place}, p...)...))
		return filepath.ToSlash(x)
	}
	for _, want := range []struct{ path, app string }{{rel("Fooviewer", "TileStore"), "Fooviewer"}, {rel("Barviewer"), "Barviewer"}} {
		c, ok := res.cands[want.path]
		if !ok {
			t.Fatalf("the network did not find %s; candidates %v", want.path, keys(res.cands))
		}
		if c.Rule != "network" || c.Group != "review" || c.Category != "unknown" || c.App != want.app ||
			!has(c.Reasons, "class:cache") {
			t.Fatalf("candidate %+v", c)
		}
	}
	for _, not := range []string{rel("Fooviewer"), rel("Fooviewer", "Settings"), rel("Bazviewer"), rel("Bazviewer", "Settings")} {
		if c, ok := res.cands[not]; ok {
			t.Errorf("%s is a candidate: %+v", not, c)
		}
	}
	eng := newEngine(t, f.Env, nil)
	eng.Ranker = r
	ex := eng.Explain(context.Background(), filepath.Join(place, "Fooviewer", "TileStore"))
	if !ex.Candidate || ex.Item.Rule != "network" || ex.Item.Group != "review" {
		t.Fatalf("explain TileStore: %+v", ex)
	}
	if ex := eng.Explain(context.Background(), filepath.Join(place, "Bazviewer")); ex.Candidate {
		t.Fatalf("explain Bazviewer: %+v", ex.Item)
	}
	// Without the models there is no network detector.
	res = runScan(t, f, f.Env, Options{}, nil)
	for p, c := range res.cands {
		if c.Rule == "network" {
			t.Fatalf("the network detector ran without a model: %s", p)
		}
	}
	// The real model runs on the same fixture. Its finds are always review (TestModelsNeverMakeSafe checks more).
	res = runScan(t, f, f.Env, Options{}, withRanker(embedded(t)))
	for p, c := range res.cands {
		if c.Rule == "network" && c.Group != "review" {
			t.Fatalf("%s: %+v", p, c)
		}
	}
}
