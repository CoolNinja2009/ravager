// Package fixture builds a fake profile of the host system (Windows, macOS or Linux) in a temporary folder,
// with seeded caches, projects, a link to a precious folder, hard links, a long path, names in other scripts and
// a Protected set. It also writes expected.json, which says what a scan must find. It refuses to write outside
// the temporary folders.
//
// The profile comes from the fake environment of the host (env.NewFake). A seeded rule item gets its path from
// the embedded rule pack, so the fixture follows the pack. Each system has its own seeds for the rules of that
// system (seeds.go).
package fixture

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"ravager/internal/env"
	"ravager/internal/protect"
	"ravager/internal/rules"
	"ravager/tools/mkfixture/fixtime"
)

// Candidate is a folder that a scan of the fixture must find.
type Candidate struct {
	Path       string `json:"path"` // relative to the fixture root, with slashes
	Group      string `json:"group"`
	Category   string `json:"category"`
	Rule       string `json:"rule"`
	Size       int64  `json:"size"`        // the sum of the file sizes, a hard link counts each time (phase 1)
	SizeUnique int64  `json:"size_unique"` // the sum when a hard link counts one time
	// Alloc is the allocated size on the disk when a file ID counts one time. A scan (phase 2) gives it as
	// size. The fixture has no hard link to a file outside a candidate, so no candidate has shared bytes.
	Alloc   int64    `json:"alloc"`
	Reasons []string `json:"reasons,omitempty"`
}

// Expected is the content of expected.json.
type Expected struct {
	Git bool `json:"git"` // the fixture has a git working tree
	// StaleMinSize is the value of --stale-min-size that the scan of the fixture needs (the stale download of
	// the fixture is small, so the fixture stays small).
	StaleMinSize  int64       `json:"stale_min_size"`
	Candidates    []Candidate `json:"candidates"`
	NotCandidates []string    `json:"not_candidates"` // paths that a scan must not report
}

// The names of the seeds that exist on each system. A test finds the path of a seed with Fixture.Rel and
// Fixture.Abs, so it needs no path of one system.
const (
	// GoBuild is a safe build cache. It holds the link LinkName that points to the precious folder.
	GoBuild = "go-build"
	// Npm is a safe package cache with a file whose path has more than 260 characters (Fixture.LongPath).
	Npm = "npm"
	// Pip is a safe package cache with names in other scripts (3 files).
	Pip = "pip"
	// Uv is a safe package cache with two names for one file (a hard link).
	Uv = "uv"
	// Nuget is a safe package cache.
	Nuget = "nuget"
	// OldSafe is a safe rule folder with two files (4096 and 1000 bytes) that nobody wrote for 200 days.
	OldSafe = "old-safe"
	// ReviewRule is a review rule folder with one file (3000 bytes) that nobody wrote for 300 days.
	ReviewRule = "review-rule"
	// Orphan is the folder of an app that is not installed (orphan detector).
	Orphan = "orphan"
	// LiveData is the data folder of an app that is installed. It is not a candidate.
	LiveData = "live-data"
	// StaleFile is a stale file in Downloads (stale detector).
	StaleFile = "stale-file"
	// Installer is the old installer of the installed app in Downloads (old-installer detector).
	Installer = "installer"
	// DownloadsNote is a new file in Downloads. It is not a candidate.
	DownloadsNote = "downloads-note"
	// DocsProject is the node_modules folder of a project in the Documents folder.
	DocsProject = "docs-project"
)

// LinkName is the name of the link inside the folder GoBuild. On Windows it is a junction. On macOS and Linux it
// is a symbolic link.
const LinkName = "jlink"

// Fixture is a built fixture.
type Fixture struct {
	Root     string
	Env      *env.Fake
	Expected Expected
	// JunctionErr is not nil when the link (a junction on Windows, a symbolic link on macOS and Linux) could
	// not be made.
	JunctionErr  error
	Precious     string // the folder that the link points to
	PreciousFile string
	PreciousSize int64
	LongPath     string // the file with the path of more than 260 characters
	// HomeRel is the home folder, relative to the root, with slashes (for example Users/u).
	HomeRel string
	// Names has the seeds that exist on each system (the constants above): the path relative to the fixture
	// root, with slashes. A name that the host does not have is not in the map.
	Names map[string]string
	// Times has the creation times and the access times that the fixture made. On macOS and Linux a test gives
	// them to the reader of the engine (fixtime.Hook). It is the list fixtime.Default.
	Times *fixtime.Times
}

