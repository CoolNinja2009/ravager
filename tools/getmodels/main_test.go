package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

// TestManifestAgreesWithTheModels: the files in the program are the files that models.json names. After a new
// training, upload the models and change models.json.
func TestManifestAgreesWithTheModels(t *testing.T) {
	var m manifest
	if err := json.Unmarshal(manifestJSON, &m); err != nil {
		t.Fatal(err)
	}
	if len(m.Files) != 2 || len(m.Revision) != 40 {
		t.Fatalf("models.json: %+v", m)
	}
	if err := run(m, "http://127.0.0.1:0", filepath.Join("..", "..", "internal", "rank", "model"), true, io.Discard); err != nil {
		t.Fatal(err)
	}
}

func TestRun(t *testing.T) {
	body, hits := "good", 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if r.URL.Path != "/a/b/resolve/rev/x.bin" {
			http.NotFound(w, r)
			return
		}
		io.WriteString(w, body)
	}))
	defer s.Close()
	dir := t.TempDir()
	p := filepath.Join(dir, "x.bin")
	m := manifest{Repo: "a/b", Revision: "rev", Files: map[string]string{"x.bin": sum([]byte("good"))}}

	if run(m, s.URL, dir, true, io.Discard) == nil || hits != 0 {
		t.Fatal("--check accepted a missing file or used the network")
	}
	if err := run(m, s.URL, dir, false, io.Discard); err != nil || hits != 1 {
		t.Fatalf("download: %v, %d requests", err, hits)
	}
	if err := run(m, s.URL, dir, false, io.Discard); err != nil || hits != 1 {
		t.Fatalf("a correct file was downloaded again: %v, %d requests", err, hits)
	}
	os.WriteFile(p, []byte("old"), 0o644)
	body = "bad"
	if run(m, s.URL, dir, false, io.Discard) == nil {
		t.Fatal("a wrong SHA-256 was accepted")
	}
	if b, _ := os.ReadFile(p); string(b) != "old" {
		t.Fatalf("a bad download replaced the file: %q", b)
	}
	m.Repo = "no/repo"
	if run(m, s.URL, dir, false, io.Discard) == nil {
		t.Fatal("a 404 was accepted")
	}
}
