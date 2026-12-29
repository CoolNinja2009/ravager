package env

import (
	"fmt"
	"strings"
)

// Set names a group of folders that the engine and the guard read (DESIGN.md section 13.4).
type Set string

// The folder sets.
const (
	// SetRoots are Protected themselves (root). Their entries can be candidates.
	SetRoots Set = "roots"
	// SetSystem are Protected with all that they hold (system).
	SetSystem Set = "system"
	// SetAllowed are exceptions inside a system folder: the system rule does not protect them.
	SetAllowed Set = "allowed"
	// SetPrivate hold the private data of the user. They are Protected with all that they hold (secret).
	SetPrivate Set = "private"
	// SetUserWork hold the work of the user (user_work).
	SetUserWork Set = "user_work"
	// SetReviewOnly can give only review candidates.
	SetReviewOnly Set = "review_only"
	// SetOrphan are the folders whose direct sub folders the orphan detector reads.
	SetOrphan Set = "orphan"
	// SetApps are the folders whose sub folders (and the folders one level below) name installed apps.
	SetApps Set = "apps"
	// SetNoWalk are the folders that the project search without paths does not enter.
	SetNoWalk Set = "no_walk"
	// SetSteam are the library folders of Steam (Windows). A path can have a wildcard in a segment: such a path is a
	// place to look for a library, because Ravager does not read the file libraryfolders.vdf.
	SetSteam Set = "steam"
)

// AllSets lists each folder set.
var AllSets = []Set{SetRoots, SetSystem, SetAllowed, SetPrivate, SetUserWork, SetReviewOnly, SetOrphan, SetApps, SetNoWalk, SetSteam}

// DefaultUserDirs is the text of a user-dirs.dirs file of Linux with the default folders.
const DefaultUserDirs = `# This file is written by xdg-user-dirs-update
XDG_DESKTOP_DIR="$HOME/Desktop"
XDG_DOWNLOAD_DIR="$HOME/Downloads"
XDG_TEMPLATES_DIR="$HOME/Templates"
XDG_PUBLICSHARE_DIR="$HOME/Public"
XDG_DOCUMENTS_DIR="$HOME/Documents"
XDG_MUSIC_DIR="$HOME/Music"
XDG_PICTURES_DIR="$HOME/Pictures"
XDG_VIDEOS_DIR="$HOME/Videos"
`

// Layout is the folder layout of one system: the known folders, the folder sets and the rule variables.
type Layout struct {
	// OS is the system of the layout.
	OS OS
	// Folders has the known folders. A folder that the system does not have is missing or empty.
	Folders map[Known]string
	// Sets has the folder sets. A set has no empty path and no two paths with the same key.
	Sets map[Set][]string
	// Vars has the rule variables of macOS and Linux. It is nil on Windows, where each variable of the
	// process is a rule variable.
	Vars map[string]string
}

// Folder returns a known folder, or an empty text.
func (l Layout) Folder(k Known) string { return l.Folders[k] }

// Set returns a copy of a folder set.
func (l Layout) Set(s Set) []string { return append([]string(nil), l.Sets[s]...) }

// Var returns the value of a rule variable of macOS or Linux, or an empty text.
func (l Layout) Var(name string) string { return l.Vars[name] }

// resolve returns a copy of the layout with each path changed by fn. Two paths of a set that have the same key
// after the change stay one path.
func (l Layout) resolve(fn func(string) string) Layout {
	st := StyleOf(l.OS)
	out := Layout{OS: l.OS, Folders: map[Known]string{}, Sets: map[Set][]string{}}
	for k, p := range l.Folders {
		if p != "" {
			p = fn(p)
		}
		out.Folders[k] = p
	}
	for s, ps := range l.Sets {
		var list []string
		for _, p := range ps {
			list = addUnique(st, list, fn(p))
		}
		out.Sets[s] = list
	}
	if l.Vars != nil {
		out.Vars = map[string]string{}
		for n, p := range l.Vars {
			if p != "" {
				p = fn(p)
			}
			out.Vars[n] = p
		}
	}
	return out
}

func addUnique(st Style, list []string, p string) []string {
	if p == "" {
		return list
	}
	k := st.Key(p)
	for _, q := range list {
		if st.Key(q) == k {
			return list
		}
	}
	return append(list, p)
}

