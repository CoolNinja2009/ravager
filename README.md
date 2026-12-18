# Ravager

Ravager is a command-line tool for Windows that finds disk space that you can get back: build output of
projects, shader caches, caches of apps and package managers, old data of AI tools, folders of uninstalled
apps, and large items that nobody used for a long time. It gives a reason for each item.

- One program file. No installer, no service, no network access.
- It reads names, sizes and dates only. It never reads the contents of your files.
- It never deletes permanently. `clean` moves items to the Recycle Bin, and only the items that you list.
- Conqueror (the file manager) builds a UI over it.

Status: in development. See `DESIGN.md`.

```powershell
go build -o bin/ravager.exe ./cmd/ravager
bin\ravager.exe scan
bin\ravager.exe scan --json
```
