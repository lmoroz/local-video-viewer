// Command LocalVideoViewer is the Wails v3 desktop shell for the local video library.
package main

import (
	"embed"
	"fmt"
	"log"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/lmoroz/local-video-viewer/internal/api"
	"github.com/lmoroz/local-video-viewer/internal/appdata"
	"github.com/lmoroz/local-video-viewer/internal/desktop"
	"github.com/lmoroz/local-video-viewer/internal/downloads"
	"github.com/lmoroz/local-video-viewer/internal/favorites"
	"github.com/lmoroz/local-video-viewer/internal/library"
)

// The frontend is built by `wails3 build` / `wails3 dev` (see Taskfile.yml) before compilation.
//
//go:embed all:frontend/dist
var assets embed.FS

func main() {
	paths, err := dataPaths()
	if err != nil {
		log.Fatal(err)
	}
	if paths.Fallback != nil {
		slog.Warn("portable mode unavailable, using the user profile", "err", paths.Fallback)
	}
	cache, err := library.NewMetadataCache(filepath.Join(paths.CacheDir, library.CacheFileName))
	if err != nil {
		log.Fatal(err)
	}
	indexer := library.NewIndexer(cache, 0)
	server := api.New(indexer, slog.Default())
	if err := server.StartMedia(); err != nil {
		// Media then goes through the asset server in capped ranges: it works,
		// but seeking right after load is slow on large files.
		slog.Warn("loopback media server unavailable", "err", err)
	}
	store, err := downloads.OpenStore(filepath.Join(paths.DataDir, downloads.StoreFileName), slog.Default())
	if err != nil {
		log.Fatal(err)
	}
	emitter := desktop.NewStateEmitter(250*time.Millisecond, desktop.AppEmit)
	manager := downloads.NewManager(store, slog.Default(), downloads.WithOnChange(emitter.Changed))
	emitter.Attach(manager.State)
	favs, err := favorites.OpenStore(filepath.Join(paths.DataDir, favorites.StoreFileName), slog.Default(), favorites.WithOnChange(desktop.EmitFavorites))
	if err != nil {
		log.Fatal(err)
	}

	var shutdownOnce sync.Once
	shutdown := func() {
		shutdownOnce.Do(func() {
			// First: kill every yt-dlp process tree the app started.
			emitter.Stop()
			manager.Close()
			if err := server.Close(); err != nil {
				slog.Error("media server: close failed", "err", err)
			}
			if err := cache.Close(); err != nil {
				slog.Error("metadata cache: final save failed", "err", err)
			}
		})
	}

	app := application.New(application.Options{
		Name:        appdata.AppName,
		Description: "Local Video Viewer",
		Services: []application.Service{
			application.NewService(&desktop.WindowService{}),
			application.NewService(&desktop.DialogService{}),
			application.NewService(desktop.NewDownloadService(manager)),
			application.NewService(desktop.NewFavoritesService(favs)),
			application.NewService(desktop.NewLibraryService(indexer, server.Allowed, manager, slog.Default())),
		},
		Assets: application.AssetOptions{
			Handler:    application.AssetFileServerFS(assets),
			Middleware: server.Middleware,
		},
		Windows: application.WindowsOptions{
			// localStorage (settings, progress) lives in the WebView2 profile:
			// next to the exe in portable mode, the Wails default otherwise.
			WebviewUserDataPath: paths.WebviewDir,
		},
		// Runs on App.Quit (signals, a future tray "Quit"). Closing the last
		// window does not go through Quit in Wails v3.1.0 on Windows, so
		// shutdown also runs after Run returns.
		OnShutdown: shutdown,
	})

	// The check on start runs in the background once the window is up; with
	// automatic download off (the default) it only refreshes the statuses.
	app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		manager.StartupCheck()
	})

	if paths.Fallback != nil {
		app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
			app.Dialog.Warning().
				SetTitle("Portable mode unavailable").
				SetMessage(fmt.Sprintf("%s was found next to the program, but that folder is not writable, "+
					"so settings and cache are kept in %s.\n\nMove the program to a writable folder "+
					"(not Program Files) to use portable mode.", appdata.MarkerFile, filepath.Dir(paths.CacheDir))).
				Show()
		})
	}

	// The main window reopens where it was closed; it is created once the app
	// runs, so its exact saved bounds can be applied before it is shown.
	app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		desktop.OpenMainWindow(app, "/", paths.DataDir, slog.Default())
	})

	err = app.Run()
	shutdown()
	if err != nil {
		log.Fatal(err)
	}
}

// dataPaths resolves the data folders for this executable: next to it when
// portable.txt is there, in the user profile otherwise.
func dataPaths() (appdata.Paths, error) {
	exe, err := os.Executable()
	if err != nil {
		return appdata.Paths{}, fmt.Errorf("locate the executable: %w", err)
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	cfg, err := os.UserConfigDir()
	if err != nil {
		return appdata.Paths{}, fmt.Errorf("locate the app data folder: %w", err)
	}
	return appdata.Resolve(filepath.Dir(exe), cfg), nil
}
