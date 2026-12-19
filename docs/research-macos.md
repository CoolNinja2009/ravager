# Ravager research: macOS

Date: 2026-12-19. This document lists the facts for the macOS port of Ravager. It has the same method as
`docs/research.md` (the Windows note). It does not change any rule. It only gives the facts and the proposals.

## How to read this document

- **C** = confirmed. The agent read the fact in this session, in a primary source (official documents, man pages,
  the source code or the specification of the tool or the system). The source key points to the URL list at the end
  of each section.
- **NC** = not confirmed. The fact comes from memory, a forum, a blog, or a page that did not load or did not state
  the fact. Do not put an NC path in the rule pack until a person checks it.
- A man page of Apple was read through the secondary copy `https://keith.github.io/xcode-man-pages/`. The key is
  marked "(secondary copy)". The text of the copy is the text of the Apple page for the system version that the copy
  uses. The agent did not check the version. Treat these facts as C, but check them on a real Mac when you write code.
- The agent read some Apple pages through the JSON data of the documentation site, for example
  `https://developer.apple.com/tutorials/data/documentation/...json`. The HTML pages of `developer.apple.com` give
  only the title to a fetcher. The JSON has the real text.
- A post of an Apple engineer on `developer.apple.com/forums` is marked "(Apple staff)". A post of another person on
  the same forum is NC.
- A row can have two statuses, for example "C (path), NC (cost)".
- The agent had no Mac. All facts come from documents. No path was checked on a real Mac. Nothing here has "PC" status.
- Paths use `~` for the home folder. `$TMPDIR` is the per-user temporary folder. `<uid>` is the numeric user id.
- Groups: **safe**, **review**, **protected** (see `DESIGN.md`, section 3). A model never makes an item safe.
- License rule. Ravager does not copy text, lists or structure from BleachBit (GPL-3.0), winapp2.ini (CC BY-SA 4.0),
  CleanMyMac, OnyX, AppCleaner, Pearcleaner or other cleaner tools. The agent did not open any cleaner. Each path
  below comes from a primary source of the tool or of the system. Where the agent found no primary source, the
  fact is NC and no rule is proposed.
- This document is not legal advice.
- Text is in ASD-STE100 style. One exception: tool names, paths and flags keep their real names.

---

## 1. Package manager and developer tool caches on macOS

Column "Cost": D = a download, B = a rebuild, N = no loss of data.

### 1.1 Language package managers

| # | Tool | Path on macOS | How to show or change it | Official clean command | Regenerable and cost | Running processes (all NC) | Group | Status | Source |
|---|---|---|---|---|---|---|---|---|---|
| 1 | npm | `~/.npm` (the docs give one POSIX default for macOS and Linux) | `npm config get cache`; config key `cache` | `npm cache clean --force`. The docs say: "npm's cache is self-healing". They say it is never needed to clear it "other than reclaiming disk space". | Yes. D. | `node`, `npm` | safe | **C** | [D1][D2] |
| 2 | pnpm store | `~/Library/pnpm/store`. Order: `$PNPM_HOME/store`, then `$XDG_DATA_HOME/pnpm/store`, then the macOS path. | `pnpm store path`; setting `storeDir` | `pnpm store prune` ("Removes unreferenced packages", "not harmful") | Yes. D. A store on another disk makes copies, not hard links (C). Hard links and clones: see item 6 of section 6. | `pnpm`, `node` | review for a whole-store delete. A `prune` action is safe. | **C** | [D3][D4] |
| 3 | pnpm config | `~/Library/Preferences/pnpm/` (`auth.ini`, `config.yaml`) | `PNPM_CONFIG_HOME` | - | Not a cache. `auth.ini` can hold tokens (NC). | - | protected | **C** (path), NC (content) | [D5] |
| 4 | Yarn classic cache | The page does not state a path: "a global cache in your user directory". | `yarn cache dir` | `yarn cache clean` | Yes. D. | `yarn`, `node` | review until the path is known | Commands **C**. Path NC. | [D6] |
| 5 | Yarn (new, `zpm`) global folder | `~/.yarn/zpm`, or `$XDG_DATA_HOME/yarn/zpm` when the variable is set. The page gives no separate macOS default. | `yarn config get globalFolder`; `enableGlobalCache` (default true) | none found | Yes. D. | `yarn` | safe | **C** (the page describes the newer `zpm` layout; the older Berry folder `~/.yarn/berry` is NC) | [D7] |
| 6 | Yarn project cache | `<project>/.yarn/cache`. Used only when `enableGlobalCache` is false. | `cacheFolder` | - | A project can commit it. Do not touch tracked files. | - | protected when git tracks it, else review | **C** (default value) | [D7] |
| 7 | Bun | `~/.bun/install/cache` (one default for all systems) | `BUN_INSTALL_CACHE_DIR`; `bunfig.toml` `[install.cache] dir` | `bun pm cache rm` (NC; the page does not name it) | Yes. D. On macOS Bun uses `clonefile`, not hard links (C). | `bun` | safe | Path **C**. Command NC. | [D8] |
| 8 | pip | `~/Library/Caches/pip`. `XDG_CACHE_HOME` is also read. | `pip cache dir` | `pip cache purge` (wheel and HTTP caches) | Yes. D, or B for wheels that pip built. | `pip`, `python` | safe | **C** | [D9] |
| 9 | uv cache | `~/.cache/uv`, or `$XDG_CACHE_HOME/uv`. The page groups macOS with Unix. No `~/Library/Caches` path is used (C by omission; check on a Mac). | `uv cache dir`; `UV_CACHE_DIR` | `uv cache clean`; `uv cache prune` | Yes. D. | `uv` | safe | **C** | [D10][D11] |
| 10 | uv Python and tools | `~/.local/share/uv/python`, `~/.local/share/uv/tools`; the persistent data folder is `$XDG_DATA_HOME/uv`, then `~/.local/share/uv` | `UV_PYTHON_INSTALL_DIR`, `UV_TOOL_DIR` | - | Not a cache. Installed Python builds and tools. | - | protected | **C** | [D11] |
| 11 | Poetry cache | `~/Library/Caches/pypoetry` | `poetry config cache-dir`; `POETRY_CACHE_DIR` (NC for the variable) | `poetry cache clear` (NC; not on the page) | Yes for the download part. D. | `poetry`, `python` | the parent is protected. See item 12. | Path **C** | [D12] |
| 12 | Poetry virtual environments | `~/Library/Caches/pypoetry/virtualenvs` (the setting `virtualenvs.path` defaults to `{cache-dir}/virtualenvs`) | `poetry config virtualenvs.path` | `poetry env remove` (NC) | A virtual environment lives inside the cache folder. A rebuild needs the lock file. | `poetry`, `python` | review (review-only folder in `DESIGN.md`) | **C** | [D12] |
| 13 | conda packages | `<conda root>/pkgs`. The page gives no `~/.conda` default. | `conda config --show pkgs_dirs` | `conda clean --all` ("Remove index cache, unused cache packages, tarballs, tempfiles, and logfiles") | Yes. D. | `conda`, `python` | safe through `conda clean` only. Review for a manual delete. | Command **C**. Default path NC. | [D13][D14] |
| 14 | conda environments | no default on the page | `conda config --show envs_dirs` | `conda env remove` (NC) | Not regenerable without an environment file. | `conda`, `python` | review | NC | [D13] |
| 15 | Cargo home | `~/.cargo`. `CARGO_HOME` changes it. | `echo $CARGO_HOME` | none for the folder | See items 16 to 19. The docs say the inner structure "is not stabilized and may be subject to change". | `cargo`, `rustc` | the parent is protected (it holds `bin`) | **C** | [D15] |
| 16 | Cargo `registry/cache` | `~/.cargo/registry/cache` (`.crate` archives) | - | - | Yes. D. | `cargo` | review | **C** | [D15] |
| 17 | Cargo `registry/src` | `~/.cargo/registry/src` ("unpacked into registry/src") | - | - | Yes. Unpacked again from `registry/cache`. | `cargo`, `rustc` | safe | **C** | [D15] |
| 18 | Cargo `registry/index` | `~/.cargo/registry/index` (a bare git repository) | - | - | Yes. D. | `cargo` | review | **C** | [D15] |
| 19 | Cargo `git/db`, `git/checkouts` | `~/.cargo/git/db`, `~/.cargo/git/checkouts` (a checkout comes from `db`) | - | - | `checkouts`: yes. `db`: yes, from the network. | `cargo` | `checkouts` safe, `db` review | **C** | [D15] |
| 20 | Cargo `bin` | `~/.cargo/bin` ("executables of crates that were installed via cargo install or rustup") | - | - | Installed programs. | - | protected | **C** | [D15] |
| 21 | Go build cache | `~/Library/Caches/go-build`. `os.UserCacheDir` gives `$HOME/Library/Caches` on Darwin. The docs name the folder `go-build` "in the standard user cache directory". | `go env GOCACHE`; `GOCACHE` | `go clean -cache` (also `-testcache`, `-fuzzcache`). The go command also "periodically deletes data that hasn't been used recently". | Yes. B. | `go`, `gopls` | safe | **C** | [D16][D17] |
| 22 | Go module cache | `~/go/pkg/mod` (`GOPATH/pkg/mod`; `GOPATH` is a subfolder "go" in the home folder) | `go env GOMODCACHE` | `go clean -modcache` | Yes. D. The "read-only folders" fact is NC in this session: the page did not state `-modcacherw`. | `go`, `gopls` | review (action: `go clean -modcache`) | **C** (path), NC (read-only) | [D17] |
| 23 | Go installed tools | `~/go/bin` (`GOBIN`; "defaults to $GOPATH/bin or $HOME/go/bin") | `go env GOBIN` | - | Installed programs. | - | protected | **C** | [D17] |
| 24 | NuGet global-packages | `~/.nuget/packages` | `dotnet nuget locals global-packages --list`; `NUGET_PACKAGES` | `dotnet nuget locals global-packages --clear` | Yes. D, at the next restore. The docs say a tool must delete `.nupkg.metadata` first. | `dotnet`, `msbuild` | safe | **C** | [D18] |
| 25 | NuGet http-cache | `~/.local/share/NuGet/v3-cache` | `NUGET_HTTP_CACHE_PATH` | `dotnet nuget locals http-cache --clear` | Yes. D. Entries older than 30 minutes are "typically considered expired". | `dotnet` | safe | **C** | [D18] |
| 26 | NuGet plugins-cache | `~/.local/share/NuGet/plugins-cache` | `NUGET_PLUGINS_CACHE_PATH` | `dotnet nuget locals plugins-cache --clear` | Yes. | `dotnet` | safe | **C** | [D18] |
| 27 | NuGet temp | The table says `$TMPDIR/NuGetScratch` for Mac. The example output of the same page shows `/tmp/NuGetScratch`. The two lines disagree. | `NUGET_SCRATCH` | `dotnet nuget locals temp --clear` | NuGet uses this folder for file locks. Do not clean during a restore. | `dotnet` | review | **C** (the page has both values), NC (which is real) | [D18] |
| 28 | Maven local repository | `~/.m2/repository` (`${user.home}/.m2/repository`) | `settings.xml` `<localRepository>` | none built in | Remote artifacts: yes, D. An artifact from `mvn install` is not regenerable. | `mvn`, `java` | review | **C** | [D19] |
| 29 | Gradle user home | `~/.gradle` | `GRADLE_USER_HOME` | Gradle "automatically cleans its caches" ("by default ... once every 24 hours") | See items 30 to 33. | `gradle`, `java` | the parent is review | **C** | [D20] |
| 30 | Gradle `caches` | `~/.gradle/caches` | - | automatic | Yes. D, plus a slow first build. | `gradle`, `java` | safe | **C** | [D20] |
| 31 | Gradle `wrapper/dists` | `~/.gradle/wrapper/dists` ("Distributions downloaded by the Gradle Wrapper") | - | automatic | Yes. D (large). | `gradle` | review | **C** | [D20] |
| 32 | Gradle `daemon` | `~/.gradle/daemon` ("Registry and logs of the Gradle Daemon") | `gradle --stop` (NC) | automatic | Logs and the daemon registry. | `gradle`, `GradleDaemon` | review | **C** | [D20] |
| 33 | Gradle `jdks` | `~/.gradle/jdks` ("JDKs downloaded by the toolchain support") | - | - | D (large). | `java` | review | **C** | [D20] |

