package recycle

// The fold (DESIGN.md section 8, "Long paths"). The Recycle Bin of Windows refuses a folder when the full path
// of a file in it is longer than 259 characters (DESIGN.md section 12, item 12). The fold makes the paths
// short before the move, with renames inside the item only: each part (a folder or a file with a long path)
// goes to <item>\.ravager-long\<number>. The manifest <item>\.ravager-long\manifest.jsonl has the original
// relative path of each part. A rename is on one volume and never copies. The fold never deletes a file of
// the user. "ravager unfold" (Unfold) puts the parts back after a restore from the bin.

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"ravager/internal/env"
	"ravager/internal/scan"
)

const (
	// FoldDir is the folder of the fold, directly in the item.
	FoldDir = ".ravager-long"
	// ManifestName is the name of the manifest in FoldDir.
	ManifestName = "manifest.jsonl"
	// manifestMax is the largest manifest that Unfold reads.
	manifestMax = 64 << 20
)

// Part is one entry that the fold renames.
type Part struct {
	N     int      // the number of the part: its name in FoldDir
	Names []string // the original relative path in the item, one name for each level
}

// Plan is the plan of a fold. A plan with no parts means that the item needs no fold.
type Plan struct {
	Item  string
	Limit int
	Parts []Part // in the order of the renames: a part inside another part comes first
}

// PathLen gives the length of a path or a name in UTF-16 code units. The limits of Windows count these units.
func PathLen(s string) int {
	n := 0
	for _, r := range s {
		n += utf16.RuneLen(r)
	}
	return n
}

// fnode is an entry of the item in the plan. The tree keeps only the entries whose path is too long at their
// place, and the entries above them.
type fnode struct {
	name string
	n    int  // the length of the name
	dir  bool // a folder that the plan can enter (a link is never entered)
	// h is the length of the longest path below the entry, counted from the entry, with the separator. It is 0
	// for a file, a link and an empty folder.
	h    int
	kids []*fnode
}

