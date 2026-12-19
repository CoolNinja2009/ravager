// Command ravager is a command-line disk cleaner. This file only reads the arguments, calls the packages and
// writes the output. See DESIGN.md.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"sort"
	"strconv"
	"strings"
	"time"

	"ravager/internal/detect"
	"ravager/internal/engine"
	"ravager/internal/env"
	"ravager/internal/out"
	"ravager/internal/protect"
	"ravager/internal/rank"
	"ravager/internal/recycle"
	"ravager/internal/rules"
)

// Exit codes.
const (
	exitOK      = 0
	exitUsage   = 1
	exitSkipped = 2
	exitFailure = 3
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	code := run(ctx, os.Args[1:], os.Stdout, os.Stderr, env.NewReal())
	stop()
	os.Exit(code)
}

const usage = `Ravager finds disk space that you can get back. It reads names, sizes and dates only.

Usage:
  ravager scan [paths] [--json] [--out file] [--category c,...] [--min-size n] [--all-drives]
               [--orphan-days n] [--stale-days n] [--stale-min-size n]
  ravager explain <path> [--json] [--orphan-days n] [--stale-days n] [--stale-min-size n]
  ravager rules [--json]
  ravager version [--json]
  ravager clean --from <file> [--dry-run] [--review] [--json]
               [--orphan-days n] [--stale-days n] [--stale-min-size n]
  ravager unfold <folder> [--json]
  ravager feedback ...   (not implemented)

Run "ravager <command> --help" for the details of a command.
`

const scanHelp = `Usage: ravager scan [paths] [--json] [--out file] [--category c,...] [--min-size n] [--all-drives]

Find the items that you can get back. Nothing is changed on the disk.

Without paths, scan reads the known locations of the rules and looks for the folders of projects (build
output) in the user profile folder, and in the folders Desktop, Documents, Pictures, Music and Videos when
they are outside the profile. It does not enter the data folders of apps (AppData) for projects.
With paths, scan limits the project search to those paths. The rules report only the folders inside them.

Options:
  --json             Write one JSON object on each line (format version 1).
  --out <file>       Write the JSON lines to a new file as UTF-8 (for clean --from). The file must not
                     exist. Without --json, the table also goes to the screen. With --json, the screen
                     gets nothing.
  --category c,...   Report only these categories (for example shader,build).
  --min-size n       Report only items of at least n bytes (a suffix K, M or G is allowed).
  --all-drives       Also look for projects on each fixed drive (not with paths). The search does not
                     enter the Windows folder, the program folders, ProgramData and the Recycle Bin.
  --orphan-days n    An orphan folder must be unused for n days (default 180).
  --stale-days n     A stale entry of Downloads must be unused for n days (default 180).
  --stale-min-size n A stale entry must have at least n bytes (default 100M).

The built-in detectors find folders in AppData that no installed app has (orphan), large old entries in
Downloads (stale) and installers in Downloads of apps that are installed (leftover). Their items are always
in the review group.

Exit codes: 0 success, 1 wrong usage, 2 success but some folders were not read, 3 failure.
`

const cleanHelp = `Usage: ravager clean --from <file> [--dry-run] [--review] [--json]

Move the items of a file to the Recycle Bin. Ravager never deletes permanently.

The file has JSON lines: the candidate lines of "ravager scan --json", or lines with only "id" and "path".
Other lines of the scan output are ignored. The file can be UTF-8 (with or without a BOM) or UTF-16
with a BOM. In PowerShell, make it with: ravager scan --out scan.jsonl A line that is not valid stops the command before any move.
There is no clean of all items: without --from, clean does nothing.

Immediately before the move of each item, clean checks it again: the Protected check, the rule or the
detector (the item must be a candidate of the same rule and group), the processes that run, and links in
the path. Then it checks the Recycle Bin of the drive (a fixed drive, the bin is on, the item fits). An item
that fails a check is kept, and its line tells why. After each move, clean checks that the item is gone and
that the Recycle Bin has it. If this check fails, clean stops at once.

The Recycle Bin of Windows cannot take a folder when the full path of a file in it has more than 259
characters. Then clean folds the folder before the move: it renames the parts with long paths into the
folder .ravager-long in the item, with a manifest of their original places. The line of the item has
"folded" (the number of parts). If you restore such a folder from the Recycle Bin, run
"ravager unfold <folder>" to put the parts back. When the move does not succeed, clean undoes the fold.

Options:
  --from <file>      The file with the items.
  --dry-run          Do all the checks, but move nothing. Nothing on the disk changes.
  --review           Also move items of the group review. Without it, only safe items move.
  --json             Write one JSON object on each line (format version 1).
  --orphan-days n, --stale-days n, --stale-min-size n
                     The thresholds of the built-in detectors. Use the values of the scan.

Exit codes: 0 all items moved (or would move), 1 wrong usage or a bad file, 2 success but some items were
kept, 3 failure (the run stopped).
`

