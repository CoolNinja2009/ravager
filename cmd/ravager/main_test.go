package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ravager/internal/env"
)

func runCmd(t *testing.T, e env.Env, args ...string) (int, string, string) {
	t.Helper()
	var o, er bytes.Buffer
	code := run(context.Background(), args, &o, &er, e)
	return code, o.String(), er.String()
}

func fakeProfile(t *testing.T) *env.Fake {
	t.Helper()
	if env.Host != env.Windows {
		t.Skip("this test needs a Windows profile; step P9 ports it to the other systems")
	}
	f := env.NewFake(t.TempDir())
	for _, k := range []env.Known{env.Home, env.AppData, env.LocalAppData, env.Documents} {
		if err := os.MkdirAll(f.Folder(k), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return f
}

func TestNotImplementedCommands(t *testing.T) {
	f := fakeProfile(t)
	code, _, er := runCmd(t, f, "feedback", "keep", "x")
	if code != 1 || !strings.Contains(er, "not implemented") {
		t.Errorf("feedback: code %d, stderr %q", code, er)
	}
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
	if code != 0 || !strings.Contains(o, "models none") || !strings.Contains(o, "rules 2026.12.3") {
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
	if code, o, _ = runCmd(t, f, "rules"); code != 0 || !strings.Contains(o, "nvidia-shader-cache") || !strings.Contains(o, "dotnet-project") {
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
	dir := filepath.Join(f.Folder(env.LocalAppData), "D3DSCache")
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "a"), make([]byte, 100), 0o644)
	code, o, _ := runCmd(t, f, "scan", "--json", "--min-size", "1K")
	if code != 0 || strings.Contains(o, `"type":"candidate"`) {
		t.Fatalf("min-size: %d %s", code, o)
	}
	code, o, _ = runCmd(t, f, "--json", "scan")
	if code != 1 {
		t.Fatalf("an option before the command must be a usage error: %d", code)
	}
	code, o, _ = runCmd(t, f, "scan", "--category=shader")
	if code != 0 || !strings.Contains(o, "D3DSCache") || !strings.Contains(o, "1 items") {
		t.Fatalf("table: %d %s", code, o)
	}
	code, o, _ = runCmd(t, f, "explain", "--json", dir)
	if code != 0 || !strings.Contains(o, `"candidate":true`) {
		t.Fatalf("explain: %d %s", code, o)
	}
}
