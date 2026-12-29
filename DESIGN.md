# Ravager design

Status: version 2 of the design (2026-12-19). Version 1 (2026-12-18) was for Windows only. Version 2 adds
macOS and Linux (section 13). The owner made the decisions that have the mark "(owner)".

Ravager is a command-line tool that finds disk space that the user can get back. It gives a reason for each
item. It is one program file. It has no UI: Conqueror (the file manager in `..\Conqueror`) builds a UI over
it. The requirements came from `..\Conqueror\docs\plans\m16-cleaner.md`.

Sections 2 to 10 describe the tool with the names and the paths of Windows. Section 13 gives the design for the
three systems, and tells what is different on macOS and Linux. Where section 13 and an older section disagree,
section 13 is correct.

## 1. Decisions

- Ravager is a command-line tool only, shipped as one program file (owner).
- Ravager works on Windows, macOS and Linux, from the start (owner, 2026-12-19). See section 13.
- The language is Go (owner). The training tools are in Python and are not shipped.
- The ranker is a hybrid: a small neural network and a tree model (owner).
- The program has no large runtime. It has its own inference code. The rule pack and the models are inside the
  program file (`go:embed`).
- The models only sort and explain. Only a rule or a detector can put an item in the Safe group.
- Ravager deletes permanently only with `clean --delete-safe` or `--delete-made`, and only items that an app makes
  again (section 8, "Speed and permanent delete"). In all other cases, the `clean` command moves items to the Recycle Bin (Windows) or to the
  Trash (macOS and Linux).
- Ravager reads file names, sizes, dates and attributes only. It never reads file contents, with two
  exceptions: the target in a shortcut (`.lnk`, section 5b), and the marker files of projects (for example `package.json`) can be checked for existence only.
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
| `empty`, `shortcut` | Empty folders, and shortcuts whose target is gone (section 5b) | The finder |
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
                    The sources of macOS and Linux are in section 13.8.
internal/protect/   The Protected check. The last gate before the output.
internal/rank/      Features, the neural network, the tree model, the reason text. Models are embedded
                    (rank/model/names.rvnn and trees.rvgb, section 9.6). tokens.go is the tokenizer, nn.go the
                    reader and the inference of RVNN1, gb.go the reader, the evaluator and the Saabas
                    contributions of RVGB1, model.go the features and the Ranker, path.go the path segments,
                    table.go the fixed table and the text. engine/models.go applies the gates of section 9.3.
internal/feedback/  The Keep and Clean decisions of the user, and the exclusion list (feedback.jsonl in the data
                    folder). Load and LoadFile make a Book (a nil Book is empty): the counts for each rule, app,
                    category and parent folder, and the exclusion list. Append writes one line (O_APPEND). It is
                    the only package that uses O_APPEND (archtest). No build tag.
internal/recycle/   The move to the Recycle Bin or the Trash. The only package that changes the disk.
                    recycle.Mover has the barriers before and after the move around a Bin (an interface).
                    recycle/shell is the real bin of Windows (IFileOperation). recycle/trash is the real bin of
                    Linux and macOS (the Trash, section 13.7). Only cmd/ravager imports them. recycle/fakebin is
                    the bin of the tests (a folder). The $I format of the bin is in recycle/irecord.go. The fold
                    for long paths, its undo and Unfold are in recycle/fold.go (no build tag). The rename that
                    never replaces an entry (RenameNoReplace) is in recycle/rename.go and rename_*.go, the time
                    of a folder in recycle/fsops_*.go.
internal/out/       The JSON lines writer and the text writer.
train/              Python: the label generator, the training, the export of the models. Not shipped.
                    tools/namedump writes the names of a real scan (read only) to train/data/ (not in git).
testdata/, tools/   Fixtures and the fixture maker (`tools/mkfixture`, the library is `tools/mkfixture/fixture`).
internal/archtest/  The tests of the rules below (no os.Remove outside recycle, no env access outside env, only
                    cmd/ravager imports recycle/shell and recycle/trash, no non-test code imports
                    recycle/fakebin).
```

`internal/env` also has the path helpers: `Long` (adds `\\?\`), `Short` (removes it), `Key` (the form that code
compares: no prefix, cleaned, lower case) and `MatchName` (the wildcards `*` and `?`, case not important).

Rules for the code:

- Only `internal/recycle` can delete, move or rename a file of the user. A test fails the build when another
  package (not the fixture maker) calls the functions that do this, or that make a link, change the content, the
  mode, the owner or the time of an existing file (`internal/archtest`, `diskChanges`: `os.Remove`,
  `os.RemoveAll`, `os.Rename`, `os.Link`, `os.Symlink`, `os.Chmod`, `os.Chown`, `os.Lchown`, `os.Chtimes`,
  `os.Truncate`, `os.WriteFile`, `os.Create`; `DeleteFile`, `RemoveDirectory`, `MoveFile`, `MoveFileEx`,
  `SHFileOperation`, `CreateHardLink`, `CreateSymbolicLink`, `SetFileAttributes`, `SetFileTime` and
  `SetFileInformationByHandle` of `windows` and `syscall`, also with the suffix `W`; the rename, unlink, link,
  truncate, mode, owner and time calls of `unix` and `syscall`). The program makes its own new files with
  `os.OpenFile` and `O_EXCL` (`scan --out`). A second test checks that the list finds the real calls in
  `internal/recycle`. Only `cmd/ravager` can import the real bins (`internal/recycle/shell`,
  `internal/recycle/trash`). The engine gets the bin through the interface `recycle.Bin`.
- All access to the environment goes through `internal/env`. No package calls `os.Getenv` or `os.UserHomeDir`
  directly. Thus a test can give a fake profile, and no test scans the real profile of the developer.
- Code for one system is in files with the suffix `_windows.go`, `_darwin.go` or `_linux.go`. Code that macOS
  and Linux share is in `_unix.go` files (`//go:build darwin || linux`). The files of one function have the
  same signatures, so the callers have no system-specific code. There are no `_other.go` files: the build fails
  on a fourth system. Data for a system (folders, lists of names) is in files without a build tag, so the tests
  on one system check the data of all three (section 13).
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
- **Fresh files** (`scan/bulk.go`, `TrustedAccess`). A scanner of viruses or an indexer also reads a small tree
  (one or two files) a few seconds after its files arrived, so no bulk day shows. The write time of a copy, an
  unpacked archive or a fixture is old, and the access time is then "today". A second scan of the same folder
  would give another `last_used` than the first scan. The arrival of a file is the later one of its creation time
  and its change time (`Entry.Changed`: the change time of NTFS, which a read does not change; Windows only). An
  access time from 2 seconds before the arrival to 1 hour after it does not count. An access time before the
  arrival is the time that a copy kept, so it counts. Only file times count: the access time of a folder is never
  used, and the scan never opens a file for reading (`FileLinks` opens it for its attributes only).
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
  `orphan`, `no_app`, `idle_days:<n>`. The option `--removed <app>` (scan, explain and clean) is for the minutes after an
  uninstall: a folder with the full name of that app (`apps.FullName`) needs no age, and gets the reason `removed`. A
  folder with only a part of the name (`apps.SameApp`, "Android" for "Android Studio") needs 30 days without use. All the
  other checks stay, so an app that is still installed keeps its folder. A left profile of an Electron app with `Local Storage` is Protected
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
- **The three systems (steps P5 and P8).** The text above gives the values of Windows. The places of the orphan
  detector are the set `orphan` of the system (section 13.4). The skip list of system folders, the installer
  extensions and the words of an installer name have a list for each system in `detect/builtin.go`
  (`IsSystemFolderFor`, `IsInstallerNameFor`, `InstallerAppFor`, `BuiltinsFor`). On macOS and Linux the orphan
  detector and the installer detector give no candidate when the list of installed apps is empty or a main
  source failed (why `no_evidence`, `apps.Reliable`, section 13.8). On Windows this gate is always open.

### 5b. The finder of empty folders and broken shortcuts (2026-12-30)

`engine/finder.go`. The items are always `review`, never regenerable, and their level is `all`, so no lower level marks them.

- **Empty folder** (`empty-folder`, category `empty`). A folder with no file, no link and no unreadable part in its
  complete tree, 7 days old or more (the newer of the write time and the creation time). The project walk gives the folders with no file, so there is no second walk. The item
  is the highest empty folder. Not an item: a folder directly in the home or in the root of a drive, a folder in the
  sets `no_walk`, `apps`, `system` and `orphan` (LocalLow is only in the last one), a tool folder of the home, a folder in a git working tree, and a folder that
  holds a Protected name (`Saved Games`).
- **Broken shortcut** (`broken-shortcut`, category `shortcut`, Windows only). A `.lnk` file of the project walk, of the
  Start menu (the user and all users) or of the public desktop. `internal/lnk` reads the file (MS-SHLLINK). This is the only file
  of the user that Ravager reads. The target must be a complete local path on a fixed drive that is here now with the
  same serial number, no folder above it can be a link (its disk can be away), and
  Windows must answer that the path does not exist. Any other answer keeps the shortcut: `target_exists`,
  `drive_missing`, or `no_target` (a Store app, a web page, a network path, an installer shortcut, a damaged file).
  The pins of the taskbar and the folder SendTo are not read.
- **The Protected check** has the origin `FromFinder` for these items. It lets an item be inside Desktop or Documents, because
  the item has no work of the user. All the other rules stay.
- `explain` and `clean` look at the disk again with the same code. A folder that got a file after the scan stays.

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

- **Level.** A rule or a detector can have `level:` with one of `surface`, `mid`, `deep`, `extreme` or `all` (in
  this order). The level tells how much the user must want to clean to include the item: `surface` is a cache that
  an app makes again by itself, `mid` is a download cache or a leftover, `deep` is build output and project
  dependencies, `extreme` is a heavy item (a virtual environment, a global package store, an AI tool folder) and
  `all` is the rest. An unknown value is a load error. Without the key, the category gives the level:
  shader and appcache `surface`; pkgcache and leftover `mid`; build `deep`; ai, orphan and stale `extreme`;
  everything else (unknown) `all`. The pack sets `level:` where the default is wrong, and the note says why:
  `python-env`, the package stores (`nuget-global-packages`, `go-module-cache`, `gradle-caches`,
  `gradle-wrapper-dists`, `gradle-jdks`, `maven-repository`, `bun-cache`, `uv-cache`, `pnpm-store`, `cargo-git-db`),
  `poetry-virtualenvs` and `android-avd` are `extreme`; compiler caches, `vcpkg-archives`, the browser downloads of
  Playwright and Puppeteer and `unreal-zen-ddc` are `deep`; `jetbrains-system`, `jetbrains-ide-caches`, `flatpak-app-cache` and `chromium-service-worker-cache` are `mid`.
  The level never changes the group and never makes an item safe. The built-in detectors use the default of
  their category.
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
- **Late.** A rule with `late: true` works after the built-in detectors (`app-logs`, the general rule for log
  folders). It does not show that an app is known: a folder with only a late match can still be an orphan, and then
  the orphan is the item.
- **Apps with a name.** Discord, Slack, VS Code, Teams, Spotify, Steam and Composer have rules with the name of the app
  and its processes. They are before the general Electron rules in the file, because the first rule that names a
  folder wins. The rules for Teams name only the caches in the folder `MSTeams`: the folder also has the cookies of the
  login. No rule names `Spotify\Storage` (it can have downloaded songs) or `steamapps\common` (the games).
- **Steam libraries.** The variable `%STEAM_LIBRARY%` has more than one value: the folder of the registry value
  `SteamPath`, the default folder in Program Files (x86), and each folder one or two levels below a fixed drive that has the
  folder `steamapps`. Ravager does not read `libraryfolders.vdf`, so it does not find a deeper library. In Program
  Files only `steamapps\shadercache` and `steamapps\downloading` are exceptions of the Protected check.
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
- `level` is the lowest clean level that includes the item: `surface`, `mid`, `deep`, `extreme` or `all` (section 6,
  "Level"). Each `rule` and `detector` line of `rules --json` has the field too. `scan --level <name>` writes only
  the candidates whose level is the given level or a level before it (the order is surface, mid, deep, extreme,
  all). Without the option, scan writes all candidates. The `done` line counts only the candidates that scan wrote.
  The level never changes `group`. This is a compatible addition, so the format stays version 1.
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
  `unread_part`, `mount_inside` (section 13.6), `age_days:<n>`, `last_access`, `bulk_access`, `shared_links`,
  `blocked` and `packages`. With models, the reasons also have `model:<input>:+` or `-`, `model_doubt`, and
  `feedback` (the feedback counts of the user for the rule, app, category or parent folder of the item are more than 0;
  they change `score_want` only).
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
`denied` or `error`), `3` failure. A `skipped` line with `reparse` or `mount` (section 13.6) does not change the
exit code. The `progress`
lines come from phase 1, which counts each name of a hard link. The `size` of a candidate comes from phase 2.

