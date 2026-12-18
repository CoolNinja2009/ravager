# Ravager design

Status: version 1 of the design (2026-12-18). The owner made the decisions that have the mark "(owner)".

Ravager is a command-line tool that finds disk space that the user can get back. It gives a reason for each
item. It is one program file. It has no UI: Conqueror (the file manager in `..\Conqueror`) builds a UI over
it. The requirements came from `..\Conqueror\docs\plans\m16-cleaner.md`.

## 1. Decisions

- Ravager is a command-line tool only, shipped as one program file (owner).
- The language is Go (owner). The training tools are in Python and are not shipped.
- The ranker is a hybrid: a small neural network and a tree model (owner).
- The program has no large runtime. It has its own inference code. The rule pack and the models are inside the
  program file (`go:embed`).
- The models only sort and explain. Only a rule or a detector can put an item in the Safe group.
- Ravager never deletes permanently. The `clean` command moves items to the Recycle Bin.
- Ravager reads file names, sizes, dates and attributes only. It never reads file contents, with one
  exception: the marker files of projects (for example `package.json`) can be checked for existence only.
- Ravager sends nothing off the device. It has no network code.

## 2. What it finds

| Category | Examples | Source |
|---|---|---|
| `build` | `target`, `node_modules`, `build*`, `bin`, `obj`, `.vs`, `__pycache__`, `.venv` | Project detectors |
| `shader` | DirectX, NVIDIA, AMD, Intel, Steam and game engine shader caches | Rule pack |
| `appcache` | Caches of apps, browsers and Electron apps | Rule pack |
| `pkgcache` | npm, pnpm, pip, uv, cargo, Go, NuGet, Gradle, Maven caches | Rule pack |
| `ai` | Hugging Face hub, Ollama and LM Studio models, sessions and logs of AI tools | Rule pack |
| `orphan` | Folders that an uninstalled app left | Orphan detector |
| `leftover` | Old installers, crash dumps, Windows Error Reporting files, old logs | Rule pack and detectors |
| `stale` | Large files and folders that nobody used for a long time | Staleness detector |
| `unknown` | Folders that look like a cache but that no rule lists | Neural network |

## 3. Groups

Each candidate is in one group. A path that is Protected is never a candidate.

- **safe**: a rule or a detector says that the item is regenerable, and no model or check disagrees.
- **review**: old, orphaned, not regenerable, or found by a model only.
- **protected**: never offered. The check for Protected runs last, on each candidate, in one place
  (`internal/protect`). No other code can skip it.

Protected paths (version 1):

- The roots and system folders: a drive root, `%SystemRoot%`, `%ProgramFiles%`, `%ProgramFiles(x86)%`, the user
  profile folder itself, `%APPDATA%`, `%LOCALAPPDATA%` and `%PROGRAMDATA%` themselves.
- User work: Desktop, Documents, Pictures, Music, Videos and their contents, unless a project detector matches a
  regenerable folder of a project in them. In that case only that folder can be a candidate.
- Secrets: `.ssh`, `.gnupg`, `.aws`, `.azure`, `.kube`, password stores, crypto wallets, browser profile data
  that is not a cache (`Login Data`, `Cookies`, `Bookmarks`, `Local Storage`, `IndexedDB`).
- Game saves and virtual machine disks (`*.vhdx`, `*.vmdk`, `*.vdi`, `*.qcow2`).
- Tracked files of a git working tree, and each `.git` folder.
- The memory, settings and credential files of AI tools (for example `.claude\*.json`, `CLAUDE.md`, `memory`).
  The session logs of AI tools are `review`, not `safe`.
- The data folder of Ravager itself.

## 4. Architecture

```
cmd/ravager/        The commands. No logic here: parse the arguments, call the packages, write the output.
internal/env/       The environment: variables, known folders, the clock. Tests give a fake one.
internal/scan/      The walker. Phase 1: a fast parallel walk. Phase 2: the exact size of a candidate.
internal/rules/     The rule pack: load, check, match known locations. rules/pack/*.yaml is embedded.
internal/detect/    Project detectors, the orphan detector, the staleness detector.
internal/apps/      The installed apps (Uninstall registry keys, Store packages) and the processes that run.
internal/protect/   The Protected check. The last gate before the output.
internal/rank/      Features, the neural network, the tree model, the reason text. Models are embedded.
internal/feedback/  The Keep and Clean decisions of the user, and the exclusion list.
internal/recycle/   The move to the Recycle Bin. The only package that changes the disk.
internal/out/       The JSON lines writer and the text writer.
train/              Python: the label generator, the training, the export of the models. Not shipped.
testdata/, tools/   Fixtures and the fixture maker.
```