// PlanFold makes the plan of a fold for a limit (the largest length of a relative path inside the item; it
// must not be 0). It only reads. A limit below 0 means that the path of the item itself is too long for the
// bin. The error is an *Error: path_too_long when no fold can make the item fit, move_failed when the item
// cannot be read.
func PlanFold(item string, limit int) (*Plan, error) {
	item = filepath.Clean(env.Short(item))
	p := &Plan{Item: item, Limit: limit}
	if limit < 0 {
		return nil, Keep(WhyPathTooLong, fmt.Errorf("the path of the item has %d characters: it is too long for the Recycle Bin", PathLen(item)))
	}
	e, err := scan.Stat(item)
	if err != nil {
		return nil, Keep(WhyMoveFailed, err)
	}
	if !e.Dir || e.Reparse {
		return p, nil // a file or a link has no paths inside it
	}
	root, hasFoldDir, err := walkFold(item, 0, limit)
	if err != nil {
		return nil, Keep(WhyMoveFailed, fmt.Errorf("cannot read the item for the plan of the fold: %w", err))
	}
	if len(root.kids) == 0 {
		return p, nil
	}
	if hasFoldDir {
		return nil, Keep(WhyPathTooLong, fmt.Errorf("a path in the item is too long for the Recycle Bin, and the item already has an entry %s", FoldDir))
	}
	// The part n is at .ravager-long\<n>: its paths have 14 characters and the digits of n before them.
	if limit < PathLen(FoldDir+`\`+ManifestName) {
		return nil, Keep(WhyPathTooLong, fmt.Errorf("the path of the item is too long for a fold (the limit of a relative path is %d characters)", limit))
	}
	digits := 1
	for {
		k := limit - PathLen(FoldDir) - 1 - digits
		if k < 0 {
			return nil, Keep(WhyPathTooLong, fmt.Errorf("the path of the item is too long for a fold (the limit of a relative path is %d characters)", limit))
		}
		pl := &planner{k: k, memo: map[memoKey]choice{}}
		var parts []Part
		for _, c := range root.kids {
			pl.emit(c, limit+1, nil, &parts)
		}
		if d := len(strconv.Itoa(len(parts))); d > digits {
			digits = d
			continue
		}
		for i := range parts {
			parts[i].N = i + 1
			for _, nm := range parts[i].Names {
				if !validName(nm) {
					return nil, Keep(WhyPathTooLong, fmt.Errorf("the fold cannot rename %s: the name %q is not valid for the manifest",
						filepath.Join(parts[i].Names...), nm))
				}
			}
		}
		p.Parts = parts
		return p, nil
	}
}

// walkFold reads the folder dir. prefix is the length of the relative path of dir with its separator (0 for
// the item). It returns the node of dir, and tells if dir has an entry FoldDir (any case).
func walkFold(dir string, prefix, limit int) (*fnode, bool, error) {
	entries, err := scan.ReadDir(dir)
	if err != nil {
		return nil, false, err
	}
	node := &fnode{dir: true}
	hasFold := false
	for _, e := range entries {
		if e.Err != nil {
			return nil, false, e.Err
		}
		if strings.EqualFold(e.Name, FoldDir) {
			hasFold = true
		}
		c := &fnode{name: e.Name, n: PathLen(e.Name), dir: e.Dir && !e.Reparse}
		rel := prefix + c.n
		if c.dir {
			sub, _, err := walkFold(filepath.Join(dir, e.Name), rel+1, limit)
			if err != nil {
				return nil, false, err
			}
			c.h, c.kids = sub.h, sub.kids
		}
		if s := 1 + c.n + c.h; s > node.h {
			node.h = s
		}
		if rel+c.h > limit {
			node.kids = append(node.kids, c)
		} else {
			c.kids = nil
		}
	}
	sort.Slice(node.kids, func(i, j int) bool { return node.kids[i].name < node.kids[j].name })
	return node, hasFold, nil
}

type memoKey struct {
	n *fnode
	b int
}

// choice is the best way for an entry: the number of parts, and if the entry itself is folded.
type choice struct {
	cost int
	fold bool
}

// planner finds the plan with the smallest number of parts. k is the largest length of a path below a part
// (from the part, with the separator).
type planner struct {
	k    int
	memo map[memoKey]choice
}

const noWay = 1 << 30

// best gives the best choice for the entry c when the paths below its parent can have b characters (counted
// from the parent, with the separator).
func (p *planner) best(c *fnode, b int) choice {
	switch {
	case 1+c.n+c.h <= b:
		return choice{}
	case !c.dir || c.h <= p.k:
		return choice{cost: 1, fold: true} // the entry goes to the fold as a whole
	}
	key := memoKey{c, b}
	if ch, ok := p.memo[key]; ok {
		return ch
	}
	// The entry stays at its place, and parts below it are folded.
	stay := noWay
	in := b - 1 - c.n
	if in >= 0 {
		stay = 0
		for _, k := range c.kids {
			stay += p.best(k, in).cost
		}
	}
	// The entry is folded, and parts below it are folded too. This is only better when a part gives more
	// space than the place of the entry.
	folded := noWay
	if p.k > in {
		folded = 1
		for _, k := range c.kids {
			folded += p.best(k, p.k).cost
		}
	}
	ch := choice{cost: stay}
	if folded < stay {
		ch = choice{cost: folded, fold: true}
	}
	p.memo[key] = ch
	return ch
}

// emit adds the parts of the best choice for c to parts, in the order of the renames.
func (p *planner) emit(c *fnode, b int, above []string, parts *[]Part) {
	ch := p.best(c, b)
	if ch.cost == 0 {
		return
	}
	names := append(append([]string{}, above...), c.name)
	if !c.dir || c.h <= p.k {
		*parts = append(*parts, Part{Names: names})
		return
	}
	if ch.fold {
		for _, k := range c.kids {
			p.emit(k, p.k, names, parts)
		}
		*parts = append(*parts, Part{Names: names})
		return
	}
	for _, k := range c.kids {
		p.emit(k, b-1-c.n, names, parts)
	}
}

// validName tells if a name can be in a manifest and in a path of Unfold: not empty, not "." or "..", valid
// UTF-8 that a rename can give back, and no separator. On Windows also no character that Windows does not
// permit in a name, no space or dot at the end, and no name of a device.
func validName(s string) bool {
	if s == "" || s == "." || s == ".." || !utf8.ValidString(s) || strings.ContainsRune(s, utf8.RuneError) ||
		strings.ContainsAny(s, "/\x00") {
		return false
	}
	if runtime.GOOS != "windows" {
		return true
	}
	if strings.ContainsAny(s, `\:*?"<>|`) || strings.HasSuffix(s, " ") || strings.HasSuffix(s, ".") {
		return false
	}
	for _, r := range s {
		if r < 32 {
			return false
		}
	}
	base := strings.ToUpper(s)
	if i := strings.IndexByte(base, '.'); i >= 0 {
		base = base[:i]
	}
	base = strings.TrimRight(base, " ")
	switch base {
	case "CON", "PRN", "AUX", "NUL", "CONIN$", "CONOUT$":
		return false
	}
	if len(base) == 4 && (strings.HasPrefix(base, "COM") || strings.HasPrefix(base, "LPT")) && base[3] >= '0' && base[3] <= '9' {
		return false
	}
	return true
}

