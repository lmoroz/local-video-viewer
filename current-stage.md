# Current Project State

## Project essence

A YouTube clone for viewing local video files downloaded with yt-dlp.
It is a Windows desktop app on [Wails v3](https://v3.wails.io/): a Go backend reads the library from disk and serves it over HTTP to a Vue 3 frontend running in WebView2.

## History

Up to 1.2.0 the app was Electron + an Express/TypeScript backend.
In 2.0.0 it was rewritten on Wails v3 + Go, tracked in the epic [#1](https://github.com/lmoroz/local-video-viewer/issues/1) and delivered in sub-issues #2–#8; the issues and their comments hold the measurements behind the decisions below.
2.3.0–2.6.0 added the yt-dlp download queue (epic [#24](https://github.com/lmoroz/local-video-viewer/issues/24)).
2.7.0 is the frontend refactor (epic [#45](https://github.com/lmoroz/local-video-viewer/issues/45), sub-issues #46–#59 and #63): player, navigation, mini-player, favorites, the Downloads table, the window and the backdrop.
2.8.0 adds deleting videos ([#82](https://github.com/lmoroz/local-video-viewer/issues/82)).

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
- **Desktop runtime**: `@wailsio/runtime` (window controls, system browser, Go bindings, events)
- **Utilities**: axios, @vueuse/core
- **Linting**: Eslint, Prettier
- **Dependencies**: `frontend/package-lock.json` is committed; install with `npm ci`, update with `npm install` / `npm audit fix` and commit the lockfile.

## Current functionality

- View the list of playlists in the selected folder.
- **Choosing the library folder**: the native folder dialog (button next to the path field), a typed or pasted path confirmed with `Enter`, or an entry of the path history. Paths are normalized (quotes, separators, drive letter), so one folder is one history entry whatever its spelling.
- Tabs on the main page: Playlists, Videos, Search. The tab and the search query live in the URL (`?tab=Search&q=...`), so Back from a video returns to the same tab and results.
- **Advanced grouping and sorting**:
  - Sort playlists and videos (by date, author).
  - Grouping videos (by date, author, **playlist**).
  - Sorting/grouping control on the Search tab.
  - Saving view settings between sessions.
- View a general list of all videos in a folder sorted by date (using metadata titles).
- Search by title: `"exact phrase"`, `+required` terms, Russian and English stemming.
- **Playlist page**: list or grid view (switch on the playlist card, `viewOptions.playlistLayout`, list by default). The grid uses the Home video cards with the position in the playlist as a badge; its columns follow the width of the list column (container queries), not the window. The playlist card with the sort and view controls stays in view (sticky) while the list scrolls.
- **One playlist sort** (`features/playlist/sort`): one value per playlist (`sortingOptions[playlistId]`): Playlist order, Newest first, Oldest first, Title A–Z, Title Z–A. The same control sits on the playlist page and in the header of the playlist sidebar on the video page; a change re-sorts both at once, and autoplay follows the order shown. A video that the playlist holds twice (two files with one ID, so one route) plays once, at its first entry; its copies are skipped. Shuffle lives on the video page: choosing a sort or moving to another playlist turns it off, and the sort control is dimmed while it is on.
- View a list of videos in a playlist (with auto-scrolling to the current video and a counter).
- **Player** (Video.js with custom controls), resuming from the saved position:
  - Fullscreen takes the player wrapper (video and custom controls) into fullscreen: `F`, `F11` or a double-click on the picture; `Esc` leaves it (handled by WebView2). The window becomes a borderless popup over the whole monitor, taskbar included; leaving restores the previous placement (normal or maximised).
  - The controls and the cursor hide after 3 s of playback without mouse movement, in fullscreen and in the page; they stay while the pointer is on the controls bar or the speed menu is open. A shortcut shows the controls but leaves a hidden cursor hidden.
  - A single click on the picture toggles play/pause after 200 ms; a double-click toggles fullscreen without a play/pause (a slow double-click undoes the first click's toggle).
  - YouTube shortcuts while the video page is in view: `Space`/`K` play/pause, `←`/`→` ±5 s, `J`/`L` ±10 s, `↑`/`↓` volume ±5 %, `M` mute, `F`/`F11` fullscreen, `T` theatre mode, `B` bookmark. Keys are matched by `KeyboardEvent.code`, so they work in any keyboard layout; input with an empty `code` falls back to `key`. Combinations with Ctrl, Alt or Meta are ignored, and so is every key while a text field has focus (text `input`, `textarea`, `select`, contenteditable); a focused range, checkbox or button does not block them. `Space` and the arrows do not scroll the page.
  - The mouse wheel over the speaker button or the volume slider changes the volume by 5 % per notch without scrolling the page.
  - Mute is separate from the volume (`settings.volume`, `settings.muted`): `M` and the speaker button restore the previous volume; `↑` and wheel up unmute, `↓` while muted only lowers the volume.
  - **Theatre mode** (the button on the controls bar or `T`, kept in `settings.theatreMode`): the player takes the full window width right under the sticky header, its height limited by the window; the video info and the chapters/playlist column follow below. Only classes change, so switching neither recreates the player nor interrupts playback. In fullscreen the theatre button reads "Exit full screen (f)" and leaves fullscreen.
- **Full chapters support**:
  - Chapters are extracted from `*.info.json` files and cached.
  - Interactive chapters sidebar with seek functionality.
  - Current chapter name displayed in video player controls.
  - Chapter markers on video timeline.
- **Smart playlist naming**: playlist titles come from `000 - *.info.json`.
- ID-based routing.
- Global "Home" button.
- Dark theme with **Glassmorphism effects** in the header.
- **Backdrop** (`widgets/app-backdrop`): a dark "orbit" space scene behind every page: the glow of a star in the top right corner, thin orbit rings, a dot grid and a static star field (seeded, generated once). The base is 84 % opaque, so the window's acrylic shows through a little. Four planets ride the rings, a dashed ring turns and the star glow breathes only on Home; elsewhere the animations pause where they stopped, so nothing jumps on return. They also pause while the window is minimised or fully covered by other windows (`visibilityState: hidden`), and there are none under `prefers-reduced-motion: reduce`. Every animation advances in `steps()` on one shared 20 Hz clock (see Platform quirks).
- **Viewing progress and watched videos** (`entities/video/model/progress.js`): the position is saved in `lvp-progress[videoKey]`, where `videoKey` is the yt-dlp ID, else the file name (the same key as in the route `/video/:playlistId/:videoId`). A video counts as watched in its last 10 s or from 95 % on. A finished video keeps its duration as the position, so it stays watched. One component (`entities/video/ui/VideoProgress.vue`) draws the bar and the "✓ Watched" mark on the Home cards (Videos, Search), the playlist list and grid, and as a check mark in the video page sidebar. The player starts a watched video from the beginning, and watching it again updates the position as usual.
- **Back navigation** (`shared/lib/backNavigation.js`): the header arrow, the mouse back button, `Alt+←` and the keyboard BrowserBack key all go back to the page the first video of a chain was opened from (playlist, the Home Videos or Search tab, Favorites). Moving from video to video (a click in the playlist sidebar, autoplay) replaces the history entry, so it keeps that page as its `history.state.back`. With no page behind (a window opened with a middle click), Back replaces the entry with the route's `meta.parent`: video → its playlist → Home; Downloads and Favorites → Home. The label next to the arrow names the target (`meta.label`: Videos, `Search: <query>`, Home, the playlist or video title, Downloads, Favorites). `Alt+→`, BrowserForward and the mouse forward button go forward.
- **Scroll restoration** (`shared/lib/scrollRestoration.js`): the pages scroll in `div.wrapper`. Its position is kept per route path and restored on Back/Forward on Home (per tab and query) and on the playlist page once their data is rendered; any other page opens at the top. The position is kept as an anchor (the first content link at the top of the view, its index among links to the same video — a playlist can list one video twice — and its offset), because cards with `content-visibility: auto` change the scroll height as they render. Positions live in memory and do not survive a reload.
- **Mini-player** (`features/mini-player`): opened from a video page, Downloads and Favorites keep the same `<video>` playing in a 320 px 16:9 player in the bottom-right corner, without a reload or a gap in the sound. It has play/pause, close (stops the video and drops the video page behind) and expand; expand or a click on the picture returns to the video page, through history when the overlay page was opened from it. The player shortcuts are off in the mini-player, and fullscreen is left when it starts. Autoplay in the mini-player moves to the next video of the playlist without leaving the page; Back to the entry the page was opened from then replaces it with the video that plays. Theatre mode and the video page's scroll position survive the round trip. Going to a page without the mini-player (Home, a playlist) stops the video at once. While it is shown, `body.mini-player-shown` gives the scrolling areas (`div.wrapper`, the Downloads sidebar) a bottom padding `--mini-player-reserve`, so their end scrolls above the player.
- **Deleting videos** (#82): a bin on the rows and cards of the playlist page and a "Delete" button on the video page. The confirmation names the metadata files, the size and the `archive.txt`; the files go to the Recycle Bin, or are deleted permanently after a second question when Windows cannot recycle the video. yt-dlp skips the video from then on. The playlist card's "N deleted" opens the list with "Allow download"; the Downloads table shows the number under "Disk". The favorite entry and the saved progress stay.
  - Every window drops the video on `library:video-deleted`. When it is the one in view, the video page goes on to the next video with Auto-play on, and Back with it off or after the last one; the mini-player moves on or closes.
- **Favorites** (`#/favorites`, the star button with a counter in the title bar): favorite videos and timecode bookmarks inside videos, stored by the Go side in `favorites.v1.json` in the data folder and shared by every window.
  - The star sits on video cards (Home Videos and Search, the playlist grid: bottom left on the thumbnail, shown on hover and always on starred videos), in the rows of the playlist list and on the video page ("Add to favorites" / "Favorite" next to the author and date). A click does not open the video, and a middle click does not open a window.
  - Bookmarks on the video page: a button on the controls bar, a "Bookmark" button under the player, a button in the panel header, or `B`. The default note is the chapter title at that point. A bookmark added with a button opens its note for editing (`Enter` or leaving the field saves, `Escape` keeps the chapter title); one added with `B`, in fullscreen or while the panel is off screen shows "Bookmark added at 1:03" in the player instead. The "Bookmarks" panel sits above the chapters (a click seeks, the pencil edits the note in place, the bin deletes); amber markers on the timeline snap the cursor within 6 px, show the note in the tooltip and seek exactly to the bookmark.
  - The Favorites page lists entries from every library, newest first (by the last star or bookmark): thumbnail with progress and duration ("Playing" for the video in the mini-player), title, playlist, author, library folder ("Other library" when it is not the current one), bookmarks with time and note. The star toggles; an entry unstarred or emptied on the page stays in place, dimmed, with "Removed · Undo" (a deleted bookmark with "Deleted · Undo") until the page is left, so a second quick click never hits the next entry (#77). The bin removes the entry, after a second click ("Remove with N bookmarks?") when it has bookmarks. Entries whose video file is gone are greyed out ("Unavailable: the video file is not found") and do not open; their star and bin still work.
  - An entry opens its video with its playlist (`push`: Back returns to Favorites). A bookmark adds `?t=<seconds>`: the player starts there instead of the saved position, or seeks in place when that video already plays in the mini-player; the page then drops `t` from the history entry.
- **Portable mode**: with `portable.txt` next to the exe, settings, progress, favorites, the window placement and the metadata cache live in `data\` beside it; an unwritable folder falls back to `%APPDATA%` with a warning.
- **Desktop window**: frameless with an acrylic backdrop and a custom title bar; middle click on an in-app link opens it in a new window; external links open in the system browser.
  - A double-click on the title bar maximises or restores the window; dragging a maximised window by the title bar restores it under the cursor. The maximise button shows the restore glyph and the "Restore" tooltip while the window is maximised.
  - The main window reopens with its size, position and maximised state (`window.v1.json` in the data folder); a minimised or fullscreen state is not saved. A saved placement that is no longer on the monitors (less than half of it visible, or the title bar out of reach) gives the default centred 1280×800 window. Windows opened with a middle click keep the default placement.
- **Video descriptions** (from `*.description`) are escaped before URLs become links (`http(s)` only, escaped in `href` and text) and newlines become `<br>`; the production CSP has `script-src 'self'` (no `'unsafe-inline'`).
- **Downloads** (`#/downloads`, the cloud button in the title bar shows how many videos are queued):
  - Subscriptions: a playlist URL (YouTube playlist, YouTube channel tab, a playlist of another site such as Rutube) + the folder yt-dlp runs in; added by hand or imported from the current library (`000 - *.info.json`).
  - A check lists the playlist on YouTube and compares it with `archive.txt`; playlists with missing videos are downloaded by yt-dlp with the user's `yt-dlp.conf`, up to N playlists at once (setting, 1–5).
  - The subscriptions table fills the width left of a fixed sidebar (queue, adding, settings; it scrolls on its own). Count columns: on disk, on YouTube, unavailable, to download, local only (on disk but unavailable on YouTube or no longer in the playlist; all local videos of a playlist that is not accessible).
  - Sorting: the first column has two buttons, Title and Folder (A→Z first, ties broken by the other one); the count columns and Checked start with the largest values; the third click returns to the default order (folder, then title). Text is compared with `Intl.Collator` (numeric, base sensitivity).
  - The toolbar (title, filter, status select, Check all, the action error line) stays under the page header, and the table header under the toolbar, while the rows scroll; both get a background only while pinned. The table header is pinned only when the whole table fits the card (a window from about 1205 CSS px wide); in a narrower window the table scrolls sideways and only the toolbar is pinned.
  - Per subscription: status (up to date, not complete, not accessible: YouTube says "does not exist" for a deleted playlist and for one private to another account than the cookies', folder conflict, folder renamed), "Auto" switch (off by default: checks only report and the Download button starts it; on: new videos download after every check), check now, download now, unsubscribe (files stay).
  - When yt-dlp would download into a differently named folder (title renamed on YouTube, or a trailing `.` that yt-dlp now turns into `#`), the check renames the existing playlist folder to that name first; if both folders exist, the playlist is shown as a conflict and not downloaded.
  - Private and deleted videos are skipped, not reported as errors: the check counts YouTube entries without a title as unavailable, a download leaves out the unavailable videos that are not in `archive.txt`, and the remaining yt-dlp errors about private, removed, members-only or not yet started videos show as a grey "N skipped (private/deleted)" line with the list in its tooltip. A download that failed only on such videos counts as finished.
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
├── main.go                   # Wails app: data paths, cache, indexer, API, media server, stores, windows, shutdown
├── go.mod / go.sum           # Go module (Go 1.26, Wails v3.1.0)
├── Taskfile.yml              # wails3 build / dev / package tasks
├── internal/
│   ├── appdata/              # Data folders: user profile, or next to the exe in portable mode
│   ├── downloads/            # yt-dlp playlist subscriptions, missing-video check, download queue
│   ├── favorites/            # Favorite videos and timecode bookmarks (favorites.v1.json)
│   ├── library/              # *.info.json cache (LRU, persisted) and the library indexer
│   ├── search/               # Title search, RU/EN stemming
│   ├── api/                  # REST API on the asset server, loopback media server
│   ├── trash/                # Recycle Bin (IFileOperation) and permanent deletion
│   ├── windowstate/          # Saved main window placement (window.v1.json), on-screen check
│   └── desktop/              # Window options, main window placement, bound services (window, dialog, downloads, favorites)
├── build/
│   ├── config.yml            # Product info and version (source of exe/installer metadata)
│   ├── appicon.png           # App icon source
│   ├── Taskfile.yml          # Common build tasks
│   └── windows/              # Windows icon, manifest, exe metadata, NSIS installer script, portable.txt
├── frontend/                 # Vue 3 + Vite (FSD)
│   ├── bindings/             # Generated Go bindings (wails3 generate bindings)
│   ├── public/               # Static resources
│   ├── src/
│   │   ├── app/              # App.vue (page layer + video layer), main.js, router, global styles
│   │   ├── entities/         # settings (useSettings), video (VideoInfo, progress, VideoProgress),
│   │   │                     # downloads (useDownloads), favorites (useFavorites, libraryAccess)
│   │   ├── features/         # filesystem (PathInput), search (SearchInput), downloads (add, settings),
│   │   │                     # playlist/sort, favorites/toggle-star, video/delete, mini-player
│   │   ├── pages/            # home, playlist, search, video, downloads, favorites
│   │   ├── shared/           # api client, lib (utils, animations, link handlers, back navigation,
│   │   │                     # scroll restoration, libraryPath), ui
│   │   └── widgets/          # video-player, playlist-sidebar, chapters-sidebar, bookmarks-sidebar,
│   │                         # sticky-header, home-button, list-card, video-list, window-title-bar,
│   │                         # just-button, downloads-indicator, favorites-indicator, download-queue,
│   │                         # subscription-list, app-backdrop
│   ├── index.html
│   ├── vite.config.js        # Vite, CSP, Wails plugin, @bindings alias
│   ├── package.json
│   └── package-lock.json     # Committed: npm ci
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

- **`internal/appdata`**: picks the data folders (`DataDir` holds `cache`, the download store, the favorites and the window placement). Without `portable.txt` next to the exe: the cache in `%APPDATA%\LocalVideoViewer\cache`, the WebView2 profile at the Wails default. With it: `data\cache` and `data\webview` next to the exe (`Windows.WebviewUserDataPath`), after proving the folder is writable; otherwise it falls back to the profile and `main.go` shows a warning dialog.
- **`internal/library`**
  - `MetadataCache`: parsed `*.info.json` by path, valid while file mtime and size match; LRU of 15000 entries; persisted to `metadata-cache.v1.json` in the cache folder chosen by `appdata` with a debounced atomic write; `Close` flushes and waits for an in-flight save.
  - `Indexer`: playlists (folders with a `000 - ` file), playlist videos, a recursive list of all videos (newest first), playlist lookup and per-playlist cache clearing. One playlist ID rule everywhere: the `id` of `000 - *.info.json`, else the first `[ID]` in the first `000 - ` file name. One video ID rule in every list (`videoID`): the `id` of the video's info file, else the first `[ID]` in its file name; the frontend keys a video without either by file name and still reads progress saved under the file name (#77). Concurrency is a semaphore taken only around single filesystem/cache operations, so nested scans cannot deadlock. The playlist page's videos carry the text of their `*.description` file (the global list does not).
  - `VideoFiles(path)`: the files of one video, by its path (an ID can occur twice in a folder). Metadata is what yt-dlp writes next to the video: `base` + a known ending (`sidecarRest`); other files stay. Two videos with one base name (`.mkv` + `.mp4`) share the metadata, so it is left out then.
- **`internal/search`**: query parsing, scoring (phrase 100, word 50, stem 30, substring 10), ranking (score, upload date, en-US collation). Stemming keeps exact parity with the former Node backend.
- **`internal/api`**: `/api/playlists`, `/api/playlist/{id}`, `DELETE /api/playlist/{id}/cache`, `/api/videos`, `/api/search`, `/api/file`. Files are served only for absolute paths inside libraries scanned in the current session.
  - Files are opened with `FILE_SHARE_DELETE` (`openShared`), so a video can be deleted while it is streamed; the open handle keeps working.
  - Media server: `127.0.0.1`, random port, random per-run path token, `Host` check, GET/HEAD only. If it cannot start, `/api/file` serves files itself in 2 MB ranges.
- **`internal/downloads`**: keeps yt-dlp playlists up to date (epic #24).
  - `Store`: subscriptions (playlist URL + the parent folder yt-dlp runs in) and download settings in `downloads.v1.json` in `DataDir`, written atomically on every change; an unreadable file is moved aside as `.corrupt-<time>`.
  - Subscription ID (`ParseSubscriptionURL`, JSON `playlistId` for compatibility with 2.3.0 stores): the playlist ID for a YouTube playlist; the canonical tab URL for a YouTube channel tab (handle in lower case, a channel without a tab → `/videos`, tabs `videos|shorts|streams|podcasts`); the URL without fragment and trailing slash for another site. Mixes, single videos and other YouTube pages are rejected.
  - Import: walks a library folder for `000 - *.info.json` with `_type: playlist` and a URL that `ParseSubscriptionURL` accepts; a metafile without a title (Rutube) takes the folder name.
  - `Check`: `yt-dlp --flat-playlist --dump-single-json --no-download-archive` in the parent folder, diffed with its `archive.txt`; private/deleted entries (downloaded or not) and upcoming premieres are counted apart. A YouTube entry without a title counts as unavailable, like the `[Private video]`-style placeholders (yt-dlp 2026.12 lists private and deleted videos untitled); the check remembers the unavailable IDs that are not in `archive.txt`. The video files of the playlist folder are counted, and those whose `[id]` is not an available entry are "local only". A failed check still counts the local files (all local-only when YouTube says the playlist does not exist). `--print-to-file "%(filename)s"` gives the folder yt-dlp will use (unknown when the flat listing has no playlist title: the names then say `NA`); when it differs from the existing playlist folder (`FolderMismatch`), the manager renames the existing folder to it (never merging: if both exist, the playlist is not queued).
  - `Queue`: up to N playlists (1–5) download at once; when one finishes, the next queued one starts; changing N applies at once. A download is the manual `yt-dlp <url>` in the parent folder, so the user's `yt-dlp.conf` decides names and the archive; the app only adds output flags (progress templates for downloads and post-processing, `--print-to-file` start/done marks read from a temp file, `--encoding utf-8`, `--no-simulate`). It reads yt-dlp's own lines too ("Downloading item N of M", "Downloading 1 format(s): 136+251", "Sleeping N seconds"), so the current video has a phase: preparing, sleeping (with the end of the pause), downloading file i of n (video/audio), processing (Merger, Metadata, EmbedThumbnail, MoveFiles).
  - Skipping unavailable videos: when the check left unavailable IDs, the download adds `--match-filters "id!='…' & …"` (at most 300 IDs), so yt-dlp skips them at the flat stage without a request. Several `--match-filters` are OR-ed, so it first runs `yt-dlp -v --no-cookies --no-cookies-from-browser` in the same folder (about 1.5 s, no network): if a loaded config has a `--match-f…` option or the output is not recognised, the filter is not added. `ERROR:` lines about private, removed or terminated, members-only and not yet started videos become `skip` events (ID, reason, yt-dlp text); geo blocks, sign-in prompts (age, bot check) and everything else stay errors. A run with exit status 1 caused only by skipped videos is not failed. `JobState`/`FinishedJob` carry `skipped` (count) and `skippedVideos` (the first 50); skipped videos count neither as downloaded nor as remaining.
  - `Manager`: check → record the outcome → queue (only when the subscription has `Auto` on, off by default; `Download` queues it anyway); after a download the missing count is recounted from `archive.txt`; subscription and settings changes bump a revision carried in the state; `StartCheckAll` runs one full check at a time in the background (`StartupCheck` applies the settings on start, wired to `ApplicationStarted` in `main.go`); `Close` kills every yt-dlp process tree.
  - Deleted videos (#82): `IdentifyVideo` finds the `archive.txt` line of a file (`extractor_key` and `id` of its `*.info.json`, else the ID in the name for a YouTube playlist). `ExcludeVideo` appends it before the file is deleted, under the lock yt-dlp takes, and refuses while a running yt-dlp is going to download the video (it has read the archive already). `VideoDeleted` adds the mark (`DeletedVideo`, `deleted` in `downloads.v1.json`) once no copy of the video is left in the folder and recounts the local videos. `AllowDownload` turns the line into a comment of the same length (`#youtube<id>`), so the archive is never rewritten, and drops the mark. A check drops the marks of videos that are back in the folder.
  - Every yt-dlp process runs hidden in its own job object (`KILL_ON_JOB_CLOSE`), started suspended and resumed only after the assignment; cancel and shutdown terminate the job.
- **`internal/favorites`**: favorite videos and timecode bookmarks (#54).
  - `Store`: `favorites.v1.json` in `DataDir`, written atomically on every change; an unreadable file or one of another format version is moved aside as `.corrupt-<time>` and the store starts empty. Memory changes only after a successful write; a change that changes nothing writes nothing and emits nothing. A loaded file is sanitised (keys recomputed, duplicates and invalid entries dropped, bookmarks sorted with unique IDs).
  - Entry key: `NormalizeDir(dir)` in lower case + `|playlistId|videoId`, the video page route `/video/{playlistId}/{videoId}?dir={dir}` (`videoId` is the yt-dlp ID, else the file name). `NormalizeDir` mirrors `frontend/src/shared/lib/libraryPath.js`, so the frontend computes keys itself and finds a card's entry without a call. One entry per video whatever the spelling of the library folder; IDs are compared exactly and may not contain `|`.
  - An entry holds a snapshot of the video for the Favorites page (folder, playlist ID and title, video ID, title, author, duration, thumbnail and file paths), the star with `starredAt`, `addedAt`, and bookmarks `{id, seconds, note, addedAt}` sorted by position. An entry with neither star nor bookmarks is deleted. Every `SetStarred`/`AddBookmark` refreshes the snapshot: empty fields keep the stored values, and paths that differ only in case keep the first spelling. Validation: `dir` absolute, file and thumbnail paths absolute and inside it, duration and seconds finite and ≥ 0 (seconds rounded to milliseconds), notes trimmed, at most 500 characters; an invalid call is rejected to the frontend.
  - `Missing(ctx, entries)`: the keys of entries whose video file is gone. It stats each library folder first (a missing folder or drive marks all its entries without a stat per file), runs a goroutine per folder and returns as soon as the context is cancelled. 305 entries take 3.5–3.8 ms.
- **`internal/atomicfile`**: the atomic write behind every store and the metadata cache (temp file, then rename over the target). Windows refuses the rename while another process (antivirus, the search indexer, a reader) holds the target open for a moment, so `ERROR_ACCESS_DENIED` and `ERROR_SHARING_VIOLATION` are retried up to 10 times within about 1 s (#77: 56 failures in 2100 writes with a concurrent reader before, 0 after).
- **`internal/trash`**: `Recycle` (the shell's `IFileOperation` with a progress sink, see "Platform quirks") and `Remove`, both retried for about 0.75 s while another program holds the file. `ErrNotRecyclable`: Windows would delete the file permanently; it stays.
- **`internal/windowstate`**: the main window placement (#47) in `window.v1.json` in `DataDir`: the normal (restored) bounds in physical pixels and the `maximised` flag, written atomically. An unreadable or implausible file is logged and overwritten by the next save. `Rect.OnScreen`: at least half of the rectangle lies on the monitors' work areas, and its top 32 px (the title bar) lies vertically within one work area and is visible at least 120 px wide.
- **`internal/desktop`**: `WindowOptions` (frameless, translucent, acrylic, 1280×800 DIP), `OpenMainWindow` and five bound services: `WindowService.OpenWindow(route)`, which accepts in-app paths only, `DialogService.PickFolder(startDir, title)`, the native folder dialog over the calling window (returns `""` when nothing was chosen), `LibraryService` (`PreviewDeletion`, `DeleteVideo(path, permanent)`, `DeletedVideos(dir, playlistID)`, `AllowDownload`), `DownloadService` (state, subscriptions and their CRUD, import, settings, check one/all, download now, cancel) and `FavoritesService` (`List`, `SetStarred(video, starred)`, `AddBookmark(video, seconds, note)`, `UpdateBookmark(key, id, note)`, `RemoveBookmark(key, id)`, `Missing()`).
  - The download state reaches the frontend as the `downloads:state` event, at most every 250 ms; it carries the settings and a subscriptions revision, and the frontend reloads the subscriptions only when that changes.
  - `DeleteVideo` works on files inside scanned libraries only: exclude in `archive.txt`, delete the video, then its metadata (a video in use keeps them), mark, emit `library:video-deleted` (`{path, folder}`) to every window.
  - `favorites:changed` carries the whole list after every change, to every window; it is emitted under the store's lock right after the commit, so windows get the lists in commit order.
  - `OpenMainWindow` runs from an `ApplicationStarted` listener. With a saved placement that is on screen, it creates the window hidden at the DIP equivalent of the saved bounds (on the right monitor, so with its DPI), applies the exact bounds with `SetPhysicalBounds`, then `Maximise()` if it was maximised, then `Show()`. It saves the placement after `WindowDidMove`/`DidResize`/`Maximise`/`UnMaximise`/`Restore` (debounced 500 ms) and in the `WindowClosing` hook, which runs before the listener that destroys the window. A minimised or fullscreen window keeps the last saved state; a maximised one keeps its last normal bounds. Windows from `WindowService.OpenWindow` are not tracked.
- **`main.go`**: resolves the data folders and wires everything; the main window is opened from `ApplicationStarted`; shutdown (yt-dlp processes first, then the media server and the cache flush) runs both in `OnShutdown` and after `app.Run()` returns.

### Frontend (FSD Architecture)

- **`app`**: Initialization layer. Contains global styles, router, and entry point; registers the middle-click and external-link handlers.
  - `App.vue` renders `AppBackdrop`, the title bar and two `router-view`s in `div.wrapper`: the page layer (fade out-in, `keep-alive` for `HomePage`) for every page but the video page, and the video layer (`<router-view :route="layerRoute">`). For a video route the page layer shows the empty marker `VideoPageSlot`; it mounts once the previous page has faded out, the cue for the video layer to show the video page. Behind a page with `meta.keepsVideo` the video layer keeps the last video route, so the same `VideoPage` instance stays mounted and becomes the mini-player.
  - Router meta: `label(route, title)` names a page in the Back label, `parent(route)` is where Back goes with no page behind, `keepsVideo` marks Downloads and Favorites. Page transitions (`shared/lib/animations.js`, `@okikio/animate` default) take 1 s each, out-in.
- **`pages`**: Flat page slices. Collect widgets and features to display specific routes (`HomePage`, `PlaylistPage`, `VideoPage`, `DownloadsPage`, `FavoritesPage`). `VideoPage` takes its parameters from props (`?t=` is `startAt`), keeps the raw playlist order and derives the sidebar list from it, the shared sort and shuffle; in the mini-player its root is `visibility: hidden; height: 0; overflow: hidden` and the player `position: fixed`.
- **`widgets`**: Large independent blocks.
  - **`VideoPlayer`**: Wrapper over Video.js with custom UI: fullscreen of the wrapper (`useFullscreen`), auto-hiding controls and cursor, shortcuts on `window` (off with the `mini` prop), wheel volume, separate mute, the theatre button (`theatre` prop, `toggleTheatre` event), the mini-player controls, the bookmark button and amber bookmark markers; restores the saved position, or starts at `?t=`.
  - **`PlaylistSidebar`**: Sidebar with a list of videos; its links replace the history entry; the shared sort control sits in its header.
  - **`ChaptersSidebar`**, **`BookmarksSidebar`**: Chapters and bookmarks of the video (seek; edit and delete bookmarks); the bookmarks panel sits above the chapters and shows when the video has a bookmark.
  - **`WindowTitleBar`**: Custom title bar (Wails runtime window controls). The caption is handled in the page (`lib/useWindowCaption.js`): a press that moves more than 4 CSS px sends `wails:drag` through `System.invoke`, a press with an even `MouseEvent.detail` calls `Window.ToggleMaximise()`; there is no `--wails-draggable`. The maximise button follows `Window.IsMaximised()` and the `common:WindowMaximise`/`WindowRestore`/`WindowUnMaximise` events.
  - **`HomeButton`**: Navigation button to return to the home page.
  - **`JustButton`**: Generic button component; `label` is the text and the tooltip, the default slot replaces the text (an icon).
  - **`StickyHeader`**: Unified sticky header for pages; the Back arrow uses `goBack` and `useBackLabel` (no `to` prop: the fallback is the route's `meta.parent`).
  - **`ListCard`**, **`VideoList`**: Video cards (thumbnail, duration, progress, star, optional playlist position) and the grouped card list of Home; the cards use `content-visibility: auto`.
  - **`DownloadsIndicator`**, **`FavoritesIndicator`**: Title-bar buttons: the number of queued videos (pulses while checking or downloading); the number of videos in Favorites, with videos and bookmarks counted in the tooltip (opens `#/favorites`).
  - **`DownloadQueue`**, **`SubscriptionList`**: The queue (running with progress, waiting, finished, skipped videos) and the subscriptions table of the Downloads page (Title/Folder and column sorting, sticky toolbar and header; `--page-header-height` comes from `DownloadsPage`).
  - **`AppBackdrop`**: The backdrop (`StarField`, `lib/stars.js`), mounted in `App.vue` outside both `router-view`s, `position: fixed; z-index: -1`; animated only with the `animated` prop (route `Home`) and a visible document.
- **`features`**: Specific user scenarios.
  - **`PathInput`**: Choosing the library folder: path field (`Enter` opens the path), path history popup (opens on focus, click or typing, `Escape` hides it), browse button (`DialogService.PickFolder`).
  - **`SearchInput`**: Global search.
  - **`AddSubscription`**, **`DownloadSettings`**: Adding/importing playlists and the download settings form.
  - **`playlist/sort`**: `usePlaylistSort(playlistId)` (a writable computed over `sortingOptions[playlistId]`) and `PlaylistSortSelect`, used on the playlist page and in the playlist sidebar.
  - **`favorites/toggle-star`**: `StarToggle` on cards, playlist rows and the video page.
  - **`video/delete`**: `DeleteVideoButton`, `DeleteVideoDialog` and `DeletedVideosDialog` (native modal `<dialog>`s, one per page, opened with `open()`), `useDeletedVideos`.
  - **`mini-player`**: `useVideoLayer` (for `App.vue`: follows navigation, keeps the video route behind a `meta.keepsVideo` page, restores the video page's scroll position, toggles `body.mini-player-shown`), `useMiniPlayer` (for the video page: `isMini`, expand, close, autoplay without leaving the page), `VideoPageSlot`. The "back to the entry the overlay was opened from → the video that plays" replacement applies only to Back/Forward.
- **`entities`**: Business logic and data models.
  - **`useSettings`**: `useStorage`-based settings (volume, muted, path history, autoplay, theatre mode, sorting, view options, progress).
  - **`video`**: `VideoInfo` (title, author, date, description; an `actions` slot holds the star), `model/progress.js` (`videoKey`, the watched rule, card state, `markWatched`), `VideoProgress` (bar and watched mark), `model/nextVideo.js` (what autoplay and the deletion of the video in view go on to), `model/deletion.js` (`onVideoDeleted`, for every page with a list of videos).
  - **`useDownloads`**: Download state shared by the indicator and the Downloads page: listens to `downloads:state` once, reloads subscriptions on a new revision.
  - **`favorites`**: `useFavorites`, one reactive store per window: `List` once, then the whole list from every `favorites:changed` (an event that arrives before the `List` answer wins); `favoriteKey` (the Go key), `isStarred`, `bookmarksOf`, `snapshotOf`, newest-first order. `libraryAccess.js`: one `GET /api/playlist/{id}?dir=` per library folder before showing its thumbnails, which registers that library for `/api/file`.
- **`shared`**: Reusable infrastructure code.
  - **`api`**: Axios client on relative `/api` URLs.
  - **`lib`**: Formatting utilities (`formatDescription` escapes the description), animations, `useMuddleClickHandler` (new window), `useExternalLinks` (system browser), `libraryPath` (one text form of a Windows folder path, case-insensitive de-duplication of path lists), `backNavigation` (`goBack`, `useBackLabel`, the Back keys and mouse buttons), `scrollRestoration` (per-route anchor positions of `div.wrapper`).

## Platform quirks

Facts about Wails v3.1.0 / WebView2 on Windows that shaped the code; each was found by measurement or a live check.

- **The asset server buffers whole responses** before handing them to WebView2 (`internal/assetserver/webview/responsewriter_windows.go` in Wails). Serving a 1.4 GB video through it crashed the process (out of memory). Hence capped ranges as a fallback and the loopback media server as the main path.
- **Seeking right after load reads an MKV linearly.** The player restores the saved position immediately; Chromium then scans the file until the demuxer has its index. In 2 MB asset-server ranges that took 3–13 s per seek on a 1.4 GB file; over the loopback server 0.3–0.9 s (numbers in #6).
- **`304` becomes `500`.** The asset server rewrites `304 Not Modified` to `500` (WebView2 hangs on 304), so asset-server file responses carry no `Last-Modified`/`ETag` and conditional request headers are dropped.
- **`fetch()` across the media redirect needs CORS.** `<video>` and `<img>` follow the cross-origin redirect fine; the frontend never fetches files with `Range`.
- **`/api/file` only serves libraries scanned in the current session.** A thumbnail of a library not opened yet gets `404` until the API is asked about that library; the Favorites page sends one `GET /api/playlist/{id}?dir=` per library folder (10–21 ms), which registers it (#54).
- **Wails 3.1.0 resizes a frameless window from JS** (the cursor near an edge, then a press): a press on the `div.wrapper` scrollbar is taken by the scrollbar and never reaches it, so the right edge and the bottom-right corner did not resize (also on 2.6.0). Transparent zones (5 px along the right edge, 15×15 px in the corner) take those presses outside a maximised window (#75). `GetFlag('system.resizeHandleWidth')` returns `undefined` (the flags are nested), so the zones use the runtime's fallback sizes.
- **A middle press outside a link starts Chromium's autoscroll**, which swallows the next middle click: the star overlay on cards cancels `mousedown.middle` (#77).
- **`OnShutdown` does not run when the last window closes**; only `App.Quit()` triggers it. `main.go` also runs shutdown after `app.Run()` returns.
- **`taskkill` without `/F` closes one window per call**: with two windows open the app lives until the second call. After the app exits, its WebView2 process keeps the debug port for a few more seconds.
- **`target="_blank"` is not handled** by Wails: WebView2 would open a bare popup. External links go to `Browser.OpenURL`.
- **Every exported method of a bound service becomes a frontend binding**, with models for its parameter types. Services stay minimal and use `application.Get()`.
- **Events over 8 KB of JSON are delivered by reference**: Wails v3.1.0 sends smaller payloads inline through eval and larger ones as a fetch from the asset server, one per window. `favorites:changed` with 305 entries is 152 KB (#54).
- **A cancelled file dialog is an error** on Windows: `PromptForSingleSelection` returns `cancelled by user` (the error value sits in an internal Wails package), and the JS runtime's `Dialogs.OpenFile` rejects the same way. **A start folder that does not exist makes the dialog fail to open.** `DialogService.PickFolder` checks the start folder itself and maps every failure to `""`, logging the ones that are not a cancellation.
- **A bound method learns its window from the context**: with `ctx context.Context` as the first parameter (left out of the binding), `ctx.Value(application.WindowKey)` is the calling window; `AttachToWindow` makes the dialog modal to it.
- **Browser accelerator keys are off.** Wails calls `PutAreBrowserAcceleratorKeysEnabled(false)`, so `Alt+←`/`Alt+→`, `F5`, `Ctrl+F` and the other browser shortcuts do nothing by themselves; `backNavigation.js` handles `Alt+←`/`Alt+→`. The mouse back button (XBUTTON1) still makes WebView2 go back by itself: the app calls `preventDefault()` on `mouseup` with `button === 3`, otherwise Back would take two steps. `Esc` still leaves HTML fullscreen (#48, #52).
- **HTML fullscreen makes the window a `WS_POPUP` over the whole monitor**, taskbar included; leaving restores the previous placement, normal or maximised. `requestFullscreen()` rejects with `TypeError: not granted` while the window is not in the foreground, even with user activation (it shows in CDP checks).
- **Input without a scan code** (SendKeys, `keybd_event` without a scan code) arrives with an empty `KeyboardEvent.code`; the player falls back to `key`.
- **Window sizes are DIP.** Window options, `Position()`, `Size()` and `Bounds()` are in DIP: the default 1280×800 is a 1280×800 CSS px viewport, 1600×1000 physical pixels at 125 % (a maximised window on 2560×1440 is 2048×1087 CSS px). A DIP round trip at 125 % cannot hit every physical pixel (1603 px → 1282 DIP → 1602.5 px), so exact bounds need `SetPhysicalBounds` on an existing native window. A window created before `app.Run()` is created asynchronously, so the main window is created in `ApplicationStarted`, where `NewWithOptions` creates it synchronously (#47).
- **`--wails-draggable` starts the OS move loop on the first pixel of movement**, with no threshold: a 1–2 px jitter turns the first click of a double-click into a tiny drag and the double-click is lost. WebView2 `app-region: drag` (`NonClientRegionSupport`) loses a 2 px jittered double-click the same way. So the caption is handled in the page (4 px threshold → `wails:drag`, even `MouseEvent.detail` → `ToggleMaximise()`). `wails:drag` posts `WM_NCLBUTTONDOWN` with `lParam = 0`, so the window trails the cursor by the distance before the threshold; at the end of a caption drag Wails emits `WindowEndResize`, not `WindowEndMove` (#47).
- **A Wails window is created without `WS_VISIBLE`**, and its `run()` blocks in `Chromium.Embed` (60 s timeout) until the WebView2 controller exists; a non-hidden window is shown on `NavigationCompleted`. If WebView2 does not start, the process lives without a window (seen once in a scripted quick restart, not in 66 later ones).
- **A `<video>` taken out of the document is paused** (HTML spec), so `keep-alive` cannot keep a video playing behind another page: the video page stays mounted under the mini-player. It is hidden with `visibility: hidden; height: 0; overflow: hidden`: `display: none` on an ancestor would hide the fixed player too, and `transform`, `filter` or `backdrop-filter` on an ancestor would make `position: fixed` relative to that ancestor.
- **`useRoute()` inside the video page under the mini-player returns the current route** (Downloads): vue-router 4.6 provides `useRoute()` from the app-level `routeLocationKey`, and `router-view :route` replaces only `routerViewLocationKey`. The video page takes its parameters from props.
- **`content-visibility: auto` without `contain-intrinsic-size` makes an unrendered card 2 px tall**, so the scroll height depends on what has rendered (Home Videos, 1167 cards: 29 442 px at the top, 53 909 px after jumping to the end), and a restored `scrollTop` 15000 showed card #876 instead of #172. `contain-intrinsic-size: auto 324px` missed by a row and fits one window width only; dropping `content-visibility` made the Videos tab switch 290–360 ms instead of 140–190 ms. Hence the anchor-based restore (#52).
- **`focus()` scrolls `div.wrapper`** to a field in the right column, taking the player off screen with it; the bookmark note field uses `focus({ preventScroll: true })` and is focused only when it is visible.
- **`useStorage` does not merge new defaults into a saved object** (`mergeDefaults` is off): existing profiles have `theatreMode` and `muted` undefined until first set, so the code reads them through `Boolean(...)`.
- **`backdrop-filter` makes every animated frame under glass expensive.** An animated layer under elements with `backdrop-filter` (cards, headers, the title bar) re-renders their blur on each frame in which something below changes: about 22 % GPU (RX 7800 XT, 100 Hz display) and half a core in the GPU process, for four 5 px planets as much as for full-screen clouds; with the filters off, 1.2 %. Chromium produces no frame while a stepped value does not change, so the backdrop animates in `steps()` on one shared 20 Hz clock: 4.5 % GPU. The steps must share their phase: all animations start in the same render and their durations and delays are multiples of 50 ms; groups out of phase doubled the load (9 %). An implicit `from` in `@keyframes` takes the element's static `transform` (the planets' reduced-motion fallback), so `bd-spin` sets `from` explicitly (#58).
- **A window fully covered by other windows gets `document.visibilityState === 'hidden'`**, as a minimised one does: `requestAnimationFrame` stops, `Page.captureScreenshot` hangs and scroll-state queries are not re-evaluated. Bring the window to the front before CDP checks (#56, #58).
- **DWM drops acrylic on inactive windows**: an inactive window shows a solid colour where the blurred desktop was; the backdrop's 16 % translucency shows the desktop only on the active window (#58).
- **WebView2 here is Chromium 159**: sticky `<thead>`, `container-type: scroll-state` and `@container scroll-state(stuck: top)` work (the Downloads table).
- **A lone Alt press puts the frameless window into the system menu mode**: the video keeps playing, but the DevTools endpoint does not answer until `Esc` or a click. Live-check scripts must not tap Alt to take the foreground.
- **The video description comes from the `*.description` file**, not from `description` in `*.info.json`; `formatDescription` escapes it before rendering it with `v-html`. Wails v3.1.0 puts no inline scripts into the window, so the production CSP is `script-src 'self'` (#63).
- **`wails3 dev` proxies to tcp4 `127.0.0.1`**, while Vite's default `localhost` may bind `::1` only; `vite.config.js` pins `127.0.0.1:9245`.
- **`wails3 update build-assets`** recreates `build/darwin|ios|linux` on every run (they are gitignored), and `wails3 generate icons` needs `-macfilename ""` on a Windows-only layout.
- **The console shows a `404` for `/wails/custom.js`**: an optional hook the Wails runtime always requests; the path is handled by Wails itself.
- **Deleting to the Recycle Bin** (measured in #82):
  - `IFileOperation` deletes a file it cannot recycle permanently and returns success, even with `FOF_WANTNUKEWARNING`; a path of 260+ characters is enough. Only the progress sink tells beforehand: `PreDeleteItem` gets `TSF_DELETE_RECYCLE_IF_POSSIBLE` (0x80) when the file will be recycled, and `E_ABORT` from it keeps the file.
  - With several files in one operation, a locked one does not stop the others; `PerformOperations` returns `S_OK` for a file in use. So the video is deleted alone and first, and the result is read from the disk.
  - `os.Open` does not share deletion: a file the media server streams could not be deleted.
  - The shell does not accept `\\?\` paths.
- **yt-dlp facts the downloads rely on** (yt-dlp 2026.12.06, measured in #25/#26/#57):
  - `yt-dlp.exe` is a PyInstaller onefile binary: the bootloader starts a second `yt-dlp.exe` (Python), which starts node and ffmpeg. Killing the first process leaves the rest running, hence job objects.
  - Piped output is in the ANSI code page (cp1251) unless `--encoding utf-8` is passed; `PYTHONIOENCODING` does not help. `-J` output and `--print-to-file` files are UTF-8 either way.
  - With `archive.txt` in the working folder, `--flat-playlist -J` drops downloaded videos: 0 of 130 entries without `--no-download-archive`.
  - `archive.txt` is read once, at the start, and appended line by line under an exclusive `LockFileEx` over the whole file (`utils.locked_file`), CRLF on Windows. Lines are compared whole, so `#youtube<id>` matches nothing (#82).
  - `--print` implies `--quiet` (and `--simulate`): it hides "Sleeping N seconds" and the post-processing lines, so downloads use `--print-to-file` instead, which does neither.
  - A video is usually two files (video and audio formats, e.g. `136+251`), and `--sleep-interval` applies before each file: one 3 MB video took 125 s, about 110 s of it pauses (#41).
  - Progress-template lines are not UTF-8 even with `--encoding utf-8` (titles come out as U+FFFD); `--print-to-file` files are UTF-8, so the title comes from there.
  - A playlist title ending in `.` became `…#` in folder names; Windows itself drops a trailing `.`, so older folders have neither. A download would start a second folder, which `FolderMismatch` catches.
  - Private and deleted YouTube videos appear in `--flat-playlist -J` with `title: null` and every other field null except `id`, `url`, `ie_key` and the thumbnails, with cookies and without; stderr says `YouTube said: INFO - N unavailable videos are hidden`. There are no `[Private video]` placeholders any more.
  - `--match-filters` at the flat stage: a condition on a missing (null) field passes, so only `id` filters skip such entries; IDs starting with `-` need quotes. A skipped entry prints `[download] <title or id> does not pass filter (…), skipping ..` on stdout. Several `--match-filters` are OR-ed (an added one disables the user's), and long options may be abbreviated (`--match-f`).
  - `--reject-title` aborts the whole run on a null title (`ERROR: expected string or bytes-like object, got 'NoneType'`).
  - `yt-dlp -v` without a URL prints every loaded config (`[debug] Portable config "…": [...]`, `[debug] Home config "yt-dlp.conf": [...]`) and exits 2 in about 1.5 s without network; without `--no-cookies` it still rewrites the cookies file.
  - The exit status is 1 whenever an entry failed, also when the only failures are private or deleted videos.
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
