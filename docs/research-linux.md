# Ravager research: Linux

Date: 2026-12-19. This document lists the facts that the Linux port of Ravager needs. It has the same method as
`docs/research.md` (the Windows note). The rule pack, the scanner and the clean code can use only the facts in this note
that have the status **C**.

## How to read this document

- **C** = confirmed. The agent read the fact in this session in a primary source: a specification, a man page, the
  official documents of a tool, or the source code of a tool. The source key points to the URL list at the end of each
  section.
- **NC** = not confirmed. The fact comes from memory, a forum, a blog, a wiki of a distribution, or a page that did not
  load or did not state the fact. Do not put an NC path in the rule pack.
- **Secondary** = a source that is not the owner of the fact (for example a man page that a distribution hosts). It is
  marked in the text. Secondary facts are C only when the page is the man page of the tool itself.
- The page fetcher gives a summary of a page, not the raw text. A quote in this note is the quote that the fetcher
  returned. Where two parts of a page disagree, the note says so. Where the fetcher said that a page did not state a
  fact, the note says "the page does not state this" and the fact is NC.
- Paths use `~` for the home folder. `$XDG_CACHE_HOME` is `~/.cache`, `$XDG_CONFIG_HOME` is `~/.config`,
  `$XDG_DATA_HOME` is `~/.local/share` and `$XDG_STATE_HOME` is `~/.local/state` when the variable is not set or is
  empty (C, section 1).
- Groups: **safe**, **review**, **protected** (see `DESIGN.md`, section 3). A model never makes an item safe.
- Process names: no primary source in this note gives the process name of an app. All process names are NC. A name in
  `/proc/<pid>/comm` has at most 15 characters (C, section 7), so a long name is cut. A rule must compare the first 15
  characters, or compare the name of the `exe` link.
- Ravager runs as a normal user, never as root. A folder that only root can change is out of scope (section 2.3).
- This research was done on a Windows PC. The agent did not run any Linux command. No "PC" status exists in this note.
  All Linux facts come from documents.

### License rule

BleachBit (GPL-3.0), winapp2.ini (CC BY-SA 4.0), Stacer and other cleaner tools are **not** a source for this note.
The agent did not read a rule file of any cleaner for this note. Each path here comes from a primary source. If a person
reads a cleaner as a list of ideas, the person must confirm each path in a primary source, and must not copy text,
lists or structure (see `docs/research.md`, section 1.2). Where this note has no primary source, the path is NC.

### Pages that did not load

These pages gave an error or no useful text. The facts stay NC.

- https://gitlab.freedesktop.org/xdg/xdg-user-dirs (the man page and the C source): the site showed an access-denied
  page (Anubis).
- https://support.mozilla.org/en-US/kb/profiles-where-firefox-stores-user-data: "A required part of this site couldn't
  load."
- https://docs.kde.org/stable5/en/kde-cli-tools/kcontrol/trash/index.html: HTTP 404.
- https://help.gnome.org/users/gnome-help/stable/files-delete.html.en: loaded, but it has no setting text.
- https://snapcraft.io/docs/snap-data: HTTP 404.
- https://docs.pytorch.org/docs/stable/hub.html: only a redirect text.
- The kernel document for Btrfs: loaded, but it does not state the device number rule.

---

## 1. The base folders

### 1.1 XDG Base Directory Specification

Version read: 0.8, published 2021-05-08 (C). The URL `https://specifications.freedesktop.org/basedir-spec/latest/`
redirects to `https://specifications.freedesktop.org/basedir/latest/`.

| # | Fact | Value | Status | Source |
|---|---|---|---|---|
| 1 | `XDG_DATA_HOME` default | `$HOME/.local/share` when unset or empty | C | [B1] |
| 2 | `XDG_CONFIG_HOME` default | `$HOME/.config` when unset or empty | C | [B1] |
| 3 | `XDG_STATE_HOME` default | `$HOME/.local/state` when unset or empty | C | [B1] |
| 4 | `XDG_CACHE_HOME` default | `$HOME/.cache` when unset or empty. It is the base folder for "user-specific non-essential data files". | C | [B1] |
| 5 | `XDG_DATA_DIRS` default | `/usr/local/share/:/usr/share/` | C | [B1] |
| 6 | `XDG_CONFIG_DIRS` default | `/etc/xdg` | C | [B1] |
| 7 | User executables | `$HOME/.local/bin`. Distributions "should" add it to `PATH`. | C | [B1] |
| 8 | Relative paths | "All paths set in these environment variables must be absolute." An implementation should treat a relative path as invalid and ignore it. | C | [B1] |
| 9 | Missing folder | An app that must write to a missing folder should create it with mode `0700`. It must not change the mode of an existing folder. | C | [B1] |
| 10 | `XDG_RUNTIME_DIR` | No default value. Mode MUST be `0700`. The owner is the user. Its life is bound to the login of the user. Files must not survive a reboot or a full logout. | C | [B1] |
| 11 | `XDG_RUNTIME_DIR` cleanup | Files "MAY be subjected to periodic clean-up". To keep a file, update its access time at least every 6 hours of monotonic time, or set the sticky bit. | C | [B1] |
| 12 | `XDG_RUNTIME_DIR` unset | An app should use a replacement folder and print a warning. | C | [B1] |
| 13 | Go on this rule | `os.UserCacheDir` on Linux uses `$XDG_CACHE_HOME` when set and not empty, else `$HOME/.cache`. It returns an **error** when `$XDG_CACHE_HOME` is a relative path. It also returns an error when `$HOME` is not defined. | C | [D26] |
| 14 | Chromium on this rule | Chromium takes the cache base from `$XDG_CACHE_HOME`, else `~/.cache` (section 3.1). | C | [G1] |

Rules for Ravager:

- The env layer must read the variable, treat an empty value as unset, and refuse a relative value (fact 8). The
  fallback is `$HOME/<default>`.
- A tool can ignore the variable. Many tools in this note use `~/.cache` and do not say that they read
  `XDG_CACHE_HOME`. A rule must list the plain `~/.cache` path and the variable path.
- `XDG_RUNTIME_DIR` (usually `/run/user/<uid>`) is not a candidate. The system makes it again at login. Ravager must
  never touch it, because a running desktop session holds sockets there (NC: the spec says the folder is bound to the
  login, and does not list what is inside).

### 1.2 `user-dirs.dirs` (xdg-user-dirs)

The man page of the tool is the source. The page is hosted by Arch Linux (**secondary** host, text of the man page
`user-dirs.dirs(5)`, version 0.20-1 of the Arch package). The official project pages did not load.

| # | Fact | Value | Status | Source |
|---|---|---|---|---|
| 1 | Place of the file | `$HOME/.config/user-dirs.dirs` per the man page. `xdg-user-dirs-update` creates and updates it. | C | [B2] |
| 2 | Format | Lines `XDG_NAME_DIR=VALUE`. A line that starts with `#` is a comment. The format is "designed to allow direct sourcing of this file in shell scripts". | C | [B2] |
| 3 | Variable names | `DESKTOP`, `DOWNLOAD`, `TEMPLATES`, `PUBLICSHARE`, `DOCUMENTS`, `MUSIC`, `PICTURES`, `VIDEOS` (so `XDG_DOWNLOAD_DIR` and so on) | C | [B2] |
| 4 | Value form | The man page says the value must be `"$HOME/Path"` or `"/Path"`. | C | [B2] |
| 5 | Defaults file | `user-dirs.defaults`, found through `XDG_CONFIG_DIRS` (default `/etc/xdg`) | C | [B2] |
| 6 | The file uses `XDG_CONFIG_HOME` | The man page says `$HOME/.config`. Whether the program reads `XDG_CONFIG_HOME` is not stated. Assume the program honors it, and test. | NC | - |
| 7 | `$HOME/` alone means "not set" | From memory: a value of `"$HOME/"` means that the user has no such folder, and the program uses `$HOME` for it. The man page text that the agent read does not state this. | NC | - |
| 8 | Default folder names | `Desktop`, `Downloads`, `Templates`, `Public`, `Documents`, `Music`, `Pictures`, `Videos` (English). The names are in the language of the user at the first login. The page does not list them. | NC | - |
| 9 | Quoting | The values are in double quotes. The page states no escape rule. A name can hold a space or a quote. | NC | - |

Rules for Ravager:

- Read the file as text. Do not run a shell. Accept the two value forms. Expand only a leading `$HOME`. Refuse any other
  `$`. Refuse a relative result.
- The user-work folders in `DESIGN.md` (Desktop, Documents, Pictures, Music, Videos) are the names `DESKTOP`, `DOCUMENTS`,
  `PICTURES`, `MUSIC` and `VIDEOS`. `DOWNLOAD`, `TEMPLATES` and `PUBLICSHARE` are also user content. `DOWNLOAD` must be
  Protected as a whole. A rule can name an old installer inside it only as `review`.
- A user can set a folder to a path on another disk, or to a path that is the same as `$HOME`. Test: a folder equal to
  `$HOME` must not make the whole profile protected twice, and must not make `$HOME` a candidate.

### 1.3 `/tmp`, `/var/tmp` and the cache tag

| # | Fact | Value | Status | Source |
|---|---|---|---|---|
| 1 | Default clean rules of systemd | The file `tmpfiles.d/tmp.conf` in the main branch of systemd has `q /tmp 1777 root root 10d` and `q /var/tmp 1777 root root 30d`. | C | [B3] |
| 2 | Meaning of the age | `/tmp` is cleaned after 10 days and `/var/tmp` after 30 days. A file counts as unused when it was neither changed nor read in that time. The work is done by `systemd-tmpfiles`. | C | [B4] |
| 3 | tmpfs | `/tmp` is "typically" on tmpfs (RAM and swap) and is empty after each boot. `/var/tmp` is typically on a disk and keeps its files over a reboot. | C | [B4] |
| 4 | Age rule in the manual | "If a file or directory is older than the current time minus the age field, it is deleted." | C | [B5] |
| 5 | The user timer | `systemd-tmpfiles-clean.timer` exists as a system unit and as a user unit. The page does not give the schedule. A run of `systemd-tmpfiles` by a normal user can raise the access time of the folders it checks. | C | [B6] |
| 6 | Apps use `$TMPDIR` | The systemd document tells apps to use `$TMPDIR` when it is set. An app can also hold a `flock()` lock on a file, or update its access time, to keep it from the clean. | C | [B4] |
| 7 | A distribution can change these ages, or turn the clean off | The values in fact 1 are the values of the upstream project. The agent read no distribution file. | NC | - |
| 8 | The cache tag | A folder that has a plain file `CACHEDIR.TAG` with the first 43 bytes `Signature: 8a477f597d28d172789f06886806bc55` is cache data that an app can make again. The tag marks the folder and everything below it. The file must not be a symbolic link. The tag is a hint. | C | [B7] |
| 9 | Hugging Face writes the tag | `huggingface_hub` creates `CACHEDIR.TAG` in its cache folder. | C | [A1] |
| 10 | Which other tools write the tag | From memory: Cargo (`target`), many build tools. Not read. | NC | - |

Rules for Ravager:

- `/tmp` and `/var/tmp` are the Linux case of the Windows `%TEMP%` item. Use the same design: only an entry that is
  older than N days (suggest 7), only the entries that the user owns, and never the top folder. The systemd clean can
  already remove entries after 10 days. A Ravager clean is useful only on a system with no such timer, or when `/tmp`
  holds big files of the user.
- The sticky bit on `/tmp` means that the user can remove only own entries. A move to the trash from `/tmp` is a copy
  (a different file system when `/tmp` is a tmpfs). See section 5.
- A tag `CACHEDIR.TAG` is a strong "regenerable" signal and a good `proof` name for a generic rule. Check the signature,
  and check that the file is not a link. Do not trust it alone for the group `safe`: the document says it is a hint.

### Sources for section 1

