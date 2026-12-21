package engine

import (
	"reflect"
	"testing"

	"ravager/internal/env"
)

// A path of the user inside an installed app, an app data folder or a tool folder of the home gives no project
// search: the node_modules and bin folders there are part of an app (Conqueror "Find space to clean here").
func TestWithoutAppRoots(t *testing.T) {
	st := env.StyleOf(env.Windows)
	apps := []string{`C:\Program Files`, `C:\Users\u\AppData\Local\Programs`, `C:\Users\u\AppData\Local`, `C:\Users\u\AppData\Roaming`}
	home := `C:\Users\u`
	roots := []string{
		`C:\Program Files\App`,                        // inside an app folder
		`C:\Users\u\AppData\Local`,                    // the app data folder itself
		`C:\Users\u\AppData\Local\inmusic\app-1.39.1`, // a Squirrel app in the app data
		`C:\Users\u\.vscode\extensions`,               // a tool folder of the home
		`C:\Users\u\scoop\apps`,                       // scoop
		`C:\Users\u\Documents\Projects`,               // work of the user: stays
		`C:\Users\u`,                                  // the home: stays (the walk skips the folders inside)
		`D:\src`,                                      // another drive: stays
		`C:\Users\u\AppDataX`,                         // a name that only starts like an app folder: stays
	}
	got := withoutAppRoots(st, roots, apps, home)
	want := []string{`C:\Users\u\Documents\Projects`, `C:\Users\u`, `D:\src`, `C:\Users\u\AppDataX`}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("withoutAppRoots:\n got %q\nwant %q", got, want)
	}
}
