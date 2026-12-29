# How Ravager works

This document has the details of each command. The short introduction is in [README.md](../README.md).

Ravager is a command-line tool for Windows, macOS and Linux that finds disk space that you can get back: build
output of projects, shader caches, caches of apps and package managers, old data of AI tools, folders of
uninstalled apps, and large items that nobody used for a long time. It gives a reason for each item.

- One program file. No installer, no service, no network access.
- It reads names, sizes and dates only. It never reads the contents of your files, except the target in a shortcut (`.lnk`).
- It never deletes permanently. `clean` moves items to the Recycle Bin (Windows) or the Trash (macOS and Linux),
  and only the items that you list.
- It never follows a junction or a symbolic link, and it never enters another file system that is mounted in a
  folder.
- Conqueror (the file manager) builds a UI over it.

**Status of the three systems.** Windows is the system of the development PC: all tests run there, also with the
real Recycle Bin. On macOS 26.7 (Intel) and Arch Linux (x86_64), in virtual machines, all tests pass, also a
clean of test items with the real Trash code, and `rules`, `scan` and `explain` work on the real profile. Apple
silicon, arm64 Linux and other distributions are not tested yet. [DESIGN.md](../DESIGN.md) section 13.13 has the full list.

Rules: the program has a rule pack inside it (`internal/rules/pack`). A rule has paths for each system
(`windows`, `darwin`, `linux`, or `unix` for the last two). Each rule and each project detector has a `source`: a
URL of a primary source, or a check on a real PC (`docs/checks.md`). The rules of macOS and Linux have URL sources
only: no person looked at these folders on a real PC. Run `ravager rules` to see the rules of your system. `scan`
writes a table with one line for each project. `scan --json` writes one line for each candidate, with the field
`project` for a candidate from a project detector. The licenses of the data that Ravager took are in [NOTICE.md](../NOTICE.md).

Sizes: `size` is the space on the disk that a clean gives back. A file with two names in the folder counts one
time. For package stores, `shared` has the bytes of files that a hard link in another folder keeps. `blocked_by`
names the processes that run now and use the item (the table shows them in the column `BLOCKED BY`).
`last_used` uses the last access time when the system records it for the volume. On APFS, Btrfs and XFS a file
can share its data with a copy (a clone), and then `size` is larger than the space that comes back.

Scope: without paths, `scan` searches for projects in the home folder (the user profile folder on Windows) and in
the folders Desktop, Documents, Pictures, Music and Videos when they are outside it. It does not enter the
folders of apps and of the system (for example `AppData` on Windows, `~/Library` on macOS, `~/.cache`,
`~/.config` and `~/.local` on Linux); the rules name the items in these folders. `scan --all-drives` also searches
each fixed drive: the fixed drives of Windows, the volumes below `/Volumes` on macOS, and the mount points of
block devices on Linux.

Built-in detectors (always the review group): `orphan` finds folders of apps that no installed app matches and
that nobody used for 180 days (`--orphan-days`). The places are AppData, LocalAppData and LocalLow on Windows,
`~/Library/Application Support`, `~/Library/Caches`, `~/Library/Logs` and `~/Library/Saved Application State` on
macOS, and the XDG folders (config, data, cache, state), `~/.var/app` and `~/snap` on Linux. `stale` finds files
and folders in Downloads of 100 MiB or more that nobody used for 180 days (`--stale-days`, `--stale-min-size`).
`old-installer` (category `leftover`) finds installers in Downloads of apps that are installed (`.exe`, `.msi`,
`.msix`, `.msixbundle`, `.appx` on Windows; `.dmg`, `.pkg` on macOS; `.deb`, `.rpm` on Linux). A candidate can be a
file (`kind: "file"`). `explain` tells why a folder is not an orphan (for example `app_installed`). On macOS and
Linux, `orphan` and `old-installer` find nothing when Ravager cannot read a complete list of the installed apps
(`no_evidence`).

Models: two small models in the program give `score_safe` and `score_want` ([DESIGN.md](../DESIGN.md) section 9). A network
reads the names of the folder and of a sample of its files, and gives a class (cache, build, log, temp, user
work and so on). Trees join the class with the size, the age and the source, and give the scores. The three
inputs that moved `score_safe` most are in `reasons` (`model:p_cache:+`). A model never makes an item `safe`: a
`safe` item with `score_safe` less than 0.5 becomes `review` (`model_doubt`). The detector `network` (category
`unknown`, always review) finds folders one and two levels below the orphan places that no rule knows and that
the network sees as a cache, build output, logs or temporary files with a probability of 0.9 or more. Set
`RAVAGER_MODELS=none` to use the fixed table of scores and no network detector. The models run on the CPU in
microseconds, with no library. `train/` has the training (Python, PyTorch and LightGBM); see `train/README.md`.