- [B1] https://specifications.freedesktop.org/basedir/latest/ (the older URL `.../basedir-spec/latest/` redirects here)
- [B2] https://man.archlinux.org/man/user-dirs.dirs.5 (secondary host; the man page of xdg-user-dirs)
- [B3] https://raw.githubusercontent.com/systemd/systemd/main/tmpfiles.d/tmp.conf
- [B4] https://raw.githubusercontent.com/systemd/systemd/main/docs/TEMPORARY_DIRECTORIES.md
- [B5] https://www.freedesktop.org/software/systemd/man/latest/tmpfiles.d.html
- [B6] https://www.freedesktop.org/software/systemd/man/latest/systemd-tmpfiles.html
- [B7] https://bford.info/cachedir/
- Sources [D26], [G1] and [A1] are in sections 2, 3 and 4.

---

## 2. Package manager and developer tool caches on Linux

Column "Regen cost": D = a download, B = a long rebuild. All process names are NC. Section 2.3 lists the folders that need
root.

### 2.1 Table

| # | Tool | Default path on Linux | How to show or change the path | Official clean command | Regenerable and cost | Group | Status | Source |
|---|---|---|---|---|---|---|---|---|
| 1 | npm | `~/.npm` (the cache setting). The data is in `~/.npm/_cacache`. | `npm config get cache`; config `cache` | `npm cache clean --force`; `npm cache verify`. The docs say the cache is self-healing. | Yes. D. | safe (the `_cacache` folder) | C | [D1][D2] |
| 2 | pnpm store | The pnpm pages that the agent read do not state the default. Memory: `$XDG_DATA_HOME/pnpm/store`, or a `.pnpm-store` folder at the top of the file system of the project. | `pnpm store path` (C) | `pnpm store prune` (C): removes packages that no project uses, and the metadata cache. Projects stay valid. | Yes. D. Hard links tie `node_modules` to the store. | safe through `prune` only | Path NC. Command C. | [D3] |
| 3 | pnpm cache (metadata) | Not stated. Memory: `$XDG_CACHE_HOME/pnpm`. | `pnpm config get cache-dir` (NC) | `prune` removes the metadata cache (C) | Yes. D. | safe | NC | [D3] |
| 4 | Yarn classic | The page does not state the default. Memory: `~/.cache/yarn`. | `yarn cache dir`; `--cache-folder`; `YARN_CACHE_FOLDER`; `cache` in `.npmrc` (C) | `yarn cache clean [module]` (C) | Yes. D. | safe | Path NC. Commands C. | [D4] |
| 5 | Yarn Berry, global | The page for the current Berry settings gives `globalFolder` default `$XDG_DATA_HOME/yarn/zpm`, or `~/.yarn/zpm` when that is not set. The name is `zpm`. Older Berry used `~/.yarn/berry` (memory). | `yarn config get globalFolder`; `enableGlobalCache` (default true) | `yarn cache clean` is allowed when `enableCacheClean` is true (default) | Yes. D. | safe | C for `zpm`. NC for `berry`. | [D5] |
| 6 | Yarn Berry, project | `<project>/.yarn/cache`. Used only when `enableGlobalCache` is false. | `cacheFolder` | - | **A project can commit this folder** (zero-install). | protected when git tracks it, else review | C (default value) | [D5] |
| 7 | Bun | `~/.bun/install/cache` | `BUN_INSTALL_CACHE_DIR`; `bunfig.toml` `[install.cache] dir` | `bun pm cache rm` (NC: the page does not state it) | Yes. D. Bun uses **hard links** on Linux (C): a file in the cache can have links in projects. | safe | Path C. Command NC. `XDG_CACHE_HOME` is not on the page. | [D6] |
| 8 | pip | `~/.cache/pip`. pip also reads `XDG_CACHE_HOME`. | `pip cache dir`; `pip cache info` | `pip cache purge` (HTTP and wheel caches); `pip cache remove <pkg>` (wheels only) | Yes. D, or B for wheels that pip built from source. | safe | C | [D7] |
| 9 | uv cache | `$XDG_CACHE_HOME/uv`, else `~/.cache/uv` | `uv cache dir`; `UV_CACHE_DIR`; `--cache-dir` | `uv cache clean` (all); `uv cache prune` (unused entries and centralized project environments); `--force` skips the lock | Yes. D. uv can hard link files from the cache into environments. A cache command waits while another uv command runs (5 minutes by default). | safe | C | [D8][D9] |
| 10 | uv Python and tools | Python builds `~/.local/share/uv/python`. Tools `~/.local/share/uv/tools`. Executables `$XDG_BIN_HOME`, then `$XDG_DATA_HOME/../bin`, then `~/.local/bin`. | `uv python dir`; `uv tool dir`; `UV_PYTHON_INSTALL_DIR`; `UV_TOOL_DIR` | `uv python uninstall`, `uv tool uninstall` (NC) | Not a cache. The user installed them. | protected | C (paths) | [D8] |
| 11 | Poetry cache | `$XDG_CACHE_HOME/pypoetry`, else `~/.cache/pypoetry` | `poetry config cache-dir`; `POETRY_CACHE_DIR` | `poetry cache clear --all` (C: "removes packages from cached repositories"); `poetry cache list` | Yes for the downloads. D. | safe for the cache part only (subfolder names NC) | Path C | [D10][D11] |
| 12 | Poetry virtualenvs | `virtualenvs.path` default is `{cache-dir}/virtualenvs` = `~/.cache/pypoetry/virtualenvs`. The `virtualenvs.in-project` option puts `.venv` in the project. | `poetry config virtualenvs.path`; `POETRY_VIRTUALENVS_PATH` | `poetry env remove`, `--all` (C) | **Inside the cache folder.** A delete of the cache folder removes the environments of the projects. | review-only (as `DESIGN.md`) | C | [D10][D11] |
| 13 | Poetry data and config | Data `~/.local/share/pypoetry` (also `POETRY_HOME`, `POETRY_DATA_DIR`). Config `~/.config/pypoetry` (`POETRY_CONFIG_DIR`). | as left | - | Not a cache. | protected | C | [D10] |
| 14 | conda packages | The page that the agent read gives no default for `pkgs_dirs`. Memory: `<conda root>/pkgs` and `~/.conda/pkgs`. | `conda config --show pkgs_dirs` (NC) | `conda clean --all` (C: index cache, unused packages, tarballs, tempfiles, logfiles). `--force-pkgs-dirs` "breaks environments that use symlinks to the package cache". | Yes. D. Environments link to `pkgs`. | safe through `conda clean` only | Path NC. Command C. | [D12][D13] |
| 15 | conda environments | The page gives no default. Memory: `<root>/envs`, `~/.conda/envs`. The search order of `.condarc` files is C (`~/.condarc`, `~/.conda/`, `$XDG_CONFIG_HOME/conda/` and others). | `conda config --show envs_dirs` (NC) | `conda env remove` (NC) | **Not regenerable without an environment file.** | review (never safe) | NC | [D12] |
| 16 | Cargo: base | `$HOME/.cargo/`. `CARGO_HOME` changes it. | `echo $CARGO_HOME` | - | - | - | C | [D14] |
| 17 | Cargo: `registry/src` | `~/.cargo/registry/src` ("unpacked into registry/src") | - | - | Yes. Unpacked from `registry/cache`. Fast. | safe | C | [D14] |
| 18 | Cargo: `registry/cache` | `~/.cargo/registry/cache` (`.crate` archives) | - | - | Yes. D. Needed for an offline build. | review | C | [D14] |
| 19 | Cargo: `registry/index` | `~/.cargo/registry/index` (a bare git repository of metadata) | - | - | Yes. D. | review | C | [D14] |
| 20 | Cargo: `git/checkouts`, `git/db` | `~/.cargo/git/checkouts`, `~/.cargo/git/db` | - | - | `checkouts`: yes, from `db`. `db`: yes, from the network. | `checkouts`: safe. `db`: review. | C | [D14] |
| 21 | Cargo: `bin`, `.crates.toml`, `.crates2.json`, `config.toml`, `credentials.toml` | `~/.cargo/...` | - | - | `bin` holds programs from `cargo install` and `rustup`. `credentials.toml` holds the login of the registry. | protected | C | [D14] |
| 22 | Go build cache | A subfolder `go-build` "in the standard user cache directory", which is `$XDG_CACHE_HOME/go-build`, else `~/.cache/go-build` on Linux. | `go env GOCACHE` | `go clean -cache` (`-testcache`, `-fuzzcache`) | Yes. B. | safe | C (two pages combined) | [D15][D26] |
| 23 | Go module cache | `GOPATH/pkg/mod`. `GOPATH` defaults to `$HOME/go`. So `~/go/pkg/mod`. | `go env GOMODCACHE` | `go clean -modcache` | Yes. D. **The files and folders are read-only** unless `-modcacherw` was used (C: the flag "leaves directories read-write instead of read-only"). A plain delete fails. | safe, with the action `go clean -modcache` | C | [D15][D16] |
| 24 | Go tools | `$GOBIN`, else `$GOPATH/bin` = `~/go/bin` | `go env GOBIN GOPATH` | - | Installed programs. | protected | C | [D15] |
| 25 | NuGet global-packages | `~/.nuget/packages` | `dotnet nuget locals global-packages --list`; `NUGET_PACKAGES`; `globalPackagesFolder` | `dotnet nuget locals global-packages --clear`. A cleanup tool must delete `.nupkg.metadata` first. | Yes. D at the next restore. | safe | C | [D17] |
| 26 | NuGet http-cache | `~/.local/share/NuGet/v3-cache` | `NUGET_HTTP_CACHE_PATH` | `dotnet nuget locals http-cache --clear` | Yes. D. Entries older than 30 minutes are normally expired. | safe | C | [D17] |
| 27 | NuGet temp | `/tmp/NuGetScratch<username>` (the page text for Linux). The example output in the same page shows `/tmp/NuGetScratchuser1`. | `NUGET_SCRATCH` | `dotnet nuget locals temp --clear` | Yes. NuGet uses it for locks between processes. Do not clean while a restore runs. | safe, only with no NuGet process | C | [D17] |
| 28 | NuGet plugins-cache | `~/.local/share/NuGet/plugins-cache` | `NUGET_PLUGINS_CACHE_PATH` | `dotnet nuget locals plugins-cache --clear` | Yes. | safe | C | [D17] |
| 29 | Gradle user home | `~/.gradle`. `GRADLE_USER_HOME` changes it. | `echo $GRADLE_USER_HOME` | - | - | - | C | [D18] |
| 30 | Gradle `caches` | `~/.gradle/caches`. Gradle cleans it by itself about every 24 hours: version caches after 30 days (7 days for snapshots), shared files after 7 or 30 days. | init script in `init.d` can change this | None for the folder | Yes. D, plus a slow first build. | safe | C | [D18] |
| 31 | Gradle `wrapper/dists` | `~/.gradle/wrapper/dists` | - | Gradle deletes a distribution that has no matching version cache | Yes. D (large). | review | C | [D18] |
| 32 | Gradle `daemon` | `~/.gradle/daemon` (the daemon registry and logs). Logs older than 14 days are deleted by Gradle. | `gradle --stop` (NC) | - | Logs. The registry holds the state of running daemons. | review | C | [D18] |
| 33 | Gradle `jdks` | `~/.gradle/jdks` (JDKs for toolchains) | - | - | D. | review | C (listed). Safety NC. | [D18] |
| 34 | Gradle project folders | `<project>/.gradle` (version caches, configuration cache), `<project>/build` | - | - | Yes. B. | safe (project detector) | C | [D18] |
| 35 | Maven local repository | `${user.home}/.m2/repository` = `~/.m2/repository`. `localRepository` in `settings.xml` changes it. | `settings.xml` | No built-in clean command (NC). | Remote artifacts: D. **Artifacts from `mvn install` are not regenerable.** | review | C (path) | [D19] |
| 36 | Maven settings | `~/.m2/settings.xml`. `settings-security.xml`: the page does not state it. | - | - | Settings and passwords. | protected | `settings.xml` C. Rest NC. | [D19] |
| 37 | Playwright browsers | `~/.cache/ms-playwright`. `PLAYWRIGHT_BROWSERS_PATH` changes it. | `PLAYWRIGHT_BROWSERS_PATH` | `npx playwright uninstall`, `--all`. Playwright removes versions that no client needs; `PLAYWRIGHT_SKIP_BROWSER_GC=1` stops this. | Yes. D (large). | safe | C | [D20] |
| 38 | Puppeteer browsers | `~/.cache/puppeteer`. `cacheDirectory` in `.puppeteerrc` changes it. The page does not name `PUPPETEER_CACHE_DIR` (NC). | config file | - | Yes. D. | safe | C | [D21] |
| 39 | ccache | `~/.ccache` **if it exists**, else `$XDG_CACHE_HOME/ccache`, else `~/.cache/ccache`. `CCACHE_DIR` changes it. The default `max_size` is 5 GiB (manual for version 4.14.4). | `ccache -s`; `CCACHE_DIR` | `ccache -C` (clear all), `ccache -c` (clean to the limits) | Yes. B. | safe | C | [D22] |
| 40 | sccache | `~/.cache/sccache`. `SCCACHE_DIR` changes it. Default size 10 GB (`SCCACHE_CACHE_SIZE`). | `SCCACHE_DIR` | none found | Yes. B. | safe | C | [D23] |
| 41 | Electron download cache | `$XDG_CACHE_HOME`, or `~/.cache/electron/` (the page text for `@electron/get`). `ELECTRON_CACHE` is not on the page (NC). | - | - | Yes. D. | safe | C | [D24] |
| 42 | node-gyp | The README says the `--devdir` default is "OS cache directory". It does not give the Linux path. Memory: `~/.cache/node-gyp`. | `--devdir`; `node_gyp_devdir` | - | Yes. D (headers). | safe | NC | [D25] |
| 43 | JetBrains caches (system) | `~/.cache/JetBrains/<Product><Version>` | `idea.system.path` | "Invalidate Caches" in the IDE. The IDE deletes caches and logs of old versions after 180 days without update (C). | Caches: yes (B). **Local history is in the system folder** (Windows note, NC here). | review | C (path) | [D27] |
| 44 | JetBrains logs | `~/.cache/JetBrains/<Product><Version>/log` | `idea.log.path` | - | Logs. | review | C | [D27] |
| 45 | JetBrains config and plugins | Config `~/.config/JetBrains/<Product><Version>`. Plugins `~/.local/share/JetBrains/<Product><Version>`. | `idea.config.path`, `idea.plugins.path` | "Delete Leftover IDE Directories" (C) | Not regenerable. | protected for an installed version. Review for an old version. | C | [D27] |
| 46 | VS Code user data | `~/.config/Code/User/settings.json`. Profiles: `~/.config/Code/User/profiles/<id>/settings.json`. | - | - | Settings. | protected | C | [D28] |
| 47 | VS Code caches | `~/.config/Code/{Cache,CachedData,Code Cache,GPUCache,...}` (memory: the Electron folders of section 3.3) | - | - | Yes. | safe | NC | - |
| 48 | VS Code `~/.vscode/extensions` | The settings page does not mention it. | - | - | Extensions the user installed. | protected | NC | [D28] |
| 49 | Android SDK and AVD | `~/Android/Sdk` (Android Studio default, memory), `~/.android/avd` | `ANDROID_HOME`, `ANDROID_AVD_HOME` (memory) | SDK Manager, AVD Manager | AVD: not regenerable without the setup. SDK: D (large). | review | NC | - |
| 50 | Docker (rootless) | The page that the agent read does not state the data root. Memory: `~/.local/share/docker`, config `~/.config/docker`. The socket path is `/run/user/<uid>/docker.sock` in the example text (C for the example only). | `docker info` (NC) | `docker system prune` (NC) | Images, volumes and containers. Volumes can hold data that is not regenerable. | **protected** | Path NC. | [D29] |
| 51 | Podman (rootless) | Image storage (graphroot) `$HOME/.local/share/containers/storage`, or under `XDG_DATA_HOME` when set. Runroot `/run/user/$UID/run`. Config `$HOME/.config/containers` (or `XDG_CONFIG_HOME`). `storage.conf` is there. | `CONTAINERS_STORAGE_CONF` | `podman system prune` (not on the page: NC) | Images are regenerable. **Volumes and local images are not.** | **protected** | Paths C. Prune NC. | [D30] |

