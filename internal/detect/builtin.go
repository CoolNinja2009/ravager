package detect

import (
	"path/filepath"
	"strings"
	"unicode"

	"ravager/internal/env"
)

// The ids of the built-in detectors (they are not in the rule pack).
const (
	OrphanID    = "orphan"          // folders that an uninstalled app left (category orphan)
	StaleID     = "stale"           // large entries of Downloads that nobody used (category stale)
	InstallerID = "old-installer"   // installers in Downloads of apps that are installed (category leftover)
	NetworkID   = "network"         // folders that only the name network found (category unknown, DESIGN.md 9.3)
	EmptyID     = "empty-folder"    // folders with no file in them (category empty)
	ShortcutID  = "broken-shortcut" // shortcuts whose target is gone (category shortcut, Windows)

	EmptyCategory    = "empty"
	ShortcutCategory = "shortcut"
)

// The defaults of the thresholds.
const (
	DefaultOrphanDays   = 180
	RemovedDays         = 30 // for a folder that has only a part of the name of the app that was just uninstalled
	DefaultStaleDays    = 180
	DefaultStaleMinSize = 100 << 20
	InstallerMinSize    = 1 << 20
	InstallerDays       = 30
	EmptyDays           = 7 // a newer empty folder can be a folder that the user just made
)

// Thresholds are the limits of the built-in detectors. A zero value takes the default.
type Thresholds struct {
	OrphanDays   int
	StaleDays    int
	StaleMinSize int64
	Removed      string // the name of an app that the user removed now: its orphan folders need no age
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

// The skip list of the orphan detector for Windows: folders in %APPDATA%, %LOCALAPPDATA% and LocalLow that
// Windows or many apps together own. Such a folder is never an orphan. The names are in lower case.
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
	"android": true, // the SDK of Android Studio, which Flutter and Gradle also use
	"npm":     true, "pnpm": true, "python": true, "pip": true, "uv": true, "go": true, "nuget": true,
	"conda": true, "pypoetry": true, "yarn": true, "deno": true, "jupyter": true,
}

// Names that start with these prefixes belong to Windows.
var systemPrefix = []string{"microsoft", "windows"}

// The skip list of macOS: folders in ~/Library/Application Support, Caches, Logs and Saved Application State
// that the system, a vendor or a developer tool owns. A name in this list is never offered, so a doubt means
// that the name is in the list. The names are in lower case.
var darwinExact = map[string]bool{
	// Data of the system that the notes name (the user data classes of Apple).
	"addressbook": true, "mobilesync": true, "icloud": true, "clouddocs": true, "cloudstorage": true,
	"crashreporter": true, "diagnosticreports": true, "knowledge": true, "callhistorydb": true,
	"differentialprivacy": true, "fileprovider": true, "apple": true, "com.apple": true,
	// Browsers and editors (the profile folders are protected, and the caches are not orphans).
	"google": true, "firefox": true, "microsoft edge": true, "bravesoftware": true, "vivaldi": true,
	"chromium": true, "code": true, "cursor": true, "claude": true, "jetbrains": true,
	// Developer tools (the notes list these folders).
	"pip": true, "go-build": true, "homebrew": true, "cocoapods": true, "org.carthage.carthagekit": true,
	"org.swift.swiftpm": true, "ms-playwright": true, "electron": true, "ccache": true,
	"mozilla.sccache": true, "pypoetry": true, "pnpm": true, "typescript": true, "docker": true,
}

// Names that start with these prefixes belong to macOS or to a tool that runs on it.
var darwinPrefix = []string{"com.apple.", "com.docker."}

// The skip list of Linux: folders in $XDG_CONFIG_HOME, $XDG_DATA_HOME, $XDG_CACHE_HOME, $XDG_STATE_HOME,
// ~/.var/app and ~/snap that the system, the desktop, a vendor or a developer tool owns. The names are in lower
// case (the orphan detector compares names with no difference of case).
var linuxExact = map[string]bool{
	// The desktop and the system services of the user.
	"dconf": true, "pulse": true, "pipewire": true, "wireplumber": true, "gvfs": true, "gtk-3.0": true,
	"gtk-4.0": true, "fontconfig": true, "systemd": true, "mime": true, "applications": true, "icons": true,
	"autostart": true, "dbus-1": true, "xdg-desktop-portal": true, "menus": true, "recently-used.xbel": true,
	"flatpak": true, "trash": true, "keyrings": true, "kwalletd": true, "akonadi": true, "evolution": true,
	"tracker3": true, "thumbnails": true, "containers": true, "docker": true, "libvirt": true,
	"gnome-boxes": true, "steam": true, "wine": true, "gcloud": true, "gnupg": true,
	// Browsers and editors (the profile folders are protected, and the caches are not orphans).
	"google-chrome": true, "google-chrome-beta": true, "google-chrome-unstable": true,
	"google-chrome-canary": true, "google-chrome-for-testing": true, "chromium": true, "microsoft-edge": true,
	"bravesoftware": true, "vivaldi": true, "mozilla": true, "code": true, "cursor": true, "jetbrains": true,
	// Developer tools and drivers (the notes list these folders).
	"pip": true, "uv": true, "pypoetry": true, "go-build": true, "huggingface": true, "ms-playwright": true,
	"puppeteer": true, "electron": true, "ccache": true, "sccache": true, "nuget": true, "nvidia": true,
	"mesa_shader_cache": true, "mesa_shader_cache_db": true, "mesa_shader_cache_sf": true, "ravager": true,
}

