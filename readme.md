# Local Video Viewer

> **🤖 AI-Assisted Development Project**
>
> This project demonstrates a modern approach to software development using
> LLM agents (Large Language Models) as intelligent AI assistants. Development
> follows a **human-in-the-loop** model: I define the architecture, make key
> decisions, and control code quality, while the AI agent serves as a powerful
> tool for accelerating routine tasks and generating boilerplate code.

## 🎯 Development Philosophy

### What I do (Developer)

- 🏗️ **Architectural Decisions**: choosing the technology stack, designing
  modular application structure (Feature-Sliced Design)
- 🎨 **UX/UI Design**: interface concept, user scenarios, visual aesthetics
- 🔍 **Code Review**: reviewing generated code, refactoring, optimization
- 🧪 **Testing**: functionality verification, debugging edge cases
- 📋 **Project Management**: feature planning, task prioritization,
  documentation maintenance

### What the AI Agent does

- ⚡ **Code Generation**: creating components, services, validation schemas
  based on technical specifications
- 🔧 **Refactoring**: automatic linter fixes, import optimization,
  code style unification
- 📝 **Documentation**: generating comments, READMEs, technical descriptions
- 🐛 **Debugging**: error analysis, solution suggestions, type fixing
- 🔄 **Migrations**: dependency updates, adapting code to new library versions

## 🚀 Benefits of the AI-Driven Approach

✅ **Development Speed**: routine tasks are solved 5-10x faster  
✅ **Code Consistency**: uniform style throughout the entire project  
✅ **Current Best Practices**: using modern patterns and approaches  
✅ **Documentation**: automatic synchronization of code and documentation  
✅ **Edge Case Coverage**: AI helps identify potential issues

---

## 📋 Technical Specifications

This application is a YouTube clone for viewing videos stored on a computer.

