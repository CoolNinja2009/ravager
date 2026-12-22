# Ravager research

Date: 2026-12-18. This document lists the facts behind the rule pack of Ravager and the licenses of other tools.

## How to read this document

- **C** = confirmed. The agent saw the fact in a primary source (official documents, the source code or the license
  file of the tool). The source key points to the URL list at the end of each section.
- **NC** = not confirmed. The fact comes from memory, from a forum, from a blog, or from the content of this PC.
  Do not put an NC path in the rule pack until a person checks it.
- **PC** = the folder exists on the development PC (a read-only existence check, 2026-12-18). This proves that the
  name is real. It does not prove what the folder holds.
- Paths use `%LOCALAPPDATA%`, `%APPDATA%`, `%USERPROFILE%`, `%PROGRAMDATA%` and `%TEMP%`. `~` means `%USERPROFILE%`.
- Groups: **safe**, **review**, **protected** (see `DESIGN.md`, section 3). A model never makes an item safe.
- This document is not legal advice. Ask a lawyer before the owner decides the license of Ravager.
- The page fetcher gave short answers for some pages. Where the text says "the page does not state this", the fact
  stays NC.

---

## 1. Licenses of other tools

### 1.1 Summary

| Tool | License | License file | Rule or detection data |
|---|---|---|---|
| BleachBit | GPL-3.0 (C: `COPYING` is GPL v3, 29 June 2007) | `COPYING` in the root of the repository [L1] | CleanerML: XML files in `cleaners/` of the main repository [L2] |
| CleanerML repository | GPL-3.0-or-later (C: README) [L3] | `COPYING` [L3] | XML cleaners (`release/*.xml`) with a header that you must keep [L3] |
| winapp2.ini (MoscaDotTo/Winapp2) | CC BY-SA 4.0 (C) [L4] | `License.md` [L4] | One INI file: entries with `Detect`, `DetectFile`, `FileKeyN`, `RegKeyN` [L5] |
| kondo | MIT (C) [L6] | `LICENSE` in the root [L6] | Rust constants in `kondo-lib/src/lib.rs` [L7] |
| npkill | MIT (C: "Copyright (c) 2025 ... García Gallardo and ... Torres Gómez") [L8] | `LICENSE` in the root [L8] | TypeScript profiles (node targets). The profile file was not read: NC [L9] |
| Czkawka | MIT for the code outside the Cargo libraries and for `czkawka_core` (C). Krokiet: GPL-3.0-only. Cedinia: GPL-3.0-only. Images and audio: CC BY 4.0 [L10] | `LICENSE_MIT_EVERYTHING_OUTSIDE_ANY_CARGO_APP_LIBRARY`, `LICENSE_CC_BY_4_ICONS` in the root [L10][L11] | No rule file. The scans are code (duplicates, empty folders, temporary files, and others) |
| Bulk Crap Uninstaller | Apache-2.0 (C) [L12] | `Licence.txt`, `NOTICE` [L12][L13] | No data file for leftovers was found. The README names "premade lists" for the uninstallers only (C) [L12] |

Notes:

- The task text said "Creative Commons NonCommercial". The license of winapp2.ini is **BY-SA 4.0**, not NC (C). The page
  for the repository does not mention NonCommercial. The agent did not check the older versions of the file: NC.
- The format of CleanerML (elements such as `<action command="delete" search="glob" path="...">` and `<running>`) is from
  memory. NC. The agent did not read a CleanerML file (the `nvidia.xml` address gave HTTP 404).
- The `cleaners/` folder of BleachBit has files such as `claude.xml`, `chatgpt.xml`, `chromium.xml`,
  `android_studio.xml` (C: folder listing [L2]). These are GPL. Use them only as a list of ideas.
- Czkawka: the root page names the Krokiet and Cedinia licenses (C). The agent did not find where the GPL text of
  these two parts is stored: NC.

### 1.2 Can Ravager use the rule data?

Ravager had no license on the date of this note. Since 2026-12-22 it has the MIT License. The answers are conservative.

| Source | (a) Bundle the data as it is | (b) Convert it into the Ravager format and ship it | (c) Read it only as an idea source |
|---|---|---|---|
| BleachBit and CleanerML (GPL-3.0) | **No.** The pack would be a GPL work. A closed or permissive Ravager would break the license. | **No.** A converted pack is an adaptation of GPL data. Treat it as a GPL work, with the same risk. | **Yes.** Read the list of locations, then check each path in a primary source (vendor documents or a test on a PC). Do not copy names, comments, text or the order of the files. |
| winapp2.ini (CC BY-SA 4.0) | **Only with the license duties:** credit, a link to the license, a note of changes, and the same license (BY-SA) for the data. The data stays BY-SA. Not good for a closed pack. | **Same duties.** A converted pack is "adapted material". It must be BY-SA 4.0. The owner can keep this pack as a separate BY-SA file (a user-installed add-on), not embedded in the program. Not recommended. | **Yes.** Paths and facts are not the same thing as the selection and the text of the file. Check each path in a primary source. |
| kondo (MIT) | **Yes.** Keep the copyright notice and the MIT text in the Ravager notices file. | **Yes.** Same duty. | **Yes.** |
| npkill (MIT) | **Yes** (with the notice). | **Yes** (with the notice). | **Yes.** |
| Czkawka (MIT for core and CLI) | **Yes** (with the notice). It has no rule data to bundle. | **Yes** (with the notice). | **Yes.** Do not read the Krokiet or Cedinia code (GPL-3.0-only). |
| Bulk Crap Uninstaller (Apache-2.0) | **Yes**, with the license text and the NOTICE file. It has no rule data to bundle: NC. | **Yes**, with the notice and a note of changes. | **Yes.** |

The safest plan for Ravager is: **(c) for BleachBit and winapp2.ini, and (a) or (b) for the MIT and Apache tools.**
Write each rule from a primary source. Put the source URL in the `note` of the rule. The rule pack of Ravager is then
the own work of the owner.

A fact such as "NVIDIA keeps a shader cache in this folder" is a fact about the world. The same fact written by
another project is not a reason to copy the structure of that project. This is a common view. It is not legal advice.

### 1.3 kondo: project markers and artifact folders

Source: the source file `kondo-lib/src/lib.rs` [L7]. The fetcher returned a summary of the file. Check each row
against the source before the owner copies it into the pack.

| Project type | Marker file | Artifact folders |
|---|---|---|
| Cargo | `Cargo.toml` | `target`, `.xwin-cache` |
| Node | `package.json` | `node_modules`, `.angular` |
| Node (React Native) | `package.json` and an `ios` or `android` folder | `node_modules`, `android/build`, `android/.gradle`, `ios/build`, `ios/DerivedData`, `ios/Pods`, `.expo`, `.metro` |
| Unity | `Assembly-CSharp.csproj` (also a `.csproj` or `.fsproj` that has this name) | `Library`, `Temp`, `Obj`, `Logs`, `MemoryCaptures`, `Build`, `Builds` |
| Stack | `stack.yaml` | `.stack-work` |
| Cabal | `cabal.project` | `dist-newstyle` |
| SBT | `build.sbt` | `target`, `project/target` |
| Maven | `pom.xml` | `target` |
| Gradle | `build.gradle`, `build.gradle.kts` | `build`, `.gradle` |
| CMake | `CMakeLists.txt` | `build`, `cmake-build-debug`, `cmake-build-release` |
| Unreal | `*.uproject` | `Binaries`, `Build`, `Saved`, `DerivedDataCache`, `Intermediate` |
| Jupyter | `*.ipynb` | `.ipynb_checkpoints` |
| Python | `*.py` | `.mypy_cache`, `.nox`, `.pytest_cache`, `.ruff_cache`, `.tox`, `__pycache__`, `__pypackages__` |
| Pixi | `pixi.toml` | `.pixi` |
| Composer | `composer.json` | `vendor` |
| Pub (Dart, Flutter) | `pubspec.yaml` | `build`, `.dart_tool`, `linux/flutter/ephemeral`, `windows/flutter/ephemeral` |
| Elixir | `mix.exs` | `_build`, `.elixir-tools`, `.elixir_ls`, `.lexical` |
| Swift | `Package.swift` | `.build`, `.swiftpm` |
| Zig | `build.zig` | `zig-cache`, `.zig-cache`, `zig-out` |
| Godot 4.x | `project.godot` (also a `.csproj` or `.fsproj` that has this name) | `.godot` |
| .NET | `*.csproj`, `*.fsproj` | `bin`, `obj` |
| Turborepo | `turbo.json` | `.turbo` |
| Terraform | `.terraform.lock.hcl` | `.terraform` |
| CocoaPods | `Podfile` | `Pods` |