Notes:

- Items 17, 18, 19, 20: the Cargo page says that the whole `$CARGO_HOME` holds "downloaded sources twice" (`registry/cache`
  and `registry/src`). This is why `src` is safe and `cache` is review.
- Item 23 matches fact 4 of section 7 in `docs/research.md`: a move to the trash of a read-only tree can fail. On Linux the
  rename of a read-only **folder** to another parent also fails (section 6, fact 12).
- Items 7 and 9 and 2 use hard links. A file in the store can have another link in a project. The measure must count
  `st_nlink` (section 6) and the pack must keep `links: true`.
- The npm folder `~/.npm` can also hold `_logs` and other files. The page names only `_cacache` as the data folder. A
  rule on `~/.npm/_cacache` is exact. A rule on `~/.npm` is not.

### 2.2 Other items that the agent could not confirm

Yarn classic default, pnpm default, conda defaults, node-gyp path, Android paths, Docker rootless data root, VS Code cache
folder names: all NC (rows above). Cursor, Windsurf, and other VS Code forks: NC (section 4).

### 2.3 Folders that only root can change (advice only)

Ravager never changes these. It can show the official command as text. The commands are NC unless a row says C.

| # | Path | Official clean command | Status | Source |
|---|---|---|---|---|
| 1 | `/var/cache/apt/archives` | `apt-get clean` or `apt clean` (memory) | NC | - |
| 2 | `/var/cache/pacman/pkg` (the pacman default cache folder) | `pacman -Sc` removes packages that are no longer installed. Twice (`-Scc`) removes all cache files. | C | [D31] |
| 3 | `/var/cache/dnf` | `dnf clean all` (memory) | NC | - |
| 4 | `/var/log/journal` | `journalctl --vacuum-size=...` or `--vacuum-time=...` (memory) | NC | - |
| 5 | `/var/lib/docker` (rootful) | `docker system prune` (memory) | NC | - |
| 6 | `/var/lib/flatpak` (system installation) | `flatpak uninstall --unused` (memory; the page that the agent read did not include this command) | NC | [F1] |
| 7 | `/var/lib/snapd/snaps` (old revisions) | `snap remove <name> --revision=<n>` (memory) | NC | - |
| 8 | `/usr/share/ollama/.ollama/models` (the Ollama service user) | `ollama rm <model>` as the service user (memory). The FAQ gives the path (C). | Path C. Command NC. | [A2] |

### Sources for section 2

- [D1] https://docs.npmjs.com/cli/v10/using-npm/config
- [D2] https://docs.npmjs.com/cli/v10/commands/npm-cache
- [D3] https://pnpm.io/cli/store and https://pnpm.io/settings (the settings page did not state `storeDir` or `cacheDir`)
- [D4] https://classic.yarnpkg.com/lang/en/docs/cli/cache/ (the page did not state the default)
- [D5] https://yarnpkg.com/configuration/yarnrc
- [D6] https://bun.sh/docs/install/cache
- [D7] https://pip.pypa.io/en/stable/topics/caching/
- [D8] https://docs.astral.sh/uv/reference/storage/
- [D9] https://docs.astral.sh/uv/concepts/cache/
- [D10] https://python-poetry.org/docs/configuration/
- [D11] https://python-poetry.org/docs/cli/
- [D12] https://docs.conda.io/projects/conda/en/stable/user-guide/configuration/use-condarc.html (no defaults for `pkgs_dirs`)
- [D13] https://docs.conda.io/projects/conda/en/stable/commands/clean.html
- [D14] https://doc.rust-lang.org/cargo/guide/cargo-home.html
- [D15] https://pkg.go.dev/cmd/go (the build cache text and the GOPATH text; the fetcher read the page in two parts)
- [D16] https://pkg.go.dev/cmd/go (flag `-modcacherw`)
- [D17] https://learn.microsoft.com/en-us/nuget/consume-packages/managing-the-global-packages-and-cache-folders
- [D18] https://docs.gradle.org/current/userguide/directory_layout.html
- [D19] https://maven.apache.org/settings.html
- [D20] https://playwright.dev/docs/browsers
- [D21] https://pptr.dev/guides/configuration
- [D22] https://ccache.dev/manual/latest.html
- [D23] https://raw.githubusercontent.com/mozilla/sccache/main/docs/Local.md
- [D24] https://github.com/electron/get
- [D25] https://raw.githubusercontent.com/nodejs/node-gyp/main/README.md
- [D26] https://pkg.go.dev/os#UserCacheDir
- [D27] https://www.jetbrains.com/help/idea/directories-used-by-the-ide-to-store-settings-caches-plugins-and-logs.html
- [D28] https://code.visualstudio.com/docs/editor/settings
- [D29] https://docs.docker.com/engine/security/rootless/ (no data root on the page)
- [D30] https://docs.podman.io/en/latest/markdown/podman.1.html
- [D31] https://man.archlinux.org/man/pacman.8 (secondary host; the man page of pacman)

---

## 3. Browser, graphics and app caches on Linux

### 3.1 Chromium family

The document `user_data_dir.md` (C) gives the rules below.

| # | Fact | Value | Status | Source |
|---|---|---|---|---|
| 1 | Profile base (user data) | Chrome `~/.config/google-chrome`; Beta `~/.config/google-chrome-beta`; Dev `~/.config/google-chrome-unstable`; Canary `~/.config/google-chrome-canary`; Chrome for Testing `~/.config/google-chrome-for-testing`; Chromium `~/.config/chromium` | C | [G1] |
| 2 | Overrides | `--user-data-dir` (first priority), `$CHROME_USER_DATA_DIR` (Linux only), `$CHROME_CONFIG_HOME` (Chrome and Chromium), `$XDG_CONFIG_HOME` | C | [G1] |
| 3 | A profile | A subfolder of the user data folder, for example `Default` (the example in the document) | C | [G1] |
| 4 | Cache folder | The cache base is `$XDG_CACHE_HOME`, else `~/.cache`. If the system config folder is a parent of the profile folder, the cache folder is the cache base plus the relative path of the profile. Example: profile `~/.config/google-chrome/Default` gives cache `~/.cache/google-chrome/Default`. Else the cache folder is the profile folder. The step ignores `$CHROME_CONFIG_HOME`. | C | [G1] |
| 5 | Edge, Brave, Vivaldi, Opera folders | `~/.config/microsoft-edge`, `~/.config/BraveSoftware/Brave-Browser`, `~/.config/vivaldi`. The Chromium document does not list them. | NC | - |
| 6 | Content of the cache folder | The document says where the cache folder is. It does not say what is inside it, or that all of it is regenerable. The names `Cache_Data`, `Code Cache`, `GPUCache` and so on come from memory. | NC | - |
| 7 | Process names | `chrome`, `chromium`, `brave`, `msedge`, `vivaldi-bin` (memory) | NC | - |
| 8 | Folders in the profile that are not caches | `Local Storage`, `IndexedDB`, `Network/Cookies`, `Login Data`, `Preferences`, `blob_storage`, `Service Worker/CacheStorage`: same list as `docs/research.md`, section 5.1. The names are from memory. | NC | - |

Rules for Ravager:

- The Chromium cache folder for a profile is a **different place** from the profile folder. A rule for `~/.cache/google-chrome/*`
  must use `proof` names. The profile folder under `~/.config` holds the user data and is protected.
- The case "the system config folder is not an ancestor of the profile" (a user data folder set by a flag, for example
  on another disk) makes the cache folder equal to the profile folder. A rule must not take a folder under `~/.config`
  as a cache folder because of its name.
- The snap and Flatpak browsers use other places (section 3.2 and 3.8).

### 3.2 Firefox

| # | Fact | Status | Source |
|---|---|---|---|
| 1 | Profile in `~/.mozilla/firefox/<profile>` and cache in `~/.cache/mozilla/firefox/<profile>` (`cache2`) | NC (memory) | - |
| 2 | Snap install: profile in `~/snap/firefox/common/.mozilla/firefox` (memory) | NC | - |
| 3 | Flatpak install: profile in `~/.var/app/org.mozilla.firefox/.mozilla/firefox` (memory; consistent with the Flatpak `~/.var/app/<id>` rule in section 3.8) | NC | [G9] |
| 4 | Files that are not cache: `places.sqlite`, `logins.json`, `key4.db`, `cookies.sqlite`, `formhistory.sqlite`, `storage/`, `sessionstore*` (memory) | NC | - |

