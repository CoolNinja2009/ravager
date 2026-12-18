package protect

import (
	"testing"

	"ravager/internal/env"
)

func TestCheck(t *testing.T) {
	f := env.NewFake(`C:\fx`)
	g := New(f)
	h := f.Folder(env.Home)
	cases := []struct {
		name   string
		path   string
		origin Origin
		want   string // empty means not Protected
	}{
		{"drive root", `C:\`, FromRule, WhyRoot},
		{"home", h, FromRule, WhyRoot},
		{"appdata", h + `\AppData\Roaming`, FromRule, WhyRoot},
		{"localappdata", h + `\AppData\Local`, FromRule, WhyRoot},
		{"programdata", `C:\fx\ProgramData`, FromRule, WhyRoot},
		{"windows tree", `C:\fx\Windows\Temp`, FromRule, WhySystem},
		{"program files", `C:\fx\Program Files\App`, FromRule, WhySystem},
		{"parent of home", `C:\fx\Users`, FromRule, WhyContains},
		{"documents", h + `\Documents`, FromRule, WhyUserWork},
		{"documents file", h + `\Documents\notes.txt`, FromRule, WhyUserWork},
		{"documents file, project origin", h + `\Documents\notes.txt`, FromProject, ""},
		{"documents itself, project origin", h + `\Documents`, FromProject, WhyUserWork},
		{"project folder in documents", h + `\Documents\proj\node_modules`, FromProject, ""},
		{"project folder in documents, rule", h + `\Documents\proj\node_modules`, FromRule, WhyUserWork},
		{"desktop", h + `\Desktop`, FromRule, WhyUserWork},
		{"pictures", h + `\Pictures\a`, FromRule, WhyUserWork},
		{"ssh", h + `\.ssh`, FromRule, WhySecret},
		{"ssh in project", h + `\source\x\.ssh`, FromProject, WhySecret},
		{"aws file", h + `\.aws\credentials`, FromRule, WhySecret},
		{"login data", h + `\AppData\Local\Google\Chrome\User Data\Default\Login Data`, FromRule, WhySecret},
		{"indexeddb", h + `\AppData\Roaming\App\IndexedDB`, FromRule, WhySecret},
		{"git folder", h + `\source\x\.git`, FromProject, WhyGit},
		{"git inside", h + `\source\x\.git\objects`, FromProject, WhyGit},
		{"saved games", h + `\Saved Games\G`, FromRule, WhyGameSave},
		{"vm disk file", h + `\source\a.vhdx`, FromRule, WhyVMDisk},
		{"claude root", h + `\.claude`, FromRule, WhyAIConfig},
		{"claude memory", h + `\.claude\projects\p\memory`, FromRule, WhyAIConfig},
		{"claude json", h + `\.claude\settings.json`, FromRule, WhyAIConfig},
		{"claude md", h + `\source\p\CLAUDE.md`, FromProject, WhyAIConfig},
		{"claude sessions", h + `\.claude\projects\p`, FromRule, ""},
		{"own data", h + `\AppData\Local\Ravager\rules.d`, FromRule, WhyOwnData},
		{"shader cache", h + `\AppData\Local\D3DSCache`, FromRule, ""},
		{"electron cache", h + `\AppData\Roaming\Slack\Cache`, FromRule, ""},
		{"long prefix", `\\?\` + h + `\.ssh`, FromRule, WhySecret},
		{"case", `c:\FX\users\U\documents`, FromRule, WhyUserWork},
	}
	for _, c := range cases {
		r := g.Check(c.path, c.origin, Content{})
		if r.Why != c.want || r.Protected != (c.want != "") {
			t.Errorf("%s: %s -> %+v, want %q", c.name, c.path, r, c.want)
		}
	}
}

func TestVMDiskContent(t *testing.T) {
	f := env.NewFake(`C:\fx`)
	g := New(f)
	p := f.Folder(env.Home) + `\source\p\target`
	if g.Check(p, FromProject, Content{}).Protected {
		t.Fatal("plain folder is Protected")
	}
	if r := g.Check(p, FromProject, Content{VMDisks: 1}); r.Why != WhyVMDisk {
		t.Fatalf("got %+v", r)
	}
}

func TestBadOrigin(t *testing.T) {
	g := New(env.NewFake(`C:\fx`))
	if !g.Check(`C:\x\y`, Origin(9), Content{}).Protected {
		t.Fatal("an unknown origin must be Protected")
	}
}
