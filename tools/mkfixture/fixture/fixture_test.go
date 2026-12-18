package fixture

import (
	"os"
	"path/filepath"
	"testing"

	"ravager/internal/env"
)

func TestRefusesFolderOutsideTemp(t *testing.T) {
	home, _ := os.UserHomeDir()
	for _, p := range []string{home, filepath.Join(home, "Documents", "fx"), `C:\`, `C:\fx-not-temp`, os.TempDir()} {
		if err := CheckRoot(p); err == nil {
			t.Errorf("CheckRoot(%s) accepted the folder", p)
		}
		if _, err := Build(p); err == nil {
			t.Errorf("Build(%s) accepted the folder", p)
		}
	}
}

func TestRefusesNotEmptyFolder(t *testing.T) {
	root := filepath.Join(t.TempDir(), "fx")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := CheckRoot(root); err != nil {
		t.Fatalf("an empty folder: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "a"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Build(root); err == nil {
		t.Fatal("Build wrote into a folder that is not empty")
	}
}

func TestBuildWritesExpected(t *testing.T) {
	f, err := Build(filepath.Join(t.TempDir(), "fx"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(f.Root, "expected.json")); err != nil {
		t.Fatal(err)
	}
	if len(f.LongPath) <= 260 || len(f.Expected.Candidates) < 30 {
		t.Fatalf("long %d candidates %d", len(f.LongPath), len(f.Expected.Candidates))
	}
	if _, err := os.Stat(env.Long(f.LongPath)); err != nil {
		t.Fatalf("the long path file: %v", err)
	}
}
