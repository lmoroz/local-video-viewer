# Changelog

2.0.0 replaces the Electron + Express/TypeScript app (1.2.0) with Wails v3 + Go ([#1](https://github.com/lmoroz/local-video-viewer/issues/1)); the entries dated 2026-12-04/05 below are its steps.

## [2.6.0] — 2026-12-13 19:52

### Added

- The queue shows the phase of the current video ([#41](https://github.com/lmoroz/local-video-viewer/issues/41)): preparing (item N of M), the pause yt-dlp makes before each file with a countdown (`--sleep-interval` in `yt-dlp.conf`), downloading the video or the audio file (file i of n, bytes, percent), and post-processing (merging video and audio, adding metadata, embedding the thumbnail, moving into place). The bar slides when nothing is being transferred instead of standing at 100 %.

### Changed

- Downloads no longer pass `--print`, which forced yt-dlp into quiet mode and hid its pauses and post-processing; the start and done marks go to a temp file with `--print-to-file`.
- Version 2.6.0 in `frontend/package.json` and `build/config.yml`.

## [2.5.1] — 2026-12-13 19:23

### Fixed

- A playlist for which YouTube says "The playlist does not exist" was shown as "Gone from YouTube" ([#39](https://github.com/lmoroz/local-video-viewer/issues/39)). YouTube answers the same for a private playlist when the cookies belong to another account (6 of 12 such playlists of the user opened once made unlisted), so the status now reads "Not accessible" with the hint "deleted, or private to an account other than the one in the cookies". The filter "With videos gone from YouTube" is now "With local-only videos".

### Changed

- Version 2.5.1 in `frontend/package.json` and `build/config.yml`.

## [2.5.0] — 2026-12-13 18:52

### Added

- Subscriptions to YouTube channel tabs and to playlists of other sites ([#30](https://github.com/lmoroz/local-video-viewer/issues/30)): `https://www.youtube.com/@channel/videos` (also `/shorts`, `/streams`, `/podcasts`, `/channel/UC…/…`) and, for example, a Rutube playlist. A channel URL without a tab subscribes to its videos tab. Importing a library picks up the folders yt-dlp downloaded from such URLs (in the user's library: 4 channel tabs and a Rutube playlist).

### Changed

- A YouTube playlist keeps its playlist ID as the subscription ID; a channel tab or another site is identified by its normalized URL, so stores written by 2.3.0/2.4.0 need no migration.
- When the flat listing has no playlist title (Rutube), the folder yt-dlp will use is treated as unknown: a check never renames the playlist folder to `NA`. An imported playlist without a title in its metafile takes the folder name.
- Version 2.5.0 in `frontend/package.json` and `build/config.yml`.

## [2.4.0] — 2026-12-13 18:34

### Added

- Per-playlist counts on the Downloads page ([#36](https://github.com/lmoroz/local-video-viewer/issues/36)): videos on disk, in the playlist on YouTube, unavailable on YouTube, still to download, and kept on disk but unavailable on YouTube or no longer in the playlist (all local videos of a playlist gone from YouTube). Click a column header to sort by it. Subscriptions checked by 2.3.0 show the local counts after their next check.
- Filter "With videos gone from YouTube".

### Changed

- The subscriptions table takes the whole window width left of the sidebar; the queue moved into the sidebar with adding playlists and the settings, and the sidebar stays in view while the table scrolls.
- "Unavailable" counts every private or deleted video of the playlist, including downloaded ones (2.3.0 counted only those not downloaded yet).
- The status of a playlist with videos to download reads "Not complete"; the number is in its own column.
- Version 2.4.0 in `frontend/package.json` and `build/config.yml`.

## [2.3.0] — 2026-12-13 17:49

### Added

- Download queue for yt-dlp playlists ([#24](https://github.com/lmoroz/local-video-viewer/issues/24)): the app finds videos of the library's playlists that are not downloaded yet and downloads them with yt-dlp into the same folders.
- Subscriptions ([#25](https://github.com/lmoroz/local-video-viewer/issues/25)): a YouTube playlist URL plus the folder yt-dlp runs in, added by URL or imported from the library (`000 - *.info.json`), stored in `downloads.v1.json` in the app data folder.
- The check lists a playlist with `yt-dlp --flat-playlist` and compares it with `archive.txt`; private, deleted and upcoming videos are counted apart, playlists gone from YouTube are shown as such.
- Queue ([#26](https://github.com/lmoroz/local-video-viewer/issues/26)): up to N playlists (1–5) download at once, the next one starts when one finishes; yt-dlp runs with the user's own `yt-dlp.conf`, without a console window. Closing the app, or cancelling a download, kills yt-dlp with all its child processes (job objects).
- Downloads page and a queue counter in the title bar ([#27](https://github.com/lmoroz/local-video-viewer/issues/27)): queue with progress, subscriptions with status and actions, adding and importing playlists, settings.
- Per-subscription Auto switch, off by default ([#33](https://github.com/lmoroz/local-video-viewer/issues/33)): a check only reports until it is turned on; the Download button works either way.
- Check on start ([#28](https://github.com/lmoroz/local-video-viewer/issues/28)), on by default: subscriptions are checked one after another in the background, those checked less than N hours ago are skipped (both are settings). A missing yt-dlp is shown as a banner and stops the check before it changes anything.

### Changed

- When yt-dlp would download into a differently named folder (a renamed playlist, or a title ending in `.`, which yt-dlp 2026.12 turns into `#` while Windows dropped the dot from older folders), the check renames the existing playlist folder first, so a playlist never ends up in two folders.
- `DialogService.PickFolder` takes a dialog title.
- Version 2.3.0 in `frontend/package.json` and `build/config.yml`.

## [2.2.1] — 2026-12-12 19:13

### Fixed

- The path history popup did not reopen on a second click in the path field ([#22](https://github.com/lmoroz/local-video-viewer/issues/22)): it opened only on focus, and after a folder was opened from the history or with `Enter` the field kept focus. The popup now also opens on a click in the field and on typing, and `Escape` hides it.
- Removing an entry from the path history closed the popup: picking, removing and scrolling inside the popup no longer take focus from the path field.

### Changed

- Version 2.2.1 in `frontend/package.json` and `build/config.yml`.

## [2.2.0] — 2026-12-12 18:04

### Added

- Folder picker for the library path ([#19](https://github.com/lmoroz/local-video-viewer/issues/19)): the button next to the path field on the home page opens the native folder selection dialog. The chosen folder is loaded right away and added to the path history; cancelling changes nothing. The dialog starts in the folder from the path field when it exists and is modal to the window it was opened from.
- `DialogService.PickFolder` in `internal/desktop` (a second bound service).

### Changed

- Version 2.2.0 in `frontend/package.json` and `build/config.yml` (exe metadata and installer).
- A library path is brought to one form before it is opened and stored ([#21](https://github.com/lmoroz/local-video-viewer/issues/21)): surrounding whitespace and quotes removed (Explorer's "Copy as path"), backslashes as separators, no repeated or trailing separators, upper-case drive letter. The path field shows that form after `Enter`.
- `JustButton` takes its content from the default slot (falling back to `label`), and `label` is also its tooltip and accessible name.

### Removed

- The `Go` button next to the path field: a path is opened with `Enter`, from the history, or through the folder dialog.

### Fixed

- The path history kept one folder under several spellings ([#21](https://github.com/lmoroz/local-video-viewer/issues/21)), e.g. `E:/lib` typed by hand and `E:\lib` from the folder dialog. Entries are now compared in the normalized form and without regard to letter case; the newest spelling replaces the older one. History and the last path saved by earlier versions are cleaned up on start.
- `JustButton` fired its `click` handler twice per click: the undeclared `click` event was also applied to the root element as a native listener.

## [2.1.0] — 2026-12-05 01:01

### Added

- Portable mode ([#17](https://github.com/lmoroz/local-video-viewer/issues/17)): with `portable.txt` next to `LocalVideoViewer.exe`, settings, playback progress (the WebView2 profile) and the metadata cache are kept in `data\` beside the exe instead of `%APPDATA%`. If that folder is not writable, the app falls back to `%APPDATA%` and shows a warning.
- `wails3 package` also produces `bin/LocalVideoViewer-amd64-portable.zip` (exe + `portable.txt`); `wails3 task package:portable` builds only the zip.

## [2.1.0] — 2026-12-05 00:46

### Changed

- The repository is renamed to `lmoroz/local-video-viewer`; the Go module path, imports, generated bindings and documentation links follow. Wails derives binding IDs from the module path, so the bindings are regenerated (`WindowService.OpenWindow` changes ID).

## [2.0.0] — 2026-12-05 00:25

### Added

- Windows NSIS installer via `wails3 package` ([#8](https://github.com/lmoroz/local-video-viewer/issues/8)): per-user install into `%LOCALAPPDATA%\Programs\LocalVideoViewer` without a UAC prompt, as the electron-builder installer did; ~11 MB instead of the Electron bundle.

### Changed

- Version 2.0.0 in `frontend/package.json` and `build/config.yml` (exe metadata and installer).
- `scripts/process-courses.js` runs from the repository root (`node scripts/process-courses.js`); it uses only built-in Node modules.
- `readme.md` and `current-stage.md` describe the Wails/Go app, its architecture and the platform quirks found during the migration.

### Removed

- `backend/`: Electron main/preload, Express server, electron-builder config, the TypeScript services and their Vitest suites (ported to Go in #3–#6).

## [2.0.0] — 2026-12-05 00:16

### Changed

- The frontend runs on the Wails runtime ([#7](https://github.com/lmoroz/local-video-viewer/issues/7)): window controls via `@wailsio/runtime`, title bar dragging via `--wails-draggable`, relative `/api` URLs instead of the Electron port handshake, `is-electron` body class renamed to `is-desktop`.
- Windows are frameless with an acrylic backdrop (`internal/desktop.WindowOptions`), as in the Electron build.
- Production CSP drops `lmorozlvp:` and `localhost:*`; images and media allow only `self` and the loopback media server (`http://127.0.0.1:*`) instead of any `http:`.
- Vite's dev server binds `127.0.0.1:9245`, which `wails3 dev` proxies to (the default `localhost` resolved to IPv6 only).

### Added

- `WindowService.OpenWindow(route)`: middle click on an in-app link opens its route in a new window; only in-app paths are accepted.
- External links (uploader, links in descriptions) open in the system browser via `Browser.OpenURL`; Wails does not handle `target="_blank"` itself.

### Removed

- Electron bridge usage in the frontend (`window.electronAPI`, `window.__BACKEND_URL__`). The Electron build and the Express dev setup no longer work; they are removed in #8.

## [2.0.0] — 2026-12-04 23:59

### Added

- Go HTTP API in `internal/api` ([#6](https://github.com/lmoroz/local-video-viewer/issues/6)): `/api/playlists`, `/api/playlist/{id}`, `DELETE /api/playlist/{id}/cache`, `/api/videos`, `/api/search`, `/api/file` with the Express status codes and error texts, mounted into the Wails asset server.
- Loopback media server: `/api/file` checks access and redirects to `http://127.0.0.1:<random port>/<per-run token>/file`, which streams files with full HTTP range support (Host check, GET/HEAD only). Without it, files are served through the asset server in 2 MB ranges.
- `main.go` wires the metadata cache (`%APPDATA%\LocalVideoViewer\cache\metadata-cache.v1.json`), indexer, API and media server, and saves the cache on exit.

### Changed

- `/api/file` serves only absolute paths inside libraries scanned in the current session; the Express backend served any file on disk.
- `.gitattributes` keeps the generated `frontend/bindings` in LF.

### Fixed

- The cache is saved and the media server closed when the window is closed: Wails v3.1.0 runs `OnShutdown` only from `App.Quit()`, not when the last window closes.
- A cancelled scan stops deterministically: the indexer's semaphore `select` used to pick a free slot over a cancelled context about half of the time.

## [2.0.0] — 2026-12-04 23:35

### Added

- Go title search in `internal/search` ([#5](https://github.com/lmoroz/local-video-viewer/issues/5)): `"exact phrase"`, `+required` terms and plain words, scored by phrase / exact word / stem / substring, ranked by score, upload date, then en-US title collation. Results match the Node backend on the sample libraries. Not wired into the app yet.
- Russian stemmer ported line by line from `natural`'s `PorterStemmerRu` (identical output on 27k Russian words); English uses the classic Porter stemmer (`reiver/go-porterstemmer`), as `natural` did.

### Fixed

- A Russian word whose stem took the derivational branch without a derivational suffix no longer crashes the search (`natural` threw a `TypeError` there).

## [2.0.0] — 2026-12-04 23:27

### Added

- Go library indexer in `internal/library` ([#4](https://github.com/lmoroz/local-video-viewer/issues/4)): `ScanPlaylists`, `ScanPlaylistVideos`, `ScanAllVideos` (newest first), `FindPlaylistPath`, `ClearPlaylistCache`. Playlist IDs, fields and video order match the Node backend on the sample libraries. Not wired into the app yet.

### Changed

- One playlist ID rule (the `id` of `000 - *.info.json`, else the first `[ID]` in the name) for listing, lookup and the all-videos list; the Node backend looked folders up by the bracket only.
- `ctime` of a video is the file creation time; videos with the same upload date are ordered by path instead of task completion order.
- Sidecar files (`.info.json`, `.description`, thumbnails) are matched case-insensitively.

### Removed

- The chokidar watcher (the metadata cache revalidates by mtime) and the unused `vInfos` / `durations` playlist fields.

### Fixed

- Scanning 50+ playlist folders no longer deadlocks: the Node backend shared one `p-limit(50)` between playlist tasks and the video tasks they waited for.
- The all-videos list names a video's playlist after `000 - *.info.json`; the Node backend parsed the first `000 - ` file, often the `.description`, and fell back to the folder name.

## [2.0.0] — 2026-12-04 23:18

### Added

- Go metadata cache for yt-dlp `*.info.json` files in `internal/library` ([#3](https://github.com/lmoroz/local-video-viewer/issues/3)): keeps only the fields the UI needs, revalidates entries by file mtime and size, bounded LRU (15000 entries), persisted to `metadata-cache.v1.json` with a debounced atomic write and a `Close` that waits for an in-flight save. Not wired into the app yet.
- `.gitattributes` keeps Go sources, `go.mod` and `go.sum` in LF, so `core.autocrlf` no longer makes `gofmt -l` flag every file.

### Changed

- Metadata parsing tolerates `null` and wrongly typed fields: only that field is lost, where the Node backend dropped all metadata of the file.

### Fixed

- Clearing a playlist's cache no longer also clears sibling folders whose names start with the same string (`…/Course` vs `…/Course 2`); the Node backend compared raw string prefixes.

## [2.0.0] — 2026-12-04 23:09

### Added

- Wails v3 project scaffold at the repository root: `main.go` (single window serving the embedded `frontend/dist`), `go.mod` (Go 1.26, Wails v3.1.0), `Taskfile.yml` and Windows-only `build/` assets with product info and NSIS installer config ([#2](https://github.com/lmoroz/local-video-viewer/issues/2)).
- `build:dev` script in `frontend/package.json`, required by `wails3 dev`.
- Generated Wails bindings in `frontend/bindings/`.

### Changed

- `.gitignore`: Wails build output (`/bin`, `/*.exe`, `.task`) and the non-Windows `build/` folders that `wails3 update build-assets` recreates.
- Icon generation task writes only the Windows `.ico` (`-macfilename ""`), since the default macOS output path fails on a Windows-only layout.
