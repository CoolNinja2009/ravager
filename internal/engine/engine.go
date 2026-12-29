// Package engine is the candidate pipeline. It joins the rules, the project detectors, the scanner and the
// Protected check, and writes the candidates to a sink. It is the only place that calls Guard.Check for a
// candidate (see admit), so no item can reach the output without that check.
package engine

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"ravager/internal/apps"
	"ravager/internal/detect"
	"ravager/internal/env"
	"ravager/internal/feedback"
	"ravager/internal/out"
	"ravager/internal/protect"
	"ravager/internal/rank"
	"ravager/internal/rules"
	"ravager/internal/scan"
)

// Version is the version of the tool. A release build sets it with -ldflags -X (tools/package.sh): the release
// workflow adds 1 to the last number for each release. Change it here only for a new first or second number.
var Version = "0.1.0"

// ProjectActiveDays is the age limit of the project rule: a project whose source changed in this time is
// "project_active" and goes to review.
const ProjectActiveDays = 14

// Engine finds candidates.
type Engine struct {
	Env     env.Env
	Pack    *rules.Pack
	Guard   *protect.Guard
	Sink    out.Sink
	Workers int
	// ReadDir replaces the folder reader of the scanner (the fast and the exact one). Only tests set it.
	ReadDir func(path string) ([]scan.Entry, error)
	// Stat replaces the reader of one entry (scan.Stat) for the check "the item is a mount point" and for the finder.
	// Only tests set it.
	Stat func(path string) (scan.Entry, error)
	// VolumeSerial gives the serial number of the volume of a drive (false: not known). Only tests set it.
	VolumeSerial func(root string) (uint32, bool)
	// Procs lists the names of the processes that run now. The default is apps.Running. A test replaces it.
	// A scan and an explain call it one time.
	Procs func() []string
	// Apps builds the evidence list of the installed apps (internal/apps). The default reads the registry and
	// the folders of the environment. A test replaces it. A scan and an explain call it at most one time, and
	// only when a built-in detector needs it.
	Apps func(procs []string) *apps.Evidence
	// Ranker gives the scores of the models. Nil: the fixed table of DESIGN.md section 9 ("models":"none") and
	// no network detector. cmd/ravager sets the embedded models (rank.Embedded).
	Ranker Ranker
	// Feedback has the decisions of the user (internal/feedback). Nil: no feedback and no exclusion list. A path on
	// the exclusion list, and a path inside it, is never a candidate (why excluded). A path that holds an
	// excluded path is not a candidate too (why contains_excluded). Scan, explain and clean all use it.
	Feedback *feedback.Book

	// CleanWorkers is the number of items that a clean works on at the same time. 0: by the processor.
	CleanWorkers int

	matcher *detect.Matcher
	shared  *shared // only during a clean
}

// New makes an engine.
func New(e env.Env, p *rules.Pack, g *protect.Guard, s out.Sink) *Engine {
	return &Engine{Env: e, Pack: p, Guard: g, Sink: s, Procs: apps.Running, VolumeSerial: env.VolumeSerial, matcher: detect.NewMatcher(p.Projects),
		Apps: func(procs []string) *apps.Evidence { return apps.Build(apps.ReadSources(e), e, procs) }}
}

// Options are the options of a scan.
type Options struct {
	Paths      []string        // absolute paths. Empty: the known locations and the user profile.
	Categories map[string]bool // empty: all categories
	MinSize    int64
	// Level keeps the items of this clean level and of the levels before it. Empty: all items.
	Level string
	// AllDrives makes the project search walk each fixed drive too. It is used only when Paths is empty.
	AllDrives bool
	// Limits are the thresholds of the built-in detectors. Zero values take the defaults.
	Limits detect.Thresholds
}

// Summary is the result of a scan.
type Summary struct {
	Candidates   int
	BytesSafe    int64
	BytesReview  int64
	BytesBlocked int64 // the size of the blocked candidates (they are in BytesSafe or BytesReview too)
	Skipped      int   // the number of skipped lines
	ReadErrors   int   // folders that the scanner could not read (exit code 2)
	Protected    int   // items that the Protected check refused
}

// item is something that a rule or a detector named.
type item struct {
	path   string
	origin protect.Origin
	rule   *rules.Rule
	hit    *detect.Hit
	active bool // for a detector hit: the project is active (computed before)
	// det is the built-in detector: detect.OrphanID, or detDownloads for an entry of Downloads.
	det string
	// entry is the folder entry of a file (kind "file"). It is nil for a folder.
	entry *scan.Entry
	// app is the name of the app folder of an item of the network detector.
	app string
	// top is true for an item of the network detector directly in an orphan place (the folder of an app).
	top bool
}

