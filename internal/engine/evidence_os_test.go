package engine

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"ravager/internal/apps"
	"ravager/internal/detect"
	"ravager/internal/env"
	"ravager/internal/out"
	"ravager/internal/protect"
	"ravager/internal/rules"
)

// runOf makes a run with the environment of a system, the evidence that a test gives and a process list. It
// reads no disk.
func runOf(os env.OS, ev *apps.Evidence, procs ...string) *run {
	e := &Engine{Env: env.NewFakeOS(os, "/fx"), Apps: func([]string) *apps.Evidence { return ev }}
	return &run{e: e, procs: procs}
}

// TestEvidenceNeverMakesOrphansWhenItIsEmptyOrFailed: on macOS and Linux the detectors need evidence from a main
// source. On Windows the behaviour stays: an empty list is a valid list.
func TestEvidenceNeverMakesOrphansWhenItIsEmptyOrFailed(t *testing.T) {
	empty := &apps.Evidence{}
	empty.Add("a process")
	for _, c := range []struct {
		os   env.OS
		ev   *apps.Evidence
		want bool
	}{
		{env.Windows, empty, true},
		{env.Windows, nil, true},
		{env.Darwin, empty, false},
		{env.Linux, empty, false},
		{env.Linux, nil, false},
	} {
		if got := runOf(c.os, c.ev).evidenceReliable(); got != c.want {
			t.Errorf("%s: evidenceReliable = %v, want %v", c.os, got, c.want)
		}
	}
}

func TestBlockedByUsesTheRulesOfTheSystem(t *testing.T) {
	long := "gnome-shell-calendar-server"
	rule := &rules.Rule{Running: []string{"Cargo", long}}
	for _, c := range []struct {
		os    env.OS
		procs []string
		want  []string
	}{
		{env.Windows, []string{"cargo"}, []string{"Cargo"}},
		{env.Windows, []string{long[:15]}, []string{}},
		{env.Darwin, []string{"CARGO"}, []string{"Cargo"}},
		{env.Darwin, []string{long[:16]}, []string{long}},
		{env.Linux, []string{"cargo"}, []string{}},
		{env.Linux, []string{"Cargo"}, []string{"Cargo"}},
		{env.Linux, []string{long[:15]}, []string{long}},
		{env.Linux, []string{long[:16]}, []string{}},
	} {
		got := runOf(c.os, nil, c.procs...).blockedBy(rule, "/fx/x")
		if len(got) != len(c.want) || (len(got) == 1 && got[0] != c.want[0]) {
			t.Errorf("%s %q: blockedBy = %q, want %q", c.os, c.procs, got, c.want)
		}
	}
}

// orphanWhy runs evaluateBuiltin for a folder of the orphan detector and gives the why code.
func orphanWhy(t *testing.T, e env.Env, ev *apps.Evidence, path string) string {
	t.Helper()
	eng := newEngine(t, e, out.Discard{})
	eng.Apps = func([]string) *apps.Evidence { return ev }
	r := newRun(eng, context.Background(), Options{})
	res := r.evaluateBuiltin(item{path: path, origin: protect.FromRule, det: detect.OrphanID})
	return res.why
}

// TestOrphanGateOnEachSystem: with evidence that is empty or failed, the orphan detector gives no candidate and
// the why code is no_evidence. With reliable evidence the gate is open. The paths of the fakes of macOS and
// Linux do not exist on the disk, so the gate is the only reason for the why code that the test checks.
func TestOrphanGateOnEachSystem(t *testing.T) {
	for _, c := range []struct {
		os   env.OS
		path string
	}{
		{env.Linux, "/fx/home/u/.config/Totally Unknown App"},
		{env.Darwin, "/fx/Users/u/Library/Application Support/Totally Unknown App"},
	} {
		e := env.NewFakeOS(c.os, "/fx")
		empty := &apps.Evidence{}
		empty.Add("a process") // names from processes are not a main source
		if why := orphanWhy(t, e, empty, c.path); why != "no_evidence" {
			t.Errorf("%s empty evidence: why %q", c.os, why)
		}
		failed := apps.Build(apps.Sources{Roots: &apps.Roots{OS: c.os, AppFolders: []string{t.TempDir()},
			RPMFailed: true}}, e, nil)
		if why := orphanWhy(t, e, failed, c.path); why != "no_evidence" {
			t.Errorf("%s failed evidence: why %q", c.os, why)
		}
		// Reliable evidence that names the app: the gate is open and the app counts as installed.
		dir := t.TempDir()
		if err := os.MkdirAll(filepath.Join(dir, "Totally Unknown App"), 0o755); err != nil {
			t.Fatal(err)
		}
		ok := apps.Build(apps.Sources{Roots: &apps.Roots{OS: c.os, AppFolders: []string{dir}}}, e, nil)
		if !apps.Reliable(c.os, ok) {
			t.Fatalf("%s: the evidence of the test is not reliable", c.os)
		}
		if why := orphanWhy(t, e, ok, c.path); why != "app_installed" {
			t.Errorf("%s reliable evidence: why %q", c.os, why)
		}
	}
}

// TestOrphanGateDoesNotChangeWindows: on Windows an empty list of evidence is a valid list, so the result is
// the old one (the folder does not exist here, so it is empty).
func TestOrphanGateDoesNotChangeWindows(t *testing.T) {
	f := windowsFake(t, t.TempDir())
	p := filepath.Join(f.Folder(env.AppData), "NoSuchTool")
	if why := orphanWhy(t, f, &apps.Evidence{}, p); why == "no_evidence" || why != "empty" {
		t.Errorf("Windows, empty evidence: why %q", why)
	}
}
