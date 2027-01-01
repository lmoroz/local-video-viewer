# Changelog

2.0.0 replaces the Electron + Express/TypeScript app (1.2.0) with Wails v3 + Go ([#1](https://github.com/lmoroz/local-video-viewer/issues/1)); the entries dated 2026-12-04/05 below are its steps.

## [2.8.1] — 2027-01-02 00:53

### Fixed

- Auto-play with a playlist that holds one video twice (two files with the same YouTube ID) ([#84](https://github.com/lmoroz/local-video-viewer/issues/84)). It stopped when the copies stood in a row, and played the same videos in a circle when they stood apart; the same in the mini-player, with shuffle on and after deleting the video in view. Every video now plays once, at its first place in the list.

### Changed

- Version 2.8.1 in `frontend/package.json` and `build/config.yml`.

## [2.8.0] — 2027-01-02 00:41

### Added

- Deleting videos from the video page and from the playlist page, rows and grid ([#82](https://github.com/lmoroz/local-video-viewer/issues/82)). A confirmation names the files, their size and the `archive.txt` involved; the video and its metadata (`*.info.json`, `*.description`, thumbnails, subtitles) go to the Recycle Bin. When Windows cannot recycle the video (a path of 260+ characters, a drive without a bin), nothing is deleted until a second question is answered.
- A deleted video is excluded from downloads, in the app and in manual `yt-dlp` runs: its ID is recorded in `archive.txt` of the folder yt-dlp runs in. The app marks it as deleted: the playlist page lists the deleted videos and can allow a download again, the Downloads table shows their number under "Disk".
- Every open window drops a deleted video at once. The video page goes on to the next video with Auto-play on, and back to the page it was opened from with it off; the mini-player goes on or closes the same way.

### Changed

- The media server opens files with `FILE_SHARE_DELETE`, so a video can be deleted or renamed while it plays ([#82](https://github.com/lmoroz/local-video-viewer/issues/82)).
- Player shortcuts are off while a modal dialog is open ([#82](https://github.com/lmoroz/local-video-viewer/issues/82)).

## [2.7.0] — 2026-12-19 16:08

The frontend refactor ([#45](https://github.com/lmoroz/local-video-viewer/issues/45)).

### Added

- Fullscreen keeps the custom player controls ([#48](https://github.com/lmoroz/local-video-viewer/issues/48)): `F`, `F11` or a double-click on the picture (a single click toggles play/pause after 200 ms); `Esc` leaves. The controls and the cursor hide after 3 s of playback without mouse movement, also outside fullscreen.
- YouTube shortcuts on the video page ([#48](https://github.com/lmoroz/local-video-viewer/issues/48)): `Space`/`K`, `←`/`→` ±5 s, `J`/`L` ±10 s, `↑`/`↓` volume ±5 %, `M`, `F`, `F11`, `T`, matched by physical key, so they work in the Russian layout; ignored with Ctrl/Alt/Meta and in text fields. The mouse wheel over the speaker button or the volume slider changes the volume by 5 %. The play, mute and fullscreen buttons name their shortcuts in the tooltip.
- Theatre mode ([#49](https://github.com/lmoroz/local-video-viewer/issues/49)): the player takes the full window width under the header, its height limited by the window, with the info and the chapters/playlist column below; the button on the controls bar or `T`, remembered in `settings.theatreMode`. Switching does not recreate the player.
- One sort control per playlist on the playlist page and in the playlist sidebar of the video page, kept in sync ([#50](https://github.com/lmoroz/local-video-viewer/issues/50)): the video page re-sorts its sidebar at once, and autoplay follows the order shown. Grid view on the playlist page (the Home cards with the position in the playlist), remembered in `viewOptions.playlistLayout`.
- Finished videos stay watched ([#51](https://github.com/lmoroz/local-video-viewer/issues/51)): a full bar and a "✓ Watched" mark on every card and in the video page sidebar. A video counts as watched in its last 10 s or from 95 % on.
- Back goes to the page the first video of a chain was opened from (playlist, the Home Videos or Search tab, Favorites); the mouse back button and `Alt+←` do the same, `Alt+→` and the mouse forward button go forward ([#52](https://github.com/lmoroz/local-video-viewer/issues/52)). With no page behind (a window opened with a middle click), Back goes to the playlist, then Home. The label next to the arrow names the target.
- Scroll restoration on Back/Forward for the Home tabs, the search results and the playlist page, anchored to the card at the top ([#52](https://github.com/lmoroz/local-video-viewer/issues/52)); other pages open at the top.
- Mini-player ([#53](https://github.com/lmoroz/local-video-viewer/issues/53)): opened from a video page, Downloads and Favorites keep the same video playing in the bottom-right corner (play/pause, close, a click returns to the video page); autoplay continues there without leaving the page. Theatre mode and the video page's scroll position survive the round trip.
- Favorites store in Go ([#54](https://github.com/lmoroz/local-video-viewer/issues/54)): `internal/favorites` keeps favorite videos and timecode bookmarks in `favorites.v1.json` in the app data folder; `FavoritesService` and the `favorites:changed` event keep every window in sync.
- Favorites and bookmarks UI ([#55](https://github.com/lmoroz/local-video-viewer/issues/55)): a star on video cards, playlist rows and the video page; bookmarks from a player button, a button under the player or `B`, with the chapter title as the default note, a "Bookmarks" panel above the chapters and amber timeline markers; the Favorites page (`#/favorites`, the star button with a counter in the title bar) lists entries from every library, opens a bookmark at its moment (`?t=`) and greys out videos whose file is gone.
- Downloads page: sort by title or by folder; the toolbar and the table header stay pinned while the rows scroll ([#56](https://github.com/lmoroz/local-video-viewer/issues/56)).
- Double-click on the title bar maximizes/restores the window, and dragging a maximized window restores it; the main window reopens with its saved size, position and maximized state (`internal/windowstate`, `window.v1.json`), falling back to the default centred window when the saved place is off the monitors ([#47](https://github.com/lmoroz/local-video-viewer/issues/47)).
- A dark "orbit" space backdrop on every page, animated only on Home and paused while the window is minimised or covered and under `prefers-reduced-motion` ([#58](https://github.com/lmoroz/local-video-viewer/issues/58)).
- The download queue counts skipped private, deleted, members-only and not yet started videos ("N skipped", the list in the tooltip) ([#57](https://github.com/lmoroz/local-video-viewer/issues/57)).
- An entry unstarred on the Favorites page stays in place with "Removed · Undo" (a deleted bookmark with "Deleted · Undo") until the page is left ([#77](https://github.com/lmoroz/local-video-viewer/issues/77)).

### Changed

- Times read the YouTube way everywhere: `0:50`, `1:40`, `1:02:03` ([#77](https://github.com/lmoroz/local-video-viewer/issues/77)).
- The Downloads filter matches titles and folders by substring, and a playlist ID or URL only as a whole ([#75](https://github.com/lmoroz/local-video-viewer/issues/75)).
- Mute is separate from the volume and remembered (`settings.muted`): unmuting restores the previous volume instead of setting it to 100 % ([#48](https://github.com/lmoroz/local-video-viewer/issues/48)).
- The fullscreen button on the controls bar toggles theatre mode; in fullscreen it reads "Exit full screen (f)" ([#49](https://github.com/lmoroz/local-video-viewer/issues/49)).
- Shorter sort labels (Playlist order, Newest first, Oldest first, Title A–Z, Title Z–A); choosing a sort turns shuffle off, and the sort control is dimmed while shuffle is on ([#50](https://github.com/lmoroz/local-video-viewer/issues/50)).
- A watched video (from 95 % on, not only in its last 10 s) starts from the beginning ([#51](https://github.com/lmoroz/local-video-viewer/issues/51)). One progress component and one progress key (the yt-dlp ID, else the file name) for the player, the cards, the sidebar and autoplay.
- Moving from video to video (sidebar, autoplay) replaces the history entry instead of adding one; the Home tab and search query are kept in the URL ([#52](https://github.com/lmoroz/local-video-viewer/issues/52)).
- Leaving the video page for a page without the mini-player removes the video at once instead of fading it out for 1 s ([#53](https://github.com/lmoroz/local-video-viewer/issues/53)).
- The title bar handles dragging and double-clicks in the page instead of `--wails-draggable`; the maximize button shows the restore glyph while the window is maximized ([#47](https://github.com/lmoroz/local-video-viewer/issues/47)).
- The backdrop replaces the rainbow gradient; the base is 84 % opaque, so the acrylic shows through a little ([#58](https://github.com/lmoroz/local-video-viewer/issues/58)).
- Downloads treats YouTube entries without a title (how yt-dlp 2026.12 lists private and deleted videos) as unavailable and skips the not downloaded ones with `--match-filters`, unless the user's `yt-dlp.conf` has its own match filter ([#57](https://github.com/lmoroz/local-video-viewer/issues/57)).
- `frontend/package-lock.json` is committed; the lower bounds of `vite`, `vue` and `axios` are raised ([#46](https://github.com/lmoroz/local-video-viewer/issues/46)).
- Version 2.7.0 in `frontend/package.json` and `build/config.yml` ([#59](https://github.com/lmoroz/local-video-viewer/issues/59)).

### Fixed

- Fullscreen had no controls: it went to the Video.js element, while the custom controls were its sibling ([#48](https://github.com/lmoroz/local-video-viewer/issues/48)).
- A finished video lost its saved position and looked unwatched everywhere; the progress of a video without a yt-dlp ID was saved under its file name but read by ID, so it was shown nowhere ([#51](https://github.com/lmoroz/local-video-viewer/issues/51)).
- The video page applied the playlist sort once on load ([#50](https://github.com/lmoroz/local-video-viewer/issues/50)); the playlist card did not stick while the list scrolled, and its second row of controls overflowed it.
- Scroll restoration on Home read and wrote `window.scrollY`, while the pages scroll in `div.wrapper`; the kept-alive Home page switched tabs while fading out to a video; a failed navigation (a click on the current video) reset the window title ([#52](https://github.com/lmoroz/local-video-viewer/issues/52)).
- Private and deleted videos (untitled in the yt-dlp 2026.12 listing) were counted as missing, and downloads failed on them with errors ([#57](https://github.com/lmoroz/local-video-viewer/issues/57)).
- The Downloads table header did not stick (it sat in an `overflow-x-auto` container), and the sidebar jumped by 8 px at the end of the scroll ([#56](https://github.com/lmoroz/local-video-viewer/issues/56)).
- Back restored the playlist scroll a row too high when the playlist lists one video twice; the Back label on Downloads and Favorites named the previous video after autoplay in the mini-player; the Downloads sidebar slid under the page header; the right window edge and the bottom-right corner did not resize the window (the scrollbar took the press; also in 2.6.0) ([#75](https://github.com/lmoroz/local-video-viewer/issues/75)).
- Two quick clicks on stars on the Favorites page removed two entries; a store write could fail with "Access is denied" when another process held the file for a moment, and the change was lost (writes are retried now, in every store); a video without `*.info.json` had different IDs in the video list and in its playlist, and the video page kept showing the previous video when the requested one was not found ([#77](https://github.com/lmoroz/local-video-viewer/issues/77)).

### Security

- Video descriptions are escaped before URLs become links (`http(s)` only) and newlines become `<br>`: HTML in a description ran script in the app window with access to every bound Go service ([#63](https://github.com/lmoroz/local-video-viewer/issues/63)). The production CSP drops `'unsafe-inline'` from `script-src`.
- `npm audit`: 21 findings (2 critical: vite, cross-spawn) fixed without major upgrades, 0 left ([#46](https://github.com/lmoroz/local-video-viewer/issues/46)).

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