### 1.2 Browser automation, compiler caches, Homebrew and Apple build tools

| # | Tool | Path on macOS | How to show or change it | Official clean command | Regenerable and cost | Running processes (all NC) | Group | Status | Source |
|---|---|---|---|---|---|---|---|---|---|
| 34 | Playwright browsers | `~/Library/Caches/ms-playwright` | `PLAYWRIGHT_BROWSERS_PATH` | `npx playwright uninstall` (`--all` for other installs) | Yes. D (large). | `chrome`, `node` | safe | **C** | [D21] |
| 35 | Puppeteer browsers | `~/.cache/puppeteer` (a single default for all systems, since v19) | `cacheDirectory` in `.puppeteerrc.js` | NC | Yes. D. | `node` | safe | **C** | [D22] |
| 36 | ccache | `~/.ccache` if it exists. Else `$XDG_CACHE_HOME/ccache` if the variable is set. Else `~/Library/Caches/ccache` on macOS. Default limit 5 GiB. | `CCACHE_DIR`; `ccache -s` | `ccache -C` (clear all), `ccache -c` (clean up) | Yes. B. | `ccache`, `clang` | safe | **C** | [D23] |
| 37 | sccache | `~/Library/Caches/Mozilla.sccache`. Default limit 10 GB. | `SCCACHE_DIR`; `SCCACHE_CACHE_SIZE` | none found | Yes. B. | `sccache` | safe | **C** | [D24] |
| 38 | Homebrew download cache | `~/Library/Caches/Homebrew` | `brew --cache`; `HOMEBREW_CACHE` | `brew cleanup` ("Removes all downloads more than 120 days old"; `$HOMEBREW_CLEANUP_MAX_AGE_DAYS`). `-s` scrubs the whole cache. | Yes. D. | `brew`, `ruby` | safe | **C** | [D25] |
| 39 | Homebrew logs | `~/Library/Logs/Homebrew` | `HOMEBREW_LOGS` | - | Logs. | `brew` | review | **C** | [D25] |
| 40 | Homebrew build temp | `/private/tmp` (`HOMEBREW_TEMP`, default on macOS) | `HOMEBREW_TEMP` | - | A path in the system temp folder. Do not scan as a cache. | `brew` | review | **C** | [D25] |
| 41 | Homebrew Cellar | `$(brew --prefix)/Cellar`. Prefix: `/opt/homebrew` on Apple silicon, `/usr/local` on Intel (both from the manual page). | `brew --cellar`; `brew --prefix` | `brew uninstall`, `brew cleanup` | **Not a cache.** Installed programs. | any | **protected** | **C** | [D25][D26] |
| 42 | Homebrew Caskroom | `$(brew --prefix)/Caskroom` (the page names the `--caskroom` option but not the default; the folder name is NC) | `brew --caskroom` | `brew uninstall --cask` | **Not a cache.** Installed apps. | any | **protected** | Option **C**. Path NC. | [D25] |
| 43 | CocoaPods cache | `~/Library/Caches/CocoaPods` (code: `Pathname.new(Dir.home) + 'Library/Caches/CocoaPods'`) | `CP_CACHE_DIR`; `CP_HOME_DIR` changes it to `~/.cocoapods/cache` | `pod cache clean --all` | Yes. D. | `pod`, `ruby` | safe | **C** | [D27][D28] |
| 44 | CocoaPods home | `~/.cocoapods` (spec repos in `~/.cocoapods/repos`, templates in `~/.cocoapods/templates`) | `CP_HOME_DIR` | `pod repo remove` (NC) | Spec repos: a clone again, D (NC). `templates` can hold user templates (NC). | `pod` | review | **C** (paths), NC (cost) | [D27][D28] |
| 45 | Carthage shared cache | `~/Library/Caches/org.carthage.CarthageKit` with the folders `DerivedData`, `dependencies`, `binaries` | - | none (the README does not name the cache: NC) | Yes. D and B. | `carthage` | safe | **C** (source code) | [D29][D30] |
| 46 | Carthage project folders | `<project>/Carthage/Build`, `<project>/Carthage/Checkouts` | - | - | Yes. B and D. The README says that plain checkouts "should not be modified". | `carthage` | review. Project detector (marker `Cartfile`: NC). | **C** | [D30] |
| 47 | Swift Package Manager shared cache | `<caches folder>/org.swift.swiftpm`. The code builds the path from `cachesDirectory` (`FileManager` caches in the user domain). The expansion to `~/Library/Caches` was not read from Apple here. | `swift package purge-cache` (NC: only secondary pages name it) | `swift package purge-cache` (NC) | Yes. D. | `swift`, `Xcode` | review until the expansion is checked | Code **C**. Full path NC. | [D31] |
| 48 | SwiftPM project folders | `<project>/.build`, `<project>/.swiftpm` (from the kondo table in `docs/research.md` section 1.3) | `swift package clean` (NC) | - | Yes. B. | `swift`, `Xcode` | project detector | NC in this note. Kondo source was read in the Windows note. | - |

### 1.3 Xcode, IDEs and Docker

| # | Tool | Path on macOS | How to show or change it | Official clean command | Regenerable and cost | Running processes (all NC) | Group | Status | Source |
|---|---|---|---|---|---|---|---|---|---|
| 49 | Xcode DerivedData | `~/Library/Developer/Xcode/DerivedData` | Xcode settings, Locations, "Derived Data" | Delete it. Apple says it "is often large and can be re-created at any time from your source files". An Apple engineer says: quit Xcode first. | Yes. B (large rebuild). | `Xcode`, `xcodebuild`, `SourceKitService` | safe | **C** | [D32][D33] |
| 50 | Xcode Archives | `~/Library/Developer/Xcode/Archives` | Xcode Organizer | - | Archives hold built apps and (NC) debug symbols. They can be the only copy of a release build. | `Xcode` | review (never safe) | NC. The name is not in the sources read. | - |
| 51 | Xcode iOS DeviceSupport (and the other `* DeviceSupport` folders) | `~/Library/Developer/Xcode/iOS DeviceSupport` (the full path is NC; the thread names the folder only) | - | A forum member says: delete the versions you do not debug on (this is not an Apple staff post). | Yes. D from the device, on the next connection (NC). | `Xcode` | review | NC | [D33] |
| 52 | Xcode documentation cache | `DocumentationCache` and `DocumentationIndex` in `~/Library/Developer/Xcode` (the thread gives no parent path) | - | "You can delete it, but Xcode will have to rebuild it." (Apple staff). Delete both together. | Yes. B. | `Xcode` | review | Names **C** (Apple staff). Path NC. | [D33] |
| 53 | CoreSimulator `Devices`, `Caches` | `~/Library/Developer/CoreSimulator/Devices`, `.../CoreSimulator/Caches` (the paths come from the task text; the sources read name only `CoreSimulator`) | Xcode, Window, Devices and Simulators; `xcrun simctl` | Apple staff: "best to not monkey with that yourself", use Xcode or `simctl`. `simctl delete unavailable`: NC (no source read). | A simulator can hold apps and data that the developer made. | `Simulator`, `Xcode` | **protected for a manual delete** (offer a hint to run `simctl`) | NC (paths), **C** (the advice) | [D33] |
| 54 | JetBrains system (caches) | `~/Library/Caches/JetBrains/<product><version>` | `idea.system.path` (NC) | "Invalidate Caches" (NC). The IDE removes caches and logs of versions "not updated in the last 180 days". | Caches: yes (B). The local history is in the Windows system folder (NC here). | `idea`, `pycharm` and others | review | **C** | [D34] |
| 55 | JetBrains config and plugins | `~/Library/Application Support/JetBrains/<product><version>` and `.../plugins` | - | The IDE keeps them unless you delete them by hand. | Settings and plugins. | - | protected for an installed version | **C** | [D34] |
| 56 | JetBrains logs | `~/Library/Logs/JetBrains/<product><version>` | - | - | Logs. | - | review | **C** | [D34] |
| 57 | VS Code user data | `~/Library/Application Support/Code` (user settings at `.../Code/User/settings.json`; profiles at `.../Code/User/profiles/<id>/settings.json`) | - | A clean uninstall deletes `~/Library/Application Support/Code`, `~/.vscode-shared` and `~/.vscode` | `User` is user data. | `Code`, `Code Helper` | protected for `User`. The cache subfolders follow section 2.4. | **C** | [D35][D36] |
| 58 | VS Code extensions | `~/.vscode` (the page names this folder; the subfolder `extensions` is NC) | - | - | Installed extensions. | - | protected | **C** (folder), NC (inside) | [D36] |
| 59 | Android user home and AVD | `~/.android` (`ANDROID_USER_HOME`), AVD data in `~/.android/avd` (`ANDROID_AVD_HOME`) | `emulator -help-environment` | AVD Manager | AVD disk images are large and hold the state of the virtual device. Not regenerable without the setup of the user. | `emulator`, `qemu-system-*` | review | **C** | [D37] |
| 60 | Android SDK | `~/Library/Android/sdk` (an example value in the page, not a statement of a default) | `ANDROID_HOME` | `sdkmanager` | D (large). | `adb`, `studio` | review | NC (example only) | [D37] |
| 61 | Docker Desktop disk image | `~/Library/Containers/com.docker.docker/Data/vms/0/data/Docker.raw` (from a command in the FAQ). The user can move it in settings. | Settings, VM resources, Disk image location | `docker system prune` (NC). Apple-side: none. | **One large file with all images, containers and volumes.** A delete loses all data inside. The file is sparse: `ls -klsh` shows the real size (C). | `com.docker.backend`, `Docker Desktop` | **protected** | **C** (path from the FAQ example), NC (process names) | [D38][D39] |
| 62 | Electron download cache | `~/Library/Caches/electron/` | `electron_config_cache` (the installation page names this variable. The name `ELECTRON_CACHE` is NC.) | - | Yes. D. | `node`, `npm` | safe | **C** | [D40][D41] |
| 63 | node-gyp | The README says the download folder is the "OS cache directory". It gives no path. | `--devdir` | - | Yes. D (headers). | `node-gyp` | review until the path is known | NC | [D42] |

### Notes for section 1

- On macOS, cross-platform tools split into two groups. Tools that follow the Apple convention use `~/Library/Caches`
  (pip, Go, Playwright, Homebrew, CocoaPods, Carthage, ccache, sccache, Electron, JetBrains, Chromium). Tools that
  follow the Unix convention use `~/.cache` (uv, Puppeteer) or a dot folder in the home folder (npm, Bun, Cargo,
  Gradle, Maven, NuGet). A rule for the Windows path does not work on macOS.
- `XDG_CACHE_HOME` changes the path of uv, ccache and pip. A rule that has a fixed path misses the changed folder.
  The scan must read the variable.
- The Homebrew prefix is `/opt/homebrew` (Apple silicon) or `/usr/local` (Intel). Both are outside the home folder.
  The Homebrew prefix on Intel (`/usr/local`) holds many folders that are not Homebrew. Ravager must never offer
  `/usr/local` or its direct children.
- Bun on macOS uses `clonefile`. Section 6 explains what this does to the measure.
- Xcode must be quit before the delete (Apple staff, [D33]).

