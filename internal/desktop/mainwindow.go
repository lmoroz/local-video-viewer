package desktop

import (
	"log/slog"
	"path/filepath"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/lmoroz/local-video-viewer/internal/windowstate"
)

// saveDelay debounces state writes while the window is being moved or resized.
const saveDelay = 500 * time.Millisecond

// OpenMainWindow opens the main window at url with the placement saved in
// dataDir (windowstate.FileName) and keeps that file up to date: after every
// move, resize, maximise and restore (debounced) and on close. Windows opened
// by WindowService.OpenWindow keep the default placement.
//
// Call it once the app runs, from an ApplicationStarted listener: NewWithOptions
// then creates the native window synchronously, and the exact bounds can only
// be applied to an existing native window.
func OpenMainWindow(app *application.App, url, dataDir string, log *slog.Logger) *application.WebviewWindow {
	if log == nil {
		log = slog.Default()
	}
	stateFile := filepath.Join(dataDir, windowstate.FileName)
	opts := WindowOptions(url)
	saved, ok := windowstate.Load(stateFile, log)
	restore := ok && saved.Normal.OnScreen(workAreas(app.Screen.GetAll()))
	if ok && !restore {
		log.Info("window state: the saved window is off-screen, using the default placement", "normal", saved.Normal)
	}
	if restore {
		// Window options are in DIP, and a DIP round trip at 125 % moves a
		// physical edge by a pixel. Create the window hidden at about the saved
		// place (on the right monitor, so with its DPI), then set the exact
		// physical bounds before showing it.
		dip := app.Screen.PhysicalToDipRect(wailsRect(saved.Normal))
		opts.X, opts.Y, opts.Width, opts.Height = dip.X, dip.Y, dip.Width, dip.Height
		opts.InitialPosition = application.WindowXY
		opts.Hidden = true
	}
	win := app.Window.NewWithOptions(opts)

	t := &placementTracker{win: win, file: stateFile, log: log}
	if restore {
		win.SetPhysicalBounds(wailsRect(saved.Normal))
		if saved.Maximised {
			// Shows the window maximised; Windows keeps the bounds set above as
			// the ones it restores to.
			win.Maximise()
		}
		win.Show()
		t.state, t.saved, t.hasSaved = saved, saved, true
	}
	t.mu.Lock()
	t.captureLocked()
	t.mu.Unlock()

	for _, ev := range []events.WindowEventType{
		events.Common.WindowDidMove,
		events.Common.WindowDidResize,
		events.Common.WindowMaximise,
		events.Common.WindowUnMaximise,
		events.Common.WindowRestore,
	} {
		win.OnWindowEvent(ev, t.changed)
	}
	// A hook runs before the listener that destroys the window, so the window
	// can still be read.
	win.RegisterHook(events.Common.WindowClosing, t.closing)
	return win
}

// windowReader is the part of *application.WebviewWindow the tracker reads.
type windowReader interface {
	IsMinimised() bool
	IsFullscreen() bool
	IsMaximised() bool
	PhysicalBounds() application.Rect
}

// placementTracker captures the main window's placement and writes it. Its
// methods run on Wails event goroutines and read the window through
// InvokeSync, so mu is never taken on the main thread.
type placementTracker struct {
	win  windowReader
	file string
	log  *slog.Logger

	mu       sync.Mutex // serialises captures and writes
	timer    *time.Timer
	state    windowstate.State // last captured
	saved    windowstate.State // last written
	hasSaved bool
	closed   bool
}

func (t *placementTracker) changed(*application.WindowEvent) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed {
		return
	}
	if t.timer == nil {
		t.timer = time.AfterFunc(saveDelay, t.flush)
	} else {
		t.timer.Reset(saveDelay)
	}
}

func (t *placementTracker) flush() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed {
		return
	}
	t.captureLocked()
	t.saveLocked()
}

func (t *placementTracker) closing(*application.WindowEvent) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed {
		return
	}
	t.closed = true
	if t.timer != nil {
		t.timer.Stop()
	}
	t.captureLocked()
	t.saveLocked()
}

// captureLocked reads the window into t.state. A minimised or fullscreen
// window keeps the last state (neither is restored on start); a maximised one
// keeps the last normal bounds, which it restores to.
func (t *placementTracker) captureLocked() {
	if t.win.IsMinimised() || t.win.IsFullscreen() {
		return
	}
	maximised := t.win.IsMaximised()
	if !maximised {
		b := t.win.PhysicalBounds()
		if b.Width <= 0 || b.Height <= 0 { // destroyed meanwhile
			return
		}
		t.state.Normal = windowstate.Rect{X: b.X, Y: b.Y, Width: b.Width, Height: b.Height}
	}
	t.state.Maximised = maximised
}

func (t *placementTracker) saveLocked() {
	if t.state.Normal == (windowstate.Rect{}) || t.hasSaved && t.state == t.saved {
		return // nothing captured yet, or nothing changed
	}
	if err := windowstate.Save(t.file, t.state); err != nil {
		t.log.Error("window state: save failed", "err", err)
		return
	}
	t.saved, t.hasSaved = t.state, true
}

func workAreas(screens []*application.Screen) []windowstate.Rect {
	out := make([]windowstate.Rect, 0, len(screens))
	for _, s := range screens {
		wa := s.PhysicalWorkArea
		out = append(out, windowstate.Rect{X: wa.X, Y: wa.Y, Width: wa.Width, Height: wa.Height})
	}
	return out
}

func wailsRect(r windowstate.Rect) application.Rect {
	return application.Rect{X: r.X, Y: r.Y, Width: r.Width, Height: r.Height}
}
