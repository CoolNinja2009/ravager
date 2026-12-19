package rank

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
)

// Net is the name network of DESIGN.md section 9.1, read from an RVNN1 file (the format is in train/export.py).
type Net struct {
	ID     string
	emb    []float32 // Buckets x Dim, already multiplied by the scale of each row
	pos    []float32
	w1, b1 []float32
	w2, b2 []float32
	w3, b3 []float32
	h1, h2 int
}

// reader reads the little-endian values of a model file.
type reader struct {
	r   *bytes.Reader
	err error
}

func (rd *reader) read(v any) {
	if rd.err == nil {
		rd.err = binary.Read(rd.r, binary.LittleEndian, v)
	}
}

func (rd *reader) u32() uint32 {
	var v uint32
	rd.read(&v)
	return v
}

func (rd *reader) str() string {
	var n uint16
	rd.read(&n)
	if rd.err != nil {
		return ""
	}
	b := make([]byte, n)
	_, err := io.ReadFull(rd.r, b)
	if err != nil {
		rd.err = err
	}
	return string(b)
}

func (rd *reader) f32s(n int) []float32 {
	if rd.err != nil || n < 0 || n > rd.r.Len()/4 {
		rd.fail("a table is larger than the file")
		return nil
	}
	v := make([]float32, n)
	rd.read(v)
	return v
}

func (rd *reader) fail(msg string) {
	if rd.err == nil {
		rd.err = errors.New(msg)
	}
}

func (rd *reader) magic(want string) {
	b := make([]byte, 8)
	if _, err := io.ReadFull(rd.r, b); err != nil || string(b) != want+"\x00\x00\x00" {
		rd.fail("the file is not " + want)
		return
	}
	if v := rd.u32(); v != 1 && rd.err == nil {
		rd.fail(fmt.Sprintf("%s version %d is not known", want, v))
	}
}

// ReadNet reads an RVNN1 file.
func ReadNet(data []byte) (*Net, error) {
	rd := &reader{r: bytes.NewReader(data)}
	rd.magic("RVNN1")
	n := &Net{ID: rd.str()}
	var dims [8]uint32
	rd.read(&dims)
	if rd.err != nil {
		return nil, rd.err
	}
	if dims[0] != Buckets || dims[1] != Dim || dims[2] != Segments || dims[3] != Sample || dims[4] != Shapes ||
		int(dims[7]) != len(Classes) || dims[5] == 0 || dims[6] == 0 || dims[5] > 4096 || dims[6] > 4096 {
		return nil, fmt.Errorf("RVNN1: the sizes %v are not the sizes of this program", dims)
	}
	n.h1, n.h2 = int(dims[5]), int(dims[6])
	scale := rd.f32s(Buckets)
	q := make([]int8, Buckets*Dim)
	rd.read(q)
	n.pos = rd.f32s(Segments)
	in := 2*Dim + Shapes
	n.w1, n.b1 = rd.f32s(n.h1*in), rd.f32s(n.h1)
	n.w2, n.b2 = rd.f32s(n.h2*n.h1), rd.f32s(n.h2)
	n.w3, n.b3 = rd.f32s(len(Classes)*n.h2), rd.f32s(len(Classes))
	if rd.err != nil {
		return nil, fmt.Errorf("RVNN1: %w", rd.err)
	}
	if rd.r.Len() != 0 {
		return nil, errors.New("RVNN1: the file has extra bytes")
	}
	n.emb = make([]float32, Buckets*Dim)
	for b := 0; b < Buckets; b++ {
		for d := 0; d < Dim; d++ {
			n.emb[b*Dim+d] = float32(q[b*Dim+d]) * scale[b]
		}
	}
	return n, nil
}

// nameVec gives the mean of the trigram vectors of a name, and false when the name has no trigram.
func (n *Net) nameVec(tri []int, out *[Dim]float64) bool {
	*out = [Dim]float64{}
	if len(tri) == 0 {
		return false
	}
	for _, t := range tri {
		row := n.emb[t*Dim : t*Dim+Dim]
		for d := range out {
			out[d] += float64(row[d])
		}
	}
	for d := range out {
		out[d] /= float64(len(tri))
	}
	return true
}

// Probs gives the 9 class probabilities of a folder. segments are all names of the path (PathSegments), files
// the sample of file names.
func (n *Net) Probs(segments, files []string) []float64 {
	if len(files) > Sample {
		files = files[:Sample]
	}
	x := make([]float64, 2*Dim+Shapes)
	var v [Dim]float64
	// The path: the last segment first, a weight exp(pos[i]) for each position that has a name.
	wsum := 0.0
	for i := 0; i < Segments && i < len(segments); i++ {
		if !n.nameVec(Trigrams(segments[len(segments)-1-i]), &v) {
			continue
		}
		w := math.Exp(float64(n.pos[i]))
		wsum += w
		for d := 0; d < Dim; d++ {
			x[d] += w * v[d]
		}
	}
	if wsum > 0 {
		for d := 0; d < Dim; d++ {
			x[d] /= wsum
		}
	}
	cnt := 0
	for _, f := range files {
		if !n.nameVec(Trigrams(f), &v) {
			continue
		}
		cnt++
		for d := 0; d < Dim; d++ {
			x[Dim+d] += v[d]
		}
	}
	if cnt > 0 {
		for d := 0; d < Dim; d++ {
			x[Dim+d] /= float64(cnt)
		}
	}
	sh := ShapeFeatures(segments, files)
	copy(x[2*Dim:], sh[:])
	h1 := dense(n.w1, n.b1, x, true)
	h2 := dense(n.w2, n.b2, h1, true)
	logits := dense(n.w3, n.b3, h2, false)
	m := math.Inf(-1)
	for _, l := range logits {
		m = math.Max(m, l)
	}
	sum := 0.0
	for i, l := range logits {
		logits[i] = math.Exp(l - m)
		sum += logits[i]
	}
	for i := range logits {
		logits[i] /= sum
	}
	return logits
}

// dense computes w*x+b (w is row-major: out x in), with ReLU when relu is true.
func dense(w, b []float32, x []float64, relu bool) []float64 {
	out := make([]float64, len(b))
	in := len(x)
	for o := range out {
		s := float64(b[o])
		row := w[o*in : o*in+in]
		for i, xv := range x {
			s += float64(row[i]) * xv
		}
		if relu && s < 0 {
			s = 0
		}
		out[o] = s
	}
	return out
}