// result is an item with its measures.
type result struct {
	detail    out.Detail
	rec       scan.Rec
	origin    protect.Origin
	protected protect.Result
	why       string // not empty when the item is not a candidate
	evidence  string // the evidence name of an installed app that matched (why app_installed)
}

// run is the state of one scan.
type run struct {
	e     *Engine
	ctx   context.Context
	stats scan.Stats

	skipped  atomic.Int64
	readErrs atomic.Int64

	mu        sync.Mutex
	sum       Summary
	published []string // keys of the published candidates
	opts      Options
	active    map[string]*activeVal
	allHits   map[string]bool
	procs     []string // the processes that run, from one snapshot
	limits    detect.Thresholds

	evOnce   sync.Once
	ev       *apps.Evidence
	dlOnce   sync.Once
	dlBulk   map[int64]bool
	keysOnce sync.Once
	find     finder
	late     []item   // the items of the rules with late: true
	ruleKeys []string // keys of all folders that a rule names (not limited to the paths)
}

type activeVal struct {
	once sync.Once
	val  bool
}

func newRun(e *Engine, ctx context.Context, o Options) *run {
	r := &run{e: e, ctx: ctx, opts: o, active: map[string]*activeVal{}, allHits: map[string]bool{},
		limits: o.Limits.WithDefaults()}
	if e.shared != nil {
		r.procs, _ = e.shared.read(e, false)
	} else if e.Procs != nil {
		r.procs = e.Procs()
	}
	return r
}

func (r *run) scanCfg() scan.Config {
	return scan.Config{Workers: r.e.Workers, OnSkip: r.onSkip, ReadDir: r.e.ReadDir, Stats: &r.stats}
}

func (r *run) onSkip(path, why string, err error) {
	r.skipped.Add(1)
	if !scan.Expected(why) {
		r.readErrs.Add(1)
	}
	s := out.Skipped{Path: path, Why: why}
	if err != nil {
		s.Error = err.Error()
	}
	r.e.Sink.Skipped(s)
}

// Scan finds the candidates and writes them to the sink.
func (e *Engine) Scan(ctx context.Context, o Options) Summary {
	t0 := time.Now()
	r := newRun(e, ctx, o)
	e.Sink.Hello(out.Hello{Tool: "ravager", Version: Version, Rules: e.Pack.Version, Models: e.modelsName(),
		OS: string(e.Env.OS())})
	stop := r.startProgress()

	// The order sets the priority of overlapping items (see publish): the rules, then the built-in detectors,
	// then the project detectors. A stale folder of Downloads is the item, and the project folders inside it
	// are not listed. The project walk does not enter a published folder of a built-in detector.
	matched := r.scanRules()
	for _, k := range r.scanBuiltins() {
		matched[k] = true
	}
	r.publishItems(r.late)
	r.scanProjects(matched)
	r.scanFinder()
	r.scanNetwork()

	stop()
	r.mu.Lock()
	sum := r.sum
	r.mu.Unlock()
	sum.Skipped = int(r.skipped.Load())
	sum.ReadErrors = int(r.readErrs.Load())
	e.Sink.Done(out.Done{Candidates: sum.Candidates, BytesSafe: sum.BytesSafe, BytesReview: sum.BytesReview,
		BytesBlocked: sum.BytesBlocked, ElapsedMS: time.Since(t0).Milliseconds(), Skipped: sum.Skipped})
	return sum
}

// startProgress writes a progress line each 250 ms. The returned function stops it.
func (r *run) startProgress() func() {
	done := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		t := time.NewTicker(250 * time.Millisecond)
		defer t.Stop()
		for {
			select {
			case <-done:
				return
			case <-r.ctx.Done():
				return
			case <-t.C:
				if r.stats.Dirs.Load() == 0 {
					continue
				}
				r.e.Sink.Progress(out.Progress{Dirs: r.stats.Dirs.Load(), Files: r.stats.Files.Load(),
					Bytes: r.stats.Bytes.Load(), Path: r.stats.Current()})
			}
		}
	}()
	return func() { close(done); wg.Wait() }
}

// inScope tells if a path is inside one of the paths that the user gave.
func (r *run) inScope(path string) bool {
	if len(r.opts.Paths) == 0 {
		return true
	}
	for _, p := range r.opts.Paths {
		if env.Within(path, p) {
			return true
		}
	}
	return false
}

