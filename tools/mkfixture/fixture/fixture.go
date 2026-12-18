// Package fixture builds a fake Windows profile in a temporary folder, with seeded caches, projects, a
// junction, hard links, a long path, names in other scripts and a Protected set. It also writes
// expected.json, which says what a scan must find. It refuses to write outside the temporary folders.
package fixture

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"ravager/internal/env"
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

// Fixture is a built fixture.
type Fixture struct {
	Root         string
	Env          *env.Fake
	Expected     Expected
	JunctionErr  error  // not nil when the junction could not be made
	Precious     string // the folder that the junction points to
	PreciousFile string
	PreciousSize int64
	LongPath     string // the file with the path of more than 260 characters
}

type fileRec struct {
	path string
	size int64
	dup  bool
}

type builder struct {
	f     *Fixture
	now   time.Time
	files []fileRec
	err   []error // errors of the measure of the allocated sizes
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

// CheckRoot refuses a folder that is not new and empty, and a folder that is not in the system temporary
// folder or in the folder tmp of the repository.
func CheckRoot(root string) error {
	abs, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	ok := env.Strictly(abs, os.TempDir())
	if tmp := ModuleTmp(); tmp != "" && env.Strictly(abs, tmp) {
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
	if err := os.MkdirAll(abs, 0o755); err != nil {
		return nil, err
	}
	e := env.NewFake(abs)
	f := &Fixture{Root: abs, Env: e}
	return &builder{f: f, now: e.Now()}, nil
}

func (b *builder) abs(rel string) string { return filepath.Join(b.f.Root, filepath.FromSlash(rel)) }
func (b *builder) home(rel string) string {
	return filepath.Join(b.f.Env.Folder(env.Home), filepath.FromSlash(rel))
}
func (b *builder) local(rel string) string {
	return filepath.Join(b.f.Env.Folder(env.LocalAppData), filepath.FromSlash(rel))
}
func (b *builder) roam(rel string) string {
	return filepath.Join(b.f.Env.Folder(env.AppData), filepath.FromSlash(rel))
}

func (b *builder) rel(p string) string {
	r, err := filepath.Rel(b.f.Root, p)
	if err != nil {
		return p
	}
	return filepath.ToSlash(r)
}

const day = 24 * time.Hour

// put writes a file with a size and a write time of "age" ago.
func (b *builder) put(path string, size int, age time.Duration) error {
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
	if err := SetCreated(lp, t); err != nil {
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

// base makes the system folders that every profile has.
func (b *builder) base() error {
	e := b.f.Env
	for _, k := range []env.Known{env.Desktop, env.Documents, env.Pictures, env.Music, env.Videos, env.AppData, env.LocalAppData,
		env.Downloads, env.LocalLow,
		env.ProgramData, env.ProgramFiles, env.ProgramFilesX86, env.SystemRoot} {
		if err := b.mkdir(e.Folder(k)); err != nil {
			return err
		}
	}
	return b.put(filepath.Join(e.Folder(env.SystemRoot), "Temp", "x.tmp"), 10, 0)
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
	}
	return b.finish()
}

// BuildProtected makes a fixture that has only Protected content. A scan of it must find 0 candidates.
func BuildProtected(root string) (*Fixture, error) {
	b, err := newBuilder(root)
	if err != nil {
		return nil, err
	}
	if err := b.base(); err != nil {
		return nil, err
	}
	h := b.f.Env.Folder(env.Home)
	files := map[string]int{
		filepath.Join(h, "Documents", "a.txt"):                                       10,
		filepath.Join(h, "Documents", "Cache", "x"):                                  10,
		filepath.Join(h, "Documents", "build", "y"):                                  10,
		filepath.Join(h, "Documents", "node_modules", "z"):                           10,
		filepath.Join(h, "Documents", "repo", ".git", "HEAD"):                        10,
		filepath.Join(h, "Documents", "vm", "disk.vhdx"):                             10,
		filepath.Join(h, "Desktop", "todo.txt"):                                      10,
		filepath.Join(h, "Pictures", "p.jpg"):                                        10,
		filepath.Join(h, "Music", "m.mp3"):                                           10,
		filepath.Join(h, "Videos", "v.mp4"):                                          10,
		filepath.Join(h, ".ssh", "id_rsa"):                                           10,
		filepath.Join(h, ".gnupg", "k"):                                              10,
		filepath.Join(h, ".aws", "credentials"):                                      10,
		filepath.Join(h, ".azure", "c"):                                              10,
		filepath.Join(h, ".kube", "config"):                                          10,
		filepath.Join(h, ".claude", "settings.json"):                                 10,
		filepath.Join(h, ".claude", "projects", "p", "memory", "m.md"):               10,
		filepath.Join(h, "CLAUDE.md"):                                                10,
		filepath.Join(h, "Saved Games", "g", "save.dat"):                             10,
		filepath.Join(b.f.Env.Folder(env.AppData), "App", "Login Data"):              10,
		filepath.Join(b.f.Env.Folder(env.AppData), "App", "Cookies"):                 10,
		filepath.Join(b.f.Env.Folder(env.AppData), "App", "Local Storage", "x"):      10,
		filepath.Join(b.f.Env.Folder(env.AppData), "App", "IndexedDB", "y"):          10,
		filepath.Join(b.f.Env.Folder(env.LocalAppData), "Ravager", "feedback.jsonl"): 10,
	}
	if err := b.putAll(400*day, files); err != nil {
		return nil, err
	}
	for p := range files {
		b.not(p)
	}
	return b.finish()
}

func (b *builder) seedRules() error {
	la, ap := b.f.Env.Folder(env.LocalAppData), b.f.Env.Folder(env.AppData)
	old := 200 * day
	if err := b.putAll(old, map[string]int{
		filepath.Join(la, "D3DSCache", "a.bin"): 4096,
		filepath.Join(la, "D3DSCache", "b.bin"): 1000,
	}); err != nil {
		return err
	}
	b.expect(filepath.Join(la, "D3DSCache"), "safe", "shader", "d3d-shader-cache", "rule", "regenerable")
	for _, n := range []string{"DXCache", "GLCache"} {
		if err := b.putAll(30*day, map[string]int{filepath.Join(la, "NVIDIA", n, "s.bin"): 2000 + len(n)}); err != nil {
			return err
		}
		b.expect(filepath.Join(la, "NVIDIA", n), "safe", "shader", "nvidia-shader-cache")
	}
	for _, n := range []string{"DxCache", "VkCache"} { // DxcCache and GLCache are not there
		if err := b.putAll(30*day, map[string]int{filepath.Join(la, "AMD", n, "s.bin"): 1500 + len(n)}); err != nil {
			return err
		}
		b.expect(filepath.Join(la, "AMD", n), "safe", "shader", "amd-shader-cache")
	}
	b.not(filepath.Join(la, "AMD", "DxcCache"))
	// npm cache, with a path of more than 260 characters
	npm := filepath.Join(la, "npm-cache", "_cacache")
	long := npm
	for i := 0; i < 5; i++ {
		long = filepath.Join(long, strings.Repeat(string(rune('a'+i)), 50))
	}
	b.f.LongPath = filepath.Join(long, "deep.bin")
	if err := b.putAll(10*day, map[string]int{
		filepath.Join(npm, "index-v5", "ab", "cd.json"): 500,
		filepath.Join(npm, "content-v2", "x"):           2000,
		b.f.LongPath:                                    100,
	}); err != nil {
		return err
	}
	if len(b.f.LongPath) <= 260 {
		return fmt.Errorf("fixture: the long path has %d characters", len(b.f.LongPath))
	}
	b.expect(npm, "safe", "pkgcache", "npm-cache")
	// names in other scripts: Japanese, Arabic and an emoji
	pip := filepath.Join(la, "pip", "Cache")
	if err := b.putAll(60*day, map[string]int{
		filepath.Join(pip, "http", "a"):                                    300,
		filepath.Join(pip, "\u65e5\u672c\u8a9e", "\u0645\u0644\u0641.bin"): 200,
		filepath.Join(pip, "\U0001F642.dat"):                               100,
	}); err != nil {
		return err
	}
	b.expect(pip, "safe", "pkgcache", "pip-cache")
	// hard links: two names for one file
	uv := filepath.Join(la, "uv", "cache")
	if err := b.put(filepath.Join(uv, "a.bin"), 1000, 5*day); err != nil {
		return err
	}
	if err := os.Link(env.Long(filepath.Join(uv, "a.bin")), env.Long(filepath.Join(uv, "b.bin"))); err != nil {
		return err
	}
	b.files = append(b.files, fileRec{path: filepath.Join(uv, "b.bin"), size: 1000, dup: true})
	b.expect(uv, "safe", "pkgcache", "uv-cache")
	if err := b.putAll(90*day, map[string]int{filepath.Join(la, "NuGet", "v3-cache", "x.dat"): 800}); err != nil {
		return err
	}
	b.expect(filepath.Join(la, "NuGet", "v3-cache"), "safe", "pkgcache", "nuget-v3-cache")
	if err := b.putAll(2*day, map[string]int{filepath.Join(la, "go-build", "ab", "x-a"): 700}); err != nil {
		return err
	}
	b.expect(filepath.Join(la, "go-build"), "safe", "pkgcache", "go-build-cache")
	if err := b.putAll(300*day, map[string]int{filepath.Join(la, "CrashDumps", "app.dmp"): 3000}); err != nil {
		return err
	}
	b.expect(filepath.Join(la, "CrashDumps"), "review", "leftover", "crash-dumps")
	// Electron style caches in Roaming: a review group
	app := filepath.Join(ap, "SlackLike")
	for _, c := range []struct{ dir, proof, rule string }{
		{"Cache", `Cache_Data\x`, "electron-cache"}, {"Code Cache", `js\x`, "electron-code-cache"}, {"GPUCache", "data_1", "electron-gpu-cache"},
	} {
		if err := b.putAll(20*day, map[string]int{filepath.Join(app, c.dir, c.proof): 1200 + len(c.dir)}); err != nil {
			return err
		}
		b.expect(filepath.Join(app, c.dir), "review", "appcache", c.rule)
	}
	if err := b.putAll(20*day, map[string]int{
		filepath.Join(app, "Cookies"):                       100,
		filepath.Join(app, "Local Storage", "leveldb", "x"): 100,
		filepath.Join(app, "IndexedDB", "y"):                100,
	}); err != nil {
		return err
	}
	// A folder called Cache that has no Chromium proof is not a candidate.
	if err := b.putAll(20*day, map[string]int{filepath.Join(ap, "PlainApp", "Cache", "pipelines", "x"): 500}); err != nil {
		return err
	}
	b.not(filepath.Join(ap, "PlainApp", "Cache"))
	b.not(filepath.Join(app, "Local Storage"))
	b.not(filepath.Join(app, "IndexedDB"))
	return nil
}

func (b *builder) seedProjects() error {
	repos := b.home(`source\repos`)
	srcAge := 60 * day
	p := func(name string, parts ...string) string {
		return filepath.Join(append([]string{repos, name}, parts...)...)
	}
	src := func(files ...string) error {
		for _, f := range files {
			if err := b.put(f, 200, srcAge); err != nil {
				return err
			}
		}
		return nil
	}
	build := func(path string, group, rule string, files map[string]int, reasons ...string) error {
		if err := b.putAll(3*day, files); err != nil {
			return err
		}
		b.expect(path, group, "build", rule, reasons...)
		return nil
	}
	// Rust
	if err := src(p("rustproj", "Cargo.toml"), p("rustproj", "src", "main.rs")); err != nil {
		return err
	}
	if err := build(p("rustproj", "target"), "safe", "rust-cargo", map[string]int{
		p("rustproj", "target", "debug", "app.exe"): 5000, p("rustproj", "target", "x.o"): 2000}); err != nil {
		return err
	}
	// Rust, with a name in Japanese
	jp := "\u30d7\u30ed\u30b8\u30a7\u30af\u30c8"
	if err := src(p(jp, "Cargo.toml")); err != nil {
		return err
	}
	if err := build(p(jp, "target"), "safe", "rust-cargo", map[string]int{p(jp, "target", "z"): 100}); err != nil {
		return err
	}
	// Node, with source that is old, and with source that changed today
	if err := src(p("nodeproj", "package.json"), p("nodeproj", "index.js")); err != nil {
		return err
	}
	if err := build(p("nodeproj", "node_modules"), "safe", "node", map[string]int{p("nodeproj", "node_modules", "left-pad", "index.js"): 300}); err != nil {
		return err
	}
	if err := build(p("nodeproj", ".next"), "safe", "node-framework-output", map[string]int{p("nodeproj", ".next", "cache", "x"): 400}); err != nil {
		return err
	}
	for _, f := range []string{p("nodeactive", "package.json"), p("nodeactive", "index.js")} {
		if err := b.put(f, 200, 0); err != nil {
			return err
		}
	}
	if err := build(p("nodeactive", "node_modules"), "review", "node", map[string]int{p("nodeactive", "node_modules", "a"): 100}, "project_active"); err != nil {
		return err
	}
	// CMake: a folder is a candidate only when CMakeCache.txt is in it
	if err := src(p("cmakeproj", "CMakeLists.txt"), p("cmakeproj", "main.cpp")); err != nil {
		return err
	}
	if err := build(p("cmakeproj", "build"), "safe", "cmake", map[string]int{
		p("cmakeproj", "build", "CMakeCache.txt"): 200, p("cmakeproj", "build", "obj", "a.o"): 1000}, "proof:CMakeCache.txt"); err != nil {
		return err
	}
	if err := build(p("cmakeproj", "build-debug"), "safe", "cmake", map[string]int{
		p("cmakeproj", "build-debug", "CMakeCache.txt"): 100, p("cmakeproj", "build-debug", "x"): 50}); err != nil {
		return err
	}
	if err := b.put(p("cmakeproj", "buildnocache", "x"), 50, srcAge); err != nil {
		return err
	}
	b.not(p("cmakeproj", "buildnocache"))
	// .NET: the solution folder, the project folder, and a folder that is not a project
	if err := src(p("dotnet", "app.sln"), p("dotnet", "App", "App.csproj"), p("dotnet", "App", "Program.cs")); err != nil {
		return err
	}
	if err := build(p("dotnet", ".vs"), "review", "dotnet-solution", map[string]int{p("dotnet", ".vs", "x"): 100}); err != nil {
		return err
	}
	if err := build(p("dotnet", "App", "bin"), "safe", "dotnet-project", map[string]int{p("dotnet", "App", "bin", "Debug", "a.dll"): 500}); err != nil {
		return err
	}
	if err := build(p("dotnet", "App", "obj"), "safe", "dotnet-project", map[string]int{p("dotnet", "App", "obj", "b"): 300}); err != nil {
		return err
	}
	if err := b.put(p("dotnet", "Other", "bin", "c"), 50, srcAge); err != nil {
		return err
	}
	b.not(p("dotnet", "Other", "bin"))
	// Python
	if err := src(p("pyproj", "pyproject.toml"), p("pyproj", "app.py")); err != nil {
		return err
	}
	if err := build(p("pyproj", ".venv"), "review", "python-env", map[string]int{p("pyproj", ".venv", "Lib", "x"): 900}); err != nil {
		return err
	}
	if err := build(p("pyproj", "pkg", "__pycache__"), "safe", "python", map[string]int{p("pyproj", "pkg", "__pycache__", "m.pyc"): 100}); err != nil {
		return err
	}
	if err := build(p("pyproj", ".pytest_cache"), "safe", "python", map[string]int{p("pyproj", ".pytest_cache", "x"): 50}); err != nil {
		return err
	}
	// Go: no detector. A bin folder is not a candidate.
	if err := src(p("goproj", "go.mod"), p("goproj", "main.go")); err != nil {
		return err
	}
	if err := b.put(p("goproj", "bin", "x"), 100, srcAge); err != nil {
		return err
	}
	b.not(p("goproj", "bin"))
	// Gradle
	if err := src(p("gradleproj", "build.gradle.kts"), p("gradleproj", "App.kt")); err != nil {
		return err
	}
	if err := build(p("gradleproj", "build"), "safe", "gradle", map[string]int{p("gradleproj", "build", "classes", "x"): 300}); err != nil {
		return err
	}
	if err := build(p("gradleproj", ".gradle"), "safe", "gradle", map[string]int{p("gradleproj", ".gradle", "y"): 100}); err != nil {
		return err
	}
	for _, d := range []string{"rustproj", "nodeproj", "cmakeproj", "dotnet", "pyproj", "goproj", "gradleproj"} {
		b.not(p(d))
	}
	// Decoys that a scan of the profile must not report: an installed app and a tool folder.
	if err := b.putAll(100*day, map[string]int{
		b.local(`Programs\Tool\package.json`):                                       100,
		b.local(`Programs\Tool\node_modules\x`):                                     100,
		b.home(`.vscode\extensions\ext\package.json`):                               100,
		b.home(`.vscode\extensions\ext\node_modules\x`):                             100,
		filepath.Join(b.f.Env.Folder(env.ProgramFiles), "App", "package.json"):      100,
		filepath.Join(b.f.Env.Folder(env.ProgramFiles), "App", "node_modules", "x"): 100,
	}); err != nil {
		return err
	}
	b.not(b.local(`Programs\Tool\node_modules`))
	b.not(b.home(`.vscode\extensions\ext\node_modules`))
	return nil
}

func (b *builder) seedUserWork() error {
	h := b.f.Env.Folder(env.Home)
	proj := filepath.Join(h, "Documents", "proj")
	for _, f := range []string{filepath.Join(proj, "package.json"), filepath.Join(proj, "src", "app.js")} {
		if err := b.put(f, 200, 90*day); err != nil {
			return err
		}
	}
	if err := b.putAll(5*day, map[string]int{filepath.Join(proj, "node_modules", "a", "i.js"): 500}); err != nil {
		return err
	}
	b.expect(filepath.Join(proj, "node_modules"), "safe", "build", "node")
	if err := b.putAll(400*day, map[string]int{
		filepath.Join(h, "Documents", "notes.txt"):  100,
		filepath.Join(h, "Desktop", "todo.txt"):     100,
		filepath.Join(h, "Pictures", "img.jpg"):     100,
		filepath.Join(h, ".ssh", "id_rsa"):          100,
		filepath.Join(h, ".aws", "credentials"):     100,
		filepath.Join(h, "Documents", "links", "x"): 100,
	}); err != nil {
		return err
	}
	for _, p := range []string{proj, filepath.Join(proj, "src"), filepath.Join(h, "Documents", "notes.txt"),
		filepath.Join(h, "Desktop"), filepath.Join(h, "Pictures"), filepath.Join(h, ".ssh"), filepath.Join(h, ".aws"),
		filepath.Join(h, "Documents")} {
		b.not(p)
	}
	return nil
}

// seedJunction puts a junction in the folder of the go-build cache. It points to a precious folder with a
// file. A scan must not go into the junction, and must not count the file.
func (b *builder) seedJunction() error {
	b.f.Precious = b.abs("Precious")
	b.f.PreciousFile = filepath.Join(b.f.Precious, "important.dat")
	b.f.PreciousSize = 50000
	if err := b.put(b.f.PreciousFile, int(b.f.PreciousSize), 100*day); err != nil {
		return err
	}
	// The precious file is not in a candidate: take it out of the size sums.
	b.files = b.files[:len(b.files)-1]
	link := filepath.Join(b.local("go-build"), "jlink")
	out, err := exec.Command("cmd", "/c", "mklink", "/J", link, b.f.Precious).CombinedOutput()
	if err != nil {
		b.f.JunctionErr = fmt.Errorf("mklink /J failed: %v: %s", err, strings.TrimSpace(string(out)))
	}
	b.not(b.f.Precious)
	return nil
}

// seedGit makes a git working tree with a tracked build folder. It does nothing without git.
func (b *builder) seedGit() error {
	git := b.f.Env.Tools["git"]
	if git == "" {
		return nil
	}
	dir := b.home(`source\repos\gitwork`)
	src := []string{filepath.Join(dir, "CMakeLists.txt"), filepath.Join(dir, "main.cpp"), filepath.Join(dir, "web", "package.json")}
	for _, f := range src {
		if err := b.put(f, 100, 70*day); err != nil {
			return err
		}
	}
	tracked := filepath.Join(dir, "build", "CMakeCache.txt")
	if err := b.put(tracked, 100, 70*day); err != nil {
		return err
	}
	if err := b.putAll(3*day, map[string]int{filepath.Join(dir, "web", "node_modules", "x"): 400}); err != nil {
		return err
	}
	run := func(args ...string) error {
		cmd := exec.Command(git, args...)
		cmd.Dir = dir
		cmd.Env = append(cmd.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_TERMINAL_PROMPT=0")
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("git %s: %v: %s", strings.Join(args, " "), err, out)
		}
		return nil
	}
	steps := [][]string{
		{"init", "-q"},
		{"add", "CMakeLists.txt", "main.cpp", "web/package.json", "build/CMakeCache.txt"},
		{"-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false", "commit", "-q", "-m", "init"},
	}
	for _, s := range steps {
		if err := run(s...); err != nil {
			return err
		}
	}
	old := b.now.Add(-70 * day)
	for _, f := range append(src, tracked) {
		if err := os.Chtimes(f, old, old); err != nil {
			return err
		}
	}
	b.f.Expected.Git = true
	b.expect(filepath.Join(dir, "build"), "review", "build", "cmake", "git_tracked")
	b.expect(filepath.Join(dir, "web", "node_modules"), "safe", "build", "node", "git_untracked")
	b.not(dir)
	return nil
}

// seedBuiltins makes the items of the built-in detectors: an orphan folder, the folder of an app that is
// installed (it has a folder in Program Files), a stale download and an old installer of the installed app.
func (b *builder) seedBuiltins() error {
	ap, dl := b.f.Env.Folder(env.AppData), b.f.Env.Folder(env.Downloads)
	pf := b.f.Env.Folder(env.ProgramFiles)
	b.f.Expected.StaleMinSize = 16 << 10
	if err := b.putAll(300*day, map[string]int{
		filepath.Join(ap, "OldTool", "data.bin"):     3000,
		filepath.Join(ap, "LiveApp", "settings.ini"): 300,
		filepath.Join(dl, "old-video.mkv"):           20000,
	}); err != nil {
		return err
	}
	b.expect(filepath.Join(ap, "OldTool"), "review", "orphan", "orphan", "detector", "orphan", "no_app", "idle_days:300")
	b.not(filepath.Join(ap, "LiveApp"))
	b.expect(filepath.Join(dl, "old-video.mkv"), "review", "stale", "stale", "detector", "stale")
	if err := b.put(filepath.Join(pf, "LiveApp", "LiveApp.exe"), 100, 300*day); err != nil {
		return err
	}
	b.files = b.files[:len(b.files)-1] // Program Files is Protected: no candidate holds this file
	if err := b.putAll(60*day, map[string]int{filepath.Join(dl, "LiveApp-Setup-2.3.1.exe"): 1<<20 + 10}); err != nil {
		return err
	}
	b.expect(filepath.Join(dl, "LiveApp-Setup-2.3.1.exe"), "review", "leftover", "old-installer", "installer", "app_installed")
	if err := b.putAll(0, map[string]int{filepath.Join(dl, "notes.txt"): 100}); err != nil {
		return err
	}
	b.not(filepath.Join(dl, "notes.txt"))
	return nil
}
