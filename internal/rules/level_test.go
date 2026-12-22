package rules

import (
	"ravager/internal/protect"
	"strings"
	"testing"
)

func TestBadLevelIsALoadError(t *testing.T) {
	l, _ := loader(t)
	rule := func(level string) string {
		y := "rules:\n  - id: a-rule\n    app: App\n    category: shader\n    group: safe\n    regenerable: true\n    paths:\n      windows: ['%LOCALAPPDATA%\\x']\n"
		if level != "" {
			y += "    level: " + level + "\n"
		}
		return y
	}
	for _, ok := range []string{"", "surface", "mid", "deep", "extreme", "all"} {
		if _, err := l.Parse([]byte(rule(ok)), false); err != nil {
			t.Errorf("level %q: %v", ok, err)
		}
	}
	for _, bad := range []string{"huge", "Surface", "0"} {
		if _, err := l.Parse([]byte(rule(bad)), false); err == nil || !strings.Contains(err.Error(), "unknown level") {
			t.Errorf("rule level %q: %v", bad, err)
		}
	}
	proj := "projects:\n  - id: p\n    marker: a.txt\n    dirs: [x]\n    category: build\n    level: huge\n"
	if _, err := l.Parse([]byte(proj), false); err == nil || !strings.Contains(err.Error(), "unknown level") {
		t.Errorf("detector level: %v", err)
	}
}

func TestDefaultLevelByCategory(t *testing.T) {
	want := map[string]string{
		"shader": "surface", "appcache": "surface", "pkgcache": "mid", "leftover": "mid", "build": "deep",
		"ai": "extreme", "orphan": "extreme", "stale": "extreme", "unknown": "all", "other": "all",
	}
	for cat, lv := range want {
		if got := DefaultLevel(cat); got != lv {
			t.Errorf("category %s: level %s, want %s", cat, got, lv)
		}
	}
	for _, c := range Categories {
		if LevelRank(DefaultLevel(c)) < 0 {
			t.Errorf("category %s has no valid default level", c)
		}
	}
	if (&Rule{Category: "build", Level: "extreme"}).EffectiveLevel() != "extreme" || (&Rule{Category: "build"}).EffectiveLevel() != "deep" {
		t.Error("EffectiveLevel does not use the key before the default")
	}
	if !(LevelRank("surface") < LevelRank("mid") && LevelRank("mid") < LevelRank("deep") &&
		LevelRank("deep") < LevelRank("extreme") && LevelRank("extreme") < LevelRank("all")) {
		t.Error("the order of the levels is wrong")
	}
}

func TestPackLevelsAreSet(t *testing.T) {
	f := fullEnv(t)
	p, err := Loader{Env: f, Guard: protect.New(f)}.LoadEmbedded()
	if err != nil {
		t.Skip("covered by TestEmbeddedPackLoads")
	}
	for _, d := range p.Projects {
		if d.ID == "python-env" && d.EffectiveLevel() != "extreme" {
			t.Errorf("python-env has level %s", d.EffectiveLevel())
		}
	}
	for _, r := range p.Rules {
		if r.Level != "" && LevelOf(r.Level, r.Category) == DefaultLevel(r.Category) {
			t.Errorf("rule %s repeats the default level", r.ID)
		}
		if r.ID == "maven-repository" && r.EffectiveLevel() != "extreme" {
			t.Errorf("maven-repository has level %s", r.EffectiveLevel())
		}
	}
}
