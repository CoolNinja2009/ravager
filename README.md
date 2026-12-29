# Ravager

[![CI](https://github.com/CoolNinja2009/ravager/actions/workflows/ci.yml/badge.svg)](https://github.com/CoolNinja2009/ravager/actions/workflows/ci.yml)
[![CodeQL](https://github.com/CoolNinja2009/ravager/actions/workflows/codeql.yml/badge.svg)](https://github.com/CoolNinja2009/ravager/actions/workflows/codeql.yml)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

Ravager is a command-line tool that finds disk space that you can get back. It works on Windows, macOS and Linux,
and it gives a reason for each item.

It finds:

- build output of projects, for example `node_modules`, `target` and `build`
- caches of package managers, apps, browsers and graphics drivers
- old data of AI tools
- folders that an uninstalled app left
- empty folders, and shortcuts whose target is gone
- old installers, and large downloads that nobody used for a long time

Ravager is in development. Make a dry run before each clean.

## Safety

- **The bin by default.** `clean` moves items to the Recycle Bin or the Trash. Ravager never empties it. Only with
  `--delete-safe` does it delete `safe` items that apps make again, and with `--delete-made` also those of the
  group `review`. You can't undo that.
- **You select the items.** `clean` moves only the items in the list that you give it, and only `safe` items
  unless you add `--review`.
- **A second check.** Immediately before each move, Ravager checks the item again: the rule, the programs that
  run, and the bin.
- **No links.** Ravager never follows a junction or a symbolic link.
- **Private.** Ravager reads names, sizes and dates, not the contents of your files. The one exception is the target in a
  shortcut of Windows. It has no network code.

## Install

Ravager is one program file with no installer.

1. Download the archive for your system from the [latest release](https://github.com/CoolNinja2009/ravager/releases/latest).
   `amd64` is for Intel and AMD processors. `arm64` is for Apple silicon and other ARM processors.
2. Extract the archive.
3. Run `ravager` in a terminal, or add its folder to your `PATH`.

The programs have no code signature, so Windows or macOS can show a warning at the first start. `SHA256SUMS` has the
checksums. To check that GitHub built an archive from this code, use the [GitHub CLI](https://cli.github.com):

```sh
gh attestation verify <archive> --repo CoolNinja2009/ravager
```

## Build

You need [Go](https://go.dev/dl/) 1.26.1 or later.

```sh
git clone https://github.com/CoolNinja2009/ravager.git
cd ravager
go run ./tools/getmodels
go build -o bin/ravager ./cmd/ravager
```

On Windows, use `-o bin/ravager.exe`.

`getmodels` gets the two models from [Hugging Face](https://huggingface.co/Cool2009/ravager-models) and checks their
SHA-256. It downloads only a file that is missing or different. The build puts the models in the program, so
Ravager itself does not use the network.

## Use

1. Scan. This step only reads.

   ```sh
   ravager scan --out scan.jsonl
   ```

2. Open `scan.jsonl` and remove the lines of the items that you want to keep.
3. Make a dry run. It does all the checks and moves nothing.

   ```sh
   ravager clean --from scan.jsonl --dry-run
   ```

4. Clean.

   ```sh
   ravager clean --from scan.jsonl
   ```

5. Empty the Recycle Bin or the Trash to get the space back.

| Command | Job |
|---|---|
| `ravager scan [paths]` | Finds the items. Without paths, it searches your home folder and the known cache folders |
| `ravager explain <path>` | Tells why an item is a candidate, or why it is not |
| `ravager clean --from <file>` | Moves the items of a scan to the Recycle Bin or the Trash |
| `ravager feedback keep-always <path>` | Puts a path on the list of items that Ravager never offers |
| `ravager unfold <folder>` | Repairs a restored folder that had very long paths (Windows) |
| `ravager rules` | Shows the rules for your system |

`ravager <command> --help` shows all options. [docs/usage.md](docs/usage.md) has the details.
Most commands accept `--json`, so another program can use Ravager.

## Groups

| Group | Meaning |
|---|---|
| `safe` | A rule or a project detector knows the item, and an app or a build can make it again |
| `review` | Look at the item before you clean it |

Two small models in the program sort the items and help to explain them. They run on your CPU. A model can move an
item from `safe` to `review`, but it can never make an item `safe`.

## Status of the systems

| System | Status |
|---|---|
| Windows 11 (x64) | The development system. The tests also ran with the real Recycle Bin |
| macOS 26 (Intel), Arch Linux (x64) | Tested in virtual machines |
| Other versions, distributions and processors | The code builds. CI runs the tests on the GitHub runners only |

On macOS, the "Put Back" command of the Finder does not work for these items. Move an item back by hand.

## Development

```sh
go vet ./...
go test ./...
go run ./tools/crosscheck
```

The tests use fake profiles and a fake bin. They do not touch your files. `crosscheck` builds and vets the code for
the three systems.

| Workflow | Job |
|---|---|
| `ci.yml` | Format, module checks, build, vet, tests on the three systems, race detector |
| `codeql.yml` | Security analysis of the code |
| `vulncheck.yml` | Known faults in Go and in the dependencies |
| `release.yml` | Publishes a release after each push to `main` that changes the program: archives for six targets, checksums and a build attestation |

A change of a document or the license starts no build and no release. The last number of the version goes up by 1
with each release. For a new first or second number, change `Version` in `internal/engine/engine.go`.

[DESIGN.md](DESIGN.md) has the architecture, the safety rules and the output format.
[train/README.md](train/README.md) tells how to train the models. They are on
[Hugging Face](https://huggingface.co/Cool2009/ravager-models).

## License

Ravager has the [MIT License](LICENSE). [NOTICE.md](NOTICE.md) has the notice for the project data from
[kondo](https://github.com/tbillington/kondo).