### Sources for section 1

- [D1] https://docs.npmjs.com/cli/v10/using-npm/config
- [D2] https://docs.npmjs.com/cli/v10/commands/npm-cache
- [D3] https://pnpm.io/cli/store
- [D4] https://pnpm.io/settings/store
- [D5] https://pnpm.io/npmrc
- [D6] https://classic.yarnpkg.com/en/docs/cli/cache
- [D7] https://yarnpkg.com/configuration/yarnrc
- [D8] https://bun.sh/docs/install/cache
- [D9] https://pip.pypa.io/en/stable/topics/caching/
- [D10] https://docs.astral.sh/uv/concepts/cache/
- [D11] https://docs.astral.sh/uv/reference/storage/
- [D12] https://python-poetry.org/docs/configuration/
- [D13] https://docs.conda.io/projects/conda/en/stable/user-guide/configuration/settings.html
- [D14] https://docs.conda.io/projects/conda/en/stable/commands/clean.html
- [D15] https://doc.rust-lang.org/cargo/guide/cargo-home.html
- [D16] https://pkg.go.dev/os#UserCacheDir
- [D17] https://pkg.go.dev/cmd/go
- [D18] https://learn.microsoft.com/en-us/nuget/consume-packages/managing-the-global-packages-and-cache-folders
- [D19] https://maven.apache.org/settings.html
- [D20] https://docs.gradle.org/current/userguide/directory_layout.html
- [D21] https://playwright.dev/docs/browsers
- [D22] https://pptr.dev/guides/configuration
- [D23] https://ccache.dev/manual/latest.html
- [D24] https://github.com/mozilla/sccache/blob/main/docs/Local.md
- [D25] https://docs.brew.sh/Manpage
- [D26] https://docs.brew.sh/Installation (it names `/opt/homebrew` for Apple silicon only; the Intel value is from [D25])
- [D27] https://guides.cocoapods.org/terminal/commands.html
- [D28] https://raw.githubusercontent.com/CocoaPods/CocoaPods/master/lib/cocoapods/config.rb
- [D29] https://raw.githubusercontent.com/Carthage/Carthage/master/Source/CarthageKit/Constants.swift
- [D30] https://github.com/Carthage/Carthage/blob/master/README.md
- [D31] https://raw.githubusercontent.com/swiftlang/swift-package-manager/main/Sources/Basics/FileSystem/FileSystem%2BExtensions.swift
- [D32] https://help.apple.com/xcode/mac/current/en.lproj/deva52afe8a4.html
- [D33] https://developer.apple.com/forums/thread/812408 (a forum member and Apple staff)
- [D34] https://www.jetbrains.com/help/idea/directories-used-by-the-ide-to-store-settings-caches-plugins-and-logs.html
- [D35] https://code.visualstudio.com/docs/editor/settings
- [D36] https://code.visualstudio.com/docs/setup/uninstall
- [D37] https://developer.android.com/studio/command-line/variables
- [D38] https://docs.docker.com/desktop/troubleshoot-and-support/faqs/macfaqs/
- [D39] https://docs.docker.com/desktop/settings-and-maintenance/settings/
- [D40] https://www.electronjs.org/docs/latest/tutorial/installation
- [D41] https://raw.githubusercontent.com/electron/get/main/README.md
- [D42] https://raw.githubusercontent.com/nodejs/node-gyp/main/README.md

---

## 2. Browser and app caches on macOS

### 2.1 Chromium: the profile folder and the cache folder

The Chromium document `user_data_dir.md` gives the profile folders (C) and the rule for the cache folder (C).
On macOS the profile folder and the cache folder are **two different trees**.

| # | Item | Path on macOS | Status | Source |
|---|---|---|---|---|
| 1 | Chrome profile root | `~/Library/Application Support/Google/Chrome` | **C** | [B1] |
| 2 | Chrome Beta, Dev, Canary | `~/Library/Application Support/Google/Chrome Beta`, `.../Chrome Dev`, `.../Chrome Canary` | **C** | [B1] |
| 3 | Chromium | `~/Library/Application Support/Chromium` | **C** | [B1] |
| 4 | The rule for the cache folder | "On Mac OS X and iOS, the user cache dir is derived from the profile dir". When `Library/Application Support` is an ancestor of the profile folder, the cache folder is `Library/Caches` plus the relative path from `Application Support`. Otherwise it is the profile folder. | **C** | [B1] |
| 5 | Chrome cache folder (example in the document) | `~/Library/Caches/Google/Chrome/Default` for the profile `Default` | **C** | [B1] |
| 6 | Edge, Brave, Vivaldi, Arc | `~/Library/Application Support/Microsoft Edge`, `.../BraveSoftware/Brave-Browser`, `.../Vivaldi` (all from memory). The cache folder follows the rule in item 4 (inference). | NC | - |

Names in the profile folder. The header `chrome/common/chrome_constants.h` of Chromium gives these names (C): `Cookies`
(file), `Preferences`, `Local State`, `First Run`, `Cache` (folder), `Media Cache` (folder) [B2]. The names `Code Cache`, `GPUCache`,
`GrShaderCache`, `DawnCache`, `Service Worker`, `IndexedDB`, `Local Storage`, `Login Data`, `Web Data`, `History`,
`Bookmarks` were not in the files that the agent read. Their meaning is NC. The Windows note (section 5.1) has the same
table with the same status. The meaning is the same on macOS, but the **place** differs: `Cache` and the shader caches
are in `~/Library/Caches/Google/Chrome/<profile>` (inference from item 4 and from [B2]), and `Cookies`, `Local Storage`,
`IndexedDB` are in `~/Library/Application Support/Google/Chrome/<profile>`.

Groups. The folder `Cache` in the cache tree: safe (regenerable: NC; no primary source was read). Everything else in
the profile folder: protected, as in `docs/research.md` section 5.1. Process names (all NC): `Google Chrome`,
`Google Chrome Helper`, `Microsoft Edge`, `Brave Browser`, `Chromium`. See section 7 about the 16-character limit of
`p_comm`.

### 2.2 Firefox and Safari

| # | Item | Path on macOS | Group | Status | Source |
|---|---|---|---|---|---|
| 1 | Firefox profile | `~/Library/Application Support/Firefox/Profiles/<profile>` | protected | NC (the Mozilla page did not load; a search result of the Mozilla user forum states it) | [B3] |
| 2 | Firefox cache | `~/Library/Caches/Firefox/Profiles/<profile>/cache2` (the forum text says only "the disk cache and some other files" are in `Library/Caches/Firefox`; the name `cache2` is from memory) | safe for `cache2` | NC | [B3] |
| 3 | Safari data | `~/Library/Safari`, `~/Library/Containers/com.apple.Safari`, `~/Library/Caches/com.apple.Safari` (all from memory) | **protected** | NC for the paths. **C** that Apple lists Safari data under the "System Policy All Files" privacy class. | [B4][P6] |

Safari is protected for two reasons: the content is user data (history, bookmarks), and macOS blocks the access of a
command-line tool without Full Disk Access (section 8). Ravager must not list inside `~/Library/Safari`.

### 2.3 Electron apps

| # | Item | Fact | Status | Source |
|---|---|---|---|---|
| 1 | `app.getPath('appData')` | `~/Library/Application Support` on macOS | **C** | [B5] |
| 2 | `app.getPath('userData')` | The `appData` folder plus the name of the app. The page does not give a macOS example. | **C** | [B5] |
| 3 | `app.getPath('sessionData')` | "The directory for storing data generated by Session, such as localStorage, cookies, disk cache". By default it points to `userData`. | **C** | [B5] |
| 4 | `logs` | `~/Library/Logs/<AppName>` (from the section of `app.setAppLogsPath()`) | **C** | [B5] |
| 5 | `temp`, `crashDumps` | The page gives no macOS path. | NC | [B5] |
| 6 | `app.getPath('cache')` | The page text that the agent read did not have this entry. NC. | NC | [B5][B6] |
| 7 | Folder names `Cache`, `Code Cache`, `GPUCache`, `DawnCache`, `GrShaderCache` | Chromium engine names. `Cache` is C ([B2]). The others are NC. On macOS these folders are inside `~/Library/Application Support/<App>` (inference from items 2 and 3). | C (`Cache`), NC (rest) | [B2][B5] |
| 8 | Not caches | `Local Storage`, `IndexedDB`, `Session Storage`, `Network` (cookies), `blob_storage`, `Partitions`, `Service Worker\CacheStorage` hold the data of the web app. | NC (same as the Windows note) | - |

The rule in `DESIGN.md` section 6 (`running_app`, `proof`) works with the folder above the match. On macOS this is
`~/Library/Application Support/<App>`. The process name is `<App> Helper` for the child processes (NC). The name is
longer than 16 characters for many apps. See section 7.

### 2.4 Large apps (all paths from memory)

All rows are NC. The agent tried the Spotify support page (not found), the Adobe help page (HTTP 403) and the Zoom
support page (no path). No page named a macOS folder. Do not put these in the rule pack. Check each one on a real Mac.

| # | App | Folders from memory | Group if confirmed |
|---|---|---|---|
| 1 | Slack | `~/Library/Application Support/Slack` (Electron folders), `~/Library/Containers/com.tinyspeck.slackmacgap` (App Store version) | caches safe, rest protected |
| 2 | Discord | `~/Library/Application Support/discord` | caches safe, rest protected |
| 3 | Spotify | `~/Library/Caches/com.spotify.client`, `~/Library/Application Support/Spotify` | `Storage` may hold offline songs: review |
| 4 | Steam | `~/Library/Application Support/Steam` (`steamapps/common` holds the games: protected) | as the Windows note section 5.4 row 6 |
| 5 | Adobe media cache | `~/Library/Application Support/Adobe/Common/Media Cache Files`, `.../Media Cache` | review |
| 6 | Zoom | `~/Library/Application Support/zoom.us`, `~/Library/Logs/zoom.us` | logs review, `data` protected |
| 7 | Microsoft Teams | `~/Library/Application Support/Microsoft/Teams` (classic), `~/Library/Containers/com.microsoft.teams2` (new) | review |

### Sources for section 2

- [B1] https://chromium.googlesource.com/chromium/src/+/main/docs/user_data_dir.md (read as `?format=TEXT` and as
  https://raw.githubusercontent.com/chromium/chromium/main/docs/user_data_dir.md)
