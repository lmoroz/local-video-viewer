package downloads

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

const testURL = "https://www.youtube.com/playlist?list=PLtest1"

func TestOpenStoreMissingFile(t *testing.T) {
	s, file := openStore(t)
	if got := s.Settings(); got != DefaultSettings() {
		t.Errorf("settings = %+v, want defaults", got)
	}
	if len(s.Subscriptions()) != 0 {
		t.Error("subscriptions not empty")
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Error("opening created the file")
	}
}

func TestStoreRoundTrip(t *testing.T) {
	s, file := openStore(t)
	parent := t.TempDir()
	sub, err := s.Add("https://www.youtube.com/watch?v=x&list=PLtest1", parent+string(filepath.Separator))
	if err != nil {
		t.Fatal(err)
	}
	if sub.PlaylistID != "PLtest1" || sub.URL != testURL || sub.ParentDir != filepath.Clean(parent) || sub.AddedAt.IsZero() {
		t.Fatalf("Add = %+v", sub)
	}
	if _, err := s.Add("https://www.youtube.com/playlist?list=PLtest2", parent); err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 12, 13, 10, 0, 0, 0, time.FixedZone("MSK", 3*3600))
	if err := s.RecordCheck("PLtest1", CheckSummary{At: at, Title: "T", Total: 5, Missing: 2}); err != nil {
		t.Fatal(err)
	}
	settings := Settings{YtDlpPath: filepath.Join(parent, "yt-dlp.exe"), Concurrency: 3, CheckIntervalHours: 0}
	if err := s.SetSettings(settings); err != nil {
		t.Fatal(err)
	}

	r, err := OpenStore(file, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := r.Settings(); got != settings {
		t.Errorf("settings after reopen = %+v, want %+v", got, settings)
	}
	subs := r.Subscriptions()
	if len(subs) != 2 || subs[0].PlaylistID != "PLtest1" || subs[1].PlaylistID != "PLtest2" {
		t.Fatalf("subscriptions after reopen = %+v", subs)
	}
	lc := subs[0].LastCheck
	if lc == nil || !lc.At.Equal(at) || lc.Total != 5 || lc.Missing != 2 || lc.Title != "T" {
		t.Errorf("last check after reopen = %+v", lc)
	}
	if err := r.Remove("PLtest1"); err != nil {
		t.Fatal(err)
	}
	if _, ok := r.Subscription("PLtest1"); ok {
		t.Error("removed subscription still there")
	}
	if got, ok := r.Subscription("PLtest2"); !ok || got.PlaylistID != "PLtest2" {
		t.Error("remaining subscription lost")
	}
}

func TestStoreAddErrors(t *testing.T) {
	s, _ := openStore(t)
	parent := t.TempDir()
	file := filepath.Join(parent, "f.txt")
	tree(t, parent, map[string]string{"f.txt": ""})
	if _, err := s.Add(testURL, parent); err != nil {
		t.Fatal(err)
	}
	cases := map[string]struct {
		url, dir string
		want     error
	}{
		"duplicate":     {testURL, t.TempDir(), ErrExists},
		"not playlist":  {"https://www.youtube.com/watch?v=abc", parent, ErrNotPlaylistURL},
		"relative dir":  {"https://www.youtube.com/playlist?list=PLx", "relative", nil},
		"missing dir":   {"https://www.youtube.com/playlist?list=PLx", filepath.Join(parent, "nope"), os.ErrNotExist},
		"file, not dir": {"https://www.youtube.com/playlist?list=PLx", file, nil},
	}
	for name, c := range cases {
		_, err := s.Add(c.url, c.dir)
		if err == nil || (c.want != nil && !errors.Is(err, c.want)) {
			t.Errorf("%s: err = %v, want %v", name, err, c.want)
		}
	}
	if n := len(s.Subscriptions()); n != 1 {
		t.Errorf("%d subscriptions after failed adds, want 1", n)
	}
	if err := s.Remove("PLnope"); !errors.Is(err, ErrNotFound) {
		t.Errorf("Remove unknown: %v", err)
	}
	if err := s.RecordCheck("PLnope", CheckSummary{}); !errors.Is(err, ErrNotFound) {
		t.Errorf("RecordCheck unknown: %v", err)
	}
}

