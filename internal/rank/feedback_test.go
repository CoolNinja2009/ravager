package rank

import (
	"slices"
	"testing"
)

// feedbackInputsOf gives some inputs of different kinds for the feedback tests.
func feedbackInputsOf() []Input {
	return []Input{
		{Segments: []string{"~", "AppData", "Local", "Acme", "Cache"}, Sample: []string{"f_0001a2", "index", "data_0"},
			Size: 300 << 20, Files: 4000, Days: 200, Rule: true, Regenerable: true, SourceSafe: true},
		{Segments: []string{"~", "Documents", "Thesis"}, Sample: []string{"chapter1.docx", "notes.txt"},
			Size: 5 << 20, Files: 30, Days: 3},
		{Segments: []string{"~", ".cache", "pip"}, Sample: []string{"a1b2c3d4.whl"},
			Size: 2 << 30, Files: 900, Days: 40, Detector: true, SourceSafe: true},
		{Segments: []string{"~", "Downloads", "old"}, Size: 0, Files: 0, Days: -1},
	}
}

// TestFeedbackNeverMovesSafe checks the two guarantees of step 7: score_safe and its reasons never change with
// feedback, and score_want does not fall with more clean counts or rise with more keep counts.
func TestFeedbackNeverMovesSafe(t *testing.T) {
	r, err := Embedded()
	if err != nil {
		t.Fatal(err)
	}
	for n, in := range feedbackInputsOf() {
		base := r.Rank(in)
		cleaned, kept := in, in
		for k := range cleaned.Feedback {
			cleaned.Feedback[k] = Counts{Clean: 5000}
			kept.Feedback[k] = Counts{Keep: 5000}
		}
		mixed := in
		mixed.Feedback = [4]Counts{{3, 9}, {7, 1}, {0, 2000}, {40, 40}}
		clean, keep := r.Rank(cleaned), r.Rank(kept)
		for name, got := range map[string]Result{"clean": clean, "keep": keep, "mixed": r.Rank(mixed)} {
			if got.Safe != base.Safe {
				t.Errorf("input %d, %s: Safe %v, without feedback %v", n, name, got.Safe, base.Safe)
			}
			if !slices.Equal(got.Reasons, base.Reasons) {
				t.Errorf("input %d, %s: Reasons %v, without feedback %v", n, name, got.Reasons, base.Reasons)
			}
		}
		if !(clean.Want >= base.Want && base.Want >= keep.Want) {
			t.Errorf("input %d: Want clean %v, none %v, keep %v: not in order", n, clean.Want, base.Want, keep.Want)
		}
		t.Logf("input %d: Want clean %.2f, none %.2f, keep %.2f", n, clean.Want, base.Want, keep.Want)
	}
}

// TestFeedbackCap checks that a count over the cap gives the same vector as the cap.
func TestFeedbackCap(t *testing.T) {
	probs := make([]float64, len(Classes))
	a := Input{Feedback: [4]Counts{{Keep: feedbackCap, Clean: feedbackCap}}}
	b := Input{Feedback: [4]Counts{{Keep: feedbackCap * 7, Clean: feedbackCap + 1}}}
	if !slices.Equal(Features(probs, a), Features(probs, b)) {
		t.Error("a count over the cap changes the features")
	}
	if got := len(Features(probs, a)); got != len(FeatureNames) {
		t.Errorf("%d features, %d names", got, len(FeatureNames))
	}
}
