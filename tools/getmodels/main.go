// Command getmodels gets the models of Ravager from Hugging Face before a build.
//
//	go run ./tools/getmodels [--check]
//
// models.json names the repository, one fixed revision and the SHA-256 of each file. A file in internal/rank/model
// that has the correct SHA-256 stays, and then the command does not use the network. Another file is downloaded,
// and it is written only when its SHA-256 is correct. --check downloads nothing: the exit code is 1 when a file is
// missing or different. This tool is not part of the program. Ravager itself has no network code.
package main

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"time"
)

//go:embed models.json
var manifestJSON []byte

// maxSize is the largest model file that the tool accepts.
const maxSize = 64 << 20

type manifest struct {
	Repo     string            `json:"repo"`
	Revision string            `json:"revision"`
	Files    map[string]string `json:"files"`
}

func main() {
	check := false
	for _, a := range os.Args[1:] {
		if a != "--check" && a != "-check" {
			fmt.Fprintln(os.Stderr, "usage: getmodels [--check]")
			os.Exit(1)
		}
		check = true
	}
	var m manifest
	err := json.Unmarshal(manifestJSON, &m)
	if err == nil {
		dir := filepath.Join("internal", "rank", "model")
		if _, e := os.Stat(filepath.Join("internal", "rank", "model.go")); e != nil {
			err = fmt.Errorf("run this command in the folder of the Ravager source: %w", e)
		} else {
			err = run(m, "https://huggingface.co", dir, check, os.Stdout)
		}
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "getmodels:", err)
		os.Exit(1)
	}
}

func sum(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

// run makes the files in dir agree with m. base is the address of the server.
func run(m manifest, base, dir string, check bool, w io.Writer) error {
	names := make([]string, 0, len(m.Files))
	for n := range m.Files {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		p := filepath.Join(dir, n)
		if b, err := os.ReadFile(p); err == nil && sum(b) == m.Files[n] {
			fmt.Fprintf(w, "ok    %s\n", n)
			continue
		}
		if check {
			return fmt.Errorf("%s is missing or is not the version in models.json", p)
		}
		b, err := get(fmt.Sprintf("%s/%s/resolve/%s/%s", base, m.Repo, m.Revision, n))
		if err != nil {
			return err
		}
		if s := sum(b); s != m.Files[n] {
			return fmt.Errorf("%s: the download has the SHA-256 %s, not %s. Nothing was written", n, s, m.Files[n])
		}
		if err := os.WriteFile(p, b, 0o644); err != nil {
			return err
		}
		fmt.Fprintf(w, "new   %s (%d bytes)\n", n, len(b))
	}
	return nil
}

func get(url string) ([]byte, error) {
	c := http.Client{Timeout: 2 * time.Minute}
	r, err := c.Get(url)
	if err != nil {
		return nil, err
	}
	defer r.Body.Close()
	if r.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", url, r.Status)
	}
	b, err := io.ReadAll(io.LimitReader(r.Body, maxSize+1))
	if err == nil && len(b) > maxSize {
		err = fmt.Errorf("%s: the file is too large", url)
	}
	return b, err
}