// Names that start with these prefixes belong to the desktop or to the system of Linux.
var linuxPrefix = []string{"org.gnome.", "org.kde.", "org.freedesktop.", "org.gtk.", "org.flatpak.",
	"io.snapcraft.", "snap-"}

// The skip lists of the network detector (DESIGN.md section 9.3, gate 3). The network never looks into these
// folders of the orphan places. They hold app state, credentials, installer files or the Trash of the system, and
// their names can look like a cache. The list is shorter than the list of the orphan detector: a cache in the
// folder of a driver (nvidia) or a shared folder (cache) is a good find of the network. The names are in lower
// case.
var networkExact = map[env.OS]map[string]bool{
	env.Windows: {
		// App containers of Windows (the unsaved tabs of Notepad are there), installer files that repair and
		// uninstall need, and other folders of Windows itself.
		"packages": true, "package cache": true, "downloaded installations": true, "squirreltemp": true,
		"programs": true, "virtualstore": true, "connecteddevicesplatform": true, "comms": true, "publishers": true,
		"peerdistrepub": true, "identities": true, "assembly": true, "application data": true, "history": true,
		"temporary internet files": true, "temp": true, "crashdumps": true, "ravager": true,
	},
	env.Darwin: {
		"addressbook": true, "mobilesync": true, "icloud": true, "clouddocs": true, "cloudstorage": true,
		"crashreporter": true, "diagnosticreports": true, "knowledge": true, "callhistorydb": true,
		"differentialprivacy": true, "fileprovider": true, "apple": true, "com.apple": true, "ravager": true,
	},
	env.Linux: {
		"dconf": true, "pulse": true, "pipewire": true, "wireplumber": true, "gvfs": true, "systemd": true,
		"mime": true, "applications": true, "icons": true, "autostart": true, "dbus-1": true,
		"xdg-desktop-portal": true, "menus": true, "flatpak": true, "trash": true, "keyrings": true,
		"kwalletd": true, "akonadi": true, "evolution": true, "tracker3": true, "containers": true,
		"libvirt": true, "gnome-boxes": true, "wine": true, "gnupg": true, "gcloud": true, "ravager": true,
	},
}

var networkPrefix = map[env.OS][]string{
	env.Windows: {"microsoft", "windows"},
	env.Darwin:  darwinPrefix,
	env.Linux:   linuxPrefix,
}

// IsNetworkSkipFor tells if the network detector of a system never looks into a folder of an orphan place.
func IsNetworkSkipFor(os env.OS, name string) bool {
	n := strings.ToLower(strings.TrimSpace(name))
	if networkExact[os][n] {
		return true
	}
	for _, p := range networkPrefix[os] {
		if strings.HasPrefix(n, p) {
			return true
		}
	}
	return false
}

// IsSystemFolder tells if a folder name is on the skip list of the orphan detector for Windows. It is
// IsSystemFolderFor with the system Windows.
func IsSystemFolder(name string) bool { return IsSystemFolderFor(env.Windows, name) }

// IsSystemFolderFor tells if a folder name is on the skip list of the orphan detector of a system.
func IsSystemFolderFor(os env.OS, name string) bool {
	n := strings.ToLower(strings.TrimSpace(name))
	exact, prefix := systemExact, systemPrefix
	switch os {
	case env.Darwin:
		exact, prefix = darwinExact, darwinPrefix
	case env.Linux:
		exact, prefix = linuxExact, linuxPrefix
	}
	if exact[n] {
		return true
	}
	for _, p := range prefix {
		if strings.HasPrefix(n, p) {
			return true
		}
	}
	return false
}

// The extensions of installers. The names are in lower case.
var installerExt = []string{".exe", ".msi", ".msix", ".msixbundle", ".appx"}
var darwinInstallerExt = []string{".dmg", ".pkg"}

// An AppImage file is the app itself, so it is not an installer (DESIGN.md section 13.8).
var linuxInstallerExt = []string{".deb", ".rpm"}

func installerExtFor(os env.OS) []string {
	switch os {
	case env.Darwin:
		return darwinInstallerExt
	case env.Linux:
		return linuxInstallerExt
	}
	return installerExt
}

// IsInstallerName tells if a file name has the extension of an installer of Windows. It is IsInstallerNameFor
// with the system Windows.
func IsInstallerName(name string) bool { return IsInstallerNameFor(env.Windows, name) }

// IsInstallerNameFor tells if a file name has the extension of an installer of a system. The case of the
// extension is not important.
func IsInstallerNameFor(os env.OS, name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	for _, e := range installerExtFor(os) {
		if ext == e {
			return true
		}
	}
	return false
}

