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
			switch d.Name() {
			case ".git", "tmp", "bin", "train":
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

func TestOnlyRecycleChangesTheDisk(t *testing.T) {
	banned := map[string]bool{"os.Remove": true, "os.RemoveAll": true, "os.Rename": true}
	n := 0
	for _, c := range calls(t, func(rel string) bool {
		return !strings.HasSuffix(rel, "_test.go") && !strings.HasPrefix(rel, "internal/recycle/") &&
			!strings.HasPrefix(rel, "tools/mkfixture/")
	}) {
		n++
		if banned[c.name] {
			t.Errorf("%s calls %s: only internal/recycle can delete, move or rename", c.file, c.name)
		}
	}
	if n == 0 {
		t.Fatal("the test saw no call: the filter is wrong")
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
