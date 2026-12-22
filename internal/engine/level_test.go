package engine

import (
	"testing"

	"ravager/internal/out"
	"ravager/internal/rules"
)

// wantLevel is the level that the pack gives to a candidate of a rule, a detector or a built-in detector.
func wantLevel(t *testing.T, e *Engine, rule, category string) string {
	t.Helper()
	for _, r := range e.Pack.Rules {
		if r.ID == rule {
			return r.EffectiveLevel()
		}
	}
	for _, d := range e.Pack.Projects {
		if d.ID == rule {
			return d.EffectiveLevel()
		}
	}
	return rules.DefaultLevel(category)
}

// hasSurface tells if the pack has a rule of the level surface with a path on the system of the engine. The pack has
// none for macOS, so the level surface is empty there.
func hasSurface(e *Engine) bool {
	for _, r := range e.Pack.Rules {
		if len(r.Patterns) > 0 && r.EffectiveLevel() == "surface" {
			return true
		}
	}
	return false
}

func TestCandidatesHaveALevelAndTheFlagFilters(t *testing.T) {
	f := build(t)
	all := runScan(t, f, f.Env, Options{}, nil)
	if len(all.cands) == 0 {
		t.Fatal("no candidates")
	}
	eng := newEngine(t, f.Env, out.Discard{})
	seen := map[string]bool{}
	for p, c := range all.cands {
		if want := wantLevel(t, eng, c.Rule, c.Category); c.Level != want {
			t.Errorf("%s: level %q, want %q", p, c.Level, want)
		}
		seen[c.Level] = true
	}
	surfaceRules := hasSurface(eng)
	if seen["surface"] != surfaceRules || !seen["deep"] {
		t.Errorf("the fixture should have deep items, and surface items only when a rule gives them (%v), has %v", surfaceRules, seen)
	}
	// The group never depends on the level.
	prev := 0
	for _, lv := range rules.Levels {
		res := runScan(t, f, f.Env, Options{Level: lv}, nil)
		n := 0
		var safe, review int64
		for p, c := range res.cands {
			n++
			if rules.LevelRank(c.Level) > rules.LevelRank(lv) {
				t.Errorf("--level %s gave %s with level %s", lv, p, c.Level)
			}
			if a, ok := all.cands[p]; !ok || a.Group != c.Group {
				t.Errorf("%s: the group changed with the level", p)
			}
			if c.Group == "safe" {
				safe += c.Size
			} else {
				review += c.Size
			}
		}
		if n < prev {
			t.Errorf("--level %s gave %d items, fewer than the level before (%d)", lv, n, prev)
		}
		prev = n
		if res.sum.Candidates != n || res.sum.BytesSafe != safe || res.sum.BytesReview != review {
			t.Errorf("--level %s: totals %+v do not match the %d output items", lv, res.sum, n)
		}
		last := res.lines[len(res.lines)-1]
		if last["type"] != "done" || int(last["candidates"].(float64)) != n {
			t.Errorf("--level %s: done line %v", lv, last)
		}
	}
	if prev != len(all.cands) {
		t.Errorf("--level all gave %d items, no level gave %d", prev, len(all.cands))
	}
	surface := runScan(t, f, f.Env, Options{Level: "surface"}, nil)
	if (len(surface.cands) > 0) != surfaceRules || len(surface.cands) >= len(all.cands) {
		t.Errorf("--level surface gave %d of %d items", len(surface.cands), len(all.cands))
	}
}
