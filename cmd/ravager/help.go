package main

import (
	"fmt"
	"strings"

	"ravager/internal/env"
	"ravager/internal/out"
)

// The help text of the commands scan, clean and unfold depends on the system of the program: the bin has
// another name, the folders are not the same, and the fold of long paths exists on Windows only. The text of
// Windows is the first one of each pair, as in the first version of the program.

const scanHelpWindows = `Usage: ravager scan [paths] [--json] [--out file] [--category c,...] [--min-size n] [--level l] [--all-drives]

Find the items that you can get back. Nothing is changed on the disk.

Without paths, scan reads the known locations of the rules and looks for the folders of projects (build
output) in the user profile folder, and in the folders Desktop, Documents, Pictures, Music and Videos when
they are outside the profile. It does not enter the data folders of apps (AppData) for projects.
With paths, scan limits the project search to those paths. The rules report only the folders inside them.

Options:
  --json             Write one JSON object on each line (format version 1).
  --out <file>       Write the JSON lines to a new file as UTF-8 (for clean --from). The file must not
                     exist. Without --json, the table also goes to the screen. With --json, the screen
                     gets nothing.
  --category c,...   Report only these categories (for example shader,build).
  --min-size n       Report only items of at least n bytes (a suffix K, M or G is allowed).
  --level l          Report only items of this clean level and the levels before it: surface, mid, deep,
                     extreme, all (default all). The level never changes the group.
  --all-drives       Also look for projects on each fixed drive (not with paths). The search does not
                     enter the Windows folder, the program folders, ProgramData and the Recycle Bin.
  --orphan-days n    An orphan folder must be unused for n days (default 180).
  --removed app      The folders of this app need no age, because you removed the app now. All other checks stay.
  --stale-days n     A stale entry of Downloads must be unused for n days (default 180).
  --stale-min-size n A stale entry must have at least n bytes (default 100M).

The built-in detectors find folders in AppData that no installed app has (orphan), large old entries in
Downloads (stale) and installers in Downloads of apps that are installed (leftover). They also find empty folders
(empty) and shortcuts whose target is gone (shortcut). Their items are always in the review group.

Exit codes: 0 success, 1 wrong usage, 2 success but some folders were not read, 3 failure.
`

const cleanHelpWindows = `Usage: ravager clean --from <file> [--dry-run] [--review] [--delete-safe|--delete-made] [--json] [--stdin-cancel]

Move the items of a file to the Recycle Bin. Only --delete-safe and --delete-made delete permanently.

The file has JSON lines: the candidate lines of "ravager scan --json", or lines with only "id" and "path".
Other lines of the scan output are ignored. The file can be UTF-8 (with or without a BOM) or UTF-16
with a BOM. In PowerShell, make it with: ravager scan --out scan.jsonl A line that is not valid stops the command before any move.
There is no clean of all items: without --from, clean does nothing.

Immediately before the move of each item, clean checks it again: the Protected check, the rule or the
detector (the item must be a candidate of the same rule and group), the processes that run, and links in
the path. Then it checks the Recycle Bin of the drive (a fixed drive, the bin is on, the item fits). An item
that fails a check is kept, and its line tells why. After each move, clean checks that the item is gone and
that the Recycle Bin has it. If this check fails, clean stops at once.

The Recycle Bin of Windows cannot take a folder when the full path of a file in it has more than 259
characters. Then clean folds the folder before the move: it renames the parts with long paths into the
folder .ravager-long in the item, with a manifest of their original places. The line of the item has
"folded" (the number of parts). If you restore such a folder from the Recycle Bin, run
"ravager unfold <folder>" to put the parts back. When the move does not succeed, clean undoes the fold.

Options:
  --from <file>      The file with the items.
  --dry-run          Do all the checks, but move nothing. Nothing on the disk changes.
  --review           Also move items of the group review. Without it, only safe items move.
  --delete-safe      Delete the safe items that programs make again (caches, build output) permanently, with
                     no way back. They need no space in the Recycle Bin. The other items go to the bin.
  --delete-made      The same for all items that programs make again, also from the group review
  --json             Write one JSON object on each line (format version 1).
  --stdin-cancel     Ravager stops the run as for Ctrl+C when standard input closes (or cannot be read). For a
                     program that starts Ravager with pipes. The item in work is finished first. Each
                     item that remains is kept with the why code cancelled. Exit code 3. Valid with
                     --dry-run too. Without this option, Ravager does not read standard input.
  --orphan-days n, --stale-days n, --stale-min-size n, --removed app
                     The thresholds of the built-in detectors. Use the values of the scan.


The variable RAVAGER_DATA_DIR sets the data folder of Ravager (feedback.jsonl and rules.d). It must be an
absolute path. If it is not, the command stops with exit code 1. An empty value means that it is not set.

Exit codes: 0 all items moved (or would move), 1 wrong usage or a bad file, 2 success but some items were
kept, 3 failure (the run stopped).
`