// The lines of the manifest. The first line is the head. Then a time line for each folder whose list of
// entries the fold changes, then a part line for each part, in the order of the renames.
type manifestLine struct {
	V     int      `json:"v,omitempty"`
	Type  string   `json:"type"`
	N     int      `json:"n,omitempty"`
	Path  []string `json:"path,omitempty"`
	MTime string   `json:"mtime,omitempty"`
}

// dirTime is the modification time of a folder of the item before the fold.
type dirTime struct {
	names []string
	mod   time.Time
}

// folding is a fold that is done (or partly done).
type folding struct {
	item  string
	parts []Part // the parts that were renamed
	times []dirTime
	mf    *os.File // the manifest while the fold runs
}

func (f *folding) dir() string      { return filepath.Join(f.item, FoldDir) }
func (f *folding) manifest() string { return filepath.Join(f.item, FoldDir, ManifestName) }

// fold does the renames of a plan. When a step fails, it undoes the renames that it did and returns an error
// that keeps the item. When that undo fails too, the error is fatal.
func fold(p *Plan) (*folding, error) {
	f := &folding{item: p.Item}
	// The times of the folders whose entries change: the item, and the parent of each part.
	seen := map[string]bool{}
	for _, names := range append([][]string{nil}, parentsOf(p.Parts)...) {
		k := env.Key(filepath.Join(append([]string{p.Item}, names...)...))
		if seen[k] {
			continue
		}
		seen[k] = true
		e, err := scan.Stat(filepath.Join(append([]string{p.Item}, names...)...))
		if err != nil || !e.Dir || e.Reparse {
			return nil, Keep(WhyMoveFailed, fmt.Errorf("the plan of the fold is not valid now: %s", filepath.Join(names...)))
		}
		f.times = append(f.times, dirTime{names: names, mod: e.Mod})
	}
	if err := os.Mkdir(env.Long(f.dir()), 0o755); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return nil, Keep(WhyPathTooLong, fmt.Errorf("the item already has an entry %s", FoldDir))
		}
		return nil, Keep(WhyMoveFailed, fmt.Errorf("cannot make the folder of the fold: %w", err))
	}
	fail := func(why string, err error) (*folding, error) {
		if uerr := f.undo(); uerr != nil {
			return nil, Fatal(WhyAfterCheck, fmt.Errorf("the fold failed (%v), and its undo failed: %v. The manifest %s stays. Run \"ravager unfold %s\"",
				err, uerr, f.manifest(), f.item))
		}
		return nil, Keep(why, fmt.Errorf("the fold failed and was undone: %w", err))
	}
	mf, err := os.OpenFile(env.Long(f.manifest()), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return fail(WhyMoveFailed, fmt.Errorf("cannot make the manifest: %w", err))
	}
	f.mf = mf
	head := []manifestLine{{V: 1, Type: "fold"}}
	for _, t := range f.times {
		head = append(head, manifestLine{Type: "time", Path: t.names, MTime: t.mod.UTC().Format(time.RFC3339Nano)})
	}
	if err := f.write(head...); err != nil {
		return fail(WhyMoveFailed, err)
	}
	for _, part := range p.Parts {
		// The line is on the disk before the rename, so Unfold can always repair a fold that stopped.
		if err := f.write(manifestLine{Type: "part", N: part.N, Path: part.Names}); err != nil {
			return fail(WhyMoveFailed, err)
		}
		src := filepath.Join(append([]string{p.Item}, part.Names...)...)
		dst := filepath.Join(f.dir(), strconv.Itoa(part.N))
		if err := RenameNoReplace(src, dst); err != nil {
			return fail(whyOfRename(err), fmt.Errorf("cannot rename %s: %w", src, err))
		}
		f.parts = append(f.parts, part)
	}
	err = f.mf.Close()
	f.mf = nil
	if err != nil {
		return fail(WhyMoveFailed, fmt.Errorf("cannot close the manifest: %w", err))
	}
	return f, nil
}

