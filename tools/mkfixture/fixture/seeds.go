package fixture

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"ravager/internal/env"
)

// seedRules makes the items of the rules. The seeds that each system has are the same in kind: a package cache
// with a long path, with names in other scripts and with a hard link, a build cache that holds a link, a
// safe rule folder and a review rule folder. The other seeds are for the rules of one system.
func (b *builder) seedRules() error {
	if b.os == env.Windows {
		return b.seedRulesWindows()
	}
	return b.seedRulesUnix()
}

// seedNpm makes the npm cache, with a path of more than 260 characters.
func (b *builder) seedNpm(npm string) error {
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
	b.name(Npm, npm)
	return nil
}

// seedPip makes the pip cache, with names in other scripts: Japanese, Arabic and an emoji.
func (b *builder) seedPip(pip string) error {
	if err := b.putAll(60*day, map[string]int{
		filepath.Join(pip, "http", "a"):                                    300,
		filepath.Join(pip, "\u65e5\u672c\u8a9e", "\u0645\u0644\u0641.bin"): 200,
		filepath.Join(pip, "\U0001F642.dat"):                               100,
	}); err != nil {
		return err
	}
	b.expect(pip, "safe", "pkgcache", "pip-cache")
	b.name(Pip, pip)
	return nil
}

// seedUv makes the uv cache, with two names for one file (hard links).
func (b *builder) seedUv(uv string) error {
	if err := b.put(filepath.Join(uv, "a.bin"), 1000, 5*day); err != nil {
		return err
	}
	if err := os.Link(env.Long(filepath.Join(uv, "a.bin")), env.Long(filepath.Join(uv, "b.bin"))); err != nil {
		return err
	}
	b.files = append(b.files, fileRec{path: filepath.Join(uv, "b.bin"), size: 1000, dup: true})
	b.expect(uv, "safe", "pkgcache", "uv-cache")
	b.name(Uv, uv)
	return nil
}

func (b *builder) seedNuget(p string) error {
	if err := b.putAll(90*day, map[string]int{filepath.Join(p, "x.dat"): 800}); err != nil {
		return err
	}
	b.expect(p, "safe", "pkgcache", "nuget-v3-cache")
	b.name(Nuget, p)
	return nil
}

// seedGoBuild makes the build cache. seedJunction puts the link in it.
func (b *builder) seedGoBuild(p string) error {
	if err := b.putAll(2*day, map[string]int{filepath.Join(p, "ab", "x-a"): 700}); err != nil {
		return err
	}
	b.expect(p, "safe", "pkgcache", "go-build-cache")
	b.name(GoBuild, p)
	return nil
}

