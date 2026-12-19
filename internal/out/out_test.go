package out

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"ravager/internal/env"
)

func TestJSONLinesHaveVersionAndType(t *testing.T) {
	var buf bytes.Buffer
	j := NewJSON(&buf, nil)
	j.Hello(Hello{Tool: "ravager", Version: "0.1.0", Rules: "x", Models: "none", OS: "windows"})
	j.Candidate(Candidate{Detail: Detail{Path: `\\?\C:\a\b`, Group: "safe"}})
	j.Skipped(Skipped{Path: `\\?\C:\a\l`, Why: "reparse"})
	j.Done(Done{Candidates: 1})
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != 4 {
		t.Fatalf("lines = %d", len(lines))
	}
	for _, l := range lines {
		var m map[string]any
		if err := json.Unmarshal([]byte(l), &m); err != nil {
			t.Fatal(err)
		}
		if m["v"] != float64(1) || m["type"] == nil {
			t.Fatalf("bad line %s", l)
		}
		if strings.Contains(l, `?`) && strings.Contains(l, `C:`) {
			t.Fatalf("prefix in output: %s", l)
		}
	}
	if !strings.Contains(lines[1], `"reasons":[]`) || !strings.Contains(lines[1], `"blocked_by":[]`) {
		t.Fatalf("empty lists must be arrays: %s", lines[1])
	}
}

func TestTableSortedBySize(t *testing.T) {
	var buf, errb bytes.Buffer
	tb := NewTableFor(&buf, &errb, env.Windows)
	tb.Candidate(Candidate{Detail: Detail{Path: `C:\small`, Size: 10}})
	tb.Candidate(Candidate{Detail: Detail{Path: `C:\big`, Size: 1 << 30}})
	tb.Done(Done{Candidates: 2})
	if strings.Index(buf.String(), `C:\big`) > strings.Index(buf.String(), `C:\small`) {
		t.Fatalf("not sorted:\n%s", buf.String())
	}
}

func TestHumanSize(t *testing.T) {
	if HumanSize(512) != "512 B" || HumanSize(1536) != "1.5 KiB" || HumanSize(3<<30) != "3.0 GiB" {
		t.Fatal(HumanSize(512), HumanSize(1536), HumanSize(3<<30))
	}
}

func TestTableOneLineForEachProject(t *testing.T) {
	var buf, errb bytes.Buffer
	tb := NewTableFor(&buf, &errb, env.Windows)
	c := func(path, project, rule, app, group string, size int64) {
		tb.Candidate(Candidate{Detail: Detail{Path: path, Project: project, Rule: rule, App: app, Group: group, Category: "build", Size: size}})
	}
	c(`C:\p\a\node_modules`, `C:\p\a`, "node", "Node.js", "safe", 100)
	c(`C:\p\a\.angular`, `C:\p\a`, "node", "Node.js", "review", 50)
	c(`C:\p\c\target`, `C:\p\c`, "rust-cargo", "Rust", "safe", 40)
	c(`C:\p\c\node_modules`, `C:\p\c`, "node", "Node.js", "safe", 40)
	c(`C:\p\c\.venv`, `C:\p\c`, "python-env", "Python", "safe", 40)
	c(`C:\p\b\target`, `C:\p\b`, "rust-cargo", "Rust", "safe", 10)
	c(`C:\cache`, "", "npm-cache", "npm", "safe", 1000)
	// Same parent, app and group: one row. Different rules: the app name.
	c(`C:\r\x\Cache`, "", "electron-cache", "Electron app", "review", 7)
	c(`C:\r\x\GPUCache`, "", "electron-gpu-cache", "Electron app", "review", 7)
	c(`C:\t\one`, "", "temp-old", "Windows", "review", 5)
	c(`C:\t\two`, "", "temp-old", "Windows", "review", 5)
	tb.Done(Done{Candidates: 11})
	o := buf.String()
	for _, p := range []string{`C:\p\a\node_modules`, `C:\p\a\.angular`, `C:\p\c\target`, `C:\r\x\Cache`, `C:\t\one`} {
		if strings.Contains(o, p) {
			t.Errorf("the table has the folder %s:\n%s", p, o)
		}
	}
	line := func(sub string) string {
		for _, l := range strings.Split(o, "\n") {
			if strings.Contains(l, sub) {
				return l
			}
		}
		return ""
	}
	if l := line(`C:\p\a`); !strings.Contains(l, "node (2 folders)") || !strings.Contains(l, "150 B") || !strings.Contains(l, "review") {
		t.Errorf("project a: %q", l)
	}
	if l := line(`C:\p\c`); !strings.Contains(l, "node+python-env... (3 folders)") {
		t.Errorf("project c: %q", l)
	}
	if l := line(`C:\p\b\target`); !strings.Contains(l, "rust-cargo") {
		t.Errorf("project b must be a normal row: %q", l)
	}
	if l := line(`C:\r\x`); !strings.Contains(l, "Electron app (2 folders)") || !strings.Contains(l, "14 B") {
		t.Errorf("electron: %q", l)
	}
	if l := line(`C:\t`); !strings.Contains(l, "temp-old (2 folders)") {
		t.Errorf("temp: %q", l)
	}
	if !strings.Contains(o, `C:\cache`) || strings.Index(o, `C:\cache`) > strings.Index(o, `C:\p\a`) {
		t.Errorf("table:\n%s", o)
	}
}