// OS is the system of the fixture.
func (f *Fixture) OS() env.OS { return f.Env.OS() }

// H gives a path below the home folder, relative to the root, with slashes.
func (f *Fixture) H(rel string) string { return f.HomeRel + "/" + rel }

// Rel gives the path of a named seed (a constant of this package), relative to the root, with slashes. It
// panics when the host does not have the seed: a test must check Has first.
func (f *Fixture) Rel(name string) string {
	p, ok := f.Names[name]
	if !ok {
		panic("fixture: no seed " + name)
	}
	return p
}

// Has tells if the fixture has a named seed.
func (f *Fixture) Has(name string) bool { _, ok := f.Names[name]; return ok }

// Abs gives the full path of a path that is relative to the root (with slashes).
func (f *Fixture) Abs(rel string) string { return filepath.Join(f.Root, filepath.FromSlash(rel)) }

type fileRec struct {
	path string
	size int64
	dup  bool
}

type builder struct {
	f     *Fixture
	os    env.OS
	now   time.Time
	pack  *rules.Pack
	files []fileRec
	err   []error // errors of the measure of the allocated sizes
	perr  error   // the first error of the rule pack
}

// ModuleTmp finds the folder tmp of the repository, from the current folder. It returns an empty string when
// there is no go.mod above.
func ModuleTmp() string {
	d, err := os.Getwd()
	if err != nil {
		return ""
	}
	for {
		if _, err := os.Stat(filepath.Join(d, "go.mod")); err == nil {
			return filepath.Join(d, "tmp")
		}
		up := filepath.Dir(d)
		if up == d {
			return ""
		}
		d = up
	}
}

// Resolve gives the path with each link of its existing part resolved. On Windows it also gives the long form of
// a short name (RUNNER~1), because the exact reader refuses a path that is not the final path.
// The exact reader of macOS and Linux refuses a link in the path of a folder, and /var is a link on macOS
// (the system temporary folder is below it), so the fixture and the fake environment use the resolved path.
func Resolve(p string) string {
	var tail []string
	cur := filepath.Clean(p)
	for {
		if r, err := filepath.EvalSymlinks(cur); err == nil {
			for i := len(tail) - 1; i >= 0; i-- {
				r = filepath.Join(r, tail[i])
			}
			return r
		}
		up := filepath.Dir(cur)
		if up == cur {
			return p
		}
		tail = append(tail, filepath.Base(cur))
		cur = up
	}
}

// CheckRoot refuses a folder that is not new and empty, and a folder that is not in the system temporary
// folder or in the folder tmp of the repository.
func CheckRoot(root string) error {
	abs, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	abs = Resolve(abs)
	ok := env.Strictly(abs, Resolve(os.TempDir()))
	if tmp := ModuleTmp(); tmp != "" && env.Strictly(abs, Resolve(tmp)) {
		ok = true
	}
	if !ok {
		return fmt.Errorf("fixture: %s is not inside the system temporary folder or the folder tmp of the repository", abs)
	}
	entries, err := os.ReadDir(abs)
	switch {
	case err == nil && len(entries) > 0:
		return fmt.Errorf("fixture: %s is not empty", abs)
	case err != nil && !errors.Is(err, os.ErrNotExist):
		return err
	}
	return nil
}

func newBuilder(root string) (*builder, error) {
	if err := CheckRoot(root); err != nil {
		return nil, err
	}
	abs, _ := filepath.Abs(root)
	abs = Resolve(abs)
	if err := os.MkdirAll(abs, 0o755); err != nil {
		return nil, err
	}
	e := env.NewFake(abs)
	f := &Fixture{Root: abs, Env: e, Names: map[string]string{}, Times: fixtime.Default}
	b := &builder{f: f, os: e.OS(), now: e.Now()}
	f.HomeRel = b.rel(e.Folder(env.Home))
	l := rules.Loader{Env: e, Guard: protect.New(e)}
	pack, err := l.LoadEmbedded()
	if err != nil {
		return nil, fmt.Errorf("fixture: the rule pack: %w", err)
	}
	b.pack = pack
	return b, nil
}

