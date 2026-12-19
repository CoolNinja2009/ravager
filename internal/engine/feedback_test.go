package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"ravager/internal/env"
	"ravager/internal/feedback"
	"ravager/internal/out"
	"ravager/internal/rank"
	"ravager/tools/mkfixture/fixture"
)

// bookOf makes a book from lines in the style of the host.
func bookOf(t *testing.T, lines ...feedback.Line) *feedback.Book {
	t.Helper()
	var sb strings.Builder
	for _, l := range lines {
		l.V = feedback.Version
		b, err := json.Marshal(l)
		if err != nil {
			t.Fatal(err)
		}
		sb.Write(b)
		sb.WriteByte('\n')
	}
	book, err := feedback.Load(strings.NewReader(sb.String()), env.Host)
	if err != nil || book.Bad != 0 {
		t.Fatalf("book: %v bad %d", err, book.Bad)
	}
	return book
}

func withBook(b *feedback.Book) func(*Engine) { return func(e *Engine) { e.Feedback = b } }

func explainWith(t *testing.T, f *fixture.Fixture, b *feedback.Book, path string) out.Explain {
	t.Helper()
	eng := newEngine(t, f.Env, out.Discard{})
	eng.Feedback = b
	return eng.ExplainWith(context.Background(), path, Options{Limits: fxLimits(t, f)})
}

// TestExclusionInScanExplainAndClean: a folder on the exclusion list, and a folder that holds a path on the
// list, are not candidates. Explain says why, and clean keeps them with the same why. A line forget brings the
// item back. Other items do not change.
func TestExclusionInScanExplainAndClean(t *testing.T) {
	f := build(t)
	pip, npm, uv := f.Abs(f.Rel(fixture.Pip)), f.Abs(f.Rel(fixture.Npm)), f.Rel(fixture.Uv)
	inNpm := filepath.Join(npm, "index-v5") // a path on the list inside the npm cache (it need not be a candidate)
	book := bookOf(t,
		feedback.Line{Decision: feedback.KeepAlways, Path: pip},
		feedback.Line{Decision: feedback.KeepAlways, Path: inNpm})

	// A scan without a book is the base. Its lines are the input of clean.
	base := runScan(t, f, f.Env, Options{Limits: fxLimits(t, f)}, nil)
	for _, rel := range []string{f.Rel(fixture.Pip), f.Rel(fixture.Npm), uv} {
		if _, ok := base.cands[rel]; !ok {
			t.Fatalf("the base scan has no %s", rel)
		}
	}
	lines := strings.Split(strings.TrimSpace(base.raw), "\n")

	// Scan.
	res := runScan(t, f, f.Env, Options{Limits: fxLimits(t, f)}, withBook(book))
	for _, rel := range []string{f.Rel(fixture.Pip), f.Rel(fixture.Npm)} {
		if _, ok := res.cands[rel]; ok {
			t.Errorf("scan: %s is a candidate", rel)
		}
	}
	if _, ok := res.cands[uv]; !ok {
		t.Errorf("scan: %s is not a candidate", uv)
	}
	if res.sum.Candidates != base.sum.Candidates-2 {
		t.Errorf("scan: %d candidates, want %d", res.sum.Candidates, base.sum.Candidates-2)
	}

	// Explain: the path, and the folder that holds a path of the list.
	for _, tc := range []struct{ path, why string }{
		{pip, WhyExcluded},
		{npm, WhyContainsExcluded},
	} {
		ex := explainWith(t, f, book, tc.path)
		if ex.Candidate || ex.Why != tc.why || ex.Item != nil {
			t.Errorf("explain %s: candidate %v why %q", tc.path, ex.Candidate, ex.Why)
		}
	}
	// A path inside an excluded path that no rule names is not a candidate.
	if ex := explainWith(t, f, book, filepath.Join(pip, "http")); ex.Candidate {
		t.Errorf("explain inside: %+v", ex)
	}
	if ex := explainWith(t, f, nil, pip); !ex.Candidate {
		t.Errorf("explain without a book: %+v", ex)
	}

	// Clean keeps the two items. The other items still move.
	bin := newBin(t)
	cl := runClean(t, f, lines, CleanOptions{}, bin, withBook(book))
	if got := cl.items[f.Rel(fixture.Pip)]; got.Result != out.ResultKept || got.Why != WhyExcluded || !exists(pip) {
		t.Errorf("clean pip: %+v", got)
	}
	if got := cl.items[f.Rel(fixture.Npm)]; got.Result != out.ResultKept || got.Why != WhyContainsExcluded || !exists(npm) {
		t.Errorf("clean npm: %+v", got)
	}
	if got := cl.items[uv]; got.Result != out.ResultCleaned {
		t.Errorf("clean uv: %+v", got)
	}
	if bin.Where(pip) != "" || bin.Where(npm) != "" {
		t.Error("the bin has an excluded item")
	}
}