- [B2] https://chromium.googlesource.com/chromium/src/+/main/chrome/common/chrome_constants.h
- [B3] https://support.mozilla.org/en-US/kb/profiles-where-firefox-stores-user-data (did not load) and the Mozilla user
  forum pages in the search result (for example https://support.mozilla.org/en-US/questions/1097623: not opened)
- [B4] https://support.apple.com/guide/safari/welcome/mac (the page does not state the Safari data folders)
- [B5] https://www.electronjs.org/docs/latest/api/app
- [B6] https://raw.githubusercontent.com/electron/electron/main/docs/api/app.md

---

## 3. AI tool data on macOS

Rules for this section are the same as in `docs/research.md` section 4: session logs are `review`, settings,
memory and credentials are `protected`, a downloaded model is `review`.

### 3.1 Model stores

| # | Tool | Path on macOS | What it is | Group | Status | Source |
|---|---|---|---|---|---|---|
| 1 | Hugging Face hub cache | `~/.cache/huggingface/hub`. `HF_HOME` or `HF_HUB_CACHE` changes it. The page says `XDG_CACHE_HOME` is not part of the default text (NC). | Models, datasets, spaces, kernels in `models--<org>--<name>/{refs,blobs,snapshots,trees,.no_exist}`. `snapshots` holds symlinks to `blobs`. | review | **C** | [A1] |
| 2 | HF shared Xet blobs | `<CACHE_DIR>/blobs/<prefix>/<xet_hash>`. A repo `blobs/<etag>` entry is a relative symlink to it. | A delete of a shared blob breaks other repos. | protected as a part | **C** | [A1] |
| 3 | HF `.incomplete` files | in `blobs` | Partial downloads. `hf cache prune` removes them. | safe through `prune` | **C** | [A1] |
| 4 | HF Xet cache | `~/.cache/huggingface/xet` (`HF_XET_CACHE`) | Upload shards and staging. The docs say: remove the `xet` folder to get the space back. | safe | **C** | [A1] |
| 5 | HF `CACHEDIR.TAG` | a file in the cache folder | It marks the folder as a re-downloadable cache for backup tools. | - | **C** | [A1] |
| 6 | Ollama models | `~/.ollama/models` (macOS). `OLLAMA_MODELS` changes it. | Model blobs and manifests. | review | **C** | [A2] |
| 7 | Ollama logs | `~/.ollama/logs/server.log` | Server log | review | **C** | [A3] |
| 8 | Ollama keys and config | `~/.ollama/id_ed25519`, `config.json` (names are from the Windows note) | A private key and settings | protected | NC | - |
| 9 | LM Studio | The page does not state the default folder. The user changes the folder in "My Models". | Models | review | Setting **C**. Path NC. | [A4] |
| 10 | PyTorch hub | `~/.cache/torch/hub` (from memory). The page redirected to a new version and gave no text. | Weights | review | NC | [A5] |
| 11 | Whisper models | `~/.cache/whisper`, or `$XDG_CACHE_HOME/whisper` (source code: `os.path.join(os.getenv("XDG_CACHE_HOME", default), "whisper")` where `default` is `~/.cache`) | Speech models | review | **C** | [A6] |
| 12 | ComfyUI, Automatic1111, Forge, Jan, GPT4All | no fixed place | Models and output | review (models), protected (output, chats) | NC | - |

### 3.2 Claude Code

The official page [A7] gives one list for all systems. Every row of `docs/research.md` section 4.2 holds on macOS:
replace `%USERPROFILE%` with `~`. The macOS-specific facts are below.

| # | Item | Path on macOS | Group | Status | Source |
|---|---|---|---|---|---|
| 1 | Home folder | `~/.claude`. `CLAUDE_CONFIG_DIR` changes it. | see rows 2 to 8 | **C** | [A7] |
| 2 | Scratchpad and temp folder | `/private/tmp/claude-<uid>/` on macOS. `CLAUDE_CODE_TMPDIR` changes it. The page says "your operating system can also clear it, such as on restart". | review | **C** | [A7] |
| 3 | Sessions and logs (aged by `cleanupPeriodDays`, default 30) | `~/.claude/projects/<project>/<session>.jsonl`, `file-history/`, `plans/`, `debug/`, `paste-cache/`, `uploads/`, `session-env/`, `tasks/`, `backups/`, `usage-data/` | review | **C** | [A7] |
| 4 | Shell snapshots | `~/.claude/shell-snapshots/` ("Removed on clean exit. The sweep clears any left after a crash.") | safe when no `claude` runs | **C** | [A7] |
| 5 | Legacy folders | `~/.claude/todos/`, `statsig/`, `logs/`, `image-cache/` ("No longer written") | safe | **C** | [A7] |
| 6 | Memory and state | `~/.claude/projects/<project>/memory/`, `agent-memory/`, `jobs/`, `daemon/`, `plugins/` | protected | **C** | [A7] |
| 7 | Credentials | `~/.claude/.credentials.json` (the page says "your login credentials"; on macOS Claude Code can also use the keychain: NC) | protected | **C** (file), NC (keychain) | [A7] |
| 8 | Global state file | `~/.claude.json` ("Don't delete") | protected | **C** | [A7] |
| 9 | Claude desktop app | `~/Library/Application Support/Claude` (from memory; Electron app) | config protected, caches follow section 2.3 | NC | - |

### 3.3 Other AI tools

| # | Tool | Path on macOS | Group | Status | Source |
|---|---|---|---|---|---|
| 1 | Codex CLI | `~/.codex` ("`CODEX_HOME` (defaults to `~/.codex`)"). The page names `config.toml`, `auth.json` (file credential storage, or the OS keychain), `history.jsonl` (when enabled), "logs and caches". | protected for `config.toml` and `auth.json`. `history.jsonl` review. | **C** | [A8] |
| 2 | Gemini CLI | `~/.gemini/settings.json` (user settings). Chats older than `general.sessionRetention.maxAge` (default `30d`) are deleted. | settings protected, chats review | **C** (settings, retention). Other files NC. | [A9] |
| 3 | Cursor | `~/Library/Application Support/Cursor`, `~/.cursor` (from memory) | as VS Code | NC (the Cursor page redirected) | - |
| 4 | Windsurf, Copilot, Continue, Aider | not checked | as the Windows note | NC | - |

### Sources for section 3

- [A1] https://huggingface.co/docs/huggingface_hub/guides/manage-cache
- [A2] https://docs.ollama.com/faq
- [A3] https://docs.ollama.com/troubleshooting
- [A4] https://lmstudio.ai/docs/app/basics/download-model
- [A5] https://docs.pytorch.org/docs/stable/hub.html (no text)
- [A6] https://raw.githubusercontent.com/openai/whisper/main/whisper/__init__.py
- [A7] https://code.claude.com/docs/en/claude-directory
- [A8] https://learn.chatgpt.com/docs/config-file/config-advanced
- [A9] https://raw.githubusercontent.com/google-gemini/gemini-cli/main/docs/cli/settings.md

---

## 4. macOS leftovers

| # | Item | Path | Fact | Group | Status | Source |
|---|---|---|---|---|---|---|
| 1 | `~/Library/Caches` | `~/Library/Caches/<bundle id or name>` | Apple: "Contains cached data that can be regenerated as needed. Apps should never rely on the existence of cache files." The guide says apps should use a subfolder with the bundle identifier. It does not say that a user may delete the folder. | The folder `~/Library/Caches` is protected. A subfolder is `review` unless a rule names it. | **C** | [L1] |
| 2 | Caches in the iOS guide | `Library/Caches` | "the system may delete the Caches/ directory to free up disk space" (iOS text. The agent did not find the same text for macOS.) | - | **C** (iOS), NC (macOS) | [L2] |
| 3 | The user cache folder | `getconf DARWIN_USER_CACHE_DIR` = `_CS_DARWIN_USER_CACHE_DIR`. Folder is under `/var/folders/<xx>/<id>/C`. | The man page: mode `0700`, "will not be automatically cleaned by the system". "Files in this location will be removed during safe boot." | review | **C** (secondary copy) | [L3][L8] |
| 4 | The user temp folder | `_CS_DARWIN_USER_TEMP_DIR` = `/var/folders/<xx>/<id>/T` | Mode `0700`. "By default, files in this location may be cleaned (removed) by the system if they are not accessed in 3 days." | review. A candidate only for old entries. | **C** (secondary copy) | [L3] |
| 5 | `/var/folders` | `/var/folders` | `hier(7)`: "per-user temporary files and caches". The page does not say how the folder name is made. | protected as a root | **C** (secondary copy) | [L8] |
| 6 | `$TMPDIR` | The environment variable `TMPDIR` | The man page of `confstr` does not name `TMPDIR`. The claim "TMPDIR points to `.../T`" is NC. | - | NC | [L3] |
| 7 | `~/Library/Logs` | `~/Library/Logs` | "Contains log files for the console and specific system services." | review for old files in a subfolder | **C** | [L1] |
| 8 | Crash reports | `~/Library/Logs/DiagnosticReports` (user) and `/Library/Logs/DiagnosticReports` (system) | Two Apple pages did not state this path. NC. | review | NC | [L9][L10] |
| 9 | Saved Application State | `~/Library/Saved Application State/<bundle id>.savedState` | Apple: Cocoa "handles writing the state to disk". "Never use the user interface preservation mechanism as a way to save your app's actual data." The path is NC (the page did not state it). | review (the state is a convenience) | Text **C**. Path NC. | [L4] |
| 10 | Quick Look cache | under `_CS_DARWIN_USER_CACHE_DIR`, name `com.apple.QuickLook.thumbnailcache` (from memory) | `qlmanage -r` "resets Quick Look Server and all Quick Look client's generator cache". The man page does not name `-r cache` or the folder. | review (a system service owns it) | Command **C**. Path NC. | [L5] |
| 11 | iOS backups | `~/Library/Application Support/MobileSync/Backup/` | Apple: "After you delete a backup, you can't recover it." | **decision needed**: protected, or review with an age rule | **C** | [L6] |
| 12 | Mail downloads | `~/Library/Containers/com.apple.mail/Data/Library/Mail Downloads` (from memory) | - | review | NC | - |
| 13 | `.DS_Store` | a file in any folder | Finder metadata. A rule matches folders only. The Finder also keeps the "Put Back" data in `~/.Trash/.DS_Store` (see section 5, NC). A delete of that file in the Trash loses "Put Back". | protected inside the Trash | NC | [T3][T4] |
| 14 | Installers in Downloads | `~/Downloads/*.dmg`, `*.pkg` | The folder `~/Downloads` needs the consent of the user for a command-line tool (section 8, C). Ravager already has an old-installer detector for Windows. For macOS the extensions `.dmg` and `.pkg` are from memory. | review | **C** (consent), NC (extensions) | [P3][P6] |

Notes.

- The system cleans `T` after 3 days without access, but it does not clean `C`. A rule for `T` must use `min_age_days`
  and `running`. A file in `T` can be a socket or a lock of a running process. The scanner must skip them.
- The access time on APFS is not strict by default (section 6). "Not accessed in 3 days" is therefore not a safe test
  for Ravager. Use the write time.
- `~/Library/Caches/<bundle id>` for a Chromium app is not the Chromium cache folder rule from section 2.1. The rule
  of Chromium uses the path under `Application Support`.

### Sources for section 4

- [L1] https://developer.apple.com/library/archive/documentation/FileManagement/Conceptual/FileSystemProgrammingGuide/MacOSXDirectories/MacOSXDirectories.html
- [L2] https://developer.apple.com/library/archive/documentation/FileManagement/Conceptual/FileSystemProgrammingGuide/FileSystemOverview/FileSystemOverview.html
- [L3] https://keith.github.io/xcode-man-pages/confstr.3.html (secondary copy)
- [L4] https://developer.apple.com/library/archive/documentation/General/Conceptual/MOSXAppProgrammingGuide/CoreAppDesign/CoreAppDesign.html
- [L5] https://keith.github.io/xcode-man-pages/qlmanage.1.html (secondary copy)
- [L6] https://support.apple.com/108809
- [L8] https://keith.github.io/xcode-man-pages/hier.7.html (secondary copy)
- [L9] https://support.apple.com/guide/mac-help/view-and-delete-crash-reports-and-logs-mh12844/mac (no path)
- [L10] https://developer.apple.com/documentation/xcode/acquiring-crash-reports-and-diagnostic-logs (title only)

---

## 5. The Trash on macOS

The agent found **no primary source** for the layout of the Trash. Apple does not document the folder names, the
rename rule or the "Put Back" data. Most facts below are NC. The facts that are C are the API facts.

| # | Fact | Status | Source |
|---|---|---|---|
| 1 | `FileManager.trashItem(at:resultingItemURL:)` "Moves an item to the trash." The out URL gives the new place. Apple says: "The actual name of the item may be changed when moving it to the trash, so use this URL to access it." The method exists since macOS 10.8. The page has no text about Put Back, Finder, sandbox or errors. | **C** | [T1] |
| 2 | `NSWorkspace.recycle(_:completionHandler:)` "Moves the specified URLs to the trash in the same manner as the Finder." "This method may cause a progress indicator, or other user interface element, to be shown by the Finder." The handler gives a dictionary from the old URL to the URL in the Trash. A failed item is not in the dictionary. | **C** | [T2] |
| 3 | `FileManager.SearchPathDirectory.trashDirectory` exists ("The trash directory.", macOS 10.8 and later). The page gives no path. | **C** | [T5] |
| 4 | `~/.Trash`: "a hidden folder named .Trash at the top level of each user's Home folder". Source is the blog Eclectic Light (secondary). | NC | [T3] |
| 5 | Other volumes: `<volume>/.Trashes/<uid>`. "normally 501 for the primary admin". The Finder merges them in its view. A post to the cocoa-dev list says the path can change without notice. The agent could not load the Apple list pages (HTTP 502). | NC | [T3][T6] |
| 6 | Who makes `.Trashes`, and its permissions (mode `0700`?): not found. A search result states that a local file system with `MNT_LOCAL` gets a `.Trashes` folder at the root. The agent did not read the post. | NC | [T6] |
| 7 | The name rule when the name exists: not found. The API says the name "may be changed". The Finder rule (a time suffix) is from memory. | NC | [T1] |
| 8 | Where "Put Back" data is stored: community posts say `.DS_Store` in `~/.Trash` has the records `ptbL` (location) and `ptbN` (name). The format is not documented. Another claim names the extended attribute `com.apple.trash.origpath`. No second source. | NC | [T3][T4] |
| 9 | iCloud Drive has its own Trash at `~/Library/Mobile Documents/.Trash`. The items have `com.apple.fileprovider.trash-put-back#PN`. Source is a blog. | NC | [T3] |
| 10 | `trashItem` and `recycle` do not give "Put Back" in every case. A forum user reports that only the first of several files has "Put Back". An Apple DTS engineer reproduced a failure when the Finder Trash window was open, filed a bug and wrote "I don't see a good workaround for this." | **C** that Apple staff confirmed a problem. The cause is NC. | [T4] |
| 11 | `rename(2)` into `~/.Trash` moves the file. It gives no "Put Back" data, no collision rename and no progress. The agent read no source about the result. The no-"Put Back" claim follows from item 8 and is NC. | NC | - |
| 12 | A volume with no Trash (a network volume): "files are simply deleted, rather than passing through any Trash system". macOS "should warn you" (a blog). Another search result says Apple does not support a trash on network volumes (a list post, not read). | NC | [T3][T6] |
| 13 | Can a command-line tool list `~/.Trash`? Community posts say `ls ~/.Trash` can fail with "Operation not permitted" without Full Disk Access. A forum thread shows `PermissionError: [Errno 1]` when a cron job lists `~/.Trash`, with Full Disk Access given to cron, `crontab` and Terminal. **The Apple engineer in that thread did not say that the Trash is protected.** He said scripts are hard for TCC and asked the user to test another protected folder. | NC | [T7][T8] |
| 14 | Can a tool move an item into `~/.Trash`, or `stat` an item in it, without Full Disk Access? Not found. | NC | - |

Consequences for the design.

- `internal/recycle` should use the Finder path (`NSWorkspace recycle` or an Apple Event to the Finder) if the owner
  wants "Put Back". The method has a user interface and needs a GUI login session (see the Files and Folders text in
  section 8). The method `trashItem` is simpler. Both give the new URL. Test both on a real Mac before the decision.
- The scanner must not assume any layout of the Trash. It must keep the URL that the API returns (item 1 and 2).
- Never touch the `.DS_Store` file in the Trash and never empty the Trash (rule of `CLAUDE.md`).

### Sources for section 5

- [T1] https://developer.apple.com/tutorials/data/documentation/foundation/filemanager/trashitem(at:resultingitemurl:).json
- [T2] https://developer.apple.com/tutorials/data/documentation/appkit/nsworkspace/recycle(_:completionhandler:).json
- [T3] https://eclecticlight.co/2026/11/10/dumpster-diving-how-the-trash-works/ (blog)
- [T4] https://developer.apple.com/forums/thread/773997 (forum; Apple staff in the accepted answer)
- [T5] https://developer.apple.com/tutorials/data/documentation/foundation/filemanager/searchpathdirectory/trashdirectory.json
- [T6] https://lists.apple.com/archives/filesystem-dev/2016/Apr/msg00003.html and
  https://lists.apple.com/archives/cocoa-dev/2012/Oct/msg00027.html (HTTP 502: not read; facts from search snippets)
- [T7] https://developer.apple.com/forums/thread/745692 (forum; Apple staff)
- [T8] https://discussions.apple.com/thread/250940946 (user forum, from the search result: not opened)

---

## 6. File system facts that the scanner needs

All man pages are the secondary copy (keith.github.io) unless the key says otherwise. All header facts are from the
XNU source at `github.com/apple-oss-distributions/xnu` (primary).

| # | Topic | Fact | Status | Source |
|---|---|---|---|---|
| 1 | `st_blocks` | "The actual number of blocks allocated for the file in 512-byte units. As short symbolic links are stored in the inode, this number may be zero." `st_blksize` is "The optimal I/O block size". | **C** | [F1] |
| 2 | Allocated size | `ATTR_FILE_ALLOCSIZE`: "the number of bytes on disk used by all of the file's forks (the physical size)". | **C** | [F2] |
| 3 | Private size of a clone | `ATTR_CMNEXT_PRIVATESIZE` (value `0x00000008` in the `forkattr` group): "the number of bytes that are not trapped inside a clone or snapshot". These bytes are freed at once if the file is deleted. Use this for the "bytes you get back". The minimum macOS version is NC. | **C** | [F2][F3] |
| 4 | Clone identity | `ATTR_CMNEXT_CLONEID`: the same id means a pure clone. `ATTR_CMNEXT_CLONE_REFCNT`: the number of full clones. `EF_MAY_SHARE_BLOCKS`: the file may be a clone. The agent did not find the `EF_*` names in `attr.h`. They may be in another header: NC. | **C** (man page), NC (header) | [F2][F3] |
| 5 | `clonefile(2)` | Clones share data blocks until a write: "Subsequent writes ... are private to the file being modified (copy-on-write)". "Not all volumes support clonefile()". Check `VOL_CAP_INT_CLONE`. EXDEV across volumes. The page does not name APFS. | **C** | [F4] |
| 6 | Bun and clones | On macOS Bun uses `clonefile`. The clone "occupies no extra disk space, but it counts towards the drive's limit". A scan with `st_blocks` counts a clone as full size. Use the private size. | **C** | [D8] |
| 7 | Hard links | `ATTR_CMNEXT_LINKID`: unique in the volume while it is mounted. It is different for each hard link of the same object. Do not treat it as `ATTR_CMN_FILEID`. The APFS inode record has an `nlink` field. | **C** | [F2][F5] |
| 8 | `st_ino`, `st_nlink` | Not read in this session. | NC | - |
| 9 | Birth time | `st_birthtime`: "Time of file creation. Only set once when the file is created." It is "set to 0 (i.e. epoch)" when the file system has no birth time. The field `st_birthtimespec` is in the 64-bit stat. `ATTR_CMN_CRTIME` is **read and write**: a tool can change it. | **C** | [F1][F2][F6] |
| 10 | `utimes` and the birth time | The man page of `utimes` says nothing about the birth time. It says only that the change time is set to now. Whether a set of an older modification time also moves the birth time back: NC. | NC | [F7] |
| 11 | Access time on APFS | The APFS volume flag `APFS_FEATURE_STRICTATIME`: "This volume updates file access times every time the file is read." The inode field `access_time` is documented as "The time that this record was last accessed". The `mount` man page: `strictatime` "Always update the file access time when reading from a file". Without it "the filesystem may default to a less strict update mode". The exact default rule is NC. | **C** (flags), NC (default rule) | [F5][F8] |
| 12 | Mount flags | `MNT_NOATIME = 0x10000000` "disable update of file access time". `MNT_STRICTATIME = 0x80000000` "enable strict update of file access time". `MNT_LOCAL = 0x00001000`. `MNT_DONTBROWSE = 0x00100000` "file system is not appropriate path to user data". `MNT_RDONLY = 0x00000001`. `MNT_ROOTFS = 0x00004000`. `MNT_JOURNALED = 0x00800000`. | **C** | [F9] |
| 13 | `statfs` | The 64-bit `struct statfs` has `f_mntonname` and `f_mntfromname` of `MAXPATHLEN` bytes and `f_fstypename` of `MFSTYPENAMELEN` = 16 bytes. | **C** | [F9][F10] |
| 14 | `st_dev` | Not read. A mount point is found with `statfs` `f_mntonname`. Different `st_dev` values mean different mounts (NC). | NC | - |
| 15 | `com.apple.lastuseddate#PS` | No source read. Do not use it. | NC | - |
| 16 | Dataless files | A dataless file "contains only metadata". Its content is on a server. `SF_DATALESS = 0x40000000` "file is dataless object". Test: "call stat or getattrlist and examine if SF_DATALESS is present in stat.st_flags". `SF_DATALESS` is a feature of APFS. | **C** | [F11][F12] |
| 17 | What starts a download | Apple: an access by an app, a directory enumeration and `fileExists(atPath:)` can start materialisation. **"stat and getattrlist both trigger the materialization of any intermediate folders in the file's path, if they themselves are dataless."** | **C** | [F11] |
| 18 | How to stop it | `setiopolicy_np(IOPOL_TYPE_VFS_MATERIALIZE_DATALESS_FILES, IOPOL_SCOPE_THREAD or PROCESS, IOPOL_MATERIALIZE_DATALESS_FILES_OFF)`. The system default for a process is OFF per the man page of `setiopolicy_np`. Apple says: "handle any EDEADLK errors that arise when accessing dataless files". Children inherit the policy. | **C** | [F11][F13] |
| 19 | iCloud Drive and File Provider | "File providers typically support dataless files." A person can choose "Remove Download" in the Files app. Folder paths of iCloud Drive: section 8. | **C** | [F11] |
| 20 | Firmlinks | `SF_FIRMLINK = 0x00800000` "file is a firmlink". `F_GETPATH_NOFIRMLINK` (102) gives the path without firmlinks. `ATTR_CMNEXT_NOFIRMLINKPATH` gives a path "that does not have firmlinks", limited to `PATH_MAX`, with possible wrong results for hard-linked items. | **C** | [F2][F9][F14] |
| 21 | `/System/Volumes/Data` | "All writeable paths must reside on the data volume, which is mounted at /System/Volumes/Data." "the root mount point is read-only as of macOS 10.15". | **C** | [F15] |
| 22 | Which folders are firmlinked (for example `/Users`), and the double count of `/` plus `/System/Volumes/Data` | The man page of `synthetic.conf` does not mention firmlinks. NC. A scan from `/` can see the data twice (NC). | NC | [F15] |
| 23 | `/tmp`, `/var`, `/etc` are links to `/private` | `hier(7)` lists them as folders and does not say they are links. NC. Apple FS guide says `/tmp` "Contains temporary files created by apps and the system" and `/var` "Contains log files and other files whose content is variable". | NC (link), **C** (purpose) | [L2][L8] |
| 24 | Case and normalisation | APFS flags: `APFS_INCOMPAT_CASE_INSENSITIVE` "Filenames on this volume are case insensitive". `APFS_INCOMPAT_NORMALIZATION_INSENSITIVE` "Filenames on this volume are normalization insensitive". `diskutil` offers "Case-sensitive APFS". The default of a new volume is NC. HFS+ normalisation: NC. | **C** (flags), NC (defaults) | [F5][F16] |
| 25 | `O_NOFOLLOW` | `0x00000100`. The open fails when the **last** component is a symbolic link. | **C** | [F9][F17] |
| 26 | `O_NOFOLLOW_ANY` | `0x20000000` "no symlinks allowed in path". ELOOP when any component is a symbolic link. The first macOS version is NC. | **C** | [F9][F17] |
| 27 | Other open flags | `O_SYMLINK = 0x00200000` opens the link itself. `O_RESOLVE_BENEATH = 0x00001000` fails with `ENOTCAPABLE` when the path leaves the folder of the descriptor. | **C** | [F9][F17] |
| 28 | `getattrlist` | `FSOPT_NOFOLLOW` (last component), `FSOPT_NOFOLLOW_ANY = 0x00000800` (any component). | **C** | [F2][F3] |
| 29 | `F_GETPATH` | `F_GETPATH = 50`. "The argument must be a buffer of size MAXPATHLEN or greater." Fails with EBADF for a revoked vnode. | **C** | [F9][F14] |
| 30 | `renameatx_np` | `RENAME_SWAP 0x2`, `RENAME_EXCL 0x4` ("cause EEXIST to be returned if the destination already exists"), `RENAME_NOFOLLOW_ANY 0x10`. Support depends on the file system: test `VOL_CAP_INT_RENAME_EXCL`. The page does not name APFS. | **C** | [F18][F19] |
| 31 | Limits | `NAME_MAX` = 255 "max bytes in a file name". `PATH_MAX` = 1024 "max bytes in pathname". `MAXPATHLEN` = `PATH_MAX`. `MAXCOMLEN` = 16. The unit is bytes of UTF-8, not characters (the comment says bytes). | **C** | [F20][F21] |
| 32 | File flags that block a delete | `SF_NOUNLINK 0x00100000`, `SF_IMMUTABLE 0x00020000`, `SF_RESTRICTED 0x00080000` "entitlement required for writing", `UF_DATAVAULT 0x00000080` "entitlement required for reading and writing", `UF_HIDDEN 0x8000`, `UF_COMPRESSED 0x20` "file is compressed (some file-systems)". | **C** | [F22] |

### Sources for section 6

- [F1] https://keith.github.io/xcode-man-pages/stat.2.html (secondary copy)
- [F2] https://keith.github.io/xcode-man-pages/getattrlist.2.html (secondary copy)
- [F3] https://raw.githubusercontent.com/apple-oss-distributions/xnu/main/bsd/sys/attr.h
- [F4] https://keith.github.io/xcode-man-pages/clonefile.2.html (secondary copy)
- [F5] https://developer.apple.com/support/downloads/Apple-File-System-Reference.pdf (dated 2020-06-22; the agent read it as text)
- [F6] https://raw.githubusercontent.com/apple-oss-distributions/xnu/main/bsd/sys/stat.h
- [F7] https://keith.github.io/xcode-man-pages/utimes.2.html (secondary copy)
- [F8] https://keith.github.io/xcode-man-pages/mount.8.html (secondary copy)
- [F9] https://raw.githubusercontent.com/apple-oss-distributions/xnu/main/bsd/sys/mount.h and
  https://raw.githubusercontent.com/apple-oss-distributions/xnu/main/bsd/sys/fcntl.h
- [F10] https://keith.github.io/xcode-man-pages/statfs.2.html (secondary copy)
- [F11] https://developer.apple.com/tutorials/data/documentation/technotes/tn3150-getting-ready-for-data-less-files.json
- [F12] https://raw.githubusercontent.com/apple-oss-distributions/xnu/main/bsd/sys/stat.h (same file as [F6])
- [F13] https://keith.github.io/xcode-man-pages/setiopolicy_np.3.html (secondary copy)
- [F14] https://keith.github.io/xcode-man-pages/fcntl.2.html (secondary copy)
- [F15] https://keith.github.io/xcode-man-pages/synthetic.conf.5.html (secondary copy)
- [F16] https://keith.github.io/xcode-man-pages/diskutil.8.html (secondary copy)
- [F17] https://keith.github.io/xcode-man-pages/open.2.html (secondary copy)
- [F18] https://keith.github.io/xcode-man-pages/rename.2.html (secondary copy)
- [F19] https://raw.githubusercontent.com/apple-oss-distributions/xnu/main/bsd/sys/stdio.h
- [F20] https://raw.githubusercontent.com/apple-oss-distributions/xnu/main/bsd/sys/syslimits.h
- [F21] https://raw.githubusercontent.com/apple-oss-distributions/xnu/main/bsd/sys/param.h
- [F22] https://raw.githubusercontent.com/apple-oss-distributions/xnu/main/bsd/sys/stat.h (same file as [F6])

---

## 7. Installed apps and processes

### 7.1 Where apps are

| # | Item | Fact | Status | Source |
|---|---|---|---|---|
| 1 | App folders | `/Applications`, `/Applications/Utilities`, `~/Applications`, `/System/Applications`. No Apple page that the agent read states these four. | NC | - |
| 2 | Bundle layout | `MyApp.app/Contents/{Info.plist, MacOS/, Resources/}`. Other subfolders: `Frameworks`, `PlugIns`, `SharedSupport`. "For the Finder to recognize an application bundle as such, you need to include an information property list (Info.plist) file." The name `Info.plist` is case-sensitive. | **C** | [I1] |
| 3 | `CFBundleIdentifier` | "A unique identifier for a bundle." Characters: letters, digits, hyphen, period. "Bundle IDs are case-insensitive." Typically reverse-DNS. | **C** | [I2] |
| 4 | `CFBundleName` | "A user-visible short name for the bundle." "This name can contain up to 15 characters." The display name can differ (`CFBundleDisplayName`). | **C** | [I3] |
| 5 | `CFBundleExecutable` | "The name of the bundle's executable file." macOS uses it to find the executable "in cases where the user renames the app". The file is in `Contents/MacOS`. | **C** | [I4][I1] |
| 6 | Plist formats | Two formats: XML and binary. "The binary property list format is opaque and does not use XML." `plutil -convert xml1 -o - <file>` converts. The man page does not name the old ASCII format. | **C** (secondary copy) | [I5] |
| 7 | Binary plist format | The CoreFoundation source `CFBinaryPList.c` has a header with the magic "bplist" and the writer emits the literal `bplist00` (8 bytes), an object table, an offset table and a trailer (offset size, reference size, object count, top object, table offset). | **C** | [I6] |
| 8 | Receipts | `pkgutil` "provides access to the receipt database". "The files and directories where receipts are stored are subject to change. Always use pkgutil to query or modify them." The path `/var/db/receipts` is NC. | Text **C** (secondary copy). Path NC. | [I7] |
| 9 | Homebrew | Prefix `/opt/homebrew` (Apple silicon) or `/usr/local` (Intel). `brew --cellar` = `$(brew --prefix)/Cellar` ("or if that directory doesn't exist, `$(brew --repository)/Cellar`"). `brew --caskroom`. | **C** | [D25][D26] |
| 10 | Folder names in `~/Library` | Apple says apps "should" use the bundle identifier for the subfolder in `Application Support` and in `Caches`. The word is "should". Real apps use the app name or the company name (NC). So an orphan detector must test both the bundle id and the app name. | Convention **C**. Real practice NC. | [L1] |
| 11 | `~/Library/Containers` | "Contains the home directories for any sandboxed apps." A container is named with the bundle identifier (NC). | **C** (text), NC (name) | [L1] |
| 12 | `Saved Application State`, `Group Containers` | Naming not read. | NC | - |

### 7.2 The process list without Objective-C

| # | Item | Fact | Status | Source |
|---|---|---|---|---|
| 1 | List all processes | `sysctl` with the name `{CTL_KERN, KERN_PROC, KERN_PROC_ALL}`. Values: `CTL_KERN` 1, `KERN_PROC` 14, `KERN_PROC_ALL` 0, `KERN_PROC_PID` 1, `KERN_PROC_UID` 5. The result is an array of `struct kinfo_proc`. | **C** | [I8] |
| 2 | The structure | `struct kinfo_proc` has `struct extern_proc kp_proc` and a nested `kp_eproc`. | **C** | [I8] |
| 3 | The name | `extern_proc.p_comm` is `char p_comm[MAXCOMLEN + 1]` with `MAXCOMLEN` = 16, so **at most 16 characters**. The kernel copies `MAXCOMLEN` bytes. `p_pid` is `pid_t`. `P_SYSTEM = 0x200` marks a system process. | **C** | [I9][I10][I11] |
| 4 | The arguments | `KERN_PROCARGS2` = 49, `KERN_PROCARGS` = 38. The kernel puts "argc as the first word", then the executable path, then padding of zero bytes, then the arguments. For security the kernel adds an `executable_path=` prefix to the first string of the environment block and removes it for compatibility. The full layout comment was not in the part of the file that the agent read. | Partly **C** | [I8][I12] |
| 5 | The access rule | Which processes a user may query with `KERN_PROCARGS2`, and what happens for other users and for the system: NC. | NC | - |

Consequences.

- The name `p_comm` is cut at 16 bytes. `Google Chrome Helper (Renderer)` and `Microsoft Edge Helper` are longer. The rule
  `running_app` in `DESIGN.md` compares the process name with the folder name. On macOS the match must use the full
  path of the executable from `KERN_PROCARGS2`, or `proc_pidpath` (NC; not read). `p_comm` alone will miss helpers
  and will produce wrong matches for names that share the first 16 bytes.
- The bundle name `CFBundleName` is at most 15 characters. `CFBundleExecutable` can differ from the folder name of the
  app. A match "process name = app folder name" is weak. Use `CFBundleExecutable` and the bundle identifier.

### Sources for section 7

- [I1] https://developer.apple.com/library/archive/documentation/CoreFoundation/Conceptual/CFBundles/BundleTypes/BundleTypes.html
- [I2] https://developer.apple.com/tutorials/data/documentation/bundleresources/information-property-list/cfbundleidentifier.json
- [I3] https://developer.apple.com/tutorials/data/documentation/bundleresources/information-property-list/cfbundlename.json
- [I4] https://developer.apple.com/tutorials/data/documentation/bundleresources/information-property-list/cfbundleexecutable.json
- [I5] https://keith.github.io/xcode-man-pages/plist.5.html (secondary copy)
- [I6] https://raw.githubusercontent.com/apple-oss-distributions/CF/main/CFBinaryPList.c
- [I7] https://keith.github.io/xcode-man-pages/pkgutil.1.html (secondary copy)
- [I8] https://raw.githubusercontent.com/apple-oss-distributions/xnu/main/bsd/sys/sysctl.h
- [I9] https://raw.githubusercontent.com/apple-oss-distributions/xnu/main/bsd/sys/proc.h
- [I10] https://raw.githubusercontent.com/apple-oss-distributions/xnu/main/bsd/sys/param.h
- [I11] https://raw.githubusercontent.com/apple-oss-distributions/xnu/main/bsd/kern/kern_sysctl.c (first 100000 characters only)
- [I12] same file as [I11]

---

## 8. Protected data on macOS

### 8.1 Folders that Ravager must never offer

| # | Item | Path | Fact | Status | Source |
|---|---|---|---|---|---|
| 1 | Keychains | `~/Library/Keychains` (`login.keychain-db`) | The man page of `security` names only the preference files (`~/Library/Preferences/com.apple.security.plist`, `/Library/Preferences/com.apple.security.plist`). It does not name the keychain files. | Path NC | [P1] |
| 2 | Mail, Messages, Safari, Home, Time Machine backups | `~/Library/Mail`, `~/Library/Messages`, `~/Library/Safari` (paths from memory) | Apple lists "System Policy All Files": "access to data like Mail, Messages, Safari, Home, Time Machine backups". | Class **C**. Paths NC. | [P6] |
| 3 | Photos, Music, TV libraries | `~/Pictures/Photos Library.photoslibrary` and others (from memory). A library is a package folder (NC). | - | NC | - |
| 4 | iCloud Drive | `~/Library/Mobile Documents` (from memory). Its Trash: `~/Library/Mobile Documents/.Trash` (blog). Files can be dataless (section 6, item 16). | protected | NC (path), **C** (dataless) | [F11][T3] |
| 5 | Other cloud providers | `~/Library/CloudStorage` (from memory). Not mentioned on TN3150. | protected | NC | [F11] |
| 6 | App containers | `~/Library/Containers` ("home directories for any sandboxed apps"). macOS 14 protects "App container protection". macOS 15 adds "App group container protection". | protected | **C** | [L1][P2] |
| 7 | Group containers | `~/Library/Group Containers` | protected | NC | - |
| 8 | Address Book, Calendars | `~/Library/Application Support/AddressBook`, `~/Library/Calendars` | protected | NC | - |
| 9 | iOS backups | `~/Library/Application Support/MobileSync/Backup/` | decision needed (section 4, item 11) | **C** | [L6] |
| 10 | `~/.ssh`, `~/.gnupg` | as in `DESIGN.md` section 3 | protected | no source needed here: already a rule | - |
| 11 | Virtual machine bundles | `*.vmwarevm`, `*.pvm`, `*.utm` (extensions from memory); a bundle is a folder with the disk images | protected | NC | - |
| 12 | Sparse bundles | `*.sparsebundle`. `hdiutil`: SPARSEBUNDLE is "a read/write image backed by a directory bundle". "UDSB images use 8 MB band files which grow as they are written to." The man page does not name Time Machine. | protected | **C** (format), NC (use) | [P4] |
| 13 | Docker disk image | `~/Library/Containers/com.docker.docker/Data/vms/0/data/Docker.raw` | protected | **C** | [D38] |
| 14 | Data vault items | The flag `UF_DATAVAULT` "entitlement required for reading and writing" and `SF_RESTRICTED`. A tool without the entitlement gets an error. | skip with the reason `restricted` | **C** | [F22] |
| 15 | Homebrew `Cellar`, `Caskroom` | section 1, items 41 and 42 | protected | Cellar **C**, Caskroom path NC | [D25] |

### 8.2 What TCC protects

TCC is the subsystem "that manages most of the privileges visible in System Settings > Privacy & Security" (Apple
staff). It has "no API surface" [P2]. Full Disk Access is a system-wide grant. "Files and Folders" is a per-user grant [P2].

| # | Class (display name of Apple) | What it covers | Status | Source |
|---|---|---|---|---|
| 1 | System Policy All Files (Full Disk Access) | "data like Mail, Messages, Safari, Home, Time Machine backups", and "certain administrative settings for all users of the Mac" | **C** | [P6] |
| 2 | System Policy administrator files | "some files used by system administrators" | **C** | [P6] |
| 3 | Desktop Folder, Documents Folder, Downloads Folder | per-folder consent | **C** | [P3][P6] |
| 4 | Network volumes, Removable volumes | consent | **C** | [P6] |
| 5 | Which of these covers `~/.Trash`, `~/Library/Mail Downloads`, `~/Library/Containers` | The Apple pages do not say. A forum thread shows that `~/.Trash` fails in cron. | NC | [T7] |
| 6 | The prompt | "The Files and Folders prompts only show up if the process is running in a GUI login session. If not, the operation is allowed or denied based on existing information. If there's no existing information, the operation is denied by default." | **C** (Apple staff) | [P2] |
| 7 | Who gets the grant | TCC must find "the responsible code" and track the identity of the code. This is "not easy for a script". The grant goes to the app that started the tool (for example the terminal), not to the tool, in many cases (NC for the exact rule). | Staff text **C**. Rule NC. | [P2][T7] |
| 8 | The sandbox | "The `com.apple.security.app-sandbox` entitlement ... denies access to all file system locations except those on a built-in allowlist ... or within the app's containers." | **C** | [P2] |
| 9 | The meaning of the error | The agent found no page that says if a denied access gives `EPERM` or `EACCES`. The forum thread shows `Operation not permitted` (`EPERM`). | NC | [T7] |
| 10 | Messages for the user | The user manages the grants in System Settings, Privacy & Security, Files & Folders. | **C** | [P3] |

Design consequence. Ravager runs from a terminal or from a script. The first read of `~/Desktop`, `~/Documents` or
`~/Downloads` can show a prompt to the user or fail. `ravager scan` should treat a permission error as `skipped` with a
reason. It must not report "empty". It must tell the user once which folders it could not read.

### Sources for section 8

- [P1] https://keith.github.io/xcode-man-pages/security.1.html (secondary copy)
- [P2] https://developer.apple.com/forums/thread/678819 ("On File System Permissions"; Apple staff; the first fetch gave
  HTTP 429, the second gave the text)