const unfoldHelpWindows = `Usage: ravager unfold <folder> [--json]

Put the parts of a folded folder back at their original places. Use it after you restore a folded folder
from the %s (the clean line of the folder had "folded").

Unfold reads <folder>\.ravager-long\manifest.jsonl and renames each part back. It never replaces a file or
a folder that exists: such a part stays in .ravager-long, and the output tells its path. Then make the
place free and run unfold again. When all parts are back, unfold removes the manifest and the folder
.ravager-long. Unfold does not follow links, and it refuses a manifest that is not valid.

Options:
  --json             Write one JSON object on each line (format version 1).

Exit codes: 0 all parts are back, 1 wrong usage, 2 some parts stay in .ravager-long, 3 unfold refused the
folder (nothing changed).
`

// scanHelp gives the help text of scan for a system.
func scanHelp(os env.OS) string {
	if os == env.Windows {
		return scanHelpWindows
	}
	where, places, installers := scanFolders(os)
	return strings.NewReplacer("{{closed}}", where, "{{places}}", places, "{{installers}}", installers).Replace(scanHelpUnix)
}

// scanFolders gives the parts of the text of scan that name the folders of macOS or Linux (DESIGN.md sections
// 13.4 and 13.6): the folders that the project search does not enter, the places of the orphan detector, and
// the extensions of installers.
func scanFolders(os env.OS) (closed, places, installers string) {
	if os == env.Darwin {
		return "the folder ~/Library, the folder ~/Applications and the system folders",
			"~/Library (Application Support, Caches, Logs and Saved Application State)",
			".dmg and .pkg"
	}
	return "the cache, config, data and state folders of the user, ~/.local, ~/.var, ~/snap and the system folders",
		"the config, data, cache and state folders of the user, ~/.var/app and ~/snap",
		".deb and .rpm"
}

const scanHelpUnix = `Usage: ravager scan [paths] [--json] [--out file] [--category c,...] [--min-size n] [--level l] [--all-drives]

Find the items that you can get back. Nothing is changed on the disk.

Without paths, scan reads the known locations of the rules and looks for the folders of projects (build
output) in the home folder, and in the folders Desktop, Documents, Pictures, Music and Videos when
they are outside the home folder. It does not enter {{closed}}.
It does not enter the folders of the home folder whose name starts with a dot.
With paths, scan limits the project search to those paths. The rules report only the folders inside them.

Options:
  --json             Write one JSON object on each line (format version 1).
  --out <file>       Write the JSON lines to a new file as UTF-8 (for clean --from). The file must not
                     exist. Without --json, the table also goes to the screen. With --json, the screen
                     gets nothing.
  --category c,...   Report only these categories (for example pkgcache,build).
  --min-size n       Report only items of at least n bytes (a suffix K, M or G is allowed).
  --level l          Report only items of this clean level and the levels before it: surface, mid, deep,
                     extreme, all (default all). The level never changes the group.
  --all-drives       Also look for projects on each local volume (not with paths). The search does not
                     enter the system folders.
  --orphan-days n    An orphan folder must be unused for n days (default 180).
  --removed app      The folders of this app need no age, because you removed the app now. All other checks stay.
  --stale-days n     A stale entry of Downloads must be unused for n days (default 180).
  --stale-min-size n A stale entry must have at least n bytes (default 100M).

The built-in detectors find folders in {{places}} that no installed app has (orphan),
large old entries in Downloads (stale) and installers in Downloads ({{installers}}) of apps that are
installed (leftover). They also find empty folders (empty). Their items are always in the review group.
A folder that holds the root of another file system is not entered, and it is not a candidate.

Exit codes: 0 success, 1 wrong usage, 2 success but some folders were not read, 3 failure.
`

// cleanHelp gives the help text of clean for a system.
func cleanHelp(os env.OS) string {
	if os == env.Windows {
		return cleanHelpWindows
	}
	put := ""
	if os == env.Darwin {
		put = `
On macOS, the command Put Back of the Finder does not work for these items. To get an item back, move it by
hand to its old place. Its clean line has "bin_path", the path of the item in the Trash.
`
	} else {
		put = `
The line of each item that moved has "bin_path", the path of the item in the Trash. A file manager that reads
the Trash of your desktop can restore it.
`
	}
	return strings.NewReplacer("{{bin}}", out.BinName(os), "{{put}}", put).Replace(cleanHelpUnix)
}

