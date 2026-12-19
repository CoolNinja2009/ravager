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

// TestNetworkFindsUnknownFolder checks gate 3 with the embedded models: a cache folder of an app that no rule
// knows becomes a review candidate with the category unknown, and explain (and thus clean) finds the same item.
func TestNetworkFindsUnknownFolder(t *testing.T) {
	f := build(t)
	var place string
	for _, p := range f.Env.Folders(env.SetOrphan) {
		if p != "" {
			place = p
			break
		}
	}
	dir := filepath.Join(place, "Fooviewer", "TileStore", "blobs")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"data_0", "data_1", "data_2", "data_3", "index", "f_000a1b", "f_000a1c", "f_000a1d", "f_00b2e7"} {
		if err := os.WriteFile(filepath.Join(dir, n), make([]byte, 5000), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// A settings folder of the same app is not removable.
	cfg := filepath.Join(place, "Fooviewer", "Settings")
	os.MkdirAll(cfg, 0o755)
	os.WriteFile(filepath.Join(cfg, "settings.json"), []byte("{}"), 0o644)
	r := embedded(t)
	res := runScan(t, f, f.Env, Options{}, withRanker(r))
	rel, _ := filepath.Rel(f.Root, filepath.Join(place, "Fooviewer", "TileStore"))
	c, ok := res.cands[filepath.ToSlash(rel)]
	if !ok {
		t.Fatalf("the network did not find %s; candidates %v", rel, keys(res.cands))
	}
	if c.Rule != "network" || c.Group != "review" || c.Category != "unknown" || c.App != "Fooviewer" ||
		!has(c.Reasons, "class:cache") {
		t.Fatalf("candidate %+v", c)
	}
	for p, c := range res.cands {
		if strings.Contains(p, "Settings") {
			t.Errorf("the settings folder is a candidate: %+v", c)
		}
	}
	eng := newEngine(t, f.Env, nil)
	eng.Ranker = r
	ex := eng.Explain(context.Background(), filepath.Join(place, "Fooviewer", "TileStore"))
	if !ex.Candidate || ex.Item.Rule != "network" || ex.Item.Group != "review" {
		t.Fatalf("explain: %+v", ex)
	}
	// Without the models there is no network detector.
	if res := runScan(t, f, f.Env, Options{}, nil); len(res.cands) == 0 {
		t.Fatal("no candidates")
	} else if _, ok := res.cands[filepath.ToSlash(rel)]; ok {
		t.Fatal("the network detector ran without a model")
	}
}
