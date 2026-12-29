package env

import (
	"reflect"
	"strings"
	"testing"
)

// The expected values in this file are written by hand from the tables of DESIGN.md section 13.4.

func checkFolders(t *testing.T, l Layout, want map[Known]string) {
	t.Helper()
	all := []Known{Home, Desktop, Documents, Pictures, Music, Videos, LocalAppData, AppData, ProgramData,
		ProgramFiles, ProgramFilesX86, SystemRoot, DataDir, Downloads, LocalLow, Cache, Config, Data, State, Temp}
	for _, k := range all {
		if got := l.Folder(k); got != want[k] {
			t.Errorf("%s folder %s = %q, want %q", l.OS, k, got, want[k])
		}
	}
}

func checkSets(t *testing.T, l Layout, want map[Set][]string) {
	t.Helper()
	for _, s := range AllSets {
		got := l.Set(s)
		if len(got) == 0 && len(want[s]) == 0 {
			continue
		}
		if !reflect.DeepEqual(got, want[s]) {
			t.Errorf("%s set %s =\n  %q\nwant\n  %q", l.OS, s, got, want[s])
		}
	}
}

func TestLayoutWindows(t *testing.T) {
	l := LayoutFor(Windows, SampleInputs(Windows))
	checkFolders(t, l, map[Known]string{
		Home:            `C:\Users\u`,
		Desktop:         `C:\Users\u\Desktop`,
		Documents:       `C:\Users\u\Documents`,
		Pictures:        `C:\Users\u\Pictures`,
		Music:           `C:\Users\u\Music`,
		Videos:          `C:\Users\u\Videos`,
		Downloads:       `C:\Users\u\Downloads`,
		LocalAppData:    `C:\Users\u\AppData\Local`,
		AppData:         `C:\Users\u\AppData\Roaming`,
		LocalLow:        `C:\Users\u\AppData\LocalLow`,
		ProgramData:     `C:\ProgramData`,
		ProgramFiles:    `C:\Program Files`,
		ProgramFilesX86: `C:\Program Files (x86)`,
		SystemRoot:      `C:\Windows`,
		Temp:            `C:\Users\u\AppData\Local\Temp`,
		DataDir:         `C:\Users\u\AppData\Local\Ravager`,
	})
	checkSets(t, l, map[Set][]string{
		SetRoots: {`C:\Users\u`, `C:\Users\u\AppData\Roaming`, `C:\Users\u\AppData\Local`, `C:\ProgramData`,
			`C:\Users\u\Downloads`, `C:\Users\u\AppData\LocalLow`},
		SetSystem: {`C:\Windows`, `C:\Program Files`, `C:\Program Files (x86)`},
		SetUserWork: {`C:\Users\u\Desktop`, `C:\Users\u\Documents`, `C:\Users\u\Pictures`, `C:\Users\u\Music`,
			`C:\Users\u\Videos`},
		SetReviewOnly: {`C:\Users\u\AppData\Local\pypoetry\Cache\virtualenvs`},
		SetOrphan:     {`C:\Users\u\AppData\Roaming`, `C:\Users\u\AppData\Local`, `C:\Users\u\AppData\LocalLow`},
		SetAllowed:    {`C:\Program Files (x86)\Steam\steamapps\shadercache`, `C:\Program Files (x86)\Steam\steamapps\downloading`},
		SetSteam:      {`C:\Program Files (x86)\Steam`},
		SetApps:       {`C:\Program Files`, `C:\Program Files (x86)`, `C:\Users\u\AppData\Local\Programs`},
		SetNoWalk: {`C:\Users\u\AppData\Roaming`, `C:\Users\u\AppData\Local`, `C:\Program Files`,
			`C:\Program Files (x86)`, `C:\ProgramData`, `C:\Windows`},
	})
	if l.Vars != nil {
		t.Errorf("Windows Vars = %v, want nil", l.Vars)
	}
}