func (b *builder) abs(rel string) string { return filepath.Join(b.f.Root, filepath.FromSlash(rel)) }
func (b *builder) home(rel string) string {
	return filepath.Join(b.f.Env.Folder(env.Home), filepath.FromSlash(rel))
}

// known gives a known folder. A folder that the system does not have is an error of the fixture.
func (b *builder) known(k env.Known) string {
	p := b.f.Env.Folder(k)
	if p == "" {
		b.fail(fmt.Errorf("fixture: the system %s has no folder %s", b.os, k))
		return b.abs("missing-folder/" + string(k))
	}
	return p
}

// fail keeps the first error of the pack or of the layout. A later step of Build stops on it.
func (b *builder) fail(err error) {
	if b.perr == nil {
		b.perr = err
	}
}

// pat gives the path pattern number i of the rule id for the host, with the variables expanded. The pattern of a
// rule that the host has not is an error of the fixture, and the result is a path inside the root, so no step
// writes in a wrong place.
func (b *builder) pat(id string, i int) string {
	for k := range b.pack.Rules {
		r := &b.pack.Rules[k]
		if r.ID != id {
			continue
		}
		if i < len(r.Patterns) {
			return r.Patterns[i]
		}
		break
	}
	b.fail(fmt.Errorf("fixture: the rule %s has no path number %d on %s", id, i, b.os))
	return b.abs("missing-rule/" + id)
}

// wild gives a pattern of a rule with each * changed to a name.
func (b *builder) wild(id string, i int, name string) string {
	return strings.ReplaceAll(b.pat(id, i), "*", name)
}

func (b *builder) rel(p string) string {
	r, err := filepath.Rel(b.f.Root, p)
	if err != nil {
		return p
	}
	return filepath.ToSlash(r)
}

// name keeps the path of a named seed.
func (b *builder) name(key, path string) { b.f.Names[key] = b.rel(path) }

const day = 24 * time.Hour

// write writes a file with a size and a write time of "age" ago. It does not record the file for a size sum.
func (b *builder) write(path string, size int, age time.Duration) error {
	lp := env.Long(path)
	if err := os.MkdirAll(filepath.Dir(lp), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(lp, make([]byte, size), 0o644); err != nil {
		return err
	}
	t := b.now.Add(-age)
	if err := os.Chtimes(lp, t, t); err != nil {
		return err
	}
	return b.f.Times.SetCreated(lp, t)
}

// put writes a file and records it, so a candidate above it counts its size.
func (b *builder) put(path string, size int, age time.Duration) error {
	if err := b.write(path, size, age); err != nil {
		return err
	}
	b.files = append(b.files, fileRec{path: path, size: int64(size)})
	return nil
}

// putAll writes many files and stops at the first error.
func (b *builder) putAll(age time.Duration, files map[string]int) error {
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		if err := b.put(n, files[n], age); err != nil {
			return err
		}
	}
	return nil
}

func (b *builder) mkdir(path string) error { return os.MkdirAll(env.Long(path), 0o755) }

// expect adds a candidate with the sizes of the files that were written below it.
func (b *builder) expect(path, group, category, rule string, reasons ...string) {
	var c Candidate
	c.Path, c.Group, c.Category, c.Rule, c.Reasons = b.rel(path), group, category, rule, reasons
	ids := map[uint64]bool{}
	for _, fr := range b.files {
		if env.Within(fr.path, path) {
			c.Size += fr.size
			if !fr.dup {
				c.SizeUnique += fr.size
			}
			alloc, id, err := allocOf(fr.path)
			switch {
			case err != nil:
				b.err = append(b.err, err)
			case id != 0 && ids[id]:
			default:
				ids[id] = true
				c.Alloc += alloc
			}
		}
	}
	b.f.Expected.Candidates = append(b.f.Expected.Candidates, c)
}

func (b *builder) not(path string) {
	b.f.Expected.NotCandidates = append(b.f.Expected.NotCandidates, b.rel(path))
}