Feedback: `ravager feedback keep <path>` and `ravager feedback clean <path>` record your decision about one item
in `feedback.jsonl` in the data folder of Ravager. From these lines Ravager counts the decisions for each rule,
app, category and parent folder, and the trees use the counts: more `clean` decisions raise `score_want`, more
`keep` decisions lower it (reason `feedback`). Feedback never changes `score_safe` and never makes an item `safe`.
`ravager feedback keep-always <path>` puts the path on the exclusion list: the path, and each item inside it or
that holds it, is never a candidate (`excluded`, `contains_excluded`), also for `clean`. `ravager feedback forget
<path>` removes the path from the list, and `ravager feedback list` shows the list. The data folder is
`%LOCALAPPDATA%\Ravager` on Windows, `~/Library/Application Support/Ravager` on macOS and
`$XDG_DATA_HOME/ravager` (`~/.local/share/ravager`) on Linux. The variable `RAVAGER_DATA_DIR` sets another data
folder: it must be an absolute path, else the command stops with exit code 1. No data leaves the PC. `clean`
writes no feedback.

Clean: `clean --from <file>` moves the items of a file (the output of `scan --json`, or lines with `id` and
`path`) to the bin of the system. Only `safe` items move; `--review` also moves `review` items. Immediately before
each move, clean checks the item again (the Protected check, the rule and the group, the processes that run,
links, mount points) and checks the bin of the volume. An item that fails a check stays, and its line tells why.
After each move, clean checks that the bin has the item, and stops at once if it does not. `--dry-run` does all
the checks and moves nothing. The line of a moved item has `bin_path` when the bin tells the path of the item.
Ctrl+C stops the run after the item in work; each item that remains gets a line with `cancelled`. A program that
starts Ravager with pipes gives `--stdin-cancel`: then Ravager stops the same way when its standard input closes.

- **Windows.** The checks of the bin: a fixed drive, the bin is on, the item fits. An item that does not fit in
  the free part of the bin is kept (`bin_full`), and an item that is larger than the bin is kept
  (`too_large_for_bin`). Then empty the Recycle Bin and run `clean` again. A folder with 100,000 files takes about
  25 seconds to move.
- **Linux.** The Trash of the FreeDesktop.org specification: `$XDG_DATA_HOME/Trash` for the file system of the
  home folder, else `.Trash/<uid>` or `.Trash-<uid>` at the top of the file system of the item. The file manager
  shows the item and can restore it.
- **macOS.** `~/.Trash` for the volume of the home folder, else `.Trashes/<uid>` on the volume of the item. The
  Finder shows the item, but its command "Put Back" does not work for these items: move the item back by hand.
  macOS can refuse the access of a terminal to the Trash. Then the item is kept, and the line tells you to give
  the terminal Full Disk Access.
- **macOS and Linux.** A move is one rename on the same file system. Ravager never copies an item to the Trash of
  another file system and then deletes the original. When a volume has no usable trash folder, when it is a
  network file system, or when its file system cannot rename without a replace, the item is kept
  (`no_recycle_bin`, `not_fixed_drive`, `move_failed`).

A clean does not free disk space by itself: the items are in the bin. You get the space back when you empty the
Recycle Bin or the Trash. Ravager never empties it.

Long paths (Windows only): the Recycle Bin of Windows cannot take a folder when the full path of a file in it has
more than 259 characters (deep `node_modules` folders, the npm cache). Then clean folds the folder before the
move: it renames the parts with long paths into the folder `.ravager-long` in the item, with a manifest of their
original places. Nothing is copied and nothing is deleted. The line of the item has `folded` (the number of
parts). If the move does not succeed, clean puts the parts back. If you restore a folded folder from the Recycle
Bin, it comes back folded. Then run `ravager unfold <folder>`: it puts each part back and removes
`.ravager-long`. It never replaces a file or a folder that exists. If a part stays (the output tells its path),
make its place free and run unfold again.

`scan --out <file>` writes the JSON lines to a new file as UTF-8 (it never writes over a file). `clean --from` also
reads UTF-16 with a BOM, so `scan --json > file` in Windows PowerShell 5.1 works too.

Status: in development. See [DESIGN.md](../DESIGN.md).

Windows:

```powershell
go build -o bin/ravager.exe ./cmd/ravager
bin\ravager.exe scan
bin\ravager.exe scan --json
bin\ravager.exe scan --all-drives
bin\ravager.exe scan --category orphan,stale,leftover
bin\ravager.exe scan --out scan.jsonl
bin\ravager.exe clean --from scan.jsonl --dry-run
bin\ravager.exe clean --from scan.jsonl
bin\ravager.exe unfold C:\Users\me\AppData\Local\npm-cache\_cacache
```

macOS and Linux:

```sh
go build -o bin/ravager ./cmd/ravager
bin/ravager scan
bin/ravager scan --out scan.jsonl
bin/ravager clean --from scan.jsonl --dry-run
bin/ravager clean --from scan.jsonl
```

You can build the program of another system on each PC (no cgo): for example `GOOS=linux GOARCH=arm64 go build
-o bin/ravager ./cmd/ravager`.

Tests: `go test ./...` never uses the real Recycle Bin or the real Trash of the user. The tests that move small
fixture items (folders named `ravager-fixture-*`) to the real bin of Windows run only with `RAVAGER_REAL_BIN=1`.
`go run ./tools/crosscheck` builds and vets the code and the tests for Windows, macOS and Linux (`amd64` and
`arm64`); run it before each commit. `.github/workflows/ci.yml` runs the tests on the three systems for each
push and each pull request.