func TestJSONHasProjectField(t *testing.T) {
	var buf bytes.Buffer
	j := NewJSON(&buf, nil)
	j.Candidate(Candidate{Detail: Detail{Path: `C:\p\a\target`, Project: `C:\p\a`}})
	j.Candidate(Candidate{Detail: Detail{Path: `C:\cache`}})
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != 2 || !strings.Contains(lines[0], `"project":"C:\\p\\a"`) || strings.Contains(lines[1], `"project"`) {
		t.Fatalf("lines: %v", lines)
	}
}

func TestTableSplitsTheSkipNotes(t *testing.T) {
	var o, e bytes.Buffer
	tb := NewTableFor(&o, &e, env.Windows)
	tb.Skipped(Skipped{Path: `C:\a`, Why: "reparse"})
	tb.Skipped(Skipped{Path: `C:\b`, Why: "reparse"})
	tb.Skipped(Skipped{Path: `C:\c`, Why: "denied"})
	tb.Done(Done{Skipped: 3})
	s := e.String()
	if !strings.Contains(s, "1 folders could not be read") || !strings.Contains(s, "2 links") {
		t.Fatalf("notes: %q", s)
	}
	e.Reset()
	tb = NewTableFor(&o, &e, env.Windows)
	tb.Skipped(Skipped{Path: `C:\a`, Why: "reparse"})
	tb.Done(Done{Skipped: 1})
	if strings.Contains(e.String(), "could not be read") {
		t.Fatalf("a count of 0 was written: %q", e.String())
	}
}

func TestTableNoteForMountPoints(t *testing.T) {
	var o, e bytes.Buffer
	tb := NewTableFor(&o, &e, env.Linux)
	tb.Skipped(Skipped{Path: `/home/u/mnt`, Why: WhyMount})
	tb.Skipped(Skipped{Path: `/home/u/l`, Why: WhyReparse})
	tb.Done(Done{Skipped: 2})
	s := e.String()
	if !strings.Contains(s, "1 mount points") || !strings.Contains(s, "1 links") || strings.Contains(s, "could not be read") {
		t.Fatalf("notes: %q", s)
	}
}