- [P3] https://support.apple.com/guide/mac-help/control-access-to-files-and-folders-on-mac-mchld5a35146/mac
- [P4] https://keith.github.io/xcode-man-pages/hdiutil.1.html (secondary copy)
- [P6] https://support.apple.com/guide/deployment/privacy-preferences-policy-control-payload-dep38df53c2a/web
  (the page gives display names, not the code names such as `SystemPolicyAllFiles`)

---

## 9. Hard cases

These folders look like a cache by name or by place, but they are **not regenerable** or they are **dangerous to
delete**. Use them as training negatives and as Protected rules.

| # | Folder | Why it is not a cache | Source |
|---|---|---|---|
| 1 | `~/Library/Caches` as a whole | Apple says that the content "can be regenerated as needed". The system does not offer a delete of the whole folder. Many apps put state there (NC). A subfolder is a candidate only when a rule names it. | [L1] |
| 2 | `~/Library/Caches/Google/Chrome/<profile>` | A cache folder, but it is the **cache** tree. The profile tree is in `Application Support`. A rule that uses a wide wildcard on `~/Library/Caches` would match both browser and app caches (NC for what is inside). | [B1] |
| 3 | `~/.cargo/bin` | It sits next to the Cargo caches. It holds installed programs. | [D15] |
| 4 | `~/Library/Caches/pypoetry/virtualenvs` | The parent is a cache folder. The folder holds the virtual environments of the projects. | [D12] |
| 5 | `/opt/homebrew/Cellar`, `/opt/homebrew/Caskroom`, `/usr/local/Cellar` | The installed formulae and apps. They are not the Homebrew download cache. | [D25] |
| 6 | `~/Library/Containers/com.docker.docker/Data/vms/0/data/Docker.raw` | One sparse file with all images, containers and volumes. | [D38] |
| 7 | `~/Library/Developer/CoreSimulator/Devices` | Simulators with apps and data. Apple staff: do not delete by hand. | [D33] |
| 8 | `~/Library/Developer/Xcode/Archives` | Built releases. Can be the only copy (NC). | - |
| 9 | `~/Library/Application Support/MobileSync/Backup` | Backups of iPhone or iPad. Apple: a deleted backup cannot be recovered. | [L6] |
| 10 | `~/.ollama/id_ed25519` | A private key in a folder that otherwise holds models (name from the Windows note). | - |
| 11 | `~/.cache/huggingface/hub/**/blobs/*` | One blob is shared by snapshots (and by repos, in the shared-blob layout). A delete of a part breaks the model. | [A1] |
| 12 | `~/.claude/projects/<project>/memory`, `~/.claude/.credentials.json`, `~/.claude.json` | Memory and credentials in a folder that also holds logs. | [A7] |
| 13 | `<project>/.yarn/cache` | A project can commit it (zero-install). | [D7] |
| 14 | `~/Library/Mobile Documents/**`, `~/Library/CloudStorage/**` | A file can be dataless. A delete of a synced item can delete the cloud copy (NC). A scan can start a download (section 6, item 17). | [F11] |
| 15 | `~/Library/Saved Application State` | Looks like a cache. Apple says it is not a place for data. It holds the open windows of an app: review. | [L4] |
| 16 | `$TMPDIR` (`/var/folders/.../T`) | The system cleans it after 3 days without access. A running process can hold a socket or a lock in it. | [L3] |
| 17 | `.DS_Store` in `~/.Trash` | It can hold the "Put Back" records (NC). | [T3] |
| 18 | `~/.Trash` and `/Volumes/*/.Trashes` | Never empty. A delete here is a permanent delete. | `CLAUDE.md` |
| 19 | A `Cache` folder inside an app that is not a Chromium app | The name `Cache` is C for Chromium only. Use `proof` names as in `DESIGN.md` section 6. | [B2] |
| 20 | `~/.gradle/daemon` | Logs and the registry of running daemons. Stop the daemon first. | [D20] |

