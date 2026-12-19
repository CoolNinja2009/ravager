package detect

import (
	"path/filepath"
	"strings"
	"unicode"

	"ravager/internal/env"
)

// The ids of the built-in detectors (they are not in the rule pack).
const (
	OrphanID    = "orphan"        // folders that an uninstalled app left (category orphan)
	StaleID     = "stale"         // large entries of Downloads that nobody used (category stale)
	InstallerID = "old-installer" // installers in Downloads of apps that are installed (category leftover)
)

// The defaults of the thresholds.
const (
	DefaultOrphanDays   = 180
	DefaultStaleDays    = 180
	DefaultStaleMinSize = 100 << 20
	InstallerMinSize    = 1 << 20
	InstallerDays       = 30
)

// Thresholds are the limits of the built-in detectors. A zero value takes the default.
type Thresholds struct {
	OrphanDays   int
	StaleDays    int
	StaleMinSize int64
}

// WithDefaults fills the zero values.
func (t Thresholds) WithDefaults() Thresholds {
	if t.OrphanDays <= 0 {
		t.OrphanDays = DefaultOrphanDays
	}
	if t.StaleDays <= 0 {
		t.StaleDays = DefaultStaleDays
	}
	if t.StaleMinSize <= 0 {
		t.StaleMinSize = DefaultStaleMinSize
	}
	return t
}

// The skip list of the orphan detector: folders in %APPDATA%, %LOCALAPPDATA% and LocalLow that Windows or many
// apps together own. Such a folder is never an orphan. The names are in lower case.
var systemExact = map[string]bool{
	// Folders of Windows itself (a clean Windows 11 has them).
	"packages": true, "temp": true, "programs": true, "virtualstore": true, "connecteddevicesplatform": true,
	"comms": true, "publishers": true, "peerdistrepub": true, "placeholdertilelogofolder": true,
	"crashdumps": true, "d3dscache": true, "history": true, "temporary internet files": true,
	"application data": true, "toastnotificationmanagercompat": true, "assembly": true, "speech": true,
	"narrator": true, "voiceaccess": true, "identities": true, "sun": true, "macromedia": true,
	// Folders that installers and frameworks share between many apps.
	"package cache": true, "squirreltemp": true, "downloaded installations": true, "cef": true,
	"electron": true, "fontconfig": true, "gtk-3.0": true, "defaultcompany": true, "cache": true,
	// Drivers: a driver often has no Uninstall entry with the name of the vendor folder.
	"amd": true, "intel": true, "nvidia": true, "nvidia corporation": true, "realtek": true,
	// Developer tools that another tool installs (no Uninstall entry), with settings or installed packages.
	"npm": true, "pnpm": true, "python": true, "pip": true, "uv": true, "go": true, "nuget": true,
	"conda": true, "pypoetry": true, "yarn": true, "deno": true, "jupyter": true,
}

// Names that start with these prefixes belong to Windows.
var systemPrefix = []string{"microsoft", "windows"}

// IsSystemFolder tells if a folder name is on the skip list of the orphan detector.
func IsSystemFolder(name string) bool {
	n := strings.ToLower(strings.TrimSpace(name))
	if systemExact[n] {
		return true
	}
	for _, p := range systemPrefix {
		if strings.HasPrefix(n, p) {
			return true
		}
	}
	return false
}

var installerExt = []string{".exe", ".msi", ".msix", ".msixbundle", ".appx"}

// IsInstallerName tells if a file name has the extension of an installer.
func IsInstallerName(name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	for _, e := range installerExt {
		if ext == e {
			return true
		}
	}
	return false
}

// Words of installer names that do not name the app.
var installerNoise = map[string]bool{"setup": true, "installer": true, "install": true, "x64": true, "x86": true,
	"win64": true, "win32": true, "win": true, "windows": true, "amd64": true, "arm64": true, "bit": true,
	"full": true, "offline": true, "online": true, "web": true, "latest": true, "release": true, "stable": true,
	"portable": true, "x86_64": true}

// InstallerApp gives the app name in the file name of an installer: no extension, no version numbers and no
// words such as "setup" or "x64". It returns an empty string when fewer than 5 letters or digits are left.
// Example: "Firefox Setup 133.0.3.exe" gives "Firefox".
func InstallerApp(file string) string {
	base := strings.TrimSuffix(file, filepath.Ext(file))
	var keep []string
	for _, w := range strings.FieldsFunc(base, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		lw := strings.ToLower(w)
		if installerNoise[lw] || isVersion(lw) {
			continue
		}
		keep = append(keep, w)
	}
	app := strings.Join(keep, " ")
	n := 0
	for _, r := range app {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			n++
		}
	}
	if n < 5 {
		return ""
	}
	return app
}

// isVersion is true for a word of digits, or "v" and digits.
func isVersion(w string) bool {
	w = strings.TrimPrefix(w, "v")
	if w == "" {
		return false
	}
	for _, r := range w {
		if !unicode.IsDigit(r) {
			return false
		}
	}
	return true
}

// Builtin describes one built-in detector for the rules command.
type Builtin struct {
	ID       string
	Category string
	Places   []string
	Limits   map[string]int64 // the names are the names of the options without "--"
	Note     string
}

// Builtins lists the built-in detectors with their thresholds.
func Builtins(t Thresholds) []Builtin {
	t = t.WithDefaults()
	// The places are written with the separator of the host. The folders of macOS and Linux are step P5.
	sep := env.HostStyle().Sep()
	place := func(parts ...string) string { return strings.Join(parts, sep) }
	return []Builtin{
		{ID: OrphanID, Category: "orphan", Places: []string{place("%APPDATA%", "*"), place("%LOCALAPPDATA%", "*"),
			place("%USERPROFILE%", "AppData", "LocalLow", "*")},
			Limits: map[string]int64{"orphan-days": int64(t.OrphanDays)},
			Note:   "A folder that no rule names, that is not a system folder and that no installed app matches."},
		{ID: StaleID, Category: "stale", Places: []string{place("Downloads", "*")},
			Limits: map[string]int64{"stale-days": int64(t.StaleDays), "stale-min-size": t.StaleMinSize},
			Note:   "A large file or folder in Downloads that nobody used for a long time."},
		{ID: InstallerID, Category: "leftover", Places: []string{place("Downloads", "*.exe"), place("Downloads", "*.msi"), place("Downloads", "*.msix"),
			place("Downloads", "*.msixbundle"), place("Downloads", "*.appx")},
			Limits: map[string]int64{"days": InstallerDays, "min-size": InstallerMinSize},
			Note:   "An installer in Downloads of an app that is installed."},
	}
}
