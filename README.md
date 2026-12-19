# Ravager

Ravager is a command-line tool for Windows that finds disk space that you can get back: build output of
projects, shader caches, caches of apps and package managers, old data of AI tools, folders of uninstalled
apps, and large items that nobody used for a long time. It gives a reason for each item.

- One program file. No installer, no service, no network access.
- It reads names, sizes and dates only. It never reads the contents of your files.
- It never deletes permanently. `clean` moves items to the Recycle Bin, and only the items that you list.
- Conqueror (the file manager) builds a UI over it.

Rules: the program has a rule pack inside it (`internal/rules/pack`). Each rule and each project detector has a
`source`: a URL of a primary source, or a check on a real PC (`docs/checks.md`). Run `ravager rules` to see them.
`scan` writes a table with one line for each project. `scan --json` writes one line for each candidate, with the
field `project` for a candidate from a project detector. The licenses of the data that Ravager took are in
`NOTICE.md`.

Sizes: `size` is the space on the disk that a clean gives back. A file with two names in the folder counts one
time. For package stores, `shared` has the bytes of files that a hard link in another folder keeps. `blocked_by`
names the processes that run now and use the item (the table shows them in the column `BLOCKED BY`).
`last_used` uses the last access time when Windows records it.

Scope: without paths, `scan` searches for projects in the user profile folder and in the folders Desktop,
Documents, Pictures, Music and Videos when they are outside the profile. `scan --all-drives` also searches each
fixed drive.

Built-in detectors (always the review group): `orphan` finds folders in AppData, LocalAppData and LocalLow that
no installed app matches and that nobody used for 180 days (`--orphan-days`). `stale` finds files and folders in
Downloads of 100 MiB or more that nobody used for 180 days (`--stale-days`, `--stale-min-size`). `old-installer`
(category `leftover`) finds installers in Downloads of apps that are installed. A candidate can be a file
(`kind: "file"`). `explain` tells why a folder is not an orphan (for example `app_installed`).

Clean: `clean --from <file>` moves the items of a file (the output of `scan --json`, or lines with `id` and
`path`) to the Recycle Bin. Only `safe` items move; `--review` also moves `review` items. Immediately before each
move, clean checks the item again (the Protected check, the rule and the group, the processes that run, links)
and checks the Recycle Bin of the drive (a fixed drive, the bin is on, the item fits). An item that fails a check
stays, and its line tells why. After each move, clean checks that the Recycle Bin has the item, and stops at once
if it does not. `--dry-run` does all the checks and moves nothing. A folder with 100,000 files takes about 25
seconds to move.

A clean does not free disk space by itself: the items are in the Recycle Bin. You get the space back when you
empty the Recycle Bin. Ravager never empties it. An item that does not fit in the free part of the bin is kept
(`bin_full`), and an item that is larger than the bin is kept (`too_large_for_bin`). Then empty the Recycle Bin
and run `clean` again.

Long paths: the Recycle Bin of Windows cannot take a folder when the full path of a file in it has more than 259
characters (deep `node_modules` folders, the npm cache). Then clean folds the folder before the move: it renames
the parts with long paths into the folder `.ravager-long` in the item, with a manifest of their original places.
Nothing is copied and nothing is deleted. The line of the item has `folded` (the number of parts). If the move
does not succeed, clean puts the parts back. If you restore a folded folder from the Recycle Bin, it comes back
folded. Then run `ravager unfold <folder>`: it puts each part back and removes `.ravager-long`. It never replaces
a file or a folder that exists. If a part stays (the output tells its path), make its place free and run unfold
again.

`scan --out <file>` writes the JSON lines to a new file as UTF-8 (it never writes over a file). `clean --from` also
reads UTF-16 with a BOM, so `scan --json > file` in Windows PowerShell 5.1 works too.

Status: in development. See `DESIGN.md`.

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

Tests: `go test ./...` never uses the real Recycle Bin. The tests that move small fixture items (folders named
`ravager-fixture-*`) to the real bin run only with `RAVAGER_REAL_BIN=1`.