// scanRules finds the folders of the rules. It returns the keys of all matched folders.
func (r *run) scanRules() map[string]bool {
	matched := map[string]bool{}
	var items, late []item
	// A pattern with a wildcard in its last name (for example %TEMP%\*) goes last, so a rule for one
	// exact folder keeps the folder.
	type pr struct {
		rule *rules.Rule
		pat  string
	}
	var exact, wild []pr
	for i := range r.e.Pack.Rules {
		rule := &r.e.Pack.Rules[i]
		for _, pat := range rule.Patterns {
			if rules.HasWildLast(pat) {
				wild = append(wild, pr{rule, pat})
			} else {
				exact = append(exact, pr{rule, pat})
			}
		}
	}
	for _, x := range append(exact, wild...) {
		skip := func(p, why string) { r.onSkip(p, why, nil) }
		if rules.IsSearch(x.pat) {
			skip = nil
		}
		for _, p := range rules.Expand(x.pat, skip) {
			k := env.Key(p)
			if matched[k] || !r.inScope(p) {
				continue
			}
			matched[k] = true
			it := item{path: p, origin: protect.FromRule, rule: x.rule}
			if x.rule.Late {
				late = append(late, it)
				continue
			}
			items = append(items, it)
		}
	}
	r.late = late
	r.publishItems(items)
	return matched
}

// publishItems evaluates the items at the same time and publishes them in their order.
func (r *run) publishItems(items []item) {
	inOrder(r.ctx, items, func(it item) []result { return []result{r.evaluate(it)} }, func(res result) { r.publish(res) })
}

// inOrder runs work for the values at the same time and gives the results to use in the order of the values, so the
// output is the same as with one thread. Many folders are small: the threads of one measure cannot share them.
func inOrder[T, R any](ctx context.Context, values []T, work func(T) []R, use func(R)) {
	n := min(max(runtime.NumCPU()/2, 2), 4)
	done := make([]chan []R, len(values))
	for i := range done {
		done[i] = make(chan []R, 1)
	}
	var next atomic.Int64
	for range min(n, len(values)) {
		go func() {
			for {
				i := int(next.Add(1)) - 1
				if i >= len(values) {
					return
				}
				var res []R
				if ctx.Err() == nil {
					res = work(values[i])
				}
				done[i] <- res
			}
		}()
	}
	for _, c := range done {
		for _, res := range <-c {
			if ctx.Err() != nil {
				break
			}
			use(res)
		}
	}
}

// admit is the one place where the candidate pipeline calls the Protected check.
func (e *Engine) admit(path string, o protect.Origin, rec *scan.Rec) protect.Result {
	var c protect.Content
	if rec != nil {
		c.VMDisks = rec.Ext[scan.GroupVMDisk]
		c.Secrets = rec.Secrets
	}
	return e.Guard.Check(path, o, c)
}

// readDir lists a folder with the fast reader, or with the reader of a test.
func (e *Engine) readDir(dir string) ([]scan.Entry, error) {
	if e.ReadDir != nil {
		return e.ReadDir(dir)
	}
	return scan.ReadDir(dir)
}

// isMount tells if the item is itself the root of another file system (macOS and Linux). Such an item is not a
// candidate (why mount). A path that cannot be read is not a mount point here: the measure reports it.
func (e *Engine) isMount(path string) bool {
	stat := e.Stat
	if stat == nil {
		stat = scan.Stat
	}
	st, err := stat(path)
	return err == nil && st.Mount
}

// hasProof tells if one of the names is directly in the folder (a file or a folder, no reparse point).
func (e *Engine) hasProof(dir string, names []string) bool {
	entries, _ := e.readDir(dir)
	for _, e := range entries {
		if e.Err != nil || e.Reparse {
			continue
		}
		for _, n := range names {
			if env.MatchName(n, e.Name) {
				return true
			}
		}
	}
	return false
}

