package rank

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"sort"
)

// Tree is one decision tree in flat arrays. Node 0 is the root. A node with feature -1 is a leaf. A node goes
// to left when x[feature] <= threshold. value is the leaf value, or the mean value of a split node (for the
// reasons).
type Tree struct {
	feature     []int32
	threshold   []float64
	left, right []int32
	value       []float64
}

// TreeModel is one score: the sum of the trees, then the calibration sigmoid(a*sum+b).
type TreeModel struct {
	Name  string
	a, b  float64
	trees []Tree
}

// Forest is the content of an RVGB1 file (the format is in train/export.py).
type Forest struct {
	ID       string
	Features []string
	Models   map[string]*TreeModel
}

// ReadForest reads an RVGB1 file. It checks each index, so a bad file cannot make the evaluation fail.
func ReadForest(data []byte) (*Forest, error) {
	rd := &reader{r: bytes.NewReader(data)}
	rd.magic("RVGB1")
	f := &Forest{ID: rd.str(), Models: map[string]*TreeModel{}}
	nf := int(rd.u32())
	if rd.err == nil && (nf <= 0 || nf > 1024) {
		rd.fail("bad number of features")
	}
	for i := 0; i < nf && rd.err == nil; i++ {
		f.Features = append(f.Features, rd.str())
	}
	nm := int(rd.u32())
	for i := 0; i < nm && rd.err == nil; i++ {
		m := &TreeModel{Name: rd.str()}
		rd.read(&m.a)
		rd.read(&m.b)
		nt := int(rd.u32())
		if rd.err == nil && (nt < 0 || nt > 10000) {
			rd.fail("bad number of trees")
		}
		for t := 0; t < nt && rd.err == nil; t++ {
			nn := int(rd.u32())
			if rd.err != nil || nn <= 0 || nn > rd.r.Len()/28 {
				rd.fail("bad number of nodes")
				break
			}
			tr := Tree{feature: make([]int32, nn), threshold: make([]float64, nn), left: make([]int32, nn),
				right: make([]int32, nn), value: make([]float64, nn)}
			rd.read(tr.feature)
			rd.read(tr.threshold)
			rd.read(tr.left)
			rd.read(tr.right)
			rd.read(tr.value)
			if rd.err == nil {
				if err := tr.check(nf); err != nil {
					rd.fail(err.Error())
				}
			}
			m.trees = append(m.trees, tr)
		}
		f.Models[m.Name] = m
	}
	if rd.err != nil {
		return nil, fmt.Errorf("RVGB1: %w", rd.err)
	}
	if rd.r.Len() != 0 {
		return nil, errors.New("RVGB1: the file has extra bytes")
	}
	return f, nil
}

// check makes sure that each split has a known feature and children after it (so a walk always ends).
func (t *Tree) check(nf int) error {
	for i, ft := range t.feature {
		if ft < 0 {
			continue
		}
		l, r := int(t.left[i]), int(t.right[i])
		if int(ft) >= nf || l <= i || r <= i || l >= len(t.feature) || r >= len(t.feature) {
			return fmt.Errorf("bad node %d", i)
		}
	}
	return nil
}

func (t *Tree) leaf(x []float64) int {
	i := 0
	for t.feature[i] >= 0 {
		if x[t.feature[i]] <= t.threshold[i] {
			i = int(t.left[i])
		} else {
			i = int(t.right[i])
		}
	}
	return i
}

// Margin gives the sum of the trees.
func (m *TreeModel) Margin(x []float64) float64 {
	s := 0.0
	for i := range m.trees {
		t := &m.trees[i]
		s += t.value[t.leaf(x)]
	}
	return s
}

// Prob gives the calibrated score.
func (m *TreeModel) Prob(x []float64) float64 {
	return 1 / (1 + math.Exp(-(m.a*m.Margin(x) + m.b)))
}

// Contributions gives the Saabas contribution of each feature to the margin: on the path of each tree, the
// change of the value at a split goes to the feature of the split. The sum of the contributions and of the root
// values is the margin.
func (m *TreeModel) Contributions(x []float64) []float64 {
	c := make([]float64, len(x))
	for k := range m.trees {
		t := &m.trees[k]
		i := 0
		for t.feature[i] >= 0 {
			j := int(t.right[i])
			if x[t.feature[i]] <= t.threshold[i] {
				j = int(t.left[i])
			}
			c[t.feature[i]] += t.value[j] - t.value[i]
			i = j
		}
	}
	return c
}

// Top gives the indexes of the n features with the largest absolute contribution, largest first.
func Top(c []float64, n int) []int {
	idx := make([]int, 0, len(c))
	for i, v := range c {
		if v != 0 {
			idx = append(idx, i)
		}
	}
	sort.SliceStable(idx, func(a, b int) bool { return math.Abs(c[idx[a]]) > math.Abs(c[idx[b]]) })
	if len(idx) > n {
		idx = idx[:n]
	}
	return idx
}