func (b *builder) finish() (*Fixture, error) {
	if b.perr != nil {
		return nil, b.perr
	}
	if len(b.err) > 0 {
		return nil, fmt.Errorf("fixture: cannot read an allocated size: %w", b.err[0])
	}
	sort.Slice(b.f.Expected.Candidates, func(i, k int) bool {
		return b.f.Expected.Candidates[i].Path < b.f.Expected.Candidates[k].Path
	})
	data, err := json.MarshalIndent(b.f.Expected, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(b.f.Root, "expected.json"), data, 0o644); err != nil {
		return nil, err
	}
	return b.f, nil
}

// base makes the folders that every profile of the system has.
func (b *builder) base() error {
	e := b.f.Env
	var kinds []env.Known
	switch b.os {
	case env.Windows:
		kinds = []env.Known{env.Desktop, env.Documents, env.Pictures, env.Music, env.Videos, env.AppData, env.LocalAppData,
			env.Downloads, env.LocalLow, env.ProgramData, env.ProgramFiles, env.ProgramFilesX86, env.SystemRoot}
	default:
		kinds = []env.Known{env.Home, env.Desktop, env.Documents, env.Pictures, env.Music, env.Videos, env.Downloads,
			env.Cache, env.Config, env.Data, env.Temp}
		if b.os == env.Linux {
			kinds = append(kinds, env.State)
		}
	}
	for _, k := range kinds {
		if err := b.mkdir(b.known(k)); err != nil {
			return err
		}
	}
	if b.perr != nil {
		return b.perr
	}
	if b.os == env.Windows {
		return b.put(filepath.Join(e.Folder(env.SystemRoot), "Temp", "x.tmp"), 10, 0)
	}
	return nil
}

// Build makes the main fixture in root. The folder must not exist or must be empty.
func Build(root string) (*Fixture, error) {
	b, err := newBuilder(root)
	if err != nil {
		return nil, err
	}
	for _, step := range []func() error{b.base, b.seedRules, b.seedProjects, b.seedUserWork, b.seedJunction, b.seedGit, b.seedBuiltins} {
		if err := step(); err != nil {
			return nil, err
		}
		if b.perr != nil {
			return nil, b.perr
		}
	}
	return b.finish()
}

// BuildProtected makes a fixture that has only Protected content. A scan of it must find 0 candidates. It has
// a file in each folder of the sets private, system and user_work of the layout, and a file for each secret
// name of the profile.
func BuildProtected(root string) (*Fixture, error) {
	b, err := newBuilder(root)
	if err != nil {
		return nil, err
	}
	if err := b.base(); err != nil {
		return nil, err
	}
	files := b.protectedFiles()
	if b.perr != nil {
		return nil, b.perr
	}
	if err := b.putAll(400*day, files); err != nil {
		return nil, err
	}
	for p := range files {
		b.not(p)
	}
	return b.finish()
}

// protectedFiles gives the files of the Protected fixture, with a size.
func (b *builder) protectedFiles() map[string]int {
	e := b.f.Env
	h := e.Folder(env.Home)
	files := map[string]int{}
	add := func(p ...string) { files[filepath.Join(p...)] = 10 }
	// The work of the user: a cache, a build folder and a project inside it are never offered.
	docs := b.known(env.Documents)
	add(docs, "a.txt")
	add(docs, "Cache", "x")
	add(docs, "build", "y")
	add(docs, "node_modules", "z")
	add(docs, "repo", ".git", "HEAD")
	add(docs, "vm", "disk.vhdx")
	add(b.known(env.Desktop), "todo.txt")
	add(b.known(env.Pictures), "p.jpg")
	add(b.known(env.Music), "m.mp3")
	add(b.known(env.Videos), "v.mp4")
	// The secret names.
	add(h, ".ssh", "id_rsa")
	add(h, ".gnupg", "k")
	add(h, ".aws", "credentials")
	add(h, ".azure", "c")
	add(h, ".kube", "config")
	add(h, ".claude", "settings.json")
	add(h, ".claude", "projects", "p", "memory", "m.md")
	add(h, "CLAUDE.md")
	if b.os == env.Windows {
		add(h, "Saved Games", "g", "save.dat")
		ap := b.known(env.AppData)
		add(ap, "App", "Login Data")
		add(ap, "App", "Cookies")
		add(ap, "App", "Local Storage", "x")
		add(ap, "App", "IndexedDB", "y")
		add(b.known(env.LocalAppData), "Ravager", "feedback.jsonl")
		return files
	}
	data := b.known(env.Data)
	add(data, "App", "Login Data")
	add(data, "App", "Cookies")
	add(data, "App", "Local Storage", "x")
	add(data, "App", "IndexedDB", "y")
	add(b.known(env.DataDir), "feedback.jsonl")
	// Each folder of the sets user_work, private and system holds a cache, a project folder and a file. The
	// folders of the set system are below the fixture root, so a scan of the root meets them.
	for _, set := range []env.Set{env.SetUserWork, env.SetPrivate, env.SetSystem} {
		for _, p := range e.Folders(set) {
			if p == "" || !env.Strictly(p, b.f.Root) {
				continue
			}
			add(p, "a.bin")
			add(p, "Cache", "x")
			add(p, "node_modules", "z")
		}
	}
	return files
}

