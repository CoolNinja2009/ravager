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

Status: in development. See `DESIGN.md`.

```powershell
go build -o bin/ravager.exe ./cmd/ravager
bin\ravager.exe scan
bin\ravager.exe scan --json
```
