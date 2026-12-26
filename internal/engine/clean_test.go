package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"ravager/internal/detect"
	"ravager/internal/env"
	"ravager/internal/out"
	"ravager/internal/recycle"
	"ravager/internal/recycle/fakebin"
	"ravager/tools/mkfixture/fixture"
)

// The clean tests use a fixture with a fake environment and the fake bin (a folder of the test). No test
// here uses the real Recycle Bin.

type cleanResult struct {
	items map[string]out.CleanLine // by path relative to the fixture root, with slashes
	order []out.CleanLine
	errs  []out.CleanError
	done  out.CleanDone
	sum   CleanSummary
	raw   string
}

// scanLines scans the fixture and returns the JSON lines of the scan.
func scanLines(t *testing.T, f *fixture.Fixture) []string {
	t.Helper()
	res := runScan(t, f, f.Env, Options{Limits: fxLimits(t, f)}, nil)
	return strings.Split(strings.TrimSpace(res.raw), "\n")
}

func fxLimits(t *testing.T, f *fixture.Fixture) detect.Thresholds {
	return detect.Thresholds{StaleMinSize: f.Expected.StaleMinSize}
}

// pick returns the candidate lines of the scan whose relative path is in rels.
func pick(t *testing.T, f *fixture.Fixture, lines []string, rels ...string) []string {
	t.Helper()
	var outLines []string
	for _, rel := range rels {
		want := env.Key(filepath.Join(f.Root, filepath.FromSlash(rel)))
		found := false
		for _, l := range lines {
			var c out.Candidate
			if json.Unmarshal([]byte(l), &c) == nil && c.Type == "candidate" && env.Key(c.Path) == want {
				outLines = append(outLines, l)
				found = true
			}
		}
		if !found {
			t.Fatalf("the scan has no candidate %s", rel)
		}
	}
	return outLines
}

func runClean(t *testing.T, f *fixture.Fixture, input []string, o CleanOptions, bin recycle.Bin, tweak func(*Engine)) cleanResult {
	t.Helper()
	items, err := ReadCleanList(strings.NewReader(strings.Join(input, "\n")))
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	eng := newEngine(t, f.Env, out.Discard{})
	if tweak != nil {
		tweak(eng)
	}
	if o.Limits == (detect.Thresholds{}) {
		o.Limits = fxLimits(t, f)
	}
	sum := eng.Clean(context.Background(), items, recycle.New(bin), o, out.NewJSON(&buf, nil))
	res := cleanResult{items: map[string]out.CleanLine{}, sum: sum, raw: buf.String()}
	for _, l := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
		var h out.Head
		if err := json.Unmarshal([]byte(l), &h); err != nil || h.V != 1 {
			t.Fatalf("bad line %q", l)
		}
		switch h.Type {
		case "clean":
			var c out.CleanLine
			json.Unmarshal([]byte(l), &c)
			rel, _ := filepath.Rel(f.Root, c.Path)
			res.items[filepath.ToSlash(rel)] = c
			res.order = append(res.order, c)
		case "error":
			var c out.CleanError
			json.Unmarshal([]byte(l), &c)
			res.errs = append(res.errs, c)
		case "done":
			json.Unmarshal([]byte(l), &res.done)
		}
	}
	return res
}

func newBin(t *testing.T) *fakebin.Bin {
	return fakebin.New(filepath.Join(fixture.Resolve(t.TempDir()), "bin"))
}