func TestForgetBringsTheItemBack(t *testing.T) {
	f := build(t)
	pip := f.Abs(f.Rel(fixture.Pip))
	book := bookOf(t,
		feedback.Line{Decision: feedback.KeepAlways, Path: pip},
		feedback.Line{Decision: feedback.Forget, Path: pip})
	if len(book.Exclusions()) != 0 {
		t.Fatal("the list is not empty")
	}
	res := runScan(t, f, f.Env, Options{Limits: fxLimits(t, f)}, withBook(book))
	if _, ok := res.cands[f.Rel(fixture.Pip)]; !ok {
		t.Error("forget did not bring the item back")
	}
	if ex := explainWith(t, f, book, pip); !ex.Candidate {
		t.Errorf("explain: %+v", ex)
	}
}

// TestExclusionOfDetectors: the built-in detectors (orphan, stale) go through the same check.
func TestExclusionOfDetectors(t *testing.T) {
	f := build(t)
	var names []string
	for _, n := range []string{fixture.Orphan, fixture.StaleFile} {
		if f.Has(n) {
			names = append(names, n)
		}
	}
	if len(names) == 0 {
		t.Skip("the host has no built-in detector seed")
	}
	base := runScan(t, f, f.Env, Options{Limits: fxLimits(t, f)}, nil)
	var ls []feedback.Line
	for _, n := range names {
		if _, ok := base.cands[f.Rel(n)]; !ok {
			t.Fatalf("the base scan has no %s", n)
		}
		ls = append(ls, feedback.Line{Decision: feedback.KeepAlways, Path: f.Abs(f.Rel(n))})
	}
	res := runScan(t, f, f.Env, Options{Limits: fxLimits(t, f)}, withBook(bookOf(t, ls...)))
	for _, n := range names {
		if _, ok := res.cands[f.Rel(n)]; ok {
			t.Errorf("%s is a candidate", n)
		}
		if ex := explainWith(t, f, bookOf(t, ls...), f.Abs(f.Rel(n))); ex.Candidate || ex.Why != WhyExcluded {
			t.Errorf("explain %s: %+v", n, ex)
		}
	}
}

// TestExclusionIgnoresCase: the list ignores the case of the path on each system.
func TestExclusionIgnoresCase(t *testing.T) {
	f := build(t)
	pip := f.Abs(f.Rel(fixture.Pip))
	book := bookOf(t, feedback.Line{Decision: feedback.KeepAlways, Path: strings.ToUpper(pip)})
	res := runScan(t, f, f.Env, Options{Limits: fxLimits(t, f)}, withBook(book))
	if _, ok := res.cands[f.Rel(fixture.Pip)]; ok {
		t.Error("the case of the path changed the exclusion")
	}
}

// followRanker has a safe score that never changes and a want score that follows the counts of the feedback.
type followRanker struct{}

func (followRanker) Models() string { return "fake" }

func (followRanker) Rank(in rank.Input) rank.Result {
	w := 0.5
	for _, c := range in.Feedback {
		w += 0.02 * float64(c.Clean-c.Keep)
	}
	return rank.Result{Probs: []float64{1, 0, 0, 0, 0, 0, 0, 0, 0}, Class: "cache", Safe: 0.9, Want: min(max(w, 0), 1)}
}