const unfoldHelp = `Usage: ravager unfold <folder> [--json]

Put the parts of a folded folder back at their original places. Use it after you restore a folded folder
from the %s (the clean line of the folder had "folded").

Unfold reads <folder>\.ravager-long\manifest.jsonl and renames each part back. It never replaces a file or
a folder that exists: such a part stays in .ravager-long, and the output tells its path. Then make the
place free and run unfold again. When all parts are back, unfold removes the manifest and the folder
.ravager-long. Unfold does not follow links, and it refuses a manifest that is not valid.

Options:
  --json             Write one JSON object on each line (format version 1).

Exit codes: 0 all parts are back, 1 wrong usage, 2 some parts stay in .ravager-long, 3 unfold refused the
folder (nothing changed).
`

// newBin makes the bin of clean: the Recycle Bin on Windows (bin_windows.go), the Trash on macOS and Linux
// (bin_unix.go). Tests replace it with a fake bin. The real bin panics in a test.
var newBin = realBin

// run runs one command and returns the exit code.
func run(ctx context.Context, args []string, stdout, stderr io.Writer, e env.Env) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return exitUsage
	}
	cmd, rest := args[0], args[1:]
	switch cmd {
	case "-h", "--help", "help":
		fmt.Fprint(stdout, usage)
		return exitOK
	case "feedback":
		fmt.Fprintf(stderr, "ravager %s: not implemented\n", cmd)
		return exitUsage
	case "scan", "explain", "rules", "version", "clean", "unfold":
	default:
		fmt.Fprintf(stderr, "ravager: unknown command %q\n\n%s", cmd, usage)
		return exitUsage
	}
	a, err := parseArgs(rest)
	if err != nil {
		fmt.Fprintf(stderr, "ravager %s: %v\n", cmd, err)
		return exitUsage
	}
	if a.help {
		switch cmd {
		case "scan":
			fmt.Fprint(stdout, scanHelp)
		case "clean":
			fmt.Fprint(stdout, cleanHelp)
		case "unfold":
			fmt.Fprintf(stdout, unfoldHelp, out.BinName(e.OS()))
		default:
			fmt.Fprint(stdout, usage)
		}
		return exitOK
	}
	if err := a.checkFor(cmd); err != nil {
		fmt.Fprintf(stderr, "ravager %s: %v\n", cmd, err)
		return exitUsage
	}
	pack, err := loadPack(e, stderr)
	if err != nil {
		fmt.Fprintf(stderr, "ravager: %v\n", err)
		return exitFailure
	}
	switch cmd {
	case "version":
		return cmdVersion(a, pack, e, stdout)
	case "rules":
		return cmdRules(a, pack, stdout)
	case "explain":
		return cmdExplain(ctx, a, e, pack, stdout, stderr)
	case "clean":
		return cmdClean(ctx, a, e, pack, stdout, stderr)
	case "unfold":
		return cmdUnfold(a, e, pack, stdout, stderr)
	}
	return cmdScan(ctx, a, e, pack, stdout, stderr)
}

