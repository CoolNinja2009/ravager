// Command mkfixture builds a fake profile for the tests of Ravager.
//
//	go run ./tools/mkfixture <folder> [--protected]
//
// The folder must be new or empty, and inside the system temporary folder or the folder tmp of the repository.
package main

import (
	"fmt"
	"os"

	"ravager/tools/mkfixture/fixture"
)

func main() {
	var folder string
	protected := false
	for _, a := range os.Args[1:] {
		switch a {
		case "--protected":
			protected = true
		default:
			folder = a
		}
	}
	if folder == "" {
		fmt.Fprintln(os.Stderr, "usage: mkfixture <folder> [--protected]")
		os.Exit(1)
	}
	build := fixture.Build
	if protected {
		build = fixture.BuildProtected
	}
	f, err := build(folder)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Printf("Fixture is ready: %s\nProfile: %s\n", f.Root, f.Env.Folder("home"))
}
