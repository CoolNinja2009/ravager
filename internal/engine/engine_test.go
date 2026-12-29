package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"ravager/internal/apps"
	"ravager/internal/detect"
	"ravager/internal/env"
	"ravager/internal/lnk"
	"ravager/internal/out"
	"ravager/internal/protect"
	"ravager/internal/rules"
	"ravager/internal/scan"
	"ravager/tools/mkfixture/fixture"
)

type scanResult struct {
	lines   []map[string]any
	raw     string
	cands   map[string]out.Detail // by path relative to the fixture root, with slashes
	skipped []out.Skipped
	sum     Summary
}

func newEngine(t *testing.T, e env.Env, sink out.Sink) *Engine {
	t.Helper()
	l := rules.Loader{Env: e, Guard: protect.New(e)}
	p, err := l.LoadEmbedded()
	if err != nil {
		t.Fatal(err)
	}
	eng := New(e, p, protect.New(e), sink)
	eng.Workers = 4
	eng.Procs = func() []string { return nil } // a test never depends on the processes of the PC
	// A test never reads the registry or the real system: the evidence comes from the folders of the fake
	// environment only.
	eng.Apps = func(procs []string) *apps.Evidence { return evidenceFor(e, procs) }
	// On macOS and Linux the reader gives the creation times that the fixture kept (hostReader).
	eng.ReadDir = engineReader()
	eng.Stat = engineStat()
	eng.VolumeSerial = func(string) (uint32, bool) { return lnk.MakeSerial, true } // the disk of the shortcuts of lnk.Make
	return eng
}

func runScan(t *testing.T, f *fixture.Fixture, e env.Env, opts Options, tweak func(*Engine)) scanResult {
	t.Helper()
	var buf bytes.Buffer
	j := out.NewJSON(&buf, nil)
	eng := newEngine(t, e, j)
	if tweak != nil {
		tweak(eng)
	}
	sum := eng.Scan(context.Background(), opts)
	res := scanResult{raw: buf.String(), sum: sum, cands: map[string]out.Detail{}}
	for _, l := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
		var m map[string]any
		if err := json.Unmarshal([]byte(l), &m); err != nil {
			t.Fatalf("bad line %q: %v", l, err)
		}
		if m["v"] != float64(1) || m["type"] == nil {
			t.Fatalf("line without v and type: %s", l)
		}
		res.lines = append(res.lines, m)
		switch m["type"] {
		case "candidate":
			var c out.Candidate
			if err := json.Unmarshal([]byte(l), &c); err != nil {
				t.Fatal(err)
			}
			rel, err := filepath.Rel(f.Root, c.Path)
			if err != nil {
				t.Fatal(err)
			}
			res.cands[filepath.ToSlash(rel)] = c.Detail
		case "skipped":
			var s out.Skipped
			json.Unmarshal([]byte(l), &s)
			res.skipped = append(res.skipped, s)
		}
	}
	return res
}