// seedBuiltins makes the items of the built-in detectors: an orphan folder, the folder of an app that is
// installed, a stale download and an old installer of the installed app.
func (b *builder) seedBuiltins() error {
	dl := b.known(env.Downloads)
	b.f.Expected.StaleMinSize = 16 << 10
	var data, live, inst string // the data folder of the orphans, the app that is installed, the installer name
	switch b.os {
	case env.Windows:
		data, live, inst = b.known(env.AppData), "LiveApp", "LiveApp-Setup-2.3.1.exe"
	case env.Darwin:
		data, live, inst = b.known(env.Data), "LiveApp", "LiveApp-2.3.1-macOS-universal.dmg"
	default:
		data, live, inst = b.known(env.Data), "liveapp", "liveapp_2.3.1_amd64.deb"
	}
	orphan := filepath.Join(data, "OldTool")
	liveData := filepath.Join(data, live)
	stale := filepath.Join(dl, "old-video.mkv")
	if err := b.putAll(300*day, map[string]int{
		filepath.Join(orphan, "data.bin"):       3000,
		filepath.Join(liveData, "settings.ini"): 300,
		stale:                                   20000,
	}); err != nil {
		return err
	}
	b.expect(orphan, "review", "orphan", "orphan", "detector", "orphan", "no_app", "idle_days:300")
	b.not(liveData)
	b.expect(stale, "review", "stale", "stale", "detector", "stale")
	b.name(Orphan, orphan)
	b.name(LiveData, liveData)
	b.name(StaleFile, stale)
	// The installed app. Its folder is in a place that is Protected, so no candidate holds its files.
	if err := b.installApp(live); err != nil {
		return err
	}
	installer := filepath.Join(dl, inst)
	if err := b.putAll(60*day, map[string]int{installer: 1<<20 + 10}); err != nil {
		return err
	}
	b.expect(installer, "review", "leftover", "old-installer", "installer", "app_installed")
	b.name(Installer, installer)
	note := filepath.Join(dl, "notes.txt")
	if err := b.putAll(0, map[string]int{note: 100}); err != nil {
		return err
	}
	b.not(note)
	b.name(DownloadsNote, note)
	return nil
}

// installApp makes the folder of an installed app in a folder of the set apps: a folder in Program Files on
// Windows, a bundle in /Applications on macOS, a folder in /opt on Linux. No candidate holds its file.
func (b *builder) installApp(name string) error {
	var dir, file string
	switch b.os {
	case env.Windows:
		dir, file = filepath.Join(b.known(env.ProgramFiles), name), "LiveApp.exe"
	case env.Darwin:
		dir, file = filepath.Join(b.appsFolder("Applications"), name+".app"), "Contents/MacOS/"+name
	default:
		dir, file = filepath.Join(b.appsFolder("opt"), name), "bin/"+name
	}
	return b.write(filepath.Join(dir, filepath.FromSlash(file)), 100, 300*day)
}

// appsFolder gives the folder of the set apps with a base name.
func (b *builder) appsFolder(base string) string {
	for _, p := range b.f.Env.Folders(env.SetApps) {
		if filepath.Base(p) == base {
			return p
		}
	}
	b.fail(fmt.Errorf("fixture: the set apps of %s has no folder %s", b.os, base))
	return b.abs("missing-folder/" + base)
}