Notes for the Ravager rule pack:

- A wildcard marker (`*.py`, `*.ipynb`) is weak. One loose script makes a "Python project". Ravager must require a stronger
  marker (for example `pyproject.toml`) or the group stays `review`.
- Some folders hold user data: Unity `Build` and `Builds` (finished builds), Unreal `Saved` (saves, config, logs),
  Unity `Logs`. Use `review` for these.
- `vendor` (Composer) is regenerable. A Go `vendor` folder is committed on purpose and is not in this list.
- `bin` and `obj` of .NET are regenerable. A `bin` folder in another kind of project can hold scripts. Only the marker
  makes the match valid.
- Gradle `build` and CMake `build` are common names. A `build` folder without the marker is not a candidate.

### Sources for section 1

- [L1] https://raw.githubusercontent.com/bleachbit/bleachbit/master/COPYING
- [L2] https://github.com/bleachbit/bleachbit/tree/master/cleaners
- [L3] https://github.com/bleachbit/cleanerml
- [L4] https://raw.githubusercontent.com/MoscaDotTo/Winapp2/master/License.md and https://github.com/MoscaDotTo/Winapp2
- [L5] https://raw.githubusercontent.com/MoscaDotTo/Winapp2/master/CONTRIBUTING.md
- [L6] https://github.com/tbillington/kondo
- [L7] https://raw.githubusercontent.com/tbillington/kondo/master/kondo-lib/src/lib.rs
- [L8] https://raw.githubusercontent.com/voidcosmos/npkill/main/LICENSE
- [L9] https://github.com/voidcosmos/npkill
- [L10] https://github.com/qarmin/czkawka and https://raw.githubusercontent.com/qarmin/czkawka/master/czkawka_core/Cargo.toml
- [L11] https://raw.githubusercontent.com/qarmin/czkawka/master/LICENSE_MIT_EVERYTHING_OUTSIDE_ANY_CARGO_APP_LIBRARY
- [L12] https://github.com/Klocman/Bulk-Crap-Uninstaller
- [L13] https://raw.githubusercontent.com/Klocman/Bulk-Crap-Uninstaller/master/Licence.txt

---

## 2. Shader cache locations on Windows

All of these caches are regenerable. The cost is a short stutter or a long first start, as the app makes the
shaders again. A running game or app can hold the files open. Ravager must not clean while the process runs.

| # | Item | Path | Must not run during clean | Regenerable | Status | Source |
|---|---|---|---|---|---|---|
| 1 | Windows DirectX shader cache (D3DSCache) | `%LOCALAPPDATA%\D3DSCache` (PC) | Any game or app that uses Direct3D | Yes. The apps make it again. Short stutter. | Path NC (secondary). The Microsoft DirectX spec names the component "D3DSCache": C | [S1][S2] |
| 2 | NVIDIA DirectX cache | `%LOCALAPPDATA%\NVIDIA\DXCache` (PC) | Games, NVIDIA App, apps that use the GPU. Process names NC. | Yes | NC (forum posts) | [S3][S4] |
| 3 | NVIDIA OpenGL and Vulkan cache | `%LOCALAPPDATA%\NVIDIA\GLCache` (PC) | Same as item 2 | Yes | NC | [S3][S4] |
| 4 | NVIDIA cache in LocalLow (driver 545 and newer, per a forum post) | `%USERPROFILE%\AppData\LocalLow\NVIDIA\PerDriverVersion\DXCache` (not on PC) | Same as item 2 | Yes | NC (NVIDIA forum, one post) | [S3][S5] |
| 5 | NVIDIA legacy cache `NV_Cache` | `%PROGRAMDATA%\NVIDIA Corporation\NV_Cache` (not on PC). Needs admin to delete. | Same as item 2 | Yes | NC | [S3] |
| 6 | NVIDIA Linux cache (for the comparison only) | `__GL_SHADER_DISK_CACHE_PATH`, default `$XDG_CACHE_HOME/nvidia/GLCache` | - | Yes | C for Linux. No Windows statement. | [S6] |
| 7 | AMD DirectX 11 cache | `%LOCALAPPDATA%\AMD\DxCache` (PC) | Games, `RadeonSoftware.exe` (name NC) | Yes. One forum user reports slower loads after the delete. | NC (AMD community posts) | [S7] |
| 8 | AMD DirectX 12 cache | `%LOCALAPPDATA%\AMD\DxcCache` (PC). An AMD post says it exists since driver 22.3.1. | Same as item 7 | Yes | NC | [S7] |
| 9 | AMD OpenGL cache | `%LOCALAPPDATA%\AMD\GLCache` (the name `OglCache` also appears in posts) | Same as item 7 | Yes | NC | [S7] |
| 10 | AMD Vulkan cache | `%LOCALAPPDATA%\AMD\VkCache` | Same as item 7 | Yes | NC. Some drivers do not make this folder. | [S7] |
| 11 | Intel shader cache | `%LOCALAPPDATA%\Intel\ShaderCache` (not on PC) | Games | Yes | NC (memory only, no source found) | - |
| 12 | Steam shader cache | `<Steam library>\steamapps\shadercache\<appid>` | `steam.exe` and the game of that `appid` | Yes. Steam or the game makes it again. Cost: a long first start (NC). | NC | - |
| 13 | Unreal Engine 5.4 and newer, Derived Data Cache | `%PROGRAMDATA%\Epic\Zen\Data` (not on PC). Variable `UE-LocalDataCachePath` changes it. | `UnrealEditor.exe`, the Epic launcher, UGS, Visual Studio | Yes. "Content stored in the DDC is disposable". Cost: a long rebuild of derived data. | **C** | [S8] |
| 14 | Unreal Engine 5.3 and older | `DerivedDataCache` in the engine install folder, and `DerivedDataCache` in the project folder | `UnrealEditor.exe` | Yes. Long rebuild. | C for the engine folder [S8]. The project folder: NC (kondo lists it as an artifact [L7]) | [S8][L7] |
| 15 | Unity project cache | `<project>\Library` and `<project>\Temp` (kondo markers: `Assembly-CSharp.csproj`) | `Unity.exe`, Unity Hub | Yes. Cost: a long re-import of assets. | C that kondo lists them [L7]. The re-import cost: NC | [L7] |
| 16 | Unity package and asset caches | `%LOCALAPPDATA%\Unity\cache` (not on PC) | Unity Editor, Unity Hub | Yes (downloads) | NC | - |
| 17 | Godot shader cache | in the project user data under `%APPDATA%\Godot\app_userdata\<project>\shader_cache` | Godot editor or game | Yes | NC | - |
| 18 | Chromium and Electron GPU shader caches | `GPUCache`, `GrShaderCache`, `ShaderCache`, `DawnCache`, `DawnGraphiteCache`, `DawnWebGPUCache` inside a browser or app profile (see section 5) | The browser or app | Yes | Names on PC (VS Code folder). Meaning: NC. | - |

Group: all items are `safe` when the process list is empty. Items 13 to 16 are `review` when the age is less than 7 days
(the user probably works on the project now). Items 5 and 11 are `safe` but need admin or need a NC check first.

Notes:

- The Microsoft Storage settings and the Disk Cleanup tool list "DirectX Shader Cache" (secondary sources [S2]). Ravager can
  use this as the argument "Windows itself offers to clean this".
- The path in the NVIDIA driver changed between versions. A forum post says the folders moved for driver 571.86 and
  newer [S3]. The agent found no NVIDIA page for Windows. Use all listed paths and test with the real PC.
- An AMD post names the `C:\.cache\AMD\DxcCache` folder. The agent did not confirm this: NC. Do not use it.

### Sources for section 2

- [S1] https://microsoft.github.io/DirectX-Specs/d3d/ShaderCache.html
- [S2] https://techcommunity.microsoft.com/t5/discussions/d3dscache-directory/m-p/3277626 and https://www.wisecleaner.com/think-tank/772-What-Is-DirectX-Shader-Cache-and-How-to-Clear-It.html
- [S3] https://github.com/Kkthnx/NvidiaShaderCleanup and https://www.avsim.com/forums/topic/664502-new-nvidia-57242-driver-question/
- [S4] https://windowsforum.com/news/nvidia-dxcache-using-too-much-disk-space-how-to-clear-shader-cache-safely.446181/
- [S5] https://forums.developer.nvidia.com/t/dxcache-issues-file-path/283472
- [S6] https://download.nvidia.com/XFree86/Linux-x86_64/570.133.07/README/openglenvvariables.html
- [S7] https://community.amd.com/t5/pc-drivers-software/missing-shader-cache-folders-since-23-3-2-rx-570/m-p/664336/highlight/true and https://community.amd.com/t5/drivers-software/oglcache-and-vkcache-folders-missing-on-23-3-2/m-p/595763
- [S8] https://dev.epicgames.com/documentation/en-us/unreal-engine/using-derived-data-cache-in-unreal-engine

