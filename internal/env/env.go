// Package env gives the program its environment: variables, known folders, the folder sets, the clock and the
// tools on PATH. It also has the path style and the folder layout of each system (style.go, layout.go). All
// other packages read the environment through the Env interface. The real environment exists only in
// cmd/ravager. A test uses Fake, which points into a temporary folder.
package env

import (
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"
)

// Known names a folder that the program must find.
type Known string

// The known folders. A folder that a system does not have is an empty text (DESIGN.md section 13.4).
const (
	Home            Known = "home"
	Desktop         Known = "desktop"
	Documents       Known = "documents"
	Pictures        Known = "pictures"
	Music           Known = "music"
	Videos          Known = "videos"
	LocalAppData    Known = "localappdata"
	AppData         Known = "appdata"
	ProgramData     Known = "programdata"
	ProgramFiles    Known = "programfiles"
	ProgramFilesX86 Known = "programfilesx86"
	SystemRoot      Known = "systemroot"
	DataDir         Known = "datadir"
	// Downloads is not a user-work folder. Its entries can be stale candidates.
	Downloads Known = "downloads"
	// LocalLow is %USERPROFILE%\AppData\LocalLow.
	LocalLow Known = "locallow"
	// Cache is the cache folder of the user (macOS ~/Library/Caches, Linux $XDG_CACHE_HOME).
	Cache Known = "cache"
	// Config is the settings folder of the user (macOS ~/Library/Preferences, Linux $XDG_CONFIG_HOME).
	Config Known = "config"
	// Data is the data folder of the user (macOS ~/Library/Application Support, Linux $XDG_DATA_HOME).
	Data Known = "data"
	// State is the state folder of the user (Linux $XDG_STATE_HOME).
	State Known = "state"
	// Temp is the temporary folder (%TEMP% or $TMPDIR).
	Temp Known = "temp"
)

// UserWork lists the known folders that hold the work of the user.
var UserWork = []Known{Desktop, Documents, Pictures, Music, Videos}

// Env is the environment of the program.
type Env interface {
	// Getenv returns the value of a variable, or an empty string.
	Getenv(name string) string
	// Folder returns the path of a known folder, or an empty string.
	Folder(k Known) string
	// Now returns the time now.
	Now() time.Time
	// LookPath finds a program on PATH.
	LookPath(name string) (string, error)
	// LastAccessRecorded tells if the file system records the last access time of files
	// (NtfsDisableLastAccessUpdate). When it is false, an access time is not a sign of use.
	LastAccessRecorded() bool
	// FixedDrives returns the root folders of the fixed drives (for example C:\).
	FixedDrives() []string
	// OS returns the system of the environment.
	OS() OS
	// Folders returns the folders of a set (DESIGN.md section 13.4).
	Folders(s Set) []string
	// Var returns the value of a rule variable. On Windows each variable of the process is a rule variable.
	// On macOS and Linux only the names of the table "Rule variables" have a value.
	Var(name string) string
}

// Real is the environment of the running program.
type Real struct {
	once   sync.Once
	layout Layout
}

// NewReal makes the real environment. It panics under "go test", so a test cannot touch the real profile.
func NewReal() *Real {
	if testing.Testing() {
		panic("env: the real environment must not be used in a test. Use env.NewFake.")
	}
	return &Real{}
}

// lay computes the layout one time.
func (r *Real) lay() *Layout {
	r.once.Do(func() { r.layout = realLayout() })
	return &r.layout
}

// Getenv reads a variable of the process.
func (*Real) Getenv(name string) string { return os.Getenv(name) }

// Now returns the system time.
func (*Real) Now() time.Time { return time.Now() }

// LookPath searches PATH.
func (*Real) LookPath(name string) (string, error) { return exec.LookPath(name) }

// LastAccessRecorded reads the setting of the system. On Windows a missing or unknown value gives false. On
// macOS and Linux it is true: the reader decides for each volume.
func (*Real) LastAccessRecorded() bool { return realLastAccess() }

// FixedDrives asks the system for the fixed drives.
func (r *Real) FixedDrives() []string { return realFixedDrives(*r.lay()) }

// OS returns the system of the program.
func (*Real) OS() OS { return Host }

// Folder returns a known folder of the user.
func (r *Real) Folder(k Known) string { return r.lay().Folder(k) }

// Folders returns the folders of a set.
func (r *Real) Folders(s Set) []string { return r.lay().Set(s) }

// Var returns the value of a rule variable.
func (r *Real) Var(name string) string {
	if Host == Windows {
		return os.Getenv(name)
	}
	return r.lay().Var(name)
}

// Fake is an environment for tests. All folders are under one root.
type Fake struct {
	Vars map[string]string // keys in upper case
	// KnownFolders has the known folders. To change one in a test, use SetFolder: it also changes the sets.
	KnownFolders map[Known]string
	// Sets has the folder sets.
	Sets map[Set][]string
	// RuleVars has the rule variables of macOS and Linux. On Windows Var reads Vars.
	RuleVars map[string]string
	// System is the system of the fake.
	System OS
	// UserDirs is the text of user-dirs.dirs (Linux), or an empty text.
	UserDirs string
	Clock    time.Time
	Tools    map[string]string
	// LastAccess is the answer of LastAccessRecorded. The default is false.
	LastAccess bool
	// Drives is the answer of FixedDrives. The default is no drive.
	Drives []string
}

