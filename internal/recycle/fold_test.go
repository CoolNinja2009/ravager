package recycle_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"
	"time"

	"ravager/internal/env"
	"ravager/internal/recycle"
	"ravager/internal/recycle/fakebin"
)

// tempDir gives a temporary folder of the test with no link in its path. On macOS the temporary folder is below
// the link /var, and the recycle code refuses a path with a link in it.
func tempDir(t *testing.T) string {
	t.Helper()
	d, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// The fold tests use folders of the test and the fake bin only.

// put makes a file with content (the folders above it too) and gives it an old time.
func put(t *testing.T, p, content string) {
	t.Helper()
	if err := os.MkdirAll(env.Long(filepath.Dir(p)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(env.Long(p), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// ageAll gives each entry of the tree a different old modification time, so a changed time is seen.
func ageAll(t *testing.T, root string) {
	t.Helper()
	var paths []string
	filepath.WalkDir(env.Long(root), func(p string, d fs.DirEntry, err error) error {
		if err == nil {
			paths = append(paths, p)
		}
		return nil
	})
	// The deepest first: a change of a time does not change the time of the parent.
	sort.Sort(sort.Reverse(sort.StringSlice(paths)))
	base := time.Date(2025, 3, 4, 5, 6, 7, 0, time.UTC)
	for i, p := range paths {
		tm := base.Add(time.Duration(i) * time.Hour)
		if err := os.Chtimes(p, tm, tm); err != nil {
			t.Fatal(err)
		}
	}
}

// tree gives each entry below root: the relative path, the kind, the size of a file, the modification time
// and a hash of the content of a file. It does not enter links.
func tree(t *testing.T, root string) []string {
	t.Helper()
	var l []string
	err := filepath.WalkDir(env.Long(root), func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		fi, err := os.Lstat(p)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(env.Long(root), p)
		// The size of a folder is not compared: NTFS can give a folder a larger index when entries come
		// and go, and does not make it small again.
		sum, size := "", int64(0)
		if fi.Mode().IsRegular() {
			size = fi.Size()
			b, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			h := sha256.Sum256(b)
			sum = hex.EncodeToString(h[:8])
		}
		l = append(l, fmt.Sprintf("%s %v %d %d %s", rel, fi.Mode().Type(), size, fi.ModTime().UnixNano(), sum))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(l)
	return l
}

func same(t *testing.T, what string, a, b []string) {
	t.Helper()
	if strings.Join(a, "\n") != strings.Join(b, "\n") {
		t.Fatalf("%s: the tree changed\nbefore:\n%s\nafter:\n%s", what, strings.Join(a, "\n"), strings.Join(b, "\n"))
	}
}

// longest gives the length of the longest relative path below root.
func longest(t *testing.T, root string) int {
	t.Helper()
	n := 0
	filepath.WalkDir(env.Long(root), func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(env.Long(root), p)
		if rel != "." && recycle.PathLen(rel) > n {
			n = recycle.PathLen(rel)
		}
		return nil
	})
	return n
}

// chain gives n names of the letter c with k characters each.
func chain(n, k int) []string {
	var out []string
	for i := 0; i < n; i++ {
		out = append(out, strings.Repeat(string(rune('a'+i)), k))
	}
	return out
}

// deepItem makes an item with a deep chain (as the npm cache of the fixture), a second deep chain, a file
// with a very long name, and short entries. The longest relative path has 263 characters.
func deepItem(t *testing.T) string {
	t.Helper()
	item := filepath.Join(tempDir(t), "_cacache")
	put(t, filepath.Join(append(append([]string{item}, chain(5, 50)...), "deep.bin")...), "deep")
	put(t, filepath.Join(item, "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "near.bin"), "near")
	put(t, filepath.Join(append(append([]string{item, "index-v5"}, chain(4, 40)...), "x.json")...), "index")
	put(t, filepath.Join(item, "content-v2", "x"), "content")
	put(t, filepath.Join(item, strings.Repeat("L", 200)), "a file with a very long name")
	ageAll(t, item)
	return item
}

func readManifest(t *testing.T, p string) []map[string]any {
	t.Helper()
	b, err := os.ReadFile(env.Long(p))
	if err != nil {
		t.Fatal(err)
	}
	var out []map[string]any
	for _, l := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		var m map[string]any
		if err := json.Unmarshal([]byte(l), &m); err != nil {
			t.Fatalf("manifest line %q: %v", l, err)
		}
		out = append(out, m)
	}
	return out
}

func TestPlanFoldChoosesFewParts(t *testing.T) {
	item := filepath.Join(tempDir(t), "npm")
	names := chain(5, 50)
	put(t, filepath.Join(append(append([]string{item}, names...), "deep.bin")...), "x")
	put(t, filepath.Join(item, "content-v2", "x"), "y")
	// The relative path has 263 characters. With a limit of 144, one part is enough: the third folder of
	// the chain (its paths then have 126 characters).
	p, err := recycle.PlanFold(item, 144)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Parts) != 1 || strings.Join(p.Parts[0].Names, "/") != strings.Join(names[:3], "/") || p.Parts[0].N != 1 {
		t.Fatalf("plan: %+v", p.Parts)
	}
	// No fold is needed when the limit is large.
	if p, err := recycle.PlanFold(item, 263); err != nil || len(p.Parts) != 0 {
		t.Fatalf("no fold: %+v %v", p, err)
	}
	// A limit below 0: the item path is too long. A limit that is too small for the fold.
	for _, l := range []int{-1, 20} {
		if _, err := recycle.PlanFold(item, l); recycle.WhyOf(err) != recycle.WhyPathTooLong {
			t.Errorf("limit %d: %v", l, err)
		}
	}
	// A file item has no paths inside it.
	if p, err := recycle.PlanFold(filepath.Join(item, "content-v2", "x"), 30); err != nil || len(p.Parts) != 0 {
		t.Fatalf("file: %+v %v", p, err)
	}
}

// TestFoldAndMove folds the item, moves it to the fake bin, and checks the manifest. Then it runs Unfold on
// the item in the bin (as after a restore) and compares the tree with the tree before.
func TestFoldAndMove(t *testing.T) {
	for _, limit := range []int{150, 100, 60} {
		t.Run(fmt.Sprint(limit), func(t *testing.T) {
			item := deepItem(t)
			before := tree(t, item)
			b := fakebin.New(filepath.Join(tempDir(t), "bin"))
			b.Limit = limit
			m := recycle.New(b)
			chk, err := m.Check(item, 100)
			if err != nil || chk.Folded == 0 {
				t.Fatalf("check: %+v %v", chk, err)
			}
			same(t, "check", before, tree(t, item))
			out, err := m.Move(item)
			if err != nil {
				t.Fatal(err)
			}
			if out.Folded != chk.Folded || out.BinPath == "" || out.BinPath != b.Where(item) {
				t.Fatalf("outcome %+v, check %+v", out, chk)
			}
			moved := b.Where(item)
			if n := longest(t, moved); n > limit {
				t.Fatalf("a path in the bin has %d characters, the limit is %d", n, limit)
			}
			// The manifest: the head, the times of the item and of the parents of the parts, the parts.
			lines := readManifest(t, filepath.Join(moved, recycle.FoldDir, recycle.ManifestName))
			if lines[0]["type"] != "fold" || lines[0]["v"] != float64(1) {
				t.Fatalf("head: %v", lines[0])
			}
			if lines[1]["type"] != "time" || lines[1]["path"] != nil || lines[1]["mtime"] == "" {
				t.Fatalf("the time of the item: %v", lines[1])
			}
			parts := 0
			for i, l := range lines[1:] {
				switch l["type"] {
				case "part":
					parts++
					if l["n"] != float64(parts) {
						t.Errorf("line %d: %v", i+2, l)
					}
					// The part is in the fold under its number, and its original place is empty.
					var names []string
					for _, n := range l["path"].([]any) {
						names = append(names, n.(string))
					}
					if _, err := os.Lstat(env.Long(filepath.Join(moved, recycle.FoldDir, fmt.Sprint(parts)))); err != nil {
						t.Errorf("part %d: %v", parts, err)
					}
				case "time":
					if parts > 0 {
						t.Errorf("a time line after a part line: %v", l)
					}
				default:
					t.Errorf("line %d: %v", i+2, l)
				}
			}
			if parts != out.Folded {
				t.Fatalf("%d part lines, folded %d", parts, out.Folded)
			}
			// The restore: Unfold puts each part back, and the tree is as before.
			res, err := recycle.Unfold(moved)
			if err != nil || !res.Removed || len(res.Parts) != parts {
				t.Fatalf("unfold: %+v %v", res, err)
			}
			for _, p := range res.Parts {
				if p.Result != recycle.UnfoldRestored {
					t.Errorf("part: %+v", p)
				}
			}
			same(t, "unfold", before, tree(t, moved))
		})
	}
}

// TestFoldUndoAfterARefusedMove: the bin refuses the folded item. The mover undoes the fold, and the item is
// as before: the names, the content and the times.
func TestFoldUndoAfterARefusedMove(t *testing.T) {
	item := deepItem(t)
	before := tree(t, item)
	itemTime := mtime(t, item)
	b := fakebin.New(filepath.Join(tempDir(t), "bin"))
	b.Limit = 100
	b.Refuse[env.Key(item)] = recycle.Keep(recycle.WhyInUse, errors.New("a file is open"))
	out, err := recycle.New(b).Move(item)
	if recycle.IsFatal(err) || recycle.WhyOf(err) != recycle.WhyInUse || out.BinPath != "" {
		t.Fatalf("%+v %v", out, err)
	}
	same(t, "undo", before, tree(t, item))
	if !mtime(t, item).Equal(itemTime) {
		t.Fatal("the time of the item changed")
	}
	// The fake bin refuses a path that is too long, as Windows does: without the fold the move fails.
	b.Refuse = map[string]error{}
	if _, err := b.Move(item); recycle.WhyOf(err) != recycle.WhyPermanent {
		t.Fatalf("the fake bin took a long path: %v", err)
	}
}

func mtime(t *testing.T, p string) time.Time {
	t.Helper()
	fi, err := os.Lstat(env.Long(p))
	if err != nil {
		t.Fatal(err)
	}
	return fi.ModTime()
}

// spoilBin puts an entry at the original place of the first part, then refuses the item. The undo then
// cannot put that part back (it never replaces an entry): the run must stop, and the manifest stays.
type spoilBin struct {
	*fakebin.Bin
	at string
}

func (s spoilBin) Move(path string) (recycle.Receipt, error) {
	os.WriteFile(env.Long(s.at), []byte("new"), 0o644)
	return recycle.Receipt{}, recycle.Keep(recycle.WhyPermanent, errors.New("refused"))
}

func TestFoldUndoFailureStopsTheRun(t *testing.T) {
	item := filepath.Join(tempDir(t), "item")
	put(t, filepath.Join(item, strings.Repeat("f", 120)), "precious")
	b := spoilBin{fakebin.New(filepath.Join(tempDir(t), "bin")), filepath.Join(item, strings.Repeat("f", 120))}
	b.Limit = 60
	_, err := recycle.New(b).Move(item)
	if !recycle.IsFatal(err) || recycle.WhyOf(err) != recycle.WhyAfterCheck || !strings.Contains(err.Error(), "unfold") {
		t.Fatalf("%v", err)
	}
	mf := filepath.Join(item, recycle.FoldDir, recycle.ManifestName)
	if _, err := os.Lstat(mf); err != nil {
		t.Fatal("the manifest is gone")
	}
	if got, _ := os.ReadFile(filepath.Join(item, recycle.FoldDir, "1")); string(got) != "precious" {
		t.Fatal("the part is not in the fold")
	}
	// Unfold does not replace the new entry. It keeps the part and the manifest.
	res, err := recycle.Unfold(item)
	if err != nil || res.Removed || len(res.Parts) != 1 || res.Parts[0].Why != recycle.WhyExists {
		t.Fatalf("%+v %v", res, err)
	}
	if got, _ := os.ReadFile(env.Long(b.at)); string(got) != "new" {
		t.Fatal("unfold replaced an entry")
	}
	// The user moves the new entry away. Then unfold finishes the work.
	os.Remove(env.Long(b.at))
	res, err = recycle.Unfold(item)
	if err != nil || !res.Removed || res.Parts[0].Result != recycle.UnfoldRestored {
		t.Fatalf("%+v %v", res, err)
	}
	if got, _ := os.ReadFile(env.Long(b.at)); string(got) != "precious" {
		t.Fatal("the part did not come back")
	}
}

func TestFoldKeepsAnItemThatHasAFoldFolder(t *testing.T) {
	item := deepItem(t)
	put(t, filepath.Join(item, ".RAVAGER-LONG", "x"), "mine")
	before := tree(t, item)
	b := fakebin.New(filepath.Join(tempDir(t), "bin"))
	b.Limit = 100
	m := recycle.New(b)
	if _, err := m.Check(item, 10); recycle.WhyOf(err) != recycle.WhyPathTooLong {
		t.Fatalf("check: %v", err)
	}
	if _, err := m.Move(item); recycle.WhyOf(err) != recycle.WhyPathTooLong || recycle.IsFatal(err) {
		t.Fatalf("move: %v", err)
	}
	same(t, "kept", before, tree(t, item))
	// Without a need for a fold, the item moves with its entry.
	b.Limit = 0
	if _, err := m.Move(item); err != nil {
		t.Fatal(err)
	}
}

func TestFoldItemPathTooLong(t *testing.T) {
	item := filepath.Join(tempDir(t), "item")
	put(t, filepath.Join(item, "a"), "x")
	b := fakebin.New(filepath.Join(tempDir(t), "bin"))
	b.Limit = -1
	m := recycle.New(b)
	if _, err := m.Check(item, 10); recycle.WhyOf(err) != recycle.WhyPathTooLong {
		t.Fatalf("check: %v", err)
	}
	if _, err := m.Move(filepath.Join(item, "a")); recycle.WhyOf(err) != recycle.WhyPathTooLong {
		t.Fatalf("move of a file: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(item, "a")); err != nil {
		t.Fatal(err)
	}
}

// TestFoldLongNames: a file part and a folder part whose own names are very long.
func TestFoldLongNames(t *testing.T) {
	item := filepath.Join(tempDir(t), "item")
	longFile := strings.Repeat("F", 220)
	longDir := strings.Repeat("D", 230)
	put(t, filepath.Join(item, longFile), "file")
	put(t, filepath.Join(item, longDir, "inner.txt"), "inner")
	put(t, filepath.Join(item, "short"), "short")
	ageAll(t, item)
	before := tree(t, item)
	p, err := recycle.PlanFold(item, 80)
	if err != nil || len(p.Parts) != 2 {
		t.Fatalf("%+v %v", p, err)
	}
	if p.Parts[0].Names[0] != longDir || p.Parts[1].Names[0] != longFile {
		t.Fatalf("parts: %v", p.Parts)
	}
	b := fakebin.New(filepath.Join(tempDir(t), "bin"))
	b.Limit = 80
	out, err := recycle.New(b).Move(item)
	if err != nil || out.Folded != 2 {
		t.Fatalf("%+v %v", out, err)
	}
	moved := b.Where(item)
	if got, _ := os.ReadFile(filepath.Join(moved, recycle.FoldDir, "1", "inner.txt")); string(got) != "inner" {
		t.Fatal("the folder part is not complete")
	}
	if _, err := recycle.Unfold(moved); err != nil {
		t.Fatal(err)
	}
	same(t, "long names", before, tree(t, moved))
}

// writeManifest makes a folder with a fold folder, a part 1 and a manifest of the given lines.
func writeManifest(t *testing.T, lines ...string) string {
	t.Helper()
	dir := filepath.Join(tempDir(t), "item")
	put(t, filepath.Join(dir, recycle.FoldDir, "1"), "part one")
	put(t, filepath.Join(dir, recycle.FoldDir, recycle.ManifestName), strings.Join(lines, "\n")+"\n")
	return dir
}

func TestUnfoldRefusesBadManifests(t *testing.T) {
	head := `{"v":1,"type":"fold"}`
	bad := []string{
		`{"type":"part","n":1,"path":[".."]}`,
		`{"type":"part","n":1,"path":["a","..","b"]}`,
		`{"type":"part","n":1,"path":["."]}`,
		`{"type":"part","n":1,"path":["a/b"]}`,
		`{"type":"part","n":1,"path":[""]}`,
		`{"type":"part","n":1,"path":[]}`,
		`{"type":"part","n":0,"path":["a"]}`,
		`{"type":"part","n":1,"path":[".ravager-long","x"]}`,
		`{"type":"part","n":1,"path":["a"]}` + "\n" + `{"type":"part","n":1,"path":["b"]}`,
		`{"type":"run","n":1,"path":["a"]}`,
		`{"type":"part","n":1,"path":["a"],"cmd":"x"}`,
		`{"type":"time","path":["a"],"mtime":"yesterday"}`,
	}
	if runtime.GOOS == "windows" {
		bad = append(bad,
			`{"type":"part","n":1,"path":["C:\\Windows"]}`,
			`{"type":"part","n":1,"path":["C:","x"]}`,
			`{"type":"part","n":1,"path":["\\\\server\\share"]}`,
			`{"type":"part","n":1,"path":["a\\..\\..\\b"]}`,
			`{"type":"part","n":1,"path":["CON"]}`,
			`{"type":"part","n":1,"path":["x:stream"]}`,
		)
	} else {
		bad = append(bad, `{"type":"part","n":1,"path":["/etc"]}`)
	}
	// Two names that differ only in case are one name on Windows and macOS (the key of the path style), and two
	// names on Linux.
	if runtime.GOOS != "linux" {
		bad = append(bad, `{"type":"part","n":1,"path":["a"]}`+"\n"+`{"type":"part","n":2,"path":["A"]}`)
	}
	for _, b := range bad {
		dir := writeManifest(t, head, b)
		before := tree(t, filepath.Dir(dir))
		res, err := recycle.Unfold(dir)
		if recycle.WhyOf(err) != recycle.WhyBadManifest {
			t.Errorf("%s: %+v %v", b, res, err)
		}
		same(t, b, before, tree(t, filepath.Dir(dir)))
	}
	// No head, or a head of another version.
	for _, h := range []string{`{"type":"part","n":1,"path":["a"]}`, `{"v":2,"type":"fold"}`} {
		dir := writeManifest(t, h)
		if _, err := recycle.Unfold(dir); recycle.WhyOf(err) != recycle.WhyBadManifest {
			t.Errorf("%s: %v", h, err)
		}
	}
	// A folder without a fold.
	if _, err := recycle.Unfold(tempDir(t)); recycle.WhyOf(err) != recycle.WhyNoFold {
		t.Errorf("no fold: %v", err)
	}
}

// TestUnfoldRepairsACrash: the fold stopped after it wrote the line of part 3 but before its rename, and while
// it wrote the line of part 4. Unfold puts parts 1 and 2 back, ignores the line of part 3 (the part is still at
// its place) and the broken last line, and removes the fold.
func TestUnfoldRepairsACrash(t *testing.T) {
	dir := filepath.Join(tempDir(t), "item")
	put(t, filepath.Join(dir, "keep.txt"), "keep")
	put(t, filepath.Join(dir, "c", "three.txt"), "three")
	put(t, filepath.Join(dir, recycle.FoldDir, "1"), "one")
	put(t, filepath.Join(dir, recycle.FoldDir, "2", "two.txt"), "two")
	put(t, filepath.Join(dir, "a", "placeholder"), "")
	os.Remove(filepath.Join(dir, "a", "placeholder"))
	lines := `{"v":1,"type":"fold"}
{"type":"time","mtime":"2025-01-02T03:04:05Z"}
{"type":"time","path":["a"],"mtime":"2025-01-02T03:04:06Z"}
{"type":"part","n":1,"path":["a","one"]}
{"type":"part","n":2,"path":["b"]}
{"type":"part","n":3,"path":["c"]}
{"type":"part","n":4,"pa`
	if err := os.WriteFile(filepath.Join(dir, recycle.FoldDir, recycle.ManifestName), []byte(lines), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := recycle.Unfold(dir)
	if err != nil || !res.Removed || res.Ignored == "" || len(res.Parts) != 3 {
		t.Fatalf("%+v %v", res, err)
	}
	want := map[int]string{1: recycle.UnfoldRestored, 2: recycle.UnfoldRestored, 3: recycle.UnfoldInPlace}
	for _, p := range res.Parts {
		if p.Result != want[p.N] {
			t.Errorf("part %d: %+v", p.N, p)
		}
	}
	for p, c := range map[string]string{"a/one": "one", "b/two.txt": "two", "c/three.txt": "three", "keep.txt": "keep"} {
		if got, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(p))); err != nil || string(got) != c {
			t.Errorf("%s: %q %v", p, got, err)
		}
	}
	if _, err := os.Lstat(filepath.Join(dir, recycle.FoldDir)); !os.IsNotExist(err) {
		t.Fatal("the fold folder stays")
	}
	if want := time.Date(2025, 1, 2, 3, 4, 6, 0, time.UTC); !mtime(t, filepath.Join(dir, "a")).Equal(want) {
		t.Errorf("the time of a: %v", mtime(t, filepath.Join(dir, "a")))
	}
	if want := time.Date(2025, 1, 2, 3, 4, 5, 0, time.UTC); !mtime(t, dir).Equal(want) {
		t.Errorf("the time of the item: %v", mtime(t, dir))
	}
	// A fold that stopped before it made the manifest leaves an empty folder. Unfold removes it.
	empty := filepath.Join(tempDir(t), "item")
	os.MkdirAll(filepath.Join(empty, recycle.FoldDir), 0o755)
	if res, err := recycle.Unfold(empty); err != nil || !res.Removed {
		t.Fatalf("empty fold: %+v %v", res, err)
	}
}

// TestUnfoldNeverReplaces: an entry at the original path of a part stays. The part stays in the fold.
func TestUnfoldNeverReplaces(t *testing.T) {
	dir := writeManifest(t, `{"v":1,"type":"fold"}`, `{"type":"part","n":1,"path":["x"]}`)
	put(t, filepath.Join(dir, "x"), "the new file of the user")
	res, err := recycle.Unfold(dir)
	if err != nil || res.Removed || len(res.Parts) != 1 || res.Parts[0].Result != recycle.UnfoldKept || res.Parts[0].Why != recycle.WhyExists {
		t.Fatalf("%+v %v", res, err)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "x")); string(got) != "the new file of the user" {
		t.Fatal("unfold replaced an entry")
	}
	if got, _ := os.ReadFile(filepath.Join(dir, recycle.FoldDir, "1")); string(got) != "part one" {
		t.Fatal("the part is gone")
	}
	// A parent that is a file, and a parent that is not there.
	dir = writeManifest(t, `{"v":1,"type":"fold"}`, `{"type":"part","n":1,"path":["f","x"]}`)
	put(t, filepath.Join(dir, "f"), "a file")
	if res, err := recycle.Unfold(dir); err != nil || res.Parts[0].Why != recycle.WhyParentMissing || res.Removed {
		t.Fatalf("%+v %v", res, err)
	}
	dir = writeManifest(t, `{"v":1,"type":"fold"}`, `{"type":"part","n":1,"path":["none","x"]}`)
	if res, err := recycle.Unfold(dir); err != nil || res.Parts[0].Why != recycle.WhyParentMissing {
		t.Fatalf("%+v %v", res, err)
	}
}