---

## 3. Package manager and developer tool caches on Windows

Column "Regen cost": D = a download, B = a long rebuild, N = no loss of data but check the notes.

| # | Tool | Default path on Windows | How to show or change the path | Official clean command | Regenerable and cost | Group | Status | Source |
|---|---|---|---|---|---|---|---|---|
| 1 | npm | `%LOCALAPPDATA%\npm-cache` (PC) | `npm config get cache`; config `cache` | `npm cache clean --force`. The docs say the cache is self-healing. `npm cache verify` removes unneeded data. | Yes. D. | safe | **C** | [P1] |
| 2 | pnpm store | Not on the pnpm pages. Memory: `%LOCALAPPDATA%\pnpm\store\v<N>`. A project on another drive can use a store at the root of that drive. | `pnpm store path` | `pnpm store prune`: removes packages that no project uses. Also the metadata cache. | Yes. D. Projects use hard links, so the installed `node_modules` stay valid. | safe (only through `prune`). Review for a whole-store delete. | Command **C**. Path NC. | [P2] |
| 3 | Yarn classic | Not on the page. Memory: `%LOCALAPPDATA%\Yarn\Cache`. | `yarn cache dir`; `YARN_CACHE_FOLDER`; `cache-folder` | `yarn cache clean [module]` | Yes. D. | safe | Commands **C**. Path NC. | [P3] |
| 4 | Yarn Berry (global) | `%LOCALAPPDATA%\Yarn\zpm` (docs for `globalFolder`). Older Berry versions: `%LOCALAPPDATA%\Yarn\Berry` (NC). | `yarn config get globalFolder`; `enableGlobalCache` (default true) | No command found: NC | Yes. D. | safe | **C** for `zpm`. | [P4] |
| 5 | Yarn Berry (project) | `<project>\.yarn\cache`. Only used when `enableGlobalCache` is false. | `cacheFolder` | - | **A project can commit this folder (zero-install).** Do not touch tracked files. | protected if git tracks it. Else review. | C (default value) | [P4] |
| 6 | bun | `%USERPROFILE%\.bun\install\cache` (PC) | `BUN_INSTALL_CACHE_DIR`; `bunfig.toml` `[install.cache] dir` | `bun pm cache rm` (NC: not on the page) | Yes. D. Bun uses hard links in `node_modules`. | safe | Path **C** (as `~/.bun/install/cache`). Command NC. | [P5] |
| 7 | pip | `%LOCALAPPDATA%\pip\Cache` (PC) | `pip cache dir` | `pip cache purge` (wheel and HTTP caches) | Yes. D, or B for wheels that pip built from source. | safe | **C** | [P6] |
| 8 | uv | `%LOCALAPPDATA%\uv\cache` (PC) | `uv cache dir`; `UV_CACHE_DIR` | `uv cache clean` (all) or `uv cache prune` (unused entries and centralized project environments) | Yes. D. | safe | **C** | [P7] |
| 9 | uv Python and tools | `UV_PYTHON_INSTALL_DIR` and tool folders. The page does not state the default. | `uv python dir`; `uv tool dir` (NC) | - | Python builds and installed tools are not a cache. | protected | NC | [P7] |
| 10 | Poetry cache | `%LOCALAPPDATA%\pypoetry\Cache` | `poetry config cache-dir`; `POETRY_CACHE_DIR` | `poetry cache clear` (NC: not on the page) | Yes for the download part. D. | safe for `Cache\artifacts` and `Cache\cache` (names NC) | Path **C** | [P8] |
| 11 | Poetry virtual environments | `{cache-dir}\virtualenvs` = `%LOCALAPPDATA%\pypoetry\Cache\virtualenvs` | `poetry config virtualenvs.path` | `poetry env remove` | **A virtual environment lives inside the cache folder.** A delete of the cache folder removes the environments of the projects. Rebuild is possible from `poetry.lock`, but it costs time. | review | **C** | [P8] |
| 12 | conda packages | `<conda root>\pkgs` or `%USERPROFILE%\.conda\pkgs` (memory) | `conda config --show pkgs_dirs` | `conda clean --all` (NC: the page did not list it) | Yes. D. Environments hard-link to `pkgs`. | safe through `conda clean` only. Review for a manual delete. | NC. The docs page gives no default. | [P9] |
| 13 | conda environments | `%USERPROFILE%\.conda\envs` (memory) | `conda config --show envs_dirs` | `conda env remove` | **Not regenerable without an environment file.** | review | NC | [P9] |
| 14 | cargo: `registry\cache` | `%USERPROFILE%\.cargo\registry\cache` (PC for `registry`). `CARGO_HOME` changes the base. | `echo %CARGO_HOME%` (the default `%USERPROFILE%\.cargo` is NC on the page) | `cargo-cache` crate (the Cargo docs name it). No built-in command for the folder. | Yes. D. Needed for offline builds. | review (needs a network to restore) | **C** (layout) | [P10] |
| 15 | cargo: `registry\src` | `%USERPROFILE%\.cargo\registry\src` | - | - | Yes. Unpacked from `registry\cache`. Cost: a fast unpack. | safe | **C** ("unpacked into registry/src") | [P10] |
| 16 | cargo: `registry\index` | `%USERPROFILE%\.cargo\registry\index` | - | - | Yes. D. The Cargo CI advice caches it. | review | **C** | [P10] |
| 17 | cargo: `git\checkouts` and `git\db` | `%USERPROFILE%\.cargo\git\checkouts`, `...\git\db` | - | - | `checkouts`: yes, from `db`. `db`: yes, from the network. | `checkouts`: safe. `db`: review. | **C** | [P10] |
| 18 | cargo: `bin`, `.crates.toml`, `.crates2.json`, `config.toml`, `credentials.toml` | `%USERPROFILE%\.cargo\...` | - | - | `bin` holds installed programs (`cargo install`, `rustup`). The Cargo docs say so. `credentials.toml`: NC. | protected | **C** for `bin` and the `.crates*` files. `credentials.toml` NC. | [P10] |
| 19 | Go build cache | `%LOCALAPPDATA%\go-build` (PC). The docs say: "a subdirectory named go-build in the standard user cache directory". | `go env GOCACHE` | `go clean -cache` (`-testcache`, `-fuzzcache` also exist) | Yes. B (a rebuild). | safe | **C** | [P11] |
| 20 | Go module cache | `%USERPROFILE%\go\pkg\mod` (PC) = `GOPATH\pkg\mod`. `GOPATH` defaults to `%USERPROFILE%\go`. | `go env GOMODCACHE` | `go clean -modcache` | Yes. D. **The folders are read-only by default.** Only `-modcacherw` makes them writable. `go clean -modcache` works in both cases. | safe, with the action "run `go clean -modcache`" | **C** | [P11][P12] |
| 21 | Go installed tools | `%USERPROFILE%\go\bin` (`GOBIN`) | `go env GOBIN GOPATH` | - | Installed programs. | protected | **C** (the `go install` text) | [P11] |
| 22 | NuGet global-packages | `%USERPROFILE%\.nuget\packages` (not on PC) | `dotnet nuget locals global-packages --list`; `NUGET_PACKAGES` | `dotnet nuget locals global-packages --clear` | Yes. D, at the next restore. The docs say a tool must delete `.nupkg.metadata` first. Close Visual Studio first. | safe | **C** | [P13] |
| 23 | NuGet http-cache | `%LOCALAPPDATA%\NuGet\v3-cache` (PC) | `NUGET_HTTP_CACHE_PATH` | `dotnet nuget locals http-cache --clear` | Yes. D. | safe | **C** | [P13] |
| 24 | NuGet temp and plugins | `%TEMP%\NuGetScratch` (PC), `%LOCALAPPDATA%\NuGet\plugins-cache` | `NUGET_SCRATCH`, `NUGET_PLUGINS_CACHE_PATH` | `dotnet nuget locals temp --clear`, `... plugins-cache --clear` | Yes. The temp folder holds the locks that NuGet uses. Do not clean while a restore runs. | safe | **C** | [P13] |
| 25 | Gradle `caches` | `%USERPROFILE%\.gradle\caches` (PC). `GRADLE_USER_HOME` changes the base. | `echo %GRADLE_USER_HOME%` | No clean command for the folder. Gradle "creates, uses, and cleans them automatically" (C). | Yes. D, plus a slow first build. | safe (age over 30 days: NC rule of thumb) | **C** | [P14] |
| 26 | Gradle `wrapper\dists` | `%USERPROFILE%\.gradle\wrapper\dists` | - | Gradle deletes the distributions that it no longer uses (C) | Yes. D (large). | review | **C** | [P14] |
| 27 | Gradle `daemon` logs | `%USERPROFILE%\.gradle\daemon` | - | Gradle deletes logs older than 14 days (C) | Logs. The registry of running daemons is here. | review (stop the daemon first with `gradle --stop`) | **C** | [P14] |
| 28 | Gradle `jdks` | `%USERPROFILE%\.gradle\jdks` | - | - | Toolchain JDKs. D. | review | C (listed). Safety: NC | [P14] |
| 29 | Gradle project `.gradle` and `build` | `<project>\.gradle`, `<project>\build` | - | `gradle clean` (NC) | Yes. B. | safe (project detector) | **C** (docs) and [L7] | [P14] |
| 30 | Maven local repository | `%USERPROFILE%\.m2\repository` (not on PC) | `settings.xml` `<localRepository>` | No built-in clean command. (`mvn dependency:purge-local-repository` is a plugin goal: NC.) | Remote artifacts: yes, D. **Artifacts that the user installed with `mvn install` are not regenerable.** | review | **C** (path) | [P15] |
| 31 | Docker Desktop | The WSL 2 disk image (`docker_data.vhdx`, `ext4.vhdx`). The docs page does not state the path. `%LOCALAPPDATA%\Docker` on PC has only `log` and `install-log.txt`. | Docker Desktop settings (resources) | `docker system prune`, `docker builder prune` (NC: not on the page) | Images and volumes can hold data that is not regenerable. | **protected** (do not touch any `*.vhdx`). Only advise the commands. | Path NC. The rule `*.vhdx` is in `DESIGN.md`. | [P16] |
| 32 | Visual Studio component cache | `%LOCALAPPDATA%\Microsoft\VisualStudio\<version>_<id>\ComponentModelCache` | - | Delete with Visual Studio closed (NC). The Microsoft page gave HTTP 404. | Yes. Fast. | safe (blocked by `devenv.exe`) | NC. On PC the folder `%LOCALAPPDATA%\Microsoft\VisualStudio` has `Packages` and `Roslyn` only. | - |
| 33 | `.vs` folder in a solution | `<solution>\.vs` | - | - | Yes. It holds user options, the index and the `.suo` file (NC). | review | NC | [L7] |
| 34 | VS Code caches | `%APPDATA%\Code\Cache`, `Code Cache`, `CachedData`, `GPUCache`, `DawnGraphiteCache`, `DawnWebGPUCache` (all on PC) | - | - | Yes. Cheap. | safe (blocked by `Code.exe`) | Names PC. Meaning NC. | [P17] |
| 35 | VS Code `CachedExtensionVSIXs` | `%APPDATA%\Code\CachedExtensionVSIXs` (PC) | - | - | Downloaded extension packages. D. | safe (blocked by `Code.exe`) | NC | - |
| 36 | VS Code `workspaceStorage` | `%APPDATA%\Code\User\workspaceStorage` (PC) | - | - | Per-workspace state (editor state, extension data, in some cases chat history). A folder for a deleted project is an orphan. | review | Path **C** for `%APPDATA%\Code\User`. The rest: NC. | [P17] |
| 37 | VS Code `Backups`, `User`, `Local Storage`, `Network` | `%APPDATA%\Code\Backups`, `...\User` | - | - | `Backups` holds unsaved files (hot exit): NC. `User` holds settings (C). | protected | `User` **C**. `Backups`: NC. | [P17] |
| 38 | JetBrains `system` (caches, local history) | `%LOCALAPPDATA%\JetBrains\<Product><version>` (not on PC) | `idea.system.path` | "Invalidate Caches" in the IDE. Old caches and logs are deleted after 180 days without updates (C). | Caches: yes (B). **Local history is in this folder.** | review | **C** | [P18] |
| 39 | JetBrains `log` | `%LOCALAPPDATA%\JetBrains\<Product><version>\log` | `idea.log.path` | - | Logs. | review | **C** | [P18] |
| 40 | JetBrains `config`, `plugins` | `%APPDATA%\JetBrains\<Product><version>` and `...\plugins` | `idea.config.path`, `idea.plugins.path` | "Delete Leftover IDE Directories" in the IDE (C) | Settings and plugins. Not regenerable. | protected for the folder of an installed version. Review for the folder of an old version. | **C** | [P18] |
| 41 | Android Gradle | as items 25 to 29 | - | - | - | as above | - | [P14] |
| 42 | Android AVD | `%USERPROFILE%\.android\avd` (memory) | `ANDROID_AVD_HOME` (memory) | AVD Manager | Not regenerable without the setup of the user. | review | NC | - |
| 43 | Android SDK | `%LOCALAPPDATA%\Android\Sdk` (memory) | `ANDROID_HOME` | SDK Manager | D (large system images). | review | NC | - |
| 44 | Playwright browsers | `%LOCALAPPDATA%\ms-playwright` (not on PC) | `PLAYWRIGHT_BROWSERS_PATH`. It does not change the path of Chrome and Edge (C). | `npx playwright uninstall` (`--all`). Playwright also removes old versions by itself (C). | Yes. D (large). | safe | **C** | [P19] |
| 45 | Puppeteer browsers | `%USERPROFILE%\.cache\puppeteer` (not on PC). The docs give `~/.cache/puppeteer`. | `cacheDirectory` in `.puppeteerrc` | `npx puppeteer browsers` (NC) | Yes. D. | safe | **C** (default). Windows form: inferred. | [P20] |
| 46 | Electron download cache | `%LOCALAPPDATA%\electron\Cache` (PC) | `ELECTRON_CACHE` (memory) | - | Yes. D. | safe | Existence on PC only. NC. | - |
| 47 | node-gyp | `%LOCALAPPDATA%\node-gyp\Cache` (not on PC) | - | - | Yes. D (headers). | safe | NC | - |
| 48 | vcpkg binary cache | `%LOCALAPPDATA%\vcpkg\archives` (PC). Order: `%VCPKG_DEFAULT_BINARY_CACHE%`, then `%LOCALAPPDATA%\vcpkg\archives`, then `%APPDATA%\vcpkg\archives`. | `VCPKG_DEFAULT_BINARY_CACHE` | - | Yes. B (rebuild from source). | review (a rebuild is long) | **C** | [P21] |
| 49 | vcpkg `downloads`, `buildtrees` | in the vcpkg root folder (`VCPKG_DOWNLOADS` for the downloads, NC) | - | `--clean-buildtrees-after-build` option (NC) | `buildtrees`: yes. `downloads`: yes (D). | `buildtrees`: safe. `downloads`: review. | NC | [P21] |
| 50 | ccache | `%USERPROFILE%\.ccache` if it exists, else `%LOCALAPPDATA%\ccache`. Old versions used `%APPDATA%\ccache`. Default size limit 5 GiB. | `CCACHE_DIR`; `ccache -s` (NC); `ccache -p` (NC) | `ccache -C` (clear all), `ccache -c` (clean up to the limits) | Yes. B. | safe (review above 5 GiB is not needed: ccache limits itself) | **C** | [P22] |
| 51 | sccache | `%LOCALAPPDATA%\Mozilla\sccache\cache` (memory) | `SCCACHE_DIR` | `sccache --stop-server` only stops the server (C). No clear command was found. | Yes. B. | safe (blocked by `sccache.exe`) | NC | [P23] |
| 52 | yt-dlp cache | `%USERPROFILE%\.cache\yt-dlp` (PC) | `--cache-dir` | `yt-dlp --rm-cache-dir` (memory) | Yes. Small. | safe | Existence PC. Rest NC. | - |