// NewFake makes a fake profile of the host system under root. It is NewFakeOS(Host, root).
func NewFake(root string) *Fake { return NewFakeOS(Host, root) }

// NewFakeOS makes a fake profile of a system under root. It does not make the folders on the disk.
//
//   - windows: root\Users\u, root\Windows, root\Program Files and root\ProgramData.
//   - darwin: HOME=root/Users/u and TMPDIR=root/private/var/folders/zz/T.
//   - linux: HOME=root/home/u, TMPDIR=root/tmp and the default user-dirs.dirs.
//
// The system folders (for example /usr) are below root. A fake of a system that is not the host is for tests of
// pure logic only.
func NewFakeOS(system OS, root string) *Fake {
	f := &Fake{
		Vars:   map[string]string{},
		System: system,
		Clock:  time.Now(),
		Tools:  map[string]string{},
	}
	switch system {
	case Windows:
		home := root + `\Users\u`
		local := home + `\AppData\Local`
		f.Vars["USERPROFILE"] = home
		f.Vars["HOMEPATH"] = home
		f.Vars["LOCALAPPDATA"] = local
		f.Vars["APPDATA"] = home + `\AppData\Roaming`
		f.Vars["PROGRAMDATA"] = root + `\ProgramData`
		f.Vars["PROGRAMFILES"] = root + `\Program Files`
		f.Vars["PROGRAMFILES(X86)"] = root + `\Program Files (x86)`
		f.Vars["SYSTEMROOT"] = root + `\Windows`
		f.Vars["WINDIR"] = root + `\Windows`
		f.Vars["TEMP"] = local + `\Temp`
		f.Vars["TMP"] = f.Vars["TEMP"]
	case Darwin:
		f.Vars["HOME"] = StyleOf(Darwin).Clean(root + "/Users/u")
		f.Vars["TMPDIR"] = StyleOf(Darwin).Clean(root + "/private/var/folders/zz/T")
	default:
		f.System = Linux
		f.Vars["HOME"] = StyleOf(Linux).Clean(root + "/home/u")
		f.Vars["TMPDIR"] = StyleOf(Linux).Clean(root + "/tmp")
		f.UserDirs = DefaultUserDirs
	}
	l := LayoutFor(f.System, Inputs{Getenv: f.Getenv, UserDirs: f.UserDirs, Root: root})
	f.KnownFolders = l.Folders
	f.Sets = l.Sets
	f.RuleVars = l.Vars
	if f.System == Host {
		if p, err := exec.LookPath("git"); err == nil {
			f.Tools["git"] = p
		}
	}
	return f
}

// SetVar sets a fake variable. The data folder follows RAVAGER_DATA_DIR as the layout tells (the layout of a
// fake is made before a test can set a variable).
func (f *Fake) SetVar(name, value string) {
	f.Vars[strings.ToUpper(name)] = value
	if strings.EqualFold(name, DataDirVar) {
		l := LayoutFor(f.System, Inputs{Getenv: f.Getenv, UserDirs: f.UserDirs})
		f.SetFolder(DataDir, l.Folder(DataDir))
	}
}

// SetFolder changes a known folder. The old path in each set and each rule variable changes to the new path
// too. An empty path removes the folder from the sets.
func (f *Fake) SetFolder(k Known, p string) {
	st := StyleOf(f.System)
	old := f.KnownFolders[k]
	f.KnownFolders[k] = p
	if old == "" {
		return
	}
	for s, list := range f.Sets {
		var out []string
		for _, q := range list {
			if st.Key(q) == st.Key(old) {
				q = p
			}
			out = addUnique(st, out, q)
		}
		f.Sets[s] = out
	}
	for n, v := range f.RuleVars {
		if v == old {
			f.RuleVars[n] = p
		}
	}
}

// Getenv returns a fake variable. The name is not case sensitive.
func (f *Fake) Getenv(name string) string { return f.Vars[strings.ToUpper(name)] }

// Folder returns a fake known folder.
func (f *Fake) Folder(k Known) string { return f.KnownFolders[k] }

// Folders returns a copy of a fake folder set.
func (f *Fake) Folders(s Set) []string { return append([]string(nil), f.Sets[s]...) }

// OS returns the system of the fake.
func (f *Fake) OS() OS { return f.System }

// Var returns a rule variable: on Windows a fake variable, on macOS and Linux a value of RuleVars.
func (f *Fake) Var(name string) string {
	if f.System == Windows {
		return f.Getenv(name)
	}
	return f.RuleVars[name]
}

// Now returns the fake clock.
func (f *Fake) Now() time.Time { return f.Clock }

// LastAccessRecorded returns the fake setting.
func (f *Fake) LastAccessRecorded() bool { return f.LastAccess }

// FixedDrives returns the fake drives.
func (f *Fake) FixedDrives() []string { return append([]string(nil), f.Drives...) }

// LookPath returns a fake tool, or an error.
func (f *Fake) LookPath(name string) (string, error) {
	if p, ok := f.Tools[name]; ok {
		return p, nil
	}
	return "", exec.ErrNotFound
}
