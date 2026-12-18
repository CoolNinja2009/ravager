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