### Sources for section 3

- [P1] https://docs.npmjs.com/cli/v10/commands/npm-cache
- [P2] https://pnpm.io/cli/store
- [P3] https://classic.yarnpkg.com/en/docs/cli/cache
- [P4] https://yarnpkg.com/configuration/yarnrc
- [P5] https://bun.sh/docs/install/cache
- [P6] https://pip.pypa.io/en/stable/topics/caching/
- [P7] https://docs.astral.sh/uv/concepts/cache/
- [P8] https://python-poetry.org/docs/configuration/
- [P9] https://docs.conda.io/projects/conda/en/stable/configuration.html
- [P10] https://doc.rust-lang.org/cargo/guide/cargo-home.html
- [P11] https://pkg.go.dev/cmd/go
- [P12] https://go.dev/ref/mod (section on `-modcacherw`)
- [P13] https://learn.microsoft.com/en-us/nuget/consume-packages/managing-the-global-packages-and-cache-folders
- [P14] https://docs.gradle.org/current/userguide/directory_layout.html
- [P15] https://maven.apache.org/settings.html
- [P16] https://docs.docker.com/desktop/settings-and-maintenance/settings/
- [P17] https://code.visualstudio.com/docs/editor/settings
- [P18] https://www.jetbrains.com/help/idea/directories-used-by-the-ide-to-store-settings-caches-plugins-and-logs.html
- [P19] https://playwright.dev/docs/browsers
- [P20] https://pptr.dev/guides/configuration
- [P21] https://learn.microsoft.com/en-us/vcpkg/users/binarycaching
- [P22] https://ccache.dev/manual/latest.html
- [P23] https://github.com/mozilla/sccache