The Mozilla support page did not load, and the Mozilla wiki link was not followed. No Firefox path is C. No Firefox rule can
go in the pack until a person checks the paths in the source code of Firefox or on a real PC.

### 3.3 Electron apps

| # | Fact | Value | Status | Source |
|---|---|---|---|---|
| 1 | `appData` on Linux | `$XDG_CONFIG_HOME` or `~/.config` | C | [G2] |
| 2 | `userData` | The `appData` folder plus the name of the app: `~/.config/<app name>`. The page does not state the Linux path in these words. | C | [G2] |
| 3 | `sessionData` | Points to `userData` by default | C | [G2] |
| 4 | `logs` | With `app.setAppLogsPath()` and no argument, logs go in `userData` on Linux and Windows. The default log folder on Linux is not stated. | C for the first part | [G2] |
| 5 | `cache` is not a `getPath` name | The page does not list `cache` as a path name. The Chromium `Cache` folder is in `userData`. | C | [G2] |
| 6 | The names `Cache`, `Code Cache`, `GPUCache`, `DawnGraphiteCache`, `GrShaderCache` inside `userData` | From memory (same as Windows). Meaning NC. | NC | - |
| 7 | The `~/.cache/<app>` folder that some apps use | Not an Electron rule. An app can use both. | NC | - |

The rule of Ravager for Electron (`running_app`, `proof`) stays the same. On Linux the folder above the matched folder is
`~/.config/<app name>`. The name of the process is not always the name of the folder (NC): for example an Electron app
runs as `code` and its folder is `Code`. The `running_app` rule compares without case, so `code` matches `Code`.

### 3.4 GPU shader caches

| # | Item | Path | Show or change | Regenerable | Group | Status | Source |
|---|---|---|---|---|---|---|---|
| 1 | Mesa shader cache (multi-file) | `$MESA_SHADER_CACHE_DIR/mesa_shader_cache` if the variable is set. Else `$XDG_CACHE_HOME/mesa_shader_cache`, else `~/.cache/mesa_shader_cache`. | `MESA_SHADER_CACHE_DIR`; `MESA_SHADER_CACHE_DISABLE`; `MESA_SHADER_CACHE_MAX_SIZE` (default 1 GB) | Yes. Short stutter, or a long first start. | safe | C | [G3] |
| 2 | Mesa-DB cache | `$XDG_CACHE_HOME/mesa_shader_cache_db`, else `~/.cache/mesa_shader_cache_db`. Used with `MESA_DISK_CACHE_DATABASE=1`. | as above | Yes. | safe | C | [G3] |
| 3 | Mesa Fossilize single file | `$XDG_CACHE_HOME/mesa_shader_cache_sf`, else `~/.cache/mesa_shader_cache_sf`. Used with `MESA_DISK_CACHE_SINGLE_FILE=1`. It does not support a size limit. | as above | Yes. | safe | C | [G3] |
| 4 | `MESA_GLSL_CACHE_DIR` (old name) | The Mesa page does not mention it. | - | - | - | NC | [G3] |
| 5 | NVIDIA GLCache | `__GL_SHADER_DISK_CACHE_PATH` if set. Else `$XDG_CACHE_HOME/nvidia/GLCache/`. Else `$HOME/.cache/nvidia/GLCache/`. Older drivers used `$HOME/.nv/GLCache/` (or the XDG form), and the driver reuses those places when they exist. If none of the variables is set, the cache is off. | `__GL_SHADER_DISK_CACHE`, `__GL_SHADER_DISK_CACHE_PATH`, `__GL_SHADER_DISK_CACHE_SIZE` | Yes. | safe | C | [G4] |
| 6 | NVIDIA cache is off for root | "By default, it is disabled for direct rendering as root and enabled for non-root users." | - | - | - | C | [G4] |
| 7 | Steam shader cache | `<Steam library>/steamapps/shadercache/<appid>` (memory) | - | Yes (memory) | safe (NC) | NC | - |
| 8 | Process names | `steam`, the game process (memory). Mesa and NVIDIA caches are used by any 3D app. | - | - | - | NC | - |

The document for NVIDIA says: if the default cache is used and `__GL_SHADER_DISK_CACHE_SIZE` is set in only one app, a later
app without that variable reverts the cache to the default size and the cache can be wiped (C). This is a hint that the
driver deletes in this folder by itself.

### 3.5 Thumbnails, fonts and Steam

| # | Item | Path | Fact | Group | Status | Source |
|---|---|---|---|---|---|---|
| 1 | Thumbnails | `$XDG_CACHE_HOME/thumbnails`, else `$HOME/.cache/thumbnails`. Subfolders `normal` (128x128), `large` (256x256), `x-large` (512x512), `xx-large` (1024x1024), and `fail`. | The standard says a thumbnail "should be deleted if the original file doesn't exist anymore". A managing tool can delete one thumbnail, thumbnails with no original, or thumbnails older than a set number of days (the example is 30). For `http:` and similar schemes, delete when not accessed for a set period (default 30 days). `fail/` holds notes about files that failed. | safe | C | [G5] |
| 2 | Older place `~/.thumbnails` | The page states it only in the history text (version 0.8.0 "respect the XDG Base Directory Specification"). It does not name `~/.thumbnails`. | safe | NC | [G5] |
| 3 | Version of the Thumbnail Managing Standard | The page header says 0.8.0 (May 2012). The history lists 0.9.0 (December 2020, adds `x-large` and `xx-large`). The agent read the sections "directory" and "delete". | - | C | [G5] |
| 4 | File names (MD5 of the URI) | The fetcher did not return this part. | - | NC | [G5] |
| 5 | fontconfig cache | `~/.cache/fontconfig` (memory) | safe (NC) | NC | - |
| 6 | Steam folders that are not caches | `~/.steam`, `~/.local/share/Steam`: `steamapps/common` (installed games), `steamapps/compatdata` (Proton prefixes and game saves), `userdata` (saves, settings). Memory. | protected | NC | - |
| 7 | Steam cache folders | `~/.local/share/Steam/appcache`, `.../steamapps/shadercache`, `.../steamapps/downloading` (partial downloads: not a cache) (memory) | review | NC | - |

### 3.6 Well-known large apps

No primary source was read for any row. All paths and names are from memory and are NC. Check each one on a real Linux PC
before a rule uses it.

| # | App | Expected folder | Expected group | Notes | Status |
|---|---|---|---|---|---|
| 1 | Slack (Electron) | `~/.config/Slack/{Cache,Code Cache,GPUCache}` | safe | `Local Storage`, `IndexedDB`, `Service Worker/CacheStorage`: same as Windows (protected or review). | NC |
| 2 | Discord (Electron) | `~/.config/discord/{Cache,Code Cache,GPUCache}` | safe | Do not touch `Local Storage`. | NC |
| 3 | Spotify | `~/.cache/spotify/Storage`, `~/.cache/spotify/Data` | `Data` safe. `Storage` review (offline songs). | Snap and Flatpak installs differ. | NC |
| 4 | Zoom | `~/.zoom`, `~/.config/zoomus.conf` | review | - | NC |
| 5 | Microsoft Teams | `~/.config/Microsoft/Microsoft Teams` (old client) | as Slack | The old client is end of life. | NC |

### 3.7 Trash and desktop apps

See section 5 for the Trash.

### 3.8 Flatpak

| # | Fact | Value | Status | Source |
|---|---|---|---|---|
| 1 | Per-app folder | A sandboxed app can write only to `~/.var/app/$FLATPAK_ID` and `$XDG_RUNTIME_DIR/app/$FLATPAK_ID`. | C | [G9] |
| 2 | Mapping of the XDG variables | In the sandbox `$XDG_CACHE_HOME`, `$XDG_CONFIG_HOME` and `$XDG_DATA_HOME` are `~/.var/app/$FLATPAK_ID/cache`, `.../config`, `.../data`. `/var/{cache,config,data,tmp}` map to `~/.var/app/$FLATPAK_ID/{cache,config,data,cache/tmp}`. | C | [G9] |
| 3 | `--persist` | `--persist=.foo` links `~/.foo` in the sandbox to `~/.var/app/$FLATPAK_ID/.foo` on the host. So other dot-folders can live in `~/.var/app/<id>`. | C | [G9] |
| 4 | Installations | User installation `$HOME/.local/share/flatpak/` (`FLATPAK_USER_DIR` default `$XDG_DATA_HOME/flatpak`). System installation `/var/lib/flatpak` (`FLATPAK_SYSTEM_DIR`). Flags `--user` and `--system`. | C | [F1] |
| 5 | What stays after uninstall | The sandbox page does not say. The command-reference page, as the fetcher gave it, does not include the `flatpak uninstall` text. Memory: `~/.var/app/<id>` stays after uninstall unless `--delete-data` is used. | NC | [G9][F1] |
| 6 | `flatpak uninstall --unused` | Not on the pages read. | NC | [F1] |
| 7 | List of installed app ids | `flatpak list` (the page lists the command) and the folder of the installation (section 7) | C for the command name | [F1] |
| 8 | Process names | `flatpak ps` (memory). A sandboxed app has a process on the host with a name like the app. | NC | - |

Rules for Ravager:

- `~/.var/app/<id>/cache` is a cache by the XDG meaning (fact 2). `data` and `config` are user data (protected). `<id>` is
  the app id (a reverse-DNS name). An orphan is a folder whose id is not in the list of installed apps (section 7).
- An orphan `~/.var/app/<id>` can hold the only copy of the data of an app that the user removed on purpose. Use `review`.

### 3.9 Snap

The Snap data page returned HTTP 404. All Snap facts are NC. From memory: user data is in `~/snap/<name>/<revision>` and
`~/snap/<name>/common`, and `~/snap/<name>/current` is a link. Snap keeps the old revisions of a snap on disk (root
folder `/var/lib/snapd/snaps`). Ravager must not touch `~/snap` until a primary source is read.

### Sources for section 3

- [G1] https://chromium.googlesource.com/chromium/src/+/main/docs/user_data_dir.md
- [G2] https://www.electronjs.org/docs/latest/api/app (the fetcher read the first 100000 characters)
- [G3] https://docs.mesa3d.org/envvars.html (the fetcher read the first 100000 of 102211 characters)
- [G4] https://download.nvidia.com/XFree86/Linux-x86_64/570.133.07/README/openglenvvariables.html (driver 570.133.07)
- [G5] https://specifications.freedesktop.org/thumbnail/latest/ (header), `.../directory.html` and `.../delete.html`
- [G9] https://docs.flatpak.org/en/latest/sandbox-permissions.html
- [F1] https://docs.flatpak.org/en/latest/flatpak-command-reference.html (the fetcher read 100000 of 256116 characters, and a
  second part starting at 200000 that did not include `flatpak-uninstall`)

---

## 4. AI tool data on Linux

Rules: session logs are `review`, never `safe`. Settings, memory and credentials are `protected`. A downloaded model is
`review`.

