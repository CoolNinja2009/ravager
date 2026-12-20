package protect

import (
	"testing"

	"ravager/internal/env"
)

func TestCheck(t *testing.T) {
	f := env.NewFakeOS(env.Windows, `C:\fx`)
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
	f := env.NewFakeOS(env.Windows, `C:\fx`)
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
	g := New(env.NewFakeOS(env.Windows, `C:\fx`))
	if !g.Check(`C:\x\y`, Origin(9), Content{}).Protected {
		t.Fatal("an unknown origin must be Protected")
	}
}

func TestSecretContentOnlyForRules(t *testing.T) {
	g := New(env.NewFakeOS(env.Windows, `C:\fx`))
	p := `C:\fx\Users\u\AppData\Local\App\Cache`
	if r := g.Check(p, FromRule, Content{Secrets: 1}); !r.Protected || r.Why != "contains_secret" {
		t.Fatalf("rule: %+v", r)
	}
	if r := g.Check(p, FromRule, Content{}); r.Protected {
		t.Fatalf("no secret: %+v", r)
	}
	pp := `C:\fx\Users\u\source\x\node_modules`
	if r := g.Check(pp, FromProject, Content{Secrets: 5}); r.Protected {
		t.Fatalf("project: %+v", r)
	}
}

func TestKeyFileNamesAndAIState(t *testing.T) {
	f := env.NewFakeOS(env.Windows, `C:\fx`)
	g := New(f)
	h := f.Folder(env.Home)
	cases := []struct {
		path string
		want string
	}{
		{h + `\x\id_rsa`, WhySecret},
		{h + `\x\id_ed25519.pub`, WhySecret},
		{h + `\x\server.pem`, WhySecret},
		{h + `\x\a.pfx`, WhySecret},
		{h + `\x\a.p12`, WhySecret},
		{h + `\x\a.kdbx`, WhySecret},
		{h + `\.ollama\models`, ""},
		{h + `\.ollama`, WhyAIConfig},
		{h + `\.ollama\id_ed25519`, WhySecret},
		{h + `\.ollama\config.json`, WhyAIConfig},
		{h + `\.codex\config.toml`, WhyAIConfig},
		{h + `\.codex\auth.lock`, WhyAIConfig},
		{h + `\.codex\cap_sid`, WhyAIConfig},
		{h + `\.codex\.sandbox-secrets`, WhyAIConfig},
		{h + `\.codex\installation_id`, WhyAIConfig},
		{h + `\.codex\memories`, WhyAIConfig},
		{h + `\.codex\memories_1.sqlite`, WhyAIConfig},
		{h + `\.codex\sub\state_5.sqlite`, WhyAIConfig},
		{h + `\.codex\logs_2.sqlite-wal`, WhyAIConfig},
		{h + `\.claude\shell-snapshots`, ""},
		{h + `\.claude\debug`, ""},
		{h + `\.claude\file-history`, ""},
		{h + `\AppData\Local\Temp\claude`, ""},
	}
	for _, c := range cases {
		if r := g.Check(c.path, FromRule, Content{}); r.Why != c.want {
			t.Errorf("%s -> %+v, want %q", c.path, r, c.want)
		}
	}
}

func TestReviewOnly(t *testing.T) {
	f := env.NewFakeOS(env.Windows, `C:\fx`)
	g := New(f)
	la := f.Folder(env.LocalAppData)
	v := la + `\pypoetry\Cache\virtualenvs`
	for _, p := range []string{v, v + `\proj-py3.12`} {
		if !g.ReviewOnly(p) {
			t.Errorf("%s is not review only", p)
		}
	}
	for _, p := range []string{la + `\pypoetry\Cache`, la + `\pypoetry\Cache\artifacts`, la + `\npm-cache`} {
		if g.ReviewOnly(p) {
			t.Errorf("%s is review only", p)
		}
	}
	for _, p := range []string{la + `\pypoetry`, la + `\pypoetry\Cache`} {
		if r := g.Check(p, FromRule, Content{}); r.Why != WhyContains {
			t.Errorf("%s -> %+v, want contains_protected", p, r)
		}
	}
	if r := g.Check(la+`\pypoetry\Cache\artifacts`, FromRule, Content{}); r.Protected {
		t.Errorf("artifacts is Protected: %+v", r)
	}
	if r := g.Check(v, FromRule, Content{}); r.Protected {
		t.Errorf("the folder itself must be offered as review: %+v", r)
	}
}

// TestOwnDataFolderFollowsVariable: the folder that RAVAGER_DATA_DIR names is Protected as own_data, for each
// system. The default folder is no more the own data folder then.
func TestOwnDataFolderFollowsVariable(t *testing.T) {
	for _, c := range []struct {
		os   env.OS
		root string
		dir  string
		sep  string
	}{
		{env.Windows, `C:\fx`, `C:\fx\ovr\Rav`, `\`},
		{env.Darwin, "/fx", "/fx/ovr/rav", "/"},
		{env.Linux, "/fx", "/fx/ovr/rav", "/"},
	} {
		f := env.NewFakeOS(c.os, c.root)
		def := f.Folder(env.DataDir)
		f.SetVar(env.DataDirVar, c.dir)
		g := New(f)
		for _, p := range []string{c.dir, c.dir + c.sep + "rules.d", c.dir + c.sep + "feedback.jsonl"} {
			if r := g.Check(p, FromRule, Content{}); r.Why != WhyOwnData || !r.Protected {
				t.Errorf("%s %s: %+v", c.os, p, r)
			}
		}
		if r := g.Check(def+c.sep+"rules.d", FromRule, Content{}); r.Why == WhyOwnData {
			t.Errorf("%s: the default folder is still own data", c.os)
		}
	}
}
