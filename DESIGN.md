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
| `orphan` | Folders in `%APPDATA%`, `%LOCALAPPDATA%` and `LocalLow` that an uninstalled app left | Orphan detector |
| `leftover` | Old installers, crash dumps, Windows Error Reporting files, old logs | Rule pack and detectors |
| `stale` | Large files and folders in Downloads that nobody used for a long time | Staleness detector |
| `unknown` | Folders that look like a cache but that no rule lists | Neural network |

## 3. Groups

Each candidate is in one group. A path that is Protected is never a candidate.

- **safe**: a rule or a detector says that the item is regenerable, and no model or check disagrees.
- **review**: old, orphaned, not regenerable, or found by a model only.
- **protected**: never offered. The check for Protected runs last, on each candidate, in one place
  (`internal/protect`). No other code can skip it.

Protected paths (version 1):

- The roots and system folders: a drive root, `%SystemRoot%`, `%ProgramFiles%` and `%ProgramFiles(x86)%` with all that
  they hold, the user profile folder itself, `%APPDATA%`, `%LOCALAPPDATA%` and `%PROGRAMDATA%` themselves. A folder
  that holds one of these is Protected too (for example `C:\Users`), so a parent is never offered. A rule that needs
  a path in `%SystemRoot%` (for example `Windows\Temp`) needs an explicit exception in `internal/protect`.
- User work: Desktop, Documents, Pictures, Music, Videos and their contents, unless a project detector matches a
  regenerable folder of a project in them. In that case only that folder can be a candidate.
- Secrets: `.ssh`, `.gnupg`, `.aws`, `.azure`, `.kube`, password stores, crypto wallets, browser profile data
  that is not a cache (`Login Data`, `Cookies`, `Bookmarks`, `Local Storage`, `IndexedDB`), and key files
  (`id_rsa*`, `id_ed25519*`, `*.pem`, `*.pfx`, `*.p12`, `*.kdbx`). The list is in `internal/scan/secret.go`.
- **Content check.** The scanner counts the files and the folders with a secret name in the tree of a candidate.
  When the count is not 0 and the candidate comes from a rule, the candidate is Protected with the reason
  `contains_secret`. A candidate from a project detector does not get this check, because a package can have a name
  such as `cookies`. A rule of the embedded pack can have `packages: true` (see section 6). For such a rule the
  count is not passed to the guard, and the candidate has the reason `packages`.
- **Unread parts.** When the measure of a candidate cannot read a part of its tree (a skip that is not `reparse`),
  the content check did not see the whole tree. The group is then `review` with the reason `unread_part`.
- Game saves and virtual machine disks (`*.vhdx`, `*.vmdk`, `*.vdi`, `*.qcow2`).
- Each `.git` folder. A folder that holds files that git tracks is not Protected: it is `review` with the reason
  `git_tracked` (section 6).
- The memory, settings and credential files of AI tools (for example `.claude\*.json`, `CLAUDE.md`, `memory`).
  The AI roots are `.claude`, `.codex`, `.gemini`, `.cursor`, `.continue`, `.aider*` and `.ollama`. Below an AI root,
  these names are Protected at any depth (reason `ai_config`): `config.toml`, `auth.lock`, `cap_sid`,
  `.sandbox-secrets`, `installation_id`, `memories`, `memories_*`, `*.sqlite` and `*.sqlite-*`. `.ollama\models` is
  allowed (a review rule uses it). The session logs of AI tools are `review`, not `safe`.
- **Review-only folders.** A folder in this list can be offered only as `review`. The list has one entry:
  `%LOCALAPPDATA%\pypoetry\Cache\virtualenvs` (it holds the virtual environments of projects). A strict parent of
  such a folder is Protected (`contains_protected`), so `pypoetry\Cache` is never offered as a whole. The loader
  refuses a `group: safe` rule on a review-only path. The engine sets the group to `review` and adds the reason
  `review_only` for each candidate at or below the folder, whatever its rule or detector says.
- The data folder of Ravager itself.

## 4. Architecture

```
cmd/ravager/        The commands. No logic here: parse the arguments, call the packages, write the output.
internal/env/       The environment: variables, known folders, the clock, the fixed drives, and the setting
                    for the last access time (registry). Tests give a fake one.
internal/scan/      The walker. Phase 1: a fast parallel walk. Phase 2: the exact size of a candidate.
internal/rules/     The rule pack: load, check, match known locations. rules/pack/*.yaml is embedded.
internal/detect/    Project detectors. The built-in detectors (orphan, stale, old-installer): the ids, the
                    thresholds, the skip list of system folders and the installer names (builtin.go). The
                    engine runs them (engine/builtin.go).
internal/engine/    The candidate pipeline: rules and detectors, measure, git and age checks, scores, the one call of
                    protect, the sink. Also `explain`. (Added in step 2: cmd/ has no logic.)
internal/apps/      The installed apps (Uninstall registry keys, Store packages) and the processes that run.
                    The installed apps are a list of evidence names: the Uninstall keys (HKLM, WOW6432Node,
                    HKCU), the Store packages (folders and registry keys), the folders in the program folders
                    and one level below, and the processes. `Evidence.Match` is the match of section 5a.
internal/protect/   The Protected check. The last gate before the output.
internal/rank/      Features, the neural network, the tree model, the reason text. Models are embedded.
                    (Now: only the fixed score table of section 9 and the text of a candidate.)
internal/feedback/  The Keep and Clean decisions of the user, and the exclusion list.
internal/recycle/   The move to the Recycle Bin. The only package that changes the disk. recycle.Mover has the
                    barriers before and after the move around a Bin (an interface). recycle/shell is the real
                    bin (IFileOperation, Windows only). Only cmd/ravager imports it. recycle/fakebin is the bin
                    of the tests (a folder). The $I format of the bin is in recycle/irecord.go.
internal/out/       The JSON lines writer and the text writer.
train/              Python: the label generator, the training, the export of the models. Not shipped.
testdata/, tools/   Fixtures and the fixture maker (`tools/mkfixture`, the library is `tools/mkfixture/fixture`).
internal/archtest/  The tests of the rules below (no os.Remove outside recycle, no env access outside env, only
                    cmd/ravager imports recycle/shell, no non-test code imports recycle/fakebin).
```