// write writes lines to the manifest and flushes them to the disk.
func (f *folding) write(lines ...manifestLine) error {
	var b bytes.Buffer
	for _, l := range lines {
		j, err := json.Marshal(l)
		if err != nil {
			return err
		}
		b.Write(j)
		b.WriteByte('\n')
	}
	if _, err := f.mf.Write(b.Bytes()); err != nil {
		return fmt.Errorf("cannot write the manifest: %w", err)
	}
	if err := f.mf.Sync(); err != nil {
		return fmt.Errorf("cannot write the manifest to the disk: %w", err)
	}
	return nil
}

// undo puts the parts back in the opposite order, then removes the manifest and the folder of the fold, then
// sets the times of the folders back. When a rename fails, the manifest stays.
func (f *folding) undo() error {
	if f.mf != nil {
		f.mf.Close()
		f.mf = nil
	}
	var errs []error
	for i := len(f.parts) - 1; i >= 0; i-- {
		part := f.parts[i]
		src := filepath.Join(f.dir(), strconv.Itoa(part.N))
		dst := filepath.Join(append([]string{f.item}, part.Names...)...)
		if err := RenameNoReplace(src, dst); err != nil {
			errs = append(errs, fmt.Errorf("cannot put part %d back to %s: %w", part.N, dst, err))
		}
	}
	if len(errs) > 0 {
		return errors.Join(errs...)
	}
	if err := os.Remove(env.Long(f.manifest())); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("cannot remove the manifest: %w", err)
	}
	if err := os.Remove(env.Long(f.dir())); err != nil {
		return fmt.Errorf("cannot remove the folder of the fold: %w", err)
	}
	setTimes(f.item, f.times)
	return nil
}

// parentsOf gives the relative path of the parent of each part (not the item itself).
func parentsOf(parts []Part) [][]string {
	var out [][]string
	for _, p := range parts {
		if len(p.Names) > 1 {
			out = append(out, p.Names[:len(p.Names)-1])
		}
	}
	return out
}

// setTimes sets the modification times of folders of the item back. It is best effort: it skips a folder that
// is not there or is a link, or has a link above it in the item, and it ignores a failure.
func setTimes(item string, times []dirTime) int {
	n := 0
	for _, t := range times {
		p, ok := plainChain(item, t.names, true)
		if !ok {
			continue
		}
		if setDirTime(p, t.mod) == nil {
			n++
		}
	}
	return n
}

// plainChain gives the path of names in the item. It is ok when each folder of the chain below the item is a
// folder that is not a link. When last is true, the last name must be such a folder too.
func plainChain(item string, names []string, last bool) (string, bool) {
	p := item
	for i, nm := range names {
		p = filepath.Join(p, nm)
		if i == len(names)-1 && !last {
			break
		}
		e, err := scan.Stat(p)
		if err != nil || !e.Dir || e.Reparse {
			return p, false
		}
	}
	return p, true
}

// The results of a part in Unfold.
const (
	UnfoldRestored = "restored" // the part is back at its original place
	UnfoldKept     = "kept"     // the part stays in .ravager-long (Why tells why)
	UnfoldInPlace  = "in_place" // the part was never renamed or was already put back: the line is ignored
)

// The why codes of a kept part in Unfold.
const (
	WhyExists        = "exists"         // an entry has the original path: Unfold never replaces an entry
	WhyPartMissing   = "missing"        // the part is not in .ravager-long and not at its original place
	WhyParentMissing = "parent_missing" // a folder above the original path is not there or is not a folder
)