Rules for the code:

- Only `internal/recycle` can delete, move or rename a file of the user. A test fails the build when another
  package imports the functions that do this (`os.Remove`, `os.RemoveAll`, `os.Rename`).
- All access to the environment goes through `internal/env`. No package calls `os.Getenv` or `os.UserHomeDir`
  directly. Thus a test can give a fake profile, and no test scans the real profile of the developer.
- Windows-only code is in files with the suffix `_windows.go`. Each has a `_other.go` file that compiles on
  other systems, so a macOS port needs no change in the callers.
- Dependencies: the Go standard library, `golang.org/x/sys` and one YAML library (`gopkg.in/yaml.v3`). Ask the
  owner before you add another dependency.

## 5. The scanner

Phase 1 is a parallel walk with a fixed number of workers (default: the number of CPUs, maximum 16).

- For each folder entry, take the name, the size, the write time, the creation time and the attributes from the
  folder listing. Do not open each file.
- **Reparse points.** If an entry has `FILE_ATTRIBUTE_REPARSE_POINT`, do not go into it and do not add its size.
  This covers junctions, symbolic links and mount points. Read the raw attribute: do not depend on the mode bits
  of Go, because their meaning changed between Go versions. Write a `skipped` line with `"why":"reparse"`.
- **Cloud files.** An entry with `FILE_ATTRIBUTE_RECALL_ON_DATA_ACCESS` or `FILE_ATTRIBUTE_OFFLINE` is
  online-only. Count it as 0 bytes on the disk, and never open it.
- **Access denied.** Write a `skipped` line with `"why":"denied"` and continue. The exit code is then 2.
- **Long paths.** Use the `\\?\` prefix, so paths longer than 260 characters work.
- Keep a compact record for each folder only (not for each file): total size, file count, newest write time,
  counts by file extension group, and a sample of at most 32 file names. Millions of files must not use
  gigabytes of memory.
- The scanner can stop when the context is cancelled (Ctrl+C, or the host program closes the pipe).

Phase 2 runs only on candidate folders. It finds the exact size: it counts a file with more than one hard link
one time (by volume serial number and file index), and it uses the allocated size where Windows gives it.

The last-use time: read the last access time only when the volume records it (`NtfsDisableLastAccessUpdate`).
Else use the newest write time.

## 6. The rule pack

The rule pack is YAML in `internal/rules/pack/`, embedded in the program. It has a version (`YYYY.MM.N`). A
user file `rules.d\*.yaml` in the data folder of Ravager can add rules. A user rule can never make a Protected
path a candidate.

```yaml
version: 2026.12.1
rules:
  - id: nvidia-dxcache
    app: NVIDIA driver
    category: shader
    group: safe              # safe or review
    regenerable: true
    paths:
      - '%LOCALAPPDATA%\NVIDIA\DXCache'
      - '%LOCALAPPDATA%\NVIDIA\GLCache'
    running: []              # process names. If one runs, write blocked_by and do not clean
    min_age_days: 0          # optional. Only entries older than this are counted
    note: The driver makes these files again when a game starts.
projects:
  - id: rust-cargo
    marker: Cargo.toml       # a file that identifies the project folder
    dirs: [target]           # the regenerable folders next to the marker
    category: build
  - id: node
    marker: package.json
    dirs: [node_modules, .next, .nuxt, dist/.cache]
    category: build
```

- A path can use environment variables and the wildcards `*` and `?` in one path segment. `**` is not allowed.
- The loader refuses a pack with an unknown key, a relative path, a path that is Protected, or a duplicate `id`.
- A project folder is `safe` only if it is regenerable and, when it is in a git working tree, git does not
  track files in it. Find this with `git ls-files` for that folder if `git` is installed. Without git, the
  group is `review`.
- The age of a project is the newest write time of the files outside its regenerable folders. A project that
  was changed in the last 14 days gives `review`, with the reason `project_active`.

## 7. The output (version 1)

`ravager scan --json` writes one JSON object on each line of standard output. Errors for people go to standard
error. The format has the version number `"v":1`. A change that breaks a reader needs a new number.

```json
{"v":1,"type":"hello","tool":"ravager","version":"0.1.0","rules":"2026.12.1","models":"none"}
{"v":1,"type":"progress","dirs":1200,"files":48211,"bytes":9120331222,"path":"C:\\Users\\u\\AppData"}
{"v":1,"type":"candidate","id":"c1","path":"C:\\Users\\u\\AppData\\Local\\NVIDIA\\DXCache","kind":"dir",
 "size":734003200,"files":812,"group":"safe","category":"shader","app":"NVIDIA driver","rule":"nvidia-dxcache",
 "regenerable":true,"reasons":["rule","regenerable","age_days:210"],
 "text":"Shader cache of NVIDIA driver. Made again when necessary. Last used 7 months ago.",
 "newest_write":"2026-05-20T10:11:12Z","last_used":"2026-05-20T10:11:12Z",
 "score_safe":0.99,"score_want":0.91,"blocked_by":[]}
{"v":1,"type":"skipped","path":"C:\\Users\\u\\link","why":"reparse"}
{"v":1,"type":"done","candidates":41,"bytes_safe":18200000000,"bytes_review":7300000000,"elapsed_ms":8400,
 "skipped":3}
