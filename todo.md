# Project To-Do List

## Electron → Wails v3 migration ([#1](https://github.com/lmoroz/local-video-viewer/issues/1))

- [x] #2 Wails v3 scaffold: Go module and app shell
- [x] #3 Go: metadata cache for `*.info.json`
- [x] #4 Go: library indexer
- [x] #5 Go: title search with RU/EN stemming
- [x] #6 Go: HTTP API and range-capped media serving
- [x] #7 Frontend: switch from Electron bridge to Wails runtime
- [x] #8 Packaging and cleanup

## Download queue for yt-dlp playlists ([#24](https://github.com/lmoroz/local-video-viewer/issues/24))

- [x] #25 Subscriptions store, import from the library, missing-video check
- [x] #26 Worker pool running yt-dlp per playlist, process control, exit cleanup
- [x] #27 Downloads page, queue counter, settings
- [x] #33 Automatic download off by default
- [x] #28 Check on start, live verification, docs, version 2.3.0
- [x] #30 Subscribe to channel tabs and non-YouTube playlists
- [ ] #43 Give every yt-dlp process its own copy of cookies.txt: parallel runs (concurrency > 1, or a check during a download) rewrite the same file on exit

## Frontend refactor ([#45](https://github.com/lmoroz/local-video-viewer/issues/45))

- [x] #46 Fix `npm audit` findings (21, 2 critical, as of 2026-12-19)
- [x] #47 Window: double-click the title bar to maximize/restore, remember size and position
- [x] #48 Player: fullscreen keeps the custom controls, F11 and YouTube shortcuts, volume on the mouse wheel
- [x] #49 Video page: theatre mode (the current fullscreen button toggles it)
- [x] #50 Playlist: one sort control on the playlist page and the video page, kept in sync; grid view
- [x] #51 Progress: keep finished videos as watched
- [x] #52 Navigation: Back returns to where the first video was opened; scroll restoration
- [x] #53 Mini-player: keep the video playing on the Downloads page
- [x] #54 Favorites: store and bound service (Go)
- [x] #55 Favorites: favorite videos and timecode bookmarks UI
- [x] #56 Downloads page: sort by title or by folder, sticky toolbar and table header
- [x] #57 Downloads: skip private and deleted videos instead of reporting them as errors
- [x] #58 Backdrop: dark cosmic theme with a light animation on Home
- [x] #63 Security: escape video descriptions, tighten the CSP
- [x] #75 Fixes from the QA pass: scroll anchor, mini-player Back label, Downloads sidebar and filter, window edge resize
- [x] #77 Favorites fixes from the QA pass: double unstar, store write retry, videos without info.json
- [x] #59 Docs and version 2.7.0

## Library

- [x] #82 Delete videos from the video and playlist pages and exclude them from yt-dlp downloads
