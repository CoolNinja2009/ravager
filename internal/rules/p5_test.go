package rules

import (
	"sort"
	"strings"
	"testing"

	"ravager/internal/env"
	"ravager/internal/protect"
)

// These tests check the embedded pack for each system with the sample environment of that system. They run on each
// host. No test reads the profile of the user.

func loadPack(t *testing.T, os env.OS) *Pack {
	t.Helper()
	l, _ := loaderFor(os)
	p, err := l.LoadEmbedded()
	if err != nil {
		t.Fatalf("%s: %v", os, err)
	}
	return p
}

func ids(p *Pack) []string {
	var out []string
	for _, r := range p.Rules {
		out = append(out, r.ID)
	}
	sort.Strings(out)
	return out
}

func words(s string) []string {
	f := strings.Fields(s)
	sort.Strings(f)
	return f
}

// The rules that must be active on macOS and on Linux. A new rule needs a new name here.
const darwinRules = `android-avd carthage-cache ccache composer-cache cargo-git-checkouts cargo-git-db cargo-registry-cache
cargo-registry-index cargo-registry-src claude-backups claude-debug claude-file-history claude-legacy claude-paste-cache
claude-plans claude-shell-snapshots claude-uploads cocoapods-cache electron-download-cache go-build-cache go-module-cache
gradle-caches gradle-daemon gradle-jdks gradle-wrapper-dists hf-hub-repos hf-xet-cache homebrew-download-cache
homebrew-logs jetbrains-logs jetbrains-system maven-repository npm-cache nuget-global-packages nuget-plugins-cache
nuget-v3-cache ollama-logs ollama-models bun-cache pip-cache playwright-browsers poetry-virtualenvs puppeteer-browsers
sccache uv-cache whisper-models xcode-derived-data`

const linuxRules = `bun-cache ccache composer-cache cargo-git-checkouts cargo-git-db cargo-registry-cache cargo-registry-index
cargo-registry-src claude-backups claude-debug claude-file-history claude-legacy claude-paste-cache claude-plans
claude-shell-snapshots claude-uploads electron-download-cache flatpak-app-cache go-build-cache go-module-cache
gradle-caches gradle-daemon gradle-wrapper-dists hf-hub-repos hf-xet-cache jetbrains-system maven-repository
mesa-shader-cache mesa-shader-cache-db mesa-shader-cache-sf npm-cache nuget-global-packages nuget-plugins-cache
nuget-v3-cache nvidia-gl-cache pip-cache playwright-browsers poetry-virtualenvs puppeteer-browsers sccache thumbnails
uv-cache whisper-models`

func TestRulesThatAreActiveOnEachSystem(t *testing.T) {
	for os, want := range map[env.OS]string{env.Darwin: darwinRules, env.Linux: linuxRules} {
		got, w := ids(loadPack(t, os)), words(want)
		if strings.Join(got, " ") != strings.Join(w, " ") {
			t.Errorf("%s: active rules\n  %v\nwant\n  %v", os, got, w)
		}
	}
	// A rule of one system is not active on the others.
	win := map[string]bool{}
	for _, id := range ids(loadPack(t, env.Windows)) {
		win[id] = true
	}
	for _, id := range []string{"xcode-derived-data", "homebrew-download-cache", "cocoapods-cache", "carthage-cache",
		"android-avd", "mesa-shader-cache", "nvidia-gl-cache", "thumbnails", "flatpak-app-cache", "jetbrains-system",
		"sccache", "whisper-models", "ollama-logs", "claude-plans", "electron-download-cache"} {
		if win[id] {
			t.Errorf("windows: the rule %s is active", id)
		}
	}
	for _, id := range []string{"xcode-derived-data", "homebrew-download-cache", "cocoapods-cache", "carthage-cache",
		"android-avd", "ollama-logs", "ollama-models", "gradle-jdks", "homebrew-logs", "jetbrains-logs"} {
		if strings.Contains(" "+linuxRules+" ", " "+id+" ") {
			t.Errorf("linux: the rule %s must be a rule of macOS only", id)
		}
	}
	for _, id := range []string{"mesa-shader-cache", "nvidia-gl-cache", "thumbnails", "flatpak-app-cache"} {
		if strings.Contains(" "+darwinRules+" ", " "+id+" ") {
			t.Errorf("darwin: the rule %s must be a rule of Linux only", id)
		}
	}
}