```

(The candidate object is one line in the real output.)

- `id` is stable for one path: a hash of the normalised path. A host uses it in `clean --from`.
- `reasons` are codes for programs. `text` is one or two sentences for people, in plain English.
- When no model is loaded, `score_safe` and `score_want` come from the rules: see section 9.
- Without `--json`, `scan` writes a table for people, sorted by size.

Exit codes: `0` success, `1` wrong usage, `2` success but some folders were skipped, `3` failure.

Commands:

| Command | Job |
|---|---|
| `scan [paths] [--json] [--category c,...] [--min-size n]` | Find the candidates. Without paths, scan the known locations and the fixed drives |
| `explain <path> [--json]` | Give the group, the scores and the reasons for one path, also when it is not a candidate |
| `clean --from <file> [--dry-run] [--json]` | Move the listed candidates to the Recycle Bin |
| `feedback <keep or clean or keep-always> <path>` | Record a decision of the user |
| `rules [--json]` | List the rules and the detectors, with the version of the rule pack |
| `version` | Write the versions of the tool, the rule pack and the models |

## 8. The clean

`clean` reads candidates from a file (the `candidate` lines of an earlier scan, or a list of `id` values with
paths). For each item, immediately before the move:

1. Normalise the path and run the Protected check again.
2. Run the rule or the detector for this path again. The item must still be a candidate of the same group.
   This closes the gap between the scan and the clean (the user can put new files there in that time).
3. Check that no process of `running` runs. If one runs, skip the item and name the process.
4. Check that the path and each parent is not a reparse point.
5. Move the item to the Recycle Bin. If the Recycle Bin cannot take it, skip it and say why. Never delete
   permanently.

`--dry-run` does steps 1 to 4 and writes what step 5 would do. Without `--from`, `clean` does nothing: there is
no "clean all" command. In Conqueror, the host does the removal through its own transfer engine, and uses
`explain` for the checks of steps 1 to 4.

## 9. The hybrid ranker

Two scores for each candidate, each from 0 to 1:

- `score_safe`: the removal does no damage (the item is regenerable, or nothing uses it).
- `score_want`: this user wants to remove it (size, age, and the earlier decisions of the user).

Before the models exist, the scores come from a fixed table: a `safe` rule gives 0.95, a `review` item 0.5,
and `score_want` rises with the size and the age. The output then says `"models":"none"`.

### 9.1 The neural network (names)

Job: tell what a folder looks like, from names only. It finds caches of apps that no rule lists.

- **Input.** The last 6 segments of the path, and a sample of at most 32 file names in the folder.
- **Tokens.** Each name is made lower case. Digits runs longer than 3 become `#`. Hex runs longer than 7 become
  `<hex>`, GUIDs become `<guid>`. Then take the character trigrams of the name, and hash each trigram into one
  of 4,096 buckets. No vocabulary file is necessary.
- **Model.** An embedding table of 4,096 x 32. The vector of a name is the mean of its trigram vectors. The path
  vector is the weighted mean of the segment vectors (a learned weight for each of the 6 positions). The
  content vector is the mean of the file name vectors. Add 12 shape features (name lengths, share of hex names,
  share of names with no extension, number of different extensions, and so on). Then a network of two layers
  (76 to 64 to 32, ReLU) and an output of 9 classes with softmax.
- **Classes.** `cache`, `build`, `log`, `temp`, `model_data`, `user_work`, `app_binary`, `config`, `other`.
- **Size.** About 140,000 parameters. As 8-bit numbers, the file is about 150 KB. One folder takes
  microseconds on one CPU core.
- **File format.** `RVNN1`: a header with the version and the tensor shapes, then the tensors in little-endian
  order. The Go code reads it with no library.

