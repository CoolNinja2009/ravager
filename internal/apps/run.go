package apps

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"time"
)

// RunTimeout is the time limit for a program that Ravager starts to read the list of installed packages.
const RunTimeout = 5 * time.Second

// maxRunOutput is the largest output that Ravager keeps from such a program.
const maxRunOutput = 8 << 20

var errTooMuch = errors.New("the program gave too much output")

// limitWriter keeps the first max bytes and then gives an error.
type limitWriter struct {
	buf bytes.Buffer
	max int
}

func (w *limitWriter) Write(p []byte) (int, error) {
	if w.buf.Len()+len(p) > w.max {
		return 0, errTooMuch
	}
	return w.buf.Write(p)
}

// runReadOnly starts a program with a fixed list of arguments (no shell, no input) and gives its output. It
// stops the program after the time limit. The caller must pick a program that only reads.
func runReadOnly(exe string, args []string, limit time.Duration, max int) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, args...)
	w := &limitWriter{max: max}
	cmd.Stdout = w
	cmd.Stdin = nil
	cmd.Env = append(cmd.Environ(), "LC_ALL=C")
	if err := cmd.Run(); err != nil {
		return nil, err
	}
	return w.buf.Bytes(), nil
}

// rpmArgs is the fixed list of arguments for rpm: one package name for each line.
var rpmArgs = []string{"-qa", "--qf", `%{NAME}\n`}

// queryRPM runs "rpm -qa --qf '%{NAME}\n'" when rpm is on PATH. It gives the names. failed is true when rpm
// exists and does not finish well. When rpm is not there, it gives nothing and no failure.
func queryRPM(lookPath func(string) (string, error)) (names []string, failed bool) {
	exe, err := lookPath("rpm")
	if err != nil {
		return nil, false
	}
	out, err := runReadOnly(exe, rpmArgs, RunTimeout, maxRunOutput)
	if err != nil {
		return nil, true
	}
	return ParseNameLines(out), false
}