func TestExactPathsOfTheRulesInTheSampleEnvironment(t *testing.T) {
	cases := []struct {
		os   env.OS
		id   string
		want string // the patterns, joined with a space
	}{
		{env.Darwin, "pip-cache", "/Users/u/Library/Caches/pip"},
		{env.Darwin, "go-build-cache", "/Users/u/Library/Caches/go-build"},
		{env.Darwin, "npm-cache", "/Users/u/.npm/_cacache"},
		{env.Darwin, "uv-cache", "/Users/u/.cache/uv"},
		{env.Darwin, "cargo-registry-src", "/Users/u/.cargo/registry/src"},
		{env.Darwin, "xcode-derived-data", "/Users/u/Library/Developer/Xcode/DerivedData"},
		{env.Darwin, "homebrew-download-cache", "/Users/u/Library/Caches/Homebrew"},
		{env.Darwin, "cocoapods-cache", "/Users/u/Library/Caches/CocoaPods"},
		{env.Darwin, "carthage-cache", "/Users/u/Library/Caches/org.carthage.CarthageKit"},
		{env.Darwin, "sccache", "/Users/u/Library/Caches/Mozilla.sccache"},
		{env.Darwin, "ccache", "/Users/u/.ccache /Users/u/Library/Caches/ccache"},
		{env.Darwin, "jetbrains-system", "/Users/u/Library/Caches/JetBrains/*"},
		{env.Darwin, "jetbrains-logs", "/Users/u/Library/Logs/JetBrains/*"},
		{env.Darwin, "poetry-virtualenvs", "/Users/u/Library/Caches/pypoetry/virtualenvs"},
		{env.Darwin, "ollama-models", "/Users/u/.ollama/models"},
		{env.Darwin, "playwright-browsers", "/Users/u/Library/Caches/ms-playwright"},
		{env.Linux, "pip-cache", "/home/u/.cache/pip"},
		{env.Linux, "go-build-cache", "/home/u/.cache/go-build"},
		{env.Linux, "npm-cache", "/home/u/.npm/_cacache"},
		{env.Linux, "uv-cache", "/home/u/.cache/uv"},
		{env.Linux, "cargo-registry-src", "/home/u/.cargo/registry/src"},
		{env.Linux, "gradle-caches", "/home/u/.gradle/caches"},
		{env.Linux, "mesa-shader-cache", "/home/u/.cache/mesa_shader_cache"},
		{env.Linux, "mesa-shader-cache-db", "/home/u/.cache/mesa_shader_cache_db"},
		{env.Linux, "mesa-shader-cache-sf", "/home/u/.cache/mesa_shader_cache_sf"},
		{env.Linux, "nvidia-gl-cache", "/home/u/.cache/nvidia/GLCache /home/u/.nv/GLCache"},
		{env.Linux, "thumbnails", "/home/u/.cache/thumbnails/normal /home/u/.cache/thumbnails/large " +
			"/home/u/.cache/thumbnails/x-large /home/u/.cache/thumbnails/xx-large /home/u/.cache/thumbnails/fail"},
		{env.Linux, "flatpak-app-cache", "/home/u/.var/app/*/cache"},
		{env.Linux, "ccache", "/home/u/.ccache /home/u/.cache/ccache"},
		{env.Linux, "whisper-models", "/home/u/.cache/whisper"},
		{env.Linux, "hf-xet-cache", "/home/u/.cache/huggingface/xet"},
		{env.Linux, "nuget-v3-cache", "/home/u/.local/share/NuGet/v3-cache"},
	}
	byOS := map[env.OS]*Pack{}
	for _, c := range cases {
		if byOS[c.os] == nil {
			byOS[c.os] = loadPack(t, c.os)
		}
		found := false
		for _, r := range byOS[c.os].Rules {
			if r.ID == c.id {
				found = true
				if got := strings.Join(r.Patterns, " "); got != c.want {
					t.Errorf("%s %s: %q, want %q", c.os, c.id, got, c.want)
				}
			}
		}
		if !found {
			t.Errorf("%s: the rule %s is not active", c.os, c.id)
		}
	}
}

func TestXDGVariableMovesTheCacheOfLinuxRules(t *testing.T) {
	f := fakeFor(env.Linux)
	f.Vars["XDG_CACHE_HOME"] = "/data/cache"
	l := env.LayoutFor(env.Linux, env.Inputs{Getenv: f.Getenv, UserDirs: f.UserDirs})
	f.KnownFolders, f.Sets, f.RuleVars = l.Folders, l.Sets, l.Vars
	p, err := Loader{Env: f, Guard: protect.New(f)}.LoadEmbedded()
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range p.Rules {
		switch r.ID {
		case "pip-cache":
			if strings.Join(r.Patterns, " ") != "/data/cache/pip" {
				t.Errorf("pip-cache: %v", r.Patterns)
			}
		case "uv-cache":
			if strings.Join(r.Patterns, " ") != "/data/cache/uv" {
				t.Errorf("uv-cache: %v", r.Patterns)
			}
		case "npm-cache":
			// The data folder of npm does not follow the XDG variable.
			if strings.Join(r.Patterns, " ") != "/home/u/.npm/_cacache" {
				t.Errorf("npm-cache: %v", r.Patterns)
			}
		}
	}
}