const cleanHelpUnix = `Usage: ravager clean --from <file> [--dry-run] [--review] [--json] [--stdin-cancel]

Move the items of a file to the {{bin}}. Ravager never deletes permanently.

The file has JSON lines: the candidate lines of "ravager scan --json", or lines with only "id" and "path".
Other lines of the scan output are ignored. The file can be UTF-8 (with or without a BOM) or UTF-16
with a BOM. Make it with: ravager scan --out scan.jsonl
A line that is not valid stops the command before any move.
There is no clean of all items: without --from, clean does nothing.

Immediately before the move of each item, clean checks it again: the Protected check, the rule or the
detector (the item must be a candidate of the same rule and group), the processes that run, and links in
the path. Then it checks the {{bin}} of the volume of the item (it must exist or be possible to make, it must
be a real folder that you own, and the item must not be a mount point or hold one). An item that fails a
check is kept, and its line tells why. After each move, clean checks that the item is gone and that the
{{bin}} has it. If this check fails, clean stops at once. Ravager never copies an item to another volume.
{{put}}
Options:
  --from <file>      The file with the items.
  --dry-run          Do all the checks, but move nothing. Nothing on the disk changes.
  --review           Also move items of the group review. Without it, only safe items move.
  --json             Write one JSON object on each line (format version 1).
  --stdin-cancel     Ravager stops the run as for Ctrl+C when standard input closes (or cannot be read). For a
                     program that starts Ravager with pipes. The item in work is finished first. Each
                     item that remains is kept with the why code cancelled. Exit code 3. Valid with
                     --dry-run too. Without this option, Ravager does not read standard input.
  --orphan-days n, --stale-days n, --stale-min-size n, --removed app
                     The thresholds of the built-in detectors. Use the values of the scan.


The variable RAVAGER_DATA_DIR sets the data folder of Ravager (feedback.jsonl and rules.d). It must be an
absolute path. If it is not, the command stops with exit code 1. An empty value means that it is not set.

Exit codes: 0 all items moved (or would move), 1 wrong usage or a bad file, 2 success but some items were
kept, 3 failure (the run stopped).
`

// unfoldHelp gives the help text of unfold for a system.
func unfoldHelp(os env.OS) string {
	if os == env.Windows {
		return fmt.Sprintf(unfoldHelpWindows, out.BinName(os))
	}
	return strings.NewReplacer("{{bin}}", out.BinName(os)).Replace(unfoldHelpUnix)
}

const unfoldHelpUnix = `Usage: ravager unfold <folder> [--json]

Put the parts of a folded folder back at their original places. Ravager never folds a folder on this system, because the {{bin}}
has no limit on the length of a path. Use this command only for a folded folder that came from another
system, or that you restored from the {{bin}}.

Unfold reads <folder>/.ravager-long/manifest.jsonl and renames each part back. It never replaces a file or
a folder that exists: such a part stays in .ravager-long, and the output tells its path. Then make the
place free and run unfold again. When all parts are back, unfold removes the manifest and the folder
.ravager-long. Unfold does not follow links, and it refuses a manifest that is not valid.

Options:
  --json             Write one JSON object on each line (format version 1).

Exit codes: 0 all parts are back, 1 wrong usage, 2 some parts stay in .ravager-long, 3 unfold refused the
folder (nothing changed).
`

// feedbackHelp gives the help text of feedback for a system. The text names the bin of the system.
func feedbackHelp(os env.OS) string {
	return strings.NewReplacer("{{bin}}", out.BinName(os)).Replace(feedbackHelpText)
}

const feedbackHelpText = `Usage: ravager feedback <keep|clean|keep-always|forget> <path> [--json]
       ravager feedback list [--json]

Tell Ravager what you decided for a path. Ravager keeps the decisions in the file feedback.jsonl in its data
folder. Nothing else is changed on the disk. The path need not exist: you can record a decision after a clean.

  keep           You keep this item. Ravager counts it for the rule, the app, the category and the parent
                 folder of the item, and it lowers the want score of similar items.
  clean          You cleaned this item (or you want to). Ravager counts it, and it raises the want score of
                 similar items. The command clean does not write this line: only you do.
  keep-always    Put the path on the exclusion list. Ravager never reports this path, a path inside it, or a
                 folder that holds it, and clean keeps such an item (why excluded or contains_excluded). The
                 case of the path is not important. This decision counts as keep too.
  forget         Take a path off the exclusion list. The path must be on the list as you gave it.
  list           Write the exclusion list, one path on each line.

The last decision for a path counts. Feedback changes the want score only. It never changes the group, the safe
score, the Protected check or the rules, and it never moves a file to the {{bin}}.

For keep, clean and keep-always, Ravager also writes the rule, the app, the category and the group of the item
when the path is a candidate or a rule names it.

The variable RAVAGER_DATA_DIR sets the data folder. It must be an absolute path. If it is not, the command stops
with exit code 1. An empty value means that it is not set.

Options:
  --json             Write one JSON object on the line: {"v":1,"type":"feedback",...}, or for list one
                     {"v":1,"type":"exclude","path":...,"time":...} line for each path.

Exit codes: 0 done, 1 wrong usage (also forget of a path that is not on the list), 3 the file cannot be read or
written.
`
