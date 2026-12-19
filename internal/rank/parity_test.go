package rank

import (
	"encoding/json"
	"math"
	"os"
	"testing"
)

// parity is the file of train/train.py (write_parity): examples with the output of the Python models.
type parity struct {
	Tokens []struct {
		Name string `json:"name"`
		Norm string `json:"norm"`
		Tri  []int  `json:"tri"`
	} `json:"tokens"`
	Cases []struct {
		Segs       []string  `json:"segs"`
		Files      []string  `json:"files"`
		Shapes     []float64 `json:"shapes"`
		Probs      []float64 `json:"probs"`
		Size       int64     `json:"size"`
		NFiles     int64     `json:"n_files"`
		Days       float64   `json:"days"`
		Ext        [9]int64  `json:"ext"`
		Flags      [4]bool   `json:"flags"`
		Fb         [4][2]int `json:"fb"`
		X          []float64 `json:"x"`
		Safe       float64   `json:"safe"`
		Want       float64   `json:"want"`
		MarginSafe float64   `json:"margin_safe"`
		Contrib    []float64 `json:"contrib"`
		Bias       float64   `json:"bias"`
	} `json:"cases"`
}

func readParity(t *testing.T) parity {
	t.Helper()
	b, err := os.ReadFile("testdata/parity.json")
	if err != nil {
		t.Fatal(err)
	}
	var p parity
	if err := json.Unmarshal(b, &p); err != nil {
		t.Fatal(err)
	}
	if len(p.Cases) < 200 {
		t.Fatalf("%d parity cases, want 200", len(p.Cases))
	}
	return p
}

// TestParity checks that the Go code gives the output of the Python code (DESIGN.md section 9.4): the same
// tokens, the same shape features, the same class probabilities and scores (difference less than 0.001), and the
// same Saabas contributions.
func TestParity(t *testing.T) {
	p := readParity(t)
	r, err := Embedded()
	if err != nil {
		t.Fatal(err)
	}
	for _, tk := range p.Tokens {
		if got := string(Normalize(tk.Name)); got != tk.Norm {
			t.Errorf("Normalize(%q) = %q, Python %q", tk.Name, got, tk.Norm)
		}
		got := Trigrams(tk.Name)
		if len(got) != len(tk.Tri) {
			t.Errorf("Trigrams(%q) = %v, Python %v", tk.Name, got, tk.Tri)
			continue
		}
		for i := range got {
			if got[i] != tk.Tri[i] {
				t.Errorf("Trigrams(%q) = %v, Python %v", tk.Name, got, tk.Tri)
				break
			}
		}
	}
	worst := 0.0
	for k, c := range p.Cases {
		sh := ShapeFeatures(c.Segs, c.Files)
		for i := range sh {
			if math.Abs(sh[i]-c.Shapes[i]) > 1e-6 {
				t.Errorf("case %d: shape %d = %v, Python %v", k, i, sh[i], c.Shapes[i])
			}
		}
		probs := r.Net.Probs(c.Segs, c.Files)
		for i := range probs {
			d := math.Abs(probs[i] - c.Probs[i])
			worst = math.Max(worst, d)
			if d >= 0.001 {
				t.Errorf("case %d (%v): p[%s] = %.6f, Python %.6f", k, c.Segs, Classes[i], probs[i], c.Probs[i])
			}
		}
		in := Input{Segments: c.Segs, Size: c.Size, Files: c.NFiles, Days: c.Days, Ext: c.Ext, Rule: c.Flags[0],
			Regenerable: c.Flags[1], Detector: c.Flags[2], SourceSafe: c.Flags[3]}
		for j, pair := range c.Fb {
			in.Feedback[j] = Counts{Keep: pair[0], Clean: pair[1]}
		}
		x := Features(c.Probs, in)
		for i := range x {
			if math.Abs(x[i]-c.X[i]) > 1e-9 {
				t.Errorf("case %d: feature %s = %v, Python %v", k, FeatureNames[i], x[i], c.X[i])
			}
		}
		// The trees get the vector of Python, so a probability at a threshold cannot change the path.
		xs := withoutFeedback(c.X)
		if d := math.Abs(r.safe.Prob(xs) - c.Safe); d >= 0.001 {
			t.Errorf("case %d: score_safe %v, Python %v", k, r.safe.Prob(xs), c.Safe)
		}
		if d := math.Abs(r.want.Prob(c.X) - c.Want); d >= 0.001 {
			t.Errorf("case %d: score_want %v, Python %v", k, r.want.Prob(c.X), c.Want)
		}
		con := r.safe.Contributions(xs)
		sum := 0.0
		for i := range con {
			sum += con[i]
			if math.Abs(con[i]-c.Contrib[i]) > 1e-6 {
				t.Errorf("case %d: contribution of %s = %v, Python %v", k, FeatureNames[i], con[i], c.Contrib[i])
			}
		}
		if math.Abs(sum+c.Bias-r.safe.Margin(xs)) > 1e-6 {
			t.Errorf("case %d: contributions do not add up to the margin", k)
		}
	}
	t.Logf("largest difference of a class probability: %.2e", worst)
}