---

## 4. AI tool data on Windows

Rules for this section: session logs are `review`, never `safe`. Settings, memory and credentials are `protected`.
A downloaded model is `review`: the owner may not be able to download it again (a gated, private or removed model).

### 4.1 Model stores and caches

| # | Tool | Path | What it is | Group | Reason | Status | Source |
|---|---|---|---|---|---|---|---|
| 1 | Hugging Face hub cache | `%USERPROFILE%\.cache\huggingface\hub` (PC). `HF_HOME` or `HF_HUB_CACHE` changes it. | Downloaded models, datasets, spaces. Layout: `models--<org>--<name>\{blobs,refs,snapshots,trees,.no_exist}`. | review | A big download. A gated or private model can need a token to get it again. Use `hf cache rm`, not a manual delete. | **C** | [A1] |
| 2 | HF: a part of a model | `...\blobs\<hash>` and `...\snapshots\<rev>\<file>` | `snapshots` hold symlinks to `blobs`. On Windows without symlink rights, files are copied into `snapshots` and `blobs` is not used. A newer layout shares Xet blobs in `<CACHE_DIR>\blobs\<prefix>\<xet_hash>`. | protected as a part (Ravager never offers a single file) | A delete of one blob breaks the snapshot that links to it. A delete of a part breaks the model. Offer the whole repo folder or nothing. | **C** (layout and Windows limit). The "breaks" text is an inference. | [A1] |
| 3 | HF: incomplete downloads | `*.incomplete` files in `blobs` | Partial files of an interrupted download. | safe | `hf cache prune` removes them (C). | **C** | [A1] |
| 4 | HF: Xet cache | `%USERPROFILE%\.cache\huggingface\xet` (`HF_XET_CACHE`) | Upload shards and staging data. The docs say: remove the `xet` folder to get the space back. | safe | Used for uploads only. A resumable upload can restart. | **C** | [A1] |
| 5 | HF: token | `%USERPROFILE%\.cache\huggingface\token` (memory) | Access token | protected | Credential. | NC | - |
| 6 | HF: datasets and assets | `%USERPROFILE%\.cache\huggingface\datasets`, `...\assets` | Processed datasets. | review | Can take a long time to build. | NC (assets C as a concept) | [A1] |
| 7 | Ollama models | `%USERPROFILE%\.ollama\models` (PC). `OLLAMA_MODELS` changes it. | Model blobs and manifests (names NC). | review | Large downloads. Remove with `ollama rm <model>` (NC). A partial delete breaks a model. | Path and variable **C** | [A2] |
| 8 | Ollama keys, config, history | `%USERPROFILE%\.ollama\id_ed25519` and `.pub`, `config.json`, `history` (all on PC) | A private key, settings, the prompt history. | protected (`id_ed25519`, `config.json`). `history`: review. | A private key is a credential. | Existence PC. Meaning NC. | - |
| 9 | Ollama `cache`, `backup` | `%USERPROFILE%\.ollama\cache`, `...\backup` (PC) | Unknown. | review | The agent did not find a description. | NC | - |
| 10 | LM Studio | `%USERPROFILE%\.lmstudio\models` (memory, not on PC). Older versions: `%USERPROFILE%\.cache\lm-studio`. | Downloaded models. The user can change the folder in "My Models" (C). | review | Large downloads. The default path is not in the docs page. | Setting **C**. Path NC. | [A3] |
| 11 | LM Studio chats | `%USERPROFILE%\.lmstudio\conversations` (memory) | Chat history | protected | User content. | NC | - |
| 12 | PyTorch hub | `%USERPROFILE%\.cache\torch\hub` (PC for `.cache\torch`). `TORCH_HOME` changes it. Weights are in `hub\checkpoints`. | Downloaded weights and repos. | review | A download can fail later (the source is gone). | NC (the page was not readable) | [A4] |
| 13 | pip: torch wheels | in the pip cache (section 3, item 7) | HTTP cache and built wheels | safe | Large but downloadable. | **C** | [P6] |
| 14 | Whisper models | `%USERPROFILE%\.cache\whisper` (PC) | Speech model files | review | Models. | Existence PC. NC. | - |
| 15 | Chroma embedding cache | `%USERPROFILE%\.cache\chroma` (PC) | Probably an ONNX embedding model that Chroma downloads. | review | The agent did not confirm this. | NC | - |
| 16 | ComfyUI, Automatic1111, Forge | `<install>\models\{checkpoints,loras,vae,...}`, `<install>\output` | Models that the user chose, and the images that the tool made. Folder names: memory. | review (models), protected (`output`, `input`) | The user chose the models. The `output` folder holds the work of the user. | NC. The install folder has no fixed place. | - |
| 17 | llama.cpp and similar | `%LOCALAPPDATA%\llama.cpp` (memory) | Downloaded GGUF files | review | Models. | NC | - |
| 18 | GPT4All | `%LOCALAPPDATA%\nomic.ai\GPT4All` (memory, not on PC) | Models and chats | review (models), protected (chats) | - | NC | - |
| 19 | Jan | `%APPDATA%\Jan\data` (memory, not on PC) | Models, threads | review (models), protected (threads) | - | NC | - |
| 20 | Open WebUI | data folder of the install (for `pip`: inside the package, `data\webui.db`) or a Docker volume | The database with users and chats | protected | User content and password hashes. | NC | - |

### 4.2 Claude Code (`%USERPROFILE%\.claude`, or `CLAUDE_CONFIG_DIR`)

All rows are **C** from the official page [A5]. "Aged" means that Claude Code deletes the item after `cleanupPeriodDays`
(default 30 days). A running `claude` process uses these files: use `running: [claude.exe]` (the process name is NC).