`internal/env` also has the path helpers: `Long` (adds `\\?\`), `Short` (removes it), `Key` (the form that code
compares: no prefix, cleaned, lower case) and `MatchName` (the wildcards `*` and `?`, case not important).

Rules for the code:

- Only `internal/recycle` can delete, move or rename a file of the user. A test fails the build when another
  package calls the functions that do this (`os.Remove`, `os.RemoveAll`, `os.Rename`, and `DeleteFile`,
  `RemoveDirectory`, `MoveFile`, `MoveFileEx` and `SHFileOperation` of `windows` and `syscall`, also with the
  suffix `W`). Only `cmd/ravager` can import the real bin (`internal/recycle/shell`). The engine gets the bin
  through the interface `recycle.Bin`.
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
  of Go, because their meaning changed between Go versions. Write a `skipped` line with `"why":"reparse"` for a
  folder. A file that is a reparse point is ignored with no line. A reparse point is expected, so it does not
  change the exit code.
- **Cloud files.** An entry with `FILE_ATTRIBUTE_RECALL_ON_DATA_ACCESS` or `FILE_ATTRIBUTE_OFFLINE` is
  online-only. Count it as 0 bytes on the disk, and never open it.
- **Access denied.** Write a `skipped` line with `"why":"denied"` and continue. The exit code is then 2. Another
  read error gives `"why":"error"` (with the text in `"error"`) and the same exit code.
- **Long paths.** Use the `\\?\` prefix, so paths longer than 260 characters work.
- Keep a compact record for each folder only (not for each file): total size, file count, newest write time,
  counts by file extension group, and a sample of at most 32 file names. Millions of files must not use
  gigabytes of memory.
- The scanner can stop when the context is cancelled (Ctrl+C, or the host program closes the pipe).

Phase 2 (built in step 4a) runs only on candidate folders. `evaluate` in `internal/engine` measures each candidate
one time with `scan.MeasureExact`. The project search walk keeps the fast reader of phase 1.

- **The exact reader** (`scan.ReadDirExact`). It opens one handle on the folder (`FILE_LIST_DIRECTORY`,
  `FILE_FLAG_BACKUP_SEMANTICS | FILE_FLAG_OPEN_REPARSE_POINT`, all share modes) and reads the records of
  `FileIdBothDirectoryInfo` in a loop. Each entry has the name, the attributes, the logical size, the allocated
  size, the write time, the last access time, the creation time and the file ID. No file is opened. The reader refuses a folder
  handle that is itself a reparse point (a `skipped` line with `reparse`). The file ID is used only when the
  volume supports hard links (`FILE_SUPPORTS_HARD_LINKS`). Else it is 0.
- **Fall back.** When the call fails (a file system that does not support it), the reader uses the fast reader:
  the allocated size is the logical size and the file ID is 0. Before the fall back, the reader checks the folder
  itself without following a link (`os.ReadDir` follows a link). When the folder is a reparse point, or the check
  fails, the reader returns the error and does not fall back. The reparse, cloud and error rules above stay the
  same. `Config.ReadDir` replaces the reader in tests.
- **The notes of the table.** The table for people writes two counts on standard error: the folders that could not
  be read (`denied` or `error`) and the links that were not followed (`reparse`). A count of 0 gives no line.
- **The size.** `size` is the sum of the allocated sizes. A file ID counts one time in the tree of the candidate:
  two names of one file inside the tree are one file. The tree never crosses a reparse point, so it is on one
  volume and the file ID alone is the key. An entry with the ID 0 is never joined. The set of IDs exists only
  during the measure of one candidate. `files` counts the names.
- **Hard links to the outside** (the key `links`, section 6). The measure also opens each file
  (`FILE_READ_ATTRIBUTES` only, all share modes, `FILE_FLAG_OPEN_REPARSE_POINT`) on the workers of the walk, and
  reads the number of links. It never reads the content. A file with more links than the names in the tree is
  kept alive by a link outside. Its allocated bytes go to `shared`, not to `size`. Thus `size` is the space that a
  clean gives back. A file that cannot be opened counts as not shared. A sharing error, an access error or a file
  that went away gives no line. Another error gives one `skipped` line for the candidate and the reason
  `unread_part`.
- **The last use.** `env` reads `NtfsDisableLastAccessUpdate` (the low bit 0 means "recorded", also with the flag
  `0x80000000`). When the system records the last access time, `last_used` is the newest of the newest write and the
  newest access in the tree that counts. Else `last_used` is the newest write. `age_days` and `min_age_days` always
  use the write time.
- **Bulk days** (`scan/bulk.go`). A bulk reader is not a use: an antivirus scan, an indexer or a file manager that
  makes thumbnails reads many files on one day and sets their access time. On the reference PC, 110 of 192 files in
  Downloads had an access on one day, and the stale detector found none of 34 old entries. Thus the measure counts
  the access times of the files by day. A day is a bulk day when it has at least 10 files and at least 20 % of the
  files of the tree. Two days that follow each other are bulk days too when each has at least 10 files and the two
  together reach 20 % (a scan can cross midnight). The access time that counts is the newest one on a day that is
  not a bulk day. When all days are bulk days, no access time counts. For an entry directly in Downloads, the tree
  of a file is the set of files directly in Downloads. A folder in Downloads uses its own tree and also ignores the
  bulk days of the top level of Downloads (a small folder cannot show a bulk day itself).
- **Reasons.** `last_access` when an access time that counts made `last_used` newer than the write time.
  `bulk_access` when an access time was ignored that would have made `last_used` newer. When the access time
  changes nothing, the candidate has neither reason.

### 5a. The built-in detectors (step 4b)

These detectors are in the program, not in the rule pack. Their items are always `review` and not regenerable.
They run in a scan without paths, and in a scan with paths only for the entries inside the paths. `--category`
filters them. The engine builds the list of installed apps (`internal/apps`) at most one time for each scan and
each `explain`, and only when a built-in detector needs it. The Protected check uses the origin of a rule, so
the content check for secret names applies.

- **The match of a name with the installed apps.** Normalise both names (lower case, letters and digits only).
  Two names match when they are equal, or when one contains the other and the shorter one has 5 or more
  characters. A name also matches each word (3 or more characters) of a `DisplayName` or a `Publisher` with the
  same rule. Thus `Code` matches the word `Code` of `Visual Studio Code`, `Adobe` matches the Publisher
  `Adobe Inc.`, and `Go` does not match `Google`. When in doubt, the app counts as installed.
- **Orphan** (`orphan`, category `orphan`). The places are the folders directly in `%APPDATA%`, `%LOCALAPPDATA%` and
  `%USERPROFILE%\AppData\LocalLow`. A folder is a candidate when: no rule names it or a folder inside it (why
  `rule_inside`), it is not on the skip list of system folders (`system_folder`, `detect/builtin.go`), no
  evidence name matches it (`app_installed`, with the name in `evidence`), its `last_used` is older than
  `--orphan-days` (default 180, why `too_new`), it is not empty, and it is not Protected. Reasons: `detector`,
  `orphan`, `no_app`, `idle_days:<n>`. A left profile of an Electron app with `Local Storage` is Protected
  (`contains_secret`). This is intended for version 1.
- **Stale** (`stale`, category `stale`). The place is the folder Downloads (`FOLDERID_Downloads`): its direct
  entries, files and folders. An entry is a candidate when its `last_used` is older than `--stale-days` (default
  180) and its size is `--stale-min-size` (default 100 MiB) or more (why `too_new` or `too_small`). For an entry
  of Downloads, `last_used` is the newest of the write time, the creation time (the time of the download) and,
  when the system records it, the access time. For a folder it is the newest in the tree. Reasons: `detector`,
  `stale`, `idle_days:<n>`.
- **Old installer** (`old-installer`, category `leftover`). A file `*.exe`, `*.msi`, `*.msix`, `*.msixbundle` or
  `*.appx` in Downloads, of 1 MiB or more, with a `last_used` older than 30 days. The name without the extension,
  the version numbers and words such as `setup` or `x64` must have 5 or more characters and match an installed
  app. Reasons: `detector`, `installer`, `app_installed`. An entry that is stale and an installer is reported one
  time, as an installer.
- **Priority.** The scan publishes the rules first, then the built-in detectors, then the project detectors.
  `publish` refuses an item that overlaps a published item. Thus a stale folder of Downloads (nobody used it for
  180 days) is the item, and the project folders inside it are not listed. The project walk does not enter a
  published folder of a built-in detector. A project in a folder of Downloads that is not stale keeps its
  candidate. An orphan is not affected: a folder with a rule inside is never an orphan (`rule_inside`).
  Limit: `explain` of a project folder inside a stale folder still gives the project candidate.
- Downloads and LocalLow themselves are Protected (like `%APPDATA%`). Their entries are not Protected as a
  whole, but each Protected rule applies (a `*.pem` file or a `*.vhdx` file in Downloads is Protected).
- A file that is a reparse point or online-only is never a candidate (why `reparse` or `online_only`).

## 6. The rule pack

The rule pack is YAML in `internal/rules/pack/`, embedded in the program. It has a version (`YYYY.MM.N`). A
user file `rules.d\*.yaml` in the data folder of Ravager can add rules. A user rule can never make a Protected
path a candidate.

```yaml
version: 2026.12.3
rules:
  - id: nvidia-shader-cache
    app: NVIDIA driver
    category: shader
    group: safe              # safe or review. A safe rule needs regenerable: true
    regenerable: true
    paths:
      - '%LOCALAPPDATA%\NVIDIA\DXCache'
      - '%LOCALAPPDATA%\NVIDIA\GLCache'
    running: []              # process names. If one runs, write blocked_by and do not clean
    running_app: false       # optional. The folder above the matched folder has the name of the app
    links: false             # optional. The folder can share files with other folders through hard links
    min_age_days: 0          # optional. The newest write in the folder must be older than this
    source: test:nvidia-shader-cache   # an https URL of a primary source, or test:<check-id>. See below
    note: The driver makes these files again when a game starts.
projects:
  - id: rust-cargo
    app: Rust (Cargo)        # optional name for the text. The default is the id
    marker: Cargo.toml       # a file that identifies the project folder. A text or a list. Wildcards are allowed
    dirs: [target]           # the regenerable folders next to the marker. Wildcards are allowed
    category: build
    source: https://raw.githubusercontent.com/tbillington/kondo/master/kondo-lib/src/lib.rs
  - id: cmake
    marker: CMakeLists.txt
    dirs: ['build*']
    proof: CMakeCache.txt    # a folder is a candidate only when this file is in it
    category: build
  - id: dotnet-project
    marker: ['*.csproj', '*.fsproj']
    under: dotnet-solution   # the project is valid only at or below a folder that has the marker of this project
    dirs: [bin, obj]
    category: build
  - id: python
    marker: [pyproject.toml, requirements.txt]
    dirs: [.venv, .pytest_cache]
    deep: [__pycache__]      # also at any depth below the project folder
    category: build
```

- **Proof for a rule.** A rule can have `proof: [names]` (plain names, wildcards allowed, no paths). One of the names
  must be directly in the matched folder, or the folder is not a candidate (`explain` says `no_proof`). The
  Electron and browser rules use it, because a folder called `Cache` can belong to an app that is not a Chromium
  app (`Cache_Data`, `js` or `wasm`, `data_1` or `index` are the proof names).
- **Packages.** A rule can have `packages: true` for a cache of packages of other people (npm, pip, cargo, Go,
  Gradle, Maven and others). A package can have a name such as `cookies-1.0` or a test file `*.pem`, so the content
  check for secret names does not run for the candidate. The name check of the path and all other checks stay. Only
  the embedded pack can set the key: the loader refuses it in a user file of `rules.d`.
- **Running.** `running` lists process names. When one of them runs, the candidate gets the names in `blocked_by`
  and the reason `blocked` (compare without case). The group does not change. The engine takes one snapshot of the
  processes for each scan and for each `explain` (`internal/apps`).
- **Running app.** A rule with `running_app: true` (the Electron rules) blocks a candidate when a process name
  (without `.exe`, spaces removed, lower case) is equal to the name of the folder above the matched folder
  (normalised in the same way). When the normalised folder name has 6 or more characters, a process name that
  starts with it also blocks (`SlackLike Helper.exe` for `Slack Like`). A shorter name needs an equal process name,
  so `codex-windows-sandbox-service.exe` does not block `Code`. A folder name of fewer than 3 characters never
  blocks. This check can only add a block. User files can set the key.
- **Links.** A rule or a detector with `links: true` is a folder that can share files with other folders through
  hard links (a package store, or a project folder that a package manager fills from a store). The measure puts
  the files that a link outside keeps alive in `shared` (section 5). The pack sets it on `bun-cache`, `uv-cache`,
  `node` and `python-env`. User files can set the key.
- **Source.** Each rule and each detector of the embedded pack has the key `source`. The loader refuses an
  embedded rule without it. A source is an `https://` URL of a primary source (the documents or the source code of
  the tool), or `test:<check-id>`. A check is a read-only look at a real PC. Its id is one line in
  `internal/rules/pack/checks.txt`, and its row (path, what was found, verdict) is in `docs/checks.md`. A test
  checks that both lists are equal. A user file in `rules.d` can leave the source out. Ravager does not copy data
  from BleachBit or winapp2.ini. The marker table of kondo is in `NOTICE.md`.