func TestLayoutWindowsKnown(t *testing.T) {
	in := SampleInputs(Windows)
	in.Known = func(k Known) string {
		switch k {
		case Documents:
			return `D:\Docs`
		case LocalAppData:
			return `E:\Local`
		}
		return "" // an empty answer falls back to the variables
	}
	l := LayoutFor(Windows, in)
	if l.Folder(Documents) != `D:\Docs` || l.Folder(Desktop) != `C:\Users\u\Desktop` {
		t.Errorf("Documents %q, Desktop %q", l.Folder(Documents), l.Folder(Desktop))
	}
	if l.Folder(DataDir) != `E:\Local\Ravager` {
		t.Errorf("DataDir = %q", l.Folder(DataDir))
	}
	if got := l.Set(SetReviewOnly); !reflect.DeepEqual(got, []string{`E:\Local\pypoetry\Cache\virtualenvs`}) {
		t.Errorf("review_only = %q", got)
	}
	empty := LayoutFor(Windows, Inputs{})
	if empty.Folder(Home) != "" || empty.Folder(DataDir) != "" || len(empty.Set(SetRoots)) != 0 {
		t.Errorf("a layout without inputs has folders: %v", empty.Folders)
	}
}

func TestLayoutDarwin(t *testing.T) {
	l := LayoutFor(Darwin, SampleInputs(Darwin))
	checkFolders(t, l, map[Known]string{
		Home:      "/Users/u",
		Desktop:   "/Users/u/Desktop",
		Documents: "/Users/u/Documents",
		Pictures:  "/Users/u/Pictures",
		Music:     "/Users/u/Music",
		Videos:    "/Users/u/Movies",
		Downloads: "/Users/u/Downloads",
		Cache:     "/Users/u/Library/Caches",
		Config:    "/Users/u/Library/Preferences",
		Data:      "/Users/u/Library/Application Support",
		Temp:      "/private/var/folders/zz/T",
		DataDir:   "/Users/u/Library/Application Support/Ravager",
	})
	system := []string{"/System", "/Library", "/Applications", "/usr", "/bin", "/sbin", "/opt", "/cores",
		"/private", "/Users/u/Applications", "/Users/u/.Trash", "/var", "/etc", "/Users/u/.cargo/bin", "/Users/u/go/bin",
		"/Users/u/.local/share/uv"}
	checkSets(t, l, map[Set][]string{
		SetRoots: {"/Users/u", "/Users/u/Library", "/Users/u/Library/Caches", "/Users/u/Library/Application Support",
			"/Users/u/Library/Preferences", "/Users/u/Library/Logs", "/Users/u/Library/Developer",
			"/Users/u/Library/Containers", "/Users/u/Library/Group Containers",
			"/Users/u/Library/Saved Application State", "/Users/u/Downloads", "/private/var/folders/zz/T",
			"/private/tmp", "/Volumes", "/tmp"},
		SetSystem:  system,
		SetAllowed: {"/private/var/folders/zz/T", "/private/tmp"},
		SetPrivate: {"/Users/u/Library/Keychains", "/Users/u/Library/Mail", "/Users/u/Library/Messages",
			"/Users/u/Library/Safari", "/Users/u/Library/Calendars", "/Users/u/Library/Accounts",
			"/Users/u/Library/Cookies", "/Users/u/Library/Mobile Documents", "/Users/u/Library/CloudStorage",
			"/Users/u/Library/Application Support/MobileSync", "/Users/u/Library/Application Support/AddressBook",
			"/Users/u/Library/Containers", "/Users/u/Library/Group Containers",
			"/Users/u/Library/Caches/com.apple.Safari", "/Users/u/Library/Preferences/pnpm",
			"/Users/u/Library/Application Support/Google/Chrome", "/Users/u/Library/Application Support/Google/Chrome Beta",
			"/Users/u/Library/Application Support/Google/Chrome Dev", "/Users/u/Library/Application Support/Google/Chrome Canary",
			"/Users/u/Library/Application Support/Chromium", "/Users/u/Library/Application Support/Microsoft Edge",
			"/Users/u/Library/Application Support/BraveSoftware", "/Users/u/Library/Application Support/Vivaldi",
			"/Users/u/Library/Application Support/Firefox", "/Users/u/Library/Application Support/Code/User",
			"/Users/u/Library/Application Support/JetBrains", "/Users/u/Library/Application Support/Claude",
			"/Users/u/Library/Application Support/Cursor", "/Users/u/.vscode", "/Users/u/.vscode-shared",
			"/Users/u/.docker"},
		SetUserWork: {"/Users/u/Desktop", "/Users/u/Documents", "/Users/u/Pictures", "/Users/u/Music",
			"/Users/u/Movies"},
		SetReviewOnly: {"/Users/u/Library/Caches/pypoetry/virtualenvs"},
		SetOrphan: {"/Users/u/Library/Application Support", "/Users/u/Library/Caches", "/Users/u/Library/Logs",
			"/Users/u/Library/Saved Application State"},
		SetApps: {"/Applications", "/System/Applications", "/Users/u/Applications", "/opt/homebrew/Cellar",
			"/opt/homebrew/Caskroom", "/usr/local/Cellar", "/usr/local/Caskroom"},
		SetNoWalk: append([]string{"/Users/u/Library", "/Users/u/Applications"}, without(system, "/Users/u/Applications")...),
	})
	if l.Var("HOME") != "/Users/u" || l.Var("TMPDIR") != "/private/var/folders/zz/T" || l.Var("XDG_CACHE_HOME") != "" {
		t.Errorf("Vars = %v", l.Vars)
	}
	// Without TMPDIR the default is /tmp.
	in := Inputs{Getenv: func(n string) string {
		if n == "HOME" {
			return "/Users/u"
		}
		return ""
	}}
	if got := LayoutFor(Darwin, in).Folder(Temp); got != "/tmp" {
		t.Errorf("Temp without TMPDIR = %q", got)
	}
}