func (b *builder) seedRulesWindows() error {
	ap := b.known(env.AppData)
	d3d := b.pat("d3d-shader-cache", 0)
	if err := b.putAll(200*day, map[string]int{
		filepath.Join(d3d, "a.bin"): 4096,
		filepath.Join(d3d, "b.bin"): 1000,
	}); err != nil {
		return err
	}
	b.expect(d3d, "safe", "shader", "d3d-shader-cache", "rule", "regenerable")
	b.name(OldSafe, d3d)
	for i := 0; i < 2; i++ { // DXCache and GLCache
		p := b.pat("nvidia-shader-cache", i)
		n := filepath.Base(p)
		if err := b.putAll(30*day, map[string]int{filepath.Join(p, "s.bin"): 2000 + len(n)}); err != nil {
			return err
		}
		b.expect(p, "safe", "shader", "nvidia-shader-cache")
	}
	for _, i := range []int{0, 2} { // DxCache and VkCache. DxcCache (number 1) is not there.
		p := b.pat("amd-shader-cache", i)
		n := filepath.Base(p)
		if err := b.putAll(30*day, map[string]int{filepath.Join(p, "s.bin"): 1500 + len(n)}); err != nil {
			return err
		}
		b.expect(p, "safe", "shader", "amd-shader-cache")
	}
	b.not(b.pat("amd-shader-cache", 1))
	if err := b.seedNpm(b.pat("npm-cache", 0)); err != nil {
		return err
	}
	if err := b.seedPip(b.pat("pip-cache", 0)); err != nil {
		return err
	}
	if err := b.seedUv(b.pat("uv-cache", 0)); err != nil {
		return err
	}
	if err := b.seedNuget(b.pat("nuget-v3-cache", 0)); err != nil {
		return err
	}
	if err := b.seedGoBuild(b.pat("go-build-cache", 0)); err != nil {
		return err
	}
	dumps := b.pat("crash-dumps", 0)
	if err := b.putAll(300*day, map[string]int{filepath.Join(dumps, "app.dmp"): 3000}); err != nil {
		return err
	}
	b.expect(dumps, "review", "leftover", "crash-dumps")
	b.name(ReviewRule, dumps)
	// Electron style caches in Roaming: a review group. Each has the proof name that its rule needs.
	app := filepath.Join(ap, "SlackLike")
	for _, c := range []struct {
		rule  string
		proof string // a name that the rule takes as proof: a file, or a folder with one file
	}{
		{"electron-cache", "Cache_Data/x"}, {"electron-code-cache", "js/x"}, {"electron-gpu-cache", "data_1"},
	} {
		dir := b.wild(c.rule, 0, "SlackLike")
		if err := b.putAll(20*day, map[string]int{filepath.Join(dir, filepath.FromSlash(c.proof)): 1200 + len(filepath.Base(dir))}); err != nil {
			return err
		}
		b.expect(dir, "review", "appcache", c.rule)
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

// seedRulesUnix makes the seeds of macOS and Linux. The pack gives each path: no path of a system is written
// here. The pack has no rule with proof names for these systems.
func (b *builder) seedRulesUnix() error {
	if err := b.seedNpm(b.pat("npm-cache", 0)); err != nil {
		return err
	}
	if err := b.seedPip(b.pat("pip-cache", 0)); err != nil {
		return err
	}
	if err := b.seedUv(b.pat("uv-cache", 0)); err != nil {
		return err
	}
	if err := b.seedNuget(b.pat("nuget-v3-cache", 0)); err != nil {
		return err
	}
	if err := b.seedGoBuild(b.pat("go-build-cache", 0)); err != nil {
		return err
	}
	// A safe rule folder that nobody wrote for 200 days, and a review rule folder.
	gradle := b.pat("gradle-caches", 0)
	if err := b.putAll(200*day, map[string]int{
		filepath.Join(gradle, "a.bin"): 4096,
		filepath.Join(gradle, "b.bin"): 1000,
	}); err != nil {
		return err
	}
	b.expect(gradle, "safe", "pkgcache", "gradle-caches")
	b.name(OldSafe, gradle)
	mod := b.pat("go-module-cache", 0)
	if err := b.putAll(300*day, map[string]int{filepath.Join(mod, "m", "x.go"): 3000}); err != nil {
		return err
	}
	b.expect(mod, "review", "pkgcache", "go-module-cache")
	b.name(ReviewRule, mod)
	// The folders of an AI tool: one safe and one review.
	snaps, dbg := b.pat("claude-shell-snapshots", 0), b.pat("claude-debug", 0)
	if err := b.putAll(20*day, map[string]int{filepath.Join(snaps, "s.sh"): 3000, filepath.Join(dbg, "d.txt"): 500}); err != nil {
		return err
	}
	b.expect(snaps, "safe", "ai", "claude-shell-snapshots")
	b.expect(dbg, "review", "ai", "claude-debug")
	switch b.os {
	case env.Linux:
		mesa := b.pat("mesa-shader-cache", 0)
		if err := b.putAll(30*day, map[string]int{filepath.Join(mesa, "ab", "s.bin"): 2500}); err != nil {
			return err
		}
		b.expect(mesa, "safe", "shader", "mesa-shader-cache")
		thumbs := b.pat("thumbnails", 0)
		if err := b.putAll(40*day, map[string]int{filepath.Join(thumbs, "t.png"): 1800}); err != nil {
			return err
		}
		b.expect(thumbs, "safe", "appcache", "thumbnails")
	case env.Darwin:
		dd := b.pat("xcode-derived-data", 0)
		if err := b.putAll(3*day, map[string]int{filepath.Join(dd, "App-abc", "Build", "x.o"): 2200}); err != nil {
			return err
		}
		b.expect(dd, "safe", "build", "xcode-derived-data")
	}
	return nil
}

func (b *builder) seedProjects() error {
	repos := b.home("source/repos")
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
	// Decoys that a scan of the profile must not report: an installed app and a tool folder. The search
	// without paths does not enter them.
	var tool, installed string
	switch b.os {
	case env.Windows:
		tool = filepath.Join(b.known(env.LocalAppData), "Programs", "Tool")
		installed = filepath.Join(b.known(env.ProgramFiles), "App")
	case env.Darwin:
		tool = filepath.Join(b.known(env.Data), "Tool")
		installed = filepath.Join(b.appsFolder("Applications"), "App")
	default:
		tool = filepath.Join(b.known(env.Data), "Tool")
		installed = filepath.Join(b.appsFolder("opt"), "App")
	}
	ext := b.home(".vscode/extensions/ext")
	if err := b.putAll(100*day, map[string]int{
		filepath.Join(tool, "package.json"):           100,
		filepath.Join(tool, "node_modules", "x"):      100,
		filepath.Join(ext, "package.json"):            100,
		filepath.Join(ext, "node_modules", "x"):       100,
		filepath.Join(installed, "package.json"):      100,
		filepath.Join(installed, "node_modules", "x"): 100,
	}); err != nil {
		return err
	}
	b.not(filepath.Join(tool, "node_modules"))
	b.not(filepath.Join(ext, "node_modules"))
	return nil
}

func (b *builder) seedUserWork() error {
	h := b.f.Env.Folder(env.Home)
	docs, desk, pics := b.known(env.Documents), b.known(env.Desktop), b.known(env.Pictures)
	proj := filepath.Join(docs, "proj")
	for _, f := range []string{filepath.Join(proj, "package.json"), filepath.Join(proj, "src", "app.js")} {
		if err := b.put(f, 200, 90*day); err != nil {
			return err
		}
	}
	if err := b.putAll(5*day, map[string]int{filepath.Join(proj, "node_modules", "a", "i.js"): 500}); err != nil {
		return err
	}
	b.expect(filepath.Join(proj, "node_modules"), "safe", "build", "node")
	b.name(DocsProject, filepath.Join(proj, "node_modules"))
	if err := b.putAll(400*day, map[string]int{
		filepath.Join(docs, "notes.txt"):        100,
		filepath.Join(desk, "todo.txt"):         100,
		filepath.Join(pics, "img.jpg"):          100,
		filepath.Join(h, ".ssh", "id_rsa"):      100,
		filepath.Join(h, ".aws", "credentials"): 100,
		filepath.Join(docs, "links", "x"):       100,
	}); err != nil {
		return err
	}
	for _, p := range []string{proj, filepath.Join(proj, "src"), filepath.Join(docs, "notes.txt"),
		desk, pics, filepath.Join(h, ".ssh"), filepath.Join(h, ".aws"), docs} {
		b.not(p)
	}
	return nil
}

// seedJunction puts a link in the folder of the go-build cache. It points to a precious folder with a file. A
// scan must not go into the link, and must not count the file. On Windows the link is a junction (mklink /J).
// On macOS and Linux it is a symbolic link.
func (b *builder) seedJunction() error {
	b.f.Precious = b.abs("Precious")
	b.f.PreciousFile = filepath.Join(b.f.Precious, "important.dat")
	b.f.PreciousSize = 50000
	if err := b.write(b.f.PreciousFile, int(b.f.PreciousSize), 100*day); err != nil {
		return err
	}
	link := filepath.Join(b.abs(b.f.Names[GoBuild]), LinkName)
	if b.os == env.Windows {
		out, err := exec.Command("cmd", "/c", "mklink", "/J", link, b.f.Precious).CombinedOutput()
		if err != nil {
			b.f.JunctionErr = fmt.Errorf("mklink /J failed: %v: %s", err, strings.TrimSpace(string(out)))
		}
	} else if err := os.Symlink(b.f.Precious, link); err != nil {
		b.f.JunctionErr = fmt.Errorf("symlink failed: %w", err)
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
	dir := b.home("source/repos/gitwork")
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