- When two patterns name the same folder, the pattern without a wildcard in its last name wins (so
  `%TEMP%\NuGetScratch` is not taken by `%TEMP%\*`). A rule matches folders only, never a loose file.
- A path can use environment variables and the wildcards `*` and `?` in one path segment. `**` is not allowed.
- The loader refuses a pack with an unknown key, a relative path, a path that is Protected, a duplicate `id`,
  a version that differs between the files of the pack, or an `under` that names no project.
- The keys `app`, a list in `marker`, wildcards in `marker` and `dirs`, `deep`, `proof` and `under` of a project are
  extensions of the first design. A name in `marker`, `dirs`, `deep` and `proof` is one file or folder name, never
  a path. A pack has at most 64 project detectors.
- `min_age_days` works on the whole folder: the folder is a candidate only when its newest write is older than
  this number. (A count of only the old files would make the clean remove new files.)
- A folder is never a candidate when it is empty.
- A project folder is `safe` only if it is regenerable and, when it is in a git working tree, git does not
  track files in it. A project is in a git working tree when its folder or a parent has a `.git` entry. If `git`
  is on PATH, run `git -C <project> ls-files -- <folder>` and stop at the first line. If git lists a file, the
  group is `review` with the reason `git_tracked`. If git lists nothing, the reason is `git_untracked` and the
  group stays. If `git` is not on PATH, or it fails, the group is `review` with the reason `git_unknown`. A
  project outside a git working tree keeps the group of its detector.
