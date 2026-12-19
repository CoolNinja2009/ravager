package recycle

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var errNoFlagTest = errors.New("the flag is not supported")

// TestRenameChecked: the rename makes one call of the rename without a replace, and no other call. When the
// file system does not have the flag, the rename fails.
func TestRenameChecked(t *testing.T) {
	isNoFlag := func(err error) bool { return errors.Is(err, errNoFlagTest) }
	errXDev := errors.New("EXDEV")
	cases := []struct {
		name      string
		noReplace error
		want      error // nil: no error
		wantText  string
	}{
		{"the flag works", nil, nil, ""},
		{"the target exists", fs.ErrExist, fs.ErrExist, ""},
		{"another error comes back unchanged", errXDev, errXDev, "EXDEV"},
		{"no flag", errNoFlagTest, errNoFlagTest, "so the item stays"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			calls := 0
			err := renameChecked("/a/src", "/a/dst", func(src, dst string) error {
				calls++
				if src != "/a/src" || dst != "/a/dst" {
					t.Errorf("the call got %s and %s", src, dst)
				}
				return c.noReplace
			}, isNoFlag)
			if calls != 1 {
				t.Errorf("%d calls of the rename, want 1", calls)
			}
			switch {
			case c.want == nil && err != nil:
				t.Fatalf("error %v", err)
			case c.want != nil && !errors.Is(err, c.want):
				t.Fatalf("error %v, want %v", err, c.want)
			case c.wantText != "" && !strings.Contains(err.Error(), c.wantText):
				t.Fatalf("error %q has not %q", err, c.wantText)
			}
			if c.want == errXDev && err != errXDev {
				t.Fatalf("error %v is not the error of the call", err)
			}
		})
	}
}

// TestNoPlainRename: no file of internal/recycle or internal/recycle/trash (the tests excluded) calls
// os.Rename. A plain rename can replace an entry that another program makes at the target.
func TestNoPlainRename(t *testing.T) {
	n := 0
	for _, dir := range []string{".", "trash"} {
		files, err := filepath.Glob(filepath.Join(dir, "*.go"))
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range files {
			if strings.HasSuffix(f, "_test.go") {
				continue
			}
			b, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			n++
			if strings.Contains(string(b), "os.Rename(") {
				t.Errorf("%s calls os.Rename: use RenameNoReplace", f)
			}
		}
	}
	if n == 0 {
		t.Fatal("the test read no file")
	}
}
