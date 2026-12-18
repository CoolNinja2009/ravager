// Package rules loads the rule pack (YAML, embedded in the program), checks it, and finds the folders that
// the rules name. A pack that breaks a check is refused as a whole.
package rules

import (
	"bytes"
	"embed"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"ravager/internal/env"
	"ravager/internal/protect"
)

//go:embed pack/*.yaml pack/checks.txt
var embedded embed.FS

// Categories that a rule can have.
var Categories = []string{"build", "shader", "appcache", "pkgcache", "ai", "orphan", "leftover", "stale", "unknown"}

// Rule is a known location of a regenerable or unused item.
type Rule struct {
	ID          string   `yaml:"id"`
	App         string   `yaml:"app"`
	Category    string   `yaml:"category"`
	Group       string   `yaml:"group"`
	Regenerable bool     `yaml:"regenerable"`
	Paths       []string `yaml:"paths"`
	Running     []string `yaml:"running"`
	MinAgeDays  int      `yaml:"min_age_days"`
	Note        string   `yaml:"note"`
	// Source is an https URL of a primary source, or "test:<check-id>" (a row of docs/checks.md).
	Source string `yaml:"source"`
	// Proof lists names (wildcards allowed) of files or folders. One of them must be directly in the matched
	// folder, or the folder is not a candidate (why no_proof).
	Proof StringList `yaml:"proof"`
	// Packages is true for a cache of packages of other people. The content check for secret names does not
	// run for such a rule, because a package can have a name such as cookies-1.0. Only the embedded pack can
	// set it.
	Packages bool `yaml:"packages"`
	// Links is true for a folder that can share files with other folders through hard links (a package store).
	// The measure then opens each file for its attributes and puts the files with a link outside the folder in
	// the field shared, not in the size.
	Links bool `yaml:"links"`
	// RunningApp is true when the folder above the matched folder has the name of the app (Electron apps). A
	// process with that name blocks the candidate.
	RunningApp bool `yaml:"running_app"`

	// Patterns are the Paths with the variables expanded. The loader fills them.
	Patterns []string `yaml:"-"`
}

// Project is a project detector. See DESIGN.md section 6.
type Project struct {
	ID       string     `yaml:"id"`
	App      string     `yaml:"app"`
	Marker   StringList `yaml:"marker"`
	Dirs     []string   `yaml:"dirs"`
	Deep     []string   `yaml:"deep"`
	Proof    string     `yaml:"proof"`
	Under    string     `yaml:"under"`
	Category string     `yaml:"category"`
	Group    string     `yaml:"group"`
	Note     string     `yaml:"note"`
	Source   string     `yaml:"source"`
	// Links has the same meaning as in a rule.
	Links bool `yaml:"links"`
}

// StringList reads a YAML text or a list of texts.
type StringList []string

// UnmarshalYAML accepts one scalar or a sequence.
func (s *StringList) UnmarshalYAML(n *yaml.Node) error {
	switch n.Kind {
	case yaml.ScalarNode:
		*s = StringList{n.Value}
		return nil
	case yaml.SequenceNode:
		var l []string
		if err := n.Decode(&l); err != nil {
			return err
		}
		*s = l
		return nil
	}
	return fmt.Errorf("line %d: expected a text or a list of texts", n.Line)
}

// Pack is a set of rules and detectors with a version.
type Pack struct {
	Version  string
	Rules    []Rule
	Projects []Project
}

type file struct {
	Version  string    `yaml:"version"`
	Rules    []Rule    `yaml:"rules"`
	Projects []Project `yaml:"projects"`
}

var idPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
var versionPattern = regexp.MustCompile(`^\d{4}\.\d{2}\.\d+$`)
var varPattern = regexp.MustCompile(`%([^%]+)%`)

// Loader loads packs. It needs the environment (for the variables) and the guard (for the Protected check).
type Loader struct {
	Env   env.Env
	Guard *protect.Guard
}