// Inputs are the facts of a system that LayoutFor needs.
type Inputs struct {
	// Getenv gives the variables of the process. Nil means no variable.
	Getenv func(string) string
	// UserDirs is the text of the file user-dirs.dirs (Linux). An empty text means that the file is missing.
	UserDirs string
	// Known gives the answer of Windows for a known folder. It can be nil. An empty answer falls back to the
	// variables.
	Known func(Known) string
	// Steam is the folder of Steam from the registry (Windows), or an empty text.
	Steam string
	// Drives are the roots of the fixed drives (Windows), for the search for Steam libraries.
	Drives []string
	// Root is a prefix for the absolute system folders (for example /usr) of macOS and Linux. Tests use it.
	// It is empty in production.
	Root string
}

// LayoutFor gives the folder layout of a system from its inputs, as the tables of DESIGN.md section 13.4 tell.
// It is a pure function: it does not read the disk. It builds the paths in the style of the system, so it works
// for each system on each host. A system that is not windows or darwin gets the layout of linux.
func LayoutFor(os OS, in Inputs) Layout {
	if in.Getenv == nil {
		in.Getenv = func(string) string { return "" }
	}
	switch os {
	case Windows:
		return windowsLayout(in)
	case Darwin:
		return darwinLayout(in)
	}
	return linuxLayout(in)
}

type layoutBuilder struct {
	st Style
	in Inputs
	l  Layout
}

func newBuilder(os OS, in Inputs) *layoutBuilder {
	return &layoutBuilder{st: StyleOf(os), in: in,
		l: Layout{OS: os, Folders: map[Known]string{}, Sets: map[Set][]string{}}}
}

// add puts paths in a set. It skips an empty path and a path that the set has.
func (b *layoutBuilder) add(s Set, paths ...string) {
	for _, p := range paths {
		b.l.Sets[s] = addUnique(b.st, b.l.Sets[s], p)
	}
}

// under joins a folder and a relative path, and cleans the result. An empty folder gives an empty text.
func (b *layoutBuilder) under(base, rel string) string {
	if base == "" {
		return ""
	}
	return b.st.Clean(base + "/" + rel)
}

// sys gives an absolute system folder below the root of the inputs.
func (b *layoutBuilder) sys(p string) string {
	if b.in.Root == "" {
		return p
	}
	return b.st.Clean(strings.TrimRight(b.in.Root, "/") + p)
}

// absVar gives a variable when it is an absolute path, else the default.
func (b *layoutBuilder) absVar(name, def string) string {
	if v := b.in.Getenv(name); v != "" && b.st.IsAbs(v) {
		return b.st.Clean(v)
	}
	return def
}

// DataDirVar is the variable that replaces the data folder of Ravager (feedback.jsonl and rules.d).
const DataDirVar = "RAVAGER_DATA_DIR"

// dataDir gives the data folder: the value of RAVAGER_DATA_DIR when it is an absolute path (cleaned), else the
// default. A value that is not absolute is an error for the commands (CheckDataDirVar), not a fall back.
func (b *layoutBuilder) dataDir(def string) string { return b.absVar(DataDirVar, def) }

// CheckDataDirVar gives an error when RAVAGER_DATA_DIR is set but is not an absolute path for the path style of
// the system of the environment. An empty value means that the variable is not set.
func CheckDataDirVar(e Env) error {
	v := e.Getenv(DataDirVar)
	if v == "" || StyleOf(e.OS()).IsAbs(v) {
		return nil
	}
	return fmt.Errorf("%s is %q. It must be an absolute path. Ravager does not use the default data folder instead", DataDirVar, v)
}

// dirVar gives a variable that names a base folder (a cache, config, data, state or temporary folder). The value
// is not valid when it is relative, when it is the root, when it is the home folder, or when it holds the home
// folder. The orphan detector reads the direct sub folders of these folders, so it must never read the sub
// folders of the home folder as app folders. Then the default applies.
func (b *layoutBuilder) dirVar(name, def, home string) string {
	v := b.absVar(name, "")
	if v == "" || b.st.IsRoot(v) {
		return def
	}
	if home != "" && b.st.Within(home, v) {
		return def
	}
	return v
}