func TestEachRuleOfMacAndLinuxHasAnHTTPSSource(t *testing.T) {
	for _, os := range []env.OS{env.Darwin, env.Linux} {
		for _, r := range loadPack(t, os).Rules {
			if !strings.HasPrefix(r.Source, "https://") || strings.Contains(r.Source, "test:") {
				t.Errorf("%s: rule %s: source %q is not an https URL", os, r.ID, r.Source)
			}
			if len(r.Running) != 0 {
				// No process name of these systems is confirmed in the research notes.
				for _, n := range r.Running {
					if strings.HasSuffix(strings.ToLower(n), ".exe") {
						t.Errorf("%s: rule %s: the process name %q has .exe", os, r.ID, n)
					}
				}
			}
			if r.Group == "safe" && !r.Regenerable {
				t.Errorf("%s: rule %s is safe and not regenerable", os, r.ID)
			}
		}
	}
	// The sources of the research notes for the other fields are the same: a rule that Windows and the other
	// systems share keeps one id, one group and one note.
	win := map[string]Rule{}
	for _, r := range loadPack(t, env.Windows).Rules {
		win[r.ID] = r
	}
	for _, os := range []env.OS{env.Darwin, env.Linux} {
		for _, r := range loadPack(t, os).Rules {
			w, ok := win[r.ID]
			if !ok {
				continue
			}
			if w.Group != r.Group || w.Note != r.Note || w.Links != r.Links || w.MinAgeDays != r.MinAgeDays ||
				w.RunningApp != r.RunningApp || strings.Join(w.Proof, ",") != strings.Join(r.Proof, ",") {
				t.Errorf("%s: rule %s differs from the rule of Windows", os, r.ID)
			}
		}
	}
}

// No rule of macOS or Linux names the Trash, /tmp, /var/tmp, or a folder that the sample layout protects as a
// system folder or as private data.
func TestNoRuleOfMacOrLinuxNamesATemporaryTrashOrProtectedFolder(t *testing.T) {
	for _, os := range []env.OS{env.Darwin, env.Linux} {
		f := env.NewFakeOS(os, "")
		st := env.StyleOf(os)
		banned := []string{"/tmp", "/var/tmp", "/private/tmp", "/private/var/tmp"}
		banned = append(banned, f.Folders(env.SetPrivate)...)
		banned = append(banned, f.Folders(env.SetSystem)...)
		for _, r := range loadPack(t, os).Rules {
			for _, pat := range r.Patterns {
				probe := strings.NewReplacer("*", "x", "?", "x").Replace(pat)
				for _, b := range banned {
					if st.Within(probe, b) {
						t.Errorf("%s: rule %s: %s is at or below %s", os, r.ID, pat, b)
					}
				}
				for _, seg := range st.Segments(probe) {
					n := strings.ToLower(seg)
					if n == "trash" || n == ".trash" || n == ".trashes" || strings.HasPrefix(n, ".trash-") {
						t.Errorf("%s: rule %s: %s names a Trash folder", os, r.ID, pat)
					}
				}
				if f.Var("TMPDIR") != "" && st.Within(probe, f.Var("TMPDIR")) {
					t.Errorf("%s: rule %s: %s is in the temporary folder", os, r.ID, pat)
				}
			}
		}
	}
}

// The loader refuses a path that the guard of the system protects. These are paths that a rule must never name.
func TestLoaderRefusesProtectedPathsOfMacAndLinux(t *testing.T) {
	cases := []struct {
		key, path string
	}{
		{"darwin", "%HOME%/Library/Keychains/x"},
		{"darwin", "%HOME%/Library/Containers/com.docker.docker/Data/vms/0/data/Docker.raw"},
		{"darwin", "%HOME%/Library/Application Support/MobileSync/Backup"},
		{"darwin", "%HOME%/Library/Application Support/Google/Chrome/Default/Cache"},
		{"darwin", "%HOME%/Library/Application Support/JetBrains/IntelliJIdea2025.1"},
		{"darwin", "%HOME%/.Trash/x"},
		{"darwin", "%HOME%/.cargo/bin"},
		{"darwin", "/opt/homebrew/Cellar/x"},
		{"darwin", "/usr/local/Cellar/x"},
		{"darwin", "/var/folders/zz/C/x"},
		{"darwin", "/Applications/x"},
		{"linux", "%HOME%/.local/share/Trash/files/x"},
		{"linux", "%HOME%/.local/share/keyrings/x"},
		{"linux", "%HOME%/.config/google-chrome/Default/Cache"},
		{"linux", "%HOME%/.config/chromium/x"},
		{"linux", "%HOME%/.config/JetBrains/x"},
		{"linux", "%HOME%/.local/share/containers/storage"},
		{"linux", "%HOME%/.local/share/uv/python"},
		{"linux", "%HOME%/.cargo/bin"},
		{"linux", "%HOME%/go/bin"},
		{"linux", "%HOME%/.local/bin/x"},
		{"linux", "/var/lib/flatpak/x"},
		{"linux", "/usr/share/ollama/.ollama/models"},
		{"linux", "/var/cache/apt/archives"},
	}
	for _, c := range cases {
		for _, host := range []env.OS{env.Windows, env.Darwin, env.Linux} {
			_, err := parseFor(t, host, ruleHead+"    paths:\n      "+c.key+": ['"+c.path+"']\n")
			wantErr(t, c.key+" "+c.path+" on "+string(host), err, "a-rule", "system "+c.key, "Protected")
		}
	}
}
