package recycle

import (
	"errors"
	"io/fs"
	"testing"
	"time"
)

var errNoFlagTest = errors.New("the flag is not supported")

type fakeInfo struct{}

func (fakeInfo) Name() string       { return "x" }
func (fakeInfo) Size() int64        { return 0 }
func (fakeInfo) Mode() fs.FileMode  { return 0 }
func (fakeInfo) ModTime() time.Time { return time.Time{} }
func (fakeInfo) IsDir() bool        { return false }
func (fakeInfo) Sys() any           { return nil }

// TestRenameFallback: when the file system does not have the flag, the rename reads the target without a
// follow of a link, and uses a plain rename only when the target does not exist.
func TestRenameFallback(t *testing.T) {
	isNoFlag := func(err error) bool { return errors.Is(err, errNoFlagTest) }
	cases := []struct {
		name      string
		noReplace error
		lstat     error // nil: the target exists
		wantPlain bool
		want      error
	}{
		{"the flag works", nil, nil, false, nil},
		{"the target exists (flag)", fs.ErrExist, nil, false, fs.ErrExist},
		{"another error (flag)", errors.New("EXDEV"), nil, false, nil},
		{"no flag, the target exists", errNoFlagTest, nil, false, fs.ErrExist},
		{"no flag, the target is free", errNoFlagTest, fs.ErrNotExist, true, nil},
		{"no flag, the target cannot be read", errNoFlagTest, fs.ErrPermission, false, fs.ErrPermission},
	}
	for _, c := range cases {
		plain := false
		var lstatPath string
		err := renameWithFallback("/a/src", "/a/dst",
			func(src, dst string) error { return c.noReplace },
			isNoFlag,
			func(p string) (fs.FileInfo, error) {
				lstatPath = p
				if c.lstat != nil {
					return nil, c.lstat
				}
				return fakeInfo{}, nil
			},
			func(src, dst string) error { plain = true; return nil })
		if plain != c.wantPlain {
			t.Errorf("%s: plain rename %v", c.name, plain)
		}
		switch {
		case c.want != nil && !errors.Is(err, c.want):
			t.Errorf("%s: %v, want %v", c.name, err, c.want)
		case c.want == nil && (c.noReplace == nil || c.wantPlain) && err != nil:
			t.Errorf("%s: %v", c.name, err)
		case c.name == "another error (flag)" && (err == nil || err.Error() != "EXDEV"):
			t.Errorf("%s: %v", c.name, err)
		}
		if errors.Is(c.noReplace, errNoFlagTest) && lstatPath == "" {
			t.Errorf("%s: the target was not read", c.name)
		}
		if !errors.Is(c.noReplace, errNoFlagTest) && lstatPath != "" {
			t.Errorf("%s: the target was read without need", c.name)
		}
	}
}
