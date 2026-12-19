package apps

import (
	"path/filepath"
	"reflect"
	"testing"

	"ravager/internal/env"
)

func TestRunningMatches(t *testing.T) {
	long := "gnome-shell-calendar-server" // 27 bytes
	cases := []struct {
		os         env.OS
		want, proc string
		match      bool
	}{
		// Windows: the case is not important, no cut.
		{env.Windows, "cargo.exe", "Cargo.EXE", true},
		{env.Windows, "cargo.exe", "cargo", false},
		{env.Windows, long, long[:15], false},
		{env.Windows, long, long[:16], false},
		// macOS: the case is not important. A name of the rule that is longer than 16 bytes matches the first 16.
		{env.Darwin, "Xcode", "xcode", true},
		{env.Darwin, "Xcode", "Xcod", false},
		{env.Darwin, "Google Chrome Helper (Renderer)", "Google Chrome He", true},
		{env.Darwin, "Google Chrome Helper (Renderer)", "google chrome he", true},
		{env.Darwin, "Google Chrome Helper (Renderer)", "Google Chrome H", false},
		{env.Darwin, "Google Chrome Helper (Renderer)", "Google Chrome Hel", false},
		{env.Darwin, "Google Chrome Hel", "Google Chrome He", true}, // 17 bytes: the first 16
		{env.Darwin, "Google Chrome He", "Google Chrome Hel", false},
		{env.Darwin, long, long[:15], false},
		// Linux: the case is important. A name longer than 15 bytes matches the first 15.
		{env.Linux, "cargo", "cargo", true},
		{env.Linux, "cargo", "Cargo", false},
		{env.Linux, "MSBuild", "msbuild", false},
		{env.Linux, long, long[:15], true},
		{env.Linux, long, long[:14], false},
		{env.Linux, long, long[:16], false},
		{env.Linux, long, "GNOME-SHELL-CAL", false},
		{env.Linux, long[:16], long[:15], true}, // 16 bytes: longer than 15
		{env.Linux, long[:15], long[:15], true},
		{env.Linux, "short", "short-longer", false},
	}
	for _, c := range cases {
		if got := RunningMatches(c.os, c.want, c.proc); got != c.match {
			t.Errorf("RunningMatches(%s, %q, %q) = %v, want %v", c.os, c.want, c.proc, got, c.match)
		}
	}
}

func TestProcNamesLinux(t *testing.T) {
	cases := []struct {
		comm, cmdline, exe string
		want               []string
	}{
		{"firefox\n", "/usr/lib/firefox/firefox\x00-contentproc\x00", "/usr/lib/firefox/firefox", []string{"firefox"}},
		{"node\n", "node\x00/opt/app/server.js\x00", "/usr/bin/node", []string{"node"}},
		{"electron\n", "/opt/Slack/slack\x00--type=zygote\x00", "/opt/Slack/slack (deleted)", []string{"electron", "slack"}},
		{"", "", "", nil},
		{"sh\n", "", "/usr/bin/dash", []string{"sh", "dash"}},
		{"a b\n", "\x00", "", []string{"a b"}},
	}
	for _, c := range cases {
		got := ProcNamesLinux([]byte(c.comm), []byte(c.cmdline), c.exe)
		if !reflect.DeepEqual(got, c.want) && !(len(got) == 0 && len(c.want) == 0) {
			t.Errorf("ProcNamesLinux(%q, %q, %q) = %q, want %q", c.comm, c.cmdline, c.exe, got, c.want)
		}
	}
}

func TestProcNamesLinuxTitle(t *testing.T) {
	// A process can write a title in cmdline: the base name of the first word is a name too.
	got := ProcNamesLinux([]byte("nginx\n"), []byte("nginx: master process /usr/sbin/nginx -g daemon on;\x00"), "")
	found := false
	for _, g := range got {
		found = found || g == "nginx"
	}
	if !found {
		t.Errorf("no name nginx in %q", got)
	}
}

