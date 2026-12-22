// Package archtest has the tests of the rules for the code, from DESIGN.md section 4.
package archtest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func root(t *testing.T) string {
	t.Helper()
	d, _ := os.Getwd()
	for {
		if _, err := os.Stat(filepath.Join(d, "go.mod")); err == nil {
			return d
		}
		up := filepath.Dir(d)
		if up == d {
			t.Fatal("no go.mod above the test")
		}
		d = up
	}
}

type call struct{ file, name string }

// calls lists the calls of package functions of the form pkg.Name in the .go files that pass the filter.
func calls(t *testing.T, filter func(rel string) bool) []call {
	t.Helper()
	base := root(t)
	var out []call
	err := filepath.WalkDir(base, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if skipFolder(base, p, d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		rel, _ := filepath.Rel(base, p)
		rel = filepath.ToSlash(rel)
		if !strings.HasSuffix(rel, ".go") || !filter(rel) {
			return nil
		}
		f, err := parser.ParseFile(token.NewFileSet(), p, nil, 0)
		if err != nil {
			t.Fatalf("%s: %v", rel, err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			ce, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			if sel, ok := ce.Fun.(*ast.SelectorExpr); ok {
				if id, ok := sel.X.(*ast.Ident); ok {
					out = append(out, call{rel, id.Name + "." + sel.Sel.Name})
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// diskChanges gives the calls that delete, move or rename a file, make a link, change the content, the mode,
// the owner or the time of an existing file. Only internal/recycle (and the fixture maker) can make them. The
// program makes its own new files with os.OpenFile and O_EXCL (scan --out), which never replaces a file, so
// os.OpenFile and os.Mkdir are not in the list. The one other use of os.OpenFile is the append to feedback.jsonl
// in internal/feedback. It adds a line at the end of the file and never changes a byte that exists. Only that
// package can use O_APPEND (TestOnlyFeedbackAppends).
func diskChanges() map[string]bool {
	banned := map[string]bool{"os.Remove": true, "os.RemoveAll": true, "os.Rename": true,
		// A link, a mode, an owner or a time: the program never changes them on a file of the user.
		"os.Link": true, "os.Symlink": true, "os.Chmod": true, "os.Chown": true, "os.Lchown": true, "os.Chtimes": true,
		// These replace the content of a file that exists.
		"os.Truncate": true, "os.WriteFile": true, "os.Create": true}
	// The Windows functions that delete, move, link or set attributes or times, in the forms of
	// golang.org/x/sys/windows and syscall.
	for _, pkg := range []string{"windows", "syscall"} {
		for _, fn := range []string{"DeleteFile", "RemoveDirectory", "MoveFile", "MoveFileEx", "SHFileOperation",
			"CreateHardLink", "CreateSymbolicLink", "SetFileAttributes", "SetFileTime", "SetFileInformationByHandle"} {
			banned[pkg+"."+fn] = true
			banned[pkg+"."+fn+"W"] = true
		}
	}
	// The functions of golang.org/x/sys/unix and syscall that rename, delete, link, truncate or set modes,
	// owners or times (macOS and Linux).
	for _, pkg := range []string{"unix", "syscall"} {
		for _, fn := range []string{"Renameat2", "RenamexNp", "RenameatxNp", "Renameat", "Rename", "Exchangedata",
			"Unlink", "Unlinkat", "Rmdir", "Link", "Linkat", "Symlink", "Symlinkat", "Truncate", "Ftruncate",
			"Chmod", "Fchmod", "Fchmodat", "Chown", "Fchown", "Lchown", "Fchownat",
			"Utimes", "UtimesNano", "UtimesNanoAt", "Futimes", "Futimesat", "Lutimes"} {
			banned[pkg+"."+fn] = true
		}
	}
	return banned
}

func TestOnlyRecycleChangesTheDisk(t *testing.T) {
	banned := diskChanges()
	n := 0
	for _, c := range calls(t, func(rel string) bool {
		return !strings.HasSuffix(rel, "_test.go") && !strings.HasPrefix(rel, "internal/recycle/") &&
			!strings.HasPrefix(rel, "tools/mkfixture/")
	}) {
		n++
		// A developer tool, not in the program: it writes the model files of this source tree and nothing else.
		if c == (call{"tools/getmodels/main.go", "os.WriteFile"}) {
			continue
		}
		if banned[c.name] {
			t.Errorf("%s calls %s: only internal/recycle can delete, move or rename", c.file, c.name)
		}
	}
	if n == 0 {
		t.Fatal("the test saw no call: the filter is wrong")
	}
}

// TestTheBanSeesTheRecycleCalls: the ban list must name the real calls of internal/recycle, else the test
// above would not see such a call in another package.
func TestTheBanSeesTheRecycleCalls(t *testing.T) {
	banned := diskChanges()
	found := map[string]bool{}
	for _, c := range calls(t, func(rel string) bool {
		return !strings.HasSuffix(rel, "_test.go") && strings.HasPrefix(rel, "internal/recycle/")
	}) {
		if banned[c.name] {
			found[c.name] = true
		}
	}
	for _, want := range []string{"windows.MoveFileEx", "windows.SetFileTime", "unix.Renameat2", "unix.RenamexNp",
		"unix.UtimesNanoAt", "unix.Unlink", "os.Remove", "os.Rename", "os.Link"} {
		if !found[want] {
			t.Errorf("the walk did not find %s in internal/recycle", want)
		}
	}
}

// TestOnlyFeedbackAppends: the flag O_APPEND (of os, syscall or unix) appears only in internal/feedback, in a
// file that is not a test. A file of the user is never opened for append by another package.
func TestOnlyFeedbackAppends(t *testing.T) {
	base := root(t)
	n := 0
	err := filepath.WalkDir(base, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if skipFolder(base, p, d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		rel, _ := filepath.Rel(base, p)
		rel = filepath.ToSlash(rel)
		if !strings.HasSuffix(rel, ".go") || strings.HasSuffix(rel, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(token.NewFileSet(), p, nil, 0)
		if err != nil {
			t.Fatalf("%s: %v", rel, err)
		}
		ast.Inspect(f, func(node ast.Node) bool {
			if sel, ok := node.(*ast.SelectorExpr); ok && sel.Sel.Name == "O_APPEND" {
				if strings.HasPrefix(rel, "internal/feedback/") {
					n++
				} else {
					t.Errorf("%s uses O_APPEND: only internal/feedback can", rel)
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if n == 0 {
		t.Fatal("the walk did not find O_APPEND in internal/feedback")
	}
}

func TestOnlyEnvReadsTheEnvironment(t *testing.T) {
	banned := map[string]bool{"os.Getenv": true, "os.LookupEnv": true, "os.UserHomeDir": true,
		"os.UserCacheDir": true, "os.UserConfigDir": true}
	for _, c := range calls(t, func(rel string) bool {
		return !strings.HasSuffix(rel, "_test.go") && !strings.HasPrefix(rel, "internal/env/") &&
			!strings.HasPrefix(rel, "cmd/ravager/")
	}) {
		if banned[c.name] {
			t.Errorf("%s calls %s: use internal/env", c.file, c.name)
		}
	}
}

func TestTheScannerSeesAFile(t *testing.T) {
	// The check above must see real code: make sure the walk finds the engine.
	found := false
	for _, c := range calls(t, func(rel string) bool { return strings.HasPrefix(rel, "internal/engine/") }) {
		if c.name == "time.Now" {
			found = true
		}
	}
	if !found {
		t.Fatal("the walk did not find time.Now in internal/engine")
	}
}

// imports lists the imports of the non-test .go files: the file and the import path.
func imports(t *testing.T) []call {
	t.Helper()
	base := root(t)
	var out []call
	err := filepath.WalkDir(base, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if skipFolder(base, p, d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		rel, _ := filepath.Rel(base, p)
		rel = filepath.ToSlash(rel)
		if !strings.HasSuffix(rel, ".go") || strings.HasSuffix(rel, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(token.NewFileSet(), p, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatalf("%s: %v", rel, err)
		}
		for _, im := range f.Imports {
			out = append(out, call{rel, strings.Trim(im.Path.Value, `"`)})
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// TestOnlyTheCommandUsesTheRealBin: only cmd/ravager makes the real bins: the Recycle Bin of Windows
// (internal/recycle/shell) and the Trash of macOS and Linux (internal/recycle/trash). No non-test code uses the
// fake bin. The engine gets the bin through the interface of internal/recycle.
func TestOnlyTheCommandUsesTheRealBin(t *testing.T) {
	n := map[string]int{}
	for _, im := range imports(t) {
		switch {
		case im.name == "ravager/internal/recycle/shell" || im.name == "ravager/internal/recycle/trash":
			n[im.name]++
			if !strings.HasPrefix(im.file, "cmd/ravager/") {
				t.Errorf("%s imports the real bin %s: only cmd/ravager can", im.file, im.name)
			}
		case im.name == "ravager/internal/recycle/fakebin":
			t.Errorf("%s imports the fake bin: only tests can", im.file)
		case im.name == "ravager/internal/recycle" && !strings.HasPrefix(im.file, "cmd/ravager/") &&
			!strings.HasPrefix(im.file, "internal/engine/") && !strings.HasPrefix(im.file, "internal/recycle/"):
			t.Errorf("%s imports internal/recycle: only the command and the engine can", im.file)
		}
	}
	for _, b := range []string{"ravager/internal/recycle/shell", "ravager/internal/recycle/trash"} {
		if n[b] == 0 {
			t.Fatalf("no file imports %s: the filter is wrong", b)
		}
	}
}

// TestTheProgramHasNoNetworkCode: only the tools of the developer (tools/getmodels) can use the network.
func TestTheProgramHasNoNetworkCode(t *testing.T) {
	for _, im := range imports(t) {
		inProgram := strings.HasPrefix(im.file, "cmd/") || strings.HasPrefix(im.file, "internal/")
		if inProgram && (im.name == "net" || im.name == "net/http" || im.name == "net/rpc" || im.name == "crypto/tls") {
			t.Errorf("%s imports %s: the program has no network code", im.file, im.name)
		}
	}
}

// skipFolder tells if the walk must not enter a folder. The go tool ignores each folder whose name starts with
// a dot, so the walk ignores them too (for example .git and .claude/worktrees, which holds copies of the
// source). The folders tmp, bin and train hold no source of the program.
func skipFolder(base, path, name string) bool {
	if path == base {
		return false
	}
	if strings.HasPrefix(name, ".") {
		return true
	}
	switch name {
	case "tmp", "bin", "train":
		return true
	}
	return false
}