// LoadEmbedded loads the pack that is inside the program.
func (l Loader) LoadEmbedded() (*Pack, error) {
	checks, err := ReadChecks(embedded, "pack/checks.txt")
	if err != nil {
		return nil, err
	}
	return l.load(embedded, "pack", true, &strict{checks: checks})
}

// strict tells the loader to require the key source. checks has the ids that "test:" can name.
type strict struct{ checks map[string]bool }

// ReadChecks reads a list of check ids: one id on each line. A line that starts with # is a comment.
func ReadChecks(fsys fs.FS, name string) (map[string]bool, error) {
	data, err := fs.ReadFile(fsys, name)
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if !idPattern.MatchString(line) {
			return nil, fmt.Errorf("rules: %s: %q is not a check id", name, line)
		}
		out[line] = true
	}
	return out, nil
}

var sourcePattern = regexp.MustCompile(`^(https://[^\s/]+\S*|test:[a-z0-9][a-z0-9-]*)$`)

func (st *strict) checkSource(src string) error {
	if src == "" {
		return errors.New("source is missing")
	}
	if !sourcePattern.MatchString(src) {
		return fmt.Errorf("source %q must be an https URL or test:<check-id>", src)
	}
	if id, ok := strings.CutPrefix(src, "test:"); ok && !st.checks[id] {
		return fmt.Errorf("source %q: the check %q is not in checks.txt", src, id)
	}
	return nil
}

// LoadFS loads all .yaml files of a folder. When needVersion is true, each file must have the same version.
func (l Loader) LoadFS(fsys fs.FS, dir string, needVersion bool) (*Pack, error) {
	return l.load(fsys, dir, needVersion, nil)
}

func (l Loader) load(fsys fs.FS, dir string, needVersion bool, st *strict) (*Pack, error) {
	names, err := fs.Glob(fsys, dir+"/*.yaml")
	if err != nil {
		return nil, err
	}
	sort.Strings(names)
	if len(names) == 0 {
		return nil, fmt.Errorf("rules: no .yaml file in %s", dir)
	}
	p := &Pack{}
	for _, n := range names {
		data, err := fs.ReadFile(fsys, n)
		if err != nil {
			return nil, err
		}
		one, err := l.parse(data, needVersion, st)
		if err != nil {
			return nil, fmt.Errorf("rules: %s: %w", n, err)
		}
		if err := p.Merge(one); err != nil {
			return nil, fmt.Errorf("rules: %s: %w", n, err)
		}
	}
	if err := p.checkRefs(); err != nil {
		return nil, err
	}
	return p, nil
}

// Parse reads one YAML document and checks all its rules.
func (l Loader) Parse(data []byte, needVersion bool) (*Pack, error) {
	return l.parse(data, needVersion, nil)
}

func (l Loader) parse(data []byte, needVersion bool, st *strict) (*Pack, error) {
	var f file
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&f); err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	if needVersion || f.Version != "" {
		if !versionPattern.MatchString(f.Version) {
			return nil, fmt.Errorf("version %q is not in the form YYYY.MM.N", f.Version)
		}
	}
	p := &Pack{Version: f.Version, Rules: f.Rules, Projects: f.Projects}
	ids := map[string]bool{}
	for i := range p.Rules {
		r := &p.Rules[i]
		if err := l.checkRule(r); err != nil {
			return nil, fmt.Errorf("rule %q: %w", r.ID, err)
		}
		if st != nil {
			if err := st.checkSource(r.Source); err != nil {
				return nil, fmt.Errorf("rule %q: %w", r.ID, err)
			}
		} else if r.Packages {
			return nil, fmt.Errorf("rule %q: only the embedded pack can set packages", r.ID)
		}
		if ids[r.ID] {
			return nil, fmt.Errorf("duplicate id %q", r.ID)
		}
		ids[r.ID] = true
	}
	for i := range p.Projects {
		d := &p.Projects[i]
		if err := l.checkProject(d); err != nil {
			return nil, fmt.Errorf("project %q: %w", d.ID, err)
		}
		if st != nil {
			if err := st.checkSource(d.Source); err != nil {
				return nil, fmt.Errorf("project %q: %w", d.ID, err)
			}
		}
		if ids[d.ID] {
			return nil, fmt.Errorf("duplicate id %q", d.ID)
		}
		ids[d.ID] = true
	}
	return p, nil
}