func TestScanProc(t *testing.T) {
	root := t.TempDir()
	mk := func(pid, comm, cmdline string) {
		put(t, filepath.Join(root, pid, "comm"), comm)
		put(t, filepath.Join(root, pid, "cmdline"), cmdline)
	}
	mk("1", "systemd\n", "/sbin/init\x00splash\x00")
	mk("42", "firefox\n", "/usr/lib/firefox/firefox\x00")
	mk("43", "firefox\n", "/usr/lib/firefox/firefox\x00-contentproc\x00")
	mk("self", "nope\n", "nope\x00")
	mkdir(t, filepath.Join(root, "99")) // a process with no readable file (another user)
	put(t, filepath.Join(root, "cpuinfo"), "x")
	got := ScanProc(root)
	for _, w := range []string{"systemd", "init", "firefox"} {
		found := 0
		for _, g := range got {
			if g == w {
				found++
			}
		}
		if found != 1 {
			t.Errorf("%q is in the list %d times: %q", w, found, got)
		}
	}
	for _, g := range got {
		if g == "nope" {
			t.Error("a folder that is not a number is a process")
		}
	}
	if got := ScanProc(filepath.Join(root, "missing")); len(got) != 0 {
		t.Errorf("a missing proc folder gave %q", got)
	}
}

func TestParseProcArgs2(t *testing.T) {
	good := []byte{2, 0, 0, 0}
	good = append(good, "/Applications/Foo Bar.app/Contents/MacOS/Foo\x00\x00\x00/Applications/Foo Bar.app/Contents/MacOS/Foo\x00-x\x00"...)
	p, ok := ParseProcArgs2(good)
	if !ok || p != "/Applications/Foo Bar.app/Contents/MacOS/Foo" {
		t.Errorf("got %q %v", p, ok)
	}
	for name, b := range map[string][]byte{"nil": nil, "short": {1, 0, 0}, "only argc": {1, 0, 0, 0}, "empty path": {1, 0, 0, 0, 0, 0}} {
		if p, ok := ParseProcArgs2(b); ok || p != "" {
			t.Errorf("%s: got %q %v", name, p, ok)
		}
	}
	if p, ok := ParseProcArgs2(append([]byte{1, 0, 0, 0}, "/bin/x"...)); !ok || p != "/bin/x" {
		t.Errorf("no NUL at the end: %q %v", p, ok)
	}
}

func TestDarwinProcNames(t *testing.T) {
	got := DarwinProcNames("Google Chrome He", "/Applications/Google Chrome.app/Contents/Frameworks/Google Chrome Framework.framework/Helpers/Google Chrome Helper (Renderer).app/Contents/MacOS/Google Chrome Helper (Renderer)")
	for _, w := range []string{"Google Chrome He", "Google Chrome Helper (Renderer)", "Google Chrome"} {
		found := false
		for _, g := range got {
			found = found || g == w
		}
		if !found {
			t.Errorf("no %q in %q", w, got)
		}
	}
	if got := DarwinProcNames("launchd", ""); !reflect.DeepEqual(got, []string{"launchd"}) {
		t.Errorf("no path: %q", got)
	}
	if got := DarwinProcNames("", "/usr/bin/foo"); !reflect.DeepEqual(got, []string{"foo"}) {
		t.Errorf("no comm: %q", got)
	}
	if CString([]byte("abc\x00def")) != "abc" || CString([]byte("abc")) != "abc" || CString(nil) != "" {
		t.Error("CString")
	}
}

func TestRunningAppMatches(t *testing.T) {
	cases := []struct {
		os        env.OS
		app, proc string
		match     bool
	}{
		// All systems: as before.
		{env.Windows, "slack", "Slack.exe", true},
		{env.Windows, "slack", "slack", true},
		{env.Windows, "discord", "DiscordPTB.exe", true}, // 7 characters: a prefix
		{env.Windows, "code", "CodeHelper.exe", false},   // 4 characters: equality only
		{env.Linux, "slack", "Slack", true},
		{env.Darwin, "googlechrome", "Google Chrome Helper", true},
		// A process name that the system cut: the folder name starts with it.
		{env.Linux, "visualstudiocode", "visualstudiocod", true}, // 15 bytes
		{env.Linux, "visualstudiocode", "visualstudioco", false}, // 14 bytes: not cut
		{env.Linux, "visualstudiocode", "visualstudiocodX", false},
		{env.Darwin, "visualstudiocodex", "visualstudiocode", true}, // 16 bytes
		{env.Darwin, "visualstudiocodex", "visualstudiocod", false}, // 15 bytes: not cut on macOS
		{env.Windows, "visualstudiocode", "visualstudiocod", false},
		{env.Windows, "visualstudiocodex", "visualstudiocode", false},
		{env.Linux, "", "x", false},
	}
	for _, c := range cases {
		if got := RunningAppMatches(c.os, c.app, c.proc); got != c.match {
			t.Errorf("RunningAppMatches(%s, %q, %q) = %v, want %v", c.os, c.app, c.proc, got, c.match)
		}
	}
}