---

## 10. Open questions

The agent could not confirm these facts. A person must check each one on a real Mac before the owner uses it.

1. The layout of the Trash: `~/.Trash`, `.Trashes/<uid>`, who makes it, its mode, the rename rule for a name that
   exists, and where "Put Back" data is stored. The Apple list pages gave HTTP 502.
2. Whether a command-line tool can list `~/.Trash`, move an item into it, or `stat` an item in it without Full Disk
   Access. Apple staff did not answer this in the forum thread.
3. What `rename(2)` into `~/.Trash` gives. Test on a real Mac: "Put Back" in the Finder, the name, the `.DS_Store`.
4. Which TCC class covers `~/.Trash`, `~/Library/Mail`, `~/Library/Messages`, `~/Library/Safari`, `~/Library/Mobile
   Documents`, `~/Library/CloudStorage`, `~/Library/Containers`, `~/Library/Group Containers`. Apple names the classes
   but not the folders.
5. The error code of a TCC denial (`EPERM` or `EACCES`) and the rule for which app gets the grant when a script runs.
6. The expansion of the SwiftPM `cachesDirectory` (probably `~/Library/Caches/org.swift.swiftpm`), the names
   `swift package purge-cache` and `xcrun simctl delete unavailable`, and the paths of `Archives`, `iOS DeviceSupport`,
   `CoreSimulator/Caches`.