// evaluate measures an item and decides its group, reasons and scores.
func (r *run) evaluate(it item) result {
	e := r.e
	// The exclusion list comes first. It covers the rules, the project detectors, the built-in detectors and the
	// network detector, because each of them goes through this function.
	if why := r.excludedWhy(it.path); why != "" {
		d := out.Detail{Path: it.path, Kind: "dir", ID: idOf(it.path), BlockedBy: []string{}}
		if it.entry != nil {
			d.Kind = "file"
		}
		return result{origin: it.origin, detail: d, why: why}
	}
	if it.det == detect.EmptyID || it.det == detect.ShortcutID {
		return r.evaluateFinder(it)
	}
	if it.det != "" {
		return r.evaluateBuiltin(it)
	}
	res := result{origin: it.origin}
	d := &res.detail
	d.Path, d.Kind = it.path, "dir"
	d.ID = idOf(it.path)
	if p := e.admit(it.path, it.origin, nil); p.Protected {
		res.protected = p
		return res
	}
	if e.isMount(it.path) {
		res.why = scan.WhyMount
		return res
	}
	if it.rule != nil && len(it.rule.Proof) > 0 && !e.hasProof(it.path, it.rule.Proof) {
		res.why = "no_proof"
		return res
	}
	cfg := r.scanCfg()
	var unread, mounts atomic.Int64
	cfg.OnSkip = countSkips(cfg.OnSkip, &unread, &mounts)
	links := (it.rule != nil && it.rule.Links) || (it.hit != nil && it.hit.Project.Links)
	use, _ := scan.MeasureExact(r.ctx, it.path, cfg, links)
	if r.ctx.Err() != nil {
		res.why = "cancelled"
		return res
	}
	rec := use.Rec
	res.rec = rec
	d.Size, d.Files, d.Shared = use.Alloc, rec.Files, use.Shared
	now := e.Env.Now()
	age := ageDays(now, rec.Newest)
	d.NewestWrite = rec.Newest.UTC().Format(time.RFC3339)
	lastUsed, accessReasons := r.lastUsed(rec.Newest, use.Days, nil)
	d.LastUsed = lastUsed.UTC().Format(time.RFC3339)
	d.BlockedBy = []string{}
	if rec.Files == 0 {
		res.why = "empty"
		return res
	}
	switch {
	case it.rule != nil:
		rl := it.rule
		if rl.MinAgeDays > 0 && age < rl.MinAgeDays {
			res.why = "too_new"
			return res
		}
		d.Group, d.Category, d.App, d.Rule, d.Regenerable = rl.Group, rl.Category, rl.App, rl.ID, rl.Regenerable
		d.Level = rl.EffectiveLevel()
		d.Reasons = []string{"rule"}
		if rl.Regenerable {
			d.Reasons = append(d.Reasons, "regenerable")
		}
	case it.hit != nil:
		h := it.hit
		pj := h.Project
		d.Group, d.Category, d.App, d.Rule, d.Regenerable = pj.Group, pj.Category, pj.App, pj.ID, true
		d.Level = pj.EffectiveLevel()
		d.Reasons = []string{"detector", "regenerable", "project:" + pj.ID}
		if h.Marker != "" {
			d.Reasons = append(d.Reasons, "marker:"+h.Marker)
		}
		if h.Proof != "" {
			d.Reasons = append(d.Reasons, "proof:"+h.Proof)
		}
		d.Reasons = append(d.Reasons, r.projectChecks(it, d)...)
		d.Project = env.Short(h.ProjectDir)
	}
	if unread.Load() > 0 {
		d.Group = "review"
		d.Reasons = append(d.Reasons, "unread_part")
	}
	if mounts.Load() > 0 {
		d.Group = "review"
		d.Reasons = append(d.Reasons, ReasonMountInside)
	}
	if e.Guard.ReviewOnly(it.path) {
		d.Group = "review"
		d.Reasons = append(d.Reasons, "review_only")
	}
	d.Reasons = append(d.Reasons, "age_days:"+itoa(age))
	d.Reasons = append(d.Reasons, accessReasons...)
	if d.Shared > 0 {
		d.Reasons = append(d.Reasons, "shared_links")
	}
	if it.rule != nil {
		d.BlockedBy = r.blockedBy(it.rule, it.path)
		if len(d.BlockedBy) > 0 {
			d.Reasons = append(d.Reasons, "blocked")
		}
	}
	src := source{rule: it.rule != nil, regenerable: d.Regenerable, detector: it.hit != nil}
	switch {
	case it.rule != nil:
		src.safe, src.packages = it.rule.Group == "safe", it.rule.Packages
	case it.hit != nil:
		src.safe = it.hit.Project.Group == "safe"
	}
	if !r.scoreModels(d, it.path, &rec, src) {
		d.ScoreSafe, d.ScoreWant = rank.Scores(d.Group, d.Size, age)
	}
	d.Text = rank.Text(d.Category, d.App, d.Group, d.Reasons, ageDays(now, lastUsed))
	if len(d.BlockedBy) > 0 {
		d.Text += " " + strings.Join(d.BlockedBy, ", ") + " runs now. Close it before you clean."
	}
	if d.Shared > 0 {
		d.Text += " Hard links in other folders keep some files, so the size is smaller than the folder."
	}
	checked := rec
	if it.rule != nil && it.rule.Packages {
		checked.Secrets = 0
		d.Reasons = append(d.Reasons, "packages")
	}
	res.protected = e.admit(it.path, it.origin, &checked)
	return res
}