// bookFor makes a book with many lines (decision) for the rule, app, category and parent folder of each
// candidate. Each line has its own path, because only the last line of a path counts.
func bookFor(t *testing.T, cands map[string]out.Detail, decision string, n int) *feedback.Book {
	t.Helper()
	var ls []feedback.Line
	for _, d := range cands {
		for i := 0; i < n; i++ {
			ls = append(ls, feedback.Line{Decision: decision, Path: filepath.Join(filepath.Dir(d.Path), fmt.Sprintf("fb-%d", i)),
				Rule: d.Rule, App: d.App, Category: d.Category})
		}
	}
	return bookOf(t, ls...)
}

func hasReason(d out.Detail, r string) bool {
	for _, x := range d.Reasons {
		if x == r {
			return true
		}
	}
	return false
}

// TestFeedbackNeverChangesSafe is the gate test of step 7: feedback (many keep lines or many clean lines)
// never puts an item in the group safe that is not safe without it, never changes score_safe, and moves
// score_want in the right direction. It runs with a fake ranker and with the embedded models.
func TestFeedbackNeverChangesSafe(t *testing.T) {
	f := build(t)
	for name, r := range map[string]Ranker{"fake": followRanker{}, "embedded": embedded(t)} {
		base := runScan(t, f, f.Env, Options{Limits: fxLimits(t, f)}, withRanker(r))
		if len(base.cands) < 20 {
			t.Fatalf("%s: only %d candidates", name, len(base.cands))
		}
		for p, c := range base.cands {
			if hasReason(c, ReasonFeedback) {
				t.Errorf("%s: %s has the reason feedback without a book", name, p)
			}
		}
		wantMoved := false
		for _, decision := range []string{feedback.Keep, feedback.Clean} {
			book := bookFor(t, base.cands, decision, 40)
			res := runScan(t, f, f.Env, Options{Limits: fxLimits(t, f)}, func(e *Engine) { e.Ranker = r; e.Feedback = book })
			if len(res.cands) != len(base.cands) {
				t.Errorf("%s %s: %d candidates, want %d", name, decision, len(res.cands), len(base.cands))
			}
			for p, c := range res.cands {
				b, ok := base.cands[p]
				if !ok {
					t.Errorf("%s %s: %s is new", name, decision, p)
					continue
				}
				if c.Group == "safe" && b.Group != "safe" {
					t.Errorf("%s %s: %s became safe", name, decision, p)
				}
				if c.Group != b.Group {
					t.Errorf("%s %s: %s group %s, was %s", name, decision, p, c.Group, b.Group)
				}
				if c.ScoreSafe != b.ScoreSafe {
					t.Errorf("%s %s: %s score_safe %v, was %v", name, decision, p, c.ScoreSafe, b.ScoreSafe)
				}
				const eps = 1e-9
				switch {
				case decision == feedback.Clean && c.ScoreWant < b.ScoreWant-eps,
					decision == feedback.Keep && c.ScoreWant > b.ScoreWant+eps:
					t.Errorf("%s %s: %s score_want %v, was %v", name, decision, p, c.ScoreWant, b.ScoreWant)
				}
				if c.ScoreWant != b.ScoreWant {
					wantMoved = true
				}
				if !hasReason(c, ReasonFeedback) {
					t.Errorf("%s %s: %s has no reason feedback", name, decision, p)
				}
			}
		}
		if !wantMoved {
			t.Errorf("%s: the feedback did not change any score_want", name)
		}
	}
}

// TestExplainInsideExcludedWithNoRule: a folder in an excluded folder that no rule names has the why excluded.
func TestExplainInsideExcludedWithNoRule(t *testing.T) {
	f := build(t)
	pip := f.Abs(f.Rel(fixture.Pip))
	book := bookOf(t, feedback.Line{Decision: feedback.KeepAlways, Path: pip})
	inner := filepath.Join(pip, "http")
	if ex := explainWith(t, f, book, inner); ex.Candidate || ex.Why != WhyExcluded {
		t.Errorf("inside: %+v", ex)
	}
	if ex := explainWith(t, f, nil, inner); ex.Why != "no_rule" {
		t.Errorf("without a book: %+v", ex)
	}
}