// Words of installer names that do not name the app. The first list is for all systems. The other lists add the
// words of one system.
var installerNoise = map[string]bool{"setup": true, "installer": true, "install": true, "x64": true, "x86": true,
	"win64": true, "win32": true, "win": true, "windows": true, "amd64": true, "arm64": true, "bit": true,
	"full": true, "offline": true, "online": true, "web": true, "latest": true, "release": true, "stable": true,
	"portable": true, "x86_64": true}
var darwinInstallerNoise = map[string]bool{"macos": true, "mac": true, "osx": true, "darwin": true,
	"universal": true, "apple": true, "silicon": true, "intel": true, "aarch64": true}
var linuxInstallerNoise = map[string]bool{"linux": true, "aarch64": true, "i386": true, "i686": true,
	"noarch": true}

// isNoise tells if a lower case word does not name the app on a system.
func isNoise(os env.OS, w string) bool {
	if installerNoise[w] {
		return true
	}
	switch os {
	case env.Darwin:
		return darwinInstallerNoise[w]
	case env.Linux:
		return linuxInstallerNoise[w]
	}
	return false
}

// InstallerApp gives the app name in the file name of an installer of Windows. It is InstallerAppFor with the
// system Windows.
func InstallerApp(file string) string { return InstallerAppFor(env.Windows, file) }

// InstallerAppFor gives the app name in the file name of an installer: no extension, no version numbers and no
// words such as "setup" or "x64". It returns an empty string when fewer than 5 letters or digits are left.
// Example: "Firefox Setup 133.0.3.exe" gives "Firefox".
func InstallerAppFor(os env.OS, file string) string {
	base := strings.TrimSuffix(file, filepath.Ext(file))
	var keep []string
	for _, w := range strings.FieldsFunc(base, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		lw := strings.ToLower(w)
		if isNoise(os, lw) || isVersion(lw) {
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

// Builtins lists the built-in detectors of the host system with their thresholds.
func Builtins(t Thresholds) []Builtin { return BuiltinsFor(env.Host, t) }

// BuiltinsFor lists the built-in detectors of a system with their thresholds. The places are text for people:
// they are written with the variables of the rule paths and with the separator of the system.
func BuiltinsFor(os env.OS, t Thresholds) []Builtin {
	t = t.WithDefaults()
	sep := env.StyleOf(os).Sep()
	place := func(parts ...string) string { return strings.Join(parts, sep) }
	var orphan, installer []string
	switch os {
	case env.Darwin:
		orphan = []string{place("%HOME%", "Library", "Application Support", "*"), place("%HOME%", "Library", "Caches", "*"),
			place("%HOME%", "Library", "Logs", "*"), place("%HOME%", "Library", "Saved Application State", "*")}
	case env.Linux:
		orphan = []string{place("%XDG_CONFIG_HOME%", "*"), place("%XDG_DATA_HOME%", "*"), place("%XDG_CACHE_HOME%", "*"),
			place("%XDG_STATE_HOME%", "*"), place("%HOME%", ".var", "app", "*"), place("%HOME%", "snap", "*")}
	default:
		orphan = []string{place("%APPDATA%", "*"), place("%LOCALAPPDATA%", "*"),
			place("%USERPROFILE%", "AppData", "LocalLow", "*")}
	}
	for _, e := range installerExtFor(os) {
		installer = append(installer, place("Downloads", "*"+e))
	}
	list := []Builtin{
		{ID: OrphanID, Category: "orphan", Places: orphan,
			Limits: map[string]int64{"orphan-days": int64(t.OrphanDays)},
			Note:   "A folder that no rule names, that is not a system folder and that no installed app matches."},
		{ID: StaleID, Category: "stale", Places: []string{place("Downloads", "*")},
			Limits: map[string]int64{"stale-days": int64(t.StaleDays), "stale-min-size": t.StaleMinSize},
			Note:   "A large file or folder in Downloads that nobody used for a long time."},
		{ID: InstallerID, Category: "leftover", Places: installer,
			Limits: map[string]int64{"days": InstallerDays, "min-size": InstallerMinSize},
			Note:   "An installer in Downloads of an app that is installed."},
		{ID: EmptyID, Category: EmptyCategory, Places: []string{"the folders of the project search"},
			Limits: map[string]int64{"days": EmptyDays},
			Note:   "A folder with no file in it and in its sub folders. Not in the data folders of apps and not in a git working tree."},
	}
	if os == env.Windows {
		list = append(list, Builtin{ID: ShortcutID, Category: ShortcutCategory,
			Places: []string{"the folders of the project search", place("%APPDATA%", "Microsoft", "Windows", "Start Menu"),
				place("%PROGRAMDATA%", "Microsoft", "Windows", "Start Menu"), place("%PUBLIC%", "Desktop")},
			Note: "A shortcut to a file or folder that is gone from a fixed drive that is here now."})
	}
	return list
}
