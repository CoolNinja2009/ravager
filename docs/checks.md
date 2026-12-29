# Checks of the rule pack

A rule with the source `test:<id>` rests on one check in this list. Each check is a read-only look at a real
PC. The person that made it listed folders and file names. The person did not open, copy or print the content
of a file. The column "system" tells the system of the PC (`windows`, `darwin` or `linux`). Each check that exists is from a Windows PC. The ids are also in `internal/rules/pack/checks.txt`, and a test checks that both lists are equal.

| id | system | date | path | what was looked at | what was found | verdict | supporting URLs |
|---|---|---|---|---|---|---|---|
| d3d-shader-cache | windows | 2026-12-18 | `%LOCALAPPDATA%\D3DSCache` | The folder and the first level of one sub folder. | 129 sub folders with names of 14 to 16 hex digits and no loose file. The sub folder that was opened holds 3 files with the extension `.dxcache`. The file names have a GUID or a GUID and a PCI device id. | Cache of DirectX shaders. The rule is safe. | https://microsoft.github.io/DirectX-Specs/d3d/ShaderCache.html |
| nvidia-shader-cache | windows | 2026-12-18 | `%LOCALAPPDATA%\NVIDIA\DXCache` and `%LOCALAPPDATA%\NVIDIA\GLCache` | The first level of both folders, and the file names and the sizes of `GLCache` at all depths. | `DXCache` has 330 files with the extension `.nvph`. The names are 16 hex digits. The sizes are 64 KiB or 1 MiB. `GLCache` has two folders with hash names, and pairs of `.bin` and `.toc` files with hash names. | Cache of shaders of the driver. The rule is safe. | https://download.nvidia.com/XFree86/Linux-x86_64/570.133.07/README/openglenvvariables.html (the Linux driver, for the meaning of the cache) |
| amd-shader-cache | windows | 2026-12-18 | `%LOCALAPPDATA%\AMD\DxCache`, `DxcCache`, `VkCache` | The first level of each folder. | Each folder has only files with the extension `.parc` and hash names. The sizes are 4 KiB to 32 KiB. The folder `GLCache` does not exist on this PC, so no rule uses it. | Cache of shaders of the driver. The rule is safe. | https://community.amd.com/t5/pc-drivers-software/missing-shader-cache-folders-since-23-3-2-rx-570/m-p/664336/highlight/true |
| electron-chromium-cache | windows | 2026-12-18 | `%APPDATA%\Code\Cache`, `Code Cache`, `GPUCache`, `DawnGraphiteCache`, `DawnWebGPUCache`. Also `GrShaderCache`, `DawnCache` and `ShaderCache` in the folders of other Electron apps in `%APPDATA%`. | The first level of each folder, and one level more for `Cache` and `Code Cache`. | `Cache` has the folder `Cache_Data` (with `data_0` to `data_3` and files `f_*`) and `No_Vary_Search`. `Code Cache` has the folders `js` and `wasm`. The other folders have `data_1` to `data_3` and mostly `index`, and sometimes `f_*` files. These are the formats of the Chromium disk cache. Proof names for the rules: `Cache_Data` for `Cache`, `js` or `wasm` for `Code Cache`, `data_1` or `index` for the GPU and shader folders. Folders called `Cache` of other kinds of apps (for example one with the folders `dstorage`, `images`, `pipelines`) do not have these names, so the proof refuses them. | Chromium caches. The rules are review, because the owner app and its process are not known. | https://www.electronjs.org/docs/latest/api/app |
| chromium-profile-cache | windows | 2026-12-18 | `%LOCALAPPDATA%\Microsoft\Edge\User Data\<profile>` and `%LOCALAPPDATA%\BraveSoftware\Brave-Browser\User Data\<profile>`: `Cache\Cache_Data`, `Code Cache\js`, `GPUCache`. The same rules are made for `%LOCALAPPDATA%\Google\Chrome\User Data\<profile>`. | The file names and the number of files. One profile of each browser. | The same formats and the same proof names as in the check electron-chromium-cache. `Code Cache\js` has thousands of files with names of 16 hex digits and a suffix `_0`. The Chromium document names the user data folder of Chrome. Chrome uses the same engine and the same cache formats as Edge and Brave. Chrome itself was not installed on the check PC, so its folders were not looked at. | Chromium caches. The rules are review, name a browser process and need the proof names. The rule for Chrome rests on the document and on the check of Edge and Brave. | https://chromium.googlesource.com/chromium/src/+/main/docs/user_data_dir.md |

## Process names

The rules use the names in `running` for `blocked_by`. On 2026-12-18 the process list of the check PC was read
one time (read-only, names only). The check compared each name of the rule pack with that list.

- Seen running: `claude.exe` (Claude Code), `brave.exe` (Brave), `Code.exe` (VS Code, which the Electron rules find
  with `running_app`). The names agree with the rules.
- Not running on the check PC, so the name rests on the documents of the vendor only: `msedge.exe` (Edge; only
  `msedgewebview2.exe` ran, and it is a different process), `chrome.exe`, `dotnet.exe`, `devenv.exe`, `MSBuild.exe`,
  `cargo.exe`, `rustc.exe` and `UnrealEditor.exe`.
- No name was clearly wrong, so no rule changed.
- Limits. Claude Code installed with npm runs as `node.exe`. The rules do not name `node.exe`, because many other
  programs use it. With `running_app`, a process name that starts with the name of the app folder also blocked. On
  the check PC, `codex-windows-sandbox-service.exe` blocked the caches of the folder `Code`. Thus "starts with" now
  applies only to a folder name of 6 or more characters. A shorter name needs an equal process name.

## Open

These items have no rule. The facts are not confirmed, or the item is not safe.

- Intel shader cache `%LOCALAPPDATA%\Intel\ShaderCache`, NVIDIA `LocalLow\NVIDIA\PerDriverVersion\DXCache`, NVIDIA
  `%PROGRAMDATA%\NVIDIA Corporation\NV_Cache`: the folders are not on this PC and no vendor page names them.
- AMD `%LOCALAPPDATA%\AMD\GLCache`: not on this PC. The folders `AMD\DX9Cache` and `AMD\cl.cache` are on this PC,
  but no research source names them.
- sccache on Windows, the Electron download cache, node-gyp, yt-dlp, Android, Docker and
  the Visual Studio `ComponentModelCache`: the paths or the meaning are not confirmed.
- `workspaceStorage` and `Backups` of VS Code: they can have work that is not saved.
- Discord, Slack, Teams, Spotify and Steam were not on the check PC. Their rules use documents and the proof names. Spotify
  and Steam do not document their folders, so these rules are review.
- The Godot shader cache: the research has no primary source.
- `.vs` of Visual Studio: the only source is the template of git. No `.vs` folder on this PC was available for a check.