- The age of a project is the newest write time of the files outside its regenerable folders (the matched
  folders, `.git`, and the folders `node_modules`, `.venv`, `__pycache__`, `.pytest_cache`, `.mypy_cache`,
  `.ruff_cache`, `.gradle`, `.vs`, `.next` and `.nuxt`). A project that was changed in the last 14 days gives
  `review`, with the reason `project_active`.
- The project walk does not enter: a matched regenerable folder (a separate walk with the same reparse rule
  measures it), `.git`, `%SystemRoot%`, `$Recycle.Bin`, `System Volume Information`, and the folders that the rules
  matched. When `scan` has no paths, the walk starts in the user profile folder and in each user-work known folder
  (Desktop, Documents, Pictures, Music, Videos) whose real path is outside the profile. With `--all-drives`, it also
  starts in the root of each fixed drive (`env` gives the drives: `GetLogicalDrives` and `DRIVE_FIXED`). No root is
  inside another root: a drive root replaces the profile root on that drive. A root that does not exist is left
  out. Without paths, the walk also does not enter `AppData` (installed apps have `node_modules` too), the folders
  of the profile that start with a dot (for example `.vscode\extensions`), `scoop`, the Program Files folders and
  `%PROGRAMDATA%`.

## 7. The output (version 1)

`ravager scan --json` writes one JSON object on each line of standard output. Errors for people go to standard
error. The format has the version number `"v":1`. A change that breaks a reader needs a new number.

```json
{"v":1,"type":"hello","tool":"ravager","version":"0.1.0","rules":"2026.12.3","models":"none"}
{"v":1,"type":"progress","dirs":1200,"files":48211,"bytes":9120331222,"path":"C:\\Users\\u\\AppData"}
{"v":1,"type":"candidate","id":"c1","path":"C:\\Users\\u\\AppData\\Local\\NVIDIA\\DXCache","kind":"dir",
 "size":734003200,"files":812,"group":"safe","category":"shader","app":"NVIDIA driver","rule":"nvidia-dxcache",
 "regenerable":true,"reasons":["rule","regenerable","age_days:210"],
 "text":"Shader cache of NVIDIA driver. Made again when necessary. Last used 7 months ago.",
 "newest_write":"2026-05-20T10:11:12Z","last_used":"2026-05-20T10:11:12Z",
 "score_safe":0.99,"score_want":0.91,"blocked_by":[]}
{"v":1,"type":"skipped","path":"C:\\Users\\u\\link","why":"reparse"}
{"v":1,"type":"done","candidates":41,"bytes_safe":18200000000,"bytes_review":7300000000,
 "bytes_blocked":734003200,"elapsed_ms":8400,"skipped":3}
```

(The candidate object is one line in the real output.)

