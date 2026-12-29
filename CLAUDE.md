# Claude guide to Ravager

Ravager is a command-line disk cleaner in Go for Windows, macOS and Linux. Read `DESIGN.md` before you change
code. It has the architecture, the output format, the safety rules and the sequence of the work. Section 13 has
the design of the three systems.

## Safety rules (these have priority over all other rules)

- **Never run `ravager clean` on real folders of the owner during development.** Use a fixture folder only.
  The reason: a bug can move real files of the owner to the Recycle Bin or the Trash.
- **Never let a test use the real user profile.** Each test sets a fake environment (`internal/env`).
- Only `internal/recycle` can delete, move or rename a file of the user.
- Ravager never deletes permanently, and it never follows a junction or a symbolic link.
- A model can never put an item in the `safe` group. Only a rule or a detector can do this.
- A real scan of the PC of the owner (`ravager scan`) only reads, and is permitted. Do not put its output in
  git, because it contains personal folder names.
- Never empty the Recycle Bin or a Trash folder of the owner. Never add a plain rename (`os.Rename`) to
  `internal/recycle`: the only rename is `recycle.RenameNoReplace`, which never replaces an entry.
- The code of macOS and Linux ran only on two x86_64 virtual machines (`DESIGN.md` section 13.13). Say what ran
  and what did not. Run the tests there after each change of a `_darwin.go`, `_linux.go` or `_unix.go` file.

## Build and test

```powershell
go build -o bin/ravager.exe ./cmd/ravager
go vet ./...
go test ./...
go run ./tools/crosscheck
```

`crosscheck` builds and vets the code and the tests for `windows`, `darwin` and `linux` (`amd64` and `arm64`). It
must pass before each commit. It is the only check of the files with the suffix `_darwin.go`, `_linux.go` and
`_unix.go` on a Windows PC. There are no `_other.go` files, no cgo and no `unsafe` in the code of macOS and Linux.
Put each decision in a file with no build tag (pure code), so the tests on each host check it for the three
systems with `env.NewFakeOS`. Keep the files of one system thin.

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

The map of the packages is in section 4 of `DESIGN.md`. `internal/env` has the path style and the layout of each
system (`layout.go`: the known folders, the folder sets such as `system`, `private` and `orphan`, and the rule
variables). `internal/rules/spec.go` has the pack format for the three systems (`paths`, `running` and `source`
for each system); the loader checks the section of each system on each host. `internal/apps` lists the processes
that run (for `blocked_by`) and builds the evidence names of the installed apps (`apps.go`, registry in
`sources_windows.go`; for macOS and Linux the parsers `plist.go`, `desktop.go`, `packages.go`, `procfs.go`, the
sources `unix.go`, and the match of process names `procmatch.go`).
The built-in detectors (orphan, stale, old-installer) are in `internal/detect/builtin.go` (ids, thresholds, and
for each system the skip list of system folders and the installer names) and `internal/engine/builtin.go` (the
pipeline). The finder of empty folders and broken shortcuts is in
`internal/engine/finder.go`, and the reader of `.lnk` files in `internal/lnk`. The exact reader and the measure of phase 2 are in `internal/scan/exact_windows.go` and
`internal/scan/measure.go`. The readers of macOS and Linux are in `internal/scan/attr_unix.go` (fast),
`exact_unix.go`, `stat_linux.go`, `stat_darwin.go`, `volume_*.go` (the access time for each volume) and `final_linux.go`,
`final_darwin.go`. Their decisions (mount points, online-only, creation and access time) are pure code in
`internal/scan/stat.go`, which the tests on Windows run. `docs/research.md` has the sources of the rules and
the licenses of other tools. `docs/checks.md` has the checks that a rule can name as `source: test:<id>`; the same ids are in
`internal/rules/pack/checks.txt`. `LICENSE` has the MIT License of Ravager, and `NOTICE.md` has the notice of kondo. `docs/usage.md` has the details of the commands. The workflows are in `.github/workflows`: `ci.yml`, `codeql.yml`, `vulncheck.yml` and `release.yml` (a push to `main` that changes the program publishes a release, and `tools/next-version.sh` adds 1 to the last number; a manual run without `publish` makes the archives only). Each workflow has a list of paths: a change of a document starts nothing, except `docs/checks.md`, which a test reads.. The list of secret names is in `internal/scan/secret.go`.
The clean pipeline (the file reader and the checks before each move) is in `internal/engine/clean.go`. The
barriers of the bin are in `internal/recycle/recycle.go`, the real bin (IFileOperation, the progress sink, the `$I`
check, `PathLimit`) in `internal/recycle/shell`, the Trash of Linux and macOS in `internal/recycle/trash` (the logic in
`trash.go` without a build tag, the real file operations in `ops_*.go`), and the fake bin of the tests in
`internal/recycle/fakebin`. The fixture maker is `tools/mkfixture` (seeds in `fixture/seeds.go`, the times of the
seeds in `fixtime`). The help text of the commands is in `cmd/ravager/help.go`. The one rename that never replaces an entry is `recycle.RenameNoReplace` (`rename.go`).
The fold for long paths (the plan, the fold, the undo and `Unfold`) is in `internal/recycle/fold.go`.
The models (`DESIGN.md` section 9.6) are in `internal/rank`: `tokens.go` (the tokenizer, the same as
`train/tokens.py`), `nn.go` (RVNN1), `gb.go` (RVGB1, the Saabas contributions), `model.go` (the features, the
embedded files `model/*.rvnn`, `model/*.rvgb`, the Ranker), `path.go`. The gates and the network detector are
in `internal/engine/models.go`, the skip list of the network in `internal/detect/builtin.go`
(`IsNetworkSkipFor`). The training is in `train/` (Python; `train/README.md`). It writes the model files and
`internal/rank/testdata/parity.json`; after a new training, run `go test ./internal/rank` (the parity test).
`tools/getmodels` gets the models from Hugging Face (`models.json` has the revision and the SHA-256; the model files
also stay in git, because `go build` and Conqueror need them). `tools/namedump` writes the names of a read-only scan to `train/data/`.
The feedback of the user (`DESIGN.md` section 9.5) is in `internal/feedback` (the file `feedback.jsonl`, the
counts, the exclusion list, the only `O_APPEND`), the exclusion check in `internal/engine/feedback.go` (called at
the start of `run.evaluate`), the counts for the ranker in `internal/engine/models.go` (`feedbackCounts`), and
the command in `cmd/ravager/feedback.go`. The variable `RAVAGER_DATA_DIR` (`env.DataDirVar`, `layout.go`) replaces
the data folder; a test sets it with `Fake.SetVar`. `clean --stdin-cancel` (for Conqueror) is in `cmdClean`. The 8 feedback inputs of the trees are the last ones of
`rank.FeatureNames`; the safe model always gets them as 0. Tests of feedback set a fake `DataDir`: never write to
the real data folder of the owner. Never put `train/data/` in git: it has
the folder names of the owner. The tests that do not set `Engine.Ranker` use the fixed table ("models":"none");
the tests of `cmd/ravager` set `RAVAGER_MODELS=none`. Tests with the real
Recycle Bin need `RAVAGER_REAL_BIN=1` and use fixture items only. Never empty the Recycle Bin.