func TestSetSettingsValidation(t *testing.T) {
	s, _ := openStore(t)
	for _, bad := range []Settings{
		{Concurrency: 0, CheckIntervalHours: 6},
		{Concurrency: 6, CheckIntervalHours: 6},
		{Concurrency: 1, CheckIntervalHours: -1},
		{Concurrency: 1, CheckIntervalHours: MaxCheckIntervalHours + 1},
		{Concurrency: 1, CheckIntervalHours: 6, YtDlpPath: "yt-dlp.exe"},
	} {
		if err := s.SetSettings(bad); !errors.Is(err, ErrInvalidSettings) {
			t.Errorf("SetSettings(%+v) = %v, want ErrInvalidSettings", bad, err)
		}
	}
	if s.Settings() != DefaultSettings() {
		t.Error("rejected settings were applied")
	}
	for _, good := range []Settings{
		{Concurrency: MinConcurrency, CheckIntervalHours: MinCheckIntervalHours},
		{Concurrency: MaxConcurrency, CheckIntervalHours: MaxCheckIntervalHours, CheckOnStart: true},
	} {
		if err := s.SetSettings(good); err != nil || s.Settings() != good {
			t.Errorf("SetSettings(%+v) = %v, settings %+v", good, err, s.Settings())
		}
	}
}

func TestOpenStoreUnreadableFileIsKeptAside(t *testing.T) {
	for name, content := range map[string]string{
		"corrupt":       `{"version":1,"subscriptions":[`,
		"newer version": `{"version":2,"subscriptions":[]}`,
	} {
		t.Run(name, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), StoreFileName)
			tree(t, filepath.Dir(file), map[string]string{StoreFileName: content})
			s, err := OpenStore(file, nil)
			if err != nil {
				t.Fatal(err)
			}
			if len(s.Subscriptions()) != 0 || s.Settings() != DefaultSettings() {
				t.Error("store not empty")
			}
			aside, _ := filepath.Glob(file + ".corrupt-*")
			if len(aside) != 1 {
				t.Fatalf("aside files = %v, want one", aside)
			}
			if raw, _ := os.ReadFile(aside[0]); string(raw) != content {
				t.Errorf("aside content = %q", raw)
			}
		})
	}
}

func TestOpenStoreSanitizesLoadedValues(t *testing.T) {
	file := filepath.Join(t.TempDir(), StoreFileName)
	tree(t, filepath.Dir(file), map[string]string{StoreFileName: `{"version":1,
		"settings":{"ytDlpPath":"relative.exe","concurrency":9,"checkOnStart":false,"checkIntervalHours":-5},
		"subscriptions":[{"playlistId":"A"},{"playlistId":""},{"playlistId":"A"},{"playlistId":"B"}]}`})
	s, err := OpenStore(file, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := Settings{Concurrency: DefaultConcurrency, CheckIntervalHours: DefaultCheckIntervalHours}
	if got := s.Settings(); got != want {
		t.Errorf("settings = %+v, want %+v", got, want)
	}
	subs := s.Subscriptions()
	if len(subs) != 2 || subs[0].PlaylistID != "A" || subs[1].PlaylistID != "B" {
		t.Errorf("subscriptions = %+v, want A, B", subs)
	}
}

func TestStoreFailedWriteKeepsState(t *testing.T) {
	root := t.TempDir()
	tree(t, root, map[string]string{"blocker": ""})
	// The store's folder is a file, so every write fails.
	s, err := OpenStore(filepath.Join(root, "blocker", StoreFileName), nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Add(testURL, root); err == nil {
		t.Fatal("Add succeeded without writing")
	}
	if len(s.Subscriptions()) != 0 {
		t.Error("subscription kept in memory after a failed write")
	}
	if err := s.SetSettings(Settings{Concurrency: 2}); err == nil || s.Settings() != DefaultSettings() {
		t.Errorf("SetSettings = %v, settings %+v", err, s.Settings())
	}
}

func TestStoreReturnsCopies(t *testing.T) {
	s, _ := openStore(t)
	if _, err := s.Add(testURL, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordCheck("PLtest1", CheckSummary{Missing: 1}); err != nil {
		t.Fatal(err)
	}
	subs := s.Subscriptions()
	subs[0].LastCheck.Missing = 99
	subs[0].ParentDir = "changed"
	got, _ := s.Subscription("PLtest1")
	if got.LastCheck.Missing != 1 || got.ParentDir == "changed" {
		t.Errorf("store changed through a returned copy: %+v", got)
	}
}

func TestStoreConcurrentUse(t *testing.T) {
	s, file := openStore(t)
	parent := t.TempDir()
	var wg sync.WaitGroup
	for i := range 10 {
		wg.Go(func() {
			id := "PLc" + strings.Repeat("x", i+1)
			if _, err := s.Add("https://www.youtube.com/playlist?list="+id, parent); err != nil {
				t.Error(err)
			}
			if err := s.RecordCheck(id, CheckSummary{Total: i}); err != nil {
				t.Error(err)
			}
			_ = s.Subscriptions()
		})
	}
	wg.Wait()
	r, err := OpenStore(file, nil)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(r.Subscriptions()); n != 10 {
		t.Errorf("%d subscriptions on disk, want 10", n)
	}
	if leftovers, _ := filepath.Glob(filepath.Join(filepath.Dir(file), ".*.tmp")); len(leftovers) != 0 {
		t.Errorf("temporary files left: %v", leftovers)
	}
}