// loadPack loads the embedded pack and the user rules. A bad user file is a warning.
func loadPack(e env.Env, stderr io.Writer) (*rules.Pack, error) {
	l := rules.Loader{Env: e, Guard: protect.New(e)}
	p, err := l.LoadEmbedded()
	if err != nil {
		return nil, err
	}
	for _, uerr := range l.LoadUser(p) {
		fmt.Fprintf(stderr, "warning: %v\n", uerr)
	}
	return p, nil
}

type args struct {
	json       bool
	help       bool
	categories map[string]bool
	minSize    int64
	allDrives  bool
	limits     detect.Thresholds
	paths      []string
	from       string // clean: the file
	out        string // scan: the file for the JSON lines
	dryRun     bool   // clean
	review     bool   // clean
	scanOnly   bool   // an option of scan only was given (category, min-size, all-drives)
}

// checkFor refuses the options that the command does not take.
func (a args) checkFor(cmd string) error {
	if cmd != "scan" && a.out != "" {
		return fmt.Errorf("--out is an option of scan")
	}
	if cmd != "clean" && (a.from != "" || a.dryRun || a.review) {
		return fmt.Errorf("--from, --dry-run and --review are options of clean")
	}
	if cmd == "unfold" {
		if a.scanOnly || a.limits != (detect.Thresholds{}) {
			return fmt.Errorf("unfold takes only a folder and --json")
		}
		if len(a.paths) != 1 {
			return fmt.Errorf("give one folder")
		}
	}
	if cmd == "clean" {
		if a.scanOnly {
			return fmt.Errorf("--category, --min-size and --all-drives are options of scan")
		}
		if len(a.paths) > 0 {
			return fmt.Errorf("give the items in a file with --from, not as arguments")
		}
		if a.from == "" {
			return fmt.Errorf("give --from <file>. There is no clean of all items")
		}
	}
	return nil
}

// parseArgs reads the options. An option can be before or after the paths.
func parseArgs(in []string) (args, error) {
	var a args
	for i := 0; i < len(in); i++ {
		s := in[i]
		if !strings.HasPrefix(s, "-") || s == "-" {
			a.paths = append(a.paths, s)
			continue
		}
		name, val, hasVal := strings.Cut(strings.TrimLeft(s, "-"), "=")
		need := func() (string, error) {
			if hasVal {
				return val, nil
			}
			if i+1 >= len(in) {
				return "", fmt.Errorf("option --%s needs a value", name)
			}
			i++
			return in[i], nil
		}
		switch name {
		case "json":
			a.json = true
		case "all-drives":
			a.allDrives, a.scanOnly = true, true
		case "dry-run":
			a.dryRun = true
		case "review":
			a.review = true
		case "out":
			v, err := need()
			if err != nil {
				return a, err
			}
			if v == "" {
				return a, fmt.Errorf("option --out needs a file")
			}
			a.out = v
		case "from":
			v, err := need()
			if err != nil {
				return a, err
			}
			if v == "" {
				return a, fmt.Errorf("option --from needs a file")
			}
			a.from = v
		case "orphan-days", "stale-days":
			v, err := need()
			if err != nil {
				return a, err
			}
			n, err := strconv.Atoi(v)
			if err != nil || n < 1 {
				return a, fmt.Errorf("%q is not a number of days", v)
			}
			if name == "orphan-days" {
				a.limits.OrphanDays = n
			} else {
				a.limits.StaleDays = n
			}
		case "stale-min-size":
			v, err := need()
			if err != nil {
				return a, err
			}
			n, err := parseSize(v)
			if err != nil || n < 1 {
				return a, fmt.Errorf("%q is not a size", v)
			}
			a.limits.StaleMinSize = n
		case "h", "help":
			a.help = true
		case "category":
			a.scanOnly = true
			v, err := need()
			if err != nil {
				return a, err
			}
			a.categories = map[string]bool{}
			for _, c := range strings.Split(v, ",") {
				c = strings.TrimSpace(c)
				if !contains(rules.Categories, c) {
					return a, fmt.Errorf("unknown category %q", c)
				}
				a.categories[c] = true
			}
		case "min-size":
			a.scanOnly = true
			v, err := need()
			if err != nil {
				return a, err
			}
			n, err := parseSize(v)
			if err != nil {
				return a, err
			}
			a.minSize = n
		default:
			return a, fmt.Errorf("unknown option %q", s)
		}
	}
	return a, nil
}

