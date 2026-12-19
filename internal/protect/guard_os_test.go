package protect

import (
	"testing"

	"ravager/internal/env"
)

// The tests in this file make a guard for a fake profile of Linux or macOS. They run on each host.

type osCase struct {
	name   string
	path   string
	origin Origin
	want   string // empty means not Protected
}

func runCases(t *testing.T, g *Guard, cases []osCase) {
	t.Helper()
	for _, c := range cases {
		r := g.Check(c.path, c.origin, Content{})
		if r.Why != c.want || r.Protected != (c.want != "") {
			t.Errorf("%s: %s -> %+v, want %q", c.name, c.path, r, c.want)
		}
	}
}

func TestGuardLinux(t *testing.T) {
	f := env.NewFakeOS(env.Linux, "")
	g := New(f)
	h := f.Folder(env.Home)
	if h != "/home/u" {
		t.Fatalf("home = %q", h)
	}
	runCases(t, g, []osCase{
		{"root", "/", FromRule, WhyRoot},
		{"home", h, FromRule, WhyRoot},
		{"cache", h + "/.cache", FromRule, WhyRoot},
		{"config", h + "/.config", FromRule, WhyRoot},
		{"data", h + "/.local/share", FromRule, WhyRoot},
		{"tmp", "/tmp", FromRule, WhyRoot},
		{"cache entry", h + "/.cache/pip", FromRule, ""},
		{"app data entry", h + "/.local/share/App", FromRule, ""},
		{"usr", "/usr/lib/x", FromRule, WhySystem},
		{"etc", "/etc", FromRule, WhySystem},
		{"var", "/var/log/x", FromRule, WhySystem},
		{"var tmp entry", "/var/tmp/x", FromRule, ""},
		{"var tmp", "/var/tmp", FromRule, WhyRoot},
		{"home parent", "/home", FromRule, WhyContains},
		{"usr is case sensitive", "/USR/x", FromRule, ""},
		{"local bin", h + "/.local/bin/x", FromRule, WhySystem},
		{"flatpak", h + "/.local/share/flatpak/app", FromRule, WhySystem},
		{"documents", h + "/Documents/x", FromRule, WhyUserWork},
		{"documents, project", h + "/Documents/x", FromProject, ""},
		{"documents, project, itself", h + "/Documents", FromProject, WhyUserWork},
		{"project folder in documents, rule", h + "/Documents/p/node_modules", FromRule, WhyUserWork},
		{"ssh", h + "/.ssh", FromRule, WhySecret},
		{"ssh, other case", h + "/.SSH", FromRule, WhySecret},
		{"ssh in project", h + "/src/p/.ssh", FromProject, WhySecret},
		{"keyrings", h + "/.local/share/keyrings/x", FromRule, WhySecret},
		{"keyrings by name", h + "/x/Keyrings/y", FromRule, WhySecret},
		{"keychains by name", h + "/Library/Keychains/x", FromRule, WhySecret},
		{"kwalletd", h + "/.local/share/kwalletd/x", FromRule, WhySecret},
		{"password store", h + "/.password-store/x", FromRule, WhySecret},
		{"pki", h + "/.pki/nssdb", FromRule, WhySecret},
		{"netrc", h + "/.netrc", FromRule, WhySecret},
		{"mozilla", h + "/.mozilla/firefox/p", FromRule, WhySecret},
		{"trash", h + "/.local/share/Trash/files/x", FromRule, WhySystem},
		{"trash name", h + "/.Trash/x", FromRule, WhySystem},
		{"trash name, other case", h + "/x/.trash/y", FromRule, WhySystem},
		{"trash of a volume", "/mnt/data/.Trash-1000/files/x", FromRule, WhySystem},
		{"trash of a volume, no number", "/mnt/data/.Trash-abc/x", FromRule, ""},
		{"trashes", "/mnt/data/.Trashes/501/x", FromRule, WhySystem},
		{"recycle bin name", "/mnt/win/$Recycle.Bin/x", FromRule, WhySystem},
		{"git", h + "/src/p/.git", FromProject, WhyGit},
		{"git inside", h + "/src/p/.git/objects", FromProject, WhyGit},
		{"claude root", h + "/.claude", FromRule, WhyAIConfig},
		{"claude memory", h + "/.claude/projects/p/memory", FromRule, WhyAIConfig},
		{"claude sessions", h + "/.claude/projects/p", FromRule, ""},
		{"vm folder", h + "/x/Disk.utm", FromRule, WhyVMDisk},
		{"vm folder content", h + "/x/Disk.utm/Data/a.img", FromProject, WhyVMDisk},
		{"vmware", h + "/vm/a.vmwarevm", FromRule, WhyVMDisk},
		{"parallels", h + "/vm/a.PVM", FromRule, WhyVMDisk},
		{"sparsebundle", h + "/x/a.sparsebundle", FromRule, WhyVMDisk},
		{"sparseimage", h + "/x/a.sparseimage", FromRule, WhyVMDisk},
		{"vm disk file", h + "/vm/a.vdi", FromRule, WhyVMDisk},
		{"photos library", h + "/Pictures/Photos Library.photoslibrary", FromRule, WhyUserWork},
		{"photos library elsewhere", h + "/x/Photos Library.photoslibrary", FromRule, WhyUserWork},
		{"photos library, project", h + "/x/Photos Library.photoslibrary/p", FromProject, WhyUserWork},
		{"music library", h + "/x/a.musiclibrary", FromRule, WhyUserWork},
		{"tv library", h + "/x/a.tvlibrary", FromRule, WhyUserWork},
		{"imovie library", h + "/x/a.imovielibrary", FromRule, WhyUserWork},
		{"fcp bundle", h + "/x/a.fcpbundle", FromRule, WhyUserWork},
		{"own data", h + "/.local/share/ravager/rules.d", FromRule, WhyOwnData},
		{"review only parent", h + "/.cache/pypoetry", FromRule, WhyContains},
		{"review only itself", h + "/.cache/pypoetry/virtualenvs", FromRule, ""},
		{"windows path is a name on linux", `C:\Users\u\.ssh`, FromRule, ""},
	})
	if !g.ReviewOnly(h+"/.cache/pypoetry/virtualenvs/p") || g.ReviewOnly(h+"/.cache/pypoetry") {
		t.Error("ReviewOnly of Linux")
	}
}