// UnfoldPart is the result for one part.
type UnfoldPart struct {
	N      int
	Path   string // the original path of the part
	Result string
	Why    string
	Err    error
}

// UnfoldResult is the result of Unfold.
type UnfoldResult struct {
	Parts []UnfoldPart // in the order of the work (the opposite order of the fold)
	// Removed is true when Unfold removed the manifest and the folder .ravager-long.
	Removed bool
	// Ignored tells about a last line that was not complete (a fold that stopped while it wrote the line).
	Ignored string
}

// Unfold puts the parts of a fold back at their original places: it reads <folder>\.ravager-long\manifest.jsonl,
// renames each part back (it never replaces an entry), and removes the manifest and the folder .ravager-long
// when they hold nothing more. It treats the manifest as data that is not trusted: a part comes only from
// .ravager-long\<number>, and goes only to a relative path in the folder with valid names and no link above
// it. It refuses a folder that is a link or that has a link in a folder above it (reparse). An error (an
// *Error) means that Unfold changed nothing.
func Unfold(folder string) (UnfoldResult, error) {
	var res UnfoldResult
	folder = filepath.Clean(env.Short(folder))
	if !env.IsAbs(folder) {
		return res, Keep(WhyMoveFailed, fmt.Errorf("%s is not an absolute path", folder))
	}
	e, err := scan.Stat(folder)
	switch {
	case err != nil:
		return res, Keep(WhyNoFold, err)
	case e.Reparse:
		return res, Keep(WhyReparse, fmt.Errorf("%s is a link: unfold does not follow links", folder))
	case !e.Dir:
		return res, Keep(WhyNoFold, fmt.Errorf("%s is not a folder", folder))
	}
	// A link in a folder above: the renames would go through the link, so unfold refuses, as clean does.
	if part := scan.ReparseInChain(folder); part != "" {
		return res, Keep(WhyReparse, fmt.Errorf("%s is a link: unfold does not follow links", part))
	}
	fd := filepath.Join(folder, FoldDir)
	e, err = scan.Stat(fd)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return res, Keep(WhyNoFold, fmt.Errorf("%s has no folder %s", folder, FoldDir))
	case err != nil:
		return res, Keep(WhyNoFold, err)
	case e.Reparse:
		return res, Keep(WhyReparse, fmt.Errorf("%s is a link", fd))
	case !e.Dir:
		return res, Keep(WhyNoFold, fmt.Errorf("%s is not a folder", fd))
	}
	mfPath := filepath.Join(fd, ManifestName)
	e, err = scan.Stat(mfPath)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		// A fold that stopped before it made the manifest leaves an empty folder.
		if os.Remove(env.Long(fd)) == nil {
			res.Removed = true
			return res, nil
		}
		return res, Keep(WhyNoFold, fmt.Errorf("%s has no manifest", fd))
	case err != nil:
		return res, Keep(WhyBadManifest, err)
	case e.Reparse || e.Dir:
		return res, Keep(WhyBadManifest, fmt.Errorf("%s is not a regular file", mfPath))
	}
	parts, times, ignored, err := readManifest(mfPath)
	if err != nil {
		return res, Keep(WhyBadManifest, err)
	}
	res.Ignored = ignored
	for i := len(parts) - 1; i >= 0; i-- {
		res.Parts = append(res.Parts, unfoldPart(folder, fd, parts[i]))
	}
	if rest, err := os.ReadDir(env.Long(fd)); err == nil && len(rest) == 1 && strings.EqualFold(rest[0].Name(), ManifestName) {
		if os.Remove(env.Long(mfPath)) == nil && os.Remove(env.Long(fd)) == nil {
			res.Removed = true
		}
	}
	setTimes(folder, times)
	return res, nil
}