// Merge adds the rules of o to p. It refuses a duplicate id and a different version.
func (p *Pack) Merge(o *Pack) error {
	if o.Version != "" {
		if p.Version != "" && p.Version != o.Version {
			return fmt.Errorf("version %s differs from version %s", o.Version, p.Version)
		}
		p.Version = o.Version
	}
	seen := map[string]bool{}
	for _, r := range p.Rules {
		seen[r.ID] = true
	}
	for _, d := range p.Projects {
		seen[d.ID] = true
	}
	for _, r := range o.Rules {
		if seen[r.ID] {
			return fmt.Errorf("duplicate id %q", r.ID)
		}
		seen[r.ID] = true
	}
	for _, d := range o.Projects {
		if seen[d.ID] {
			return fmt.Errorf("duplicate id %q", d.ID)
		}
		seen[d.ID] = true
	}
	p.Rules = append(p.Rules, o.Rules...)
	p.Projects = append(p.Projects, o.Projects...)
	return p.checkRefs()
}

// checkRefs checks that each "under" names a project of the pack, and that the pack has at most 64 projects.
func (p *Pack) checkRefs() error {
	if len(p.Projects) > 64 {
		return errors.New("a pack can have at most 64 project detectors")
	}
	ids := map[string]bool{}
	for _, d := range p.Projects {
		ids[d.ID] = true
	}
	for _, d := range p.Projects {
		if d.Under != "" && !ids[d.Under] {
			return fmt.Errorf("project %q: under %q is not a project of the pack", d.ID, d.Under)
		}
	}
	return nil
}

