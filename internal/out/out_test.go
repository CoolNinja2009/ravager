package out

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestJSONLinesHaveVersionAndType(t *testing.T) {
	var buf bytes.Buffer
	j := NewJSON(&buf, nil)
	j.Hello(Hello{Tool: "ravager", Version: "0.1.0", Rules: "x", Models: "none"})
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
	tb := NewTable(&buf, &errb)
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
	tb := NewTable(&buf, &errb)
	tb.Candidate(Candidate{Detail: Detail{Path: `C:\p\a\node_modules`, Project: `C:\p\a`, Size: 100, Group: "safe", Category: "build"}})
	tb.Candidate(Candidate{Detail: Detail{Path: `C:\p\a\.angular`, Project: `C:\p\a`, Size: 50, Group: "review", Category: "build"}})
	tb.Candidate(Candidate{Detail: Detail{Path: `C:\p\b\target`, Project: `C:\p\b`, Size: 10, Group: "safe", Category: "build"}})
	tb.Candidate(Candidate{Detail: Detail{Path: `C:\cache`, Size: 1000, Group: "safe", Category: "pkgcache", Rule: "npm-cache"}})
	tb.Done(Done{Candidates: 4})
	o := buf.String()
	for _, p := range []string{`C:\p\a\node_modules`, `C:\p\a\.angular`, `C:\p\b\target`} {
		if strings.Contains(o, p) {
			t.Errorf("the table has the folder %s:\n%s", p, o)
		}
	}
	lines := strings.Split(strings.TrimSpace(o), "\n")
	var a string
	for _, l := range lines {
		if strings.Contains(l, `C:\p\a`) {
			a = l
		}
	}
	if !strings.Contains(a, "2 folders") || !strings.Contains(a, "150 B") || !strings.Contains(a, "review") {
		t.Errorf("line of project a: %q\n%s", a, o)
	}
	if !strings.Contains(o, "1 folder") || !strings.Contains(o, `C:\cache`) || !strings.Contains(o, "npm-cache") {
		t.Errorf("table:\n%s", o)
	}
	if strings.Index(o, `C:\cache`) > strings.Index(o, `C:\p\a`) {
		t.Errorf("not sorted by size:\n%s", o)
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
