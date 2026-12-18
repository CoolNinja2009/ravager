// Package env gives the program its environment: variables, known folders, the clock and the tools on PATH.
// All other packages read the environment through the Env interface. The real environment exists only in
// cmd/ravager. A test uses Fake, which points into a temporary folder.
package env

import (
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// Known names a folder that the program must find.
type Known string

// The known folders.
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
}

// Real is the environment of the running program.
type Real struct{}

// NewReal makes the real environment. It panics under "go test", so a test cannot touch the real profile.
func NewReal() *Real {
	if testing.Testing() {
		panic("env: the real environment must not be used in a test. Use env.NewFake.")
	}
	return &Real{}
}

// Getenv reads a variable of the process.
func (Real) Getenv(name string) string { return os.Getenv(name) }

// Now returns the system time.
func (Real) Now() time.Time { return time.Now() }

// LookPath searches PATH.
func (Real) LookPath(name string) (string, error) { return exec.LookPath(name) }

// LastAccessRecorded reads the setting of the system. A missing or unknown value gives false.
func (Real) LastAccessRecorded() bool { return realLastAccess() }

// FixedDrives asks the system for the fixed drives.
func (Real) FixedDrives() []string { return realFixedDrives() }

// Folder returns a known folder of the user.
func (r Real) Folder(k Known) string {
	if k == DataDir {
		if l := r.Folder(LocalAppData); l != "" {
			return l + `\Ravager`
		}
		return ""
	}
	return realFolder(k, r.Getenv)
}

// Fake is an environment for tests. All folders are under one root.
type Fake struct {
	Vars    map[string]string // keys in upper case
	Folders map[Known]string
	Clock   time.Time
	Tools   map[string]string
	// LastAccess is the answer of LastAccessRecorded. The default is false.
	LastAccess bool
	// Drives is the answer of FixedDrives. The default is no drive.
	Drives []string
}

// NewFake makes a fake profile under root: root\Users\u, root\Windows, root\Program Files and root\ProgramData.
// It does not make the folders on the disk.
func NewFake(root string) *Fake {
	home := root + `\Users\u`
	f := &Fake{
		Vars:    map[string]string{},
		Folders: map[Known]string{},
		Clock:   time.Now(),
		Tools:   map[string]string{},
	}
	set := func(k Known, p string) { f.Folders[k] = p }
	set(Home, home)
	set(Desktop, home+`\Desktop`)
	set(Documents, home+`\Documents`)
	set(Pictures, home+`\Pictures`)
	set(Music, home+`\Music`)
	set(Videos, home+`\Videos`)
	set(LocalAppData, home+`\AppData\Local`)
	set(AppData, home+`\AppData\Roaming`)
	set(ProgramData, root+`\ProgramData`)
	set(ProgramFiles, root+`\Program Files`)
	set(ProgramFilesX86, root+`\Program Files (x86)`)
	set(SystemRoot, root+`\Windows`)
	set(DataDir, home+`\AppData\Local\Ravager`)
	set(Downloads, home+`\Downloads`)
	set(LocalLow, home+`\AppData\LocalLow`)
	f.Vars["USERPROFILE"] = home
	f.Vars["HOMEPATH"] = home
	f.Vars["LOCALAPPDATA"] = f.Folders[LocalAppData]
	f.Vars["APPDATA"] = f.Folders[AppData]
	f.Vars["PROGRAMDATA"] = f.Folders[ProgramData]
	f.Vars["PROGRAMFILES"] = f.Folders[ProgramFiles]
	f.Vars["PROGRAMFILES(X86)"] = f.Folders[ProgramFilesX86]
	f.Vars["SYSTEMROOT"] = f.Folders[SystemRoot]
	f.Vars["WINDIR"] = f.Folders[SystemRoot]
	f.Vars["TEMP"] = f.Folders[LocalAppData] + `\Temp`
	f.Vars["TMP"] = f.Vars["TEMP"]
	if p, err := exec.LookPath("git"); err == nil {
		f.Tools["git"] = p
	}
	return f
}

// Getenv returns a fake variable. The name is not case sensitive.
func (f *Fake) Getenv(name string) string { return f.Vars[strings.ToUpper(name)] }

// Folder returns a fake known folder.
func (f *Fake) Folder(k Known) string { return f.Folders[k] }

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
