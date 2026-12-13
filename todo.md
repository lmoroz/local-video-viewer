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

## Frontend Tasks

- Review `npm audit` findings in `frontend/` (20 vulnerabilities, 1 critical, as of 2026-12-04).