func without(list []string, drop string) []string {
	var out []string
	for _, s := range list {
		if s != drop {
			out = append(out, s)
		}
	}
	return out
}

var linuxSystem = []string{"/bin", "/boot", "/dev", "/etc", "/lib", "/lib32", "/lib64", "/libx32", "/opt", "/proc",
	"/root", "/run", "/sbin", "/snap", "/srv", "/sys", "/usr", "/var", "/nix", "/gnu", "/lost+found",
	"/home/u/.local/bin", "/home/u/.local/lib", "/home/u/.local/share/flatpak", "/home/u/.local/share/Trash",
	"/home/u/.cargo/bin", "/home/u/go/bin", "/home/u/.local/share/uv", "/home/u/.local/share/pypoetry"}

func TestLayoutLinux(t *testing.T) {
	l := LayoutFor(Linux, SampleInputs(Linux))
	checkFolders(t, l, map[Known]string{
		Home:      "/home/u",
		Desktop:   "/home/u/Desktop",
		Documents: "/home/u/Documents",
		Pictures:  "/home/u/Pictures",
		Music:     "/home/u/Music",
		Videos:    "/home/u/Videos",
		Downloads: "/home/u/Downloads",
		Cache:     "/home/u/.cache",
		Config:    "/home/u/.config",
		Data:      "/home/u/.local/share",
		State:     "/home/u/.local/state",
		Temp:      "/tmp",
		DataDir:   "/home/u/.local/share/ravager",
	})
	checkSets(t, l, map[Set][]string{
		SetRoots: {"/home/u", "/home/u/.cache", "/home/u/.config", "/home/u/.local/share", "/home/u/.local/state",
			"/home/u/.local", "/home/u/.var", "/home/u/.var/app", "/home/u/snap", "/home/u/Downloads", "/tmp",
			"/var/tmp", "/mnt", "/media"},
		SetSystem:  linuxSystem,
		SetAllowed: {"/var/tmp"},
		SetPrivate: {"/home/u/.local/share/keyrings", "/home/u/.local/share/kwalletd",
			"/home/u/.local/share/containers", "/home/u/.pki", "/home/u/.mozilla", "/home/u/.thunderbird",
			"/home/u/.config/google-chrome", "/home/u/.config/google-chrome-beta", "/home/u/.config/google-chrome-unstable",
			"/home/u/.config/google-chrome-canary", "/home/u/.config/google-chrome-for-testing",
			"/home/u/.config/chromium", "/home/u/.config/microsoft-edge", "/home/u/.config/BraveSoftware",
			"/home/u/.config/vivaldi", "/home/u/.config/Code/User", "/home/u/.config/JetBrains",
			"/home/u/.config/Cursor", "/home/u/.config/pypoetry", "/home/u/.config/containers",
			"/home/u/.config/docker", "/home/u/.config/gcloud", "/home/u/.local/share/JetBrains",
			"/home/u/.local/share/akonadi", "/home/u/.local/share/docker", "/home/u/.local/share/gnome-boxes",
			"/home/u/.local/share/libvirt", "/home/u/.local/share/Steam", "/home/u/.vscode", "/home/u/.vscode-shared",
			"/home/u/.docker", "/home/u/.wine", "/home/u/.steam"},
		SetUserWork: {"/home/u/Desktop", "/home/u/Documents", "/home/u/Pictures", "/home/u/Music",
			"/home/u/Videos", "/home/u/Templates", "/home/u/Public"},
		SetReviewOnly: {"/home/u/.cache/pypoetry/virtualenvs"},
		SetOrphan: {"/home/u/.config", "/home/u/.local/share", "/home/u/.cache", "/home/u/.local/state",
			"/home/u/.var/app", "/home/u/snap"},
		SetApps: {"/opt", "/snap", "/var/lib/flatpak/app", "/home/u/.local/share/flatpak/app",
			"/home/u/Applications"},
		SetNoWalk: append([]string{"/home/u/.cache", "/home/u/.config", "/home/u/.local/share",
			"/home/u/.local/state", "/home/u/.local", "/home/u/.var", "/home/u/snap"}, linuxSystem...),
	})
	want := map[string]string{"HOME": "/home/u", "XDG_CACHE_HOME": "/home/u/.cache", "XDG_CONFIG_HOME": "/home/u/.config",
		"XDG_DATA_HOME": "/home/u/.local/share", "XDG_STATE_HOME": "/home/u/.local/state", "TMPDIR": "/tmp"}
	if !reflect.DeepEqual(l.Vars, want) {
		t.Errorf("Vars = %v", l.Vars)
	}
	if l.Var("PATH") != "" {
		t.Error("PATH is not a rule variable")
	}
}