// windowsLayout gives the same folders as version 1: the answer of the system, else the variables.
func windowsLayout(in Inputs) Layout {
	b := newBuilder(Windows, in)
	getenv := in.Getenv
	home := getenv("USERPROFILE")
	join := func(base, name string) string {
		if base == "" {
			return ""
		}
		return base + `\` + name
	}
	fallback := map[Known]string{
		Home:            home,
		Desktop:         join(home, "Desktop"),
		Documents:       join(home, "Documents"),
		Pictures:        join(home, "Pictures"),
		Music:           join(home, "Music"),
		Videos:          join(home, "Videos"),
		Downloads:       join(home, "Downloads"),
		LocalLow:        join(home, `AppData\LocalLow`),
		LocalAppData:    getenv("LOCALAPPDATA"),
		AppData:         getenv("APPDATA"),
		ProgramData:     getenv("PROGRAMDATA"),
		ProgramFiles:    getenv("PROGRAMFILES"),
		ProgramFilesX86: getenv("PROGRAMFILES(X86)"),
		SystemRoot:      getenv("SYSTEMROOT"),
		Temp:            getenv("TEMP"),
	}
	f := b.l.Folders
	for k, v := range fallback {
		if in.Known != nil {
			if p := in.Known(k); p != "" {
				v = p
			}
		}
		f[k] = v
	}
	f[DataDir] = b.dataDir(join(f[LocalAppData], "Ravager"))

	b.add(SetRoots, f[Home], f[AppData], f[LocalAppData], f[ProgramData], f[Downloads], f[LocalLow])
	b.add(SetSystem, f[SystemRoot], f[ProgramFiles], f[ProgramFilesX86])
	b.add(SetUserWork, f[Desktop], f[Documents], f[Pictures], f[Music], f[Videos])
	b.add(SetReviewOnly, join(f[LocalAppData], `pypoetry\Cache\virtualenvs`))
	b.add(SetOrphan, f[AppData], f[LocalAppData], f[LocalLow])
	b.add(SetApps, f[ProgramFiles], f[ProgramFilesX86], join(f[LocalAppData], "Programs"))
	b.add(SetNoWalk, f[AppData], f[LocalAppData], f[ProgramFiles], f[ProgramFilesX86], f[ProgramData], f[SystemRoot])
	b.steam()
	return b.l
}

// steam fills the library folders of Steam: the folder of the registry, the default folder, and each folder one or
// two levels below a fixed drive (D:\SteamLibrary, D:\Games\Steam). The caches of a library in Program Files are the
// only exceptions of that folder. The installed games stay Protected there.
func (b *layoutBuilder) steam() {
	f := b.l.Folders
	var libs []string
	if s := b.in.Steam; s != "" {
		if s = b.st.Clean(strings.ReplaceAll(s, "/", `\`)); b.st.IsAbs(s) && !b.st.IsRoot(s) && !HasWild(s) {
			libs = append(libs, s)
		}
	}
	if p := f[ProgramFilesX86]; p != "" {
		libs = append(libs, p+`\Steam`)
	}
	for _, s := range libs {
		b.add(SetSteam, s)
		b.add(SetAllowed, s+`\steamapps\shadercache`, s+`\steamapps\downloading`)
	}
	for _, d := range b.in.Drives {
		d = strings.TrimRight(d, `\`)
		b.add(SetSteam, d+`\*`, d+`\*\*`)
	}
}

// home gives $HOME when it is an absolute path, else an empty text.
func (b *layoutBuilder) home() string { return b.absVar("HOME", "") }

func darwinLayout(in Inputs) Layout {
	b := newBuilder(Darwin, in)
	home := b.home()
	lib := b.under(home, "Library")
	f := b.l.Folders
	f[Home] = home
	f[Desktop] = b.under(home, "Desktop")
	f[Documents] = b.under(home, "Documents")
	f[Pictures] = b.under(home, "Pictures")
	f[Music] = b.under(home, "Music")
	f[Videos] = b.under(home, "Movies")
	f[Downloads] = b.under(home, "Downloads")
	f[Cache] = b.under(lib, "Caches")
	f[Config] = b.under(lib, "Preferences")
	f[Data] = b.under(lib, "Application Support")
	f[Temp] = b.dirVar("TMPDIR", b.sys("/tmp"), home)
	f[DataDir] = b.dataDir(b.under(f[Data], "Ravager"))

	b.add(SetRoots, home, lib, f[Cache], f[Data], f[Config], b.under(lib, "Logs"), b.under(lib, "Developer"),
		b.under(lib, "Containers"), b.under(lib, "Group Containers"), b.under(lib, "Saved Application State"),
		f[Downloads], f[Temp], b.sys("/private/tmp"), b.sys("/Volumes"), b.sys("/tmp"))
	b.add(SetSystem, b.sys("/System"), b.sys("/Library"), b.sys("/Applications"), b.sys("/usr"), b.sys("/bin"),
		b.sys("/sbin"), b.sys("/opt"), b.sys("/cores"), b.sys("/private"), b.under(home, "Applications"),
		b.under(home, ".Trash"))
	// /var and /etc are links to folders in /private. A path that uses the link name is Protected too. The
	// folders for installed programs of language tools hold programs that the user installed.
	b.add(SetSystem, b.sys("/var"), b.sys("/etc"), b.under(home, ".cargo/bin"), b.under(home, "go/bin"),
		b.under(home, ".local/share/uv"))
	// The temporary folder is an exception inside /private only when it is below the folders of the system for
	// temporary files. A wrong TMPDIR (for example /usr) must not take the protection from a system folder.
	if st := b.st; st.Strictly(f[Temp], b.sys("/var/folders")) || st.Strictly(f[Temp], b.sys("/private/var/folders")) {
		b.add(SetAllowed, f[Temp])
	}
	b.add(SetAllowed, b.sys("/private/tmp"))
	for _, n := range []string{"Keychains", "Mail", "Messages", "Safari", "Calendars", "Accounts", "Cookies",
		"Mobile Documents", "CloudStorage"} {
		b.add(SetPrivate, b.under(lib, n))
	}
	b.add(SetPrivate, b.under(f[Data], "MobileSync"), b.under(f[Data], "AddressBook"))
	// More private data (docs/research-macos.md section 8 and the entries for internal/protect). The folders of
	// sandboxed apps hold the data of the user. A browser profile, the user data of an editor and the settings of
	// a tool can hold logins. Some of these paths are not confirmed. A wrong path here only protects more.
	b.add(SetPrivate, b.under(lib, "Containers"), b.under(lib, "Group Containers"), b.under(f[Cache], "com.apple.Safari"),
		b.under(f[Config], "pnpm"))
	for _, rel := range []string{"Google/Chrome", "Google/Chrome Beta", "Google/Chrome Dev", "Google/Chrome Canary",
		"Chromium", "Microsoft Edge", "BraveSoftware", "Vivaldi", "Firefox", "Code/User", "JetBrains", "Claude", "Cursor"} {
		b.add(SetPrivate, b.under(f[Data], rel))
	}
	b.add(SetPrivate, b.under(home, ".vscode"), b.under(home, ".vscode-shared"), b.under(home, ".docker"))
	b.add(SetUserWork, f[Desktop], f[Documents], f[Pictures], f[Music], f[Videos])
	b.add(SetReviewOnly, b.under(f[Cache], "pypoetry/virtualenvs"))
	b.add(SetOrphan, f[Data], f[Cache], b.under(lib, "Logs"), b.under(lib, "Saved Application State"))
	b.add(SetApps, b.sys("/Applications"), b.sys("/System/Applications"), b.under(home, "Applications"),
		b.sys("/opt/homebrew/Cellar"), b.sys("/opt/homebrew/Caskroom"), b.sys("/usr/local/Cellar"),
		b.sys("/usr/local/Caskroom"))
	b.add(SetNoWalk, lib, b.under(home, "Applications"))
	b.add(SetNoWalk, b.l.Sets[SetSystem]...)
	b.l.Vars = map[string]string{"HOME": home, "TMPDIR": f[Temp]}
	return b.l
}

// linuxUserWork lists the names of user-dirs.dirs that hold the work of the user.
var linuxUserWork = []string{"XDG_DESKTOP_DIR", "XDG_DOCUMENTS_DIR", "XDG_PICTURES_DIR", "XDG_MUSIC_DIR",
	"XDG_VIDEOS_DIR", "XDG_TEMPLATES_DIR", "XDG_PUBLICSHARE_DIR"}

func linuxLayout(in Inputs) Layout {
	b := newBuilder(Linux, in)
	home := b.home()
	f := b.l.Folders
	f[Home] = home
	f[Cache] = b.dirVar("XDG_CACHE_HOME", b.under(home, ".cache"), home)
	f[Config] = b.dirVar("XDG_CONFIG_HOME", b.under(home, ".config"), home)
	f[Data] = b.dirVar("XDG_DATA_HOME", b.under(home, ".local/share"), home)
	f[State] = b.dirVar("XDG_STATE_HOME", b.under(home, ".local/state"), home)
	f[Temp] = b.dirVar("TMPDIR", b.sys("/tmp"), home)
	f[DataDir] = b.dataDir(b.under(f[Data], "ravager"))

	dirs := ParseUserDirs(in.UserDirs, home)
	f[Desktop] = dirs["XDG_DESKTOP_DIR"]
	f[Documents] = dirs["XDG_DOCUMENTS_DIR"]
	f[Pictures] = dirs["XDG_PICTURES_DIR"]
	f[Music] = dirs["XDG_MUSIC_DIR"]
	f[Videos] = dirs["XDG_VIDEOS_DIR"]
	if d, ok := dirs["XDG_DOWNLOAD_DIR"]; ok {
		f[Downloads] = d
	} else {
		f[Downloads] = b.under(home, "Downloads")
	}

	local := b.under(home, ".local")
	vr := b.under(home, ".var")
	snap := b.under(home, "snap")
	b.add(SetRoots, home, f[Cache], f[Config], f[Data], f[State], local, vr, b.under(vr, "app"), snap,
		f[Downloads], f[Temp], b.sys("/tmp"), b.sys("/var/tmp"), b.sys("/mnt"), b.sys("/media"))
	for _, p := range []string{"/bin", "/boot", "/dev", "/etc", "/lib", "/lib32", "/lib64", "/libx32", "/opt",
		"/proc", "/root", "/run", "/sbin", "/snap", "/srv", "/sys", "/usr", "/var", "/nix", "/gnu", "/lost+found"} {
		b.add(SetSystem, b.sys(p))
	}
	b.add(SetSystem, b.under(local, "bin"), b.under(local, "lib"), b.under(f[Data], "flatpak"),
		b.under(f[Data], "Trash"))
	b.add(SetAllowed, b.sys("/var/tmp"))
	// Some systems have the home folder below /var/home (and /home is a link to it). /var is a system folder,
	// so the home folder is an exception.
	if home != "" && b.st.Strictly(home, b.sys("/var/home")) {
		b.add(SetAllowed, home)
	}
	b.add(SetPrivate, b.under(f[Data], "keyrings"), b.under(f[Data], "kwalletd"), b.under(f[Data], "containers"),
		b.under(home, ".pki"), b.under(home, ".mozilla"), b.under(home, ".thunderbird"))
	// More private data (docs/research-linux.md section 8). The profile folders of the Chromium browsers are
	// confirmed. The other paths are not confirmed. A wrong path here only protects more.
	for _, rel := range []string{"google-chrome", "google-chrome-beta", "google-chrome-unstable",
		"google-chrome-canary", "google-chrome-for-testing", "chromium", "microsoft-edge", "BraveSoftware", "vivaldi",
		"Code/User", "JetBrains", "Cursor", "pypoetry", "containers", "docker", "gcloud"} {
		b.add(SetPrivate, b.under(f[Config], rel))
	}
	for _, rel := range []string{"JetBrains", "akonadi", "docker", "gnome-boxes", "libvirt", "Steam"} {
		b.add(SetPrivate, b.under(f[Data], rel))
	}
	b.add(SetPrivate, b.under(home, ".vscode"), b.under(home, ".vscode-shared"), b.under(home, ".docker"),
		b.under(home, ".wine"), b.under(home, ".steam"))
	// Programs that the user installed with a language tool. A path of the default place is Protected too when
	// the XDG variable moves the data folder.
	b.add(SetSystem, b.under(home, ".cargo/bin"), b.under(home, "go/bin"), b.under(f[Data], "uv"),
		b.under(home, ".local/share/uv"), b.under(f[Data], "pypoetry"), b.under(home, ".local/share/pypoetry"))
	for _, n := range linuxUserWork {
		if d := dirs[n]; d != "" && d != home {
			b.add(SetUserWork, d)
		}
	}
	b.add(SetReviewOnly, b.under(f[Cache], "pypoetry/virtualenvs"))
	b.add(SetOrphan, f[Config], f[Data], f[Cache], f[State], b.under(vr, "app"), snap)
	b.add(SetApps, b.sys("/opt"), b.sys("/snap"), b.sys("/var/lib/flatpak/app"), b.under(f[Data], "flatpak/app"),
		b.under(home, "Applications"))
	b.add(SetNoWalk, f[Cache], f[Config], f[Data], f[State], local, vr, snap)
	b.add(SetNoWalk, b.l.Sets[SetSystem]...)
	b.l.Vars = map[string]string{"HOME": home, "XDG_CACHE_HOME": f[Cache], "XDG_CONFIG_HOME": f[Config],
		"XDG_DATA_HOME": f[Data], "XDG_STATE_HOME": f[State], "TMPDIR": f[Temp]}
	return b.l
}

// ParseUserDirs reads the text of the Linux file user-dirs.dirs. A line has the form XDG_NAME_DIR="$HOME/path"
// or XDG_NAME_DIR="/path". The keys of the result are the names (for example XDG_DOWNLOAD_DIR), and the values
// are cleaned absolute paths. A value that is the home folder itself means "not set": the result has the name
// with an empty value. A relative value, a comment (#) and a line that is not valid give no entry. home must be
// an absolute path; when it is empty, a value with $HOME gives no entry.
func ParseUserDirs(text, home string) map[string]string {
	st := StyleOf(Linux)
	out := map[string]string{}
	if home != "" {
		home = st.Clean(home)
	}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		name, val, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		name = strings.TrimSpace(name)
		if !strings.HasPrefix(name, "XDG_") || !strings.HasSuffix(name, "_DIR") || len(name) <= len("XDG__DIR") {
			continue
		}
		val = unquoteShell(strings.TrimSpace(val))
		var p string
		switch {
		case strings.HasPrefix(val, "$HOME"):
			rest := val[len("$HOME"):]
			if home == "" || (rest != "" && rest[0] != '/') {
				continue
			}
			p = st.Clean(home + rest)
		case strings.HasPrefix(val, "/"):
			p = st.Clean(val)
		default:
			continue
		}
		if p == home {
			p = ""
		}
		out[name] = p
	}
	return out
}

// unquoteShell removes the double quotes around a value and the backslash before an escaped character.
func unquoteShell(v string) string {
	if len(v) >= 2 && v[0] == '"' && v[len(v)-1] == '"' {
		v = v[1 : len(v)-1]
	}
	if !strings.Contains(v, `\`) {
		return v
	}
	var sb strings.Builder
	for i := 0; i < len(v); i++ {
		if v[i] == '\\' && i+1 < len(v) {
			i++
		}
		sb.WriteByte(v[i])
	}
	return sb.String()
}

// SampleInputs gives fixed fake inputs of a system. The pack loader uses them to check the paths of a system
// that is not the host. Windows: the profile C:\Users\u and the usual variables. macOS: HOME=/Users/u and
// TMPDIR=/private/var/folders/zz/T. Linux: HOME=/home/u, no XDG variable, and the default user-dirs.dirs.
func SampleInputs(os OS) Inputs {
	var vars map[string]string
	var dirs string
	switch os {
	case Windows:
		home := `C:\Users\u`
		vars = map[string]string{
			"USERPROFILE":       home,
			"HOMEDRIVE":         "C:",
			"HOMEPATH":          `\Users\u`,
			"LOCALAPPDATA":      home + `\AppData\Local`,
			"APPDATA":           home + `\AppData\Roaming`,
			"PROGRAMDATA":       `C:\ProgramData`,
			"PROGRAMFILES":      `C:\Program Files`,
			"PROGRAMFILES(X86)": `C:\Program Files (x86)`,
			"SYSTEMROOT":        `C:\Windows`,
			"WINDIR":            `C:\Windows`,
			"TEMP":              home + `\AppData\Local\Temp`,
			"TMP":               home + `\AppData\Local\Temp`,
		}
		return Inputs{Getenv: func(n string) string { return vars[strings.ToUpper(n)] }}
	case Darwin:
		vars = map[string]string{"HOME": "/Users/u", "TMPDIR": "/private/var/folders/zz/T"}
	default:
		vars = map[string]string{"HOME": "/home/u"}
		dirs = DefaultUserDirs
	}
	return Inputs{Getenv: func(n string) string { return vars[n] }, UserDirs: dirs}
}