func contains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

func parseSize(s string) (int64, error) {
	mult := int64(1)
	t := strings.ToUpper(strings.TrimSpace(s))
	if t != "" {
		switch t[len(t)-1] {
		case 'K':
			mult, t = 1<<10, t[:len(t)-1]
		case 'M':
			mult, t = 1<<20, t[:len(t)-1]
		case 'G':
			mult, t = 1<<30, t[:len(t)-1]
		}
	}
	n, err := strconv.ParseInt(t, 10, 64)
	if err != nil || n < 0 {
		return 0, fmt.Errorf("%q is not a size", s)
	}
	return n * mult, nil
}

func cmdVersion(a args, p *rules.Pack, e env.Env, w io.Writer) int {
	if a.json {
		j := out.NewJSON(w, nil)
		j.Hello(out.Hello{Tool: "ravager", Version: engine.Version, Rules: p.Version, Models: rank.Models,
			OS: string(e.OS())})
		return exitOK
	}
	fmt.Fprintf(w, "ravager %s\nrules %s\nmodels %s\n", engine.Version, p.Version, rank.Models)
	return exitOK
}

func cmdRules(a args, p *rules.Pack, w io.Writer) int {
	if a.json {
		j := out.NewJSON(w, nil)
		j.Line(out.RulesHead{Head: out.NewHead("rules"), Rules: p.Version, RuleCount: len(p.Rules), Detectors: len(p.Projects)})
		for _, r := range p.Rules {
			j.Line(out.RuleLine{Head: out.NewHead("rule"), ID: r.ID, App: r.App, Category: r.Category, Group: r.Group,
				Regenerable: r.Regenerable, Paths: nonNil(r.Paths), Running: nonNil(r.Running), MinAgeDays: r.MinAgeDays, Note: r.Note, Source: r.Source,
				Links: r.Links, RunningApp: r.RunningApp})
		}
		for _, d := range p.Projects {
			j.Line(out.DetectorLine{Head: out.NewHead("detector"), ID: d.ID, App: d.App, Category: d.Category, Group: d.Group,
				Markers: nonNil(d.Marker), Dirs: nonNil(d.Dirs), Deep: nonNil(d.Deep), Proof: d.Proof, Under: d.Under, Note: d.Note, Source: d.Source,
				Links: d.Links})
		}
		for _, b := range detect.Builtins(a.limits) {
			j.Line(out.BuiltinLine{Head: out.NewHead("builtin"), ID: b.ID, Category: b.Category, Group: "review",
				Places: b.Places, Limits: b.Limits, Note: b.Note})
		}
		return exitOK
	}
	fmt.Fprintf(w, "Rule pack %s: %d rules, %d detectors\n\nRULES\n", p.Version, len(p.Rules), len(p.Projects))
	for _, r := range p.Rules {
		fmt.Fprintf(w, "  %-22s %-9s %-7s %s\n", r.ID, r.Category, r.Group, strings.Join(r.Paths, "  "))
		if r.Source != "" {
			fmt.Fprintf(w, "      source: %s\n", r.Source)
		}
	}
	fmt.Fprintf(w, "\nDETECTORS\n")
	for _, d := range p.Projects {
		extra := ""
		if d.Proof != "" {
			extra += " proof=" + d.Proof
		}
		if d.Under != "" {
			extra += " under=" + d.Under
		}
		if d.Links {
			extra += " links"
		}
		fmt.Fprintf(w, "  %-18s marker %-40s dirs %s%s\n", d.ID, strings.Join(d.Marker, ","), strings.Join(append(append([]string{}, d.Dirs...), d.Deep...), ","), extra)
		if d.Source != "" {
			fmt.Fprintf(w, "      source: %s\n", d.Source)
		}
	}
	fmt.Fprintf(w, "\nBUILT-IN DETECTORS (group review)\n")
	for _, b := range detect.Builtins(a.limits) {
		var lim []string
		for k, v := range b.Limits {
			lim = append(lim, fmt.Sprintf("%s=%d", k, v))
		}
		sort.Strings(lim)
		fmt.Fprintf(w, "  %-14s %-9s %s  %s\n      %s\n", b.ID, b.Category, strings.Join(b.Places, "  "), strings.Join(lim, " "), b.Note)
	}
	return exitOK
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// absPath makes a path that the user typed absolute and clean. On macOS and Linux it also resolves the links of the
// parent folders (env.Canonical).
func absPath(p string) (string, error) { return env.Canonical(p) }

func cmdExplain(ctx context.Context, a args, e env.Env, p *rules.Pack, stdout, stderr io.Writer) int {
	if len(a.paths) != 1 {
		fmt.Fprintln(stderr, "ravager explain: give one path")
		return exitUsage
	}
	path, err := absPath(a.paths[0])
	if err != nil {
		fmt.Fprintf(stderr, "ravager explain: %v\n", err)
		return exitUsage
	}
	eng := engine.New(e, p, protect.New(e), out.Discard{})
	ex := eng.ExplainWith(ctx, path, engine.Options{Limits: a.limits})
	if a.json {
		out.NewJSON(stdout, nil).Line(ex)
	} else {
		out.PrintExplain(stdout, ex)
	}
	return exitOK
}

func cmdScan(ctx context.Context, a args, e env.Env, p *rules.Pack, stdout, stderr io.Writer) int {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var sink out.Sink
	var j *out.JSON
	switch {
	case a.out != "":
		// The JSON lines go to a new file as UTF-8. Without --json, the table also goes to standard output.
		f, err := os.OpenFile(a.out, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if err != nil {
			if errors.Is(err, os.ErrExist) {
				err = fmt.Errorf("%s exists. Give a new file: scan never writes over a file", a.out)
			}
			fmt.Fprintf(stderr, "ravager scan: %v\n", err)
			return exitUsage
		}
		defer func() {
			if err := f.Close(); err != nil {
				fmt.Fprintf(stderr, "ravager scan: %v\n", err)
			}
		}()
		j = out.NewJSON(f, cancel)
		sink = j
		if !a.json {
			sink = teeSink{j, out.NewTable(stdout, stderr)}
		}
	case a.json:
		j = out.NewJSON(stdout, cancel)
		sink = j
	default:
		sink = out.NewTable(stdout, stderr)
	}
	if a.allDrives && len(a.paths) > 0 {
		fmt.Fprintln(stderr, "ravager scan: --all-drives cannot be used with paths")
		return exitUsage
	}
	opts := engine.Options{Categories: a.categories, MinSize: a.minSize, AllDrives: a.allDrives, Limits: a.limits}
	for _, s := range a.paths {
		ap, err := absPath(s)
		if err != nil {
			fmt.Fprintf(stderr, "ravager scan: %v\n", err)
			return exitUsage
		}
		opts.Paths = append(opts.Paths, ap)
	}
	eng := engine.New(e, p, protect.New(e), sink)
	sum := eng.Scan(ctx, opts)
	if j != nil && j.Err() != nil {
		fmt.Fprintf(stderr, "ravager scan: cannot write the output: %v\n", j.Err())
		return exitFailure
	}
	if ctx.Err() != nil {
		fmt.Fprintln(stderr, "ravager scan: stopped")
		return exitFailure
	}
	if sum.ReadErrors > 0 {
		return exitSkipped
	}
	return exitOK
}

func cmdClean(ctx context.Context, a args, e env.Env, p *rules.Pack, stdout, stderr io.Writer) int {
	f, err := os.Open(a.from)
	if err != nil {
		fmt.Fprintf(stderr, "ravager clean: %v\n", err)
		return exitUsage
	}
	items, err := engine.ReadCleanList(f)
	f.Close()
	if err != nil {
		fmt.Fprintf(stderr, "ravager clean: %s: %v. Nothing was moved.\n", a.from, err)
		return exitUsage
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var sink out.CleanSink
	var j *out.JSON
	if a.json {
		// A failed write (the host closed the pipe) stops the run before the next item.
		j = out.NewJSON(stdout, cancel)
		sink = j
	} else {
		sink = out.NewCleanTable(stdout, stderr)
	}
	eng := engine.New(e, p, protect.New(e), out.Discard{})
	sum := eng.Clean(ctx, items, recycle.New(newBin(e)), engine.CleanOptions{Limits: a.limits, DryRun: a.dryRun, Review: a.review}, sink)
	switch {
	case j != nil && j.Err() != nil:
		fmt.Fprintf(stderr, "ravager clean: cannot write the output: %v\n", j.Err())
		return exitFailure
	case sum.Stopped:
		fmt.Fprintln(stderr, "ravager clean: stopped")
		return exitFailure
	case sum.Kept > 0:
		return exitSkipped
	}
	return exitOK
}

// cmdUnfold puts the parts of a fold back (recycle.Unfold).
func cmdUnfold(a args, e env.Env, p *rules.Pack, stdout, stderr io.Writer) int {
	t0 := time.Now()
	folder, err := absPath(a.paths[0])
	if err != nil {
		fmt.Fprintf(stderr, "ravager unfold: %v\n", err)
		return exitUsage
	}
	var j *out.JSON
	if a.json {
		j = out.NewJSON(stdout, nil)
		j.Hello(out.Hello{Tool: "ravager", Version: engine.Version, Rules: p.Version, Models: rank.Models,
			OS: string(e.OS())})
	}
	res, err := recycle.Unfold(folder)
	if err != nil {
		if j != nil {
			j.CleanError(out.CleanError{Path: folder, Why: recycle.WhyOf(err), Error: err.Error()})
		} else {
			fmt.Fprintf(stderr, "ravager unfold: %v. Nothing was changed.\n", err)
		}
		return exitFailure
	}
	d := out.UnfoldDone{Path: folder, Parts: len(res.Parts), Removed: res.Removed, Ignored: res.Ignored}
	var lines []out.UnfoldPart
	for _, pt := range res.Parts {
		l := out.UnfoldPart{N: pt.N, Path: pt.Path, Result: pt.Result, Why: pt.Why}
		if pt.Err != nil {
			l.Error = pt.Err.Error()
		}
		switch pt.Result {
		case recycle.UnfoldRestored:
			d.Restored++
		case recycle.UnfoldInPlace:
			d.InPlace++
		default:
			d.Kept++
		}
		lines = append(lines, l)
		if j != nil {
			j.UnfoldPart(l)
		}
	}
	d.ElapsedMS = time.Since(t0).Milliseconds()
	if j != nil {
		j.UnfoldDone(d)
		if j.Err() != nil {
			fmt.Fprintf(stderr, "ravager unfold: cannot write the output: %v\n", j.Err())
			return exitFailure
		}
	} else {
		out.PrintUnfold(stdout, e.OS(), lines, d)
	}
	if d.Kept > 0 || !d.Removed {
		return exitSkipped
	}
	return exitOK
}

// teeSink gives each line to two sinks (scan --out without --json: the file and the table).
type teeSink struct{ a, b out.Sink }

func (t teeSink) Hello(h out.Hello)         { t.a.Hello(h); t.b.Hello(h) }
func (t teeSink) Progress(p out.Progress)   { t.a.Progress(p); t.b.Progress(p) }
func (t teeSink) Candidate(c out.Candidate) { t.a.Candidate(c); t.b.Candidate(c) }
func (t teeSink) Skipped(s out.Skipped)     { t.a.Skipped(s); t.b.Skipped(s) }
func (t teeSink) Done(d out.Done)           { t.a.Done(d); t.b.Done(d) }
