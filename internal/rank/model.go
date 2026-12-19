package rank

import (
	_ "embed"
	"fmt"
	"math"
	"sync"
)

// The models of DESIGN.md section 9. train/train.py writes them.
//
//go:embed model/names.rvnn
var namesFile []byte

//go:embed model/trees.rvgb
var treesFile []byte

// FeatureNames are the inputs of the tree models, in the order of train/gb.py (FEATURES). ReadForest checks
// that the file has the same names.
var FeatureNames = func() []string {
	var n []string
	for _, c := range Classes {
		n = append(n, "p_"+c)
	}
	n = append(n, "log_size", "log_files", "log_mean_file", "days_write", "depth")
	for _, g := range []string{"other", "image", "video", "audio", "doc", "archive", "code", "exe", "vmdisk"} {
		n = append(n, "ext_"+g)
	}
	n = append(n, "rule", "regenerable", "detector", "source_safe")
	for _, k := range []string{"rule", "app", "cat", "parent"} {
		n = append(n, "fb_"+k+"_keep", "fb_"+k+"_clean")
	}
	return n
}()

// feedbackInputs is the number of feedback features. They are the last features of the vector.
const feedbackInputs = 8

// feedbackCap is the largest count that a feedback feature has (the same as FB_CAP in train/gb.py).
const feedbackCap = 1000

// Counts are the numbers of keep and clean lines of the feedback for one key.
type Counts struct{ Keep, Clean int }

// Input is what the ranker knows of a candidate.
type Input struct {
	Segments []string // all names of the path (PathSegments)
	Sample   []string // the sample of file names (scan.Rec.Sample)
	Size     int64
	Files    int64
	Days     float64 // days from the newest write; -1 when it is not known
	Ext      [9]int64
	// The flags of the source. All are false for a folder that only the network found or for a built-in
	// detector.
	Rule, Regenerable, Detector, SourceSafe bool
	// Feedback has the counts of the feedback for the rule, the app, the category and the parent folder, in this
	// order. Only score_want uses them.
	Feedback [4]Counts
}

// Features builds the input vector of the trees from the class probabilities and the numbers of a candidate.
func Features(probs []float64, in Input) []float64 {
	x := make([]float64, 0, len(FeatureNames))
	x = append(x, probs...)
	size := float64(in.Size)
	files := float64(in.Files)
	x = append(x, math.Log10(size+1), math.Log10(files+1), math.Log10(size/math.Max(files, 1)+1))
	days := -1.0
	if in.Days >= 0 {
		days = math.Min(in.Days, 3650)
	}
	x = append(x, days, float64(min(len(in.Segments), 64)))
	for _, c := range in.Ext {
		s := 0.0
		if in.Files > 0 {
			s = float64(c) / files
		}
		x = append(x, s)
	}
	for _, b := range []bool{in.Rule, in.Regenerable, in.Detector, in.SourceSafe} {
		v := 0.0
		if b {
			v = 1
		}
		x = append(x, v)
	}
	for _, c := range in.Feedback {
		x = append(x, float64(min(max(c.Keep, 0), feedbackCap)), float64(min(max(c.Clean, 0), feedbackCap)))
	}
	return x
}

// withoutFeedback gives a copy of x with the feedback features set to 0. The safe model gets this copy, so
// feedback never changes score_safe or its reasons.
func withoutFeedback(x []float64) []float64 {
	s := append([]float64(nil), x...)
	for i := len(s) - feedbackInputs; i < len(s); i++ {
		s[i] = 0
	}
	return s
}

// Ranker has the loaded models.
type Ranker struct {
	Net        *Net
	Forest     *Forest
	safe, want *TreeModel
}

var (
	embOnce sync.Once
	emb     *Ranker
	embErr  error
)

// Embedded gives the ranker of the models in the program. It reads them one time.
func Embedded() (*Ranker, error) {
	embOnce.Do(func() { emb, embErr = NewRanker(namesFile, treesFile) })
	return emb, embErr
}

// NewRanker reads the two model files.
func NewRanker(names, trees []byte) (*Ranker, error) {
	n, err := ReadNet(names)
	if err != nil {
		return nil, err
	}
	f, err := ReadForest(trees)
	if err != nil {
		return nil, err
	}
	if len(f.Features) != len(FeatureNames) {
		return nil, fmt.Errorf("RVGB1: %d features, the program has %d", len(f.Features), len(FeatureNames))
	}
	for i, name := range f.Features {
		if name != FeatureNames[i] {
			return nil, fmt.Errorf("RVGB1: feature %d is %q, the program has %q", i, name, FeatureNames[i])
		}
	}
	r := &Ranker{Net: n, Forest: f, safe: f.Models["safe"], want: f.Models["want"]}
	if r.safe == nil || r.want == nil {
		return nil, fmt.Errorf("RVGB1: the models safe and want are necessary")
	}
	return r, nil
}

// Models gives the names of the models for the output (the field "models").
func (r *Ranker) Models() string {
	if r == nil {
		return Models
	}
	return r.Net.ID + "+" + r.Forest.ID
}

// Result is the answer of the ranker for one candidate.
type Result struct {
	Probs      []float64 // the class probabilities of the name network
	Class      string    // the class with the largest probability
	Safe, Want float64   // score_safe and score_want, rounded to two places
	// Reasons are the three inputs that moved score_safe most (the Saabas contributions), as codes
	// "model:<feature>:+" or "model:<feature>:-".
	Reasons []string
}

// Rank gives the scores of a candidate.
func (r *Ranker) Rank(in Input) Result {
	probs := r.Net.Probs(in.Segments, in.Sample)
	x := Features(probs, in)
	xs := withoutFeedback(x)
	res := Result{Probs: probs, Safe: round2(r.safe.Prob(xs)), Want: round2(r.want.Prob(x))}
	best := 0
	for i, p := range probs {
		if p > probs[best] {
			best = i
		}
	}
	res.Class = Classes[best]
	c := r.safe.Contributions(xs)
	for _, i := range Top(c, 3) {
		sign := "+"
		if c[i] < 0 {
			sign = "-"
		}
		res.Reasons = append(res.Reasons, "model:"+FeatureNames[i]+":"+sign)
	}
	return res
}

// Removable gives the class among cache, build, log and temp with the largest probability, and that
// probability. Gate 3 of section 9.3 uses it.
func (res Result) Removable() (string, float64) {
	best, p := "", 0.0
	for i, c := range Classes[:4] {
		if res.Probs[i] > p {
			best, p = c, res.Probs[i]
		}
	}
	return best, p
}
