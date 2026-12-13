# Current Project State

## Project essence

A YouTube clone for viewing local video files downloaded with yt-dlp.
It is a Windows desktop app on [Wails v3](https://v3.wails.io/): a Go backend reads the library from disk and serves it over HTTP to a Vue 3 frontend running in WebView2.

## History

Up to 1.2.0 the app was Electron + an Express/TypeScript backend.
In 2.0.0 it was rewritten on Wails v3 + Go, tracked in the epic [#1](https://github.com/lmoroz/local-video-viewer/issues/1) and delivered in sub-issues #2–#8; the issues and their comments hold the measurements behind the decisions below.

## Technology stack

### Desktop shell

- **Framework**: Wails v3.1.0 (WebView2), Windows only
- **Distribution**: NSIS installer (per user, no admin rights) and a portable zip, both from `wails3 package`

### Backend

- **Language**: Go 1.26, module at the repository root
- **HTTP**: `net/http` (`ServeMux` routing), mounted into the Wails asset server
- **Key libraries**:
  - `hashicorp/golang-lru/v2` (metadata cache)
  - `golang.org/x/sync/errgroup` (concurrent scanning)
  - `golang.org/x/text` (normalisation, collation)
  - `reiver/go-porterstemmer` (English stemming; Russian is a port of `natural`'s `PorterStemmerRu`)
- **Tests**: `go test -race ./...`

### Frontend

- **Build Tool**: Vite
- **Framework**: Vue 3 (Script Setup)
- **Routing**: Vue Router 4 (hash history, lazy loading)
- **UI/Styling**: TailwindCSS v4, Bootstrap Icons
- **Video Player**: Video.js + @videojs/http-streaming
- **Desktop runtime**: `@wailsio/runtime` (window controls, system browser, Go bindings)
- **Utilities**: axios, @vueuse/core
- **Linting**: Eslint, Prettier

## Current functionality

- View the list of playlists in the selected folder.
- **Choosing the library folder**: the native folder dialog (button next to the path field), a typed or pasted path confirmed with `Enter`, or an entry of the path history. Paths are normalized (quotes, separators, drive letter), so one folder is one history entry whatever its spelling.
- Tabs on the main page: Playlists, Videos, Search.
- **Advanced grouping and sorting**:
  - Sort playlists and videos (by date, author).
  - Grouping videos (by date, author, **playlist**).
  - Sorting/grouping control on the Search tab.
  - Saving view settings between sessions.
  - **Synchronized sorting**: Playlist sorting preference is preserved when navigating to the video player.
- View a general list of all videos in a folder sorted by date (using metadata titles).
- Search by title: `"exact phrase"`, `+required` terms, Russian and English stemming.
- View a list of videos in a playlist (with auto-scrolling to the current video and a counter).
- Viewing videos (Video.js), resuming from the saved position.
- **Full chapters support**:
  - Chapters are extracted from `*.info.json` files and cached.
  - Interactive chapters sidebar with seek functionality.
  - Current chapter name displayed in video player controls.
  - Chapter markers on video timeline.
- **Smart playlist naming**: playlist titles come from `000 - *.info.json`.
- ID-based routing.
- Global "Home" button.
- Dark theme with **Glassmorphism effects** in the header.
- Video viewing progress (Local Storage) displayed on video cards.
- **Improved 'Back' button behavior**: Mimics browser history navigation (window.history) with fallback logic.
- **Smart Scroll Restoration**: Remembers scroll position on the Home page when navigating away and restores it upon return.
- **Portable mode**: with `portable.txt` next to the exe, settings, progress and the metadata cache live in `data\` beside it; an unwritable folder falls back to `%APPDATA%` with a warning.
- **Desktop window**: frameless with an acrylic backdrop and a custom title bar; middle click on an in-app link opens it in a new window; external links open in the system browser.
- **Downloads** (`#/downloads`, the cloud button in the title bar shows how many videos are queued):
  - Subscriptions: a playlist URL (YouTube playlist, YouTube channel tab, a playlist of another site such as Rutube) + the folder yt-dlp runs in; added by hand or imported from the current library (`000 - *.info.json`).
  - A check lists the playlist on YouTube and compares it with `archive.txt`; playlists with missing videos are downloaded by yt-dlp with the user's `yt-dlp.conf`, up to N playlists at once (setting, 1–5).
  - The subscriptions table fills the width left of a fixed sidebar (queue, adding, settings; it scrolls on its own). Count columns, sortable: on disk, on YouTube, unavailable, to download, local only (on disk but unavailable on YouTube or no longer in the playlist; all local videos of a playlist that is not accessible).
  - Per subscription: status (up to date, not complete, not accessible: YouTube says "does not exist" for a deleted playlist and for one private to another account than the cookies', folder conflict, folder renamed), "Auto" switch (off by default: checks only report and the Download button starts it; on: new videos download after every check), check now, download now, unsubscribe (files stay).
  - When yt-dlp would download into a differently named folder (title renamed on YouTube, or a trailing `.` that yt-dlp now turns into `#`), the check renames the existing playlist folder to that name first; if both folders exist, the playlist is shown as a conflict and not downloaded.
  - Settings: yt-dlp path (default: from `PATH`), concurrency, check on start, skip playlists checked less than N hours ago.
  - Check on start (on by default): after the window is up, the subscriptions are checked one after another in the background; a playlist checked less than N hours ago is skipped unless it has Auto on and missing videos, or a folder conflict. The "Check all" button shows the progress. A missing yt-dlp stops it before any check and shows a banner instead of overwriting the playlists' results.
- **Playlist Cache Management**:
  - "Clear Cache" button on playlist pages (floating button, bottom-right).
  - Clears cached metadata for a specific playlist and all its videos.
  - Automatically reloads playlist data after cache clearing.
  - Cache-busting parameter on the reload.
  - Visual feedback with loading indicator during cache operations.

## Project Structure

### File Tree

```text
.
├── main.go                   # Wails app: data paths, cache, indexer, API, media server, windows, shutdown
├── go.mod / go.sum           # Go module (Go 1.26, Wails v3.1.0)
├── Taskfile.yml              # wails3 build / dev / package tasks
├── internal/
│   ├── appdata/              # Data folders: user profile, or next to the exe in portable mode
│   ├── downloads/            # yt-dlp playlist subscriptions, missing-video check, download queue
│   ├── library/              # *.info.json cache (LRU, persisted) and the library indexer
│   ├── search/               # Title search, RU/EN stemming
│   ├── api/                  # REST API on the asset server, loopback media server
│   └── desktop/              # Window options, bound services (window, dialog, downloads)
├── build/
│   ├── config.yml            # Product info and version (source of exe/installer metadata)
│   ├── appicon.png           # App icon source
│   ├── Taskfile.yml          # Common build tasks
│   └── windows/              # Windows icon, manifest, exe metadata, NSIS installer script, portable.txt
├── frontend/                 # Vue 3 + Vite (FSD)
│   ├── bindings/             # Generated Go bindings (wails3 generate bindings)
│   ├── public/               # Static resources
│   ├── src/
│   │   ├── app/              # App.vue, main.js, router, global styles
│   │   ├── entities/         # settings (useSettings), video (VideoInfo), downloads (useDownloads)
│   │   ├── features/         # filesystem (PathInput), search (SearchInput), downloads (add, settings)
│   │   ├── pages/            # home, playlist, search, video, downloads
│   │   ├── shared/           # api client, lib (utils, animations, link handlers), ui
│   │   └── widgets/          # video-player, playlist-sidebar, chapters-sidebar, sticky-header,
│   │                         # home-button, list-card, video-list, window-title-bar, just-button,
│   │                         # downloads-indicator, download-queue, subscription-list
│   ├── index.html
│   ├── vite.config.js        # Vite, CSP, Wails plugin, @bindings alias
│   └── package.json
├── scripts/                  # process-courses.js (standalone Node CLI) and its README
├── docs/Changelog.md
├── current-stage.md          # This file
├── readme.md                 # Specification and launch instructions
└── todo.md
```

## Architecture

### Request flow

1. The window loads the embedded `frontend/dist` from the Wails asset server (`http://wails.localhost`).
2. The frontend calls `/api/*` on the same origin; `api.Server.Middleware` takes those requests before the asset handler.
3. JSON endpoints scan the library through `library.Indexer`, which reads metadata through `library.MetadataCache`.
4. `<img>`/`<video>` sources are `/api/file?path=...`; the server checks access and answers `302` to the loopback media server, which streams the file with full HTTP range support.

### Backend modules

- **`internal/appdata`**: picks the data folders (`DataDir` holds `cache` and the download store). Without `portable.txt` next to the exe: the cache in `%APPDATA%\LocalVideoViewer\cache`, the WebView2 profile at the Wails default. With it: `data\cache` and `data\webview` next to the exe (`Windows.WebviewUserDataPath`), after proving the folder is writable; otherwise it falls back to the profile and `main.go` shows a warning dialog.
- **`internal/library`**
  - `MetadataCache`: parsed `*.info.json` by path, valid while file mtime and size match; LRU of 15000 entries; persisted to `metadata-cache.v1.json` in the cache folder chosen by `appdata` with a debounced atomic write; `Close` flushes and waits for an in-flight save.
  - `Indexer`: playlists (folders with a `000 - ` file), playlist videos, a recursive list of all videos (newest first), playlist lookup and per-playlist cache clearing. One playlist ID rule everywhere: the `id` of `000 - *.info.json`, else the first `[ID]` in the first `000 - ` file name. Concurrency is a semaphore taken only around single filesystem/cache operations, so nested scans cannot deadlock.
- **`internal/search`**: query parsing, scoring (phrase 100, word 50, stem 30, substring 10), ranking (score, upload date, en-US collation). Stemming keeps exact parity with the former Node backend.
- **`internal/api`**: `/api/playlists`, `/api/playlist/{id}`, `DELETE /api/playlist/{id}/cache`, `/api/videos`, `/api/search`, `/api/file`. Files are served only for absolute paths inside libraries scanned in the current session.
  - Media server: `127.0.0.1`, random port, random per-run path token, `Host` check, GET/HEAD only. If it cannot start, `/api/file` serves files itself in 2 MB ranges.
- **`internal/downloads`**: keeps yt-dlp playlists up to date (epic #24).
  - `Store`: subscriptions (playlist URL + the parent folder yt-dlp runs in) and download settings in `downloads.v1.json` in `DataDir`, written atomically on every change; an unreadable file is moved aside as `.corrupt-<time>`.
  - Subscription ID (`ParseSubscriptionURL`, JSON `playlistId` for compatibility with 2.3.0 stores): the playlist ID for a YouTube playlist; the canonical tab URL for a YouTube channel tab (handle in lower case, a channel without a tab → `/videos`, tabs `videos|shorts|streams|podcasts`); the URL without fragment and trailing slash for another site. Mixes, single videos and other YouTube pages are rejected.
  - Import: walks a library folder for `000 - *.info.json` with `_type: playlist` and a URL that `ParseSubscriptionURL` accepts; a metafile without a title (Rutube) takes the folder name.
  - `Check`: `yt-dlp --flat-playlist --dump-single-json --no-download-archive` in the parent folder, diffed with its `archive.txt`; private/deleted entries (downloaded or not) and upcoming premieres are counted apart; the video files of the playlist folder are counted, and those whose `[id]` is not an available entry are "local only". A failed check still counts the local files (all local-only when YouTube says the playlist does not exist). `--print-to-file "%(filename)s"` gives the folder yt-dlp will use (unknown when the flat listing has no playlist title: the names then say `NA`); when it differs from the existing playlist folder (`FolderMismatch`), the manager renames the existing folder to it (never merging: if both exist, the playlist is not queued).
  - `Queue`: up to N playlists (1–5) download at once; when one finishes, the next queued one starts; changing N applies at once. A download is the manual `yt-dlp <url>` in the parent folder, so the user's `yt-dlp.conf` decides names and the archive; the app only adds output flags (progress templates for downloads and post-processing, `--print-to-file` start/done marks read from a temp file, `--encoding utf-8`, `--no-simulate`). It reads yt-dlp's own lines too ("Downloading item N of M", "Downloading 1 format(s): 136+251", "Sleeping N seconds"), so the current video has a phase: preparing, sleeping (with the end of the pause), downloading file i of n (video/audio), processing (Merger, Metadata, EmbedThumbnail, MoveFiles).
  - `Manager`: check → record the outcome → queue (only when the subscription has `Auto` on, off by default; `Download` queues it anyway); after a download the missing count is recounted from `archive.txt`; subscription and settings changes bump a revision carried in the state; `StartCheckAll` runs one full check at a time in the background (`StartupCheck` applies the settings on start, wired to `ApplicationStarted` in `main.go`); `Close` kills every yt-dlp process tree.
  - Every yt-dlp process runs hidden in its own job object (`KILL_ON_JOB_CLOSE`), started suspended and resumed only after the assignment; cancel and shutdown terminate the job.
- **`internal/desktop`**: `WindowOptions` (frameless, translucent, acrylic, 1280×800) and three bound services: `WindowService.OpenWindow(route)`, which accepts in-app paths only, `DialogService.PickFolder(startDir, title)`, the native folder dialog over the calling window (returns `""` when nothing was chosen), and `DownloadService` (state, subscriptions and their CRUD, import, settings, check one/all, download now, cancel). The download state reaches the frontend as the `downloads:state` event, at most every 250 ms; it carries the settings and a subscriptions revision, and the frontend reloads the subscriptions only when that changes.
- **`main.go`**: resolves the data folders and wires everything; shutdown (yt-dlp processes first, then the media server and the cache flush) runs both in `OnShutdown` and after `app.Run()` returns.

### Frontend (FSD Architecture)

- **`app`**: Initialization layer. Contains global styles, router, and entry point; registers the middle-click and external-link handlers.
- **`pages`**: Flat page slices. Collect widgets and features to display specific routes (`HomePage`, `VideoPage`, etc).
- **`widgets`**: Large independent blocks.
  - **`VideoPlayer`**: Wrapper over Video.js with custom UI; restores the saved position.
  - **`PlaylistSidebar`**: Sidebar with a list of videos.
  - **`WindowTitleBar`**: Custom title bar (Wails runtime window controls, `--wails-draggable`).
  - **`HomeButton`**: Navigation button to return to the home page.
  - **`JustButton`**: Generic button component; `label` is the text and the tooltip, the default slot replaces the text (an icon).
  - **`StickyHeader`**: Unified sticky header for pages.
  - **`DownloadsIndicator`**: Title-bar button with the number of queued videos; pulses while checking or downloading.
  - **`DownloadQueue`**, **`SubscriptionList`**: The queue (running with progress, waiting, finished) and the subscriptions table of the Downloads page.
- **`features`**: Specific user scenarios.
  - **`PathInput`**: Choosing the library folder: path field (`Enter` opens the path), path history popup (opens on focus, click or typing, `Escape` hides it), browse button (`DialogService.PickFolder`).
  - **`SearchInput`**: Global search.
  - **`AddSubscription`**, **`DownloadSettings`**: Adding/importing playlists and the download settings form.
- **`entities`**: Business logic and data models.
  - **`useSettings`**: `useStorage`-based settings (volume, path history, sorting, progress).
  - **`useDownloads`**: Download state shared by the indicator and the Downloads page: listens to `downloads:state` once, reloads subscriptions on a new revision.
- **`shared`**: Reusable infrastructure code.
  - **`api`**: Axios client on relative `/api` URLs.
  - **`lib`**: Formatting utilities, animations, `useMuddleClickHandler` (new window), `useExternalLinks` (system browser), `libraryPath` (one text form of a Windows folder path, case-insensitive de-duplication of path lists).

## Platform quirks

Facts about Wails v3.1.0 / WebView2 on Windows that shaped the code; each was found by measurement or a live check.

- **The asset server buffers whole responses** before handing them to WebView2 (`internal/assetserver/webview/responsewriter_windows.go` in Wails). Serving a 1.4 GB video through it crashed the process (out of memory). Hence capped ranges as a fallback and the loopback media server as the main path.
- **Seeking right after load reads an MKV linearly.** The player restores the saved position immediately; Chromium then scans the file until the demuxer has its index. In 2 MB asset-server ranges that took 3–13 s per seek on a 1.4 GB file; over the loopback server 0.3–0.9 s (numbers in #6).
- **`304` becomes `500`.** The asset server rewrites `304 Not Modified` to `500` (WebView2 hangs on 304), so asset-server file responses carry no `Last-Modified`/`ETag` and conditional request headers are dropped.
- **`fetch()` across the media redirect needs CORS.** `<video>` and `<img>` follow the cross-origin redirect fine; the frontend never fetches files with `Range`.
- **`OnShutdown` does not run when the last window closes**; only `App.Quit()` triggers it. `main.go` also runs shutdown after `app.Run()` returns.
- **`target="_blank"` is not handled** by Wails: WebView2 would open a bare popup. External links go to `Browser.OpenURL`.
- **Every exported method of a bound service becomes a frontend binding**, with models for its parameter types. Services stay minimal and use `application.Get()`.
- **A cancelled file dialog is an error** on Windows: `PromptForSingleSelection` returns `cancelled by user` (the error value sits in an internal Wails package), and the JS runtime's `Dialogs.OpenFile` rejects the same way. **A start folder that does not exist makes the dialog fail to open.** `DialogService.PickFolder` checks the start folder itself and maps every failure to `""`, logging the ones that are not a cancellation.
- **A bound method learns its window from the context**: with `ctx context.Context` as the first parameter (left out of the binding), `ctx.Value(application.WindowKey)` is the calling window; `AttachToWindow` makes the dialog modal to it.
- **`wails3 dev` proxies to tcp4 `127.0.0.1`**, while Vite's default `localhost` may bind `::1` only; `vite.config.js` pins `127.0.0.1:9245`.
- **`wails3 update build-assets`** recreates `build/darwin|ios|linux` on every run (they are gitignored), and `wails3 generate icons` needs `-macfilename ""` on a Windows-only layout.
- **The console shows a `404` for `/wails/custom.js`**: an optional hook the Wails runtime always requests; the path is handled by Wails itself.
- **yt-dlp facts the downloads rely on** (yt-dlp 2026.12.06, measured in #25/#26):
  - `yt-dlp.exe` is a PyInstaller onefile binary: the bootloader starts a second `yt-dlp.exe` (Python), which starts node and ffmpeg. Killing the first process leaves the rest running, hence job objects.
  - Piped output is in the ANSI code page (cp1251) unless `--encoding utf-8` is passed; `PYTHONIOENCODING` does not help. `-J` output and `--print-to-file` files are UTF-8 either way.
  - With `archive.txt` in the working folder, `--flat-playlist -J` drops downloaded videos: 0 of 130 entries without `--no-download-archive`.
  - `--print` implies `--quiet` (and `--simulate`): it hides "Sleeping N seconds" and the post-processing lines, so downloads use `--print-to-file` instead, which does neither.
  - A video is usually two files (video and audio formats, e.g. `136+251`), and `--sleep-interval` applies before each file: one 3 MB video took 125 s, about 110 s of it pauses (#41).
  - Progress-template lines are not UTF-8 even with `--encoding utf-8` (titles come out as U+FFFD); `--print-to-file` files are UTF-8, so the title comes from there.
  - A playlist title ending in `.` became `…#` in folder names; Windows itself drops a trailing `.`, so older folders have neither. A download would start a second folder, which `FolderMismatch` catches.
- **Node's `fs.readdir` on Windows returned names sorted by bytes** (not the raw NTFS order); `os.ReadDir` matches it, and the playlist "default" sort relies on it.

## Utilities

### Course Processing Script

**Location**: `scripts/process-courses.js`

Automated tool for processing manually downloaded courses into a format compatible with video-viewer (yt-dlp emulation):

**Key Features:**

- Scanning course structure (flat or nested)
- Merging videos from nested folders into MKV with chapters
- Generating .info.json for playlists and videos
- Extracting thumbnails via ffmpeg
- Automatic removal of numbering from titles
- Idempotency (safe to run multiple times)
- Deterministic IDs (SHA-256)

**Usage** (from the repository root):

```bash
node scripts/process-courses.js /path/to/courses
node scripts/process-courses.js sample --dry-run --verbose
```

**Technical Details:**

- Uses MKV container for support of all codecs (WebM/VP8/VP9/H.264/H.265)
- Copies streams without re-encoding (`ffmpeg -c copy`)
- Chapters with correct absolute timestamps
- Skips already processed courses and files
- Completes partially processed courses

**Requirements:**

- ffmpeg and ffprobe in PATH
- Node.js v14+ (built-in modules only, no `npm install` needed)
