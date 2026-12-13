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
- [Downloads](#downloads)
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

#### Example of the video viewing page

![Example of the video viewing page](20251202103441.png)

**References:**

- [Video.js Guides](https://videojs.org/guides)
- [Video.js Chapters Button](https://docs.videojs.com/chaptersbutton)

## Downloads

The cloud button in the window title bar opens the Downloads page and shows how many videos are waiting to be downloaded.

1. **Subscriptions**: a playlist URL and the folder yt-dlp runs in (the folder that holds the playlist folder, as when yt-dlp is started there by hand).
   A playlist is a YouTube playlist, a YouTube channel tab (`/@channel/videos`, `/shorts`, `/streams`, `/podcasts`; a channel without a tab means its videos) or a playlist of another site yt-dlp supports (for example Rutube).
   They are added by URL, or imported from the library open on the home page: every playlist folder whose `000 - *.info.json` has a playlist URL becomes a subscription.
2. **Check**: the playlist is listed on YouTube and compared with `archive.txt` in that folder.
   The subscriptions table takes the whole width left of the sidebar and shows per playlist: videos on disk, videos in the playlist on YouTube, unavailable ones (private, deleted), videos still to download, and videos kept on disk that are unavailable on YouTube or no longer in the playlist (for a playlist that is not accessible: all of them).
   A click on a column header sorts by it; the status says up to date, not complete, not accessible (YouTube says the playlist does not exist: deleted, or private to an account other than the one in the cookies), folder conflict, or folder renamed.
   The right sidebar (queue, adding playlists, settings) stays in view while the table scrolls.
3. **Download**: yt-dlp runs exactly as by hand, with its own `yt-dlp.conf` next to `yt-dlp.exe` (folder and file names, archive, cookies, pauses).
   Automatic download is off for every new subscription: a check only reports, and the Download button starts it.
   With the Auto switch on, the missing videos download after every check.
   Up to N playlists download at once (setting, 1–5); when one finishes, the next waiting one starts.
   The queue shows what yt-dlp is doing with the current video: preparing it, the pause before the next file with a countdown (the `--sleep-interval` of the config, before each file), downloading the video or the audio file (file i of n, with progress), merging and tagging.
4. **Folder names**: when yt-dlp would download into a differently named folder (the playlist was renamed on YouTube, or a title ending in `.` that yt-dlp now turns into `#`), the check renames the existing playlist folder to that name first, so the playlist stays in one folder.
   If both folders exist, nothing is renamed or downloaded and the playlist is shown as a conflict.
5. **Check on start** (setting, on by default): the subscriptions are checked in the background after the app starts; playlists checked less than N hours ago (setting, 6 by default) are skipped.
6. Closing the app stops every running yt-dlp together with its child processes; an interrupted video continues on the next download.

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

Frontend dependencies are installed by the build tasks; to install them manually:

```bash
cd frontend
npm install
```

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

- `LocalVideoViewer-amd64-installer.exe` — NSIS installer. It installs per user into `%LOCALAPPDATA%\Programs\LocalVideoViewer` without admin rights; settings, progress and the metadata cache live in the user profile (`%APPDATA%`).
- `LocalVideoViewer-amd64-portable.zip` — `LocalVideoViewer.exe` plus `portable.txt`. Unpack it into any writable folder (a USB drive works; `Program Files` does not) and run the exe: as long as `portable.txt` sits next to it, settings, playback progress and the metadata cache are kept in the `data` folder beside the exe. If that folder cannot be written, the app warns and falls back to `%APPDATA%`. `wails3 task package:portable` builds only the zip.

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