func TestGuardLinuxHomeBelowVarHome(t *testing.T) {
	f := env.NewFakeOS(env.Linux, "/fx")
	f.Vars["HOME"] = "/fx/var/home/u"
	l := env.LayoutFor(env.Linux, env.Inputs{Getenv: f.Getenv, UserDirs: f.UserDirs, Root: "/fx"})
	f.KnownFolders, f.Sets, f.RuleVars = l.Folders, l.Sets, l.Vars
	g := New(f)
	h := "/fx/var/home/u"
	runCases(t, g, []osCase{
		{"home", h, FromRule, WhyRoot},
		{"cache", h + "/.cache", FromRule, WhyRoot},
		{"cache entry", h + "/.cache/pip", FromRule, ""},
		{"documents", h + "/Documents/x", FromRule, WhyUserWork},
		{"var", "/fx/var/log", FromRule, WhySystem},
		{"var home", "/fx/var/home", FromRule, WhySystem},
		{"other home", "/fx/var/home/v/x", FromRule, WhySystem},
		{"ssh", h + "/.ssh", FromRule, WhySecret},
	})
}

func TestGuardDarwin(t *testing.T) {
	f := env.NewFakeOS(env.Darwin, "")
	g := New(f)
	h := f.Folder(env.Home)
	tmp := f.Folder(env.Temp)
	if h != "/Users/u" || tmp != "/private/var/folders/zz/T" {
		t.Fatalf("home %q, temp %q", h, tmp)
	}
	runCases(t, g, []osCase{
		{"root", "/", FromRule, WhyRoot},
		{"home", h, FromRule, WhyRoot},
		{"library", h + "/Library", FromRule, WhyRoot},
		{"caches", h + "/Library/Caches", FromRule, WhyRoot},
		{"application support", h + "/Library/Application Support", FromRule, WhyRoot},
		{"logs", h + "/Library/Logs", FromRule, WhyRoot},
		{"cache entry", h + "/Library/Caches/pip", FromRule, ""},
		{"system", "/System/Library/x", FromRule, WhySystem},
		{"applications", "/Applications/App.app", FromRule, WhySystem},
		{"usr", "/usr/local/x", FromRule, WhySystem},
		{"private", "/private/var/db/x", FromRule, WhySystem},
		{"temp", tmp, FromRule, WhyRoot},
		{"temp entry", tmp + "/x", FromRule, ""},
		{"private tmp", "/private/tmp", FromRule, WhyRoot},
		{"private tmp entry", "/private/tmp/x", FromRule, ""},
		{"users", "/Users", FromRule, WhyContains},
		{"case", "/users/U/library/caches", FromRule, WhyRoot},
		{"case of a system folder", "/system/x", FromRule, WhySystem},
		{"documents", h + "/Documents/x", FromRule, WhyUserWork},
		{"documents, project", h + "/Documents/x", FromProject, ""},
		{"movies", h + "/Movies/x", FromRule, WhyUserWork},
		{"ssh", h + "/.ssh", FromRule, WhySecret},
		{"ssh, other case", h + "/.SSH", FromRule, WhySecret},
		{"keychains", h + "/Library/Keychains/x", FromRule, WhySecret},
		{"mail", h + "/Library/Mail/V10", FromRule, WhySecret},
		{"cloud storage", h + "/Library/CloudStorage/x", FromRule, WhySecret},
		{"mobile sync", h + "/Library/Application Support/MobileSync/Backup", FromRule, WhySecret},
		{"keyrings by name", h + "/x/keyrings/y", FromRule, WhySecret},
		{"trash", h + "/.Trash/x", FromRule, WhySystem},
		{"trash of a volume", "/Volumes/D/.Trashes/501/x", FromRule, WhySystem},
		{"trash of a volume, number", "/Volumes/D/.Trash-501/x", FromRule, WhySystem},
		{"git", h + "/src/p/.git", FromProject, WhyGit},
		{"ai root", h + "/.codex", FromRule, WhyAIConfig},
		{"ai state", h + "/.codex/memories_1.sqlite", FromRule, WhyAIConfig},
		{"utm", h + "/x/Disk.utm", FromRule, WhyVMDisk},
		{"photos library", h + "/Pictures/Photos Library.photoslibrary", FromRule, WhyUserWork},
		{"photos library elsewhere", h + "/x/Photos Library.photoslibrary/resources", FromRule, WhyUserWork},
		{"fcp", h + "/x/a.fcpbundle", FromProject, WhyUserWork},
		{"own data", h + "/Library/Application Support/Ravager/x", FromRule, WhyOwnData},
		{"review only parent", h + "/Library/Caches/pypoetry", FromRule, WhyContains},
	})
}

