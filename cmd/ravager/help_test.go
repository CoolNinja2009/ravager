package main

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"ravager/internal/env"
)

// TestHelpTextOfEachSystem checks the help text of each system through a fake environment. The fake has no
// disk: the help commands stop before they read the pack.
func TestHelpTextOfEachSystem(t *testing.T) {
	for _, os := range []env.OS{env.Windows, env.Darwin, env.Linux} {
		e := env.NewFakeOS(os, "/fake")
		for _, cmd := range []string{"scan", "clean", "unfold", "feedback"} {
			var o, er bytes.Buffer
			if code := run(context.Background(), []string{cmd, "--help"}, nil, &o, &er, e); code != 0 {
				t.Fatalf("%s %s: code %d %s", os, cmd, code, er.String())
			}
			text := o.String()
			if !strings.HasPrefix(text, "Usage: ravager "+cmd) {
				t.Errorf("%s %s: wrong head: %.40q", os, cmd, text)
			}
			if strings.Contains(text, "{{") {
				t.Errorf("%s %s: a mark was not replaced", os, cmd)
			}
			if os == env.Windows {
				continue
			}
			if strings.Contains(text, "Recycle Bin") {
				t.Errorf("%s %s: names the Recycle Bin", os, cmd)
			}
			for _, bad := range []string{`\`, "AppData", "259", "ProgramData", ".exe"} {
				if strings.Contains(text, bad) {
					t.Errorf("%s %s: has %q", os, cmd, bad)
				}
			}
			if cmd == "clean" || cmd == "unfold" {
				if !strings.Contains(text, "Trash") {
					t.Errorf("%s %s: does not name the Trash", os, cmd)
				}
			}
		}
		// The help of the Windows text names the Recycle Bin and the fold.
		var o, er bytes.Buffer
		run(context.Background(), []string{"clean", "--help"}, nil, &o, &er, e)
		if has := strings.Contains(o.String(), "Recycle Bin"); has != (os == env.Windows) {
			t.Errorf("%s clean: Recycle Bin text is %v", os, has)
		}
		if has := strings.Contains(o.String(), "259"); has != (os == env.Windows) {
			t.Errorf("%s clean: fold text is %v", os, has)
		}
	}
}
