package desktop

import (
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/lmoroz/local-video-viewer/internal/windowstate"
)

type fakeWindow struct {
	minimised, fullscreen, maximised bool
	bounds                           application.Rect
}

func (f *fakeWindow) IsMinimised() bool                { return f.minimised }
func (f *fakeWindow) IsFullscreen() bool               { return f.fullscreen }
func (f *fakeWindow) IsMaximised() bool                { return f.maximised }
func (f *fakeWindow) PhysicalBounds() application.Rect { return f.bounds }

func newTestTracker(t *testing.T, win *fakeWindow) (*placementTracker, string) {
	t.Helper()
	file := filepath.Join(t.TempDir(), windowstate.FileName)
	return &placementTracker{win: win, file: file, log: slog.New(slog.NewTextHandler(io.Discard, nil))}, file
}

func loadState(t *testing.T, file string) windowstate.State {
	t.Helper()
	s, ok := windowstate.Load(file, nil)
	if !ok {
		t.Fatalf("no saved state in %s", file)
	}
	return s
}

func TestTrackerKeepsNormalBoundsWhileMaximised(t *testing.T) {
	win := &fakeWindow{bounds: application.Rect{X: 151, Y: 97, Width: 1601, Height: 1003}}
	tr, file := newTestTracker(t, win)
	tr.flush()
	want := windowstate.State{Normal: windowstate.Rect{X: 151, Y: 97, Width: 1601, Height: 1003}}
	if got := loadState(t, file); got != want {
		t.Fatalf("normal: saved %+v, want %+v", got, want)
	}

	// Maximised: the window rectangle is the monitor's, the normal one stays.
	win.maximised, win.bounds = true, application.Rect{X: -9, Y: 33, Width: 2578, Height: 1376}
	tr.flush()
	want.Maximised = true
	if got := loadState(t, file); got != want {
		t.Fatalf("maximised: saved %+v, want %+v", got, want)
	}

	// Minimised from maximised and closed: reopens maximised, not minimised.
	win.maximised, win.minimised, win.bounds = false, true, application.Rect{X: -32000, Y: -32000, Width: 199, Height: 34}
	tr.closing(nil)
	if got := loadState(t, file); got != want {
		t.Fatalf("minimised: saved %+v, want %+v", got, want)
	}
}

func TestTrackerIgnoresFullscreen(t *testing.T) {
	win := &fakeWindow{bounds: application.Rect{X: 300, Y: 200, Width: 1500, Height: 900}}
	tr, file := newTestTracker(t, win)
	tr.flush()
	win.fullscreen, win.bounds = true, application.Rect{X: 0, Y: 0, Width: 2560, Height: 1440}
	tr.flush()
	want := windowstate.State{Normal: windowstate.Rect{X: 300, Y: 200, Width: 1500, Height: 900}}
	if got := loadState(t, file); got != want {
		t.Fatalf("saved %+v, want %+v", got, want)
	}
}

func TestTrackerWritesOnlyChanges(t *testing.T) {
	win := &fakeWindow{bounds: application.Rect{X: 300, Y: 200, Width: 1500, Height: 900}}
	tr, file := newTestTracker(t, win)
	tr.flush()
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	tr.flush() // nothing changed: no write
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatalf("unchanged state rewritten: %v", err)
	}
	win.bounds.X = 301
	tr.flush()
	if got := loadState(t, file); got.Normal.X != 301 {
		t.Fatalf("saved %+v", got)
	}
}

func TestTrackerStopsAfterClosing(t *testing.T) {
	win := &fakeWindow{bounds: application.Rect{X: 300, Y: 200, Width: 1500, Height: 900}}
	tr, file := newTestTracker(t, win)
	tr.changed(nil) // arms the debounce timer
	tr.closing(nil) // saves now and stops it
	if got := loadState(t, file); got.Normal.X != 300 {
		t.Fatalf("saved %+v", got)
	}
	// A destroyed window reads as zero bounds; nothing after close is saved.
	win.bounds = application.Rect{}
	tr.flush()
	tr.changed(nil)
	if tr.timer.Stop() {
		t.Error("debounce timer re-armed after close")
	}
	if got := loadState(t, file); got.Normal.X != 300 {
		t.Fatalf("saved after close: %+v", got)
	}
}

func TestTrackerSkipsDestroyedWindow(t *testing.T) {
	tr, file := newTestTracker(t, &fakeWindow{})
	tr.flush()
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatalf("zero bounds saved: %v", err)
	}
}