### 9.2 The tree model (decision)

Job: join the network output with the numeric signals, and give the two scores.

- **Inputs.** The 9 class probabilities of the network. Size (log), file count (log), mean file size, days from
  the newest write, days from the last use, depth of the path, shares of the file extension groups, "a rule
  matched", "regenerable", "in a git working tree", "ignored by git", "owner app installed", "owner app runs",
  the category, and the feedback counts of the user for this category and this app.
- **Model.** Gradient-boosted trees (LightGBM in the training), one model for each score, at most 200 trees of
  depth 6. Probabilities are calibrated.
- **File format.** `RVGB1`: flat arrays of feature index, threshold, left, right and leaf value for each tree.
  The Go evaluator is about 100 lines.
- **Reasons.** For each candidate, write the three inputs that moved the score most, as `reasons` codes. Use
  the path contribution of each tree (the "Saabas" method), which is exact enough and fast.

### 9.3 Gates (models can never make an item safe)

1. A candidate from a rule or a detector starts in the group of that rule.
2. If `score_safe` is less than 0.5, a `safe` item becomes `review`, with the reason `model_doubt`.
3. A folder that only the network found (class `cache`, `build`, `log` or `temp` with a probability of 0.9 or
   more, and no rule) becomes a `review` candidate with the category `unknown`. It is never `safe`.
4. The Protected check runs after all of this.

### 9.4 Training

- **Labels without people.** The label generator makes examples from: the rule pack and other rule databases
  (class from the rule category), the project detectors (class `build`), the Protected list (class
  `user_work` and `config`), the install folders of apps (class `app_binary`), and scans of fixture machines
  and of the PC of the developer. A scan stays on that PC. Only names are stored, in `train/data/` (not in git).
- **Hard cases.** Add pairs that look alike but differ, for example `Cache` (regenerable) and `CachedData` of a
  game launcher that holds downloaded game files.
- **Split by app.** Put all examples of one app in the same part (train, validation or test). Else the test
  result is too good, because the network remembers the app name.
- **Target.** On the test part: for the class `user_work`, no example gets a `cache`, `build`, `log` or `temp`
  probability of 0.9 or more. This number is more important than the total accuracy.
- **Parity test.** The export writes 200 examples with the output of the Python model. A Go test checks that
  the Go inference gives the same output (difference less than 0.001).
- No data leaves the PC. There is no telemetry.

### 9.5 Learning on the device

`feedback` writes one line to `feedback.jsonl` in the data folder. From these lines Ravager makes counts for
each rule, app, category and parent folder. The counts are inputs of the tree model, so the scores of this user
change with no new training. `keep-always` adds the path to the exclusion list. An excluded path is never a
candidate.

## 10. Tests

- The fixture maker `tools/mkfixture` (Go) makes a fake profile and fake projects in a temporary folder: seeded
  caches, build output, an orphan, a junction to a "precious" folder, hard links, a long path, non-Latin names,
  a Protected set, and `expected.json`.
- Each test of `scan` and `clean` runs on a fixture with a fake environment. A test must never use the real
  profile. `internal/env` fails when a test did not set a fake environment.
- **The junction test.** A candidate folder contains a junction to a folder with a file. After `clean`, that
  file must exist.
- **The Protected test.** A rule pack that lists Protected paths is refused. A scan of the Protected fixture
  gives 0 candidates.
- `go vet` and `go test ./...` must pass with no warnings before each commit.

## 11. Sequence of the work

| Step | Content | Difficulty |
|---|---|---|
| 1 | The module, `env`, `out`, the scanner (phase 1), `protect`, the fixture maker, `scan --json` | normal |
| 2 | The rule pack loader and the first rules. The project detectors. `rules`, `explain` | normal |
| 3 | The research note becomes rules: shader, app, browser, package manager and AI tool locations | normal |
| 4 | Phase 2 sizes (hard links, allocated size). Installed apps, orphans, staleness, `blocked_by` | hard |
| 5 | `clean` with the Recycle Bin, the re-checks and the junction test | hard |
| 6 | `train/`: the label generator, the network, the trees, the export. Go inference and the parity test | hard |
| 7 | `feedback`, the exclusion list, the feedback inputs | normal |
| 8 | Conqueror: `clean.c` and `ui_clean.c` (in the Conqueror repository) | normal |

Exit criteria of version 1: on the fixture, Ravager finds all seeded `safe` items, offers no Protected item,
leaves the target of the junction unchanged, and a full scan of the reference PC ends in a measured time with
less than 300 MB of memory.