| # | Tool | Path on Linux | What it is | Group | Status | Source |
|---|---|---|---|---|---|---|
| 1 | Hugging Face hub cache | `~/.cache/huggingface/hub` by default. `HF_HOME` or `HF_HUB_CACHE` changes it. Layout: `models--<org>--<name>/{blobs,refs,snapshots,trees,.no_exist}`, also `datasets--` and `spaces--` (and `kernels`). | Downloaded models. `snapshots` holds symlinks to `blobs`. | review | C | [A1] |
| 2 | HF: shared Xet blobs | `<CACHE_DIR>/blobs/<prefix>/<xet_hash>`, with a `<xet_hash>.refs` manifest. A repo `blobs/<etag>` entry is a relative symlink to it. | A part of a model can live outside the repo folder. | review (whole repo only) | C | [A1] |
| 3 | HF: partial downloads | `*.incomplete` files in `blobs` | `hf cache prune` removes them. | safe | C | [A1] |
| 4 | HF: Xet cache | `~/.cache/huggingface/xet` (`HF_XET_CACHE`) | Upload shards and staging data. The page says: remove the `xet` folder to get the space back. | safe | C | [A1] |
| 5 | HF: assets | `~/.cache/huggingface/assets` | Files that other libraries store (downloads, processed data). | review | C (concept) | [A1] |
| 6 | HF: cache tag | `CACHEDIR.TAG` in the cache folder | Tells backup tools that the data can be downloaded again. | - | C | [A1][B7] |
| 7 | HF: token | `~/.cache/huggingface/token` (memory) | Access token | protected | NC | - |
| 8 | Ollama, service install | `/usr/share/ollama/.ollama/models` on Linux. `OLLAMA_MODELS` changes it. The `ollama` user needs read and write access. | The system service keeps models in a folder that a normal user cannot change. | out of scope (section 2.3) | C | [A2] |
| 9 | Ollama, as the user | `~/.ollama/models`. The FAQ does not state this for Linux. | Models, when the user runs `ollama serve`. | review | NC | [A2] |
| 10 | Ollama keys and config | `~/.ollama/id_ed25519` (+ `.pub`), `config.json` (memory) | A private key and settings | protected | NC | - |
| 11 | LM Studio | The page says that the user can change the models folder in "My Models". It does not state the default for Linux. Memory: `~/.lmstudio/models`, older `~/.cache/lm-studio`. | Models | review | Setting C. Path NC. | [A3] |
| 12 | PyTorch hub | Memory: `~/.cache/torch/hub` (`TORCH_HOME`, `XDG_CACHE_HOME`), weights in `checkpoints`. The page only gave a redirect. | Downloaded weights | review | NC | [A4] |
| 13 | Whisper models | `$XDG_CACHE_HOME/whisper`, else `~/.cache/whisper`. The code is `os.path.join(os.getenv("XDG_CACHE_HOME", default), "whisper")`, where `default` is `~/.cache`. | Speech model files | review | C | [A5] |
| 14 | Claude Code home | `~/.claude`. `CLAUDE_CONFIG_DIR` changes it. The page for Windows says `%USERPROFILE%\.claude`; for the other systems it says `~/.claude`. | Config, transcripts, memory | see rows 15 to 23 | C | [A6] |
| 15 | Claude Code: session data | `~/.claude/projects/<project>/<session>.jsonl` (and `.orphaned-*`, `.superseded-*`), `.../<session>/{subagents,tool-results,mcp-tasks}`, `file-history/`, `plans/`, `debug/`, `paste-cache/`, `uploads/`, `session-env/`, `tasks/`, `backups/`, `feedback-bundles/`, `feedback/drafts/`, `usage-data/`, `skills/.trash/`, `plugins/.trash/`, `dev-mods/`, `child-logs/`, `seed-admin/`. Claude Code deletes the aged ones after `cleanupPeriodDays` (default 30, minimum 1). | Session logs and other user content | review | C | [A6] |
| 16 | Claude Code: scratch that is safe | `shell-snapshots/` is "removed on clean exit. The sweep clears any left after a crash". The legacy folders `todos/`, `statsig/`, `logs/`, `image-cache/` are "not written by current versions". `cache/changelog.md`, `remote-settings.json`, `policy-limits.json` are cached copies that Claude Code refreshes. | Nothing user-facing is lost | safe (folders only) | C | [A6] |
| 17 | Claude Code: auto memory | `~/.claude/projects/<project>/memory/` (`MEMORY.md` and topic files). The sweep does not delete it. | Memory | protected | C | [A6] |
| 18 | Claude Code: state to keep | `.credentials.json`, `agent-memory/`, `jobs/`, `daemon/`, `plugins/` (not `.trash`), `sessions/` (one file for each running session), `~/.claude.json`, `settings.json`, `keybindings.json`, `CLAUDE.md`, `themes/`, `rules/`, `skills/`, `commands/`, `agents/`, `output-styles/`, `workflows/` | Credentials, settings, memory | protected | C | [A6] |
| 19 | Claude Code: scratchpad and temp | On Linux `/tmp/claude-<uid>/`, or `$TMPDIR/claude-<uid>/` when `$TMPDIR` is set. `CLAUDE_CODE_TMPDIR` changes it. The scratchpad lasts as long as the transcript. Pasted and attached images (version 2.1.275 and later) are in a per-session `images/` folder in this temp folder. The OS can clear it. | Scratchpad and images | review | C | [A6] |
| 20 | Claude Code: desktop transcripts | Claude Code keeps the transcript of a session from Claude Desktop or Cowork at any age unless `desktopSessionCleanupPeriodDays` is set. | - | review | C | [A6] |
| 21 | Codex CLI | `CODEX_HOME`, which "defaults to `~/.codex`". The page lists `auth.json` (with file-based credential storage; else the keyring) and `history.jsonl` (if history persistence is on; "local session transcripts"). | Settings, credentials, transcripts | `auth.json`: protected. `history.jsonl`: review. Others: see `DESIGN.md` AI roots. | C for the three names | [A7] |
| 22 | Gemini CLI | `~/.gemini/settings.json` is the user settings file. Workspace: `<project>/.gemini/settings.json`. `general.sessionRetention.maxAge` defaults to `"30d"`. | Settings, chats | `settings.json`: protected. Chats: review. | C | [A8] |
| 23 | Cursor | `~/.config/Cursor` (VS Code fork, memory), `~/.cursor` (memory). | as VS Code | `~/.cursor`: protected (AI root). Cache folders as Electron. | NC | - |
| 24 | Other tools in `docs/research.md` section 4.3 (Continue, Aider, Copilot, Jan, GPT4All, Open WebUI, ComfyUI) | The Linux paths are not read. | - | review or protected | NC | - |

### Sources for section 4

- [A1] https://huggingface.co/docs/huggingface_hub/guides/manage-cache (the fetcher gave the page for `huggingface_hub` 2.8.0)
- [A2] https://docs.ollama.com/faq
- [A3] https://lmstudio.ai/docs/app/basics/download-model
- [A4] https://docs.pytorch.org/docs/stable/hub.html (only a redirect text: NC)
- [A5] https://raw.githubusercontent.com/openai/whisper/main/whisper/__init__.py
- [A6] https://code.claude.com/docs/en/claude-directory
- [A7] https://learn.chatgpt.com/docs/config-file/config-advanced (the URL `https://developers.openai.com/codex/config-advanced`
  redirects here)
- [A8] https://raw.githubusercontent.com/google-gemini/gemini-cli/main/docs/cli/settings.md

---

## 5. The Trash

Specification read: **Trash specification, version 1.0, published 2014-01-02** (C), at
`https://specifications.freedesktop.org/trash/latest/`. The URL `.../trash-spec/latest/` gave HTTP 404. The fetcher
returned a summary. One example in the spec does not follow the text (fact 12).

| # | Fact | Value | Status | Source |
|---|---|---|---|---|
| 1 | Home trash | `$XDG_DATA_HOME/Trash` (default `~/.local/share/Trash`). It is for files on the same file system. An implementation creates it when needed, with no warning. | C | [T1] |
| 2 | Other file systems, home trash as fallback | An implementation may send a file from another file system to the home trash (a copy is slow). It may refuse to trash on other partitions, network resources or removable devices. | C | [T1] |
| 3 | `$topdir/.Trash` (method 1) | Made by an administrator. Users need write access. The sticky bit must be set if the file system supports it. An implementation MUST check the sticky bit (only an administrator can switch the check off for a top folder). It MUST check that the folder is not a symbolic link. If a check fails, the folder must not be used (neither to trash nor to restore) and the failure should be reported. The per-user folder is `$topdir/.Trash/$uid`. | C | [T1] |
| 4 | `$topdir/.Trash-$uid` (method 2) | Used when `.Trash` does not exist or fails its checks. It is created at once when needed. An implementation that supports top folder trash must support both methods. An administrator can switch method 2 off. | C | [T1] |
| 5 | When both fail | The implementation must trash into the home trash or refuse. If it refuses after a user action, it must warn the user. It must not erase the file without confirmation. | C | [T1] |
| 6 | Folders `files` and `info` | Each trash folder has `files/` and `info/`. In `files/` the names are unique and chosen by the implementation. The name in `files/` must never be used to find the original name. A folder keeps its contents with the same names. Only the top item gets an info file. A file in `files/` with no info file is an emergency case. | C | [T1] |
| 7 | Info file name | The name of the item plus `.trashinfo` | C | [T1] |
| 8 | Info file content | First line `[Trash Info]`. Keys `Path` and `DeletionDate`. Other lines must be ignored. If a key repeats, the first one is used. | C | [T1] |
| 9 | `Path` | The value is the original path with the bytes of the name escaped as in URLs (RFC 2396, section 2). An absolute path begins with `/`. Any other value is a relative path, relative to the folder that holds the trash folder (for the home trash this is `$XDG_DATA_HOME`). A path must not contain `..`. A file outside the base folder must have an absolute path. Absolute paths "should" be used only for the home trash, not for top folder trash. | C | [T1] |
| 10 | `DeletionDate` | Format `YYYY-MM-DDThh:mm:ss` (RFC 3339). The time zone should be the local time of the user or of the file system. | C | [T1] |
| 11 | Order of operations | The info file must be created **before** the file is moved. The creation must be atomic: pick a name, open it with `O_EXCL`, and pick another name if it fails. Each trash operation makes a new entry and never overwrites an old one. | C | [T1] |
| 12 | Example in the spec | The example uses `20040831T22:32:08` (no hyphens). This does not follow the text of fact 10. Write the format of fact 10. Accept both when reading. | C (the conflict) | [T1] |
| 13 | `directorysizes` | An optional cache file in the trash folder. Implementations "SHOULD" create or update it (from version 1.0). It holds sizes of trashed **folders** only. Each line: `[size] [mtime] [percent-encoded-directory-name]`. The size is disk usage in bytes as `du -B1` counts it. The mtime is in integer seconds since the epoch, of the corresponding **trashinfo file**, not the folder. Keep it in at least 64 bits. The name must be percent-encoded. `/` is not allowed, not even as `%2F`. A write uses a temporary file and an atomic `rename()`. Lost updates are acceptable. | C | [T1] |
| 14 | A copy from another device | Permissions may not survive the copy. A failure to set the owner must not make the operation fail. Set permissions after the file is written. | C | [T1] |
| 15 | Remote file systems | FTP or CIFS volumes without numeric user ids should use only the home trash, "if at all". The spec says it does not yet fully address this. | C | [T1] |
| 16 | Size limits | None in the spec. An implementation may refuse a very large file, and must warn the user if it does. | C | [T1] |
| 17 | Automatic removal | Not required. The notes say it "may, and probably eventually should" be done, and that the user should know. | C | [T1] |
| 18 | KDE: size limit and its actions | Memory: the setting is in `~/.config/ktrashrc` (limit as percent of the disk, and the action "warn", "delete oldest", "delete biggest"; also "delete files older than N days"). The KDE page returned HTTP 404. | NC | - |
| 19 | GNOME: "automatically delete Trash content" | Memory: a setting in Privacy settings with a 30-day option. The GNOME help page that the agent read says only that items stay in the Trash "until you empty the trash". | NC | [T2] |
| 20 | `gio trash` | `gio trash` moves a file to the trash. Memory: it has `--force`, `--empty`, `--restore`. The source file did not load (HTTP 406). | NC | - |

Rules for Ravager (these follow the facts above; the implementation of `internal/recycle` for Linux needs a design step):

- **The same-file-system rule.** A file on the home file system goes to `$XDG_DATA_HOME/Trash`. A file on another file system
  goes to `$topdir/.Trash/$uid` (after the two checks of fact 3) or to `$topdir/.Trash-$uid`. To find `$topdir`, use the
  `mountinfo` mount point of the file (section 6). A bind mount and a btrfs subvolume can make the mount point different
  from what the user expects (section 6).
- **Never use a `rename` that crosses a file system.** `rename` gives `EXDEV` (section 6, fact 11). The spec says a copy to the
  home trash is allowed. Ravager can refuse (`review` item with the reason "other file system") instead of a slow copy.
- **Info file first.** Create `info/<name>.trashinfo` with `O_EXCL` (mode 0600 is a design choice, NC), write it, then rename
  the item with `renameat2(RENAME_NOREPLACE)` into `files/<name>`. If the rename fails, remove the info file that Ravager
  made. This follows fact 11 and the "never overwrite" rule.
- **The `Path` value.** Percent-encode every byte that is not unreserved. An absolute path in the home trash is correct. A
  top folder trash should use a path relative to `$topdir` (fact 9).