func TestTableFileAndStaleRowsAreNotJoined(t *testing.T) {
	var o, e bytes.Buffer
	tb := NewTableFor(&o, &e, env.Windows)
	tb.Candidate(Candidate{Detail: Detail{Path: `C:\u\Downloads\a.iso`, Kind: "file", Size: 300, Group: "review", Category: "stale", Rule: "stale"}})
	tb.Candidate(Candidate{Detail: Detail{Path: `C:\u\Downloads\b`, Kind: "dir", Size: 200, Group: "review", Category: "stale", Rule: "stale"}})
	tb.Candidate(Candidate{Detail: Detail{Path: `C:\u\Downloads\App-Setup.exe`, Kind: "file", Size: 100, Group: "review", Category: "leftover", App: "App", Rule: "old-installer"}})
	tb.Candidate(Candidate{Detail: Detail{Path: `C:\u\Downloads\App-Setup2.exe`, Kind: "file", Size: 100, Group: "review", Category: "leftover", App: "App", Rule: "old-installer"}})
	tb.Done(Done{Candidates: 4})
	s := o.String()
	for _, n := range []string{`a.iso`, `Downloads\b`, `App-Setup.exe`, `App-Setup2.exe`, "stale", "leftover"} {
		if !strings.Contains(s, n) {
			t.Fatalf("missing %s:\n%s", n, s)
		}
	}
	if strings.Contains(s, "folders)") {
		t.Fatalf("a file or a stale row was joined:\n%s", s)
	}
}

func TestHelloHasTheSystem(t *testing.T) {
	for _, os := range []string{"windows", "darwin", "linux"} {
		var buf bytes.Buffer
		NewJSON(&buf, nil).Hello(Hello{Tool: "ravager", Version: "0.1.0", Rules: "x", Models: "none", OS: os})
		var m map[string]any
		if err := json.Unmarshal(buf.Bytes(), &m); err != nil {
			t.Fatal(err)
		}
		if m["os"] != os || m["type"] != "hello" || m["tool"] != "ravager" {
			t.Errorf("hello = %v", m)
		}
	}
}

func TestPathsFollowTheSystemOfTheHelloLine(t *testing.T) {
	var buf bytes.Buffer
	j := NewJSON(&buf, nil)
	j.Hello(Hello{OS: "linux"})
	j.Candidate(Candidate{Detail: Detail{Path: `\\?\C:\x`}})
	if !strings.Contains(buf.String(), `"path":"\\\\?\\C:\\x"`) {
		t.Errorf("a path of Linux is a name: %s", buf.String())
	}
	buf.Reset()
	j = NewJSON(&buf, nil)
	j.Hello(Hello{OS: "windows"})
	j.Candidate(Candidate{Detail: Detail{Path: `\\?\C:\x`}})
	if !strings.Contains(buf.String(), `"path":"C:\\x"`) {
		t.Errorf("the prefix stays: %s", buf.String())
	}
}

func TestTableOfLinuxPaths(t *testing.T) {
	var o, e bytes.Buffer
	tb := NewTableFor(&o, &e, env.Linux)
	tb.Candidate(Candidate{Detail: Detail{Path: "/home/u/.cache/x/a", Size: 5, Group: "safe", Category: "cache", App: "x", Rule: "r"}})
	tb.Candidate(Candidate{Detail: Detail{Path: "/home/u/.cache/x/b", Size: 5, Group: "safe", Category: "cache", App: "x", Rule: "r"}})
	tb.Done(Done{Candidates: 2})
	if !strings.Contains(o.String(), "/home/u/.cache/x\n") || !strings.Contains(o.String(), "(2 folders)") {
		t.Errorf("table:\n%s", o.String())
	}
}

func TestBinName(t *testing.T) {
	if BinName(env.Windows) != "Recycle Bin" || BinName(env.Darwin) != "Trash" || BinName(env.Linux) != "Trash" {
		t.Error("BinName")
	}
}

func TestCleanTableNamesTheBin(t *testing.T) {
	for os, want := range map[env.OS]string{env.Windows: "Recycle Bin", env.Darwin: "Trash", env.Linux: "Trash"} {
		for _, dry := range []bool{true, false} {
			var o, e bytes.Buffer
			tb := NewCleanTable(&o, &e)
			tb.Hello(Hello{OS: string(os)})
			tb.CleanDone(CleanDone{DryRun: dry})
			if !strings.Contains(o.String(), "to the "+want+".") {
				t.Errorf("%s dry=%v: %q", os, dry, o.String())
			}
		}
	}
}