// A path of Windows still gives the same answers when the guard is made on another host.
func TestGuardWindowsFake(t *testing.T) {
	f := env.NewFakeOS(env.Windows, `C:\fx`)
	g := New(f)
	h := f.Folder(env.Home)
	runCases(t, g, []osCase{
		{"drive root", `C:\`, FromRule, WhyRoot},
		{"home", h, FromRule, WhyRoot},
		{"windows", `C:\fx\Windows\x`, FromRule, WhySystem},
		{"recycle bin", `D:\$Recycle.Bin\S-1\x`, FromRule, WhySystem},
		{"system volume", `D:\x\y`, FromRule, ""},
		{"documents", h + `\Documents\x`, FromRule, WhyUserWork},
		{"ssh", h + `\.SSH`, FromRule, WhySecret},
		{"case", `c:\FX\users\U\documents`, FromRule, WhyUserWork},
	})
}

func TestTrashNames(t *testing.T) {
	for n, want := range map[string]bool{".trash": true, ".trashes": true, ".trash-0": true, ".trash-1000": true,
		"$recycle.bin": true, ".trash-": false, ".trash-1a": false, ".trash1": false, "trash": false, ".trashx": false} {
		if isTrashName(n) != want {
			t.Errorf("isTrashName(%q) = %v", n, !want)
		}
	}
}

// darwinWithTmpdir makes a fake macOS environment with a TMPDIR that the test chooses.
func darwinWithTmpdir(tmpdir string) *env.Fake {
	f := env.NewFakeOS(env.Darwin, "")
	f.Vars["TMPDIR"] = tmpdir
	l := env.LayoutFor(env.Darwin, env.Inputs{Getenv: f.Getenv, UserDirs: f.UserDirs})
	f.KnownFolders, f.Sets, f.RuleVars = l.Folders, l.Sets, l.Vars
	return f
}

func TestDarwinTmpdirOutsideSystemTempFoldersKeepsProtection(t *testing.T) {
	// A wrong TMPDIR must not take the system protection from a system folder.
	g := New(darwinWithTmpdir("/usr"))
	runCases(t, g, []osCase{
		{"usr entry", "/usr/x", FromRule, WhySystem},
		{"usr local", "/usr/local/x", FromRule, WhySystem},
	})
	// TMPDIR is allowed below /var/folders and below /private/var/folders.
	for _, tmp := range []string{"/var/folders/zz/T", "/private/var/folders/zz/T"} {
		g = New(darwinWithTmpdir(tmp))
		runCases(t, g, []osCase{
			{"temp entry " + tmp, tmp + "/x", FromRule, ""},
			{"private tmp entry", "/private/tmp/x", FromRule, ""},
			{"private db", "/private/var/db/x", FromRule, WhySystem},
		})
	}
	// TMPDIR that is /var/folders itself is not an exception.
	g = New(darwinWithTmpdir("/private/var/folders"))
	runCases(t, g, []osCase{{"folders entry", "/private/var/folders/x", FromRule, WhySystem}})
}

// Each entry that step P5 added to the folder sets is Protected, with all that it holds. The entries come from
// docs/research-macos.md and docs/research-linux.md (section 8 and the entries for internal/protect).
func TestGuardNewProtectedEntriesDarwin(t *testing.T) {
	f := env.NewFakeOS(env.Darwin, "")
	g := New(f)
	h := f.Folder(env.Home)
	app := h + "/Library/Application Support"
	var cases []osCase
	for _, p := range []string{"/var/log/x", "/var/folders/zz/C/x", "/etc/hosts", h + "/.cargo/bin/cargo", h + "/go/bin/tool",
		h + "/.local/share/uv/python/x", h + "/.local/share/uv/tools/x"} {
		cases = append(cases, osCase{"system " + p, p, FromRule, WhySystem})
	}
	for _, p := range []string{h + "/Library/Containers/com.docker.docker/Data/vms/0/data/Docker.raw",
		h + "/Library/Group Containers/g/x", h + "/Library/Caches/com.apple.Safari/x", h + "/Library/Preferences/pnpm/auth.ini",
		app + "/Google/Chrome/Default/Cookies", app + "/Google/Chrome Beta/x", app + "/Google/Chrome Dev/x",
		app + "/Google/Chrome Canary/x", app + "/Chromium/x", app + "/Microsoft Edge/x", app + "/BraveSoftware/x",
		app + "/Vivaldi/x", app + "/Firefox/Profiles/x", app + "/Code/User/settings.json", app + "/JetBrains/IntelliJIdea2025.1/x",
		app + "/Claude/x", app + "/Cursor/x", h + "/.vscode/extensions/x", h + "/.vscode-shared/x", h + "/.docker/config.json"} {
		cases = append(cases, osCase{"private " + p, p, FromRule, WhySecret})
	}
	cases = append(cases,
		osCase{"tmp itself", "/tmp", FromRule, WhyRoot},
		osCase{"tmp entry", "/tmp/x", FromRule, ""},
		osCase{"cargo parent", h + "/.cargo", FromRule, WhyContains},
		osCase{"cargo registry", h + "/.cargo/registry/src", FromRule, ""},
		osCase{"go module cache", h + "/go/pkg/mod", FromRule, ""},
		osCase{"application support of code", app + "/Code", FromRule, WhyContains},
		osCase{"code cache", app + "/Code/Cache", FromRule, ""},
		osCase{"temp folder is still allowed", f.Folder(env.Temp) + "/x", FromRule, ""},
	)
	runCases(t, g, cases)
}

func TestGuardNewProtectedEntriesLinux(t *testing.T) {
	f := env.NewFakeOS(env.Linux, "")
	g := New(f)
	h := f.Folder(env.Home)
	var cases []osCase
	for _, p := range []string{h + "/.cargo/bin/cargo", h + "/go/bin/tool", h + "/.local/share/uv/python/x",
		h + "/.local/share/uv/tools/x", h + "/.local/share/pypoetry/x"} {
		cases = append(cases, osCase{"system " + p, p, FromRule, WhySystem})
	}
	for _, p := range []string{h + "/.config/google-chrome/Default/Cookies", h + "/.config/google-chrome-beta/x",
		h + "/.config/google-chrome-unstable/x", h + "/.config/google-chrome-canary/x", h + "/.config/google-chrome-for-testing/x",
		h + "/.config/chromium/x", h + "/.config/microsoft-edge/x", h + "/.config/BraveSoftware/x", h + "/.config/vivaldi/x",
		h + "/.config/Code/User/settings.json", h + "/.config/JetBrains/IntelliJIdea2025.1/x", h + "/.config/Cursor/x",
		h + "/.config/pypoetry/auth.toml", h + "/.config/containers/storage.conf", h + "/.config/docker/x",
		h + "/.config/gcloud/x", h + "/.local/share/JetBrains/x", h + "/.local/share/akonadi/x",
		h + "/.local/share/docker/x", h + "/.local/share/gnome-boxes/images/x", h + "/.local/share/libvirt/images/x",
		h + "/.local/share/Steam/steamapps/common/x", h + "/.vscode/extensions/x", h + "/.vscode-shared/x",
		h + "/.docker/config.json", h + "/.wine/drive_c/x", h + "/.steam/x"} {
		cases = append(cases, osCase{"private " + p, p, FromRule, WhySecret})
	}
	cases = append(cases,
		osCase{"cargo parent", h + "/.cargo", FromRule, WhyContains},
		osCase{"cargo registry", h + "/.cargo/registry/src", FromRule, ""},
		osCase{"go module cache", h + "/go/pkg/mod", FromRule, ""},
		osCase{"chrome cache tree", h + "/.cache/google-chrome/Default/Cache", FromRule, ""},
		osCase{"code cache", h + "/.config/Code/Cache", FromRule, ""},
		osCase{"uv cache", h + "/.cache/uv", FromRule, ""},
		osCase{"nuget cache", h + "/.local/share/NuGet/v3-cache", FromRule, ""},
	)
	runCases(t, g, cases)
}