- **The time.** Write `DeletionDate` in local time without a zone (fact 10). A test must set the time zone.
- **Restore** must read `Path` only from the info file, never from the name in `files/` (fact 6).
- The home trash can be on a tmpfs path or a read-only mount in a rare setup: NC.
- Ravager must never empty the Trash (same rule as the Recycle Bin on Windows).
- Trash folders (`~/.local/share/Trash`, `$topdir/.Trash*`) are never candidates. They are `protected` for Ravager.

### Sources for section 5

- [T1] https://specifications.freedesktop.org/trash/latest/
- [T2] https://help.gnome.org/users/gnome-help/stable/files-delete.html.en (does not state the setting)

---

## 6. File system facts that the scanner needs

| # | Fact | Value | Status | Source |
|---|---|---|---|---|
| 1 | `st_blocks` | The number of blocks allocated to the file, in 512-byte units. It "may be smaller than st_size/512 when the file has holes". The page also says the unit may differ per file system on some systems. The `statx` page says `stx_blocks` is in 512-byte units. | C | [F2][F3] |
| 2 | `st_nlink`, `st_ino`, `st_dev` | `st_nlink` is the count of hard links. An inode number is unique only inside one file system. `st_dev` identifies the device that hosts the file system. | C | [F2] |
| 3 | `statx` | Added in Linux 4.11 (glibc 2.28). If a file system does not support a field, the bit is cleared in `stx_mask`. | C | [F3] |
| 4 | `stx_btime` | "The file's creation timestamp". The `inode(7)` page says it is "not currently supported by most Linux filesystems". The `statx` page does not list the file systems. | C (that support is partial). Which file systems: NC. | [F2][F3] |
| 5 | Mount id | `STATX_MNT_ID` and `stx_mnt_id` since Linux 5.8. The id is the same as the first field of a record in `/proc/self/mountinfo`. `STATX_MNT_ID_UNIQUE` since Linux 6.8. It is not reused while the system runs. | C | [F3] |
| 6 | Mount root | `STATX_ATTR_MOUNT_ROOT` since Linux 5.8: the file is the root of a mount | C | [F3] |
| 7 | `statx` flags | `AT_STATX_SYNC_AS_STAT` (default), `AT_STATX_FORCE_SYNC`, `AT_STATX_DONT_SYNC` (can use cached, approximate data on network file systems) | C | [F3] |
| 8 | Access time rule `relatime` | "Access time is only updated if the previous access time was earlier than or equal to the current modify or change time." Also "always updated if it is more than 1 day old". It is the default "since Linux 2.6.30" unless `noatime` is set. | C | [F4] |
| 9 | `noatime`, `nodiratime`, `strictatime`, `lazytime` | `noatime`: no update for any inode; it implies `nodiratime`. `nodiratime`: no update for folders. `strictatime`: full updates. `lazytime`: update the times only in the memory version of the inode; the disk copy is updated when, among other things, more than 24 hours have passed since the inode was written. | C | [F4] |
| 10 | `O_NOATIME` | An open with `O_NOATIME` does not update atime. It is allowed only if the effective uid owns the file, or the process has `CAP_FOWNER` in a user namespace where the owner uid is mapped. | C | [F2][F5] |
| 11 | Consequence for "last used" | atime is not a safe "last used" time. The default `relatime` updates at most once a day, and `noatime` never. A rule `min_age_days` must use the write time (mtime), not atime. A detector for a stale folder that uses atime needs a check of the mount options. | C (from facts 8 and 9) | [F4] |
| 12 | `/proc/self/mountinfo` fields | (1) mount id, (2) parent id, (3) `major:minor` (the same as `st_dev`), (4) root, (5) mount point, (6) mount options, (7) optional fields (zero or more `tag[:value]`; ignore unknown), (8) a hyphen as separator, (9) file system type `type[.subtype]`, (10) mount source, (11) super options. If the parent mount is outside the root of the process, its id has no record. | C | [F6] |
| 13 | Escapes in mountinfo | Memory: a space in a path is written as `\040`. The page does not state it. | NC | - |
| 14 | `openat2` | Linux 5.6. glibc has **no wrapper**: use `syscall(SYS_openat2, ...)`. `RESOLVE_NO_SYMLINKS` rejects every symbolic link on the path (error `ELOOP`) and implies `RESOLVE_NO_MAGICLINKS`. `RESOLVE_NO_XDEV` rejects a crossing of a mount point, also a bind mount (error `EXDEV`). `RESOLVE_BENEATH` and `RESOLVE_IN_ROOT` keep the path inside `dirfd`. `RESOLVE_CACHED` (5.12) fails with `EAGAIN` if a part is not in the cache. | C | [F7] |
| 15 | `openat2` with `ENOSYS`, seccomp | The page does not mention `ENOSYS` or seccomp. From memory: a seccomp filter (some container runtimes) can return `ENOSYS` or `EPERM` for an unknown call, and a kernel older than 5.6 returns `ENOSYS`. A fallback is needed: walk with `openat(O_NOFOLLOW\|O_DIRECTORY\|O_PATH)` for each part and `fstat` each handle. | NC | - |
| 16 | `O_PATH` | Since Linux 2.6.39. The file is not opened. `read` and `write` fail with `EBADF`. `fstat`, `fstatfs`, `close`, `dup` work. An `O_PATH` descriptor can be the `dirfd` of an `*at` call. Other flags than `O_CLOEXEC`, `O_DIRECTORY` and `O_NOFOLLOW` are ignored. | C | [F5] |
| 17 | `O_NOFOLLOW` | If the last part is a symbolic link, the open fails with `ELOOP`. Links in earlier parts are still followed. `RESOLVE_NO_SYMLINKS` covers all parts. With `O_PATH`+`O_NOFOLLOW` the open returns a handle to the link itself. | C | [F5][F7] |
| 18 | `/proc/self/fd/N` | A path `/proc/self/fd/N` can be given to a call. The `open(2)` page uses it with an `O_PATH` descriptor (`execl`, and `linkat` with `AT_SYMLINK_FOLLOW`). `RESOLVE_NO_MAGICLINKS` blocks `/proc/<pid>/fd/*` and `/proc/<pid>/exe`. | C | [F5][F7] |
| 19 | `renameat2` and `RENAME_NOREPLACE` | `renameat2` since Linux 3.15, glibc 2.28. `RENAME_NOREPLACE` fails with `EEXIST` when the new path exists. File system support: ext4 (3.15), btrfs, tmpfs, cifs (3.17), xfs (4.0), many others including ext2 and vfat (4.9). `EINVAL` when the file system does not support the flag. | C | [F8] |
| 20 | `EXDEV` | `rename` gives `EXDEV` when the two paths are not on the same **mounted** file system. "rename() does not work across different mount points, even if the same filesystem is mounted on both". So a bind mount of one file system does not help. | C | [F8] |
| 21 | `EBUSY` | The error is for a path "in use by the system (for example as a mount point)". The page says the standard does not require it. | C | [F8] |
| 22 | A folder that holds a mount point inside | The page does not say what `rename` does with a folder that has a mount inside. Test on a real system. | NC | - |
| 23 | Permission to move a folder | `EACCES` when `oldpath` is a folder and does not allow write permission "(needed to update the .. entry)". So a folder with mode `0555` cannot be moved to a **different parent**. The page does not say that the rule applies only when the parent changes. | C for the quote. The "only when the parent changes" part: NC. | [F8] |
| 24 | Sticky bit | If the folder that holds `oldpath` has the sticky bit, the caller must own the file or the folder, or have `CAP_FOWNER`. Else `EPERM`. | C | [F8] |
| 25 | Symbolic links in `rename` | If `oldpath` is a link, the link is renamed. If `newpath` is a link, it is overwritten. | C | [F8] |
| 26 | Path limits | A path that is too long gives `ENAMETOOLONG`. The path resolution page gives the limit of 40 symbolic links in a pathname (since Linux 4.2, 40 for the whole path) and the error `ELOOP`. The values `PATH_MAX` (4096) and `NAME_MAX` (255) are not on the pages that the agent read. `pathconf` pages say the `<unistd.h>` values are minimum values. | `ENAMETOOLONG`, `ELOOP`, 40: C. 4096 and 255: NC. | [F9][F10] |
| 27 | Btrfs subvolumes and `st_dev` | The kernel page names subvolumes ("separate internal filesystem roots") but does not say that each has its own `st_dev`. Memory: each subvolume has its own device number, so `st_dev` changes at a subvolume edge and `RESOLVE_NO_XDEV` may or may not stop there. | NC | [F11] |
| 28 | Reflinks and shared extents | A reflink "shares the underlying storage" of two files on the same file system, with copy-on-write. `FICLONE` since Linux 4.5 (as a general ioctl). Support: Btrfs and XFS are named. `EOPNOTSUPP` if not supported. | C | [F12] |
| 29 | `st_blocks` and shared extents | `st_blocks` counts "the blocks allocated to the file". The pages do not say whether a shared block is counted in each file. From memory it is counted in each file, so the sum over a tree can be bigger than the real use. Ravager must say "up to N bytes" and not promise the freed space. | NC | [F2][F12] |
| 30 | Hard links | A file with `st_nlink` > 1 stays alive when one name is removed. Bun uses hard links on Linux. pnpm and uv link files too (section 2). | C (the link facts) | [F2][D6] |

Rules for Ravager:

- The scanner reads `st_dev` and `st_ino` to avoid a double count of a hard link, and reads `st_nlink` for `shared`.
- To stay on one file system, compare `st_dev` and use `RESOLVE_NO_XDEV` where `openat2` works. A bind mount shows the
  same `st_dev` as the source. `stx_mnt_id` (5.8 and later) tells apart two mounts of one file system. This matters for
  the trash choice (section 5) and for the `EXDEV` rule (fact 20).
- The Linux "never follow a link" barrier needs `openat2(RESOLVE_NO_SYMLINKS)` on kernel 5.6 and later, and the fallback of
  fact 15 on older kernels or under seccomp.
- Test fact 23 on a fixture with a read-only folder, before the move logic is final.

### Sources for section 6

- [F2] https://man7.org/linux/man-pages/man7/inode.7.html
- [F3] https://man7.org/linux/man-pages/man2/statx.2.html
- [F4] https://man7.org/linux/man-pages/man8/mount.8.html (the fetcher read 100000 of 146405 characters)
- [F5] https://man7.org/linux/man-pages/man2/open.2.html
- [F6] https://man7.org/linux/man-pages/man5/proc_pid_mountinfo.5.html
- [F7] https://man7.org/linux/man-pages/man2/openat2.2.html
- [F8] https://man7.org/linux/man-pages/man2/rename.2.html
- [F9] https://man7.org/linux/man-pages/man7/path_resolution.7.html
- [F10] https://man7.org/linux/man-pages/man3/pathconf.3.html
- [F11] https://docs.kernel.org/filesystems/btrfs.html (no statement on `st_dev`)
- [F12] https://man7.org/linux/man-pages/man2/ioctl_ficlone.2.html
- [D6] https://bun.sh/docs/install/cache

---

## 7. Installed apps and processes

