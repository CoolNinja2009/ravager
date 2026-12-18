package rank

import "testing"

func TestScores(t *testing.T) {
	s, w := Scores("safe", 1<<30, 400)
	if s != 0.95 || w < 0.9 || w > 1 {
		t.Fatalf("safe big old: %v %v", s, w)
	}
	s, w = Scores("review", 0, 0)
	if s != 0.5 || w != 0.1 {
		t.Fatalf("review empty new: %v %v", s, w)
	}
	_, a := Scores("safe", 1<<20, 10)
	_, b := Scores("safe", 1<<28, 10)
	if !(b > a) {
		t.Fatal("score_want must rise with the size")
	}
}

func TestText(t *testing.T) {
	got := Text("shader", "NVIDIA driver", "safe", []string{"rule"}, 210)
	want := "Shader cache of NVIDIA driver. Made again when necessary. Last used 7 months ago."
	if got != want {
		t.Fatalf("%q", got)
	}
}
