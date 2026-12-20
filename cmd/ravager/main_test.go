package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ravager/internal/env"
	"ravager/internal/protect"
	"ravager/internal/rules"
	"ravager/tools/mkfixture/fixture"
)

func runCmd(t *testing.T, e env.Env, args ...string) (int, string, string) {
	t.Helper()
	var o, er bytes.Buffer
	code := run(context.Background(), args, noStdin{t}, &o, &er, e)
	return code, o.String(), er.String()
}

// noStdin is a standard input that fails the test when a command reads it.
type noStdin struct{ t *testing.T }

func (n noStdin) Read([]byte) (int, error) {
	n.t.Error("the command read standard input")
	return 0, io.EOF
}

// fakeProfile makes the fake profile of the host in a temporary folder. The links in the path are resolved,
// because the exact reader of macOS and Linux refuses a link in the path of a folder (/var on macOS).
func fakeProfile(t *testing.T) *env.Fake {
	t.Helper()
	f := env.NewFake(fixture.Resolve(t.TempDir()))
	// These tests use the fixed table of scores (DESIGN.md section 9). models_test.go has the tests with the
	// models.
	f.Vars["RAVAGER_MODELS"] = "none"
	kinds := []env.Known{env.Home, env.Documents, env.Cache, env.Config, env.Data}
	if f.OS() == env.Windows {
		kinds = []env.Known{env.Home, env.AppData, env.LocalAppData, env.Documents}
	}
	for _, k := range kinds {
		if err := os.MkdirAll(f.Folder(k), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return f
}

// hostRules names rules of the host for the tests: a safe rule (with the category of its folder) and a review
// rule. Windows uses the shader cache of DirectX and the crash dumps, as before.
func hostRules(f *env.Fake) (safe, category, review string) {
	if f.OS() == env.Windows {
		return "d3d-shader-cache", "shader", "crash-dumps"
	}
	return "go-build-cache", "pkgcache", "go-module-cache"
}

// rulePath gives the first path of a rule of the pack, for the system of the fake profile.
func rulePath(t *testing.T, f *env.Fake, id string) string {
	t.Helper()
	l := rules.Loader{Env: f, Guard: protect.New(f)}
	p, err := l.LoadEmbedded()
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range p.Rules {
		if r.ID == id && len(r.Patterns) > 0 {
			return r.Patterns[0]
		}
	}
	t.Fatalf("the rule %s has no path on %s", id, f.OS())
	return ""
}

// safeFolder makes the folder of the safe rule of the host with one file, and gives its path.
func safeFolder(t *testing.T, f *env.Fake) string {
	t.Helper()
	id, _, _ := hostRules(f)
	dir := rulePath(t, f, id)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "a"), make([]byte, 100), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestUsageErrors(t *testing.T) {
	f := fakeProfile(t)
	for _, a := range [][]string{{}, {"nope"}, {"scan", "--bogus"}, {"scan", "--category", "x"}, {"scan", "--min-size", "abc"}, {"explain"}, {"scan", "x", "--all-drives"}} {
		if code, _, _ := runCmd(t, f, a...); code != 1 {
			t.Errorf("%v: code %d", a, code)
		}
	}
}

func TestVersionAndRules(t *testing.T) {
	f := fakeProfile(t)
	code, o, _ := runCmd(t, f, "version")
	if code != 0 || !strings.Contains(o, "models none") || !strings.Contains(o, "rules 2026.12.6") {
		t.Fatalf("%d %q", code, o)
	}
	code, o, _ = runCmd(t, f, "rules", "--json")
	lines := strings.Split(strings.TrimSpace(o), "\n")
	if code != 0 || len(lines) < 18 {
		t.Fatalf("%d lines %d", code, len(lines))
	}
	for _, l := range lines {
		var m map[string]any
		if err := json.Unmarshal([]byte(l), &m); err != nil || m["v"] != float64(1) || m["type"] == nil {
			t.Fatalf("bad line %s", l)
		}
	}
	code, o, _ = runCmd(t, f, "version", "--json")
	if code != 0 || !strings.Contains(o, `"type":"hello"`) || !strings.Contains(o, `"os":"`+string(env.Host)+`"`) {
		t.Fatalf("version --json: %d %q", code, o)
	}
	if code, o, _ = runCmd(t, f, "rules"); code != 0 || !strings.Contains(o, map[bool]string{true: "nvidia-shader-cache", false: "go-build-cache"}[f.OS() == env.Windows]) || !strings.Contains(o, "dotnet-project") {
		t.Fatalf("rules text: %q", o)
	}
	// The built-in detectors with their thresholds (the options change them).
	_, o, _ = runCmd(t, f, "rules", "--json", "--orphan-days", "90")
	if !strings.Contains(o, `"type":"builtin","id":"orphan"`) || !strings.Contains(o, `"orphan-days":90`) ||
		!strings.Contains(o, `"id":"stale"`) || !strings.Contains(o, `"id":"old-installer"`) {
		t.Fatalf("builtin lines: %s", o)
	}
	if _, o, _ = runCmd(t, f, "rules"); !strings.Contains(o, "orphan-days=180") || !strings.Contains(o, "stale-min-size=104857600") {
		t.Fatalf("builtin text: %q", o)
	}
	for _, a := range [][]string{{"scan", "--orphan-days", "x"}, {"scan", "--stale-days", "0"}, {"scan", "--stale-min-size", "big"}} {
		if code, _, _ := runCmd(t, f, a...); code != 1 {
			t.Errorf("%v: code %d", a, code)
		}
	}
}

func TestScanOfEmptyProfileAndOptions(t *testing.T) {
	f := fakeProfile(t)
	dir := safeFolder(t, f)
	_, cat, _ := hostRules(f)
	code, o, _ := runCmd(t, f, "scan", "--json", "--min-size", "1M")
	if code != 0 || strings.Contains(o, `"type":"candidate"`) {
		t.Fatalf("min-size: %d %s", code, o)
	}
	code, o, _ = runCmd(t, f, "--json", "scan")
	if code != 1 {
		t.Fatalf("an option before the command must be a usage error: %d", code)
	}
	code, o, _ = runCmd(t, f, "scan", "--category="+cat)
	if code != 0 || !strings.Contains(o, filepath.Base(dir)) || !strings.Contains(o, "1 items") {
		t.Fatalf("table: %d %s", code, o)
	}
	code, o, _ = runCmd(t, f, "explain", "--json", dir)
	if code != 0 || !strings.Contains(o, `"candidate":true`) {
		t.Fatalf("explain: %d %s", code, o)
	}
}