Stack: [Wails v3](https://v3.wails.io/) + Go 1.26 (backend) + vite + vue.js 3 + vue-router 4 + eslint + prettier + [videojs](https://videojs.org/) + tailwindcss

---

A detailed description of the current state of the project and architecture
(FSD) is available in the [current-stage.md](current-stage.md) file.

---

## Contents

- [Initial data](#source-data)
- [Application features](#application-features)
  - [Home page](#home-page)
    - [Home page preview](#home-page-preview)
  - [Playlist page](#playlist-page)
    - [Example of a playlist page](#example-of-a-playlist-page)
- [Video viewing page](#video-viewing-page)
  - [Example of the video viewing page](#example-of-the-video-viewing-page)
- [Favorites and bookmarks](#favorites-and-bookmarks)
- [Window](#window)
- [Keyboard and mouse shortcuts](#keyboard-and-mouse-shortcuts)
- [Downloads](#downloads)
- [Deleting videos](#deleting-videos)
- [Final result](#final-result)
- [Launch and Build](#launch-and-build)
  - [Prerequisites](#prerequisites)
  - [Development mode](#development-mode)
  - [Production build](#production-build)
  - [Installer and portable version](#installer-and-portable-version)
  - [Checks](#checks)
  - [Course processing script](#course-processing-script)

---

## Source data

- Sample folder with playlists and videos — @folder-sample.
  It is assumed that playlists are downloaded to the folder using **yt-dlp**
  with the following settings:

```bash
--js-runtimes node
--remote-components ejs:npm
--cookies "cookies.txt"
--embed-thumbnail
--write-thumbnail
--write-description
--add-metadata
--replace-in-metadata "playlist_title" "#" "hashtag_"
--replace-in-metadata "title" "#" "hashtag_"
-o "%(playlist_title)s/%(playlist_index)03d - %(title)s [%(id)s].%(ext)s"
--write-info-json
--write-playlist-metafiles
 --download-archive archive.txt
 --no-overwrites
 --mtime
```

- Each playlist folder contains a set of video files, covers, and technical
  data for each video in json format
- The original task started from templates in the @frontend and @backend folders (an Express/Electron backend); since 2.0.0 the backend is written in Go (`main.go`, `internal/`) and the app runs on Wails v3

## Application features

1. Allows you to view a list of playlists in a selected folder on your
   computer with the ability to sort either by name or by update date.
2. Allows you to view a list of videos in a selected playlist with the ability
   to sort either by name or by video date.
3. Allows you to watch videos as on YouTube, with an optional chapters list.
4. Keeps the playlists up to date with yt-dlp: finds videos that are not downloaded yet and downloads them into the same folders, a few playlists at a time.
5. Remembers how far each video was watched and marks finished videos as watched.
6. Keeps favorite videos and timecode bookmarks inside videos, across all libraries.
7. Keeps the current video playing in a corner mini-player on the Downloads and Favorites pages.
8. Deletes videos together with their metadata and keeps yt-dlp from downloading them again.

### Home page

1. At the top, there is a field for entering the path to the playlist folder
   on the computer. The input field should store the path history as a
   clickable list that should be displayed in a popup window below the field
   when the field gets focus, is clicked or typed into; `Escape` hides it.
   A typed or pasted path is opened
   with `Enter`. The button next to the field opens the system folder
   selection dialog; the chosen folder is opened right away and added to
   the history. Paths are normalized (quotes from "Copy as path", slashes,
   trailing separator, drive letter case), so a folder appears in the
   history once, whatever way it was entered.
2. **Interface tabs**:
   - **Playlists**: List of playlists (folders).
   - **Videos**: List of all video files in the selected directory (including
     subfolders), sorted by date (newest at the top). Videos are displayed as
     cards with a viewing progress bar.
   - **Search**: Search results (activated automatically when you enter a
     query).
3. For each playlist, the following information is displayed: name, cover art,
   number of videos, total duration of all videos in the playlist
4. Clicking on the cover art activates the transition to the playlist page
5. **Global navigation**: A floating "Home" button (upper left corner) is
   available on all internal pages (Playlist, Video) for quick return to the
   list.
6. The open tab and the search query are part of the page address: Back from a video returns to the same tab or search results, scrolled to where they were.
7. Video cards show the viewing progress, a "✓ Watched" mark on finished videos and a star (on hover, always on favorites) that adds the video to Favorites.

#### Home page preview

![Home page preview](20251202101956.png)

### Playlist page

1. At the top, there is a button to return to the main page with the selected
   playlist folder.
2. Next is a block divided into two parts: on the left is the playlist cover,
   on the right is a list of videos in the playlist (numbered in the order in
   which they come from the backend API), where there is a video cover,
   duration, title, author, and date
3. Clicking on an item in the list takes you to the video viewing page.
4. Above the list of videos, there should be a dropdown button with a choice
   of sorting method. The initial sorting is as it comes from the backend API,
   but it is also possible to sort by video date in ascending or descending
   order, or by video title in ascending or descending order.
   The options read Playlist order, Newest first, Oldest first, Title A–Z and Title Z–A.
   The sort is remembered per playlist and shared with the playlist sidebar of the video page: changing it on either page re-sorts both, and autoplay follows the order shown.
5. The playlist card switches the list between rows and a grid of video cards (with the position in the playlist); the choice is remembered.
   The card with the sort and view controls stays in view while the list scrolls.
6. Every video shows its viewing progress and a "✓ Watched" mark once finished; the star in a row adds the video to Favorites, the bin deletes it (see [Deleting videos](#deleting-videos)).

#### Example of a playlist page

![Example of a playlist page](20251202102758.png)

### Video viewing page

1. At the top, there is a button to return to the playlist page (with the
   playlist name).
2. Video player with the option to open the list of chapters for this video
   on the right
3. Video title
4. Author
5. If the user changes the video volume, this should be remembered and all
   subsequent videos should start at this volume
6. **Back** returns to the page the first video was opened from (the playlist, the Videos or Search tab of the home page, Favorites), however many videos were played after it through the sidebar or autoplay.
   The label next to the arrow names that page.
   A video opened in a new window (middle click) goes back to its playlist, then to the home page.
7. **Playback position**: a video continues where it was left; a finished video (its last 10 seconds or from 95 % on) counts as watched and starts from the beginning.
8. **Fullscreen** keeps the player controls: `F`, `F11` or a double-click on the picture; `Esc` leaves it.
   The controls and the cursor hide after 3 seconds of playback without mouse movement.
9. **Theatre mode** (the button on the controls bar or `T`): the player takes the whole window width, with the video info and the chapters below; the choice is remembered.
10. **Volume**: the mouse wheel over the speaker button or the volume slider changes it in 5 % steps; mute keeps the volume and restores it.
11. The playlist sidebar has the same sort control as the playlist page, a shuffle button and Auto-play.
12. The star next to the author adds the video to Favorites; bookmarks mark moments of the video (see [Favorites and bookmarks](#favorites-and-bookmarks)).
13. The "Delete" button deletes the video from disk (see [Deleting videos](#deleting-videos)).
14. Links in the description open in the system browser; the description is shown as plain text, whatever markup it contains.

#### Example of the video viewing page

![Example of the video viewing page](20251202103441.png)

**References:**

- [Video.js Guides](https://videojs.org/guides)
- [Video.js Chapters Button](https://docs.videojs.com/chaptersbutton)

## Favorites and bookmarks

The star button in the window title bar opens the Favorites page and shows how many videos it holds.

1. **Favorite videos**: the star on a video card, in a playlist row or on the video page adds the video to Favorites; a second click removes it.
2. **Bookmarks** mark moments inside a video: the bookmark button on the player controls, the "Bookmark" button under the player, or `B`.
   The note starts as the title of the chapter at that moment and can be edited.
   The "Bookmarks" panel above the chapters lists them (a click jumps to the moment, the pencil edits the note, the bin deletes); amber marks on the timeline show them, with the note in the tooltip.
3. **The Favorites page** lists favorite and bookmarked videos from every library, newest first, with their bookmarks.
   A video opens with its playlist in the sidebar; a bookmark opens the video at its moment.
   A video whose file is gone is greyed out and marked as unavailable; it can still be removed.
   An entry unstarred on the page stays in place with an Undo button until you leave the page.
4. Favorites are kept by the app in `favorites.v1.json` in its data folder (`%APPDATA%\LocalVideoViewer`, or `data` next to the exe in the portable version) and are shared by all open windows.

## Window

1. A double-click on the title bar maximizes or restores the window; dragging a maximized window by the title bar restores it.
2. The window reopens where it was closed, with its size and maximized state; if that place is no longer on any monitor, it opens centred at the default size.
3. A dark space backdrop sits behind every page; its slow animation runs only on the home page and stops when the window is minimized, fully covered, or when Windows animation effects are turned off.
4. While a video plays, the Downloads and Favorites pages (title bar buttons) keep it playing in a mini-player in the bottom-right corner: play/pause, close, and a click on the picture returns to the video page.
   Autoplay continues through the playlist in the mini-player without leaving the page.
   Going to the home page or a playlist stops the video.

## Keyboard and mouse shortcuts

On the video page (not while typing in a text field; they work in any keyboard layout):

| Key | Action |
|---|---|
| `Space` / `K` | Play / pause |
| `←` / `→` | Back / forward 5 seconds |
| `J` / `L` | Back / forward 10 seconds |
| `↑` / `↓` | Volume up / down 5 % |
| `M` | Mute / unmute |
| `F` / `F11` / double-click on the picture | Fullscreen |
| `Esc` | Leave fullscreen |
| `T` | Theatre mode |
| `B` | Add a bookmark at the current moment |
| Mouse wheel over the speaker button or the volume slider | Volume |

Everywhere:

| Key | Action |
|---|---|
| `Alt+←`, mouse back button | Back (as the arrow in the page header) |
| `Alt+→`, mouse forward button | Forward |
| Middle click on a link | Open it in a new window |

## Downloads

The cloud button in the window title bar opens the Downloads page and shows how many videos are waiting to be downloaded.

1. **Subscriptions**: a playlist URL and the folder yt-dlp runs in (the folder that holds the playlist folder, as when yt-dlp is started there by hand).
   A playlist is a YouTube playlist, a YouTube channel tab (`/@channel/videos`, `/shorts`, `/streams`, `/podcasts`; a channel without a tab means its videos) or a playlist of another site yt-dlp supports (for example Rutube).
   They are added by URL, or imported from the library open on the home page: every playlist folder whose `000 - *.info.json` has a playlist URL becomes a subscription.
2. **Check**: the playlist is listed on YouTube and compared with `archive.txt` in that folder.
   The subscriptions table takes the whole width left of the sidebar and shows per playlist: videos on disk, videos in the playlist on YouTube, unavailable ones (private, deleted), videos still to download, and videos kept on disk that are unavailable on YouTube or no longer in the playlist (for a playlist that is not accessible: all of them).
   A click on a column header sorts by it (the first column sorts by title or by folder); a third click returns to the default order (folder, then title).
   The status says up to date, not complete, not accessible (YouTube says the playlist does not exist: deleted, or private to an account other than the one in the cookies), folder conflict, or folder renamed.
   The right sidebar (queue, adding playlists, settings) stays in view while the table scrolls, and so do the toolbar (filter, status, Check all) and the table header (when the window is wide enough for the whole table).
3. **Download**: yt-dlp runs exactly as by hand, with its own `yt-dlp.conf` next to `yt-dlp.exe` (folder and file names, archive, cookies, pauses).
   Automatic download is off for every new subscription: a check only reports, and the Download button starts it.
   With the Auto switch on, the missing videos download after every check.
   Up to N playlists download at once (setting, 1–5); when one finishes, the next waiting one starts.
   The queue shows what yt-dlp is doing with the current video: preparing it, the pause before the next file with a countdown (the `--sleep-interval` of the config, before each file), downloading the video or the audio file (file i of n, with progress), merging and tagging.
   Private, deleted, members-only and not yet started videos are skipped instead of failing the download: the queue shows them as "N skipped" with the list in the tooltip.
4. **Folder names**: when yt-dlp would download into a differently named folder (the playlist was renamed on YouTube, or a title ending in `.` that yt-dlp now turns into `#`), the check renames the existing playlist folder to that name first, so the playlist stays in one folder.
   If both folders exist, nothing is renamed or downloaded and the playlist is shown as a conflict.
5. **Check on start** (setting, on by default): the subscriptions are checked in the background after the app starts; playlists checked less than N hours ago (setting, 6 by default) are skipped.
6. Closing the app stops every running yt-dlp together with its child processes; an interrupted video continues on the next download.

## Deleting videos

1. The bin in a playlist row or on a card of the playlist page (on hover) and the "Delete" button on the video page ask for a confirmation, then move the video with its metadata (`*.info.json`, `*.description`, thumbnail, subtitles) to the Recycle Bin.
   Other files next to it, such as LosslessCut projects and cuts, stay.
2. When Windows cannot move the video to the Recycle Bin (its path has 260 characters or more, the drive has no bin), the app asks again before deleting it permanently.
3. yt-dlp does not download a deleted video again, neither from the app nor by hand: its ID is recorded in `archive.txt` in the folder that holds the playlist folder, so the config needs `--download-archive archive.txt`.
4. The playlist card shows how many videos were deleted ("2 deleted"); a click lists them, and "Allow download" lets yt-dlp download one again after the next check.
   The Downloads table shows the same number under "Disk".
5. A video restored from the Recycle Bin is an ordinary downloaded video again.
6. After deleting the video being watched, the page goes on to the next one with Auto-play on, and back with it off.
7. A favorite video stays in Favorites with its bookmarks, marked as unavailable.
8. A video that a running yt-dlp is downloading, or is about to, cannot be deleted until the playlist finishes or is cancelled.

## Final result

![img_5.png](img_5.png)

## Launch and Build

The app is a Windows desktop application on Wails v3 with a Go backend (since 2.0.0; up to 1.2.0 it was Electron + Express, see [#1](https://github.com/lmoroz/local-video-viewer/issues/1)).
Architecture and platform quirks are described in [current-stage.md](current-stage.md).

### Prerequisites

- Go 1.26+
- Wails v3 CLI: `go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0` (check with `wails3 doctor`)
- Node.js (LTS)
- For the installer only: NSIS (`winget install NSIS.NSIS`), with `C:\Program Files (x86)\NSIS` added to `PATH`

Frontend dependencies are installed by the build tasks; to install them manually from the committed `package-lock.json`:

```bash
cd frontend
npm ci
```

Dependency updates (`npm install <pkg>`, `npm audit fix`) are committed together with `package-lock.json`.

### Development mode

Starts Vite on `127.0.0.1:9245` with HMR and rebuilds the Go app on changes:

```bash
wails3 dev
```

The frontend needs the Go backend, so `npm run dev` alone shows no data.

### Production build

```bash
wails3 build
```

The executable appears in `bin/LocalVideoViewer.exe`.

### Installer and portable version

```bash
wails3 package
```

This produces two files in `bin/`:

- `LocalVideoViewer-amd64-installer.exe` — NSIS installer. It installs per user into `%LOCALAPPDATA%\Programs\LocalVideoViewer` without admin rights; settings, progress, favorites, the window placement and the metadata cache live in the user profile (`%APPDATA%`).
- `LocalVideoViewer-amd64-portable.zip` — `LocalVideoViewer.exe` plus `portable.txt`. Unpack it into any writable folder (a USB drive works; `Program Files` does not) and run the exe: as long as `portable.txt` sits next to it, settings, playback progress, favorites, the window placement and the metadata cache are kept in the `data` folder beside the exe. If that folder cannot be written, the app warns and falls back to `%APPDATA%`. `wails3 task package:portable` builds only the zip.

Both need the Microsoft Edge WebView2 Runtime, which ships with Windows 11.

### Checks

```bash
go vet ./...
go test -race ./...
cd frontend && npx eslint .
```

### Course processing script

`scripts/process-courses.js` converts manually downloaded course folders into the yt-dlp layout (needs ffmpeg/ffprobe in `PATH`); see [scripts/README.md](scripts/README.md).

```bash
node scripts/process-courses.js /path/to/courses --dry-run --verbose
```
