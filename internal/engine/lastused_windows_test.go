package engine

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A scanner of viruses or an indexer reads the new files of a fixture a few seconds after they were made, and
// sets their access time to now. The write time stays old. A second scan then must give the same last_used and
// the same text as the first scan (the access time is not a use so soon after the files arrived).
func TestRepeatedScansGiveTheSameLastUsed(t *testing.T) {
	f := build(t)
	f.Env.LastAccess = true
	first := runScan(t, f, f.Env, Options{}, nil)
	if len(first.cands) == 0 {
		t.Fatal("no candidates")
	}
	touched := 0
	for rel, c := range first.cands {
		if c.Kind != "dir" {
			continue
		}
		filepath.WalkDir(c.Path, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			fi, err := d.Info()
			if err != nil {
				return nil
			}
			// Set the access time to now and keep the write time, as a scanner does.
			if err := os.Chtimes(p, time.Now(), fi.ModTime()); err == nil {
				touched++
			}
			return nil
		})
		_ = rel
	}
	if touched == 0 {
		t.Fatal("no file was touched")
	}
	second := runScan(t, f, f.Env, Options{}, nil)
	if len(second.cands) != len(first.cands) {
		t.Fatalf("the second scan has %d candidates, the first %d", len(second.cands), len(first.cands))
	}
	for rel, a := range first.cands {
		b, ok := second.cands[rel]
		if !ok {
			t.Errorf("%s is missing in the second scan", rel)
			continue
		}
		if a.LastUsed != b.LastUsed || a.Text != b.Text {
			t.Errorf("%s: first scan %q, second scan %q", rel, a.Text, b.Text)
		}
	}
}
