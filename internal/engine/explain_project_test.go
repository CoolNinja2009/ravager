package engine

import (
	"context"
	"testing"

	"ravager/internal/out"
)

// TestExplainSeesTheOtherBuildFolders: a project with two regenerable folders (cmakeproj has build and
// build-debug, both 3 days old). The scan does not count one as a source file of the other, so the project
// is not active. Explain must give the same group.
func TestExplainSeesTheOtherBuildFolders(t *testing.T) {
	f := build(t)
	res := runScan(t, f, f.Env, Options{}, nil)
	eng := newEngine(t, f.Env, out.Discard{})
	for _, rel := range []string{f.H("source/repos/cmakeproj/build"), f.H("source/repos/cmakeproj/build-debug"),
		f.H("source/repos/dotnet/App/bin"), f.H("source/repos/gradleproj/.gradle")} {
		d, ok := res.cands[rel]
		if !ok {
			t.Fatalf("the scan has no %s", rel)
		}
		ex := eng.Explain(context.Background(), d.Path)
		if ex.Item == nil || ex.Item.Group != d.Group || d.Group != "safe" {
			t.Errorf("%s: explain %+v, scan group %s", rel, ex.Item, d.Group)
		}
	}
}