// linuxIn gives the inputs of Linux with more variables and a user-dirs.dirs text.
func linuxIn(vars map[string]string, dirs string) Inputs {
	all := map[string]string{"HOME": "/home/u"}
	for k, v := range vars {
		all[k] = v
	}
	return Inputs{Getenv: func(n string) string { return all[n] }, UserDirs: dirs}
}

func TestLayoutLinuxXDG(t *testing.T) {
	l := LayoutFor(Linux, linuxIn(map[string]string{
		"XDG_CACHE_HOME":  "/srv/cache/",
		"XDG_DATA_HOME":   "rel/data", // relative: the default applies
		"XDG_CONFIG_HOME": "",
		"TMPDIR":          "/scratch",
	}, DefaultUserDirs))
	if l.Folder(Cache) != "/srv/cache" || l.Var("XDG_CACHE_HOME") != "/srv/cache" {
		t.Errorf("Cache = %q", l.Folder(Cache))
	}
	if l.Folder(Data) != "/home/u/.local/share" || l.Var("XDG_DATA_HOME") != "/home/u/.local/share" {
		t.Errorf("Data = %q", l.Folder(Data))
	}
	if l.Folder(Config) != "/home/u/.config" {
		t.Errorf("Config = %q", l.Folder(Config))
	}
	if l.Folder(Temp) != "/scratch" || l.Var("TMPDIR") != "/scratch" {
		t.Errorf("Temp = %q", l.Folder(Temp))
	}
	if got := l.Set(SetReviewOnly); !reflect.DeepEqual(got, []string{"/srv/cache/pypoetry/virtualenvs"}) {
		t.Errorf("review_only = %q", got)
	}
	roots := l.Set(SetRoots)
	if !contains(roots, "/srv/cache") || !contains(roots, "/scratch") || !contains(roots, "/tmp") {
		t.Errorf("roots = %q", roots)
	}
}

