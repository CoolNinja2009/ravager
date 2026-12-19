package env

import (
	"reflect"
	"testing"
)

func TestNewFakeIsHost(t *testing.T) {
	f := NewFake("root")
	if f.OS() != Host {
		t.Fatalf("NewFake OS = %s, host %s", f.OS(), Host)
	}
	var _ Env = f
}

func TestNewFakeOSWindows(t *testing.T) {
	f := NewFakeOS(Windows, `C:\fx`)
	want := map[Known]string{
		Home:            `C:\fx\Users\u`,
		Desktop:         `C:\fx\Users\u\Desktop`,
		Documents:       `C:\fx\Users\u\Documents`,
		Pictures:        `C:\fx\Users\u\Pictures`,
		Music:           `C:\fx\Users\u\Music`,
		Videos:          `C:\fx\Users\u\Videos`,
		LocalAppData:    `C:\fx\Users\u\AppData\Local`,
		AppData:         `C:\fx\Users\u\AppData\Roaming`,
		ProgramData:     `C:\fx\ProgramData`,
		ProgramFiles:    `C:\fx\Program Files`,
		ProgramFilesX86: `C:\fx\Program Files (x86)`,
		SystemRoot:      `C:\fx\Windows`,
		DataDir:         `C:\fx\Users\u\AppData\Local\Ravager`,
		Downloads:       `C:\fx\Users\u\Downloads`,
		LocalLow:        `C:\fx\Users\u\AppData\LocalLow`,
		Temp:            `C:\fx\Users\u\AppData\Local\Temp`,
	}
	for k, v := range want {
		if got := f.Folder(k); got != v {
			t.Errorf("Folder(%s) = %q, want %q", k, got, v)
		}
	}
	for _, k := range []Known{Cache, Config, Data, State} {
		if f.Folder(k) != "" {
			t.Errorf("Folder(%s) = %q", k, f.Folder(k))
		}
	}
	if f.Getenv("temp") != `C:\fx\Users\u\AppData\Local\Temp` || f.Var("LocalAppData") != `C:\fx\Users\u\AppData\Local` {
		t.Error("variables")
	}
	if got := f.Folders(SetSystem); !reflect.DeepEqual(got, []string{`C:\fx\Windows`, `C:\fx\Program Files`, `C:\fx\Program Files (x86)`}) {
		t.Errorf("system = %q", got)
	}
}

func TestNewFakeOSDarwin(t *testing.T) {
	f := NewFakeOS(Darwin, "/fx")
	if f.OS() != Darwin || f.Folder(Home) != "/fx/Users/u" || f.Folder(Temp) != "/fx/private/var/folders/zz/T" {
		t.Fatalf("home %q temp %q", f.Folder(Home), f.Folder(Temp))
	}
	if f.Folder(Data) != "/fx/Users/u/Library/Application Support" || f.Var("HOME") != "/fx/Users/u" {
		t.Errorf("data %q", f.Folder(Data))
	}
	sys := f.Folders(SetSystem)
	if !contains(sys, "/fx/usr") || !contains(sys, "/fx/private") || !contains(sys, "/fx/Users/u/.Trash") {
		t.Errorf("system = %q", sys)
	}
	if !contains(f.Folders(SetAllowed), "/fx/private/var/folders/zz/T") || !contains(f.Folders(SetAllowed), "/fx/private/tmp") {
		t.Errorf("allowed = %q", f.Folders(SetAllowed))
	}
	if f.Var("PATH") != "" || f.Folder(LocalAppData) != "" {
		t.Error("a variable or folder of Windows")
	}
}

func TestNewFakeOSLinux(t *testing.T) {
	f := NewFakeOS(Linux, "/fx")
	if f.OS() != Linux || f.Folder(Home) != "/fx/home/u" || f.Folder(Temp) != "/fx/tmp" {
		t.Fatalf("home %q temp %q", f.Folder(Home), f.Folder(Temp))
	}
	if f.Folder(Desktop) != "/fx/home/u/Desktop" || f.Folder(Downloads) != "/fx/home/u/Downloads" {
		t.Errorf("desktop %q downloads %q", f.Folder(Desktop), f.Folder(Downloads))
	}
	if f.Var("XDG_DATA_HOME") != "/fx/home/u/.local/share" || f.Getenv("HOME") != "/fx/home/u" {
		t.Error("variables")
	}
	n := 0
	for _, p := range f.Folders(SetRoots) {
		if p == "/fx/tmp" {
			n++
		}
	}
	if n != 1 {
		t.Errorf("roots have /fx/tmp %d times: %q", n, f.Folders(SetRoots))
	}
	if len(f.Folders(SetUserWork)) != 7 {
		t.Errorf("user_work = %q", f.Folders(SetUserWork))
	}

	f.SetFolder(Documents, "/fx/docs")
	if f.Folder(Documents) != "/fx/docs" || !contains(f.Folders(SetUserWork), "/fx/docs") ||
		contains(f.Folders(SetUserWork), "/fx/home/u/Documents") {
		t.Errorf("SetFolder: user_work = %q", f.Folders(SetUserWork))
	}
	f.SetFolder(Cache, "/fx/c")
	if f.Var("XDG_CACHE_HOME") != "/fx/c" || !contains(f.Folders(SetOrphan), "/fx/c") {
		t.Errorf("SetFolder: cache var %q", f.Var("XDG_CACHE_HOME"))
	}
}
