// Package windowstate keeps the placement of the main window between runs:
// the normal (restored) bounds and whether the window was maximised. It has
// no Wails dependency; internal/desktop reads and applies the state.
package windowstate

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
)

const (
	// FileName is the state file in the app data folder (appdata.Paths.DataDir).
	FileName = "window.v1.json"

	formatVersion = 1
)

// Sanity limits of a saved rectangle, in physical pixels. Anything outside
// them comes from a broken or hand-edited file.
const (
	MinWidth  = 200
	MinHeight = 120
	maxSide   = 1 << 15
)

// On-screen rule (see Rect.OnScreen), in physical pixels.
const (
	// TitleStrip is the height of the top strip that must be visible: the
	// title bar is 32 CSS px, 32 physical px or more at any scale.
	TitleStrip = 32
	// MinGrab is how much of that strip must be visible, so the window can be
	// dragged back.
	MinGrab = 120
)

// Rect is a rectangle in physical (device) pixels, in virtual-screen
// coordinates: what Win32 GetWindowRect reports and SetWindowPos takes.
type Rect struct {
	X      int `json:"x"`
	Y      int `json:"y"`
	Width  int `json:"width"`
	Height int `json:"height"`
}

// State is the saved placement of the main window.
type State struct {
	// Normal is the window rectangle when it is neither maximised nor
	// minimised; for a maximised window, the rectangle it restores to.
	Normal Rect `json:"normal"`
	// Maximised: the window was maximised. Minimised and fullscreen are never
	// saved.
	Maximised bool `json:"maximised"`
}

type file struct {
	Version int `json:"version"`
	State
}

// Load reads the state saved in path. ok is false when there is none: no
// file, or an unreadable or implausible one, which is logged and replaced by
// the next Save (window geometry is not worth keeping aside).
func Load(path string, log *slog.Logger) (s State, ok bool) {
	if log == nil {
		log = slog.Default()
	}
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return State{}, false
	}
	if err == nil {
		s, err = decode(raw)
	}
	if err != nil {
		log.Warn("window state: ignoring the saved state", "file", path, "err", err)
		return State{}, false
	}
	return s, true
}

func decode(raw []byte) (State, error) {
	var f file
	if err := json.Unmarshal(raw, &f); err != nil {
		return State{}, err
	}
	if f.Version != formatVersion {
		return State{}, fmt.Errorf("unsupported format version %d", f.Version)
	}
	if !f.Normal.plausible() {
		return State{}, fmt.Errorf("implausible window rectangle %+v", f.Normal)
	}
	return f.State, nil
}

// Save writes s to path atomically.
func Save(path string, s State) error {
	if !s.Normal.plausible() {
		return fmt.Errorf("window state: implausible window rectangle %+v", s.Normal)
	}
	raw, err := json.MarshalIndent(file{Version: formatVersion, State: s}, "", "  ")
	if err != nil {
		return fmt.Errorf("window state: encode: %w", err)
	}
	if err := writeAtomic(path, raw); err != nil {
		return fmt.Errorf("window state: %w", err)
	}
	return nil
}

func (r Rect) plausible() bool {
	return r.Width >= MinWidth && r.Height >= MinHeight && r.Width <= maxSide && r.Height <= maxSide &&
		r.X > -maxSide && r.X < maxSide && r.Y > -maxSide && r.Y < maxSide
}

// OnScreen reports whether r is substantially on the screens whose work
// areas are given: at least half of its area is on them, and the strip along
// its top edge (the title bar) lies within one work area vertically and shows
// at least MinGrab pixels of its width there. A window that fails this would
// open partly lost or with an unreachable title bar.
func (r Rect) OnScreen(workAreas []Rect) bool {
	if !r.plausible() {
		return false
	}
	visible := 0
	grab := false
	for _, wa := range workAreas {
		visible += r.intersect(wa).area()
		strip := Rect{X: r.X, Y: r.Y, Width: r.Width, Height: TitleStrip}
		if strip.Y >= wa.Y && strip.Y+strip.Height <= wa.Y+wa.Height && strip.intersect(wa).Width >= MinGrab {
			grab = true
		}
	}
	return grab && 2*visible >= r.area()
}

func (r Rect) area() int { return r.Width * r.Height }

func (r Rect) intersect(o Rect) Rect {
	x0, y0 := max(r.X, o.X), max(r.Y, o.Y)
	x1, y1 := min(r.X+r.Width, o.X+o.Width), min(r.Y+r.Height, o.Y+o.Height)
	if x1 <= x0 || y1 <= y0 {
		return Rect{}
	}
	return Rect{X: x0, Y: y0, Width: x1 - x0, Height: y1 - y0}
}

// writeAtomic is the downloads store's write: a temp file in the same folder,
// then a rename over the target.
func writeAtomic(path string, raw []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+"-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // no-op after a successful rename
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return fmt.Errorf("write: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("write: %w", err)
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return fmt.Errorf("replace: %w", err)
	}
	return nil
}
