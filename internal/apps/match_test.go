package apps

import (
	"testing"
)

func TestMatchNames(t *testing.T) {
	ev := &Evidence{}
	ev.AddWords("Visual Studio Code")
	ev.AddWords("Google Chrome")
	ev.AddWords("Adobe Inc.")
	ev.Add("Go")
	ev.Add("Discord")
	ev.Add("Mozilla Firefox")
	cases := []struct {
		name string
		want bool
	}{
		{"Code", true},          // a word of the DisplayName, equal
		{"visual-studio", true}, // "visualstudio" is in the full name and has 12 characters
		{"studio", true},        // a word (6 characters)
		{"Go", true},            // equal to the name Go
		{"Goo", false},          // 3 characters: only equality
		{"Google", true},        // a word
		{"GoogleUpdater", true}, // contains the word google (6 characters)
		{"Adobe", true},         // a word of the Publisher
		{"discord", true},       // case is not important
		{"Discord PTB", true},   // contains discord (7 characters)
		{"Disc", false},         // 4 characters: equality only
		{"Firefox", true},       // contained in mozillafirefox, 7 characters
		{"Fire", false},         // 4 characters, contained: no
		{"Slack", false},        // no evidence
		{"", false},
	}
	for _, c := range cases {
		if _, got := ev.Match(c.name); got != c.want {
			t.Errorf("Match(%q) = %v, want %v", c.name, got, c.want)
		}
	}
	if !MatchNorm("abcde", "xabcdex") || MatchNorm("abcd", "xabcdx") || !MatchNorm("abcd", "abcd") || MatchNorm("go", "google") {
		t.Fatal("MatchNorm")
	}
}

func TestProgramOf(t *testing.T) {
	for _, c := range []struct{ in, exe, dir string }{
		{`"C:\Program Files\Tool\bin\tool.exe" /S`, "tool", "bin"},
		{`C:\Apps\Foo Bar\foo.exe,0`, "foo", "Foo Bar"},
		{`MsiExec.exe /X{1234}`, "", ""},
		{`C:\Windows\System32\rundll32.exe x.dll`, "", ""},
		{`C:\app.exe`, "app", ""},
		{``, "", ""},
	} {
		exe, dir := ProgramOf(c.in)
		if exe != c.exe || dir != c.dir {
			t.Errorf("ProgramOf(%q) = %q, %q; want %q, %q", c.in, exe, dir, c.exe, c.dir)
		}
	}
}
