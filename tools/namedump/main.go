// Command namedump writes the training examples of the name network (DESIGN.md section 9.4). It walks folders
// and only reads: it never changes, moves or deletes a file. For each folder it writes one JSON line with the
// names that the network sees (the path in the form of rank.PathSegments and a sample of file names), the
// numbers of the tree model (size, files, newest write, extension groups) and the tags of the label generator:
// the rule of the pack that names the folder, the project detector that finds it, the Protected code, the app
// install folder, the temporary folder. The training tools (train/labels.py) make the classes from the tags.
//
//	go run ./tools/namedump -out train/data/dump-windows.jsonl
//	go run ./tools/namedump -out d.jsonl -roots /home/u,/opt
//
// The output has names of the folders of this PC. Keep it in train/data/ (not in git), and never send it off
// the PC.
package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"ravager/internal/detect"
	"ravager/internal/env"
	"ravager/internal/protect"
	"ravager/internal/rank"
	"ravager/internal/rules"
	"ravager/internal/scan"
)

// line is one example. The tags are empty when they do not apply.
type line struct {
	OS      string   `json:"os"`
	Path    string   `json:"path"` // rank.PathSegments joined with "/"
	Files   []string `json:"files"`
	NFiles  int64    `json:"n_files"`
	NDirs   int64    `json:"n_dirs"`
	Size    int64    `json:"size"`
	Newest  int64    `json:"newest"` // Unix seconds of the newest write in the tree, 0 when not known
	Ext     []int64  `json:"ext"`    // the file count of each extension group (scan.GroupNames)
	Depth   int      `json:"depth"`  // the number of names of the full path
	Rule    string   `json:"rule,omitempty"`
	RuleCat string   `json:"rule_cat,omitempty"`
	RuleGrp string   `json:"rule_group,omitempty"`
	Regen   bool     `json:"regen,omitempty"`
	RuleApp string   `json:"rule_app,omitempty"`
	RuleDep int      `json:"rule_depth,omitempty"` // 0: the folder of the rule; n: n levels below it
	Det     string   `json:"det,omitempty"`
	DetDep  int      `json:"det_depth,omitempty"`
	Project string   `json:"project,omitempty"` // the project folder of a detector hit (as PathSegments)
	InProj  bool     `json:"in_project,omitempty"`
	Prot    string   `json:"prot,omitempty"` // the Protected code of the strict check (protect.FromRule)
	AppRoot string   `json:"app_root,omitempty"`
	InTemp  bool     `json:"in_temp,omitempty"`
	Root    string   `json:"root"`
	Hidden  bool     `json:"hidden,omitempty"`
}

type tool struct {
	st       env.Style
	home     string
	guard    *protect.Guard
	matcher  *detect.Matcher
	ruleAt   map[string]*rules.Rule // key of a folder that a rule names
	apps     []string               // keys of the app install folders (env.SetApps)
	temp     string
	skip     map[string]bool // keys of folders that the walk does not enter
	maxEmit  int             // the largest depth below a root of an untagged example
	perDir   int             // the largest number of examples from the sub folders of one folder
	sem      chan struct{}
	mu       sync.Mutex
	w        *bufio.Writer
	enc      *json.Encoder
	n        int
	folders  int
	lastNote time.Time
}

// state is what a folder passes to its sub folders.
type state struct {
	root    string
	depth   int // below the root
	rule    *rules.Rule
	ruleDep int
	det     *detect.Hit
	detDep  int
	anc     *detect.Anc
}