func build(t *testing.T) *fixture.Fixture {
	t.Helper()
	f, err := fixture.Build(filepath.Join(t.TempDir(), "fx"))
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func TestScanMatchesExpectedJSON(t *testing.T) {
	f := build(t)
	data, err := os.ReadFile(filepath.Join(f.Root, "expected.json"))
	if err != nil {
		t.Fatal(err)
	}
	var exp fixture.Expected
	if err := json.Unmarshal(data, &exp); err != nil {
		t.Fatal(err)
	}
	if len(exp.Candidates) < 30 {
		t.Fatalf("expected.json has only %d candidates", len(exp.Candidates))
	}
	res := runScan(t, f, f.Env, Options{Limits: detect.Thresholds{StaleMinSize: exp.StaleMinSize}}, nil)
	for _, c := range exp.Candidates {
		got, ok := res.cands[c.Path]
		if !ok {
			t.Errorf("missing candidate %s", c.Path)
			continue
		}
		if got.Group != c.Group || got.Category != c.Category || got.Rule != c.Rule {
			t.Errorf("%s: got %s/%s/%s, want %s/%s/%s", c.Path, got.Group, got.Category, got.Rule, c.Group, c.Category, c.Rule)
		}
		if got.Size != c.Alloc || got.Shared != 0 {
			t.Errorf("%s: size %d shared %d, want the allocated size %d", c.Path, got.Size, got.Shared, c.Alloc)
		}
		for _, r := range c.Reasons {
			if !has(got.Reasons, r) {
				t.Errorf("%s: reasons %v miss %s", c.Path, got.Reasons, r)
			}
		}
	}
	want := map[string]bool{}
	for _, c := range exp.Candidates {
		want[c.Path] = true
	}
	for p := range res.cands {
		if !want[p] {
			t.Errorf("unexpected candidate %s", p)
		}
	}
	for _, n := range exp.NotCandidates {
		if _, ok := res.cands[n]; ok {
			t.Errorf("%s must not be a candidate", n)
		}
	}
	// The format of section 7.
	first, last := res.lines[0], res.lines[len(res.lines)-1]
	if first["type"] != "hello" || first["models"] != "none" || first["tool"] != "ravager" || first["os"] != string(env.Host) {
		t.Fatalf("hello = %v", first)
	}
	if last["type"] != "done" || int(last["candidates"].(float64)) != len(exp.Candidates) {
		t.Fatalf("done = %v", last)
	}
	if strings.Contains(res.raw, `\\\\?\\`) || strings.Contains(res.raw, `\\?\`) {
		t.Fatal("the output has the prefix of long paths")
	}
}

func has(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func TestJunctionTargetIsNotCountedOrEntered(t *testing.T) {
	f := build(t)
	if f.JunctionErr != nil {
		t.Skipf("no junction: %v", f.JunctionErr)
	}
	res := runScan(t, f, f.Env, Options{}, nil)
	rel := f.Rel(fixture.GoBuild)
	c, ok := res.cands[rel]
	if !ok {
		t.Fatal("go-build is not a candidate")
	}
	if c.Size != expected(t, f, rel).Alloc || c.Files != 1 {
		t.Fatalf("size = %d: the junction was followed (the precious file has %d bytes)", c.Size, f.PreciousSize)
	}
	found := false
	for _, s := range res.skipped {
		if strings.HasSuffix(s.Path, filepath.Join(filepath.Base(f.Abs(rel)), fixture.LinkName)) && s.Why == "reparse" {
			found = true
		}
	}
	// A junction is a folder, so the walker writes a skipped line. A symbolic link of macOS and Linux does not tell
	// the type of its target without a follow of the link, so the walker counts it and writes no line.
	if !found && env.Host == env.Windows {
		t.Fatalf("no skipped line for the junction: %v", res.skipped)
	}
	if res.sum.ReadErrors != 0 {
		t.Fatalf("a reparse point must not count as a read error")
	}
	for p := range res.cands {
		if strings.HasPrefix(p, "Precious") {
			t.Fatalf("candidate %s", p)
		}
	}
	if _, err := os.Stat(f.PreciousFile); err != nil {
		t.Fatal(err)
	}
}

func TestProtectedOnlyFixtureGivesNoCandidates(t *testing.T) {
	f, err := fixture.BuildProtected(filepath.Join(t.TempDir(), "p"))
	if err != nil {
		t.Fatal(err)
	}
	for _, opts := range []Options{{}, {Paths: []string{f.Env.Folder(env.Home)}}, {Paths: []string{f.Root}}} {
		res := runScan(t, f, f.Env, opts, nil)
		if len(res.cands) != 0 {
			t.Fatalf("opts %v: candidates %v", opts.Paths, res.cands)
		}
	}
}

func TestDocumentsProject(t *testing.T) {
	f := build(t)
	res := runScan(t, f, f.Env, Options{}, nil)
	if _, ok := res.cands[f.Rel(fixture.DocsProject)]; !ok {
		t.Fatal("node_modules in Documents is not a candidate")
	}
	for _, p := range []string{f.H("Documents/proj"), f.H("Documents/notes.txt"), f.H("Documents"), f.H("Documents/proj/src")} {
		if _, ok := res.cands[p]; ok {
			t.Errorf("%s is a candidate", p)
		}
	}
	ex := newEngine(t, f.Env, out.NewJSON(&bytes.Buffer{}, nil)).Explain(context.Background(), filepath.Join(f.Env.Folder(env.Documents), "proj"))
	if ex.Candidate || !ex.Protected || ex.Why != protect.WhyUserWork {
		t.Fatalf("explain proj: %+v", ex)
	}
}

func TestGateRefusesProtectedPath(t *testing.T) {
	f := build(t)
	eng := newEngine(t, f.Env, out.NewJSON(&bytes.Buffer{}, nil))
	r := newRun(eng, context.Background(), Options{})
	home := f.Env.Folder(env.Home)
	for _, p := range []string{filepath.Join(home, "Documents"), filepath.Join(home, ".ssh"), home} {
		for _, o := range []protect.Origin{protect.FromRule, protect.FromProject} {
			res := r.evaluate(item{path: p, origin: o, rule: &eng.Pack.Rules[0]})
			if !res.protected.Protected {
				t.Errorf("%s (origin %d) passed the gate", p, o)
			}
			r.publish(res)
		}
	}
	if r.sum.Candidates != 0 {
		t.Fatal("a Protected path was published")
	}
}

func TestOnlyOneCallOfTheGuardInEngine(t *testing.T) {
	n := 0
	files, _ := filepath.Glob("*.go")
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		data, _ := os.ReadFile(name)
		n += strings.Count(string(data), "Guard.Check(")
	}
	if n != 1 {
		t.Fatalf("Guard.Check is called %d times in the engine, want 1", n)
	}
}

func TestProjectActiveRule(t *testing.T) {
	f := build(t)
	res := runScan(t, f, f.Env, Options{}, nil)
	c := res.cands[f.H("source/repos/nodeactive/node_modules")]
	if c.Group != "review" || !has(c.Reasons, "project_active") {
		t.Fatalf("active project: %+v", c)
	}
	c = res.cands[f.H("source/repos/nodeproj/node_modules")]
	if c.Group != "safe" || has(c.Reasons, "project_active") {
		t.Fatalf("old project: %+v", c)
	}
	// Move the clock: 14 days after, the active project is old and its node_modules is safe.
	later := *f.Env
	later.Clock = f.Env.Clock.Add(15 * 24 * time.Hour)
	res = runScan(t, f, &later, Options{}, nil)
	if c := res.cands[f.H("source/repos/nodeactive/node_modules")]; c.Group != "safe" {
		t.Fatalf("after 15 days: %+v", c)
	}
}

func TestGitChecks(t *testing.T) {
	f := build(t)
	if !f.Expected.Git {
		t.Skip("git is not installed")
	}
	res := runScan(t, f, f.Env, Options{}, nil)
	b := res.cands[f.H("source/repos/gitwork/build")]
	if b.Group != "review" || !has(b.Reasons, "git_tracked") {
		t.Fatalf("tracked build: %+v", b)
	}
	n := res.cands[f.H("source/repos/gitwork/web/node_modules")]
	if n.Group != "safe" || !has(n.Reasons, "git_untracked") {
		t.Fatalf("untracked node_modules: %+v", n)
	}
	// Without git on PATH: review with git_unknown, only when a .git folder exists above the project.
	nogit := *f.Env
	nogit.Tools = map[string]string{}
	res = runScan(t, f, &nogit, Options{}, nil)
	for _, p := range []string{f.H("source/repos/gitwork/build"), f.H("source/repos/gitwork/web/node_modules")} {
		if c := res.cands[p]; c.Group != "review" || !has(c.Reasons, "git_unknown") {
			t.Fatalf("%s without git: %+v", p, c)
		}
	}
	if c := res.cands[f.H("source/repos/nodeproj/node_modules")]; c.Group != "safe" || has(c.Reasons, "git_unknown") {
		t.Fatalf("a project outside a working tree: %+v", c)
	}
}

func TestReadErrorGivesSkippedAndExitCode2(t *testing.T) {
	f := build(t)
	bad := filepath.Join(f.Env.Folder(env.Home), "source", "repos", "pyproj")
	res := runScan(t, f, f.Env, Options{}, func(e *Engine) {
		e.ReadDir = func(p string) ([]scan.Entry, error) {
			if env.Key(p) == env.Key(bad) {
				return nil, fmt.Errorf("open %s: %w", p, fs.ErrPermission)
			}
			return hostReader()(p)
		}
	})
	if res.sum.ReadErrors != 1 {
		t.Fatalf("read errors = %d", res.sum.ReadErrors)
	}
	found := false
	for _, s := range res.skipped {
		if s.Why == "denied" && strings.HasSuffix(s.Path, "pyproj") {
			found = true
		}
	}
	if !found {
		t.Fatalf("skipped = %v", res.skipped)
	}
	if _, ok := res.cands[f.H("source/repos/rustproj/target")]; !ok {
		t.Fatal("the scan did not continue after the error")
	}
	if _, ok := res.cands[f.H("source/repos/pyproj/.venv")]; ok {
		t.Fatal("a folder that could not be read gave a candidate")
	}
}

func TestPathsLimitTheScan(t *testing.T) {
	f := build(t)
	repos := filepath.Join(f.Env.Folder(env.Home), "source", "repos", "rustproj")
	res := runScan(t, f, f.Env, Options{Paths: []string{repos}}, nil)
	if len(res.cands) != 1 || res.cands[f.H("source/repos/rustproj/target")].Rule != "rust-cargo" {
		t.Fatalf("candidates = %v", keys(res.cands))
	}
	// A rule path inside the given path is reported. A rule path outside is not. The parent folder of the npm
	// cache holds this one rule path only.
	res = runScan(t, f, f.Env, Options{Paths: []string{filepath.Dir(f.Abs(f.Rel(fixture.Npm)))}}, nil)
	if got := keys(res.cands); len(got) != 1 || got[0] != f.Rel(fixture.Npm) {
		t.Fatalf("candidates = %v", got)
	}
	if f.OS() == env.Windows {
		la := f.Env.Folder(env.LocalAppData)
		res = runScan(t, f, f.Env, Options{Paths: []string{filepath.Join(la, "NVIDIA")}}, nil)
		got := keys(res.cands)
		if len(got) != 2 || !strings.Contains(got[0], "NVIDIA") {
			t.Fatalf("candidates = %v", got)
		}
	}
}

func TestFiltersCategoryAndMinSize(t *testing.T) {
	f := build(t)
	// Windows has 5 shader candidates. macOS has none, so it uses the category pkgcache.
	cat := "shader"
	if f.OS() == env.Darwin {
		cat = "pkgcache"
	}
	want := 0
	for _, c := range f.Expected.Candidates {
		if c.Category == cat {
			want++
		}
	}
	res := runScan(t, f, f.Env, Options{Categories: map[string]bool{cat: true}}, nil)
	for p, c := range res.cands {
		if c.Category != cat {
			t.Errorf("%s has category %s", p, c.Category)
		}
	}
	if len(res.cands) != want || want == 0 || (f.OS() == env.Windows && want != 5) {
		t.Fatalf("%s candidates = %v, want %d", cat, keys(res.cands), want)
	}
	res = runScan(t, f, f.Env, Options{MinSize: 4000}, nil)
	for p, c := range res.cands {
		if c.Size < 4000 {
			t.Errorf("%s has size %d", p, c.Size)
		}
	}
}

func TestNonLatinNamesAndLongPath(t *testing.T) {
	f := build(t)
	res := runScan(t, f, f.Env, Options{}, nil)
	if _, ok := res.cands[f.H("source/repos/\u30d7\u30ed\u30b8\u30a7\u30af\u30c8/target")]; !ok {
		t.Fatal("the Japanese project is missing")
	}
	pip := f.Rel(fixture.Pip)
	if c := res.cands[pip]; c.Size != expected(t, f, pip).Alloc || c.Files != 3 {
		t.Fatalf("pip cache with names in other scripts: %+v", c)
	}
	npm := f.Rel(fixture.Npm)
	if c := res.cands[npm]; c.Size != expected(t, f, npm).Alloc || c.Files != 3 {
		t.Fatalf("npm cache with a long path: %+v", c)
	}
}

func TestFixedScores(t *testing.T) {
	f := build(t)
	res := runScan(t, f, f.Env, Options{}, nil)
	c := res.cands[f.Rel(fixture.OldSafe)]
	if c.ScoreSafe != 0.95 || c.ScoreWant <= 0 || !has(c.Reasons, "age_days:200") || c.Text == "" || c.BlockedBy == nil {
		t.Fatalf("%+v", c)
	}
	if c := res.cands[f.Rel(fixture.ReviewRule)]; c.ScoreSafe != 0.5 || c.Group != "review" {
		t.Fatalf("%+v", c)
	}
}

func TestExplainCandidateAndMissing(t *testing.T) {
	f := build(t)
	eng := newEngine(t, f.Env, out.NewJSON(&bytes.Buffer{}, nil))
	ex := eng.Explain(context.Background(), f.Abs(f.Rel(fixture.OldSafe)))
	if !ex.Candidate || ex.Item == nil || ex.Item.Rule != expected(t, f, f.Rel(fixture.OldSafe)).Rule {
		t.Fatalf("%+v", ex)
	}
	ex = eng.Explain(context.Background(), filepath.Join(f.Env.Folder(env.Home), "source", "repos", "pyproj", "pkg", "__pycache__"))
	if !ex.Candidate || ex.Item.Rule != "python" {
		t.Fatalf("deep detector: %+v", ex)
	}
	ex = eng.Explain(context.Background(), filepath.Join(f.Env.Folder(env.Home), "source", "repos", "dotnet", "App", "bin"))
	if !ex.Candidate || ex.Item.Rule != "dotnet-project" {
		t.Fatalf("under detector: %+v", ex)
	}
	ex = eng.Explain(context.Background(), filepath.Join(f.Env.Folder(env.Home), "source", "repos", "goproj", "bin"))
	if ex.Candidate || ex.Why != "no_rule" {
		t.Fatalf("%+v", ex)
	}
	ex = eng.Explain(context.Background(), filepath.Join(f.Env.Folder(env.Home), ".ssh"))
	if ex.Candidate || !ex.Protected || ex.Why != protect.WhySecret {
		t.Fatalf("%+v", ex)
	}
	ex = eng.Explain(context.Background(), filepath.Join(f.Env.Folder(env.Home), "nothing"))
	if ex.Exists || ex.Why != "missing" {
		t.Fatalf("%+v", ex)
	}
	if f.JunctionErr == nil {
		ex = eng.Explain(context.Background(), filepath.Join(f.Abs(f.Rel(fixture.GoBuild)), fixture.LinkName))
		if ex.Candidate || ex.Why != "reparse" {
			t.Fatalf("%+v", ex)
		}
	}
}

func TestHardLinksDoNotBreakTheScan(t *testing.T) {
	f := build(t)
	res := runScan(t, f, f.Env, Options{}, nil)
	rel := f.Rel(fixture.Uv)
	c := res.cands[rel]
	exp := expected(t, f, rel)
	if exp.Size != 2000 || exp.SizeUnique != 1000 {
		t.Fatalf("the fixture changed: %+v", exp)
	}
	// Phase 2 counts the file one time. The names count two times.
	if c.Files != 2 || c.Size != exp.Alloc || c.Shared != 0 {
		t.Fatalf("two names of one file: %+v, want the size %d", c, exp.Alloc)
	}
	// The fast reader of Windows gives no file ID and no number of links. uv-cache has links: true, so the link
	// check reads the file ID from the file, and the two names still count one time (with the logical size). The
	// fast reader of macOS and Linux gives the number of links but no file ID, so it cannot join two names: this
	// case is for Windows only.
	if f.OS() != env.Windows {
		return
	}
	res = runScan(t, f, f.Env, Options{}, func(e *Engine) { e.ReadDir = scan.ReadDir })
	if c := res.cands[rel]; c.Files != 2 || c.Size != 1000 {
		t.Fatalf("the fast reader with the link check: %+v", c)
	}
	// A rule without links and the fast reader: the two names count two times.
	res = runScan(t, f, f.Env, Options{}, func(e *Engine) {
		e.ReadDir = scan.ReadDir
		for i := range e.Pack.Rules {
			e.Pack.Rules[i].Links = false
		}
	})
	if c := res.cands[rel]; c.Files != 2 || c.Size != 2000 {
		t.Fatalf("the fast reader without the link check: %+v", c)
	}
}

// expected gives the row of expected.json for a path.
func expected(t *testing.T, f *fixture.Fixture, rel string) fixture.Candidate {
	t.Helper()
	for _, c := range f.Expected.Candidates {
		if c.Path == rel {
			return c
		}
	}
	t.Fatalf("%s is not in expected.json", rel)
	return fixture.Candidate{}
}

func keys(m map[string]out.Detail) []string {
	var k []string
	for p := range m {
		k = append(k, p)
	}
	sort.Strings(k)
	return k
}