func TestLayoutLinuxUserDirs(t *testing.T) {
	dirs := `# moved
XDG_DESKTOP_DIR="$HOME/"
XDG_DOWNLOAD_DIR="$HOME/Incoming/dl"
XDG_DOCUMENTS_DIR="/data/docs"
XDG_MUSIC_DIR="Music"
XDG_PICTURES_DIR="/home/u"
`
	l := LayoutFor(Linux, linuxIn(nil, dirs))
	if l.Folder(Desktop) != "" {
		t.Errorf("Desktop = %q, want empty ($HOME/ means not set)", l.Folder(Desktop))
	}
	if l.Folder(Downloads) != "/home/u/Incoming/dl" {
		t.Errorf("Downloads = %q", l.Folder(Downloads))
	}
	if l.Folder(Documents) != "/data/docs" || l.Folder(Music) != "" || l.Folder(Pictures) != "" {
		t.Errorf("Documents %q, Music %q, Pictures %q", l.Folder(Documents), l.Folder(Music), l.Folder(Pictures))
	}
	if got := l.Set(SetUserWork); !reflect.DeepEqual(got, []string{"/data/docs"}) {
		t.Errorf("user_work = %q", got)
	}
	if !contains(l.Set(SetRoots), "/home/u/Incoming/dl") || contains(l.Set(SetRoots), "/home/u/Downloads") {
		t.Errorf("roots = %q", l.Set(SetRoots))
	}

	// A missing file: only downloads gets its default.
	l = LayoutFor(Linux, linuxIn(nil, ""))
	if l.Folder(Downloads) != "/home/u/Downloads" {
		t.Errorf("Downloads without the file = %q", l.Folder(Downloads))
	}
	for _, k := range UserWork {
		if l.Folder(k) != "" {
			t.Errorf("%s without the file = %q", k, l.Folder(k))
		}
	}
	if got := l.Set(SetUserWork); len(got) != 0 {
		t.Errorf("user_work without the file = %q", got)
	}

	// Downloads set to the home folder itself is not set: no downloads folder.
	l = LayoutFor(Linux, linuxIn(nil, `XDG_DOWNLOAD_DIR="$HOME"`))
	if l.Folder(Downloads) != "" {
		t.Errorf("Downloads = %q, want empty", l.Folder(Downloads))
	}
}

func TestLayoutRoot(t *testing.T) {
	in := SampleInputs(Linux)
	in.Root = "/fx/"
	l := LayoutFor(Linux, in)
	if l.Folder(Temp) != "/fx/tmp" {
		t.Errorf("Temp = %q", l.Folder(Temp))
	}
	sys := l.Set(SetSystem)
	if !contains(sys, "/fx/usr") || contains(sys, "/usr") || !contains(sys, "/home/u/.local/bin") {
		t.Errorf("system = %q", sys)
	}
	in = SampleInputs(Darwin)
	in.Root = "/fx"
	if got := LayoutFor(Darwin, in).Set(SetApps); got[0] != "/fx/Applications" || got[2] != "/Users/u/Applications" {
		t.Errorf("apps = %q", got)
	}
}

func TestLayoutNoHome(t *testing.T) {
	for _, os := range []OS{Darwin, Linux} {
		l := LayoutFor(os, Inputs{Getenv: func(n string) string {
			if n == "HOME" {
				return "relative/home"
			}
			return ""
		}})
		if l.Folder(Home) != "" || l.Folder(Cache) != "" || l.Folder(DataDir) != "" {
			t.Errorf("%s: a relative HOME gives folders: %v", os, l.Folders)
		}
		for _, s := range AllSets {
			for _, p := range l.Set(s) {
				if !strings.HasPrefix(p, "/") {
					t.Errorf("%s set %s has %q", os, s, p)
				}
			}
		}
	}
}