// unfoldPart puts one part back.
func unfoldPart(folder, fd string, p Part) UnfoldPart {
	dst := filepath.Join(append([]string{folder}, p.Names...)...)
	r := UnfoldPart{N: p.N, Path: dst, Result: UnfoldKept}
	src := filepath.Join(fd, strconv.Itoa(p.N))
	_, srcErr := scan.Stat(src)
	_, dstErr := scan.Stat(dst)
	if errors.Is(srcErr, fs.ErrNotExist) {
		if dstErr == nil {
			r.Result = UnfoldInPlace
		} else {
			r.Why, r.Err = WhyPartMissing, fmt.Errorf("part %d is not in %s", p.N, FoldDir)
		}
		return r
	}
	if srcErr != nil {
		r.Why, r.Err = WhyMoveFailed, srcErr
		return r
	}
	if bad, ok := plainChain(folder, p.Names, false); !ok {
		be, err := scan.Stat(bad)
		if err == nil && be.Reparse {
			r.Why, r.Err = WhyReparse, fmt.Errorf("%s is a link: unfold does not follow links", bad)
		} else {
			r.Why, r.Err = WhyParentMissing, fmt.Errorf("%s is not a folder", bad)
		}
		return r
	}
	if !errors.Is(dstErr, fs.ErrNotExist) {
		r.Why, r.Err = WhyExists, fmt.Errorf("%s exists: unfold never replaces an entry", dst)
		if dstErr != nil {
			r.Why, r.Err = WhyMoveFailed, dstErr
		}
		return r
	}
	if err := RenameNoReplace(src, dst); err != nil {
		r.Why, r.Err = whyOfRename(err), err
		if errors.Is(err, fs.ErrExist) {
			r.Why = WhyExists
		}
		return r
	}
	r.Result, r.Why = UnfoldRestored, ""
	return r
}

// readManifest reads and checks the manifest. A last line without an end of line that is not valid is
// ignored: the fold stopped while it wrote that line, before the rename of its part.
func readManifest(path string) ([]Part, []dirTime, string, error) {
	f, err := os.Open(env.Long(path))
	if err != nil {
		return nil, nil, "", err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, manifestMax+1))
	if err != nil {
		return nil, nil, "", err
	}
	if len(data) > manifestMax {
		return nil, nil, "", fmt.Errorf("the manifest is larger than %d bytes", manifestMax)
	}
	var parts []Part
	var times []dirTime
	ignored := ""
	seenN := map[int]bool{}
	seenPath := map[string]bool{}
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 64<<10), manifestMax)
	n := 0
	for sc.Scan() {
		n++
		raw := sc.Bytes()
		last := !bytes.HasSuffix(data, []byte("\n")) && n == bytes.Count(data, []byte("\n"))+1
		var l manifestLine
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&l); err != nil {
			if last && n > 1 {
				ignored = fmt.Sprintf("line %d is not complete", n)
				break
			}
			return nil, nil, "", fmt.Errorf("line %d: %v", n, err)
		}
		if n == 1 {
			if l.Type != "fold" || l.V != 1 {
				return nil, nil, "", errors.New("line 1 is not the head of a manifest of version 1")
			}
			continue
		}
		for _, nm := range l.Path {
			if !validName(nm) {
				return nil, nil, "", fmt.Errorf("line %d: the name %q is not valid", n, nm)
			}
		}
		switch l.Type {
		case "time":
			t, err := time.Parse(time.RFC3339Nano, l.MTime)
			if err != nil || l.N != 0 {
				return nil, nil, "", fmt.Errorf("line %d: a time line is not valid", n)
			}
			times = append(times, dirTime{names: l.Path, mod: t})
		case "part":
			if l.N < 1 || seenN[l.N] || len(l.Path) == 0 || l.MTime != "" {
				return nil, nil, "", fmt.Errorf("line %d: a part line is not valid (number %d)", n, l.N)
			}
			if strings.EqualFold(l.Path[0], FoldDir) {
				return nil, nil, "", fmt.Errorf("line %d: a part cannot go into %s", n, FoldDir)
			}
			k := env.Key(filepath.Join(l.Path...))
			if seenPath[k] {
				return nil, nil, "", fmt.Errorf("line %d: two parts have the same path", n)
			}
			seenN[l.N], seenPath[k] = true, true
			parts = append(parts, Part{N: l.N, Names: l.Path})
		default:
			return nil, nil, "", fmt.Errorf("line %d: the type %q is not known", n, l.Type)
		}
	}
	if err := sc.Err(); err != nil {
		return nil, nil, "", err
	}
	if n == 0 {
		return nil, nil, "", errors.New("the manifest is empty")
	}
	return parts, times, ignored, nil
}