7. The pnpm store default is C for macOS (`~/Library/pnpm/store`). The Yarn classic cache path is NC. The old Berry
   folder `~/.yarn/berry` is NC. The conda default `pkgs` and `envs` folders are NC. The read-only mode of the Go
   module cache (`-modcacherw`) was not on the page that the agent read.
8. The Chromium folder meanings (`Code Cache`, `GPUCache`, `Service Worker`, `IndexedDB` and so on) and the
   regenerable status of `Cache` on macOS. Only five names are C ([B2]).
9. Firefox paths (the Mozilla page did not load), Edge, Brave, Vivaldi, Arc, and Safari (only the TCC class is C).
10. All large apps in section 2.4 (Slack, Discord, Spotify, Steam, Adobe, Zoom, Teams). No primary page gave a macOS path.
11. The folders `LM Studio`, `PyTorch hub`, `Claude desktop`, `Cursor`, `Windsurf`, `Copilot`, `Continue`, `Aider` on macOS.
12. The path of crash reports (`DiagnosticReports`), `Saved Application State`, the Quick Look cache, Mail downloads,
    `/var/db/receipts`, and the list of firmlinked folders.
13. The system folder `/tmp`, `/var`, `/etc` as links to `/private`. The manual page of `hier` does not say so.
14. The default of case sensitivity and of the access time on a new APFS volume. The rule of `relatime`-like updates
    is not in the man pages that the agent read.
15. What `utimes` does to the birth time, and the minimum macOS versions of `O_NOFOLLOW_ANY`, `ATTR_CMNEXT_PRIVATESIZE`
    and `RENAME_EXCL` on APFS. The `EF_*` flags were not found in `attr.h`.
16. The access rule of `KERN_PROCARGS2` for other users, and the use of `proc_pidpath` (not read).
17. The `com.apple.lastuseddate#PS` attribute. No source was read.
18. Decision for the owner: are old iOS backups `review` or `protected`?
19. Decision for the owner: does Ravager use `NSWorkspace recycle` (the Finder, with "Put Back", needs a GUI session) or
    `trashItem` (simple, "Put Back" not reliable)?