func TestParseUserDirs(t *testing.T) {
	text := `# comment
XDG_DESKTOP_DIR="$HOME/Desktop"
  XDG_DOWNLOAD_DIR = "$HOME/My \"Down\" loads/"
XDG_TEMPLATES_DIR="$HOME"
XDG_PUBLICSHARE_DIR="$HOME/"
XDG_DOCUMENTS_DIR="/abs/docs"
XDG_MUSIC_DIR="relative/music"
XDG_PICTURES_DIR="$HOMEpics"
XDG_VIDEOS_DIR="$HOME/a/../v"
OTHER="$HOME/x"
not a line
`
	got := ParseUserDirs(text, "/home/u")
	want := map[string]string{
		"XDG_DESKTOP_DIR":     "/home/u/Desktop",
		"XDG_DOWNLOAD_DIR":    `/home/u/My "Down" loads`,
		"XDG_TEMPLATES_DIR":   "",
		"XDG_PUBLICSHARE_DIR": "",
		"XDG_DOCUMENTS_DIR":   "/abs/docs",
		"XDG_VIDEOS_DIR":      "/home/u/v",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ParseUserDirs =\n  %q\nwant\n  %q", got, want)
	}
	if got := ParseUserDirs(`XDG_DESKTOP_DIR="$HOME/Desktop"`, ""); len(got) != 0 {
		t.Errorf("without home = %q", got)
	}
	if got := ParseUserDirs("", "/home/u"); len(got) != 0 {
		t.Errorf("empty = %q", got)
	}
}

func TestSampleInputs(t *testing.T) {
	if SampleInputs(Windows).Getenv("localappdata") != `C:\Users\u\AppData\Local` {
		t.Error("Windows variables are not case sensitive")
	}
	if SampleInputs(Linux).Getenv("XDG_CACHE_HOME") != "" || SampleInputs(Linux).UserDirs != DefaultUserDirs {
		t.Error("Linux sample")
	}
	if SampleInputs(Darwin).Getenv("TMPDIR") != "/private/var/folders/zz/T" {
		t.Error("macOS sample")
	}
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// dataDirCases are the systems with an absolute value, a relative value and a default of RAVAGER_DATA_DIR.
var dataDirCases = []struct {
	os       OS
	root     string
	abs      string
	wantAbs  string
	relative string
}{
	{Windows, `C:\fx`, `D:\Data\..\Rav\`, `D:\Rav`, `rav\data`},
	{Darwin, "/fx", "/ovr/data/../rav/", "/ovr/rav", "rav/data"},
	{Linux, "/fx", "/ovr/data/../rav/", "/ovr/rav", "rav/data"},
}

func TestDataDirVar(t *testing.T) {
	for _, c := range dataDirCases {
		t.Run(string(c.os), func(t *testing.T) {
			f := NewFakeOS(c.os, c.root)
			def := f.Folder(DataDir)
			if def == "" {
				t.Fatal("no default data folder")
			}
			if err := CheckDataDirVar(f); err != nil {
				t.Fatalf("not set: %v", err)
			}
			// An absolute value replaces the folder, and the layout cleans it.
			f.SetVar(DataDirVar, c.abs)
			if got := f.Folder(DataDir); got != c.wantAbs {
				t.Errorf("absolute: %q, want %q", got, c.wantAbs)
			}
			if err := CheckDataDirVar(f); err != nil {
				t.Errorf("absolute: %v", err)
			}
			// A relative value is an error. The folder stays the default: there is no fall back to use.
			f.SetVar(DataDirVar, c.relative)
			if err := CheckDataDirVar(f); err == nil || !strings.Contains(err.Error(), DataDirVar) {
				t.Errorf("relative: %v", err)
			}
			if got := f.Folder(DataDir); got != def {
				t.Errorf("relative: %q, want the default %q", got, def)
			}
			// An empty value is not set.
			f.SetVar(DataDirVar, "")
			if err := CheckDataDirVar(f); err != nil || f.Folder(DataDir) != def {
				t.Errorf("empty: %v %q", err, f.Folder(DataDir))
			}
			// LayoutFor gives the same result as the fake.
			l := LayoutFor(c.os, Inputs{Getenv: func(n string) string {
				if n == DataDirVar {
					return c.abs
				}
				return ""
			}})
			if got := l.Folder(DataDir); got != c.wantAbs {
				t.Errorf("LayoutFor: %q, want %q", got, c.wantAbs)
			}
		})
	}
}
