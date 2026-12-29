package rules

import (
	"strings"
	"testing"

	"ravager/internal/env"
	"ravager/internal/protect"
)

// steamEnv is the fake environment of Windows with a Steam library in the default folder, one from the registry and
// one drive to search.
func steamEnv() *env.Fake {
	f := fakeFor(env.Windows)
	l := env.LayoutFor(env.Windows, env.Inputs{Getenv: f.Getenv, Steam: "d:/games/steam", Drives: []string{`E:\`}})
	f.Sets = l.Sets
	return f
}

// TestRuleOfEachApp checks which rule names the folder of an app. A rule with the name of the app wins over the
// general Electron rule.
func TestRuleOfEachApp(t *testing.T) {
	f := steamEnv()
	g := protect.New(f)
	p, err := Loader{Env: f, Guard: g}.LoadEmbedded()
	if err != nil {
		t.Fatal(err)
	}
	roam, local := f.Folder(env.AppData), f.Folder(env.LocalAppData)
	teams := local + `\Packages\MSTeams_8wekyb3d8bbwe\LocalCache\Microsoft\MSTeams`
	steam := f.Folder(env.ProgramFilesX86) + `\Steam`
	for _, c := range []struct{ path, id, group string }{
		{roam + `\discord\Cache`, "discord-cache", "safe"},
		{roam + `\discordptb\Code Cache`, "discord-code-cache", "safe"},
		{roam + `\discordcanary\GPUCache`, "discord-gpu-cache", "safe"},
		{roam + `\Slack\Cache`, "slack-cache", "safe"},
		{roam + `\Code\Cache`, "vscode-cache", "safe"},
		{roam + `\Code - Insiders\DawnGraphiteCache`, "vscode-gpu-cache", "safe"},
		{roam + `\Code\CachedData`, "vscode-cached-data", "safe"},
		{roam + `\Code\CachedExtensionVSIXs`, "vscode-cached-vsix", "safe"},
		{roam + `\Code\logs`, "vscode-logs", "review"},
		{roam + `\SomeApp\Cache`, "electron-cache", "review"},
		{roam + `\SomeApp\logs`, "app-logs", "review"},
		{local + `\SomeApp\logs`, "app-logs", "review"},
		{roam + `\Microsoft\Teams\Cache`, "teams-classic-cache", "safe"},
		{teams + `\EBWebView\WV2Profile_tfw\Cache`, "teams-cache", "safe"},
		{teams + `\EBWebView\WV2Profile_tfw\GPUCache`, "teams-gpu-cache", "safe"},
		{local + `\Spotify\Data`, "spotify-data", "review"},
		{local + `\Packages\SpotifyAB.SpotifyMusic_zpdnekdrzrea0\LocalCache\Spotify\Data`, "spotify-data", "review"},
		{local + `\Steam\htmlcache\Default\Cache`, "steam-web-cache", "safe"},
		{steam + `\steamapps\shadercache`, "steam-shader-cache", "review"},
		{`D:\games\steam\steamapps\shadercache`, "steam-shader-cache", "review"},
		{`E:\SteamLibrary\steamapps\downloading`, "steam-downloading", "review"},
		{`E:\Games\Steam\steamapps\shadercache`, "steam-shader-cache", "review"},
		{f.Folder(env.ProgramData) + `\Microsoft\Windows\WER\ReportArchive`, "wer-report-queue", "review"},
		{local + `\conda\conda\pkgs`, "conda-pkgs", "review"},
		{local + `\Composer`, "composer-cache", "safe"},
		{local + `\Mozilla\Firefox\Profiles\a.default\cache2`, "firefox-cache2", "review"},
		{local + `\Vivaldi\User Data\Default\Cache`, "vivaldi-cache", "review"},
		{local + `\Opera Software\Opera Stable\Cache`, "opera-cache", "review"},
	} {
		r := p.Find(c.path)
		if r == nil || r.ID != c.id || r.Group != c.group {
			t.Errorf("%s: %+v, want %s (%s)", c.path, r, c.id, c.group)
			continue
		}
		if res := g.Check(c.path, protect.FromRule, protect.Content{}); res.Protected {
			t.Errorf("%s is Protected (%s)", c.path, res.Why)
		}
	}
	// No rule names the data of the user or the installed games.
	for _, path := range []string{roam + `\discord\Local Storage`, roam + `\Slack\IndexedDB`, roam + `\Code\User`,
		roam + `\Code\Backups`, local + `\Spotify\Storage`, teams, steam, steam + `\steamapps`, steam + `\steamapps\common`,
		steam + `\userdata`, `E:\SteamLibrary\steamapps\common`, roam + `\Composer`} {
		if r := p.Find(path); r != nil {
			t.Errorf("%s: the rule %s names it", path, r.ID)
		}
	}
	for _, path := range []string{steam, steam + `\steamapps`, steam + `\steamapps\common\Game`, steam + `\userdata`} {
		if res := g.Check(path, protect.FromRule, protect.Content{}); !res.Protected {
			t.Errorf("%s is not Protected", path)
		}
	}
}

func TestSafeRuleOfAnAppNeedsAProofOrAProcess(t *testing.T) {
	f := steamEnv()
	p, err := Loader{Env: f, Guard: protect.New(f)}.LoadEmbedded()
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range p.Rules {
		for _, app := range []string{"discord", "slack", "vscode", "teams", "steam", "spotify"} {
			if strings.HasPrefix(r.ID, app) && len(r.Running) == 0 {
				t.Errorf("the rule %s names no process", r.ID)
			}
		}
	}
}

func TestSteamVariableWithNoLibrary(t *testing.T) {
	l, f := loader(t)
	f.Sets[env.SetSteam] = nil
	p, err := l.Parse([]byte("rules:\n  - id: x\n    app: A\n    category: shader\n    group: review\n    paths: ['%STEAM_LIBRARY%\\a']\n"), false)
	if err != nil || len(p.Rules) != 1 || len(p.Rules[0].Patterns) != 0 {
		t.Fatalf("%v %+v", err, p)
	}
	if _, err := l.Parse([]byte("rules:\n  - id: x\n    app: A\n    category: shader\n    group: review\n    paths: ['%STEAM_LIBRARY%\\%TEMP%']\n"), false); err == nil {
		t.Error("a second variable is accepted")
	}
}