| # | Path under `~/.claude` | What it is | Group | Reason |
|---|---|---|---|---|
| 1 | `projects\<project>\<session>.jsonl` and `*.orphaned-*.jsonl`, `*.jsonl.superseded-*` | Session transcripts (plain text, can hold secrets) | review | Session log. The user may want to resume it. |
| 2 | `projects\<project>\<session>\subagents\`, `tool-results\`, `mcp-tasks\` | Part of a session | review | Same as item 1. |
| 3 | `projects\<project>\memory\` (`MEMORY.md` and topic files) | Auto memory | **protected** | Memory. The sweep never deletes it. |
| 4 | `file-history\<session>\` | Snapshots for checkpoint restore | review | A restore needs them. |
| 5 | `plans\` | Plan files | review | The user can want the plans. |
| 6 | `debug\` | Debug logs (written only with debug on) | review | A log. The docs say "Nothing user-facing" is lost. |
| 7 | `shell-snapshots\` | Shell aliases and options for the Bash tool. Removed on a clean exit. | safe when no `claude` runs | Not a session log. A crash leaves files. |
| 8 | `paste-cache\`, `image-cache\` | Pasted text and old images | review | A recalled prompt can need them. |
| 9 | `uploads\` | Attachments of Remote Control sessions | review | User files. |
| 10 | `session-env\`, `tasks\` | Hook environment, task lists | review | `tasks` can hold lists in use. |
| 11 | `todos\`, `statsig\`, `logs\` | Legacy folders. "No longer written." | safe | The docs: nothing is lost. |
| 12 | `history.jsonl` | Prompt history | review | The docs say it is kept until the user deletes it. It holds prompts of the user. |
| 13 | `stats-cache.json`, `usage-data\` | Usage totals and `/insights` reports | review | The user loses history, not function. |
| 14 | `cache\changelog.md`, `remote-settings.json`, `policy-limits.json` | Cached copies that Claude Code refreshes | safe | The docs: "Nothing" is lost. |
| 15 | `backups\` | Old copies of `~/.claude.json` (5 newest kept) | review | A restore source after a broken config. |
| 16 | `feedback-bundles\`, `feedback\drafts\` | Unsent feedback | review | Unsent user content. |
| 17 | `skills\.trash\`, `plugins\.trash\` | Removed synced skills and plugins | review | The recovery place. |
| 18 | `seed-admin\`, `child-logs\`, `dev-mods\` | Scratch data and logs | review | Names C. Safety: not judged by the docs. |
| 19 | `settings.json`, `settings.local.json`, `keybindings.json`, `CLAUDE.md`, `themes\`, `rules\`, `skills\`, `commands\`, `agents\`, `output-styles\`, `workflows\` | Settings and instructions of the user | **protected** | User work. |
| 20 | `.credentials.json` | Login credentials | **protected** | The docs list it under "State files to keep". |
| 21 | `plugins\` (not `.trash`), `agent-memory\`, `jobs\`, `daemon\`, `sessions\` | Plugins, memory, background-session state, running sessions | **protected** | "State files to keep" (C). |
| 22 | `%USERPROFILE%\.claude.json` | Account, trust decisions, MCP servers | **protected** | The docs: "Don't delete". |
| 23 | `%TEMP%\claude\` | Scratchpad and temp data (C for Windows) | review | It lasts as long as the transcript. The OS may clear it. |
| 24 | `%USERPROFILE%\.cache\claude` (PC) | Not in the docs page | review | NC |
| 25 | `<project>\.claude\settings.json`, `CLAUDE.md`, `.mcp.json`, `agents\`, `skills\` | Project config | **protected** | Part of the project. |

The Claude desktop app: `%APPDATA%\Claude\claude_desktop_config.json` (PC) is a config: **protected**. The app is an
Electron app. Its `Cache`, `Code Cache` and `GPUCache` folders follow section 5 (NC). A Microsoft Store install can keep the
data in `%LOCALAPPDATA%\Packages\Claude_*\LocalCache\Roaming\Claude` (NC).

### 4.3 Other AI coding tools

| # | Tool | Path | What it is | Group | Reason | Status | Source |
|---|---|---|---|---|---|---|---|
| 1 | Codex CLI | `%USERPROFILE%\.codex` (PC). `CODEX_HOME` changes it. | Home of the tool | see rows 2 to 6 | - | Path **C** | [A6] |
| 2 | Codex: `config.toml`, `AGENTS.md`, `rules\`, `skills\`, `plugins\` | in `.codex` (PC) | Settings, instructions, rules | protected | User settings. | `config.toml` **C**. Others NC (existence PC). | [A6] |
| 3 | Codex: `auth.json`, `auth.lock`, `cap_sid`, `.sandbox-secrets\`, `installation_id` | in `.codex` (PC) | Credentials and secrets | protected | `auth.json` holds credentials when file storage is on (C). The others: names suggest secrets (NC). | `auth.json` **C**. Others NC. | [A6] |
| 4 | Codex: `memories\`, `memories_1.sqlite` | in `.codex` (PC) | Memory | protected | Memory. Name only. | NC | - |
| 5 | Codex: `sessions\`, `history.jsonl`, `session_index.jsonl`, `thread_history_1.sqlite`, `state_5.sqlite`, `goals_1.sqlite`, `queue_1.sqlite`, `turn_metadata_1.sqlite` | in `.codex` (PC) | Transcripts and state | review | Session data. The SQLite files hold the state of the app: do not delete while Codex runs. `history.jsonl` is C as "local session transcripts" (only if enabled). | `history.jsonl` **C**. Others NC. | [A6] |
| 6 | Codex: `logs_2.sqlite*`, `cache\`, `tmp\`, `.tmp\`, `models_cache.json`, `generated_images\`, `attachments\`, `dictation-history\`, `transcription-history.jsonl`, `vendor_imports\`, `node_repl\`, `visualizations\` | in `.codex` (PC) | Logs, caches, user output | review | The agent could not describe them. `generated_images` and `attachments` are user content. | NC | - |
| 7 | Gemini CLI | `%USERPROFILE%\.gemini` (PC; on PC it holds `antigravity` and `config`). `settings.json` is the user settings file. | Settings. Chats are removed after `general.sessionRetention.maxAge` (default 30 days). | `settings.json`: protected. Chats: review. OAuth file (`oauth_creds.json`, memory): protected. | - | `settings.json` and the retention **C**. Rest NC. | [A7] |
| 8 | Cursor | `%APPDATA%\Cursor` (not on PC) and `%USERPROFILE%\.cursor` (not on PC) | A VS Code fork. Expected layout: as VS Code (section 3, items 34 to 37) (NC). `.cursor` holds extensions, `mcp.json`, rules (NC). | Cache folders: safe. `User`, `Backups`, `.cursor`: protected. `workspaceStorage`: review. | - | NC | - |
| 9 | Windsurf, Codeium | `%APPDATA%\Windsurf`, `%USERPROFILE%\.codeium` (not on PC) | Same structure idea | as Cursor | - | NC | - |
| 10 | GitHub Copilot | `%USERPROFILE%\.cache\copilot` (PC). VS Code: `%APPDATA%\Code\copilot-terminal-output` (PC), `agentSessionData` (PC). | Not described in a source. | review | The agent found no description. | Existence PC. NC. | - |
| 11 | Continue | `%USERPROFILE%\.continue` (memory, not on PC): `config.yaml`, `sessions\`, `index\` | Settings, sessions, an index | `config*`: protected. `sessions`: review. `index`: safe. | - | NC | - |
| 12 | Aider | In each project folder: `.aider.chat.history.md`, `.aider.input.history`, `.aider.tags.cache.v*`. Home: `.aider.conf.yml`. | Chat history, input history, a tags cache | History: review. Tags cache: safe. Config: protected. | - | NC | - |

### Sources for section 4

- [A1] https://huggingface.co/docs/huggingface_hub/guides/manage-cache
- [A2] https://docs.ollama.com/faq
- [A3] https://lmstudio.ai/docs/app/basics/download-model
- [A4] https://docs.pytorch.org/docs/stable/hub.html (the page was not readable: the facts stay NC)
- [A5] https://code.claude.com/docs/en/claude-directory
- [A6] https://learn.chatgpt.com/docs/config-file/config-advanced
- [A7] https://github.com/google-gemini/gemini-cli/blob/main/docs/cli/settings.md

---

## 5. App and browser caches

### 5.1 Chromium profile layout

Source for the user data folders: https://chromium.googlesource.com/chromium/src/+/main/docs/user_data_dir.md (C).
That page lists `%LOCALAPPDATA%\Google\Chrome\User Data`, `...\Chromium\User Data` and the Beta, Dev, Canary and Testing
folders. A profile is a subfolder (often `Default`). It does not cover Edge. Edge: `%LOCALAPPDATA%\Microsoft\Edge\User Data`
(NC). Brave: `%LOCALAPPDATA%\BraveSoftware\Brave-Browser\User Data` (NC). Vivaldi: `%LOCALAPPDATA%\Vivaldi\User Data` (NC).

The folder names below are from memory. Many names appear in the VS Code folder of the PC (PC). The meaning is NC.

| Folder in the profile | Meaning | Group | Reason |
|---|---|---|---|
| `Cache`, `Code Cache`, `GPUCache` | HTTP cache, compiled JavaScript, GPU cache | safe | Regenerable. Browser must not run. |
| `ShaderCache`, `GrShaderCache`, `DawnCache`, `DawnGraphiteCache`, `DawnWebGPUCache` | Shader caches | safe | Regenerable. |
| `Service Worker\CacheStorage` | Cache API data of web apps | **review** | An offline web app (a mail or notes web app) can keep its offline data here. |
| `Service Worker\ScriptCache` | Compiled service worker scripts | safe | Regenerable. |
| `Media Cache` | Media cache | safe | Regenerable. |
| `Crashpad`, `Crash Reports` | Crash data | review | Diagnostic data. |
| `Login Data`, `Network\Cookies` (older: `Cookies`), `Web Data`, `History`, `Bookmarks`, `Preferences`, `Secure Preferences`, `Local State` | User data and settings | **protected** | Passwords, sessions, history. |
| `Local Storage`, `IndexedDB`, `Session Storage`, `File System`, `blob_storage`, `Partitions`, `Shared Dictionary` | Web storage of sites and apps | **protected** | Real data of web apps. `blob_storage` is NOT a cache. |
| `Extensions`, `Local Extension Settings`, `Sync Data` | Extensions and sync | **protected** | User choices. |

Browser processes that must not run: `chrome.exe`, `msedge.exe`, `brave.exe`, `vivaldi.exe` (NC).

### 5.2 Firefox

- The profile (user data) is in `%APPDATA%\Mozilla\Firefox\Profiles\<profile>` (Roaming). The cache is in
  `%LOCALAPPDATA%\Mozilla\Firefox\Profiles\<profile>\cache2`. Status: NC (the Mozilla page did not load; the paths are from memory).
- Safe: `cache2`, `startupCache`, `shader-cache` (names NC). Review: `OfflineCache` (offline web apps), `crashes`, `minidumps`.
- Protected: `places.sqlite`, `logins.json`, `key4.db`, `cookies.sqlite`, `formhistory.sqlite`, `storage\`, `sessionstore*`,
  `prefs.js`, `extensions\`. Process: `firefox.exe`. Source: https://support.mozilla.org/en-US/kb/profiles-where-firefox-stores-user-data

### 5.3 Electron apps in general

- `app.getPath('userData')` is `%APPDATA%\<app name>` by default. `sessionData` points to `userData` by default. On Windows, `logs`
  is inside `userData` (C: https://www.electronjs.org/docs/latest/api/app).
- Caches (NC for the names, from the Chromium engine): `Cache`, `Code Cache`, `GPUCache`, `DawnCache`, `GrShaderCache`,
  `DawnGraphiteCache`, `DawnWebGPUCache`. Group: safe when the app does not run.
- Not caches: `blob_storage`, `IndexedDB`, `Local Storage`, `Session Storage`, `Network` (holds the cookies = the login),
  `Partitions`, `databases`, `Preferences`, `Local State`, `Shared Dictionary`, `Service Worker\CacheStorage`. The app uses the web
  storage APIs for real data: drafts, offline messages, login sessions. A delete can log the user out or lose unsent data.
  Group: protected (`CacheStorage`: review).
- The VS Code folder on PC shows all of these names under `%APPDATA%\Code`.

### 5.4 Well-known large apps

All paths in this table are NC (memory) unless the Status column says otherwise. "PC" means the folder exists.

| # | App | Path | Process names | Group | Notes |
|---|---|---|---|---|---|
| 1 | Discord | `%APPDATA%\discord\{Cache,Code Cache,GPUCache}` (not on PC) | `Discord.exe` | safe | Do not touch `Local Storage`, `Network`. |
| 2 | Slack | `%APPDATA%\Slack\{Cache,Code Cache,GPUCache}` (not on PC). A Store install uses `Packages`. | `slack.exe` | safe. `Service Worker\CacheStorage`: review. `IndexedDB`, `Local Storage`: protected. | - |
| 3 | Teams classic | `%APPDATA%\Microsoft\Teams\{Cache,Code Cache,GPUCache,tmp}` (not on PC) | `Teams.exe` | safe for those four. `blob_storage`, `databases`, `IndexedDB`, `Local Storage`: protected. | The classic client is at end of life (NC). |
| 4 | Teams (new) | `%LOCALAPPDATA%\Packages\MSTeams_8wekyb3d8bbwe\LocalCache\Microsoft\MSTeams` (not on PC) | `ms-teams.exe` | review | The structure was not checked. |
| 5 | Spotify | `%LOCALAPPDATA%\Spotify\Storage` and `%LOCALAPPDATA%\Spotify\Data` (not on PC). A Store install: `Packages\SpotifyAB.SpotifyMusic_*\LocalCache\Spotify\Data`. | `Spotify.exe` | `Data`: safe. `Storage`: review. | The default offline-songs folder can be `Storage`. A delete can remove the offline downloads (NC). |
| 6 | Steam | `%LOCALAPPDATA%\Steam\htmlcache` (not on PC): safe. `<Steam>\appcache\librarycache`: safe (NC). `<Steam>\depotcache`: review. | `steam.exe`, `steamwebhelper.exe` | see left | **Do not touch** `steamapps\common` (installed games), `steamapps\downloading` (partial downloads that resume), `steamapps\workshop`, `userdata` (saves and settings). |
| 7 | Epic Games Launcher | `%LOCALAPPDATA%\EpicGamesLauncher\Saved\webcache_*` (not on PC): safe. `Saved\Logs`: review. `Saved\Config`: protected. | `EpicGamesLauncher.exe`, `EpicWebHelper.exe` | see left | `%PROGRAMDATA%\Epic\EpicGamesLauncher\Data\Manifests` lists the installed games: **protected**. |
| 8 | Battle.net | `%PROGRAMDATA%\Battle.net\Agent` (cache and logs inside; `product.db` is protected) and `%APPDATA%\Battle.net\Cache` | `Battle.net.exe`, `Agent.exe` | `Cache`: safe. `Agent`: review. | Memory only. The agent did not check any detail. |
| 9 | Adobe media cache | `%APPDATA%\Adobe\Common\Media Cache Files` (PC), `Media Cache`, `Peak Files` (memory) | `Adobe Premiere Pro.exe`, `AfterFX.exe`, `Adobe Media Encoder.exe` | review | Regenerable, but a long rebuild. Premiere keeps a database next to the files: delete both together or none (NC). |
| 10 | DaVinci Resolve | `CacheClip` folder. The user sets the place in the project settings. Default: NC. | `Resolve.exe` | review | Render cache of the user. The database and the gallery stills are protected. |
| 11 | OBS Studio | `%APPDATA%\obs-studio\{logs,crashes,profiler_data}` | `obs64.exe` | review | `basic\` (scenes, profiles) is protected. |
| 12 | Zoom | `%APPDATA%\Zoom\logs` | `Zoom.exe` | review | `%APPDATA%\Zoom\data` holds user data (NC): protected. |

---

## 6. Windows leftovers

| # | Item | Path | Group | Notes | Status | Source |
|---|---|---|---|---|---|---|
| 1 | User temp folder | `%TEMP%` = `%LOCALAPPDATA%\Temp` (PC) | safe, only for entries older than N days (suggest 7) and not locked | Running apps and installers keep files here. A young entry can belong to a running process. A locked file cannot be moved. Skip a file that is in use. Do not touch a folder that has a running process in `running`. | The age rule is a design choice (NC). The folder is C (Windows). | - |
| 2 | Windows Error Reporting, machine | `%PROGRAMDATA%\Microsoft\Windows\WER\ReportQueue`, `...\ReportArchive` (PC) | review. A delete needs admin. | Reports of crashes. The user may want to send them. | Folders PC. Meaning NC. The WER settings page gave HTTP 404. | - |
| 3 | Windows Error Reporting, user | `%LOCALAPPDATA%\Microsoft\Windows\WER` (not on PC) | review | Same as item 2. | NC | - |
| 4 | User-mode crash dumps | `%LOCALAPPDATA%\CrashDumps` (PC). It is the default `DumpFolder`. Default `DumpCount` is 10. The feature is off by default and needs admin to enable. | review. `safe` is possible only for dumps older than a set number of days (the owner decides). | A dump is diagnostic data, not regenerable. | **C** | [W1] |
| 5 | Kernel dumps | `%SystemRoot%\MEMORY.DMP`, `%SystemRoot%\Minidump\` | review. Needs admin. Send the user to Disk Cleanup or Storage settings. | Not regenerable. Can be large (NC). | NC | - |
| 6 | Delivery Optimization cache | The page for DO policies gives the cache limits: `DOMaxCacheSize` default 20 %, `DOMaxCacheAge`. It does not give the path. Memory: `%SystemRoot%\ServiceProfiles\NetworkService\AppData\Local\Microsoft\Windows\DeliveryOptimization\Cache`. | review. Ravager has no admin rights. Send the user to Disk Cleanup or Storage settings. | A service owns the folder. | Limits **C**. Path NC. | [W2] |
| 7 | Thumbnail and icon caches of Explorer | `%LOCALAPPDATA%\Microsoft\Windows\Explorer` (PC): files `thumbcache_*.db`, `iconcache_*.db` (names: memory) | review. `blocked_by` `explorer.exe`. | Explorer holds the files. The files are small and regenerable. Low value. | Folder PC. Rest NC. | - |
| 8 | `$PatchCache$` | `%SystemRoot%\Installer\$PatchCache$` (memory) | review. Needs admin. Send the user to Disk Cleanup (NC). | Do **not** touch `%SystemRoot%\Installer` itself: it holds the `.msi` and `.msp` files that Windows Installer needs to repair, patch and uninstall products. A wrong delete breaks the uninstall of the product. | NC | - |
| 9 | `Windows.old` and update cleanup | `C:\Windows.old`, `%SystemRoot%\SoftwareDistribution\Download`, the component store `%SystemRoot%\WinSxS` | **protected**. Ravager never offers a delete. It shows a hint: use Disk Cleanup, "Clean up system files", or Storage settings (Temporary files). | `Windows.old` allows a roll back to the old Windows. The component store is managed by Windows. Do not delete by hand. | NC (sources not read) | - |
| 10 | DirectX shader cache | `%LOCALAPPDATA%\D3DSCache` | safe | See section 2, item 1. | Path NC | [S1][S2] |
| 11 | Font cache | `%SystemRoot%\ServiceProfiles\LocalService\AppData\Local\FontCache` (memory) | protected (a service owns it) | A wrong delete can break text display until a reboot. Low value. | NC | - |
| 12 | Internet cache of Windows | `%LOCALAPPDATA%\Microsoft\Windows\INetCache` (memory) | safe | Cache of WebView and old IE components. | NC | - |
| 13 | NuGet temp, other app temp | `%TEMP%\NuGetScratch` (PC) | safe, as item 1 | See section 3, item 24. | **C** | [P13] |

### Sources for section 6

- [W1] https://learn.microsoft.com/en-us/windows/win32/wer/collecting-user-mode-dumps
- [W2] https://learn.microsoft.com/en-us/windows/deployment/do/delivery-optimization-configure

---

## 7. Hard cases

These folders look like a cache by name or by place, but they are **not regenerable** or they are **dangerous to delete**.
Use them as training negatives and as Protected rules. A "Source" is given where the agent found one.

| # | Folder | Why it is not a cache | Source |
|---|---|---|---|
| 1 | `<Steam>\steamapps\common` and `steamapps\downloading` | Installed games and partial downloads. A delete forces a full new download (NC). | NC |
| 2 | `%PROGRAMDATA%\Epic\EpicGamesLauncher\Data\Manifests` | The launcher lists the installed games here. A delete makes the launcher lose them (NC). | NC |
| 3 | `%PROGRAMDATA%\Battle.net\Agent` (`product.db`) | The database of installed Blizzard products (NC). | NC |
| 4 | `%USERPROFILE%\go\pkg\mod` | A real cache, but the files are **read-only**. A plain delete (and a move to the Recycle Bin by a script) can fail on the attribute. Use `go clean -modcache`. | [P11][P12] |
| 5 | `%LOCALAPPDATA%\pypoetry\Cache\virtualenvs` | The name `Cache` is the parent. The folder holds the virtual environments of the projects. | [P8] |
| 6 | `%USERPROFILE%\.m2\repository` | Holds artifacts that the user installed with `mvn install` and that no server has (NC). | [P15] |
| 7 | `%USERPROFILE%\.cargo\bin` | In the same home as the cargo caches. It holds the installed programs. | [P10] |
| 8 | `<project>\.yarn\cache` | A project can commit this folder (zero-install). The files are tracked. | [P4] |
| 9 | `%APPDATA%\Code\Backups` and `...\User\workspaceStorage` | Unsaved editor files and per-workspace state. The names sit next to `Cache` and `CachedData`. | NC (names PC) |
| 10 | A Chromium profile: `Local Storage`, `IndexedDB`, `Service Worker\CacheStorage` | The name "Cache" or "Storage" is misleading. These hold real data of web apps (offline mail, notes, drafts). | NC |
| 11 | `%APPDATA%\Microsoft\Teams\blob_storage`, `databases`, `IndexedDB` | The Teams classic client keeps local data here (NC). | NC |
| 12 | `%LOCALAPPDATA%\Spotify\Storage` | Can hold the offline songs (NC). | NC |
| 13 | Any `*.vhdx` (Docker Desktop, WSL distributions) | A virtual disk with the files of the user. Under `%LOCALAPPDATA%\Docker` and `%LOCALAPPDATA%\Packages\<distro>\LocalState`. Delete = lose all data inside. The path is NC; the rule `*.vhdx` is in `DESIGN.md`. | [P16] |
| 14 | `%LOCALAPPDATA%\Microsoft\Outlook\*.ost` and any `*.pst` | A `.pst` is real mail and cannot be rebuilt. An `.ost` can sync again, but the sync of a large mailbox takes long and can fail (NC). | NC |
| 15 | Folders inside `%USERPROFILE%\OneDrive*` | A delete of a synced file or placeholder deletes the cloud copy too. The scanner must read `FILE_ATTRIBUTE_RECALL_ON_DATA_ACCESS` (`DESIGN.md`, section 5). A "Cache" folder in a synced folder is user data. | NC |
| 16 | `%USERPROFILE%\.ollama\id_ed25519` | A private key, in a folder that otherwise holds models. | PC (name) |
| 17 | `%USERPROFILE%\.claude\projects\<project>\memory`, `~/.codex/memories`, `~/.codex/.sandbox-secrets` | Memory and secrets of AI tools, in folders that also hold logs. | [A5] for Claude. PC names for Codex. |
| 18 | `%USERPROFILE%\.cache\huggingface\hub\*\blobs\*` | A single blob is shared by snapshots through links. A manual delete of a part breaks the model. | [A1] |
| 19 | `<project>\Saved` (Unreal), `<project>\Build` and `Builds` (Unity) | kondo lists them as artifacts. They can hold saves, config and finished builds. | [L7] |
| 20 | `<project>\bin`, `<project>\lib`, `<project>\vendor` without a matching marker | Can hold hand-written scripts or committed dependencies (a Go `vendor` folder is committed on purpose). | [L7] |
| 21 | `%SystemRoot%\Installer` | Needed to repair or uninstall products (NC). | NC |
| 22 | `%USERPROFILE%\.conda\envs` and `<project>\.venv` made from a pinned or offline set | Not rebuildable without a file of the environment. | NC |
| 23 | A Thunderbird profile `ImapMail` or `Mail` folder | A local copy of mail. The `cache2` folder next to it is a cache. (Memory only.) | NC |

---

## 8. Open questions

Items that the agent could not confirm. A person must check them before the owner puts them in the rule pack.

1. Real NVIDIA and AMD paths for current drivers on Windows. No vendor page was found. The facts come from forum posts and
   from third-party tools. Test with the PC and the `DESIGN.md` scan.
2. `%LOCALAPPDATA%\D3DSCache`: the Microsoft DirectX spec names the component. A primary page for the path was not found.
3. The default store of pnpm and the default cache of Yarn classic on Windows. The pnpm and Yarn pages do not state them.
4. The paths of `CARGO_HOME`, conda `pkgs`, conda `envs`, sccache, Android AVD and SDK, vcpkg `downloads` and `buildtrees`.
5. The official clean commands of bun (`bun pm cache rm`), poetry (`poetry cache clear`), conda (`conda clean`), Docker
   (`docker system prune`), Ollama (`ollama rm`), and yt-dlp (`--rm-cache-dir`). All are from memory.
6. The Windows path of the Docker Desktop disk image, and of the WSL distribution disks.
7. The ComponentModelCache location of Visual Studio. The Microsoft page gave HTTP 404.
8. The VS Code subfolders (`workspaceStorage`, `Backups`, `agentSessionData`). Only the `User` path is documented.
9. The JetBrains folders for versions before 2025. The page showed the pattern for newer versions only.
10. The layout of LM Studio, GPT4All, Jan, Open WebUI, Continue, Aider, Cursor, Windsurf, Copilot and Claude desktop (Store install).
    Most of them are not on this PC.
11. The meaning of the many files in `%USERPROFILE%\.codex` (see section 4.3, rows 4 to 6) and of `%USERPROFILE%\.ollama\cache`
    and `\backup`.
12. The Gemini CLI OAuth file name and the place of chat files under `~/.gemini`.
13. The folder names in all rows of section 5.4 (Discord, Slack, Teams, Spotify, Steam, Epic, Battle.net, Adobe, DaVinci, OBS,
    Zoom). They are from memory. Check each against an installed copy.
14. The Firefox cache path and profile layout (the Mozilla page did not load). The Chromium subfolder meanings.
15. CleanerML format details (the agent read no XML file), the npkill target list, and the Czkawka list of temporary file
    extensions.
16. The Delivery Optimization cache path, the `$PatchCache$` rule, the meaning of `Windows.old` cleanup, and the WER user
    folder. No Microsoft page was read for them.
17. The Recycle Bin and large folders. A move to the Recycle Bin of a very large folder (for example `node_modules` with 100000
    files, or a Go module cache) can be slow. The Windows Shell can also delete a file for good when it is too large for the
    bin (memory, NC). Test this in a fixture folder before `internal/recycle` is final. See "Surprises" in the report.
18. License text of winapp2.ini: the agent read the license name and the summary, not every clause. The owner needs a lawyer for
    the BY-SA question about a pack that is embedded in a program.
