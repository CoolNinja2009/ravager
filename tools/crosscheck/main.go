// Command crosscheck builds and vets Ravager for each system and processor.
//
//	go run ./tools/crosscheck
//
// It runs "go build ./..." and "go vet ./..." for windows, darwin and linux, each with amd64 and arm64. "go vet"
// also compiles the tests of that system. It prints one line for each run and the errors. The exit code is 1
// when a run fails.
package main

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// targets lists the systems and processors of Ravager.
var targets = [][2]string{
	{"windows", "amd64"}, {"windows", "arm64"},
	{"darwin", "amd64"}, {"darwin", "arm64"},
	{"linux", "amd64"}, {"linux", "arm64"},
}

func main() {
	failed := 0
	for _, t := range targets {
		for _, cmd := range [][]string{{"build", "./..."}, {"vet", "./..."}} {
			c := exec.Command("go", cmd...)
			c.Env = childEnv(t[0], t[1])
			b, err := c.CombinedOutput()
			name := fmt.Sprintf("%s/%s go %s", t[0], t[1], strings.Join(cmd, " "))
			if err != nil {
				failed++
				fmt.Printf("FAIL %s: %v\n", name, err)
				if s := strings.TrimSpace(string(b)); s != "" {
					fmt.Println(s)
				}
				continue
			}
			fmt.Printf("ok   %s\n", name)
		}
	}
	if failed > 0 {
		fmt.Printf("%d of %d runs failed\n", failed, 2*len(targets))
		os.Exit(1)
	}
	fmt.Printf("all %d runs passed\n", 2*len(targets))
}

// childEnv gives the environment of the process with GOOS, GOARCH and CGO_ENABLED=0.
func childEnv(goos, goarch string) []string {
	var out []string
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		switch strings.ToUpper(k) {
		case "GOOS", "GOARCH", "CGO_ENABLED":
			continue
		}
		out = append(out, kv)
	}
	return append(out, "GOOS="+goos, "GOARCH="+goarch, "CGO_ENABLED=0")
}