20. Man pages: the agent used the secondary copy `keith.github.io/xcode-man-pages`. The version of macOS of this copy
    is not known. Check the facts in section 6 with `man` on a real Mac.

---

## Proposed rules

Only locations with a C path **and** a clear group are in this list. A rule id has lower case letters and dashes.
Each rule needs `source` and a note in the `internal/rules/pack/` format. The `running` lists are NC and must be
checked on a real Mac (section 7: names are cut at 16 bytes). The entries that use `~` need a macOS home folder in
`internal/env`. Locations with an NC fact are **not** here.

### Rules for the pack (safe)

| Rule id | Path on macOS | Group | Source URL |
|---|---|---|---|
| `npm-cache` | `~/.npm` | safe | https://docs.npmjs.com/cli/v10/using-npm/config |
| `pip-cache` | `~/Library/Caches/pip` | safe | https://pip.pypa.io/en/stable/topics/caching/ |
| `uv-cache` | `~/.cache/uv` | safe (`links: true`) | https://docs.astral.sh/uv/concepts/cache/ |
| `bun-cache` | `~/.bun/install/cache` | safe (`links: true`) | https://bun.sh/docs/install/cache |
| `cargo-registry-src` | `~/.cargo/registry/src` | safe | https://doc.rust-lang.org/cargo/guide/cargo-home.html |
| `cargo-git-checkouts` | `~/.cargo/git/checkouts` | safe | https://doc.rust-lang.org/cargo/guide/cargo-home.html |
| `go-build-cache` | `~/Library/Caches/go-build` | safe | https://pkg.go.dev/cmd/go |
| `nuget-global-packages` | `~/.nuget/packages` | safe (`packages: true`) | https://learn.microsoft.com/en-us/nuget/consume-packages/managing-the-global-packages-and-cache-folders |
| `nuget-http-cache` | `~/.local/share/NuGet/v3-cache` | safe | https://learn.microsoft.com/en-us/nuget/consume-packages/managing-the-global-packages-and-cache-folders |
| `nuget-plugins-cache` | `~/.local/share/NuGet/plugins-cache` | safe | https://learn.microsoft.com/en-us/nuget/consume-packages/managing-the-global-packages-and-cache-folders |
| `gradle-caches` | `~/.gradle/caches` | safe (`packages: true`) | https://docs.gradle.org/current/userguide/directory_layout.html |
| `playwright-browsers` | `~/Library/Caches/ms-playwright` | safe | https://playwright.dev/docs/browsers |
| `puppeteer-browsers` | `~/.cache/puppeteer` | safe | https://pptr.dev/guides/configuration |
| `ccache-library` | `~/Library/Caches/ccache` | safe | https://ccache.dev/manual/latest.html |
| `ccache-home` | `~/.ccache` | safe | https://ccache.dev/manual/latest.html |
| `sccache-cache` | `~/Library/Caches/Mozilla.sccache` | safe | https://github.com/mozilla/sccache/blob/main/docs/Local.md |
| `homebrew-download-cache` | `~/Library/Caches/Homebrew` | safe | https://docs.brew.sh/Manpage |
| `cocoapods-cache` | `~/Library/Caches/CocoaPods` | safe | https://raw.githubusercontent.com/CocoaPods/CocoaPods/master/lib/cocoapods/config.rb |
| `carthage-cache` | `~/Library/Caches/org.carthage.CarthageKit` | safe | https://raw.githubusercontent.com/Carthage/Carthage/master/Source/CarthageKit/Constants.swift |
| `xcode-derived-data` | `~/Library/Developer/Xcode/DerivedData` | safe | https://help.apple.com/xcode/mac/current/en.lproj/deva52afe8a4.html |
| `electron-download-cache` | `~/Library/Caches/electron` | safe | https://www.electronjs.org/docs/latest/tutorial/installation |
| `huggingface-xet-cache` | `~/.cache/huggingface/xet` | safe | https://huggingface.co/docs/huggingface_hub/guides/manage-cache |
| `claude-shell-snapshots` | `~/.claude/shell-snapshots` | safe (`running: claude`) | https://code.claude.com/docs/en/claude-directory |
| `claude-legacy-todos` | `~/.claude/todos` | safe | https://code.claude.com/docs/en/claude-directory |
| `claude-legacy-statsig` | `~/.claude/statsig` | safe | https://code.claude.com/docs/en/claude-directory |
| `claude-legacy-logs` | `~/.claude/logs` | safe | https://code.claude.com/docs/en/claude-directory |
| `claude-legacy-image-cache` | `~/.claude/image-cache` | safe | https://code.claude.com/docs/en/claude-directory |

Notes for the owner on this table.

- `ccache` has two paths. ccache uses `~/.ccache` first if it exists. Then `$XDG_CACHE_HOME/ccache`. Then
  `~/Library/Caches/ccache`. The scan must handle `XDG_CACHE_HOME` too.
- `uv-cache` also depends on `XDG_CACHE_HOME`. The scan must read the variable.
- `huggingface-xet-cache` follows `HF_XET_CACHE`. The default is under `~/.cache/huggingface`.
- `nuget-*`, `gradle-caches`: use `packages: true` (see `DESIGN.md` section 6).
- `homebrew-download-cache`: `brew cleanup` is the official way. A move to the Trash of a large cache can be slow.
- `xcode-derived-data`: `running: [Xcode, xcodebuild]` (NC). Apple staff say: quit Xcode first.

### Rules for the pack (review)

| Rule id | Path on macOS | Group | Source URL |
|---|---|---|---|
| `poetry-virtualenvs` | `~/Library/Caches/pypoetry/virtualenvs` | review (review-only folder) | https://python-poetry.org/docs/configuration/ |
| `cargo-registry-cache` | `~/.cargo/registry/cache` | review | https://doc.rust-lang.org/cargo/guide/cargo-home.html |
| `cargo-registry-index` | `~/.cargo/registry/index` | review | https://doc.rust-lang.org/cargo/guide/cargo-home.html |
| `cargo-git-db` | `~/.cargo/git/db` | review | https://doc.rust-lang.org/cargo/guide/cargo-home.html |
| `go-module-cache` | `~/go/pkg/mod` | review | https://pkg.go.dev/cmd/go |
| `maven-local-repository` | `~/.m2/repository` | review (`packages: true`) | https://maven.apache.org/settings.html |
| `gradle-wrapper-dists` | `~/.gradle/wrapper/dists` | review | https://docs.gradle.org/current/userguide/directory_layout.html |
| `gradle-daemon` | `~/.gradle/daemon` | review | https://docs.gradle.org/current/userguide/directory_layout.html |
| `gradle-jdks` | `~/.gradle/jdks` | review | https://docs.gradle.org/current/userguide/directory_layout.html |
| `homebrew-logs` | `~/Library/Logs/Homebrew` | review | https://docs.brew.sh/Manpage |
| `jetbrains-system` | `~/Library/Caches/JetBrains/*` | review | https://www.jetbrains.com/help/idea/directories-used-by-the-ide-to-store-settings-caches-plugins-and-logs.html |
| `jetbrains-logs` | `~/Library/Logs/JetBrains/*` | review | https://www.jetbrains.com/help/idea/directories-used-by-the-ide-to-store-settings-caches-plugins-and-logs.html |
| `android-avd` | `~/.android/avd` | review | https://developer.android.com/studio/command-line/variables |
| `huggingface-hub-cache` | `~/.cache/huggingface/hub` | review | https://huggingface.co/docs/huggingface_hub/guides/manage-cache |
| `ollama-models` | `~/.ollama/models` | review | https://docs.ollama.com/faq |
| `ollama-logs` | `~/.ollama/logs` | review | https://docs.ollama.com/troubleshooting |
| `whisper-models` | `~/.cache/whisper` | review | https://raw.githubusercontent.com/openai/whisper/main/whisper/__init__.py |
| `claude-session-transcripts` | `~/.claude/projects/*` (the session files, not `memory`) | review | https://code.claude.com/docs/en/claude-directory |
| `claude-file-history` | `~/.claude/file-history` | review | https://code.claude.com/docs/en/claude-directory |
| `claude-plans` | `~/.claude/plans` | review | https://code.claude.com/docs/en/claude-directory |
| `claude-debug-logs` | `~/.claude/debug` | review | https://code.claude.com/docs/en/claude-directory |
| `claude-paste-cache` | `~/.claude/paste-cache` | review | https://code.claude.com/docs/en/claude-directory |
| `claude-temp` | `/private/tmp/claude-*` | review (needs an explicit exception for the path outside the home folder) | https://code.claude.com/docs/en/claude-directory |

The row `claude-session-transcripts` is a shape, not a final path. The `projects/<project>` folder holds both
sessions and `memory`. The rule must target the `.jsonl` files and sub-folders, never `memory`. A rule matches folders
only, so a project detector or a special rule is needed. This is a design question, not a research question.

### Entries for `internal/protect` (protected)

| Entry | Path on macOS | Source URL |
|---|---|---|
| Homebrew Cellar | `/opt/homebrew/Cellar` and `/usr/local/Cellar` | https://docs.brew.sh/Manpage |
| Cargo `bin` | `~/.cargo/bin` | https://doc.rust-lang.org/cargo/guide/cargo-home.html |
| Go `bin` | `~/go/bin` | https://pkg.go.dev/cmd/go |
| uv Python and tools | `~/.local/share/uv` | https://docs.astral.sh/uv/reference/storage/ |
| Docker Desktop disk | `~/Library/Containers/com.docker.docker` | https://docs.docker.com/desktop/troubleshoot-and-support/faqs/macfaqs/ |
| JetBrains config and plugins | `~/Library/Application Support/JetBrains` | https://www.jetbrains.com/help/idea/directories-used-by-the-ide-to-store-settings-caches-plugins-and-logs.html |
| VS Code user data | `~/Library/Application Support/Code/User` | https://code.visualstudio.com/docs/editor/settings |
| App containers | `~/Library/Containers` | https://developer.apple.com/library/archive/documentation/FileManagement/Conceptual/FileSystemProgrammingGuide/MacOSXDirectories/MacOSXDirectories.html |
| Chrome profile tree | `~/Library/Application Support/Google/Chrome` | https://chromium.googlesource.com/chromium/src/+/main/docs/user_data_dir.md |
| Claude Code state | `~/.claude.json`, `~/.claude/.credentials.json`, `~/.claude/projects/*/memory` | https://code.claude.com/docs/en/claude-directory |
| Codex | `~/.codex/config.toml`, `~/.codex/auth.json` | https://learn.chatgpt.com/docs/config-file/config-advanced |
| Gemini | `~/.gemini/settings.json` | https://raw.githubusercontent.com/google-gemini/gemini-cli/main/docs/cli/settings.md |
| `~/Library` itself, `~/Library/Caches` itself, `~/Library/Application Support` itself, `/var/folders`, `/Applications`, `/System`, `/Users` | the folder, not its children | Apple FS guide (above) and `DESIGN.md` section 3 |

### Not proposed yet (one fact is NC)

- Chrome, Edge, Brave `Cache` in `~/Library/Caches/...`: the regenerable fact is NC.
- Electron app caches (`Cache`, `GPUCache`): the macOS place and the meaning are NC.
- `$TMPDIR` and `/var/folders/.../T`: the path is not fixed, and the clean rule is a design choice.
- SwiftPM, node-gyp, Yarn classic, conda, Xcode `Archives`, `iOS DeviceSupport`, `CoreSimulator`: a path or an advice is NC.
- Firefox, Safari, large apps, crash reports, Saved Application State, Quick Look, Mail downloads, `.DS_Store`.
- iOS backups: the path is C, the group needs a decision of the owner.
- The Trash: no rule. The code in `internal/recycle` must be tested on a real Mac.