// ReasonMountInside is the reason of a candidate with a mount point inside (macOS and Linux). Its group is
// review, and clean keeps it (why mount): a move to the Trash would take the files of the other file system.
const ReasonMountInside = "mount_inside"

// countSkips wraps the skip function of a measure. It counts the parts that could not be read (not a link and
// not a mount point) in unread, and the mount points in mounts.
func countSkips(base func(p, why string, err error), unread, mounts *atomic.Int64) func(p, why string, err error) {
	return func(p, why string, err error) {
		switch {
		case why == scan.WhyMount:
			mounts.Add(1)
		case !scan.Expected(why):
			unread.Add(1)
		}
		base(p, why, err)
	}
}

// publish writes a candidate to the sink when it passes the filters. It tells if it wrote it.
func (r *run) publish(res result) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	d := res.detail
	switch {
	case res.protected.Protected:
		r.sum.Protected++
		return false
	case res.why != "":
		return false
	case d.Size < r.opts.MinSize:
		return false
	case len(r.opts.Categories) > 0 && !r.opts.Categories[d.Category]:
		return false
	case r.opts.Level != "" && rules.LevelRank(d.Level) > rules.LevelRank(r.opts.Level):
		return false
	}
	k := env.Key(d.Path)
	for _, p := range r.published {
		if env.Within(k, p) || env.Within(p, k) {
			return false
		}
	}
	r.published = append(r.published, k)
	r.sum.Candidates++
	if d.Group == "safe" {
		r.sum.BytesSafe += d.Size
	} else {
		r.sum.BytesReview += d.Size
	}
	if len(d.BlockedBy) > 0 {
		r.sum.BytesBlocked += d.Size
	}
	r.e.Sink.Candidate(out.Candidate{Detail: d})
	return true
}

// blockedBy gives the processes that run now and block the candidate of a rule. A name of the list running
// blocks when a process has that name (apps.RunningMatches: the case is not important on Windows and macOS, and a
// process name that the system cut is also a match). With running_app, the name of the folder above the
// matched folder is the app: a process blocks when its name (without .exe, spaces removed, lower case) is equal
// to the normalised folder name. When the folder name has 6 or more characters, a process name that starts with
// it also blocks. A folder name of fewer than 3 characters never blocks.
func (r *run) blockedBy(rule *rules.Rule, path string) []string {
	seen := map[string]bool{}
	var out []string
	add := func(n string) {
		if k := strings.ToLower(n); !seen[k] {
			seen[k] = true
			out = append(out, n)
		}
	}
	for _, want := range rule.Running {
		for _, p := range r.procs {
			if apps.RunningMatches(r.e.Env.OS(), want, p) {
				add(want)
				break
			}
		}
	}
	if rule.RunningApp {
		app := normApp(filepath.Base(filepath.Dir(env.Short(path))))
		if n := len([]rune(app)); n >= 3 {
			for _, p := range r.procs {
				if apps.RunningAppMatches(r.e.Env.OS(), app, p) {
					add(p)
				}
			}
		}
	}
	sort.Slice(out, func(i, k int) bool { return strings.ToLower(out[i]) < strings.ToLower(out[k]) })
	if out == nil {
		out = []string{}
	}
	return out
}

// normApp makes a name comparable: lower case, no spaces, no ".exe" at the end.
func normApp(s string) string {
	s = strings.ToLower(strings.ReplaceAll(s, " ", ""))
	return strings.TrimSuffix(s, ".exe")
}

// sortItems puts the items in the order of their paths, so two scans give the same output.
func sortItems(items []item) {
	sort.Slice(items, func(i, k int) bool { return env.Key(items[i].path) < env.Key(items[k].path) })
}

func idOf(path string) string {
	h := sha256.Sum256([]byte(env.Key(path)))
	return "c" + hex.EncodeToString(h[:6])
}

func ageDays(now, t time.Time) int {
	if t.IsZero() || t.After(now) {
		return 0
	}
	return int(now.Sub(t).Hours() / 24)
}

func itoa(n int) string { return strconv.Itoa(n) }