// listing gives each file and folder of the tree with its size and write time. It does not enter links.
func listing(t *testing.T, root string) []string {
	t.Helper()
	var l []string
	err := filepath.WalkDir(env.Long(root), func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		// Lstat, not d.Info: NTFS updates the dates in the list of a folder late, so d.Info can give an old date.
		fi, err := os.Lstat(p)
		if err != nil {
			return err
		}
		// The size of a folder is not compared: NTFS can make the index of a folder larger when entries come
		// and go (a fold and its undo), and does not make it small again.
		size := fi.Size()
		if fi.IsDir() {
			size = 0
		}
		l = append(l, fmt.Sprintf("%s %d %d %v", env.Short(p), size, fi.ModTime().UnixNano(), fi.Mode()))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(l)
	return l
}

func exists(p string) bool {
	_, err := os.Lstat(env.Long(p))
	return err == nil
}

func (f fxPath) abs(rel string) string { return filepath.Join(string(f), filepath.FromSlash(rel)) }

type fxPath string

// TestCleanJunction is the junction test of DESIGN.md section 10: the candidate go-build has a junction to
// a precious folder. After the clean, the precious file exists and is unchanged.
func TestCleanJunction(t *testing.T) {
	f := build(t)
	if f.JunctionErr != nil {
		t.Skip(f.JunctionErr)
	}
	before, err := os.ReadFile(f.PreciousFile)
	if err != nil {
		t.Fatal(err)
	}
	gb := fxPath(f.Root).abs(f.Rel(fixture.GoBuild))
	bin := newBin(t)
	res := runClean(t, f, pick(t, f, scanLines(t, f), f.Rel(fixture.GoBuild)), CleanOptions{}, bin, nil)
	c := res.items[f.Rel(fixture.GoBuild)]
	if c.Result != out.ResultCleaned || exists(gb) || bin.Where(gb) == "" {
		t.Fatalf("go-build: %+v", c)
	}
	after, err := os.ReadFile(f.PreciousFile)
	if err != nil || !bytes.Equal(before, after) || int64(len(after)) != f.PreciousSize {
		t.Fatalf("the precious file changed: %v", err)
	}
}

// TestCleanFullScanOutput gives the complete scan output to clean. Only safe items move. Review items are
// kept with review_needs_flag. The long path item (npm-cache) moves as a whole.
func TestCleanFullScanOutput(t *testing.T) {
	f := build(t)
	lines := scanLines(t, f)
	bin := newBin(t)
	res := runClean(t, f, lines, CleanOptions{}, bin, nil)
	if res.sum.Stopped || len(res.errs) > 0 {
		t.Fatalf("stopped: %v", res.errs)
	}
	safe, review := 0, 0
	for _, c := range f.Expected.Candidates {
		got, ok := res.items[c.Path]
		if !ok {
			t.Errorf("no line for %s", c.Path)
			continue
		}
		p := fxPath(f.Root).abs(c.Path)
		switch c.Group {
		case "safe":
			safe++
			if got.Result != out.ResultCleaned || exists(p) || bin.Where(p) == "" {
				t.Errorf("%s: %+v", c.Path, got)
			}
		default:
			review++
			if got.Result != out.ResultKept || got.Why != WhyReviewFlag || !exists(p) {
				t.Errorf("%s: %+v", c.Path, got)
			}
		}
	}
	if res.done.Cleaned != safe || res.done.Kept != review || res.done.DryRun || res.done.Stopped {
		t.Errorf("done: %+v (safe %d, review %d)", res.done, safe, review)
	}
	// The long path is in the fake bin, complete.
	rel, _ := filepath.Rel(fxPath(f.Root).abs(f.Rel(fixture.Npm)), f.LongPath)
	moved := bin.Where(fxPath(f.Root).abs(f.Rel(fixture.Npm)))
	if !exists(filepath.Join(moved, rel)) {
		t.Errorf("the long path is not in the moved folder")
	}
	if !exists(f.PreciousFile) {
		t.Fatal("the precious file is gone")
	}
	// The lines of the items are in the order of the file.
	if len(res.order) != len(f.Expected.Candidates) {
		t.Errorf("%d lines for %d items", len(res.order), len(f.Expected.Candidates))
	}
}

func TestCleanReviewNeedsTheFlag(t *testing.T) {
	f := build(t)
	lines := pick(t, f, scanLines(t, f), f.Rel(fixture.ReviewRule), f.Rel(fixture.Installer),
		f.Rel(fixture.Orphan))
	res := runClean(t, f, lines, CleanOptions{}, newBin(t), nil)
	for _, c := range res.order {
		if c.Result != out.ResultKept || c.Why != WhyReviewFlag {
			t.Errorf("without --review: %+v", c)
		}
	}
	bin := newBin(t)
	res = runClean(t, f, lines, CleanOptions{Review: true}, bin, nil)
	for _, c := range res.order {
		if c.Result != out.ResultCleaned || exists(c.Path) || bin.Where(c.Path) == "" {
			t.Errorf("with --review: %+v", c)
		}
	}
	// A file candidate (the old installer) is a file in the bin.
	inst := res.items[f.Rel(fixture.Installer)]
	if inst.Kind != "file" {
		t.Errorf("installer: %+v", inst)
	}
	if fi, err := os.Stat(bin.Where(inst.Path)); err != nil || fi.IsDir() {
		t.Errorf("the installer in the bin: %v %v", fi, err)
	}
}

func TestCleanDryRunChangesNothing(t *testing.T) {
	f := build(t)
	lines := scanLines(t, f)
	before := listing(t, f.Root)
	bin := newBin(t)
	res := runClean(t, f, lines, CleanOptions{DryRun: true, Review: true}, bin, nil)
	after := listing(t, f.Root)
	if strings.Join(before, "\n") != strings.Join(after, "\n") {
		t.Fatal("the dry run changed the fixture")
	}
	if exists(bin.Dir) || len(bin.Moved()) != 0 {
		t.Fatal("the dry run used the bin")
	}
	if !res.done.DryRun || res.done.WouldClean != len(f.Expected.Candidates) || res.done.Cleaned != 0 || res.done.Kept != 0 {
		t.Fatalf("done: %+v", res.done)
	}
	for _, c := range res.order {
		if c.Result != out.ResultWouldClean {
			t.Errorf("%+v", c)
		}
	}
	// The barriers run in a dry run too.
	bin.Vol.Fixed = false
	res = runClean(t, f, pick(t, f, lines, f.Rel(fixture.OldSafe)), CleanOptions{DryRun: true}, bin, nil)
	if c := res.order[0]; c.Result != out.ResultKept || c.Why != recycle.WhyNotFixed {
		t.Fatalf("dry run barrier: %+v", c)
	}
}

// TestCleanAfterCheckStopsTheRun uses a bin that lies: it reports a move that it did not do, or it moves
// without a record. The run must stop at once with an error line.
func TestCleanAfterCheckStopsTheRun(t *testing.T) {
	for _, mode := range []string{"lie", "forget"} {
		t.Run(mode, func(t *testing.T) {
			f := build(t)
			lines := pick(t, f, scanLines(t, f), f.Rel(fixture.OldSafe), f.Rel(fixture.GoBuild))
			bin := newBin(t)
			bin.Lie, bin.Forget = mode == "lie", mode == "forget"
			res := runClean(t, f, lines, CleanOptions{}, bin, nil)
			if !res.sum.Stopped || !res.done.Stopped || len(res.errs) != 1 || res.errs[0].Why != recycle.WhyAfterCheck {
				t.Fatalf("%+v %+v", res.done, res.errs)
			}
			if len(res.order) != 0 || len(bin.Moved()) > 1 {
				t.Fatal("the run did not stop at the first item")
			}
		})
	}
}

// partBin moves one file of the folder away and then reports a failure that is not fatal.
type partBin struct{ *fakebin.Bin }

func (p partBin) Move(path string) (recycle.Receipt, error) {
	entries, _ := os.ReadDir(path)
	for _, e := range entries {
		if !e.IsDir() {
			os.Rename(filepath.Join(path, e.Name()), filepath.Join(filepath.Dir(path), "moved-"+e.Name()))
			break
		}
	}
	return recycle.Receipt{}, recycle.Keep(recycle.WhyInUse, errors.New("a file is open"))
}

func TestCleanPartialMoveStopsTheRun(t *testing.T) {
	f := build(t)
	lines := pick(t, f, scanLines(t, f), f.Rel(fixture.OldSafe), f.Rel(fixture.GoBuild))
	res := runClean(t, f, lines, CleanOptions{}, partBin{newBin(t)}, nil)
	if !res.sum.Stopped || len(res.errs) != 1 || res.errs[0].Why != recycle.WhyPartial {
		t.Fatalf("%+v %+v", res.done, res.errs)
	}
}

func TestCleanKeepsWhatTheBinRefuses(t *testing.T) {
	f := build(t)
	lines := pick(t, f, scanLines(t, f), f.Rel(fixture.OldSafe), f.Rel(fixture.GoBuild))
	bin := newBin(t)
	d3d := fxPath(f.Root).abs(f.Rel(fixture.OldSafe))
	bin.Refuse[env.Key(d3d)] = recycle.Keep(recycle.WhyPermanent, errors.New("Windows would delete it"))
	res := runClean(t, f, lines, CleanOptions{}, bin, nil)
	if c := res.items[f.Rel(fixture.OldSafe)]; c.Result != out.ResultKept || c.Why != recycle.WhyPermanent || !exists(d3d) {
		t.Errorf("%+v", c)
	}
	if c := res.items[f.Rel(fixture.GoBuild)]; c.Result != out.ResultCleaned {
		t.Errorf("%+v", c)
	}
	// The barriers before the move.
	for _, tc := range []struct {
		vol recycle.Volume
		why string
	}{
		{recycle.Volume{Fixed: true, NoBin: true, Capacity: 1 << 30}, recycle.WhyNoBin},
		{recycle.Volume{Fixed: true, Capacity: 100}, recycle.WhyTooLarge},
		{recycle.Volume{Fixed: true, Capacity: 1 << 30, Used: 1<<30 - 16<<20}, recycle.WhyBinFull},
		{recycle.Volume{Fixed: true, Capacity: 1 << 30, Used: -1}, recycle.WhyBinUnknown},
		{recycle.Volume{Fixed: true}, recycle.WhyBinUnknown},
	} {
		b := newBin(t)
		b.Vol = tc.vol
		res := runClean(t, f, lines[:1], CleanOptions{}, b, nil)
		if c := res.order[0]; c.Result != out.ResultKept || c.Why != tc.why || len(b.Moved()) != 0 {
			t.Errorf("%+v: %+v", tc.vol, c)
		}
	}
}

func TestReadCleanList(t *testing.T) {
	// The paths are paths of Windows. On macOS and Linux they become /x/a and so on (the JSON escape \\ is a \).
	host := func(s string) string {
		if env.Host == env.Windows {
			return s
		}
		return strings.NewReplacer(`C:\\`, `/`, `\\`, `/`).Replace(s)
	}
	good := host(`{"v":1,"type":"hello","tool":"ravager"}
{"v":1,"type":"candidate","id":"c1","path":"C:\\x\\a","group":"safe","rule":"r"}

{"id":"c2","path":"C:\\x\\b"}
{"v":1,"type":"skipped","path":"C:\\y","why":"reparse"}
{"v":1,"type":"done","candidates":1}`)
	items, err := ReadCleanList(strings.NewReader(good))
	if err != nil || len(items) != 2 || items[0].Rule != "r" || items[1].ID != "c2" || items[1].Line != 4 {
		t.Fatalf("%+v %v", items, err)
	}
	for _, bad := range []string{
		`not json`,
		`{"v":2,"type":"candidate","id":"c1","path":"C:\\x"}`,
		`{"v":1,"type":"mystery"}`,
		`{"id":"c1"}`,
		`{"path":"C:\\x"}`,
		`{"id":"c1","path":"relative\\x"}`,
		`{"id":"c1","path":"C:\\x","group":"protected"}`,
	} {
		if _, err := ReadCleanList(strings.NewReader(good + "\n" + host(bad))); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
}

// TestCleanStopsWhenCancelled: a cancelled context stops the run before the next item.
func TestCleanStopsWhenCancelled(t *testing.T) {
	f := build(t)
	lines := pick(t, f, scanLines(t, f), f.Rel(fixture.OldSafe))
	items, _ := ReadCleanList(strings.NewReader(strings.Join(lines, "\n")))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	bin := newBin(t)
	var buf bytes.Buffer
	sum := newEngine(t, f.Env, out.Discard{}).Clean(ctx, items, recycle.New(bin), CleanOptions{}, out.NewJSON(&buf, nil))
	if !sum.Stopped || len(bin.Moved()) != 0 {
		t.Fatalf("%+v", sum)
	}
}

// TestCleanRestoresANukedFile: a bin that deletes a file (as Windows does with a file that is too large for
// the bin) stops the run, and the file comes back with the same content.
func TestCleanRestoresANukedFile(t *testing.T) {
	f := build(t)
	rel := f.Rel(fixture.Installer)
	p := fxPath(f.Root).abs(rel)
	before, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	lines := pick(t, f, scanLines(t, f), rel, f.Rel(fixture.OldSafe))
	bin := newBin(t)
	bin.Nuke = true
	// one worker: the installer is the first item, so its error stops the run before the folder
	res := runClean(t, f, lines, CleanOptions{Review: true}, bin, func(e *Engine) { e.CleanWorkers = 1 })
	if !res.sum.Stopped || len(res.errs) != 1 || !strings.Contains(res.errs[0].Error, "restored") {
		t.Fatalf("%+v %+v", res.done, res.errs)
	}
	after, err := os.ReadFile(p)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatalf("the file was not restored: %v", err)
	}
	if !exists(fxPath(f.Root).abs(f.Rel(fixture.OldSafe))) {
		t.Fatal("the run did not stop")
	}
}

// TestCleanFoldsALongPath: the bin has a path limit, and the npm cache of the fixture has a path that is too
// long. A dry run tells that the item would be folded and changes nothing. A refused move undoes the fold. A
// move folds the item, and Unfold on the item in the bin (as after a restore) puts the long path back.
func TestCleanFoldsALongPath(t *testing.T) {
	f := build(t)
	npmRel := f.Rel(fixture.Npm)
	npm := fxPath(f.Root).abs(npmRel)
	longRel, _ := filepath.Rel(npm, f.LongPath)
	lines := pick(t, f, scanLines(t, f), npmRel, f.Rel(fixture.GoBuild))
	before := listing(t, f.Root)

	bin := newBin(t)
	bin.Limit = 150
	res := runClean(t, f, lines, CleanOptions{DryRun: true}, bin, nil)
	if c := res.items[npmRel]; c.Result != out.ResultWouldClean || c.Folded == 0 {
		t.Fatalf("dry run: %+v", c)
	}
	if c := res.items[f.Rel(fixture.GoBuild)]; c.Result != out.ResultWouldClean || c.Folded != 0 {
		t.Fatalf("dry run, go-build: %+v", c)
	}
	if !strings.Contains(res.raw, `"folded":`) || exists(bin.Dir) {
		t.Fatalf("dry run: %s", res.raw)
	}
	if strings.Join(before, "\n") != strings.Join(listing(t, f.Root), "\n") {
		t.Fatal("the dry run changed the fixture")
	}

	// The bin refuses the folded item: the fold is undone, and the item is kept as before.
	bin.Refuse[env.Key(npm)] = recycle.Keep(recycle.WhyPermanent, errors.New("refused"))
	res = runClean(t, f, lines[:1], CleanOptions{}, bin, nil)
	if c := res.items[npmRel]; c.Result != out.ResultKept || c.Why != recycle.WhyPermanent || c.Folded != 0 || res.sum.Stopped {
		t.Fatalf("refused: %+v %+v", c, res.errs)
	}
	if strings.Join(before, "\n") != strings.Join(listing(t, f.Root), "\n") {
		t.Fatal("the undo did not give the item back as before")
	}

	// The move.
	delete(bin.Refuse, env.Key(npm))
	res = runClean(t, f, lines, CleanOptions{}, bin, nil)
	c := res.items[npmRel]
	moved := bin.Where(npm)
	if c.Result != out.ResultCleaned || c.Folded == 0 || c.BinPath == "" || env.Key(c.BinPath) != env.Key(moved) || exists(npm) {
		t.Fatalf("move: %+v %+v", c, res.errs)
	}
	if exists(filepath.Join(moved, longRel)) || !exists(filepath.Join(moved, recycle.FoldDir, recycle.ManifestName)) {
		t.Fatal("the item in the bin is not folded")
	}
	u, err := recycle.Unfold(moved)
	if err != nil || !u.Removed {
		t.Fatalf("unfold: %+v %v", u, err)
	}
	if b, err := os.ReadFile(env.Long(filepath.Join(moved, longRel))); err != nil || len(b) != 100 {
		t.Fatalf("the long path did not come back: %v", err)
	}
}

// ruleRel gives the path of the fixture item that has a rule, relative to the root, or an empty text.
func ruleRel(f *fixture.Fixture, rule string) string {
	for _, c := range f.Expected.Candidates {
		if c.Rule == rule {
			return c.Path
		}
	}
	return ""
}

// TestCleanChangesAfterTheScan changes the fixture between the scan and the clean, on each system. A link is a
// junction on Windows and a symbolic link on macOS and Linux. The cases with the Electron app, the proof names
// and the folder AMD are in TestCleanChangesAfterTheScanWindows.
func TestCleanChangesAfterTheScan(t *testing.T) {
	f := build(t)
	lines := scanLines(t, f)
	rel := func(p string) string { r, _ := filepath.Rel(f.Root, p); return filepath.ToSlash(r) }
	line := func(rels ...string) []string { return pick(t, f, lines, rels...) }
	idLine := func(p, id string) string {
		b, _ := json.Marshal(map[string]string{"id": id, "path": p})
		return string(b)
	}
	var input []string
	want := map[string]string{} // relative path -> why
	moved := map[string]bool{}  // relative paths that the clean may move or that are gone

	// A secret file was added to a rule candidate.
	nuget := f.Abs(f.Rel(fixture.Nuget))
	put(t, filepath.Join(nuget, "id_rsa"), 10)
	input = append(input, line(f.Rel(fixture.Nuget))...)
	want[f.Rel(fixture.Nuget)] = "contains_secret"
	// The item became a link.
	safe := f.Abs(f.Rel(fixture.OldSafe))
	if err := os.RemoveAll(safe); err != nil {
		t.Fatal(err)
	}
	mklink(t, safe, f.Precious)
	input = append(input, line(f.Rel(fixture.OldSafe))...)
	want[f.Rel(fixture.OldSafe)] = WhyReparse
	// A parent became a link: the folder above the npm cache moved, and a link took its place.
	npm := f.Abs(f.Rel(fixture.Npm))
	real := filepath.Join(f.Root, "npm-real")
	if err := os.Rename(filepath.Dir(npm), real); err != nil {
		t.Fatal(err)
	}
	mklink(t, filepath.Dir(npm), real)
	input = append(input, line(f.Rel(fixture.Npm))...)
	want[f.Rel(fixture.Npm)] = WhyReparse
	// The group changed (the file says review, the item is safe now), and the rule changed.
	var c map[string]any
	json.Unmarshal([]byte(line(f.Rel(fixture.Pip))[0]), &c)
	c["group"] = "review"
	b, _ := json.Marshal(c)
	input = append(input, string(b))
	want[f.Rel(fixture.Pip)] = WhyGroupChanged
	json.Unmarshal([]byte(line(f.Rel(fixture.ReviewRule))[0]), &c)
	c["rule"] = "go-build-cache"
	b, _ = json.Marshal(c)
	input = append(input, string(b))
	want[f.Rel(fixture.ReviewRule)] = WhyRuleChanged
	// A process of the rule runs (macOS and Linux: the rule claude-shell-snapshots names claude).
	snaps := ruleRel(f, "claude-shell-snapshots")
	if snaps != "" {
		input = append(input, line(snaps)...)
		want[snaps] = WhyBlocked
	}
	// A Protected path, a path that is not a candidate, a wrong id, a missing item.
	docs := f.Env.Folder(env.Documents)
	input = append(input, idLine(docs, idOf(docs)))
	want[rel(docs)] = "user_work"
	input = append(input, idLine(f.Precious, idOf(f.Precious)))
	want[rel(f.Precious)] = WhyNotCandidate
	orphan := f.Abs(f.Rel(fixture.Orphan))
	input = append(input, idLine(orphan, "c000000000000"))
	want[f.Rel(fixture.Orphan)] = WhyIDMismatch
	uv := f.Abs(f.Rel(fixture.Uv))
	input = append(input, line(f.Rel(fixture.Uv))...)
	if err := os.RemoveAll(uv); err != nil {
		t.Fatal(err)
	}
	want[f.Rel(fixture.Uv)] = WhyMissing
	moved[f.Rel(fixture.Uv)] = true
	// An item inside another listed item, and a line two times.
	gb := f.Abs(f.Rel(fixture.GoBuild))
	inner := filepath.Join(gb, "ab")
	input = append(input, idLine(inner, idOf(inner)))
	want[rel(inner)] = WhyInsideOther
	moved[rel(inner)] = true
	input = append(input, line(f.Rel(fixture.GoBuild))...)
	input = append(input, line(f.Rel(fixture.GoBuild))...)
	want[f.Rel(fixture.GoBuild)] = out.ResultCleaned
	moved[f.Rel(fixture.GoBuild)] = true

	bin := newBin(t)
	res := runClean(t, f, input, CleanOptions{Review: true}, bin, func(e *Engine) {
		e.Procs = func() []string { return []string{"explorer", "claude", "CLAUDE.EXE"} }
	})
	if len(res.order) != len(want) {
		t.Errorf("%d lines, want %d", len(res.order), len(want))
	}
	for r, why := range want {
		c, ok := res.items[r]
		switch {
		case !ok:
			t.Errorf("no line for %s", r)
		case why == out.ResultCleaned:
			if c.Result != why {
				t.Errorf("%s: %+v", r, c)
			}
		case c.Result != out.ResultKept || c.Why != why:
			t.Errorf("%s: %s %s (%s), want kept %s", r, c.Result, c.Why, c.Error, why)
		}
	}
	if snaps != "" {
		if c := res.items[snaps]; len(c.BlockedBy) != 1 || !strings.EqualFold(c.BlockedBy[0], "claude"+exeSuffix(f.OS())) {
			t.Errorf("blocked_by: %+v", c)
		}
	}
	// Only go-build moved. The kept items are all there.
	if m := bin.Moved(); len(m) != 1 || env.Key(m[0]) != env.Key(gb) {
		t.Fatalf("moved: %v", m)
	}
	for r := range want {
		if !moved[r] && !exists(f.Abs(r)) {
			t.Errorf("%s is gone", r)
		}
	}
	if !exists(f.PreciousFile) {
		t.Fatal("the precious file is gone")
	}
}

// exeSuffix is the suffix of the names of programs.
func exeSuffix(os env.OS) string {
	if os == env.Windows {
		return ".exe"
	}
	return ""
}

// TestCleanDeletesOnlySafeItems: with DeleteSafe, a safe item that a program makes again goes permanently, also from
// a full bin. An item of the group review goes to the bin. Nothing else changes.
func TestCleanDeletesOnlySafeItems(t *testing.T) {
	for _, dry := range []bool{true, false} {
		f := build(t)
		lines := pick(t, f, scanLines(t, f), f.Rel(fixture.OldSafe), f.Rel(fixture.GoBuild), f.Rel(fixture.Installer))
		bin := &fakebin.Direct{Bin: newBin(t)}
		res := runClean(t, f, lines, CleanOptions{Review: true, DeleteSafe: true, DryRun: dry}, bin, nil)
		n, gone := 0, 0
		for _, c := range res.items {
			want := c.Group == "safe"
			if c.Deleted != want || (want && c.BinPath != "") || c.Why != "" || c.Error != "" {
				t.Fatalf("dry %v: %+v", dry, c)
			}
			if want {
				n++
			}
			if !exists(c.Path) {
				gone++
			}
		}
		left, _ := os.ReadDir(bin.Dir)
		if n == 0 || (dry && (gone != 0 || len(left) != 0)) || (!dry && (gone != len(res.items) || len(left) != 2*(gone-n))) {
			t.Fatalf("dry %v: safe %d gone %d left %d of %d", dry, n, gone, len(left), len(res.items))
		}
	}
}

// TestCleanDeletesAllThatIsMade: with DeleteMade the group is not important, but an item that no program makes again
// goes to the bin.
func TestCleanDeletesAllThatIsMade(t *testing.T) {
	f := build(t)
	made, other := 0, 0
	for _, c := range runClean(t, f, scanLines(t, f), CleanOptions{Review: true, DeleteMade: true, DryRun: true}, &fakebin.Direct{Bin: newBin(t)}, nil).items {
		if c.Result != out.ResultWouldClean {
			continue
		}
		ex := newEngine(t, f.Env, out.Discard{}).Explain(context.Background(), c.Path)
		if c.Deleted != (ex.Item != nil && ex.Item.Regenerable) {
			t.Fatalf("%+v", c)
		}
		if c.Deleted && c.Group == "review" {
			made++
		}
		if !c.Deleted {
			other++
		}
	}
	if made == 0 || other == 0 {
		t.Fatalf("made %d other %d", made, other)
	}
}

// TestCleanDeleteNeedsTheRename: when the item cannot leave with one rename, it stays complete.
func TestCleanDeleteNeedsTheRename(t *testing.T) {
	f := build(t)
	bin := &fakebin.Direct{Bin: newBin(t), Slow: true}
	res := runClean(t, f, pick(t, f, scanLines(t, f), f.Rel(fixture.GoBuild)), CleanOptions{DeleteSafe: true}, bin, nil)
	c := res.order[0]
	if c.Result != out.ResultKept || c.Why != recycle.WhyInUse || c.Deleted || !exists(c.Path) || len(bin.Moved()) != 0 {
		t.Fatalf("%+v", c)
	}
	// a system with no direct bin deletes nothing
	res = runClean(t, f, pick(t, f, scanLines(t, f), f.Rel(fixture.GoBuild)), CleanOptions{DeleteSafe: true}, newBin(t), nil)
	if c := res.order[0]; c.Result != out.ResultKept || c.Why != recycle.WhyNoDelete || !exists(c.Path) {
		t.Fatalf("%+v", c)
	}
}
