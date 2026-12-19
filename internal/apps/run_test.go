package apps

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

// TestMain lets the test program act as a small program that gives output, fails, waits or floods. The variable
// RAVAGER_APPS_HELPER chooses what it does.
func TestMain(m *testing.M) {
	switch os.Getenv("RAVAGER_APPS_HELPER") {
	case "rpm":
		fmt.Print(strings.Join(os.Args[1:], "|") + "\nbash\n(none)\nvim-minimal\n")
		os.Exit(0)
	case "fail":
		fmt.Print("partial\n")
		os.Exit(3)
	case "sleep":
		time.Sleep(30 * time.Second)
		os.Exit(0)
	case "flood":
		for i := 0; i < 100000; i++ {
			if _, err := fmt.Print(strings.Repeat("x", 1000) + "\n"); err != nil {
				os.Exit(0)
			}
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func lookup(name string) (string, error) { return os.Args[0], nil }

func TestQueryRPM(t *testing.T) {
	t.Setenv("RAVAGER_APPS_HELPER", "rpm")
	names, failed := queryRPM(lookup)
	if failed || len(names) != 3 || names[0] != `-qa|--qf|%{NAME}\n` || names[1] != "bash" || names[2] != "vim-minimal" {
		t.Errorf("names %q failed %v", names, failed)
	}
	// No rpm: no names and no failure.
	if names, failed := queryRPM(func(string) (string, error) { return "", os.ErrNotExist }); failed || names != nil {
		t.Errorf("no rpm: %q %v", names, failed)
	}
	t.Setenv("RAVAGER_APPS_HELPER", "fail")
	if names, failed := queryRPM(lookup); !failed || names != nil {
		t.Errorf("a failed rpm: %q %v", names, failed)
	}
}

func TestRunReadOnlyLimits(t *testing.T) {
	t.Setenv("RAVAGER_APPS_HELPER", "sleep")
	start := time.Now()
	if _, err := runReadOnly(os.Args[0], nil, 300*time.Millisecond, 1<<20); err == nil {
		t.Error("a program that waits was not stopped")
	}
	if time.Since(start) > 10*time.Second {
		t.Errorf("the time limit took %v", time.Since(start))
	}
	t.Setenv("RAVAGER_APPS_HELPER", "flood")
	if _, err := runReadOnly(os.Args[0], nil, 10*time.Second, 10000); err == nil {
		t.Error("too much output was accepted")
	}
}