// LoadUser loads the user files rules.d\*.yaml of the data folder and adds them to p. A bad file is not
// loaded. The returned errors name the files. A user rule can never make a Protected path a candidate,
// because the same checks run on it.
func (l Loader) LoadUser(p *Pack) []error {
	dir := l.Env.Folder(env.DataDir)
	if dir == "" {
		return nil
	}
	dir = dir + `\rules.d`
	if _, err := os.Stat(dir); err != nil {
		return nil
	}
	names, _ := fs.Glob(os.DirFS(dir), "*.yaml")
	sort.Strings(names)
	var errs []error
	for _, n := range names {
		data, err := os.ReadFile(dir + `\` + n)
		if err != nil {
			errs = append(errs, fmt.Errorf("rules: %s: %w", n, err))
			continue
		}
		one, err := l.Parse(data, false)
		if err == nil {
			one.Version = ""
			err = p.Merge(one)
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("rules: %s: %w", n, err))
		}
	}
	return errs
}

func (l Loader) checkRule(r *Rule) error {
	if !idPattern.MatchString(r.ID) {
		return errors.New("the id must have lower case letters, digits and dashes")
	}
	if r.App == "" {
		return errors.New("app is missing")
	}
	if !oneOf(r.Category, Categories) {
		return fmt.Errorf("unknown category %q", r.Category)
	}
	if r.Group != "safe" && r.Group != "review" {
		return fmt.Errorf("the group must be safe or review, not %q", r.Group)
	}
	if r.Group == "safe" && !r.Regenerable {
		return errors.New("a safe rule must have regenerable: true")
	}
	if r.MinAgeDays < 0 {
		return errors.New("min_age_days is negative")
	}
	if len(r.Paths) == 0 {
		return errors.New("a rule needs at least one path")
	}
	for _, n := range r.Proof {
		if !env.ValidName(n) || strings.Contains(n, "**") {
			return fmt.Errorf("proof %q is not a plain name or a name with wildcards", n)
		}
	}
	r.Patterns = r.Patterns[:0]
	for _, raw := range r.Paths {
		pat, err := l.expand(raw)
		if err != nil {
			return fmt.Errorf("path %q: %w", raw, err)
		}
		if err := l.checkPattern(pat, r.Group == "safe"); err != nil {
			return fmt.Errorf("path %q: %w", raw, err)
		}
		r.Patterns = append(r.Patterns, pat)
	}
	return nil
}

// expand replaces %VARIABLES% in a path.
func (l Loader) expand(raw string) (string, error) {
	var bad string
	out := varPattern.ReplaceAllStringFunc(raw, func(m string) string {
		v := l.Env.Getenv(m[1 : len(m)-1])
		if v == "" {
			bad = m
		}
		return v
	})
	if bad != "" {
		return "", fmt.Errorf("the variable %s has no value", bad)
	}
	if strings.Contains(out, "%") {
		return "", errors.New("a % sign is left after the variables are expanded")
	}
	return out, nil
}

// checkPattern checks an expanded path pattern.
func (l Loader) checkPattern(pat string, safe bool) error {
	if !env.IsAbs(pat) {
		return errors.New("the path is not absolute")
	}
	if strings.Contains(pat, "**") {
		return errors.New("** is not allowed")
	}
	segs := env.Segments(pat)
	if len(segs) == 0 {
		return errors.New("the path is a drive root")
	}
	for _, s := range segs {
		if s == ".." || s == "." {
			return errors.New("the path has . or ..")
		}
	}
	// Check the pattern with a plain name in the place of each wildcard segment.
	probe := filepath.VolumeName(env.Short(pat))
	for _, s := range segs {
		if env.HasWild(s) {
			s = "x"
		}
		probe += `\` + s
	}
	if r := l.Guard.Check(probe, protect.FromRule, protect.Content{}); r.Protected {
		return fmt.Errorf("the path is Protected (%s)", r.Why)
	}
	if safe && l.Guard.ReviewOnly(probe) {
		return errors.New("the path can be offered only as review, so the group cannot be safe")
	}
	return nil
}

func (l Loader) checkProject(d *Project) error {
	if !idPattern.MatchString(d.ID) {
		return errors.New("the id must have lower case letters, digits and dashes")
	}
	if len(d.Marker) == 0 {
		return errors.New("marker is missing")
	}
	if len(d.Dirs) == 0 && len(d.Deep) == 0 {
		return errors.New("a detector needs dirs or deep")
	}
	if d.App == "" {
		d.App = d.ID
	}
	if d.Group == "" {
		d.Group = "safe"
	}
	if d.Group != "safe" && d.Group != "review" {
		return fmt.Errorf("the group must be safe or review, not %q", d.Group)
	}
	if !oneOf(d.Category, Categories) {
		return fmt.Errorf("unknown category %q", d.Category)
	}
	names := append(append(append([]string{}, d.Marker...), d.Dirs...), d.Deep...)
	if d.Proof != "" {
		names = append(names, d.Proof)
	}
	for _, n := range names {
		if !env.ValidName(n) || strings.Contains(n, "**") {
			return fmt.Errorf("%q is not a plain name or a name with wildcards", n)
		}
	}
	for _, n := range append(append([]string{}, d.Dirs...), d.Deep...) {
		probe := l.Env.Folder(env.Home) + `\x\` + strings.ReplaceAll(strings.ReplaceAll(n, "*", "x"), "?", "x")
		if r := l.Guard.Check(probe, protect.FromProject, protect.Content{}); r.Protected {
			return fmt.Errorf("the folder name %q is Protected (%s)", n, r.Why)
		}
	}
	return nil
}

func oneOf(s string, list []string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