| # | Fact | Value | Status | Source |
|---|---|---|---|---|
| 1 | dpkg status file | Memory: `/var/lib/dpkg/status` and `/var/lib/dpkg/info/*.list`. The `dpkg-query(1)` page that the agent read gives the default admin folder as `/usr/local/var/lib/dpkg` (a build prefix) and says `--admindir`, `--root` and `DPKG_ADMINDIR` change it. It does not mention `/var/lib/dpkg/info`. | NC | [I1] |
| 2 | dpkg commands | `dpkg-query --listfiles` (`-L`) lists the files of a package (not the files made by maintainer scripts). `dpkg-query --show -f '${binary:Package}\t${Version}\n'` lists packages. | C | [I1] |
| 3 | rpm | `rpm -qa` lists all installed packages. `--queryformat` (`--qf`) sets the format (see `rpm-queryformat(7)`, not read). The database path and formats (`sqlite`, `ndb`, `bdb`) are not on the page. | `-qa`, `--qf`: C. Database: NC. | [I2] |
| 4 | pacman | `pacman -Q`, `-Ql` (files of a package), `-Qo` (owner of a file). The database default is `/var/lib/pacman` (`--dbpath`). The default cache is `/var/cache/pacman/pkg`. The page does not state `/var/lib/pacman/local`. | C (host: Arch, **secondary**, it is the man page of pacman) except the `local` folder: NC | [D31] |
| 5 | Flatpak installations | User: `$XDG_DATA_HOME/flatpak` (default `~/.local/share/flatpak`). System: `/var/lib/flatpak`. The names of the app folders inside (`app/<id>`) are not on the page. | Roots C. Inner layout NC. | [F1] |
| 6 | Flatpak app id and data | App id = the folder name in `~/.var/app/<id>` (section 3.8). | C | [G9] |
| 7 | Snap | `/snap`, `/var/lib/snapd/snaps`, `~/snap/<name>`: memory. The Snap page did not load. | NC | - |
| 8 | AppImage | No installed record. A user keeps the file anywhere (often `~/Applications`, memory). The desktop file of an integrated AppImage is in `~/.local/share/applications` (memory). | NC | - |
| 9 | Desktop file folders | A desktop file has an ID only if it is in an `applications` subfolder of one of the `$XDG_DATA_DIRS` folders. `$XDG_DATA_HOME/applications` is the user folder (`$XDG_DATA_HOME` is the first path that the Desktop Entry spec searches; the page that the agent read states only the `$XDG_DATA_DIRS` rule). | `$XDG_DATA_DIRS` rule C. User folder NC (memory: spec text not read). | [I3] |
| 10 | Desktop file ID | The path under `applications/`, with each `/` changed to `-`. Example: `/usr/share/applications/foo/bar.desktop` has the ID `foo-bar.desktop`. If several files have one ID, the first in the order of `$XDG_DATA_DIRS` is used. | C | [I3] |
| 11 | Desktop Entry spec version | 1.5, 2020-04-27 | C | [I4] |
| 12 | Keys | `Type` (required; `Application`, `Link` or `Directory`), `Name` (required, localized), `Exec` (required unless `DBusActivatable` is true), `TryExec` (a program that shows that the app is installed; a missing file can hide the entry), `Hidden` (the user deleted the entry), `NoDisplay` (not shown in menus but registered), `Icon`, `StartupWMClass`, `Path` (working folder) | C | [I3] |
| 13 | Field codes of `Exec` | The page for `Exec` was not read. Memory: `%f`, `%u`, `%U`. | NC | - |
| 14 | Names of folders in `~/.config`, `~/.local/share`, `~/.cache` | No rule. Names can be the app name (`Code`), the lower-case name (`discord`), a reverse-DNS id (`org.gnome.Nautilus`), or a vendor folder (`JetBrains`, `Microsoft`). The XDG spec does not set a name rule. | C (the spec has no name rule: the page does not state one) | [B1] |
| 15 | `/proc/<pid>/comm` | The name of the command. Strings longer than `TASK_COMM_LEN` (16, including the NUL byte) are cut: at most 15 visible characters. Threads of one process can have different `comm` values (`/proc/<pid>/task/<tid>/comm`). | C | [I5] |
| 16 | `/proc/<pid>/exe` | A symbolic link to the path of the executed command. Reading it needs the `PTRACE_MODE_READ_FSCREDS` check (so a normal user can read it only for own processes, in the usual setup). A deleted file gets the suffix ` (deleted)`. The page does not talk about kernel threads. | C. "Own processes only": NC (inferred; the page names the check but not the result). | [I6] |
| 17 | `/proc/<pid>/cmdline` | NUL-separated strings, one more NUL after the last. A process can change what the file shows. For a zombie the file is empty. The page does not state who can read it. | C. Who can read: NC. | [I7] |

Rules for Ravager:

- The process list for `blocked_by` must use `comm` (15 characters) and, when the `exe` link is readable, the base name of
  the target. A process of another user has no readable `exe` (fact 16, inferred). It still has a `comm` in most setups
  (NC: the `/proc` mount option `hidepid` can hide other users, memory). A blocked rule that depends on the name of
  an app of another user can fail without a warning. Use only own processes as the "running" signal, and say so in the text.
- An Electron app and a script can have the name of the interpreter (`node`, `python3`, `electron`) as `comm`. The real
  name is in `cmdline` (fact 17). This is NC for each app.
- The "installed apps" list for a detector of orphans needs more than one source: the package manager (root-owned
  folders, readable by a normal user: NC), Flatpak ids, and the desktop files. A folder in `~/.config` for an app that is
  not in these lists is only a candidate for `review`.

### Sources for section 7

- [I1] https://man7.org/linux/man-pages/man1/dpkg-query.1.html
- [I2] https://rpm.org/docs/latest/man/rpm.8
- [I3] https://specifications.freedesktop.org/desktop-entry/latest/file-naming.html and
  https://specifications.freedesktop.org/desktop-entry/latest/recognized-keys.html
- [I4] https://specifications.freedesktop.org/desktop-entry/latest/ (the version)
- [I5] https://man7.org/linux/man-pages/man5/proc_pid_comm.5.html
- [I6] https://man7.org/linux/man-pages/man5/proc_pid_exe.5.html
- [I7] https://man7.org/linux/man-pages/man5/proc_pid_cmdline.5.html
- [D31], [F1], [G9], [B1] are in sections 1 to 3.

---

## 8. Protected data on Linux

The agent read **no primary source** for the paths in this section. All paths come from memory (NC). The groups follow
`DESIGN.md`, section 3. A person must check each path before it goes into `internal/scan/secret.go` or `internal/protect`.

| # | Item | Path on Linux | Group | Why | Status |
|---|---|---|---|---|---|
| 1 | SSH keys and config | `~/.ssh` | protected | Private keys | NC |
| 2 | GnuPG | `~/.gnupg` (`GNUPGHOME` changes it) | protected | Private keys | NC |
| 3 | GNOME keyring | `~/.local/share/keyrings` | protected | Passwords | NC |
| 4 | KWallet | `~/.local/share/kwalletd` | protected | Passwords | NC |
| 5 | pass | `~/.password-store` | protected | Password store | NC |
| 6 | NSS database | `~/.pki` (`~/.pki/nssdb`) | protected | Certificates and keys of the user | NC |
| 7 | Browser profiles | section 3.1 and 3.2. Chromium: the folder under `~/.config`. Firefox: `~/.mozilla` | protected (except named caches) | Logins, cookies, history | Chromium path C. Rest NC. |
| 8 | Thunderbird | `~/.thunderbird` (memory); Flatpak and Snap use other places | protected | Local mail copies | NC |
| 9 | Akonadi | `~/.local/share/akonadi` (memory) | protected | Local mail and calendar data | NC |
| 10 | Cloud keys and tokens | `~/.aws`, `~/.azure`, `~/.kube` (already in `DESIGN.md`), `~/.config/gcloud`, `~/.docker/config.json` (memory) | protected | Credentials | NC |
| 11 | Virtual machine disks | `*.qcow2`, `*.vdi`, `*.vmdk` (already in `DESIGN.md`); also `*.img`, `*.raw`, `*.iso`? Memory: GNOME Boxes `~/.local/share/gnome-boxes/images`; libvirt user images `~/.local/share/libvirt/images`. A disk image can have **no known extension** (a raw image). | protected | A disk holds the files of the user | NC |
| 12 | Wine prefixes | `~/.wine` and `$WINEPREFIX` (memory). Game saves are inside, under `drive_c/users/<name>`. | protected | Game saves and app data | NC |
| 13 | Steam library and Proton | `~/.local/share/Steam/steamapps/{common,compatdata}`, `userdata` (memory) | protected | Installed games and saves | NC |
| 14 | Container storage | Podman `~/.local/share/containers` (**C**: graphroot default; section 2). Docker rootless `~/.local/share/docker` (NC). | protected | Local images and volumes | Podman C. Docker NC. |
| 15 | Flatpak `data` and `config` | `~/.var/app/<id>/{data,config}` | protected | App data. The XDG mapping is C (section 3.8). | C |
| 16 | Trash folders | `~/.local/share/Trash`, `$topdir/.Trash*` | protected | Section 5 | C (paths) |
| 17 | `XDG_RUNTIME_DIR` | `/run/user/<uid>` (usually) | protected | Section 1 | C (the variable). The common value: NC. |
| 18 | `user-dirs.dirs` folders | Section 1.2 | protected | User work | C (format) |
| 19 | Installed tools of language managers | `~/.cargo/bin`, `~/go/bin`, `~/.local/bin`, `~/.local/share/uv/{python,tools}`, `~/.local/share/pypoetry` | protected | The user installed them | C |
| 20 | AI roots | `~/.claude`, `~/.codex`, `~/.gemini`, `~/.cursor`, `~/.continue`, `~/.aider*`, `~/.ollama` (already in `DESIGN.md`) | protected (with named exceptions) | Section 4 | Claude, Codex, Gemini paths C. Others NC. |

Notes:

- Row 11: `DESIGN.md` lists four extensions. A raw image or a disk of GNOME Boxes can have no such extension. Ravager cannot
  read the format of a file it does not own. Protect the **folders** (rows above) and any file over a set size that
  has no known type in a user folder (a design choice).
- A mount point that the user made inside the profile (for example a network share) is a different file system. The scanner
  must not enter it (section 6, `st_dev`).

---

## 9. Hard cases

These folders look like a cache by name or by place, but they are **not regenerable** or they are **dangerous to delete**.

| # | Folder | Why it is not a cache | Source |
|---|---|---|---|
| 1 | `~/go/pkg/mod` | A real cache, but the files and folders are **read-only**. A plain delete or a move can fail. Use `go clean -modcache`. | [D15][D16] |
| 2 | `~/.cache/pypoetry/virtualenvs` | The parent is a cache folder. The folder holds the virtual environments of projects. | [D10] |
| 3 | `~/.cache/pypoetry` (whole) | Contains item 2, so it is never offered as a whole. | [D10] |
| 4 | `~/.m2/repository` | Holds artifacts of `mvn install` that no server has. | [D19] |
| 5 | `~/.cargo/bin` | In the same home as the Cargo caches. Installed programs. | [D14] |
| 6 | `~/.cargo/registry/cache` | Needed for an offline build. A delete needs a network. | [D14] |
| 7 | `<project>/.yarn/cache` | A project can commit this folder. Tracked files. | [D5] |
| 8 | `~/.cache/huggingface/hub/*/blobs/*` and the shared `blobs/<prefix>/<xet_hash>` store | One blob is shared by snapshots (and, for Xet files, by repos). A delete of a part breaks a model. The page says other tools "may" delete a shared file that other repos use. | [A1] |
| 9 | `~/.cache/huggingface/token` (memory) | A credential in a cache folder. | NC |
| 10 | `~/.config/<chromium>` vs `~/.cache/<chromium>` | The folder under `~/.config` holds the user data. A name such as `Cache` or `Storage` inside it can be real data. When the profile is not under `~/.config`, the cache folder and the profile folder are the **same** folder. | [G1] |
| 11 | `~/.var/app/<id>/{data,config}` and orphans | An orphan folder of a removed app can hold the only copy of the data of the user. | [G9] |
| 12 | `~/.var/app/<id>/.foo` | `--persist` can place other dot-folders in the app folder. Not a cache. | [G9] |
| 13 | `~/.claude/projects/*/memory`, `~/.claude/.credentials.json`, `~/.claude/sessions`, `~/.claude/plugins` | Memory, credentials and state, in a folder that also holds logs. | [A6] |
| 14 | `~/.codex/auth.json` | Credentials in the home of a tool that also holds logs. | [A7] |
| 15 | `/usr/share/ollama/.ollama/models` | Not a user folder. Root-owned service data. | [A2] |
| 16 | `~/.local/share/containers`, `~/.local/share/docker` | Images, volumes. A volume is user data. | [D30] |
| 17 | `~/.cache/JetBrains/<Product><Version>` | A "cache" folder that holds local history in the IDE (NC for Linux). | [D27] |
| 18 | `~/.config/JetBrains/*`, `~/.local/share/JetBrains/*` | Config and plugins. Not regenerable. | [D27] |
| 19 | `/tmp/NuGetScratch<user>` | A lock folder. Active locks can sit in it. | [D17] |
| 20 | `/tmp/claude-<uid>` | The scratchpad lasts as long as the transcript of the session. A running session uses it. | [A6] |
| 21 | `~/.cache/thumbnails/fail` | Notes about files that failed. Regenerable, but a delete makes the file manager try every file again (memory, NC). | [G5] |
| 22 | `~/.local/share/Trash` | It is the trash of the user: the last copy of a deleted file. | [T1] |
| 23 | A cache folder with a `CACHEDIR.TAG` file | The document says the tag is a hint. A wrong tag can hide real data. | [B7] |
| 24 | `~/.ccache` | ccache uses `~/.ccache` **only if it exists**. A tool or a user can have a folder of this name for another reason (NC). | [D22] |
| 25 | A bind mount or a mounted network folder inside the profile | A scan may enter another file system. A delete would move data on a share to a trash on another disk. | [F6][F8] |
| 26 | `~/.steam`, `~/.local/share/Steam/steamapps/{common,compatdata,downloading}` | Games, Proton prefixes with saves, partial downloads (memory). | NC |
| 27 | Wine prefixes `~/.wine` | A home of a Windows app, with saves and the registry (memory). | NC |