func main() {
	out := flag.String("out", "", "the new file for the JSON lines (it must not exist)")
	roots := flag.String("roots", "", "folders to walk, separated by commas (default: the home folder and the app folders)")
	maxEmit := flag.Int("max-depth", 9, "the largest depth below a root of an example without a tag")
	perDir := flag.Int("per-folder", 40, "the largest number of examples from the sub folders of one folder")
	flag.Parse()
	if *out == "" {
		fmt.Fprintln(os.Stderr, "namedump: give -out")
		os.Exit(1)
	}
	e := env.NewReal()
	t := &tool{st: env.StyleOf(e.OS()), home: e.Folder(env.Home), guard: protect.New(e), ruleAt: map[string]*rules.Rule{},
		skip: map[string]bool{}, maxEmit: *maxEmit, perDir: *perDir, sem: make(chan struct{}, runtime.NumCPU())}
	pack, err := rules.Loader{Env: e, Guard: t.guard}.LoadEmbedded()
	if err != nil {
		fmt.Fprintln(os.Stderr, "namedump:", err)
		os.Exit(3)
	}
	t.matcher = detect.NewMatcher(pack.Projects)
	for i := range pack.Rules {
		r := &pack.Rules[i]
		for _, pat := range r.Patterns {
			for _, p := range rules.Expand(pat, nil) {
				if k := t.st.Key(p); t.ruleAt[k] == nil {
					t.ruleAt[k] = r
				}
			}
		}
	}
	for _, p := range e.Folders(env.SetApps) {
		if p != "" {
			t.apps = append(t.apps, t.st.Key(p))
		}
	}
	t.temp = e.Folder(env.Temp)
	if abs, err := absPath(*out); err == nil {
		t.skip[t.st.Key(t.st.Dir(abs))] = true // never the examples themselves
	}
	var list []string
	if *roots != "" {
		list = strings.Split(*roots, ",")
	} else {
		list = append(list, t.home)
		list = append(list, e.Folders(env.SetApps)...)
		if p := e.Folder(env.ProgramData); p != "" {
			list = append(list, p)
		}
	}
	f, err := os.OpenFile(*out, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		fmt.Fprintln(os.Stderr, "namedump:", err)
		os.Exit(3)
	}
	t.w = bufio.NewWriterSize(f, 1<<20)
	t.enc = json.NewEncoder(t.w)
	t.enc.SetEscapeHTML(false)
	start := time.Now()
	seen := map[string]bool{}
	for _, r := range list {
		r = strings.TrimSpace(r)
		k := t.st.Key(r)
		if r == "" || seen[k] {
			continue
		}
		seen[k] = true
		// A root inside another root is walked by the outer one.
		inside := false
		for _, o := range list {
			if o = strings.TrimSpace(o); o != "" && t.st.Strictly(r, o) {
				inside = true
			}
		}
		if inside {
			continue
		}
		fmt.Fprintf(os.Stderr, "walk %s\n", r)
		t.walk(r, state{root: r}, true)
	}
	t.w.Flush()
	f.Close()
	fmt.Fprintf(os.Stderr, "namedump: %d folders, %d examples, %s\n", t.folders, t.n, time.Since(start).Round(time.Second))
}

func absPath(p string) (string, error) {
	wd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	st := env.HostStyle()
	if st.IsAbs(p) {
		return st.Clean(p), nil
	}
	return st.Clean(st.Join(wd, p)), nil
}

