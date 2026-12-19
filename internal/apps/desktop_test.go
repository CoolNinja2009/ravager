package apps

import (
	"reflect"
	"testing"
)

func TestParseDesktop(t *testing.T) {
	in := "# a comment\n[Desktop Entry]\nType=Application\nName=Paintbox\nName[de]=Malkasten\nExec=/opt/paintbox/bin/paintbox --new %U\n" +
		"TryExec=paintbox\nName=Second\n\n[Desktop Action new]\nName=New window\nExec=paintbox --other\r\n"
	got := ParseDesktop([]byte(in))
	want := Desktop{Name: "Paintbox", Exec: "/opt/paintbox/bin/paintbox --new %U", TryExec: "paintbox"}
	if got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
	// Keys outside the group are not read.
	if got := ParseDesktop([]byte("[Other]\nName=x\nExec=y\n")); got != (Desktop{}) {
		t.Errorf("other group: %+v", got)
	}
	if got := ParseDesktop([]byte("Name=x\n[Desktop Entry]\nName=y\n")); got.Name != "y" {
		t.Errorf("key before the group: %+v", got)
	}
	if got := ParseDesktop(nil); got != (Desktop{}) {
		t.Errorf("nil: %+v", got)
	}
	if got := ParseDesktop([]byte("[Desktop Entry]\r\nName=Crlf\r\nExec=crlf %f\r\n")); got.Name != "Crlf" || got.Exec != "crlf %f" {
		t.Errorf("crlf: %+v", got)
	}
}

func TestExecPrograms(t *testing.T) {
	cases := []struct {
		exec string
		want []string
	}{
		{"firefox %u", []string{"firefox"}},
		{"/usr/bin/firefox --new-window %U", []string{"firefox"}},
		{`"/opt/My App/bin/my app" --flag %F`, []string{"my app"}},
		{"env VAR=x LANG=C program --opt %f", []string{"program"}},
		{"env -u HOME /opt/x/prog arg", []string{"HOME", "prog"}}, // not sure about the option: more names
		{"VAR=1 prog", []string{"prog"}},
		{`sh -c "exec /opt/foo/foo %U"`, []string{"exec"}},
		{`bash -c 'cd /tmp && foo'`, []string{"cd"}},
		{"/bin/sh /opt/x/start.sh", []string{"start.sh"}},
		{"flatpak run --branch=stable --command=foo org.example.Foo @@u %U @@", []string{"flatpak", "org.example.Foo"}},
		{"%U", nil},
		{"", nil},
		{`"unfinished quote prog`, []string{"unfinished quote prog"}},
		{`env "A=b c" prog`, []string{"prog"}},
		{"/opt/app/App.AppImage --no-sandbox", []string{"App.AppImage"}},
		{"program%U", []string{"program"}},
		{`prog\ with\ space x`, []string{"prog with space"}},
	}
	for _, c := range cases {
		got := ExecPrograms(c.exec)
		if !reflect.DeepEqual(got, c.want) && !(len(got) == 0 && len(c.want) == 0) {
			t.Errorf("ExecPrograms(%q) = %q, want %q", c.exec, got, c.want)
		}
	}
}

func TestExecProgramsNeverPanics(t *testing.T) {
	for _, s := range []string{`"`, `'`, `\`, `env`, `env -`, `sh -c`, `sh -c ""`, `flatpak run`, `a"b`, `%`, `%%`, `env env env env env env`,
		`sh -c "sh -c \"sh -c 'sh -c foo'\""`} {
		_ = ExecPrograms(s)
	}
}
