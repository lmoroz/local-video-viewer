package windowstate

import (
	"bytes"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func quietLog() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func TestSaveLoadRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", FileName) // the folder is created on save
	want := State{Normal: Rect{X: -1203, Y: 37, Width: 1603, Height: 1001}, Maximised: true}
	if err := Save(path, want); err != nil {
		t.Fatal(err)
	}
	got, ok := Load(path, quietLog())
	if !ok || got != want {
		t.Fatalf("Load = %+v, %v; want %+v, true", got, ok, want)
	}
	raw, _ := os.ReadFile(path)
	for _, key := range []string{`"version": 1`, `"normal"`, `"x": -1203`, `"width": 1603`, `"maximised": true`} {
		if !strings.Contains(string(raw), key) {
			t.Errorf("file lacks %s:\n%s", key, raw)
		}
	}
	tmp, _ := filepath.Glob(filepath.Join(filepath.Dir(path), ".*.tmp"))
	if len(tmp) != 0 {
		t.Errorf("temp files left: %v", tmp)
	}
}

func TestLoadMissing(t *testing.T) {
	if s, ok := Load(filepath.Join(t.TempDir(), FileName), quietLog()); ok {
		t.Fatalf("Load of a missing file = %+v, true", s)
	}
}

func TestLoadRejectsBadFiles(t *testing.T) {
	cases := map[string]string{
		"not json":       `{"version":1,`,
		"other version":  `{"version":2,"normal":{"x":0,"y":0,"width":800,"height":600}}`,
		"no version":     `{"normal":{"x":0,"y":0,"width":800,"height":600}}`,
		"no rectangle":   `{"version":1,"maximised":true}`,
		"too small":      `{"version":1,"normal":{"x":0,"y":0,"width":100,"height":600}}`,
		"negative size":  `{"version":1,"normal":{"x":0,"y":0,"width":800,"height":-600}}`,
		"absurd origin":  `{"version":1,"normal":{"x":99999,"y":0,"width":800,"height":600}}`,
		"absurd size":    `{"version":1,"normal":{"x":0,"y":0,"width":800,"height":40000}}`,
		"wrong type":     `{"version":1,"normal":{"x":"0","y":0,"width":800,"height":600}}`,
		"top-level list": `[]`,
	}
	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), FileName)
			if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
			var logged bytes.Buffer
			s, ok := Load(path, slog.New(slog.NewTextHandler(&logged, nil)))
			if ok {
				t.Fatalf("Load = %+v, true; want false", s)
			}
			if !strings.Contains(logged.String(), "ignoring the saved state") {
				t.Errorf("not logged: %q", logged.String())
			}
			// The next save replaces the bad file.
			want := State{Normal: Rect{X: 10, Y: 20, Width: 800, Height: 600}}
			if err := Save(path, want); err != nil {
				t.Fatal(err)
			}
			if got, ok := Load(path, quietLog()); !ok || got != want {
				t.Fatalf("after Save: Load = %+v, %v", got, ok)
			}
		})
	}
}

func TestSaveRejectsImplausible(t *testing.T) {
	path := filepath.Join(t.TempDir(), FileName)
	if err := Save(path, State{}); err == nil {
		t.Fatal("Save of a zero rectangle succeeded")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("file written anyway: %v", err)
	}
}

// The owner's layout, physical pixels: three 2560×1440 monitors at 125 % in a
// row (the primary with a toolbar on top and the taskbar at the bottom) and a
// 1920×515 strip at 100 % under the third.
var screens = []Rect{
	{X: 0, Y: 42, Width: 2560, Height: 1358},
	{X: 2560, Y: 0, Width: 2560, Height: 1400},
	{X: 5120, Y: 0, Width: 2560, Height: 1400},
	{X: 5446, Y: 1440, Width: 1920, Height: 483},
}

func TestOnScreen(t *testing.T) {
	cases := []struct {
		name string
		r    Rect
		want bool
	}{
		{"default centred on the primary", Rect{480, 221, 1600, 1000}, true},
		{"on the second monitor", Rect{3001, 203, 1603, 1001}, true},
		{"on the 100 % strip", Rect{5601, 1461, 1201, 421}, true},
		{"across two monitors", Rect{1800, 100, 1600, 1000}, true},
		{"bottom half below the screens", Rect{400, 900, 1600, 1000}, true},
		{"mostly off the right edge", Rect{7000, 100, 1600, 1000}, false},
		{"monitor unplugged", Rect{10000, 300, 1601, 1003}, false},
		{"left of every monitor", Rect{-1700, 100, 1600, 1000}, false},
		{"title bar above the screen", Rect{600, -300, 1601, 1003}, false},
		{"title bar under the primary's toolbar", Rect{600, 30, 1600, 1000}, false},
		{"title bar right at the work area top", Rect{600, 42, 1600, 1000}, true},
		{"title bar in the gap above the strip", Rect{5500, 1405, 1200, 500}, false},
		{"only a sliver of the title bar visible", Rect{-1500, 100, 1600, 1000}, false},
		{"implausible", Rect{100, 100, 50, 50}, false},
	}
	for _, c := range cases {
		if got := c.r.OnScreen(screens); got != c.want {
			t.Errorf("%s: %+v.OnScreen = %v, want %v", c.name, c.r, got, c.want)
		}
	}
	if (Rect{100, 100, 800, 600}).OnScreen(nil) {
		t.Error("OnScreen without screens = true")
	}
}

func TestIntersect(t *testing.T) {
	a := Rect{0, 0, 100, 100}
	if got := a.intersect(Rect{50, 60, 100, 100}); got != (Rect{50, 60, 50, 40}) {
		t.Errorf("overlap = %+v", got)
	}
	if got := a.intersect(Rect{100, 0, 10, 10}); got != (Rect{}) {
		t.Errorf("touching edges = %+v, want empty", got)
	}
}
