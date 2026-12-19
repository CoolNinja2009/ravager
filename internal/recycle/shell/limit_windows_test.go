//go:build windows

package shell

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"unicode/utf16"

	"ravager/internal/env"
	"ravager/internal/recycle"
)

// TestRealBinPathLimit is the experiment for the path limit of the Recycle Bin (DESIGN.md section 8, "Long
// paths", and section 12). It uses the REAL Recycle Bin and runs only with RAVAGER_REAL_BIN=1. Each trial
// makes a new fixture item ravager-fixture-lim-* directly in the system temporary folder. The item holds one
// relative path of a known length (a chain of folders, then a file or a folder). The trial calls the shell
// with the sink. A refused item stays at its place, and the test checks that it is complete. An item that
// the bin takes stays in the bin.
//
// For each kind of item, a binary search finds the largest relative path that the bin takes. The log gives
// the numbers and the rule that they agree with.
func TestRealBinPathLimit(t *testing.T) {
	s := realBin(t)
	bin, err := userBin(os.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	// The path of an item in the bin is <bin>\$R + 6 characters + the extension of the item.
	binItem := u16(bin) + 1 + 8
	t.Logf("folder of the user in the bin: %s (%d characters); an item in the bin without an extension: %d characters", bin, u16(bin), binItem)

	type kind struct {
		name   string
		extra  string // added to the name of the item
		leaf   string // "file" or "dir"
		single bool   // the relative path is one name
	}
	kinds := []kind{
		{name: "short item, file", leaf: "file"},
		{name: "short item, folder", leaf: "dir"},
		{name: "long item, file", extra: "-" + strings.Repeat("b", 100), leaf: "file"},
		{name: "long item, folder", extra: "-" + strings.Repeat("b", 100), leaf: "dir"},
		{name: "item with an extension, file", extra: "." + strings.Repeat("e", 60), leaf: "file"},
		{name: "short item, one long file name", leaf: "file", single: true},
	}
	for _, k := range kinds {
		var item0 string
		try := func(n int) bool {
			item := newLimitItem(t, k.extra)
			item0 = item
			rel := relOfLength(n, k.single)
			leaf := filepath.Join(item, rel)
			if k.leaf == "dir" {
				if err := os.MkdirAll(env.Long(leaf), 0o755); err != nil {
					t.Fatalf("mkdir %d: %v", n, err)
				}
			} else {
				write(t, leaf, 10)
			}
			res, err := s.move(item)
			_, statErr := os.Lstat(env.Long(item))
			taken := err == nil && !res.Refused && !res.Unexpected && res.BinPath != "" && os.IsNotExist(statErr)
			if !taken {
				if _, e := os.Lstat(env.Long(leaf)); e != nil {
					t.Fatalf("a refused item lost its content: %s (%v); %+v %v", leaf, e, res, err)
				}
			}
			t.Logf("  %s: item %d, relative %d, full %d, in the bin %d: taken %v (hr 0x%08X refused %v post %v bin %s)",
				k.name, u16(item), n, u16(item)+1+n, u16(res.BinPath)+1+n, taken, res.HR, res.Refused, res.Post, res.BinPath)
			return taken
		}
		lo, hi := 1, 320
		if k.single {
			hi = 255
		}
		if !try(lo) {
			t.Logf("%s: the bin refuses the shortest path", k.name)
			continue
		}
		if try(hi) {
			t.Logf("%s: the bin takes %d", k.name, hi)
			continue
		}
		for hi-lo > 1 {
			mid := (lo + hi) / 2
			if try(mid) {
				lo = mid
			} else {
				hi = mid
			}
		}
		il := u16(item0)
		t.Logf("RESULT %s: item path %d characters, largest relative path %d (full path %d, path in the bin %d)",
			k.name, il, lo, il+1+lo, binItem+u16(filepath.Ext(item0))+1+lo)
	}
}

// newLimitItem makes the name of a new item ravager-fixture-lim-<random><extra> in the temporary folder.
func newLimitItem(t *testing.T, extra string) string {
	t.Helper()
	b := make([]byte, 4)
	rand.Read(b)
	p := filepath.Join(os.TempDir(), "ravager-fixture-lim-"+hex.EncodeToString(b)+extra)
	t.Cleanup(func() { os.RemoveAll(env.Long(p)) })
	return p
}

// relOfLength gives a relative path of n characters: names of at most 50 characters with separators, or one
// name of n characters.
func relOfLength(n int, single bool) string {
	if single {
		return strings.Repeat("s", n)
	}
	var parts []string
	for n > 0 {
		k := n
		if k > 50 {
			k = 50
		}
		if n-k == 1 { // no name of 0 characters
			k--
		}
		parts = append(parts, strings.Repeat(string(rune('a'+len(parts)%26)), k))
		n -= k + 1
	}
	return strings.Join(parts, `\`)
}

func u16(s string) int { return len(utf16.Encode([]rune(s))) }

// looseBin is the real bin with a path limit that is too large, so the plan does not fold enough.
type looseBin struct {
	*Shell
	extra int
}

func (l looseBin) PathLimit(path string) int { return l.Shell.PathLimit(path) + l.extra }

// TestRealBinFoldUndo: the limit of the plan is wrong (too large). The mover folds one part, the real bin
// refuses the item (the sink stops the permanent delete), and the mover undoes the fold. The item is complete
// and as before. It runs only with RAVAGER_REAL_BIN=1 and uses a fixture item ravager-fixture-fold-*.
func TestRealBinFoldUndo(t *testing.T) {
	s := realBin(t)
	b := make([]byte, 4)
	rand.Read(b)
	item := filepath.Join(os.TempDir(), "ravager-fixture-fold-"+hex.EncodeToString(b))
	t.Cleanup(func() { os.RemoveAll(env.Long(item)) })
	real := s.PathLimit(item)
	lb := looseBin{s, 40}
	// A path that the loose plan folds, and a path that it leaves, but that the bin refuses.
	write(t, filepath.Join(item, "x", relOfLength(lb.PathLimit(item)+20-2, false)), 10)
	write(t, filepath.Join(item, "y", relOfLength(real+limitMargin+5-2, false)), 10)
	write(t, filepath.Join(item, "short.txt"), 10)
	before := listTree(t, item)
	out, err := recycle.New(lb).Move(item)
	t.Logf("move with a loose limit: %+v %v", out, err)
	if err == nil || recycle.IsFatal(err) || recycle.WhyOf(err) != recycle.WhyPermanent {
		t.Fatalf("the bin must refuse the item: %v", err)
	}
	if after := listTree(t, item); strings.Join(before, "\n") != strings.Join(after, "\n") {
		t.Fatalf("the item is not as before:\n%s\n---\n%s", strings.Join(before, "\n"), strings.Join(after, "\n"))
	}
	// With the real limit, the fold makes the item fit, and the item goes to the bin.
	out, err = recycle.New(s).Move(item)
	t.Logf("move with the real limit: %+v %v", out, err)
	if err != nil || out.Folded == 0 || out.BinPath == "" {
		t.Fatalf("%+v %v", out, err)
	}
}

// listTree gives the relative path, the size of each file and the time of each entry below root.
func listTree(t *testing.T, root string) []string {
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
		size := fi.Size()
		if fi.IsDir() {
			size = 0
		}
		rel, _ := filepath.Rel(env.Long(root), p)
		l = append(l, fmt.Sprintf("%s %d %d", rel, size, fi.ModTime().UnixNano()))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(l)
	return l
}