`explain --json` writes one line: `{"v":1,"type":"explain","path":...,"exists":...,"candidate":...,"protected":...,
"why":...,"item":{...},"evidence":...}`. The `item` has the fields of a candidate line. `why` is a code: `missing`,
`reparse`, `mount` (the path is a mount point, section 13.6), `no_rule`, `empty`, `too_new`, `too_small`, `no_proof`, `system_folder`, `rule_inside`, `online_only`, `no_evidence` (macOS and Linux: the list of installed apps is empty or not complete, section 13.8),
`app_installed` (then `evidence` has the name of the installed app that matched), `excluded` (the path is on the exclusion list, or inside a path on it: section 9.5) or `contains_excluded` (a path on the exclusion list is inside the path) or a Protected code (`root`, `system`, `user_work`, `contains_protected`, `secret`,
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
- `folded` (optional, omitted when 0) is the number of parts that the fold renamed into `.ravager-long` before
  the move (section 8, "Long paths"). With `--dry-run`, it is the number of parts that the move would fold. A
  kept item has no `folded`: its fold was undone. After a restore of a folded item from the bin, the user runs
  `ravager unfold <folder>`.
- `bin_path` (optional) is the path of the item in the bin after a move, when the bin tells it (on Windows the
  `$R...` path that `PostDeleteItem` gives).
- `kind`, `size`, `group` and `rule` come from the evaluation at clean time. An item that was kept before the
  evaluation has the values of the file and `size` 0. The `done` line has the sums of `size`.
- The `why` codes of clean: `id_mismatch`, `inside_other`, `missing`, `not_candidate`, `rule_changed`,
  `group_changed`, `kind_changed`, `review_needs_flag`, `blocked`, `reparse`, `mount` (the item is a mount point or
  has a mount point inside: section 13.6; also with `--review`), `cancelled`, a why code of explain
  (for example `contains_secret`, `too_new`, `no_proof`, `empty`, `excluded`, `contains_excluded`) or a Protected code, and the codes of the bin:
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
- A cancel (Ctrl+C, or the end of standard input with `--stdin-cancel`): the item in work is completed with all
  its checks. Each item that remains gets a `kept` line with `why` `cancelled` (with the values of the file and
  `size` 0). Then the `done` line with `stopped: true`, and exit code 3.
- `--stdin-cancel` is for a program that starts Ravager with pipes and has no console for Ctrl+C (Conqueror).
  `clean` reads standard input and ignores the bytes. The end of standard input, or a read error, cancels the
  run as Ctrl+C does. Without the option, Ravager does not read standard input. A run that ends normally does not
  wait for standard input.
- `bin_path` on Windows has the form `<volume root>\$Recycle.Bin\<SID>\$R<name>`, with no `\\?\` prefix (the
  output removes it from each path). The volume root is a drive (`C:\`), or the folder of a volume that is
  mounted in a folder. When Windows does not tell the path, the line has no `bin_path`.

`unfold <folder> --json` writes a `hello` line, one `part` line for each part of the manifest (in the order of
the work, which is the opposite order of the fold), and a `done` line:

```json
{"v":1,"type":"part","n":2,"path":"C:\\Users\\u\\cache\\aaa\\bbb","result":"restored"}
{"v":1,"type":"part","n":1,"path":"C:\\Users\\u\\cache\\x.bin","result":"kept","why":"exists","error":"..."}
{"v":1,"type":"done","path":"C:\\Users\\u\\cache","parts":2,"restored":1,"kept":1,"in_place":0,"removed":false,
 "elapsed_ms":3}
```

- `result` is `restored` (the part is back), `kept` (the part stays in `.ravager-long`) or `in_place` (the part
  is already at its original place: a fold that stopped before the rename of this part, or an earlier unfold).
- The `why` codes of a kept part: `exists` (an entry has the original path; unfold never replaces an entry),
  `missing` (the part is not in `.ravager-long` and not at its original place), `parent_missing` (a folder above
  the original path is not there or is not a folder), `reparse` (a folder above the original path is a link),
  `in_use` and `move_failed`.
- `removed` is true when unfold removed the manifest and the folder `.ravager-long` (only when it held nothing
  else). `ignored` (optional) tells about a last line of the manifest that was not complete.
- When unfold refuses the folder, it writes an `error` line and changes nothing. Its `why` is `no_fold` (no
  `.ravager-long` or no manifest), `bad_manifest` or `reparse` (the folder or `.ravager-long` is a link).
- Exit codes of unfold: `0` all parts are back and `.ravager-long` is removed, `1` wrong usage, `2` some parts
  stay in `.ravager-long`, `3` unfold refused the folder (nothing changed).
- Without `--json`, unfold writes the kept parts and a summary for people.

Commands:

| Command | Job |
|---|---|
| `scan [paths] [--json] [--out file] [--category c,...] [--min-size n] [--all-drives]` | Find the candidates. Without paths, scan the known locations of the rules, and search for projects in the user profile folder and in the user-work known folders outside it. `--all-drives` also searches each fixed drive (not with paths). With paths, the project search is limited to them, and a rule reports only the folders inside them |
| `scan ... [--orphan-days n] [--stale-days n] [--stale-min-size n]` | The thresholds of the built-in detectors (section 5a). `explain` and `rules` take them too |
| `explain <path> [--json]` | Give the group, the scores and the reasons for one path, also when it is not a candidate |
| `clean --from <file> [--dry-run] [--review] [--delete-safe\|--delete-made] [--json]` | Move the listed candidates to the Recycle Bin (section 8). Also takes the thresholds of the built-in detectors |
| `unfold <folder> [--json]` | Put the parts of a folded folder back after a restore from the Recycle Bin (section 8, "Long paths") |
| `feedback <keep or clean or keep-always or forget> <path> [--json]` | Record a decision of the user in `feedback.jsonl` (section 9.5). The path goes through `env.Canonical` and need not exist. `keep-always` puts the path on the exclusion list, and `forget` takes it off (the path must be on the list as it is: not a path inside it). `clean` itself writes no feedback line |
| `feedback list [--json]` | Write the exclusion list |
| `rules [--json]` | List the rules and the detectors, with the version of the rule pack |
| `version` | Write the versions of the tool, the rule pack and the models |

`feedback --json` writes one line, and `feedback list --json` one line for each excluded path:

```json
{"v":1,"type":"feedback","decision":"keep","path":"C:\\Users\\u\\AppData\\Local\\X\\Cache","rule":"x-cache","app":"X","category":"app-cache","group":"safe"}
{"v":1,"type":"exclude","path":"C:\\Users\\u\\Work\\old","time":"2026-12-19T10:11:12Z"}
```

- A `feedback` line has all six fields. `rule`, `app`, `category` and `group` are empty texts when Ravager does not
  know them. For `keep`, `clean` and `keep-always`, Ravager takes them from `explain` when the path is a candidate,
  else from the rule that names the path, else they are empty. `forget` has no fields.
- Without `--json`, `feedback` writes one line, for example `Recorded keep: <path> (rule x-cache)`, and `list` writes
  one path on each line.
- Exit codes of `feedback`: `0` done, `1` wrong usage (also `forget` of a path that is not on the list: nothing is
  written), `3` the file cannot be read or written (for example it is a link or a folder).
- The variable `RAVAGER_DATA_DIR` replaces the data folder (`feedback.jsonl` and `rules.d`) on each system when
  its value is an absolute path. Conqueror sets it in portable mode and in its test runs. A value that is not
  absolute stops each command except `unfold` with exit code 1 (with `--json`, an `error` line with `why`
  `bad_data_dir`): Ravager never uses the default folder instead. An empty value means that it is not set. The
  folder stays Protected (`own_data`), and all checks of the feedback file stay.
- `scan`, `explain` and `clean` read `feedback.jsonl`. `scan` and `explain` warn on `stderr` when they cannot read it.
  `clean` stops with exit code `3` before it moves anything, because the file can hold an exclusion.

## 8. The clean

`clean --from <file>` reads the items from a file: the `candidate` lines of an earlier scan, or lines that have
only `id` and `path`. It ignores the other known line types (`hello`, `progress`, `skipped`, `done`, `explain`,
`rules`, `rule`, `detector`, `builtin`, `clean`, `error`, `part`). A line that is not valid JSON, an unknown type or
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
   logical size. The list below is for the Recycle Bin of Windows. The Trash of macOS and Linux has its own
   barriers (section 13.7); it has no capacity (`Volume.NoLimit`), so `Check` skips only the two size barriers.
   A bin can also keep the item from `Volume` with a why code (the Trash: `reparse`, `mount`).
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
   - The plan of the fold (section 8, "Long paths"): an item whose own path is too long for the bin, or that
     no fold can make fit, is kept (`path_too_long`). The check only reads.
6. Move the item (`recycle.Mover.Move`), then the checks after the move: the original path does not exist, and
   the bin has a `$I` record for the original path (the Trash: section 13.7). If one of these fails, the run
   stops at once (`after_check`). If the move fails and a folder has fewer files than before, the run stops (`partial_move`).
   Other failures keep the item (`permanent_delete`, `path_too_long`, `in_use`, `move_failed`).

`--dry-run` does steps 0 to 5 and writes `would_clean`. It does not change the disk.

**Speed and permanent delete (2026-12-26, Windows).** For an item on a fixed drive with a normal bin, the mover does
not call `IFileOperation`. It writes the `$I` record and renames the item to its `$R` name, both in the bin folder of
the user (`recycle.Direct`, `shell/direct_windows.go`). One rename takes the same time for one file and for 100,000
files. When the rename is not possible, the mover uses the shell as before. All checks of this section stay, and the
moves go one at a time. The checks and the deletes of different items run at the same time (`CleanWorkers`).
With `--delete-safe`, an item with the group `safe` that is regenerable goes to the bin in the same way. Then
`recycle.Purge` deletes it there with many threads, without a step into a link. The `$I` record goes last, so a killed
run leaves an item that the user can restore. `--delete-made` does the same for each regenerable item, also of the
group `review`. Such an item needs no space in the bin, and its line has
`"deleted":true`. If an app uses a shader cache or a temporary folder, the run deletes the files that are not open and
gives the size of the rest in `left`. A fixture with 60 projects and 60,000 files: 41.9 s before, 0.7 s with the move
and 2.2 s with the delete.

**Disk space comes back only when the bin is emptied.** Without `--delete-safe`, a clean moves items to the Recycle Bin, so the drive
has the same free space after the clean. The user gets the space back when the user empties the Recycle Bin.
Ravager never empties it. An item that is larger than the free part of the bin is kept (`bin_full`), and an item
that is larger than the bin is kept (`too_large_for_bin`). For `bin_full`, empty the Recycle Bin, then run
`clean` again. For `too_large_for_bin`, make the bin larger in its Properties, or remove the item yourself.

**The hold link of a file.** Before the move of a regular file, when the bin asks for it (`Bin.Hold`), the mover
makes a hard link to the file in the same folder (`<name>.ravager-hold-<hex>`). The Recycle Bin of Windows asks
for it. The Trash of macOS and Linux does not: one rename cannot delete a file. Without a hold link the checks
after the move are the same: an item that is gone without a record stops the run, but nothing is restored. A file that cannot get a hold link (for example on a file system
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

**Long paths: the fold (design of step 5b, 2026-12-19, owner: "fix the character limit too"; built in step 5b).**
The Recycle Bin of Windows cannot take a folder when the full path of a file in it, at its old place, has more
than 259 characters (the experiment of section 12, item 12). The sink stops the permanent delete, so before
step 5b the folder was kept (`permanent_delete`). Deep `node_modules` folders are in this group. The bin has no
API for long paths, and a record that Ravager writes into `$Recycle.Bin` itself would use a format that Windows
does not document. Thus Ravager makes the paths short before the move, with renames inside the item only:

- **The limit.** `Bin.PathLimit(path)` gives the largest length of a relative path inside the item that the bin
  takes for this item, in UTF-16 code units (0: no limit; below 0: the path of the item itself is too long).
  The shell gives 259 less the length of the item path, less 1 for the separator, less a margin of 10. The
  length of the path in the bin does not count (section 12, item 12). The rule of Windows is for files only;
  the plan applies the limit to folders too, which is a second margin. The fake bin has a limit that a test
  sets (`fakebin.Bin.Limit`), and it refuses a longer relative path with `permanent_delete`, as Windows does.
- **The plan** (read-only, `recycle.PlanFold`). Walk the item (no link is entered; a link is one entry). Keep in
  memory only the entries whose path does not fit at their place, and the folders above them. A part is a
  folder or a file (or a link, which is renamed and never followed). A part goes to `.ravager-long\<number>`,
  so the paths below a part can have the limit less 14 less the digits of the number. For each entry that does
  not fit, the plan takes the choice with the smallest number of parts: fold the entry as a whole (when all
  paths below it fit below a part), or keep it at its place and fold parts below it, or fold it and parts below
  it. The plan is the list of parts in the order of the renames: a part inside another part comes first.
- **The fold.** Read the modification times of the item and of the parent folder of each part. Make the folder
  `.ravager-long` directly in the item and the manifest `.ravager-long\manifest.jsonl`. The manifest has JSON
  lines: the head `{"v":1,"type":"fold"}`, one `time` line for each folder whose list of entries the fold
  changes (`{"type":"time","path":["a","b"],"mtime":"<RFC 3339>"}`, no `path` for the item), then one `part`
  line for each part (`{"type":"part","n":1,"path":["a","b","c"]}`). A path is a list of names, so no
  separator is in the data. For each part, the line is written and flushed to the disk (`FlushFileBuffers`)
  before the rename of the part. The rename (`MoveFileExW` without `MOVEFILE_REPLACE_EXISTING` and without
  `MOVEFILE_COPY_ALLOWED`) is on one volume, never replaces an entry and never copies. After the fold, each
  path in the item fits, and the original name of each part is only in the manifest (a name can be too long
  itself). The manifest is closed before the move.
- **The move.** The normal move of the complete item: one `IFileOperation`, the sink, the `$I` record with the
  real original path of the item, and the checks after the move. Nothing here changes.
- **When the move does not succeed** and the item is still there, Ravager undoes the fold: the renames in the
  opposite order, then it removes the manifest and the folder `.ravager-long` (its own files), then it sets
  the modification times of the folders back (best effort; a failure to set a time is not an error; the time
  is set on the folder itself, never through a link). The item is then as before, and it is kept with the why
  code of the move. When the undo fails, the run stops (`after_check`). The manifest stays, so `unfold` can
  finish the work. When a rename of the fold fails, the fold is undone in the same way, and the item is kept
  (`in_use` for a sharing, lock or access error of Windows, else `move_failed`).
- **Rights.** Before the move, and in a dry run, Ravager asks Windows for the right to move the item (`DELETE` on the
  item, or `FILE_DELETE_CHILD` on its parent folder). When both are denied, the item is kept with the why
  `needs_admin`. A host program can then start the same `clean --from` as an administrator of the same user account.
- **The restore.** An item that the user restores from the Recycle Bin comes back folded. `ravager unfold
  <folder>` (`recycle.Unfold`) reads the manifest, puts each part back at its original place in the opposite
  order, removes the manifest and `.ravager-long` when they hold nothing else, and sets the times back. The
  `clean` line has the field `folded` (the number of parts), so a host can tell the user.
- **Unfold trusts nothing in the manifest.** It refuses a folder or a `.ravager-long` that is a link, and a
  folder that has a link (a junction, a symbolic link or another reparse point) in a folder above it (`reparse`,
  the check of clean: `scan.ReparseInChain`; step P7). The source
  of a part is only `.ravager-long\<number>`. The target is a list of names in the folder: each name is valid
  (not empty, not `.` or `..`, no separator, no `:`, no character that Windows does not permit, no space or
  dot at the end, no device name such as `CON`), the first name is not `.ravager-long`, and no number or path
  is two times in the manifest. A manifest that breaks a rule is refused before any rename (`bad_manifest`).
  Each folder above the target must be a folder that is not a link (else the part is kept: `reparse` or
  `parent_missing`). Unfold never replaces an entry (`exists`). The plan uses the same rule for names, so a
  fold never writes a name that unfold refuses (such an item is kept: `path_too_long`).
- **Repair after a crash.** A line whose part is still at its original place is ignored (`in_place`). A last
  line without an end of line that is not valid is ignored (the fold stopped while it wrote the line, so the
  part was not renamed). A `.ravager-long` without a manifest is empty (the fold stopped before the first
  rename): unfold removes it.
- **What stays kept.** An item whose own path is too long for the shell (`path_too_long`), an item that already
  has an entry `.ravager-long` (any case) and needs a new fold (`path_too_long`), an item where a name of a part
  is not valid for the manifest (`path_too_long`), and an item where a rename fails (for example a file in use:
  `in_use`). An item that has `.ravager-long` and needs no fold moves as it is.
- `Check` makes the plan too, so `--dry-run` tells the truth (the field `folded`) and changes nothing. `Move`
  makes the plan again immediately before the fold.
- The fold is in `internal/recycle/fold.go` (no build tag). The rename that never replaces an entry is
  `recycle.RenameNoReplace`, the one rename of the fold, of `unfold` and of the Trash: `MoveFileExW` on Windows,
  `renameat2(RENAME_NOREPLACE)` on Linux and `renamex_np(RENAME_EXCL)` on macOS. When the file system of Linux or
  macOS does not have the flag (`EINVAL`, `ENOTSUP`, `EOPNOTSUPP`, `ENOSYS`), the rename fails and the item stays.
  There is no plain `rename`: between a read of the target and a plain rename, another program can make the
  target, and the rename then replaces it. Only
  a bin with a limit uses the fold. The Trash of macOS and Linux has no limit (section 13.7: its `PathLimit`
  gives 0), so the fold never runs there. `unfold` works on each system.
- All barriers stay as they are. The fold never deletes a file of the user, never copies, and there is no fall
  back to a delete. When the limit of the plan is wrong, the sink refuses the move, and the item is unfolded
  and kept (`TestRealBinFoldUndo`).

Other ways that were not taken: (a) a record that Ravager writes into `$Recycle.Bin` by itself (the format is
not documented, and Explorer may not be able to restore or remove such an item); (b) a quarantine folder of
Ravager in the place of the bin (the decision of version 1 is: always the Recycle Bin); (c) a move of each deep
part to a short temporary path, then to the bin (the bin would have many items with wrong original paths).

In Conqueror (step 8), Ravager does the move: Conqueror starts `ravager clean --from <file> --json
--stdin-cancel` as a child process with pipes. Conqueror makes its Undo record from `bin_path`, and runs
`ravager unfold <folder>` after the Undo of an item that has `folded`. Conqueror never kills a clean during a
move: to stop the run, it closes the standard input of Ravager (section 7).

## 9. The hybrid ranker

Two scores for each candidate, each from 0 to 1:

- `score_safe`: the removal does no damage (the item is regenerable, or nothing uses it).
- `score_want`: this user wants to remove it (size, age, and the earlier decisions of the user).

Without the models, the scores come from a fixed table: a `safe` rule gives 0.95, a `review` item 0.5, and
`score_want` rises with the size and the age. The output then says `"models":"none"`. This is the case when
`Engine.Ranker` is nil (all tests that do not set a ranker) and when the variable `RAVAGER_MODELS` is `none`.
Section 9.6 tells what step 6 built.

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

**As built (step 7, 2026-12-19).** The decisions of the owner: the trees get the counts as inputs and were trained
again; feedback changes `score_want` only; `clean` writes no feedback (only the command `feedback` writes, and
Conqueror calls it in step 8); one file holds the decisions and the exclusion list.

- **The file (`internal/feedback`, no build tag).** `<data folder>/feedback.jsonl`, one JSON line for each
  decision: `v`, `time`, `decision` (`keep`, `clean`, `keep-always`, `forget`), `path`, and `rule`, `app`,
  `category`, `group` when they are known. Only this package opens a file with `O_APPEND` (`archtest`). The append
  refuses a file that is a link, a reparse point or a folder, and starts on a new line when the last line has no
  newline. A line that is not valid is skipped (`Book.Bad`). The data folder is Protected (`own_data`).
- **The counts.** For each path only the last keep, clean or keep-always line counts (keep-always counts as keep;
  forget does not change the counts). The counts are summed by rule id, by app (lower case), by category and by
  parent folder (the key of the system: the case is important on Linux only).
- **The exclusion list.** For each path, the last keep-always or forget line wins. The list is a protective list
  (section 13.3): the case is not important on each system. The check is at the start of `run.evaluate`, so it
  covers the rules, the project detectors, the built-in detectors and the network detector. An excluded path or a
  path inside it gives the why `excluded`; a path with an excluded path inside gives `contains_excluded`. `explain`
  gives these codes also for a path that no rule names. `clean` evaluates each item again, so it keeps an excluded
  item. When `clean` cannot read the file, it moves nothing (exit code 3); `scan` and `explain` write a warning and
  go on.
- **The command.** `feedback <keep|clean|keep-always|forget> <path> [--json]` and `feedback list [--json]`. The
  path need not exist (a decision after a clean). The fields come from `explain` when the path is a candidate,
  else from the rule whose pattern matches the path, else they are empty. `forget` of a path that is not on the
  list is an error (exit code 1); for a path inside an excluded folder it names the folder.
- **The tree inputs.** 8 inputs at the end of `rank.FeatureNames`: `fb_rule_keep`, `fb_rule_clean`, `fb_app_keep`,
  `fb_app_clean`, `fb_cat_keep`, `fb_cat_clean`, `fb_parent_keep`, `fb_parent_clean` (the count, at most 1,000).
  The `safe` model always gets them as 0, in the training and in Go (`withoutFeedback`), so feedback never changes
  `score_safe`, its reasons or gate 2. The `want` model has monotone constraints: a clean count can only raise
  `score_want`, a keep count can only lower it. A candidate with a count gets the reason `feedback`. With no models
  (`"models":"none"`) only the exclusion list works.
- **The training.** No real feedback exists yet, so `train/gb.py` simulates it: the true preference of a row is
  Beta(4·b, 4·(1−b)), where b is the target of step 6; half of the rows get no feedback; the other rows get counts
  for each key (mostly 0 to 5, sometimes 5 to 50) from that preference, mixed with noise (the weight of the key:
  rule 0.8, app 0.7, category 0.5, parent 0.9). The target of `want` is the true preference. The network did not
  change (the training is deterministic). The new trees: `safe` 58 trees, `want` 119 trees, 333.9 KB. Test part:
  `score_safe` log loss 0.052, accuracy 0.983; `model_doubt` on safe sources 16 of 445, 0 of 14 without
  `packages: true`; the target of 9.4 still holds (highest 0.880). Rows with no feedback: mean `score_want` 0.1144,
  the same as the table of step 6 (mean difference 0.016). 9,600 monotone checks: 0 faults. The safe model does
  not change with the counts.
- **Tests.** `internal/feedback` (the three path styles), `engine/feedback_test.go` (scan, explain and clean with
  the list; forget; the gate test: with the real and with a fake ranker, 40 keep or 40 clean lines for each
  candidate never change a group, never make an item safe and never change `score_safe`, and `score_want` moves
  in the right direction), `rank/feedback_test.go`, `cmd/ravager/feedback_test.go`.

### 9.6 As built (step 6, 2026-12-19)

**Training (`train/`, Python, PyTorch on the GPU, LightGBM).** `python train/train.py` makes the labels, trains
the two models, writes `internal/rank/model/names.rvnn`, `internal/rank/model/trees.rvgb`,
`internal/rank/testdata/parity.json` and the report `train/data/report.txt`. It stops with exit code 2 when the
target of 9.4 fails. The files are: `tokens.py` (the tokenizer), `labels.py` (the label generator), `nn.py`
(the network), `gb.py` (the tree features and the trees), `export.py` (the two file formats) and `train.py`.

**Data.** All in `train/data/` (not in git; it has the folder names of the owner):

- `dump-*.jsonl`: the scans of `tools/namedump` (read only) of the PC of the owner (Windows: the profile and the
  program folders, 80,924 folders), the Arch VM (11,291) and the macOS VM (12,337). Each line is a folder: the
  path, a sample of at most 32 file names, the counts, the size, the newest write, the extension groups, and
  the rule, the detector, the Protected code and the app folder that cover it.
- `synthetic/*.jsonl`: 813 folders that Haiku agents wrote from short prompts (one class for each file). A
  network that saw only real folders checks each line, and the report gives the agreement for each class. The
  disagreements were mostly gaps of the real data, so all lines stay, with a weight of 3.
- `owner_decisions.tsv`: the decisions of the owner in a cleanup session (path patterns and classes).

**Labels.** The class comes from the rule category (for some rules from a table in `labels.py`: model
folders are `model_data`, Claude debug folders are `log`), the project detectors (`build`), the Protected code
(`user_work`, `config`, `app_binary` for the system), the app install folders (`app_binary`), the names of
the app data folders (`Cache`, `Logs`, `Crashpad`, `Local Storage`), and the decisions of the owner. A folder
is `user_work` from the project search only when it is in the home folder and not in an app area (`AppData`,
`Library`, `/usr`, `/opt` and so on), and when no segment is a generated folder (`node_modules`, `build`,
`.dist-info`, a dot folder). Hard cases: 2,500 real `user_work` folders with code, documents or media get a
copy under a trap name (`cache`, `logs`, `tmp`, `build`, `dist`) with the same class and app. The split is by
app (CRC-32 of the app key: 10 % test, 10 % validation, 80 % train).

**Tokenizer (`rank/tokens.go`, `train/tokens.py`, the same output).** The lower case of each rune (U+0130
stays). A GUID (8-4-4-4-12 hex) becomes U+E001. A run of hex characters of 8 or more with a digit and a letter
becomes U+E000. A run of 4 or more digits becomes `#`. The name is cut to 64 runes. The trigrams are made over
U+E002 + name + U+E002 as UTF-8 bytes, and FNV-1a 32 modulo 4,096 gives the bucket. The extension is the text
after the last dot (none when the dot is first or last, or when it has more than 10 runes). `Rec.Sample` of the
scanner keeps the 32 file names with the smallest FNV-1a 64 hash, so the sample does not change with the order
of the listing. The path segments are `~` and the names below home, or the volume and the names.

**Network (`RVNN1`, 172.6 KB).** As in 9.1: the path vector is the weighted mean of the last 6 segments (the
weights are a softmax of a learned number for each position, over the segments that exist). The embedding is
8-bit with a scale for each row. Training: AdamW, 30 epochs, class weights, at most 150 examples for each app,
label smoothing, 60 % of the file names dropped in 30 % of the batches, and an extra loss when a `user_work`
example gets a removable probability over 0.5.

**Trees (`RVGB1`, 451.2 KB).** Two models: `safe` (58 trees, binary, Platt calibration on the validation part)
and `want` (148 trees). The 27 inputs (`rank.FeatureNames`): the 9 class probabilities, log size, log files,
log mean file size, days from the newest write (−1 when not known), the depth, the 9 shares of the extension
groups, and the flags rule, regenerable, detector and "the source is safe". The probabilities of the training
rows come from 4 networks that did not see the row (out of fold). Each example gives a row without flags and a
row with the flags of its source. Some rows of safe sources get the probabilities of a `user_work` folder with
the label 0, so the trees learn to doubt. The target of `want` is the fixed table of section 9 for removable
classes and 0.2 of it for other classes: the real target comes from the feedback of step 7. Not built yet:
days from the last use, the git inputs, "owner app installed" and "runs", the category and the feedback counts.
Step 7 added the 8 feedback inputs and trained the trees again (section 9.5); the numbers below are of step 6.

**Results on the test part (the 8-bit file).**

| | |
|---|---|
| Accuracy, balanced accuracy | 0.801, 0.837 |
| Target of 9.4 | 966 `user_work` examples, 0 at 0.9 or more (highest 0.880; Windows 0.686, macOS 0.496, Linux 0.880) |
| Recall of cache, build, log | 0.350, 1.000, 0.958 (the missed caches are mostly Cargo and Go caches in the test apps) |
| `score_safe` | log loss 0.057, accuracy 0.981 |
| `model_doubt` on safe sources | 22 of 445 rows, all from rules with `packages: true`; 0 of 14 without them |

**Gates (`engine/models.go`).**

1. `Engine.Ranker` gives the scores of each candidate of a rule, a project detector or a built-in detector. The
   reasons get the three inputs that moved `score_safe` most, as `model:<input>:+` or `model:<input>:-`.
2. A `safe` item with `score_safe` less than 0.5 becomes `review` with the reason `model_doubt`. A rule with
   `packages: true` (the packages of other people: Cargo sources, npm, pip) is not checked, because source code
   is normal there.
3. The network detector (id `network`, category `unknown`, always `review`) reads the folders one and two
   levels below the orphan places (SetOrphan). It skips the folders that a rule names (above, at or below),
   the published project folders, and the folders of its skip list (`detect.IsNetworkSkipFor`: app containers,
   installer caches, the folders of the system, the Trash, the keyrings). A folder is a candidate when the
   class cache, build, log or temp has a probability of 0.9 or more, first from the fast walk and then from the
   exact measure. The folder of an app (one level below) is a candidate only when it has no sub folder, so
   the network never offers the settings of an app with its cache. `explain` and `clean` find the same item
   (`networkItem`).
4. The Protected check runs last, as for all candidates.

`engine/models_test.go` checks that a model that says "safe" for each folder makes no item safe that was not
safe without it, that no Protected item becomes a candidate, that `model_doubt` works, and that the network
finds a new cache folder (with a fake model, so the test does not depend on the training). `rank/parity_test.go` checks the tokens, the shape features, the probabilities
(largest difference 3e-7), the tree inputs, the scores and the contributions against the 200 examples of
Python.

**A read-only scan of the PC of the owner (2026-12-19).** 12 seconds, 1,499 candidates. No `model_doubt`. The
network found 73 folders (2.9 GB), for example the shader caches of NVIDIA and AMD, `Code/CachedData` and
many `logs` and `Crashpad` folders. A first run also found `Package Cache`, the app container of Notepad and
`Microsoft/TokenBroker`; the skip list now removes them.

**The VMs (2026-12-19).** All tests pass on the Arch VM and the macOS VM (x86_64). A read-only scan of the
Arch VM: 36 candidates, the network found 22 (the `qmlcache` and shader caches of KDE in `~/.cache`, the cache
and the logs of an app in `~/.local/share`). The macOS VM: 5 candidates, the network found 3 (in
`~/Library/Caches`: PassKit, CloudKit, familycircled). No `model_doubt` on either VM.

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
- **The fold tests** (`recycle/fold_test.go`, `recycle/fold_windows_test.go`, `engine/clean_test.go`, with the
  fake bin and its `Limit`): the plan with the smallest number of parts, a fold and a move (the paths in the bin
  fit, the manifest has the head, the times and the parts), unfold after the move (the tree is as before: names,
  content and times), the undo after a refused move, a rename that fails in the middle (an open file:
  `in_use`), an undo that fails (the run stops, the manifest stays), an item that already has `.ravager-long`,
  an item path that is too long, parts with very long names (a file and a folder), a junction in the item (not
  entered), unfold of bad manifests (`..`, an absolute path, a drive, a device name, a link in the chain), the
  repair after a crash, unfold never replaces an entry, and `--dry-run` with a fold.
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
| 5b | Long paths in the Recycle Bin of Windows: the experiments for the limit, the fold and its undo, `unfold`, the fields `folded` and `bin_path` (section 8, "Long paths") | hard. Done (2026-12-19) |
| P1 | The three systems (section 13), part 1: the path styles, the layout of each system (known folders, folder sets, rule variables), the real and the fake environment of each system, `Canonical` | hard. Done (2026-12-19) |
| P2 | Part 2: the callers use the styles and the sets (`protect`, `rules`, `engine`, `apps`, `scan` helpers). No literal `\` outside Windows files. The tests use neutral paths. The results on Windows do not change | normal. Done (2026-12-19) |
| P3 | Part 3: the pack format for the three systems (`paths`, `running` and `source` for each system), the check of each system's section on each host, the pack of Windows in the new form | normal. Done (2026-12-19) |
| P4 | Part 4: the research notes `docs/research-macos.md` and `docs/research-linux.md` | normal (documents). Done (2026-12-19) |
| P5 | Part 5: the rules, the skip lists and the installer names of macOS and Linux, from the research notes | normal. Done (2026-12-19) |
| P6 | Part 6: the readers of macOS and Linux (exact reader, mount points, access time for each volume, online-only files, final path, hard links from the listing) | hard. Done (2026-12-19; the code of macOS and Linux did not run on a real system: section 13.13) |
| P7 | Part 7: the Trash of Linux and macOS (`internal/recycle/trash`), the barriers, the mover without a hold link, `bin_path` for the Trash (the field exists since step 5b), the bans of `archtest` | hard. Done (2026-12-19; the code of macOS and Linux did not run on a real system: section 13.13) |
| P8 | Part 8: the installed apps and the processes of macOS and Linux, the orphan places of each system | normal. Done (2026-12-19; the code of macOS and Linux did not run on a real system: section 13.13) |
| P9 | Part 9: the fixture maker and the tests of each system, the cross-build check, the workflow file, the documents | normal. Done (2026-12-19; the tests of macOS and Linux did not run: section 13.13) |
| 6 | `train/`: the label generator, the network, the trees, the export. Go inference and the parity test | hard. Done (2026-12-19; section 9.6) |
| 7 | `feedback`, the exclusion list, the feedback inputs | normal. Done (2026-12-19; section 9.5) |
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
| 12 | **The path limit of the Recycle Bin (experiment of step 5b, 2026-12-19, Windows 11 build 26300, `LongPathsEnabled`=1, fixture items `ravager-fixture-lim-*` in the temporary folder, `TestRealBinPathLimit` and `TestRealBinFoldUndo` in `recycle/shell`).** A binary search for each kind of item found the largest relative path that the bin takes. The folder of the user in the bin was `C:\$Recycle.Bin\<SID>` (62 characters), and an item in the bin had 71 characters (`$R` and 6 characters, and the extension of the item). (a) An item of 62 characters with a file at the end of the chain: the largest relative path was 196 (full path 259, path in the bin 268). (b) An item of 163 characters with a file: 95 (full path 259, path in the bin 167). (c) An item of 123 characters with an extension of 61 characters: 135 (full path 259, path in the bin 268). (d) One file name of 196 characters in an item of 62 characters: taken (full path 259); 197 was refused. (e) A chain of folders with no file (empty folders): taken up to the end of the search (320 characters, full path 484). Thus the rule: the bin refuses a folder when the full path of a file in it, at its old place, has more than 259 characters (`MAX_PATH` less 1). The length of the path in the bin does not count, and `LongPathsEnabled` does not change the rule. For a refused item, `PostDeleteItem` came for the folder with `COPYENGINE_S_NOT_HANDLED` (0x00270003), then the sink refused the permanent delete of the first child (flags 0x1002, without the recycle flag): `permanent_delete`, and no file was lost. The item path changes the limit of the relative path one for one. (f) With the fold, the npm cache of the fixture (a relative path of 263 characters) went to the bin with 1 part, and all after-checks passed (`TestCleanRealBin`). With a limit that was 40 too large, the plan folded 1 part, the bin refused the item, the undo gave the item back as before (names, sizes and times), and with the real limit the item went to the bin with 2 parts (`TestRealBinFoldUndo`). Open: the rule was measured on one build of Windows; a later build can differ (the margin of 10 and the sink protect the items). The items of the experiments stay in the Recycle Bin of the test PC | 5b (done 2026-12-19) |

## 13. The three systems (design, 2026-12-19)

Ravager works on Windows, macOS and Linux (owner). The Go names of the systems are `windows`, `darwin` and
`linux`. The processors are `amd64` and `arm64`. This section is the design. Section 11 has the steps P1 to P9.
Section 13.13 tells what is built and what is tested.

### 13.1 Decisions

- One source tree and one behaviour. The engine, the rules, the output and the safety rules are the same on the
  three systems. Only the platform layer differs.
- No cgo, and no new dependency. The system calls of macOS and Linux come from `golang.org/x/sys/unix`, which is a
  part of `golang.org/x/sys`. A build for another system from Windows thus needs no C compiler.
- Windows does not change: the same paths, the same `id` values, the same lines. New fields and new codes are
  additions.
- A link is never followed, on any system. On macOS and Linux a link is a symbolic link. A mount point below a
  scanned folder is never entered (section 13.6).
- The move to the Trash is one `rename` system call inside one file system. Ravager never copies an item to
  another file system and never deletes the original. If the rename is not possible, the item stays.
- Each fact about macOS or Linux in the rule pack has a primary source (`docs/research-macos.md`,
  `docs/research-linux.md`). No text comes from BleachBit, winapp2.ini or another cleaner.
- No macOS or Linux PC is available for this work (2026-12-19). Thus the design puts as much logic as possible
  in code without a build tag, where the tests on Windows can run it. Section 13.13 lists what no test ran.

### 13.2 The platform layer

| Package | Files for each system | What they give |
|---|---|---|
| `internal/env` | `real_windows.go`, `real_darwin.go`, `real_linux.go` | The inputs of the layout (known folders of Windows, `user-dirs.dirs`, the fixed drives), `Canonical` |
| `internal/env` | `style.go`, `layout.go` (no build tag) | The path style and the folder layout of each system, as pure functions |
| `internal/scan` | `attr_windows.go`, `fast_windows.go`, `exact_windows.go`, `final_windows.go`; `attr_unix.go` (the fast reader), `exact_unix.go`, `stat_linux.go`, `stat_darwin.go` (the open of a folder and the stat calls), `volume_linux.go`, `volume_darwin.go` (the access time for each volume), `final_linux.go`, `final_darwin.go`; `stat.go` (no build tag: the decisions) | The fast reader, the exact reader, the mount points, the access time for each volume, the final path |
| `internal/apps` | `procs_windows.go`, `procs_linux.go`, `procs_darwin.go`, `sources_windows.go`, `sources_linux.go`, `sources_darwin.go` | The processes that run, and the raw data of the installed apps |
| `internal/apps` | `plist.go`, `desktop.go`, `dpkg.go` (no build tag) | The readers of `Info.plist`, `.desktop` files and package lists, as pure functions |
| `internal/recycle/shell` | `*_windows.go` | The Recycle Bin of Windows (no change) |
| `internal/recycle/trash` | `ops_unix.go`, `ops_linux.go`, `ops_darwin.go` (the real file operations); `trash.go` (no build tag) | The Trash of Linux and macOS. `trash.go` has the logic: the choice of the trash folder, the names, the `.trashinfo` format, the move and its checks |
| `internal/recycle` | `rename_linux.go`, `rename_darwin.go`, `fsops_unix.go`, `fsops_windows.go`; `rename.go` (no build tag: `RenameNoReplace`, with no fallback to a plain rename) | The rename that never replaces an entry, the time of a folder |
| `cmd/ravager` | `bin_windows.go`, `bin_unix.go` | The choice of the real bin |
| `tools/mkfixture/fixture` | `alloc_windows.go`, `alloc_unix.go`, `times_windows.go`, `times_unix.go`, `link_windows.go`, `link_unix.go` | The allocated size, the creation time and the link of the fixture |

The engine, `rules`, `detect`, `protect`, `rank` and `out` have no build tag and no system-specific code. They
get the differences as data from `internal/env` (the style, the folders, the sets) and through the functions of
the table above.

### 13.3 Paths

**The style.** `env.Style` is the path style of one system. `env.StyleOf(os)` gives it, and `env.Host` is the
system of the program. A style has pure functions: `Sep`, `Clean`, `IsAbs`, `Volume`, `Segments`, `Join`, `Base`,
`Dir`, `Key`, `Within`, `Strictly`, `IsRoot` and `MatchName`. The styles of macOS and Linux use the package
`path`, so they give the same answers on each host. The style of Windows uses `path/filepath` on a Windows host
(no change of behaviour). On another host it uses a small portable version (a drive letter or a UNC prefix, the
separators `\` and `/`), which the pack check and the tests use. The package functions `env.Key`, `env.Within`
and the others are the functions of the host style. `protect` and `rules` take the style from the environment
(`Env.OS()`), so a test on Windows can check a pack and a Protected list with paths of Linux.

| Rule | Windows | macOS | Linux |
|---|---|---|---|
| Separator | `\` (and `/` is accepted) | `/` | `/` |
| Root | a drive root or a share (`C:\`) | `/` | `/` |
| `\\?\` prefix (`Long`, `Short`) | yes | no: both functions return the path | no |
| `Key` (the form that code compares) | cleaned, lower case | cleaned, lower case | cleaned, the case stays |
| Names of rules and detectors (`env.MatchName`) | case not important | case not important | exact case |
| Protective lists (`env.MatchFold`: secret names, Protected names, skip names) | case not important | case not important | case not important |
| A `\` in a name | not possible | a normal character | a normal character |

- **Case.** Linux is case-sensitive: `Cache` and `cache` are two folders, so a rule must match the exact name.
  macOS is usually not case-sensitive, and Ravager treats each macOS volume as not case-sensitive. A protective
  list ignores the case on each system, because that can only protect more.
- **The id.** `id` is "c" and the first 12 hex digits of the SHA-256 of `Key(path)`, as on Windows. Thus the id of
  a Linux path depends on the case, and the id of a macOS path does not.
- **Unicode.** Ravager does not change the Unicode form of a name. A path with another Unicode form of the same
  text is another key. The clean compares the final path of the open item with the path (step 4 of section 8),
  so such a path is kept with `reparse`.
- **Canonical folders.** On macOS and Linux the real environment resolves the symbolic links of each known
  folder one time at the start (for example `/tmp` is `/private/tmp` on macOS, and `/home` can be a link). The
  scanner follows no link after that. `env.Canonical` makes a path that the user types absolute and resolves
  the links of its parents. The last name stays as typed: if it is a link, the scan reports it with `reparse`
  and does not enter it. On Windows `Canonical` only makes the path absolute and clean (no change).
- **Length.** macOS has a path limit of 1,024 bytes and Linux of 4,096 bytes for one system call. A folder below
  that limit that the reader cannot open gives a `skipped` line with `error`, and its candidate gets
  `unread_part` (group `review`). The move to the Trash renames only the top folder, so a deep tree is not a
  problem for the clean (on Windows it is: section 12, item 7).

### 13.4 The folders of each system

`env.LayoutFor(os, inputs)` is a pure function. The inputs are the variables of the process, the text of
`user-dirs.dirs` (Linux), the known folders that Windows gives, and a root prefix for tests. The result has three
parts: the known folders, the folder sets, and the variables that a rule path can use. The real environment
calls it one time. The fake environment calls it with fake variables, so a fixture has the same layout as a real
profile of the host system. `env.NewFakeOS(os, root)` makes the fake environment of another system for tests of
pure logic.

**Known folders** (`Env.Folder`). A folder that a system does not have is an empty text.

| Known | Windows | macOS | Linux |
|---|---|---|---|
| `home` | the profile folder | `$HOME` | `$HOME` |
| `desktop`, `documents`, `pictures`, `music`, `videos` | the known folders of Windows | `~/Desktop`, `~/Documents`, `~/Pictures`, `~/Music`, `~/Movies` | `XDG_DESKTOP_DIR`, `XDG_DOCUMENTS_DIR`, `XDG_PICTURES_DIR`, `XDG_MUSIC_DIR`, `XDG_VIDEOS_DIR` of `user-dirs.dirs` |
| `downloads` | the known folder | `~/Downloads` | `XDG_DOWNLOAD_DIR`, default `~/Downloads` |
| `cache` | - | `~/Library/Caches` | `$XDG_CACHE_HOME`, default `~/.cache` |
| `config` | - | `~/Library/Preferences` | `$XDG_CONFIG_HOME`, default `~/.config` |
| `data` | - | `~/Library/Application Support` | `$XDG_DATA_HOME`, default `~/.local/share` |
| `state` | - | - | `$XDG_STATE_HOME`, default `~/.local/state` |
| `temp` | `%TEMP%` | `$TMPDIR`, default `/tmp` | `$TMPDIR`, default `/tmp` |
| `datadir` (the data of Ravager) | `%LOCALAPPDATA%\Ravager` | `~/Library/Application Support/Ravager` | `$XDG_DATA_HOME/ravager` |
| `localappdata`, `appdata`, `locallow`, `programdata`, `programfiles`, `programfilesx86`, `systemroot` | as in version 1 | - | - |

Rules for Linux: an XDG variable with a relative path is not valid, and the default applies (the XDG Base
Directory Specification). `user-dirs.dirs` is in the folder `config`. A line has the form
`XDG_NAME_DIR="$HOME/path"` or `XDG_NAME_DIR="/path"`. A value that is the home folder itself means "not set":
the folder is then an empty text, and it is not a folder of user work. A file that is missing gives the default
of `downloads` only.

**Folder sets** (`Env.Folders(set)`). The engine reads the sets. It has no folder name of a system.

| Set | Use | Windows | macOS | Linux |
|---|---|---|---|---|
| `roots` | Protected themselves (`root`). Their entries can be candidates | home, `appdata`, `localappdata`, `programdata`, `downloads`, `locallow` | home, `~/Library`, `cache`, `data`, `config`, `~/Library/Logs`, `~/Library/Developer`, `~/Library/Containers`, `~/Library/Group Containers`, `~/Library/Saved Application State`, `downloads`, `temp`, `/private/tmp`, `/Volumes` | home, `cache`, `config`, `data`, `state`, `~/.local`, `~/.var`, `~/.var/app`, `~/snap`, `downloads`, `temp`, `/tmp`, `/var/tmp`, `/mnt`, `/media` |
| `system` | Protected with all that they hold (`system`) | `systemroot`, `programfiles`, `programfilesx86` | `/System`, `/Library`, `/Applications`, `/usr`, `/bin`, `/sbin`, `/opt`, `/cores`, `/private`, `~/Applications`, `~/.Trash` | `/bin`, `/boot`, `/dev`, `/etc`, `/lib`, `/lib32`, `/lib64`, `/libx32`, `/opt`, `/proc`, `/root`, `/run`, `/sbin`, `/snap`, `/srv`, `/sys`, `/usr`, `/var`, `/nix`, `/gnu`, `/lost+found`, `~/.local/bin`, `~/.local/lib`, `data/flatpak`, `data/Trash` |
| `allowed` | Exceptions inside a `system` folder: not Protected by that rule | - | `temp`, `/private/tmp` | `/var/tmp` |
| `private` | The private data of the user. Protected with all that they hold (`secret`) | - | `~/Library/Keychains`, `~/Library/Mail`, `~/Library/Messages`, `~/Library/Safari`, `~/Library/Calendars`, `~/Library/Accounts`, `~/Library/Cookies`, `~/Library/Mobile Documents`, `~/Library/CloudStorage`, `data/MobileSync`, `data/AddressBook` | `data/keyrings`, `data/kwalletd`, `data/containers`, `~/.pki`, `~/.mozilla`, `~/.thunderbird` |
| `user_work` | The work of the user (`user_work`) | Desktop, Documents, Pictures, Music, Videos | Desktop, Documents, Pictures, Music, Movies | the folders of `user-dirs.dirs` that are set: desktop, documents, pictures, music, videos, templates, public share |
| `review_only` | Only `review` (section 3) | `%LOCALAPPDATA%\pypoetry\Cache\virtualenvs` | `cache/pypoetry/virtualenvs` | `cache/pypoetry/virtualenvs` |
| `orphan` | The orphan detector reads their direct sub folders | `appdata`, `localappdata`, `locallow` | `data`, `cache`, `~/Library/Logs`, `~/Library/Saved Application State` | `config`, `data`, `cache`, `state`, `~/.var/app`, `~/snap` |
| `apps` | Each sub folder, and each folder one level below, names an installed app | `programfiles`, `programfilesx86`, `%LOCALAPPDATA%\Programs` | `/Applications`, `/System/Applications`, `~/Applications`, and `Cellar` and `Caskroom` in `/opt/homebrew` and `/usr/local` | `/opt`, `/snap`, `/var/lib/flatpak/app`, `data/flatpak/app`, `~/Applications` |
| `no_walk` | The project search without paths does not enter them | `appdata`, `localappdata`, `programfiles`, `programfilesx86`, `programdata`, `systemroot` | `~/Library`, `~/Applications`, and the set `system` | `cache`, `config`, `data`, `state`, `~/.local`, `~/.var`, `~/snap`, and the set `system` |

Without paths, the project search also does not enter the folders of the home folder whose name starts with a
dot (as on Windows). `--all-drives` adds the fixed drives: on Windows the drives of the type `DRIVE_FIXED`, on
Linux the mount points of `/proc/self/mountinfo` whose source is a block device (`/dev/...`, not `squashfs`), on
macOS the local volumes below `/Volumes` that are not read-only. Limit: on macOS the search does not find a
project that is outside the home folder on the start volume (for example in `/Users/Shared`).

**As built in steps P3 and P5 (2026-12-19).** The code (`internal/env/layout.go`) has more entries than the table.
Each one protects more, or lets a rule of the pack reach a folder that the research notes confirm:

- `roots`, macOS: also `/tmp`.
- `system`, macOS: also `/var`, `/etc`, `~/.cargo/bin`, `~/go/bin` and `~/.local/share/uv`. Linux: also
  `~/.cargo/bin`, `~/go/bin`, `data/uv`, `~/.local/share/uv`, `data/pypoetry` and `~/.local/share/pypoetry`. These
  folders hold installed programs, not caches.
- `allowed`, macOS: `temp` only when it is below `/var/folders` or `/private/var/folders` (the temporary folder
  that macOS gives each user), and `/private/tmp`. Linux: also the home folder when it is below `/var/home`
  (Fedora Silverblue and other systems of this kind).
- `private`, macOS: also `~/Library/Containers`, `~/Library/Group Containers`, `cache/com.apple.Safari`,
  `config/pnpm`, the profiles of the browsers and the user data of the editors in `data` (Chrome and its
  channels, Chromium, Edge, Brave, Vivaldi, Firefox, `Code/User`, JetBrains, Claude, Cursor), `~/.vscode`,
  `~/.vscode-shared` and `~/.docker`. Linux: also the same kinds of folders in `config` (the browsers,
  `Code/User`, JetBrains, Cursor, `pypoetry`, `containers`, `docker`, `gcloud`) and in `data` (JetBrains,
  `akonadi`, `docker`, `gnome-boxes`, `libvirt`, `Steam`), and `~/.vscode`, `~/.vscode-shared`, `~/.docker`,
  `~/.wine` and `~/.steam`.
- **The project search and the set `system`.** The project search does not enter a folder of the set `system`.
  The exception is a folder that has an `allowed` folder below it (for example `/private` and `/var` on macOS):
  the search enters it only on the way to the `allowed` folder (`engine/projects.go`: `hasAllowedBelow`,
  `gateSkip`).

**Rule variables** (`Env.Var`). A rule path names a variable as `%NAME%` on each system.

| System | Variables |
|---|---|
| Windows | each variable of the process (as in version 1) |
| macOS | `HOME`, `TMPDIR` |
| Linux | `HOME`, `XDG_CACHE_HOME`, `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_STATE_HOME`, `TMPDIR` |

On macOS and Linux a variable has the value of the layout: the default applies when the process has no value,
and the links are resolved. Another name has no value, and the loader refuses the path.

### 13.5 The rule pack for the three systems

A rule gives its paths for each system. The keys are `windows`, `darwin`, `linux` and `unix` (`unix` means
`darwin` and `linux`).

```yaml
version: 2026.12.4
rules:
  - id: pip-cache
    app: pip
    category: pkgcache
    group: safe
    regenerable: true
    packages: true
    paths:
      windows: ['%LOCALAPPDATA%\pip\Cache']
      darwin: ['%HOME%/Library/Caches/pip']
      linux: ['%XDG_CACHE_HOME%/pip']
    source: https://pip.pypa.io/en/stable/topics/caching/
    note: pip downloads the packages again when a project needs them.
  - id: cargo-registry-src
    app: Cargo
    category: pkgcache
    group: safe
    regenerable: true
    packages: true
    paths:
      windows: ['%USERPROFILE%\.cargo\registry\src']
      unix: ['%HOME%/.cargo/registry/src']
    running:
      windows: [cargo.exe, rustc.exe]
      unix: [cargo, rustc]
    source: https://doc.rust-lang.org/cargo/guide/cargo-home.html
```

- `paths` is a map of systems to lists. The old form (a plain list) stays valid in a user file of `rules.d`: it
  means the system that loads the file. The embedded pack must use the map.
- `running` is a list (all systems) or a map of systems to lists. A process name of Windows keeps its `.exe`.
- `source` is one text (all systems) or a map of systems to texts. In the embedded pack, each system that has a
  path needs a source. A `test:<id>` source is a check on a real PC of that system. `docs/checks.md` gets the
  column "system". No macOS or Linux PC was available, so the rules of these systems use `https` sources only.
- A rule with no path for the system of the program is not active on that system. `rules` lists the active
  rules, with the paths, the process names and the source of that system.
- A path of `darwin`, `linux` or `unix` uses `/` and must not have a `\`. A path of `windows` is as in version 1.
- **The check of each system on each host.** The loader checks the section of each system, not only the section
  of the host. For the host it uses the real layout. For another system it uses a sample layout of that system
  (`env.NewFakeOS`) and the style of that system. Each path must be absolute after the variables are expanded,
  must have no `.`, `..` or `**`, must not be Protected by the guard of that system, and a `safe` rule must not
  be on a review-only folder. A failure in the section of one system refuses the pack on each system. Thus
  `go test` on Windows finds a wrong path of Linux or macOS. The code of the map of systems is in
  `internal/rules/spec.go`.
- Project detectors have no paths. They are the same on the three systems, and the loader checks their folder
  names with the guard of each system. New detectors for macOS (for example
  Xcode) are in the same list.
- The rule `temp-old` stays a rule of Windows. Linux and macOS clean their temporary folders themselves, and
  `/tmp` holds the items of other users.
- Common rules (one id, paths for each system): the caches of package managers and compilers, the browser and
  Electron caches, and the data of AI tools. Rules of one system: the shader caches of Windows drivers and the
  leftovers of Windows; on macOS the folders of Xcode, Homebrew and CocoaPods; on Linux the Mesa shader cache and
  the thumbnail cache. The research notes decide each rule.
- **As built in steps P5 and P8.** The pack has the version `2026.12.6`. It has 46 active rules on macOS and 42
  on Linux. The process names (`running`) of macOS and Linux are the names of the programs of each tool (for
  example `cargo`, `rustc`, `ollama`, `brew`, `xcodebuild`). No source confirms each name, and no real system
  ran them. This is permitted because a name of `running` can only block a clean: a wrong name protects more
  or does nothing. It can never make a candidate.

### 13.6 The scanner on macOS and Linux

The rules of section 5 stay: read the folder listing, open no file, enter no link, keep one record for each
folder. An entry gets two new fields: `Mount` (the entry is the root of another file system) and `Links` (the
number of hard links, from the listing).

**The fast reader (phase 1).** `os.ReadDir` and `lstat` for each entry. A symbolic link is a link (`Reparse`).
A socket, a pipe or a device is an entry of 0 bytes that the reader never opens. An entry whose device number
is not the device number of its folder is a mount point.

**The exact reader (phase 2).** It opens the folder only (`O_RDONLY | O_DIRECTORY | O_NOFOLLOW`), reads the
names, and calls `fstatat` with `AT_SYMLINK_NOFOLLOW` for each name (on Linux `statx`). No file is opened.

| Value | macOS | Linux |
|---|---|---|
| Allocated size | `st_blocks` x 512 | `stx_blocks` x 512 |
| File ID (hard links) | `st_ino`. The tree is on one device, so the number is the key | `stx_ino` |
| Number of links | `st_nlink`. The link check of `links: true` opens no file | `stx_nlink` |
| Write time | `st_mtimespec` | `stx_mtime` |
| Creation time | `st_birthtimespec` | `stx_btime` when the file system gives it. Else the change time (`stx_ctime`), which is never older than the creation |
| Access time | See below | See below |
| Link | `S_IFLNK` | `S_IFLNK` |
| Mount point | the device number differs from the folder | `STATX_ATTR_MOUNT_ROOT` or another `stx_mnt_id` (kernel 5.8 and later), else the device number differs |
| Online-only | the flag `SF_DATALESS` | no such flag: never set |

- **No link in the path.** Where the system has it, the open of a folder refuses a symbolic link in each part
  of the path: `openat2` with `RESOLVE_NO_SYMLINKS` on Linux (kernel 5.6 and later), `O_NOFOLLOW_ANY` on macOS.
  When the system does not have the call (`ENOSYS`, `EINVAL`), the reader uses `O_NOFOLLOW`, which refuses a link
  as the last part. A folder that is a link gives `ErrFolderReparse`, as on Windows.
- **Mount points.** The walker does not enter a mount point below its start folder. It writes a `skipped` line
  with `"why":"mount"`. This is expected and does not change the exit code. The reasons: the size is the size on
  one volume, the hard link key is valid on one volume, and a tree with a mount point inside must not go to the
  Trash (a later "empty the Trash" would delete the files of the other file system). A candidate with a mount
  point inside has the reason `mount_inside` and the group `review`, and `clean` keeps it (`mount`). A candidate
  that is a mount point itself is not a candidate (`explain` says `mount`). A mount point above the start folder
  is not a problem. A Btrfs subvolume has another device number and counts as a mount point: this protects more.
  On Windows a volume mount point is a reparse point (`reparse`), so `mount` never appears there.
- **Online-only files (macOS).** A file with `SF_DATALESS` counts 0 bytes and is never opened. A folder with
  `SF_DATALESS` is not entered (`reparse`), because a listing downloads its content. Apple says that a `stat`
  of a path downloads each online-only folder in that path (`docs/research-macos.md`, section 6). The reader
  reads the flag of an entry through the descriptor of its folder (`fstatat`), and it never uses a path that
  goes through an online-only folder. The folders of iCloud Drive and of the other cloud providers
  (`~/Library/Mobile Documents`, `~/Library/CloudStorage`) are in the set `private`, so the walker does not
  enter them. The call that switches the download off for the process (`setiopolicy_np`) is not in
  `golang.org/x/sys`, so Ravager does not use it (section 13.14).
- **The access time.** `Env.LastAccessRecorded` is true on macOS and Linux, and the reader decides for each
  volume. When the access time of a volume is not a sign of use, the reader gives the zero time, and the zero
  time never counts. Linux: the mount options come from `/proc/self/mountinfo`. `noatime` gives the zero time.
  `relatime` (the default) and `strictatime` are usable: with `relatime` the access time is at most one day
  old when a file is read. macOS: the default of APFS updates the access time only when it is older than the
  write time, so it is not a sign of use. The reader uses it only when the volume has `MNT_STRICTATIME` and not
  `MNT_NOATIME` (`fstatfs`). The reader also reads the extended attribute `com.apple.lastuseddate#PS` of a
  file (the time that the Finder opened it), and takes the newer of the two. Reading an extended attribute does
  not open the file. The bulk-day rule of section 5 stays.
- **The size.** `st_blocks` counts the blocks of a clone (APFS) or a reflink (Btrfs, XFS) for each file. Thus
  the `size` of a folder with clones is larger than the space that a clean gives back. This is a limit of
  version 1 (section 13.14).
- **The final path** (step 4 of the clean). Linux: open with `O_PATH | O_NOFOLLOW`, then read the link
  `/proc/self/fd/<n>`. Without `/proc`, compare with `filepath.EvalSymlinks`. macOS: open with
  `O_EVTONLY | O_NOFOLLOW`, then `fcntl(F_GETPATH)`. The key of the result must be the key of the path.
- The walker never enters `.Trash`, `.Trashes`, a folder `.Trash-<number>`, `lost+found`, `$Recycle.Bin` and
  `System Volume Information`.

**As built in step P6 (2026-12-19).** The code differs from the text above in these points:

- **The fast reader** does not call `lstat` with a path for each entry. It opens the folder with `O_NOFOLLOW`
  and reads each name through the descriptor of the folder (`statx` on Linux, `fstatat` on macOS, without
  following a link). This opens no file, and on macOS it never uses a path through an online-only folder. A folder
  that is a link (`ELOOP`, or `ENOTDIR` and an `lstat` that finds a link) or an online-only folder gives`
  ErrFolderReparse`, as in the exact reader. The fast reader gives the zero access time: only the exact reader
  decides the access time of a volume. It gives the number of links.
- **Mount points.** An automount point (`STATX_ATTR_AUTOMOUNT`) also counts as a mount point, because an entry
  into it mounts a file system. Each `statx` and `fstatat` call of Linux has `AT_NO_AUTOMOUNT`. The device number
  rule applies to a folder always (a Btrfs subvolume protects more). It applies to an entry that is not a folder
  only when the kernel does not give the mount root bit (a kernel before 5.8, macOS): then a file on another device
  (a bind mount of a file) is a mount point, and the walker skips it (`mount`). When the kernel gives the bit, such
  an entry is a mount point only from the kernel data (the bit, `STATX_ATTR_AUTOMOUNT`, or another mount ID),
  because on overlayfs with more than one lower file system a regular file can have another device number.
  `scan.Stat` compares a path with the folder above it, read with the links followed (on macOS `/var` is a link
  to another volume). The engine checks if a candidate is a mount point itself with `scan.Stat` (the hook
  `Engine.Stat` replaces it in tests). Clean keeps an item with `mount_inside` with the why `mount` also with
  `--review`, before the checks of the group.
- **The fallback of `openat2`** also covers `E2BIG`. Only `ENOSYS` is kept for the run; `EINVAL`, `E2BIG` and
  `EPERM` fall back for one call. On macOS `EPERM` also falls back to `O_NOFOLLOW` (for a sandbox). `statx`
  falls back to `fstatat` on `ENOSYS` (a kernel before 4.11). There is no fallback to the fast reader.
- **A link above the folder.** `openat2` and `O_NOFOLLOW_ANY` refuse a link in each part of the path, so the
  readers need a path with the links of the parents resolved. The layout and `env.Canonical` give such paths. A
  link in a parent gives `ErrFolderReparse` (`reparse`), which is safe.
- **The creation time of macOS.** When `st_birthtimespec` is 0 (the file system has no birth time), the reader
  gives the change time, as on Linux.
- **The access time of Linux.** The decision for a device uses the mount of the first folder that the process
  reads on that device. A bind mount of the same device with other options gets the same decision. A path with
  no mount, or a `mountinfo` that cannot be read, gives the zero time.
- **`com.apple.lastuseddate#PS`.** The reader reads it with `Lgetxattr` (`XATTR_NOFOLLOW`) through the path of
  the file: x/sys has no call that reads an attribute through the descriptor of the folder without an open of
  the file. The path goes through the same folders as the open of the folder, which is not online-only. The
  reader reads the attribute only of a regular file that is not online-only. The research note (section 6, fact
  15) has no source for the format of this attribute; the format of this design is not confirmed.
- **The final path of macOS** is `filepath.EvalSymlinks`, as on Linux without `/proc`: x/sys has no `fcntl` call
  with a buffer for `F_GETPATH`, and Ravager does not use `unsafe` for it. A link as the last part or in a folder
  above gives another key, so the clean keeps the item (`reparse`).
- **Hard links.** On Windows `Links` is 0 (neither listing has the number), and the measure opens the file as
  before. On macOS and Linux the measure with `links: true` uses `Links` of the entry and opens no file. A name
  that goes away during a listing is left out with no line.
- The tests of the decisions are in `internal/scan/stat_test.go` and `internal/engine/mount_test.go` and run
  on each host. The tests `*_unix_test.go`, `*_linux_test.go` and `*_darwin_test.go` did not run (section 13.13).

### 13.7 The Trash on Linux and macOS

The package `internal/recycle/trash` is the real bin of Linux and macOS (built in step P7, 2026-12-19). It
implements `recycle.Bin`. The mover (`recycle.Mover`) and its checks stay. The logic (`trash.go`) has no build
tag: it works on a small interface of file operations (`trash.FS`: read an entry without a follow of a link,
with its device number, inode number, owner and mode; make a folder; make a file with exclusive creation; one
rename that never replaces; remove a file that is not a folder; read a small file; the mount of a path) and uses
the path style of the system (`env.StyleOf`). Thus the tests on each host run the logic with a fake in memory.
The real operations are thin files: `ops_unix.go`, `ops_linux.go`, `ops_darwin.go`. `trash.New` panics in a test
unless the environment is a fake one with its home folder in the temporary folder. Changes in
`internal/recycle`:

- `Volume.NoLimit`: the bin has no capacity limit. `Check` then skips the size barriers only; each other
  barrier stays. The Trash of Linux and macOS has no limit that the move enforces. The rename needs no free space.
- `Bin.Hold()`: tells if the mover must make a hold link for a file. The Recycle Bin of Windows needs it
  (section 8). The Trash does not: one `rename` cannot delete a file. The fake bin has the field `NoHold`.
- `Receipt.BinPath` goes to the output: the `clean` line has the field `bin_path` (the path of the item in the
  bin or the Trash). The Trash fills it.
- `Bin.PathLimit` (step 5b): the Trash gives 0 (no limit), so the fold never runs there.
- A `Volume` error that is an `*recycle.Error` keeps the item with its why code. A `Record` error that is an
  `*recycle.Error` gives the text of the failed check (the Trash names the path in the trash folder).
- `recycle.RenameNoReplace` is the one rename (section 8, "Long paths"). The why code `mount` is also in
  `internal/recycle` (`WhyMount`).

**The move, on both systems.**

1. Read the item without a follow of a link (`lstat`): its device number, its inode number and its type. A link
   is refused (`reparse`). A folder whose device number differs from its parent folder is refused (`mount`). The
   engine refuses both before with the same why codes. A file is not checked this way, because on overlayfs a
   file can have another device number than its folder; the device check of step 2 keeps such a file.
2. Find the trash folder of the volume of the item (below). The item and the trash folder must be on the same
   file system: the device number of the item (from `lstat`) must be the device number of the trash folder and
   of its `files` folder. A path prefix is never the proof. A network file system is kept (`not_fixed_drive`).
   An item that holds the trash folder or is in it is kept. When there is no trash folder: keep the item
   (`no_recycle_bin`, with the reason).
3. Pick a free name in the trash folder. The read of each name without a follow of a link must answer "does not
   exist". When the system refuses the read, the item stays (`no_recycle_bin`).
4. Rename the item into the trash folder with `recycle.RenameNoReplace`: `renameat2` with `RENAME_NOREPLACE` on
   Linux, `renamex_np` with `RENAME_EXCL` on macOS. When the file system does not have the flag, the rename
   fails: there is no plain `rename` (section 8, "Long paths"). An error keeps the item (`move_failed`). The error
   `EXDEV` (another file system) also keeps the item: there is no copy. A folder that the user cannot change
   (a read-only folder cannot move to another parent) is kept (`move_failed`); Ravager never changes a mode.
5. The checks after the move (`Record`): the original path does not exist, and the entry in the Trash with the
   chosen name has the device number and the inode number that the item had before the move (read without a
   follow of a link). On Linux the `.trashinfo` file must also still name the original path. If a check fails,
   the run stops (`after_check`), and the error names the path in the Trash.

**Barriers before the move** (`Volume` and `Check`, read-only): the item is not a link and not a mount point;
the file system is local (`Fixed`); a trash folder exists or can be made on the file system of the item, and
each part of it that exists is a real folder (not a link) that the user owns, on the device of the item (else
`NoBin`, with the reason in `Source`); a read of the name of the item in the trash folder works. `NoLimit` is
true: there is no size barrier. `--dry-run` makes no folder.

**Linux: the FreeDesktop.org Trash specification 1.0.**

- The home trash is `<data folder>/Trash` (`$XDG_DATA_HOME/Trash`), with the folders `files` and `info`. Ravager
  uses it for an item on the same file system as that folder (when `Trash` does not exist yet: as the data
  folder). It makes `Trash`, `files` and `info` when they are missing (mode 0700). The data folder must exist and
  be a real folder; Ravager does not make it.
- For an item on another file system, `$topdir` is its mount point from `/proc/self/mountinfo`
  (`env.ParseMountInfo`, `trash.MountFor`: the longest mount point that holds the path; the later line wins). The
  device number of `$topdir` must be the device number of the item. Ravager uses `$topdir/.Trash/$uid` when
  `$topdir/.Trash` is a folder, is not a symbolic link, has the sticky bit and is on the device, and
  `$topdir/.Trash/$uid` passes the checks or is missing (it is then made, mode 0700). Else it uses
  `$topdir/.Trash-$uid` and makes it when necessary (mode 0700). When neither is possible, the item is kept
  (`no_recycle_bin`). Ravager never moves such an item to the home trash, because that is a copy and a delete.
- A file system type of a network (`nfs`, `nfs4`, `cifs`, `smb3`, `smbfs`, `9p`, `ceph`, `fuse.sshfs` and others,
  `trash.LocalType`) is not fixed (`not_fixed_drive`).
- For each name `<name>`, `<name>.2`, `<name>.3` and so on (at most 10,000 tries, then the item stays): the name
  must be free in `files`, then Ravager makes `info/<name>.trashinfo` with exclusive creation (`O_EXCL`,
  `O_NOFOLLOW`, mode 0600). This reserves the name. When the name exists, it tries the next name. The file has
  the lines `[Trash Info]`, `Path=` and `DeletionDate=`. `Path` is the original path with percent-encoding (each
  byte that is not unreserved and not `/`): absolute in the home trash, relative to `$topdir` in a trash of
  `$topdir`. `DeletionDate` is the local time as `YYYY-MM-DDThh:mm:ss`. The file is written, synced and closed
  before the rename.
- When the write or the rename fails, Ravager removes the info file that it made (it is its own file, `unlink`)
  and keeps the item. It removes nothing else from a Trash.
- Ravager does not write the optional file `directorysizes`.
- A desktop can remove old items of the Trash by itself (a setting of the user). That is not a part of the move.

**macOS.**

- The Trash of the home volume is `~/.Trash`. For an item on another volume (from `statfs`: `f_mntonname`,
  `MNT_LOCAL`) it is `<volume>/.Trashes/<uid>`, only when `<volume>/.Trashes` exists (the Finder makes it).
  Ravager never makes `~/.Trash` or `.Trashes`; it makes `<uid>` in `.Trashes` when it is missing (mode 0700).
  Else the item is kept (`no_recycle_bin`). A volume without `MNT_LOCAL` is not fixed (`not_fixed_drive`).
- When the name exists in the Trash, Ravager adds a number before the extension (`name 2.ext`), with the same
  limit of tries.
- **"Put Back" does not work for these items.** The Finder keeps the original place in its own data, and only
  the Finder writes it. `NSFileManager` does not write it either, so cgo would not help. The user restores an
  item by hand, with the path in `bin_path` or in the scan file. An option that asks the Finder to do the move
  (through `osascript`) can give "Put Back", but then the Finder controls the move, macOS asks for a permission,
  and the checks are weaker. It is not built (section 13.14).
- **Privacy (TCC). Change of step P7.** macOS can refuse a listing of `~/.Trash` to a program without Full Disk
  Access. The first design used `F_GETPATH` on a descriptor for the check after the move; `golang.org/x/sys` has
  no safe call for it, and Ravager does not use `unsafe`. Thus, BEFORE the move, the choice of the free name
  reads the target name in the Trash without a follow of a link, and that read must answer "does not exist"
  (also `Volume` reads the name, so `--dry-run` tells it). When macOS refuses the read (`EPERM` or `EACCES`),
  the item stays (`no_recycle_bin`), and the error tells the user to give the terminal Full Disk Access. So
  nothing moves when the check after the move could not see the Trash. AFTER the move, the check reads the
  same name: it must have the device number and the inode number of the item. The check does not list the
  Trash. When the check fails, the run stops.
- macOS asks the user for consent when a program reads Desktop, Documents or Downloads. A folder that macOS
  refuses gives a `skipped` line with `denied` (exit code 2). The README tells the user to give the terminal
  Full Disk Access for a full scan.

**Files in use.** On macOS and Linux a file that a process has open can be renamed. There is no `in_use`. Thus
the process check (`blocked_by`) is the only protection against a clean of data that an app uses now.

**Tests.** The tests of the logic (`trash_test.go`, `fake_test.go`) run on each host with a fake file system
in memory: the choice of the trash folder (home, `$topdir/.Trash/$uid`, `$topdir/.Trash-$uid`, `~/.Trash`,
`.Trashes/<uid>`), the free name, the content of the `.trashinfo` file, the order of the steps, each failure (the
name is taken, the rename fails, `EXDEV`, the info file cannot be made or written, a trash folder is a link or
belongs to another user, the mount table does not match, a network file system, the refused read of macOS, the
check after the move finds another inode or another info file), and that no step removes or replaces an entry
that the move did not make. The real tests (`trash_unix_test.go`, `trash_linux_test.go`,
`trash_darwin_test.go`) use a fake environment whose home folder is in `t.TempDir()`, so the trash folder is in
the fixture and the Trash of the user is never touched. They did not run yet (section 13.13). The case "another
volume" needs a second file system, so it is tested only with the fake.

### 13.8 Installed apps and processes

The evidence list of section 5a stays. Each system fills it from its own sources. Ravager reads the metadata of
installed apps (package lists, `.desktop` files, `Info.plist` of app bundles). This is data about programs, not
content of the user. When in doubt, the app counts as installed.

| Source | macOS | Linux |
|---|---|---|
| App folders (the set `apps`) | The bundles `*.app` in `/Applications`, `/System/Applications`, `~/Applications`, and one level below. The name without `.app` | The folder names in `/opt`, `/snap`, the Flatpak app folders, `~/Applications` |
| Identifiers | `CFBundleIdentifier`, `CFBundleName` and `CFBundleExecutable` of `Contents/Info.plist` (XML or binary format, read by code of Ravager). The identifier and its parts between the dots | The Flatpak app ids and the snap names, and their parts |
| Package lists | The file names in `/var/db/receipts` (package ids). The folder names in `Cellar` and `Caskroom` of Homebrew | dpkg: the file names `/var/lib/dpkg/info/*.list`. pacman: the folder names in `/var/lib/pacman/local`. rpm: the output of `rpm -qa --qf '%{NAME}\n'` when `rpm` is on PATH (read-only) |
| Desktop entries | - | The files `*.desktop` in the `applications` folders of `$XDG_DATA_HOME` and `$XDG_DATA_DIRS`: the file name, and the keys `Name` and `Exec` |
| Programs | The file names in the folders of `PATH` | The file names in the folders of `PATH` |
| Processes | `sysctl kern.proc.all` (`unix.SysctlKinfoProcSlice`): the short name `p_comm`, and for the processes of the user the program path of `kern.procargs2`. A program in `X.app` also gives the name `X` | `/proc/<pid>/comm`, the first text of `/proc/<pid>/cmdline`, and the link `/proc/<pid>/exe` when the user can read it |

- **`running` and `running_app`.** The rules of section 6 stay. A name of `running` matches a process with that
  name. The case is not important on Windows and macOS, and it is important on Linux. On Linux `comm` has at most
  15 characters: a name of the rule that is longer also matches a `comm` that is its first 15 characters. On
  macOS the short name `p_comm` has at most 16 bytes, and the same rule applies with 16. A wrong match of this
  rule can only block a clean, so it is on the safe side.
- **Orphan places** are the set `orphan`. The skip list of system folders has a list for each system
  (`detect/builtin.go`, no build tag). On macOS a name that starts with `com.apple.` is a system folder.
- **Installers.** The file extensions of `old-installer` for each system: Windows `.exe`, `.msi`, `.msix`,
  `.msixbundle`, `.appx`; macOS `.dmg`, `.pkg`; Linux `.deb`, `.rpm`. An `.AppImage` file is the app itself, so
  it is not an installer.

**As built in step P8 (2026-12-19).** The code is in `internal/apps`:

- Pure code with no build tag, which the tests on each host run: `plist.go` (the XML format and the binary
  format `bplist00` of `Info.plist`, read by code of Ravager), `desktop.go` (the keys of a `.desktop` file),
  `packages.go` (the names of the package lists), `unix.go` (`Roots`, `RootsFor`, `fillUnix`: the sources of
  each system as paths below a root, so a test gives a fake root), `procfs.go` (the texts of `/proc`) and
  `procmatch.go` (`RunningMatches`, `RunningAppMatches`).
- Thin files for one system: `sources_linux.go`, `sources_darwin.go`, `procs_linux.go`, `procs_darwin.go`, and
  `run.go` (the program `rpm`, with a limit of 5 seconds; it only reads).
- `apps.ReadSources(e)` takes the environment, so a test never reads the real system.
- **Evidence that is not complete makes no orphan.** `apps.Reliable(os, evidence)` is true on macOS and Linux
  only when a main source gave names and no main source failed. When it is false, the orphan detector and the
  installer detector give no candidate (why `no_evidence`). On Windows it is always true, so no result of Windows
  changes.
- `blocked_by` uses `apps.RunningMatches` for `running` and `apps.RunningAppMatches` for `running_app`: the case
  rule of the system, and the cut names of 15 bytes (Linux) and 16 bytes (macOS).
- Not run on a real system: the format of `kern.procargs2`, the read of `/proc`, the real package lists and the
  real `Info.plist` files. The parsers ran on Windows with sample data only.

### 13.9 Protected lists

The Protected check of section 3 stays the last gate. The lists come from the folder sets (section 13.4) and
from names.

- From the sets: `roots`, `system` (without `allowed`), `private`, `user_work`, `review_only`, the data folder
  of Ravager, and each folder that holds one of them.
- Names at any depth, on each system (the case is not important): the names of section 3, and the new names
  `Keychains`, `keyrings`, `kwalletd`, `.password-store`, `.pki` and `.netrc` (`secret`); a folder whose name
  ends with `.vmwarevm`, `.pvm`, `.utm`, `.sparsebundle` or `.sparseimage` (`vm_disk`); a folder whose name ends
  with `.photoslibrary`, `.musiclibrary`, `.tvlibrary`, `.imovielibrary` or `.fcpbundle` (`user_work`); the
  trash folders `.Trash`, `.Trashes`, `.Trash-<number>` and `$Recycle.Bin` (`system`).
- A mount point is never a candidate (section 13.6).
- macOS privacy: the folders that need Full Disk Access (Mail, Messages, Safari and others) are in the set
  `private`. Ravager never needs to read them.

### 13.10 The output

All changes are compatible additions to format version 1.

- The `hello` line has the new field `os` (`windows`, `darwin` or `linux`).
- `skipped`: the new why code `mount` (macOS and Linux).
- `candidate`: the new reason `mount_inside`.
- `clean`: the field `bin_path` (added in step 5b for Windows; the Trash fills it too: the path in the trash
  folder), and the new why code `mount`. The Trash uses the why codes that exist: `no_recycle_bin` (no usable
  trash folder, or macOS refused a read in the Trash), `not_fixed_drive` (a network file system), `reparse`,
  `mount`, `move_failed` (also `EXDEV`) and `after_check`.
- The text for people says "Recycle Bin" on Windows and "Trash" on macOS and Linux.
- Paths have the separator of the system. An `id` is valid only on the system that made it.

### 13.11 The fixture maker and the tests

- `fixture.Build` makes the profile of the host system through the fake environment: `Users\u` with `AppData` on
  Windows, `Users/u` with `Library` on macOS, `home/u` with the XDG folders on Linux. The fake system folders are
  below the fixture root.
- A seeded rule item gets its path from the rule pack (the path of the rule for the host system), so the fixture
  follows the pack. Each system has its own seeds for the rules of one system. `expected.json` is made for the
  host system.
- The link of the junction test is a junction on Windows (`mklink /J`) and a symbolic link on macOS and Linux.
  The test is the same: after `clean`, the file behind the link exists and is unchanged.
- The seeds that stay on each system: hard links, names in other scripts, a deep path (more than 260 characters),
  the Protected set, the git working tree, the items of the built-in detectors.
- The creation time: Windows sets it. macOS and Linux have no sure way to set a birth time (on macOS the effect
  of `utimes` on the birth time is not confirmed), so on these systems the tests of the Downloads detectors
  use a hook of the reader that the fixture sets.
- Tests of pure logic for another system (`env.NewFakeOS`): the layout of each system, the Protected lists of
  each system, the check of the embedded pack for each system, the `.trashinfo` format, the choice of the trash
  folder, the parsers of `Info.plist`, `.desktop` and `user-dirs.dirs`. These run on each host.
- **The cross-build check.** `go run ./tools/crosscheck` runs `go build ./...` and `go vet ./...` for `windows`,
  `darwin` and `linux`, each with `amd64` and `arm64`. `go vet` also compiles the tests of that system. This must
  pass before each commit of a step of section 13.
- **As built in step P9.** The seeds are in `tools/mkfixture/fixture/seeds.go`. The creation times and the access
  times of the seeds are in the package `tools/mkfixture/fixtime`: on Windows it sets them on the files; on macOS
  and Linux it keeps them in a list, and the tests of the engine give them to the reader (`Engine.ReadDir`, a
  hook of the tests only). On macOS and Linux a fixture root goes through `fixture.Resolve` (the temporary
  folder of macOS is below the link `/var`, and the exact reader refuses a link in a path). The orphan tests on
  these systems make one installed app folder, so the evidence is reliable. The help text of `scan`, `clean`
  and `unfold` is in `cmd/ravager/help.go`, with one text for Windows and one for macOS and Linux.
- **A workflow file** (`.github/workflows/ci.yml`) runs the format check, build, vet and the tests on Windows, macOS
  and Linux runners, and `crosscheck`. `release.yml` publishes a release after each push to `main` that
  changes the program. `codeql.yml`
  and `vulncheck.yml` look for security faults.

### 13.12 The sequence

The steps P1 to P9 are in section 11. P1, P2 and P3 change the code of Windows and must keep each test green.
P4 can run at the same time. P5 needs P3 and P4. P6, P7 and P8 need P2. P9 is last.

### 13.13 What is tested, and what is not (2026-12-19)

The development PC has Windows 11. The owner has two virtual machines on it: macOS 26.7 (Intel, VMware) and
Arch Linux (kernel 7.3, VirtualBox). They have no Go. The test programs are built on Windows
(`GOOS=darwin` or `GOOS=linux`, `GOARCH=amd64`, `go test -c` for each package), copied with the source tree to the
machine, and run in their package folders.

- **Run on macOS 26.7 and Arch Linux (2026-12-19):** all tests of all packages pass, with no skip that says
  "Windows only" in a ported test. This includes the exact reader, the mount points, the final path, the readers
  of the installed apps and the processes, the fixture, and the real Trash (`TestRealTrashLinux`,
  `TestRealTrashDarwin`, `TestCleanRealTrash`: a clean of fixture items with the real file operations of the
  Trash; the trash folder is in the fake home folder of the fixture, never the Trash of the user).
- **Run as commands on the real profile of each machine:** `rules`, `scan` (read-only) and `explain`. They give
  42 active rules on Linux and 46 on macOS, and the found items are build folders and caches. `clean` did not
  run on a real profile (the safety rules permit `clean` on a fixture only, and the command has no fixture
  mode): the clean path ran in `TestCleanRealTrash`.
- **Faults that the first run found and that are corrected:** on macOS the data volume has the device number of
  the system volume (one APFS volume group), so the device rule did not see its mount point: `statfs` now marks
  it (`markMountRoot`, `stat_darwin.go`). Several tests had paths or names of Windows, or did not expect the
  link `/var` of macOS above the temporary folder.
- **Not run:** Linux on arm64 and macOS on Apple silicon (the machines are x86_64; the arm64 code is checked by
  `crosscheck` only); other distributions and file systems than ext4 (Arch) and APFS; a second volume with its
  own Trash; Full Disk Access refusals of macOS (the sshd of the macOS machine can read `~/.Trash`). On the
  Arch machine the engine tests run one test at a time: VirtualBox falls back to its slow mode (NEM) while the
  hypervisor of Windows is on, and the machine stalls under the whole package.
- **Not confirmed on a real system:** most paths of macOS and Linux in the rule pack. Each has a primary source.
  The scans found items of the rules `thumbnails` and `mesa-shader-cache` (Linux); the other folders did not
  exist on the machines.

### 13.14 Open items of the three systems

| # | Item |
|---|---|
| 1 | Done: the tests and the read-only commands ran on a macOS VM and an Arch Linux VM (section 13.13). Not done: Apple silicon, arm64 Linux, other distributions |
| 2 | macOS "Put Back" does not work for the items that Ravager moves. An option that uses the Finder is not built |
| 3 | Clones (APFS) and reflinks (Btrfs, XFS) make `size` larger than the space that comes back |
| 4 | macOS volumes that are case-sensitive are treated as not case-sensitive. A path that differs only in the Unicode form is another key |
| 5 | On Linux a process of an Electron app can have the name `electron`, so `running_app` does not see it. An open file does not block a move on macOS and Linux |
| 6 | The Trash of a second volume is tested only with the fake file system (it needs a second file system). On macOS it is used only when `.Trashes` exists |
| 7 | `--all-drives` on macOS does not search the start volume outside the home folder |
| 8 | rpm systems without the program `rpm`, and apps that are installed by hand outside the known places, give less evidence. The orphan detector can then report a folder of an installed app (group `review`) |
| 9 | A path longer than the limit of the system (1,024 bytes on macOS) cannot be read: `unread_part` |
| 10 | The orphan detector does not read `~/Library/Containers`, and it does not read the folders of the home folder that start with a dot |
| 11 | macOS privacy (TCC): no source tells if a command-line program can read a name in `~/.Trash` or rename an item into it without Full Disk Access. When macOS refuses the read of the name before the move, the item is kept (`no_recycle_bin`, step P7). This needs a test on a real Mac before a person uses `clean` there |
| 12 | A folder that is read-only cannot be moved to another parent folder on Linux (`EACCES`), and probably not on macOS. The module cache of Go is such a folder. Ravager does not change permissions, so the item is kept (`move_failed`). The official command is `go clean -modcache` |
| 13 | macOS: Ravager cannot switch off the download of online-only files for its process (`setiopolicy_np` is not in `golang.org/x/sys`). The protection is that it never enters an online-only folder and never enters the cloud folders |
| 14 | A fact of the research notes with the status NC is used only in a protective list (Protected, `private`, `no_walk`, skip names), where a wrong path can only protect more. It is never the path of a rule |
| 15 | The owner must decide: are old backups of an iPhone (`~/Library/Application Support/MobileSync`) `protected` or `review`? Now they are Protected (set `private`) |
| 16 | macOS (measured on 26.7): `/`, `/Users` and `/System/Volumes/Data` have the same device number (one APFS volume group), so the device rule does not see the mount point of the data volume. `statfs` marks a folder that is the mount point of its volume (`markMountRoot`). A walk of `/` thus does not enter `/System/Volumes/Data`, and it does enter `/Users` (a firmlink, not a mount point). No scan of Ravager starts at `/` now |
| 17 | macOS: the format of `com.apple.lastuseddate#PS` (16 bytes, seconds and nanoseconds) has no source in the research note (fact 15 says "do not use it"). Step P6 reads it as the design says. A value with another length or a time in the future is ignored |
| 18 | Linux: a Btrfs subvolume has another device number than its mount point, so an item in a subvolume that is not the home trash file system finds no trash folder of `$topdir` (the device of `$topdir` differs): it is kept (`no_recycle_bin`). On overlayfs a file can have another device number than its folder: it is kept too |
| 19 | The list of network file system types of Linux (`trash.LocalType`) is a list of known names. A network type that is not in the list counts as local; the move is then still one rename, or it fails |
| 20 | Linux: when the data folder (`$XDG_DATA_HOME`) does not exist, Ravager does not make it, and an item of the home file system is kept (`no_recycle_bin`). macOS: Ravager never makes `~/.Trash` |
| 21 | A file system without a rename that refuses to replace an entry keeps each item (`move_failed`): Ravager has no plain rename (section 8). Not confirmed which file systems this is; probably OpenZFS before 2.2 and some FUSE file systems on Linux, and exFAT and FAT volumes on macOS. ext4, Btrfs, XFS, tmpfs, APFS and HFS+ have the flag. A fallback with no time window is possible (make an empty folder with `mkdir`, then rename the folder onto it; for a file, a hard link and then the removal of the old name). It is not built: the owner decides |