---

## 10. Open questions

1. The Firefox profile and cache folders, the Snap and Flatpak forms, and the cache folder names (Mozilla page did not
   load).
2. The meaning of the folders inside `~/.cache/<chromium>/<profile>` (Chromium doc gives the place only).
3. The `user-dirs.dirs` rules: `$HOME/` as "not set", default names, quoting, and the use of `XDG_CONFIG_HOME` (the tool
   pages did not load; the Arch-hosted man page was short).
4. The Thumbnail Managing Standard: the file name rule (MD5 of the URI) and the old `~/.thumbnails` folder.
5. KDE `ktrashrc` (size limit and actions), the GNOME setting for automatic deletion, and `gio trash` behavior.
6. `openat2` under seccomp and in old kernels (`ENOSYS`, `EPERM`). The fallback needs a test in a container.
7. `rename` of a folder that has a mount point inside. `rename` of a folder with mode `0555` inside the same parent.
8. `stx_btime`: which file systems fill it.
9. Btrfs subvolumes: `st_dev` and `RESOLVE_NO_XDEV`. `st_blocks` of files that share extents.
10. The escape of spaces in `mountinfo` (`\040`, memory).
11. `PATH_MAX` (4096) and `NAME_MAX` (255) on Linux (memory). The `limits.h` pages were not read.
12. The dpkg status path, the rpm database path and format, the pacman `local` folder, and the layout of Flatpak and Snap
    folders. A normal user may not read some of them.
13. Process names of all apps (rows in sections 2, 3 and 4). `hidepid` on `/proc`.
14. Which distributions change the age of `/tmp` and `/var/tmp`.
15. pnpm store path, Yarn classic cache path, conda `pkgs` and `envs` defaults, node-gyp path, Android Studio paths,
    Docker rootless data root, LM Studio default, PyTorch hub, the home folders of Ollama as a user, Cursor, Continue,
    Aider, GPT4All, Jan, Open WebUI.
16. `flatpak uninstall --unused` and `--delete-data`, and what stays in `~/.var/app` after an uninstall.
17. The well-known apps in section 3.6, and the Steam folders (no Valve page was read).
18. All items of section 8 (no primary source).
19. The Linux trash for a very large folder (for example `node_modules` with 100000 files): a copy across file systems
    is not allowed in Ravager, so such an item is refused. Test the speed of the same-file-system rename.
20. License text: this note read no cleaner rule file. If the owner wants ideas from BleachBit, the owner reads it only as a
    list and then confirms each path in a primary source.

---

## Proposed rules

One line for each location that is **C** for the path and where the group is clear. Group `safe` needs a regenerable
claim and no process check for the NC names (use `running: []` until a primary source names the process; the rule then
relies on the `running_app` or on the user closing the app). The `source` of a rule is the URL.

Some rows need a design step before they go in the pack. They are marked "needs":

- `$XDG_CACHE_HOME`: the pack syntax has `%LOCALAPPDATA%` style variables on Windows. The Linux loader needs `$XDG_CACHE_HOME`
  with the default `~/.cache` (section 1, fact 4) and the refusal of a relative value (fact 8).
- A hard link rule needs `links: true`. A package rule needs `packages: true`.

| # | Rule id | Path on Linux | Group | Source |
|---|---|---|---|---|
| 1 | `npm-cache` | `~/.npm/_cacache` | safe (`packages: true`) | https://docs.npmjs.com/cli/v10/commands/npm-cache |
| 2 | `pip-cache` | `$XDG_CACHE_HOME/pip` (default `~/.cache/pip`) | safe (`packages: true`) | https://pip.pypa.io/en/stable/topics/caching/ |
| 3 | `uv-cache` | `$XDG_CACHE_HOME/uv` (default `~/.cache/uv`) | safe (`links: true`, `packages: true`) | https://docs.astral.sh/uv/reference/storage/ |
| 4 | `bun-cache` | `~/.bun/install/cache` | safe (`links: true`, `packages: true`) | https://bun.sh/docs/install/cache |
| 5 | `go-build-cache` | `$XDG_CACHE_HOME/go-build` (default `~/.cache/go-build`) | safe | https://pkg.go.dev/cmd/go |
| 6 | `go-mod-cache` | `~/go/pkg/mod` (`GOMODCACHE`, `GOPATH`) | safe, action `go clean -modcache` (read-only files; needs) | https://pkg.go.dev/cmd/go |
| 7 | `cargo-registry-src` | `~/.cargo/registry/src` | safe | https://doc.rust-lang.org/cargo/guide/cargo-home.html |
| 8 | `cargo-git-checkouts` | `~/.cargo/git/checkouts` | safe | https://doc.rust-lang.org/cargo/guide/cargo-home.html |
| 9 | `cargo-registry-cache` | `~/.cargo/registry/cache` | review | https://doc.rust-lang.org/cargo/guide/cargo-home.html |
| 10 | `cargo-registry-index` | `~/.cargo/registry/index` | review | https://doc.rust-lang.org/cargo/guide/cargo-home.html |
| 11 | `cargo-git-db` | `~/.cargo/git/db` | review | https://doc.rust-lang.org/cargo/guide/cargo-home.html |
| 12 | `poetry-virtualenvs` | `$XDG_CACHE_HOME/pypoetry/virtualenvs` (default `~/.cache/pypoetry/virtualenvs`) | review (review-only list of `DESIGN.md`) | https://python-poetry.org/docs/configuration/ |
| 13 | `nuget-global-packages` | `~/.nuget/packages` | safe (`packages: true`) | https://learn.microsoft.com/en-us/nuget/consume-packages/managing-the-global-packages-and-cache-folders |
| 14 | `nuget-http-cache` | `~/.local/share/NuGet/v3-cache` | safe | https://learn.microsoft.com/en-us/nuget/consume-packages/managing-the-global-packages-and-cache-folders |
| 15 | `nuget-plugins-cache` | `~/.local/share/NuGet/plugins-cache` | safe | https://learn.microsoft.com/en-us/nuget/consume-packages/managing-the-global-packages-and-cache-folders |
| 16 | `nuget-scratch` | `/tmp/NuGetScratch*` | safe (only with no NuGet process; the process name is NC) | https://learn.microsoft.com/en-us/nuget/consume-packages/managing-the-global-packages-and-cache-folders |
| 17 | `gradle-caches` | `~/.gradle/caches` | safe (`packages: true`) | https://docs.gradle.org/current/userguide/directory_layout.html |
| 18 | `gradle-wrapper-dists` | `~/.gradle/wrapper/dists` | review | https://docs.gradle.org/current/userguide/directory_layout.html |
| 19 | `gradle-daemon` | `~/.gradle/daemon` | review | https://docs.gradle.org/current/userguide/directory_layout.html |
| 20 | `maven-repository` | `~/.m2/repository` | review | https://maven.apache.org/settings.html |
| 21 | `playwright-browsers` | `~/.cache/ms-playwright` | safe | https://playwright.dev/docs/browsers |
| 22 | `puppeteer-browsers` | `~/.cache/puppeteer` | safe | https://pptr.dev/guides/configuration |
| 23 | `ccache` | `~/.ccache` (if it exists), else `$XDG_CACHE_HOME/ccache` (default `~/.cache/ccache`) | safe | https://ccache.dev/manual/latest.html |
| 24 | `sccache` | `~/.cache/sccache` | safe | https://raw.githubusercontent.com/mozilla/sccache/main/docs/Local.md |
| 25 | `electron-download-cache` | `$XDG_CACHE_HOME/electron` (default `~/.cache/electron`) | safe | https://github.com/electron/get |
| 26 | `jetbrains-system` | `~/.cache/JetBrains/*` | review | https://www.jetbrains.com/help/idea/directories-used-by-the-ide-to-store-settings-caches-plugins-and-logs.html |
| 27 | `mesa-shader-cache` | `$XDG_CACHE_HOME/mesa_shader_cache` (default `~/.cache/mesa_shader_cache`) | safe | https://docs.mesa3d.org/envvars.html |
| 28 | `mesa-shader-cache-db` | `$XDG_CACHE_HOME/mesa_shader_cache_db` (default `~/.cache/mesa_shader_cache_db`) | safe | https://docs.mesa3d.org/envvars.html |
| 29 | `mesa-shader-cache-sf` | `$XDG_CACHE_HOME/mesa_shader_cache_sf` (default `~/.cache/mesa_shader_cache_sf`) | safe | https://docs.mesa3d.org/envvars.html |
| 30 | `nvidia-gl-cache` | `$XDG_CACHE_HOME/nvidia/GLCache` (default `~/.cache/nvidia/GLCache`); also `~/.nv/GLCache` when it exists | safe | https://download.nvidia.com/XFree86/Linux-x86_64/570.133.07/README/openglenvvariables.html |
| 31 | `thumbnails` | `$XDG_CACHE_HOME/thumbnails/{normal,large,x-large,xx-large,fail}` (default `~/.cache/thumbnails`) | safe | https://specifications.freedesktop.org/thumbnail/latest/delete.html |
| 32 | `flatpak-app-cache` | `~/.var/app/*/cache` | review (the XDG meaning is "non-essential"; the app is not checked) | https://docs.flatpak.org/en/latest/sandbox-permissions.html |
| 33 | `hf-hub-cache` | `~/.cache/huggingface/hub/{models,datasets,spaces}--*` (whole repo folder only) | review | https://huggingface.co/docs/huggingface_hub/guides/manage-cache |
| 34 | `hf-xet-cache` | `~/.cache/huggingface/xet` | safe | https://huggingface.co/docs/huggingface_hub/guides/manage-cache |
| 35 | `whisper-models` | `$XDG_CACHE_HOME/whisper` (default `~/.cache/whisper`) | review | https://raw.githubusercontent.com/openai/whisper/main/whisper/__init__.py |
| 36 | `claude-shell-snapshots` | `~/.claude/shell-snapshots` (and `CLAUDE_CONFIG_DIR`) | safe (only when no `claude` process runs) | https://code.claude.com/docs/en/claude-directory |
| 37 | `claude-legacy-dirs` | `~/.claude/todos`, `~/.claude/statsig`, `~/.claude/logs`, `~/.claude/image-cache` | safe | https://code.claude.com/docs/en/claude-directory |
| 38 | `claude-session-data` | `~/.claude/projects/*` (not `memory`), `~/.claude/file-history`, `~/.claude/debug`, `~/.claude/plans`, `~/.claude/paste-cache`, `~/.claude/uploads`, `~/.claude/backups` | review | https://code.claude.com/docs/en/claude-directory |
| 39 | `claude-tmp` | `/tmp/claude-<uid>` (or `$TMPDIR/claude-<uid>`) | review | https://code.claude.com/docs/en/claude-directory |

Not proposed (the path is C, but the group is not clear or needs a design step): `~/.cache/google-chrome` and
`~/.cache/chromium` (the content is not described, section 3.1), Yarn Berry (`zpm` against `berry`), pnpm, Docker and
Podman storage (protected, not a rule), the Trash (protected), `/tmp` and `/var/tmp` entries (an age rule; section 1.3), the
well-known apps (NC), Firefox (NC), `~/.local/share/Trash` (protected).
