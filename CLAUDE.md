# Claude guide to Ravager

Ravager is a command-line disk cleaner in Go. Read `DESIGN.md` before you change code. It has the
architecture, the output format, the safety rules and the sequence of the work.

## Safety rules (these have priority over all other rules)

- **Never run `ravager clean` on real folders of the owner during development.** Use a fixture folder only.
  The reason: a bug can move real files of the owner to the Recycle Bin.
- **Never let a test use the real user profile.** Each test sets a fake environment (`internal/env`).
- Only `internal/recycle` can delete, move or rename a file of the user.
- Ravager never deletes permanently, and it never follows a junction or a symbolic link.
- A model can never put an item in the `safe` group. Only a rule or a detector can do this.
- A real scan of the PC of the owner (`ravager scan`) only reads, and is permitted. Do not put its output in
  git, because it contains personal folder names.

## Build and test

```powershell
go build -o bin/ravager.exe ./cmd/ravager
go vet ./...
go test ./...
```

## Work rules

- Fable does not write code (the owner pays for the tokens). Fable plans difficult designs only. Sonnet writes
  the normal steps. Opus writes the steps that `DESIGN.md` marks as hard.
- Commit each finished piece that builds and passes its tests. Do not push unless the owner asks.
- Dependencies: the Go standard library, `golang.org/x/sys` and `gopkg.in/yaml.v3`. Ask the owner before you
  add another dependency.
- Write all English text (documents, comments, commit messages, the text of the tool) in ASD-STE100 Simplified
  Technical English: short sentences, the active voice, one word for one meaning. Use "folder", not
  "directory".
- Keep this file and `DESIGN.md` correct when the code changes.

## Map

The map of the packages is in section 4 of `DESIGN.md`. `internal/apps` lists the processes that run (for
`blocked_by`) and builds the evidence names of the installed apps (`apps.go`, registry in `sources_windows.go`).
The built-in detectors (orphan, stale, old-installer) are in `internal/detect/builtin.go` (ids, thresholds, skip
list of system folders) and `internal/engine/builtin.go` (the pipeline). The exact reader and the measure of phase 2 are in `internal/scan/exact_windows.go` and
`internal/scan/measure.go`. The readers of macOS and Linux are in `internal/scan/attr_unix.go` (fast),
`exact_unix.go`, `stat_linux.go`, `stat_darwin.go`, `volume_*.go` (the access time for each volume) and `final_linux.go`,
`final_darwin.go`. Their decisions (mount points, online-only, creation and access time) are pure code in
`internal/scan/stat.go`, which the tests on Windows run. `docs/research.md` has the sources of the rules and
the licenses of other tools. `docs/checks.md` has the checks that a rule can name as `source: test:<id>`; the same ids are in
`internal/rules/pack/checks.txt`. `NOTICE.md` has the notice of kondo. The list of secret names is in `internal/scan/secret.go`.
The clean pipeline (the file reader and the checks before each move) is in `internal/engine/clean.go`. The
barriers of the bin are in `internal/recycle/recycle.go`, the real bin (IFileOperation, the progress sink, the `$I`
check, `PathLimit`) in `internal/recycle/shell`, the Trash of Linux and macOS in `internal/recycle/trash` (the logic in
`trash.go` without a build tag, the real file operations in `ops_*.go`), and the fake bin of the tests in
`internal/recycle/fakebin`. The one rename that never replaces an entry is `recycle.RenameNoReplace` (`rename.go`).
The fold for long paths (the plan, the fold, the undo and `Unfold`) is in `internal/recycle/fold.go`. Tests with the real
Recycle Bin need `RAVAGER_REAL_BIN=1` and use fixture items only. Never empty the Recycle Bin.
