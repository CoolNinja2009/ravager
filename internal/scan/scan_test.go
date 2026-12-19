package scan

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"ravager/internal/env"
)

func write(t *testing.T, p string, n int) {
	t.Helper()
	if err := os.MkdirAll(env.Long(filepath.Dir(p)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(env.Long(p), make([]byte, n), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestMeasureCountsFiles(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "a", "x.bin"), 100)
	write(t, filepath.Join(root, "a", "b", "y.bin"), 50)
	rec, err := Measure(context.Background(), root, Config{})
	if err != nil {
		t.Fatal(err)
	}
	if rec.Size != 150 || rec.Files != 2 || rec.Dirs != 2 {
		t.Fatalf("rec = %+v", rec)
	}
}

// linkDir makes a link to a folder: a junction on Windows (mklink /J), a symbolic link on macOS and Linux. It
// skips the test when the link cannot be made.
func linkDir(t *testing.T, link, target string) {
	t.Helper()
	if runtime.GOOS != "windows" {
		if err := os.Symlink(target, link); err != nil {
			t.Skipf("symlink failed: %v", err)
		}
		return
	}
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput(); err != nil {
		t.Skipf("mklink /J failed (%v): %s", err, out)
	}
}

// realTemp gives a temporary folder with no link in its path (on macOS the temporary folder is below /var, a
// link, and the exact reader refuses a link in a path).
func realTemp(t *testing.T) string {
	t.Helper()
	d, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestJunctionIsNotEntered(t *testing.T) {
	root := realTemp(t)
	target := filepath.Join(root, "precious")
	write(t, filepath.Join(target, "keep.dat"), 5000)
	cand := filepath.Join(root, "cand")
	write(t, filepath.Join(cand, "own.bin"), 10)
	link := filepath.Join(cand, "link")
	linkDir(t, link, target)
	var mu sync.Mutex
	var skipped []string
	cfg := Config{OnSkip: func(p, why string, _ error) {
		mu.Lock()
		skipped = append(skipped, why+":"+filepath.Base(p))
		mu.Unlock()
	}}
	rec, err := Measure(context.Background(), cand, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if rec.Size != 10 || rec.Files != 1 {
		t.Fatalf("the junction was followed: %+v", rec)
	}
	// A junction is a folder, so the walker writes a skipped line. A symbolic link of macOS and Linux does not tell
	// the type of its target without a follow, so the walker writes no line for it.
	if want := runtime.GOOS == "windows"; (len(skipped) == 1 && skipped[0] == "reparse:link") != want ||
		(!want && len(skipped) != 0) {
		t.Fatalf("skipped = %v", skipped)
	}
	// The raw attribute must show the reparse point, not the mode bits.
	es, err := ReadDir(cand)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, e := range es {
		if e.Name == "link" {
			found = e.Reparse && e.Dir == (runtime.GOOS == "windows")
		}
	}
	if !found {
		t.Fatalf("link not seen as reparse point: %+v", es)
	}
}

func TestRootThatIsAJunctionIsSkipped(t *testing.T) {
	root := realTemp(t)
	target := filepath.Join(root, "t")
	write(t, filepath.Join(target, "f"), 7)
	link := filepath.Join(root, "l")
	linkDir(t, link, target)
	rec, _ := Measure(context.Background(), link, Config{})
	if rec.Files != 0 {
		t.Fatalf("followed a junction root: %+v", rec)
	}
}

func TestSampleAndOneRecordForEachFolder(t *testing.T) {
	root := t.TempDir()
	for i := 0; i < 200; i++ {
		write(t, filepath.Join(root, "many", fmt.Sprintf("f%03d.txt", i)), 1)
	}
	write(t, filepath.Join(root, "one", "x"), 1)
	var mu sync.Mutex
	recs := 0
	maxSample := 0
	cfg := Config{Visit: func(d *Dir) Decision {
		mu.Lock()
		recs++
		maxSample = max(maxSample, len(d.Rec.Sample))
		mu.Unlock()
		return Decision{}
	}}
	if err := Walk(context.Background(), []string{root}, cfg); err != nil {
		t.Fatal(err)
	}
	if recs != 3 { // root, many, one
		t.Fatalf("records = %d, want 3 (one for each folder)", recs)
	}
	if maxSample != SampleMax {
		t.Fatalf("sample = %d, want %d", maxSample, SampleMax)
	}
	total, _ := Measure(context.Background(), root, Config{})
	if len(total.Sample) > SampleMax || total.Files != 201 {
		t.Fatalf("total sample = %d files = %d", len(total.Sample), total.Files)
	}
}

func TestReadErrorsGiveSkipped(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "ok", "f"), 3)
	write(t, filepath.Join(root, "bad", "f"), 3)
	write(t, filepath.Join(root, "ok2", "f"), 3)
	var mu sync.Mutex
	got := map[string]string{}
	var cfg Config
	cfg.OnSkip = func(p, why string, _ error) {
		mu.Lock()
		got[filepath.Base(p)] = why
		mu.Unlock()
	}
	cfg.ReadDir = func(p string) ([]Entry, error) {
		if filepath.Base(p) == "bad" {
			return nil, fmt.Errorf("open %s: %w", p, fs.ErrPermission)
		}
		return ReadDir(p)
	}
	rec, err := Measure(context.Background(), root, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if got["bad"] != WhyDenied || len(got) != 1 {
		t.Fatalf("skipped = %v", got)
	}
	if rec.Files != 2 {
		t.Fatalf("the walk did not continue: files = %d", rec.Files)
	}
}

func TestLongPath(t *testing.T) {
	root := t.TempDir()
	p := root
	for i := 0; i < 6; i++ {
		p = filepath.Join(p, strings.Repeat("d", 50))
	}
	write(t, filepath.Join(p, "deep.bin"), 123)
	if len(p) <= 260 {
		t.Fatalf("path too short: %d", len(p))
	}
	rec, err := Measure(context.Background(), root, Config{})
	if err != nil {
		t.Fatal(err)
	}
	if rec.Size != 123 || rec.Files != 1 {
		t.Fatalf("rec = %+v", rec)
	}
}

func TestSkipNamesAndDecisionSkip(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, ".git", "x"), 1)
	write(t, filepath.Join(root, "skipme", "x"), 1)
	write(t, filepath.Join(root, "keep", "x"), 1)
	cfg := Config{SkipNames: []string{".GIT"}, Visit: func(d *Dir) Decision {
		return Decision{Skip: map[string]bool{"skipme": true}}
	}}
	var mu sync.Mutex
	var total Rec
	inner := cfg.Visit
	cfg.Visit = func(d *Dir) Decision {
		mu.Lock()
		total.Merge(&d.Rec)
		mu.Unlock()
		return inner(d)
	}
	if err := Walk(context.Background(), []string{root}, cfg); err != nil {
		t.Fatal(err)
	}
	if total.Files != 1 {
		t.Fatalf("files = %d, want 1", total.Files)
	}
}

func TestCancel(t *testing.T) {
	root := t.TempDir()
	for i := 0; i < 50; i++ {
		write(t, filepath.Join(root, fmt.Sprint(i), "f"), 1)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := Walk(ctx, []string{root}, Config{})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
}

func TestNewestWriteStopsEarly(t *testing.T) {
	root := t.TempDir()
	old := time.Now().Add(-90 * 24 * time.Hour)
	write(t, filepath.Join(root, "a", "old.txt"), 1)
	write(t, filepath.Join(root, "skip", "new.txt"), 1)
	if err := os.Chtimes(filepath.Join(root, "a", "old.txt"), old, old); err != nil {
		t.Fatal(err)
	}
	skip := func(p string) bool { return filepath.Base(p) == "skip" }
	n, err := NewestWrite(context.Background(), root, skip, time.Time{}, Config{})
	if err != nil {
		t.Fatal(err)
	}
	if n.After(old.Add(time.Minute)) {
		t.Fatalf("newest = %v, the skipped folder was read", n)
	}
	n, err = NewestWrite(context.Background(), root, nil, time.Now().Add(-24*time.Hour), Config{})
	if err != nil || !n.After(time.Now().Add(-24*time.Hour)) {
		t.Fatalf("newest = %v err = %v", n, err)
	}
}

func TestSecretNamesAreCounted(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "a", "Login Data"), 10)
	write(t, filepath.Join(root, "a", ".ssh", "known_hosts"), 10)
	write(t, filepath.Join(root, "b", "SERVER.PEM"), 10)
	write(t, filepath.Join(root, "b", "id_rsa.pub"), 10)
	write(t, filepath.Join(root, "b", "plain.txt"), 10)
	rec, err := Measure(context.Background(), root, Config{})
	if err != nil {
		t.Fatal(err)
	}
	if rec.Secrets != 4 {
		t.Fatalf("secrets = %d", rec.Secrets)
	}
	for name, want := range map[string]bool{"Cookies": true, "cookies-journal": true, "x.p12": true, "My.KDBX": true,
		"id_ed25519": true, "Local Storage": true, "notes.txt": false, "cookie.txt": false, "key.pem.txt": false} {
		if IsSecretName(name) != want {
			t.Errorf("IsSecretName(%q) = %v", name, !want)
		}
	}
}

func TestLinkWithSecretNameIsCounted(t *testing.T) {
	root := realTemp(t)
	target := filepath.Join(root, "elsewhere")
	write(t, filepath.Join(target, "k"), 5)
	cand := filepath.Join(root, "cand")
	write(t, filepath.Join(cand, "own.bin"), 10)
	linkDir(t, filepath.Join(cand, ".ssh"), target)
	rec, err := Measure(context.Background(), cand, Config{})
	if err != nil {
		t.Fatal(err)
	}
	if rec.Secrets != 1 || rec.Files != 1 {
		t.Fatalf("rec = %+v", rec)
	}
}