- `id` is stable for one path: "c" and the first 12 hex digits of the SHA-256 of the normalised path (lower case,
  no `\\?\` prefix). A host uses it in `clean --from`. Paths in the output never have the prefix `\\?\`.
- `project` is optional. A candidate from a project detector has the project folder in it (the folder with the
  marker). Candidates from a rule have no `project`. This is a compatible addition, so the format stays version 1.
- The table for people has one line for each project: the project folder, the number of folders, the total size
  and the most cautious group (`review` before `safe`). A candidate with no project has one line. The JSON output
  has one line for each candidate.
- The table for people also joins candidates with no project when they have the same parent folder, the same
  `app` and the same group (two or more). The row has the parent folder, the total size, the rule id (or the app name
  when the rules differ) and ` (N folders)`. A project row shows at most two detector ids joined with `+`, then
  `...`, and ` (N folders)`. A project with one candidate is a normal row. JSON does not change.
- `reasons` start with the source (`rule` or `detector`), then `regenerable`, then codes such as `project:<id>`,
  `marker:<file>`, `proof:<file>`, `git_tracked`, `git_untracked`, `git_unknown`, `project_active`, `review_only`,
  `unread_part`, `age_days:<n>`, `last_access`, `bulk_access`, `shared_links`, `blocked` and `packages`.
- `size` is the allocated size that a clean gives back (section 5). `shared` (optional, omitted when 0) is the
  allocated size of the files that a hard link outside the folder keeps alive. These bytes are not in `size`. A
  candidate with `shared` has the reason `shared_links`.
- `last_used` is the newest of the write time and the access time that counts (section 5: no access on a bulk
  day). Reasons `last_access` and `bulk_access` (section 5).
- `blocked_by` lists the processes that run now and use the item (`running` and `running_app`, section 6). A
  blocked candidate has the reason `blocked`. Its group does not change.
- The `done` line has `bytes_blocked`: the sum of `size` of the blocked candidates. These bytes are in `bytes_safe`
  or `bytes_review` too. The sums use the new `size`.
- The table for people has a last column `BLOCKED BY` when at least one row has a process name. A joined row
  shows the union of the names.
- `reasons` are codes for programs. `text` is one or two sentences for people, in plain English.
- When no model is loaded, `score_safe` and `score_want` come from the rules: see section 9.
- Without `--json`, `scan` writes a table for people, sorted by size.

Exit codes: `0` success, `1` wrong usage, `2` success but some folders could not be read (a `skipped` line with
`denied` or `error`), `3` failure. A `skipped` line with `reparse` does not change the exit code. The `progress`
lines come from phase 1, which counts each name of a hard link. The `size` of a candidate comes from phase 2.

`explain --json` writes one line: `{"v":1,"type":"explain","path":...,"exists":...,"candidate":...,"protected":...,
"why":...,"item":{...},"evidence":...}`. The `item` has the fields of a candidate line. `why` is a code: `missing`,
`reparse`, `no_rule`, `empty`, `too_new`, `too_small`, `no_proof`, `system_folder`, `rule_inside`, `online_only`,
`app_installed` (then `evidence` has the name of the installed app that matched) or a Protected code (`root`, `system`, `user_work`, `contains_protected`, `secret`,
`contains_secret`, `game_save`, `vm_disk`, `git`, `ai_config`, `own_data`). `rules --json` writes a `rules` line, then a `rule` line for
each rule and a `detector` line for each project detector. These lines have the field `source`. Then it writes a
`builtin` line for each built-in detector, with `places` and `limits` (the thresholds after the options).

- `kind` is `dir` or `file`. Only the Downloads detectors give a file.
- The reasons of the built-in detectors are `detector`, `orphan`, `no_app`, `stale`, `installer`,
  `app_installed` and `idle_days:<n>` (days from `last_used`). They have no `age_days`.
- The table for people never joins a file row or a row with no app (a stale entry).

`clean --json` writes a `hello` line, one `clean` line for each item, and a `done` line (compatible additions to
version 1):

```json
{"v":1,"type":"clean","id":"c1a2b3c4d5e6f","path":"C:\\Users\\u\\AppData\\Local\\D3DSCache","kind":"dir",
 "size":5096,"group":"safe","rule":"d3d-shader-cache","result":"cleaned","blocked_by":[]}
{"v":1,"type":"clean","id":"c...","path":"...","kind":"dir","size":3000,"group":"review","rule":"crash-dumps",
 "result":"kept","why":"review_needs_flag","blocked_by":[]}
{"v":1,"type":"error","path":"...","why":"after_check","error":"the item is gone, but the Recycle Bin has no record of it"}
{"v":1,"type":"done","dry_run":false,"cleaned":1,"would_clean":0,"kept":1,"bytes_cleaned":5096,
 "bytes_would_clean":0,"bytes_kept":3000,"stopped":false,"elapsed_ms":420}
```

- `result` is `cleaned`, `would_clean` (with `--dry-run`) or `kept`. A kept item has `why` and can have `error`
  (details for people, for example an HRESULT of Windows). `blocked_by` names the processes when `why` is
  `blocked`.
- `kind`, `size`, `group` and `rule` come from the evaluation at clean time. An item that was kept before the
  evaluation has the values of the file and `size` 0. The `done` line has the sums of `size`.
- The `why` codes of clean: `id_mismatch`, `inside_other`, `missing`, `not_candidate`, `rule_changed`,
  `group_changed`, `kind_changed`, `review_needs_flag`, `blocked`, `reparse`, `cancelled`, a why code of explain
  (for example `contains_secret`, `too_new`, `no_proof`, `empty`) or a Protected code, and the codes of the bin:
  `not_fixed_drive`, `no_recycle_bin`, `too_large_for_bin`, `bin_full`, `bin_unknown`, `permanent_delete`,
  `path_too_long`, `unexpected_item`, `no_hold_link`, `in_use` and `move_failed`.
- An `error` line stops the run. Its `why` is `after_check` (the item is still there after a move that Windows
  reported, the item is gone without a record in the bin, or Windows reports a permanent delete) or
  `partial_move` (a move failed, and the folder has fewer files than before). The items after it are not
  processed, and `done` has `stopped: true`.
- Without `--json`, clean writes a table for people (RESULT, SIZE, GROUP, RULE, PATH, WHY) and a summary.
- The file of `clean --from` can be UTF-8 (with or without a BOM) or UTF-16 LE or BE with a BOM. Windows
  PowerShell 5.1 writes `scan --json > file` as UTF-16 LE. Text that is not valid stops the command before any
  move.
- `scan --out <file>` writes the JSON lines to a new file as UTF-8. It refuses a path that exists, so a scan never
  writes over a file. Without `--json`, the table for people also goes to standard output. With `--json`,
  standard output gets nothing. In PowerShell:

  ```powershell
  ravager scan --out scan.jsonl
  ravager clean --from scan.jsonl --dry-run
  ```
- Exit codes of clean: `0` all items moved (or would move), `1` wrong usage or a bad file (nothing moved), `2`
  success but some items were kept, `3` failure (an `error` line, a cancel, or the output cannot be written).

Commands:

| Command | Job |
|---|---|
| `scan [paths] [--json] [--out file] [--category c,...] [--min-size n] [--all-drives]` | Find the candidates. Without paths, scan the known locations of the rules, and search for projects in the user profile folder and in the user-work known folders outside it. `--all-drives` also searches each fixed drive (not with paths). With paths, the project search is limited to them, and a rule reports only the folders inside them |
| `scan ... [--orphan-days n] [--stale-days n] [--stale-min-size n]` | The thresholds of the built-in detectors (section 5a). `explain` and `rules` take them too |
| `explain <path> [--json]` | Give the group, the scores and the reasons for one path, also when it is not a candidate |
| `clean --from <file> [--dry-run] [--review] [--json]` | Move the listed candidates to the Recycle Bin (section 8). Also takes the thresholds of the built-in detectors |
| `feedback <keep or clean or keep-always> <path>` | Record a decision of the user |
| `rules [--json]` | List the rules and the detectors, with the version of the rule pack |
| `version` | Write the versions of the tool, the rule pack and the models |

## 8. The clean

`clean --from <file>` reads the items from a file: the `candidate` lines of an earlier scan, or lines that have
only `id` and `path`. It ignores the other known line types (`hello`, `progress`, `skipped`, `done`, `explain`,
`rules`, `rule`, `detector`, `builtin`, `clean`, `error`). A line that is not valid JSON, an unknown type or
version, a line without `id` or `path`, a path that is not absolute or an unknown group stops the command
before any move (exit code 1). Without `--from`, `clean` does nothing: there is no "clean all" command.

Each path is processed one time, in the order of the file. For each item, immediately before its move (not for
all items first):

0. The `id` must be the id of the path (`id_mismatch`). An item inside another listed item is kept
   (`inside_other`): the outer item moves as a whole.
1. Normalise the path. A path that does not exist is `missing`. Run the Protected check again.
2. Evaluate the path again with the code of `explain` (`engine.explain`). It must be a candidate now
   (`not_candidate`, or the why of explain, for example `contains_secret` when a secret file was added), with the
   same `rule`, `group` and `kind` as the line of the file, when the line has them (`rule_changed`,
   `group_changed`, `kind_changed`). An item of the group `review` is kept with `review_needs_flag` unless the user
   gives `--review` (decision of step 5: a user must not clean all review items when the user gives the full scan
   output to clean).
3. If `blocked_by` is not empty, keep the item (`blocked`) and name the processes. The process list is read
   again for each item.
4. The path and each parent must not be a reparse point. Also the final path of an open handle (opened with
   `FILE_FLAG_OPEN_REPARSE_POINT`, `GetFinalPathNameByHandleW`) must be the normalised path. Else `reparse`.
5. The barriers before the move (`recycle.Mover.Check`). The size is the larger of the allocated and the
   logical size.
   - The volume is a fixed local drive (`GetVolumePathNameW`, `GetDriveTypeW`): else `not_fixed_drive`.
   - The bin is on: the policy `NoRecycleFiles` (HKCU and HKLM `...\Policies\Explorer`) is not 1, and
     `NukeOnDelete` in `HKCU\Software\Microsoft\Windows\CurrentVersion\Explorer\BitBucket\Volume\{GUID}` is not 1:
     else `no_recycle_bin`.
   - The capacity is known: the policy `RecycleBinSize` (percent of the volume) and `MaxCapacity` (megabytes) of
     the BitBucket key. When more than one value is found, the smallest counts. The used size comes from
     `SHQueryRecycleBinW`. When the capacity or the used size is not known: `bin_unknown`.
   - The item is not larger than the capacity (`too_large_for_bin`). The item fits in the free part of the bin
     (capacity minus used size) with a margin of 1 % of the capacity or 16 MiB, the larger of the two (`bin_full`).
     Without this check, Windows removes older items of the bin permanently to make space. The margin exists
     because `MaxCapacity` is in megabytes and the comparison of Windows is not documented.
6. Move the item (`recycle.Mover.Move`), then the checks after the move: the original path does not exist, and
   the bin has a `$I` record for the original path. If one of these fails, the run stops at once
   (`after_check`). If the move fails and a folder has fewer files than before, the run stops (`partial_move`).
   Other failures keep the item (`permanent_delete`, `path_too_long`, `in_use`, `move_failed`).

`--dry-run` does steps 0 to 5 and writes `would_clean`. It does not change the disk.

**Disk space comes back only when the bin is emptied.** A clean moves items to the Recycle Bin, so the drive
has the same free space after the clean. The user gets the space back when the user empties the Recycle Bin.
Ravager never empties it. An item that is larger than the free part of the bin is kept (`bin_full`), and an item
that is larger than the bin is kept (`too_large_for_bin`). For `bin_full`, empty the Recycle Bin, then run
`clean` again. For `too_large_for_bin`, make the bin larger in its Properties, or remove the item yourself.

**The hold link of a file.** Before the move of a regular file, the mover makes a hard link to the file in the
same folder (`<name>.ravager-hold-<hex>`). A file that cannot get a hold link (for example on a file system
without hard links) is kept (`no_hold_link`). After a move with a good after-check, the mover removes the hold
link (the data stays in the bin). After a failed move, when the file is still there, it removes the hold link.
When the file is gone and the bin has no record of it (Windows deleted it permanently), the mover renames the
hold link back to the original name and stops the run. The error tells that the file was restored, or names
the hold file when the restore failed.

**The move (`internal/recycle/shell`).** `IFileOperation::DeleteItem` with the flags `FOF_NO_UI`,
`FOF_ALLOWUNDO`, `FOFX_RECYCLEONDELETE` and `FOFX_EARLYFAILURE`, then `PerformOperations`. The COM calls are in
pure Go (`syscall.SyscallN`, `syscall.NewCallback`) on a new locked thread with `CoInitializeEx`
(`COINIT_APARTMENTTHREADED`). A progress sink (`IFileOperationProgressSink`) returns `E_ABORT` from
`PreDeleteItem` when the flag `TSF_DELETE_RECYCLE_IF_POSSIBLE` is not set: Windows then cancels this delete and
all the operations that wait. It also returns `E_ABORT` for a delete of a path that is not the item or inside
it, and for any rename, move, copy or new operation (no run of the real-bin tests announced one). Then the item
is kept (`unexpected_item`). `PostDeleteItem` gives the new item in the bin (`psiNewlyCreated`, `$R...`). Its
`$I` file must have the original path. When `psiNewlyCreated` is NULL after a success, Windows deleted the item
permanently, and the run stops. The sources of the interface IDs, the method order and the flag values are the
Windows SDK 10.0.26100.0 headers (`ShObjIdl_core.h`, `shellapi.h`, `sherrors.h`, `WTypesbase.h`, `objbase.h`,
`Unknwnbase.h`, `WinBase.h`) and the pages of `IFileOperation` and `IFileOperationProgressSink` on
learn.microsoft.com. The `$I` format is not documented: it was compared with the `$I` files of fixture items
(`recycle/irecord.go`).

**What the sink can see (experiment, section 12 item 7).** For a folder that the bin cannot take (too large,
or a path that is too deep), Windows gives `PostDeleteItem` for the folder with `COPYENGINE_S_NOT_HANDLED` and
no new item, then announces a permanent delete of the first child without the recycle flag. The sink stops it
and nothing is lost. For a single file that is too large, Windows announces the delete with the recycle flag
and then deletes the file permanently. The sink cannot see this before the delete. Thus a file has two
protections: the size barrier of step 5, and the hold link, which restores the file when Windows deleted it.

In Conqueror, the host does the removal through its own transfer engine, and uses `explain` for the checks of
steps 1 to 4.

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
  file must exist and be unchanged (`engine/clean_test.go` with the fake bin, `clean_realbin_windows_test.go`
  with the real bin).
- **The clean tests** use the fixture, a fake environment and the fake bin (`recycle/fakebin`): the full scan
  output (only safe items move, the long path item moves whole), `--review`, a file candidate, `--dry-run` (a
  listing of the fixture before and after is the same), the changes after the scan (a secret file, the item or a
  parent became a junction, a process runs, the group or the rule changed, Protected, not a candidate, a wrong
  id, a missing item, an item inside another, a line two times), a bin that lies (the run stops), a partial
  move (the run stops), a refused item and each barrier.
- **The real bin tests** run only with `RAVAGER_REAL_BIN=1` (`RAVAGER_REAL_BIN_BIG=1` for 100,000 files,
  `RAVAGER_REAL_BIN_NUKE=1` for the experiment that can delete fixture files permanently). They use fixture
  items in a folder `ravager-fixture-*` of the system temporary folder only, so the owner can recognise them in
  the bin. Without the opt-in, `shell.New` panics in a test. No test empties the bin or changes a setting.
- **The Protected test.** A rule pack that lists Protected paths is refused. A scan of the Protected fixture
  gives 0 candidates.
- `go vet` and `go test ./...` must pass with no warnings before each commit.

## 11. Sequence of the work

| Step | Content | Difficulty |
|---|---|---|
| 1 | The module, `env`, `out`, the scanner (phase 1), `protect`, the fixture maker, `scan --json` | normal. Done |
| 2 | The rule pack loader and the first rules. The project detectors. `rules`, `explain` | normal. Done |
| 3 | The research note becomes rules: shader, app, browser, package manager and AI tool locations | normal. Done (2026-12-18) |
| 4 | 4a: phase 2 sizes (hard links, allocated size, last access), `blocked_by`, the scan scope (`--all-drives`). 4b: installed apps, orphans, staleness | hard. Done (4a and 4b, 2026-12-18) |
| 5 | `clean` with the Recycle Bin, the re-checks and the junction test | hard. Done (2026-12-18) |
| 6 | `train/`: the label generator, the network, the trees, the export. Go inference and the parity test | hard |
| 7 | `feedback`, the exclusion list, the feedback inputs | normal |
| 8 | Conqueror: `clean.c` and `ui_clean.c` (in the Conqueror repository) | normal |

Exit criteria of version 1: on the fixture, Ravager finds all seeded `safe` items, offers no Protected item,
leaves the target of the junction unchanged, and a full scan of the reference PC ends in a measured time with
less than 300 MB of memory.

## 12. Findings after steps 1 and 2 (2026-12-18)

The review of the first code and the research note (`docs/research.md`) gave these items. Each item has the
step that must do it.

| # | Item | Step |
|---|---|---|
| 1 | **Content check for rule candidates.** The Protected check looks at the names in the path of a candidate, not at what the folder holds. A user rule for a complete browser profile can thus offer `Login Data`. The scanner must count entries with a secret name in the tree of a candidate (the names of section 3, and `id_rsa*`, `id_ed25519*`, `*.pem`, `*.pfx`, `*.p12`, `*.kdbx`). If the count is not 0, a candidate from a rule is Protected with the reason `contains_secret`. This does not apply to a project folder, because a package can have a name such as `cookies` | 3 (done 2026-12-18) |
| 2 | **Only confirmed paths become rules.** Each rule of the embedded pack gets the key `source` (a URL of a primary source, or `test:` and the name of a check on a real installation). The loader refuses an embedded rule that has no `source`. Many paths in the research note have the mark "not confirmed" | 3 (done 2026-12-18) |
| 3 | **Protected additions.** `%USERPROFILE%\.ollama` (it has a private key), the state files of `%USERPROFILE%\.codex`, and the `virtualenvs` folder inside the Poetry cache (it has the environments of projects: `review`, never `safe`) | 3 (done 2026-12-18) |
| 4 | **Too many small candidates.** One profile gave 1,248 `__pycache__` candidates. Add the field `project` (the project folder) to a candidate from a detector. The table for people shows one line for each project. A host can group in the same way | 3 (done 2026-12-18) |
| 5 | **Licenses.** We write the rule pack from primary sources. Do not copy from BleachBit (GPL-3.0) or winapp2.ini (CC BY-SA 4.0). The marker table of kondo (MIT) can be used with a notice | 3 (done 2026-12-18) |
| 6 | **Shader caches are large and in use.** On the reference PC, `D3DSCache` and the NVIDIA `DXCache` have 31 GiB together, with writes on the same day. `blocked_by` must work before `clean` exists. The sizes can be larger than the space on the disk if files are sparse: phase 2 must use the allocated size. Done in 4a: `size` is the allocated size, and `blocked_by` names the processes that run. Open: a shader cache can have files that a running game or driver keeps locked at clean time. Step 5 must handle the locked files (skip them and report them). Done in 5: a locked file makes the move fail, the item is kept (`in_use`), and a folder that lost files stops the run (`partial_move`) | 4 (4a done 2026-12-18), 5 (done 2026-12-18) |
| 7 | **The Recycle Bin and very large folders.** Decision for version 1: `clean` always uses the Recycle Bin. There is no permanent delete after a retention time, and no quarantine folder. Results of step 5 (Windows 11 build 26300, fixture items only): (a) A folder with 100,000 files of 10 bytes took 25.1 s to move to the bin (the shell walks the tree; the creation of the files took 71 s). (b) Windows deletes permanently, without a question under `FOF_NO_UI`, an item that the bin cannot take. For a folder (too large, or a path deeper than 260 characters), the sink sees a delete without `TSF_DELETE_RECYCLE_IF_POSSIBLE` and stops it: nothing is lost (the npm cache of the fixture is kept as `permanent_delete`). For a single file that is larger than the capacity (a sparse file), the sink sees the recycle flag, and Windows deletes the file permanently. Thus the mover makes a hold link (a hard link) before the move of a file: with the barrier bypassed, the sparse fixture file came back with its full size, and the run stopped. (c) A file that is open without `FILE_SHARE_DELETE` makes the move of its folder fail (`COPYENGINE_E_SHARING_VIOLATION_DEST`), and no file is lost: the item is `in_use`. (e) No run announced a rename, move, copy or new operation, so the sink refuses them. (d) The process of these tests reads a private copy of HKCU. The barriers and the shell in the same process read the same values, so they agree. The values of the owner can be different (for example MaxCapacity) | 5 (done 2026-12-18) |
| 8 | **Scan scope.** Without paths, the project walk reads the profile only, and it does not go into a Documents folder that is a reparse point (OneDrive). Add `--all-drives`, and follow a known-folder redirect when Windows itself gives the target as the known folder. Done in 4a: `--all-drives`, and each user-work known folder whose real path is outside the profile is a root (section 6). Open: the walk does not enter OneDrive placeholder folders (cloud reparse tags), so projects in a synchronised Documents folder are not found. A later step must decide how to enter them without a recall of online-only files | 4 (4a done 2026-12-18). Cloud folders: open |
| 9 | **Small items from the review of step 3.** (a) `hasProof` in `internal/engine` calls `scan.ReadDir` directly. It must use the `ReadDir` of the engine, so a test with a fake reader also controls the proof. (b) The process names in `running` are not confirmed. Check each name against a real process before `blocked_by` uses it. (c) The marker `*.vcxproj` of `dotnet-project` is not in the table of kondo. Confirm that a C++ project puts its output in `bin` and `obj`, or remove the marker. Done in 4a: (a) `hasProof` and `findHit` use the reader of the engine. (b) The names were compared with a process list of a real PC (`docs/checks.md`, section "Process names"). (c) The marker `*.vcxproj` was removed | 4 (done 2026-12-18) |
| 10 | **Open after step 4.** (a) Orphans in `%PROGRAMDATA%`: a clean there needs administrator rights, so the orphan detector does not look there. (b) Cloud folders: the walk does not enter OneDrive placeholder folders (item 8). (c) Old logs and the folders of Windows Error Reporting (`%LOCALAPPDATA%\Microsoft\Windows\WER`, `%PROGRAMDATA%\Microsoft\Windows\WER`) have no rule yet. (d) The orphan detector sees the registry that the process sees. A process in a sandbox with a private copy of HKCU can miss the apps that are installed for the user only, and report false orphans | open |
| 11 | **Open after step 5.** (a) No test could make a volume without a Recycle Bin (no removable or network drive, no administrator rights). The barrier `not_fixed_drive` and `no_recycle_bin` are tested with the fake bin only. (b) The `$I` format is not documented. If Windows changes it, the after-check fails and the run stops (safe, but clean does not work). (c) The capacity of the bin when the BitBucket key is missing is not known, so clean keeps all items of that volume (`bin_unknown`). The same applies when `SHQueryRecycleBinW` fails. (g) A file system without hard links (for example FAT32 on a fixed drive) keeps all file items (`no_hold_link`). Folders do not get a hold link: the sink protects them. (h) A clean frees no disk space until the owner empties the bin. A host must tell the user this. (d) For a folder that the bin cannot take, the experiments saw the refused delete at the first child. If Windows deletes a child before it announces a refused one, the partial-move check stops the run, but that child is lost. (e) A move of a folder with 100,000 files takes about 25 s and the run has no progress line. (f) 8.3 short names in a path give `reparse` (the final path is the long name) | open |