// walk measures one folder and its tree, writes the examples and returns the record of the tree. emit tells
// if the folder itself can be an example (the parent chose it).
func (t *tool) walk(dir string, s state, emit bool) scan.Rec {
	var rec scan.Rec
	entries, err := scan.ReadDir(dir)
	if err != nil && len(entries) == 0 {
		return rec
	}
	t.progress(dir)
	k := t.st.Key(dir)
	if r := t.ruleAt[k]; r != nil && (s.rule == nil || s.ruleDep > 0) {
		s.rule, s.ruleDep = r, 0
	}
	hits, anc := t.matcher.Examine(dir, entries, s.anc)
	hitAt := map[string]*detect.Hit{}
	for i := range hits {
		hitAt[t.st.Key(hits[i].Path)] = &hits[i]
	}
	var subs []string
	for _, en := range entries {
		switch {
		case en.Err != nil || en.Reparse || en.Mount:
		case en.Dir:
			subs = append(subs, en.Name)
		case en.Cloud:
			rec.AddFile(en.Name, 0, en.Mod)
		default:
			rec.AddFile(en.Name, en.Size, en.Mod)
		}
	}
	// The sub folders that can be examples: at most perDir, the ones with the smallest hash of the name.
	chosen := map[string]bool{}
	if len(subs) <= t.perDir {
		for _, n := range subs {
			chosen[n] = true
		}
	} else {
		byHash := append([]string(nil), subs...)
		sort.Slice(byHash, func(i, j int) bool { return scan.SampleHash(byHash[i]) < scan.SampleHash(byHash[j]) })
		for _, n := range byHash[:t.perDir] {
			chosen[n] = true
		}
	}
	recs := make([]scan.Rec, len(subs))
	var wg sync.WaitGroup
	for i, n := range subs {
		p := t.st.Join(dir, n)
		if t.skip[t.st.Key(p)] {
			continue
		}
		c := state{root: s.root, depth: s.depth + 1, rule: s.rule, ruleDep: s.ruleDep + 1, det: s.det,
			detDep: s.detDep + 1, anc: anc}
		if h := hitAt[t.st.Key(p)]; h != nil && s.det == nil {
			c.det, c.detDep = h, 0
		}
		select {
		case t.sem <- struct{}{}:
			wg.Add(1)
			go func(i int, p string, c state, e bool) {
				defer wg.Done()
				recs[i] = t.walk(p, c, e)
				<-t.sem
			}(i, p, c, chosen[n])
		default:
			recs[i] = t.walk(p, c, chosen[n])
		}
	}
	wg.Wait()
	for i := range recs {
		rec.Merge(&recs[i])
		rec.Dirs++
	}
	if emit && rec.Files > 0 {
		t.write(dir, s, anc != nil, &rec)
	}
	return rec
}

func (t *tool) progress(dir string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.folders++
	if time.Since(t.lastNote) > 10*time.Second {
		t.lastNote = time.Now()
		fmt.Fprintf(os.Stderr, "  %d folders, %d examples: %s\n", t.folders, t.n, dir)
	}
}

// write writes the example of one folder when it has a tag, or when it is near enough to its root.
func (t *tool) write(dir string, s state, inProj bool, rec *scan.Rec) {
	l := line{OS: string(t.st.OS()), Path: strings.Join(rank.PathSegments(t.st, t.home, dir), "/"),
		Files: append([]string{}, rec.Sample...), NFiles: rec.Files, NDirs: rec.Dirs, Size: rec.Size,
		Ext: rec.Ext[:], Depth: len(t.st.Segments(dir)), Root: strings.Join(rank.PathSegments(t.st, t.home, s.root), "/"),
		InProj: inProj}
	l.Hidden = strings.HasPrefix(t.st.Base(dir), ".")
	if !rec.Newest.IsZero() {
		l.Newest = rec.Newest.Unix()
	}
	tagged := false
	if s.rule != nil && s.ruleDep <= 2 {
		l.Rule, l.RuleCat, l.RuleGrp, l.Regen, l.RuleApp, l.RuleDep = s.rule.ID, s.rule.Category, s.rule.Group,
			s.rule.Regenerable, s.rule.App, s.ruleDep
		tagged = true
	}
	if s.det != nil && s.detDep <= 2 {
		l.Det, l.DetDep = s.det.Project.ID, s.detDep
		l.Project = strings.Join(rank.PathSegments(t.st, t.home, s.det.ProjectDir), "/")
		tagged = true
	}
	if s.rule != nil && s.ruleDep > 2 || s.det != nil && s.detDep > 2 {
		return // deep inside a tagged folder: the examples would repeat the same names
	}
	k := t.st.Key(dir)
	if r := t.guard.Check(dir, protect.FromRule, protect.Content{}); r.Protected {
		l.Prot = r.Why
	}
	for _, a := range t.apps {
		if t.st.Strictly(k, a) {
			rest := t.st.Segments(k)[len(t.st.Segments(a)):]
			l.AppRoot = rest[0]
		}
	}
	if t.temp != "" && t.st.Strictly(k, t.st.Key(t.temp)) {
		l.InTemp = true
	}
	if !tagged && s.depth > t.maxEmit {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if err := t.enc.Encode(&l); err != nil {
		fmt.Fprintln(os.Stderr, "namedump:", err)
		os.Exit(3)
	}
	t.n++
}
