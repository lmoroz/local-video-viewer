package favorites

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func openStore(t *testing.T, opts ...Option) (*Store, string) {
	t.Helper()
	file := filepath.Join(t.TempDir(), StoreFileName)
	s, err := OpenStore(file, nil, opts...)
	if err != nil {
		t.Fatal(err)
	}
	return s, file
}

func reopen(t *testing.T, file string) *Store {
	t.Helper()
	s, err := OpenStore(file, nil)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// testVideo is a snapshot of a video in <dir>\<playlist>\<id>.mkv.
func testVideo(dir, playlistID, videoID string) Video {
	folder := filepath.Join(dir, "Playlist "+playlistID)
	return Video{
		Dir:           dir,
		PlaylistID:    playlistID,
		VideoID:       videoID,
		PlaylistTitle: "Playlist " + playlistID,
		Title:         "Video " + videoID,
		Uploader:      "Uploader",
		Duration:      61.5,
		Thumbnail:     filepath.Join(folder, videoID+".webp"),
		Path:          filepath.Join(folder, videoID+".mkv"),
	}
}

func TestOpenStoreMissingFile(t *testing.T) {
	s, file := openStore(t)
	if got := s.List(); got == nil || len(got) != 0 {
		t.Errorf("List = %#v, want an empty non-nil list", got)
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Error("opening created the file")
	}
}

func TestStarRoundTrip(t *testing.T) {
	s, file := openStore(t)
	at := time.Date(2026, 12, 19, 10, 0, 0, 0, time.FixedZone("MSK", 3*3600))
	s.now = func() time.Time { return at }
	dir := t.TempDir()
	v := testVideo(dir, "PL1", "vid1")
	v.Title = "  Название  "

	e, err := s.SetStarred(v, true)
	if err != nil {
		t.Fatal(err)
	}
	want := v
	want.Title = "Название"
	if e == nil || e.Key != Key(dir, "PL1", "vid1") || e.Video != want || !e.Starred ||
		!e.StarredAt.Equal(at) || !e.AddedAt.Equal(at) || e.Bookmarks == nil || len(e.Bookmarks) != 0 {
		t.Fatalf("SetStarred = %+v", e)
	}
	if e.AddedAt.Location() != time.UTC {
		t.Errorf("times are stored in %v, want UTC", e.AddedAt.Location())
	}
	if _, err := s.SetStarred(testVideo(dir, "PL1", "vid2"), true); err != nil {
		t.Fatal(err)
	}

	got := reopen(t, file).List()
	if len(got) != 2 || got[0].Video.VideoID != "vid2" || got[1].Video.VideoID != "vid1" {
		t.Fatalf("after reopen = %+v, want vid2, vid1 (newest first)", got)
	}
	if got[1].Video != want || !got[1].StarredAt.Equal(at) {
		t.Errorf("entry after reopen = %+v", got[1])
	}
}

func TestUnstar(t *testing.T) {
	s, file := openStore(t)
	v := testVideo(t.TempDir(), "PL1", "vid1")
	if e, err := s.SetStarred(v, false); err != nil || e != nil {
		t.Fatalf("unstarring an unknown video = %+v, %v; want nil, nil", e, err)
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Error("unstarring an unknown video wrote the file")
	}
	if _, err := s.SetStarred(v, true); err != nil {
		t.Fatal(err)
	}
	if e, err := s.SetStarred(v, false); err != nil || e != nil {
		t.Fatalf("unstar = %+v, %v; want the entry removed", e, err)
	}
	if n := len(reopen(t, file).List()); n != 0 {
		t.Errorf("%d entries on disk after unstarring, want 0", n)
	}
}

func TestBookmarks(t *testing.T) {
	s, file := openStore(t)
	v := testVideo(t.TempDir(), "PL1", "vid1")

	b1, err := s.AddBookmark(v, 90.12345, "  Глава 2 ")
	if err != nil {
		t.Fatal(err)
	}
	if b1.ID == "" || b1.Seconds != 90.123 || b1.Note != "Глава 2" || b1.AddedAt.IsZero() {
		t.Fatalf("AddBookmark = %+v", b1)
	}
	b2, err := s.AddBookmark(v, 5, "")
	if err != nil {
		t.Fatal(err)
	}
	b3, err := s.AddBookmark(v, 90.123, "same position")
	if err != nil {
		t.Fatal(err)
	}
	list := s.List()
	if len(list) != 1 || list[0].Starred {
		t.Fatalf("a bookmark should create one unstarred entry: %+v", list)
	}
	key := list[0].Key
	if got := bookmarkIDs(list[0]); got != strings.Join([]string{b2.ID, b1.ID, b3.ID}, ",") {
		t.Errorf("bookmarks %s, want sorted by position, then by time added", got)
	}

	if err := s.UpdateBookmark(key, b1.ID, "Новая заметка"); err != nil {
		t.Fatal(err)
	}
	if err := s.RemoveBookmark(key, b2.ID); err != nil {
		t.Fatal(err)
	}
	got := reopen(t, file).List()
	if len(got) != 1 || bookmarkIDs(got[0]) != b1.ID+","+b3.ID || got[0].Bookmarks[0].Note != "Новая заметка" {
		t.Fatalf("after update and remove = %+v", got)
	}

	// A starred entry outlives its bookmarks; an unstarred one does not.
	if _, err := s.SetStarred(v, true); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{b1.ID, b3.ID} {
		if err := s.RemoveBookmark(key, id); err != nil {
			t.Fatal(err)
		}
	}
	if list := s.List(); len(list) != 1 || !list[0].Starred || len(list[0].Bookmarks) != 0 {
		t.Fatalf("starred entry without bookmarks = %+v", list)
	}
	b4, err := s.AddBookmark(v, 1, "")
	if err != nil {
		t.Fatal(err)
	}
	if e, err := s.SetStarred(v, false); err != nil || e == nil || e.Starred || !e.StarredAt.IsZero() || len(e.Bookmarks) != 1 {
		t.Fatalf("unstarring a video with a bookmark = %+v, %v; want the entry kept", e, err)
	}
	if err := s.RemoveBookmark(key, b4.ID); err != nil {
		t.Fatal(err)
	}
	if n := len(reopen(t, file).List()); n != 0 {
		t.Errorf("%d entries after removing the last bookmark of an unstarred video, want 0", n)
	}
}

func bookmarkIDs(e Entry) string {
	ids := make([]string, len(e.Bookmarks))
	for i, b := range e.Bookmarks {
		ids[i] = b.ID
	}
	return strings.Join(ids, ",")
}

func TestValidation(t *testing.T) {
	s, file := openStore(t)
	dir := t.TempDir()
	good := testVideo(dir, "PL1", "vid1")
	bad := map[string]func(v *Video){
		"relative dir":         func(v *Video) { v.Dir = "relative" },
		"empty dir":            func(v *Video) { v.Dir = "  " },
		"empty playlist ID":    func(v *Video) { v.PlaylistID = "" },
		"empty video ID":       func(v *Video) { v.VideoID = "" },
		"separator in ID":      func(v *Video) { v.VideoID = "a|b" },
		"no video path":        func(v *Video) { v.Path = "" },
		"relative video path":  func(v *Video) { v.Path = "Playlist/vid1.mkv" },
		"video outside dir":    func(v *Video) { v.Path = filepath.Join(filepath.Dir(dir), "other", "vid1.mkv") },
		"dir prefix only":      func(v *Video) { v.Path = dir + "x" + string(filepath.Separator) + "vid1.mkv" },
		"video is the dir":     func(v *Video) { v.Path = dir },
		"thumbnail outside":    func(v *Video) { v.Thumbnail = filepath.Join(filepath.Dir(dir), "t.webp") },
		"negative duration":    func(v *Video) { v.Duration = -1 },
		"NaN duration":         func(v *Video) { v.Duration = math.NaN() },
		"escape with dot-dots": func(v *Video) { v.Path = filepath.Join(dir, "..", "x", "vid1.mkv") },
	}
	for name, mutate := range bad {
		v := good
		mutate(&v)
		if _, err := s.SetStarred(v, true); !errors.Is(err, ErrInvalid) {
			t.Errorf("SetStarred with %s: err = %v, want ErrInvalid", name, err)
		}
		if _, err := s.AddBookmark(v, 1, ""); !errors.Is(err, ErrInvalid) {
			t.Errorf("AddBookmark with %s: err = %v, want ErrInvalid", name, err)
		}
	}
	for _, sec := range []float64{-0.5, math.NaN(), math.Inf(1)} {
		if _, err := s.AddBookmark(good, sec, ""); !errors.Is(err, ErrInvalid) {
			t.Errorf("AddBookmark at %v s: err = %v, want ErrInvalid", sec, err)
		}
	}
	long := strings.Repeat("ж", MaxNoteLength+1)
	if _, err := s.AddBookmark(good, 1, long); !errors.Is(err, ErrInvalid) {
		t.Errorf("AddBookmark with a %d-character note: err = %v, want ErrInvalid", MaxNoteLength+1, err)
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Error("a rejected change wrote the file")
	}

	// The limit counts characters, not bytes.
	b, err := s.AddBookmark(good, 0, strings.Repeat("ж", MaxNoteLength))
	if err != nil {
		t.Fatalf("a note of exactly %d Cyrillic characters: %v", MaxNoteLength, err)
	}
	key := Key(dir, "PL1", "vid1")
	if err := s.UpdateBookmark(key, b.ID, long); !errors.Is(err, ErrInvalid) {
		t.Errorf("UpdateBookmark with a long note: %v", err)
	}
	if err := s.UpdateBookmark("nope", b.ID, ""); !errors.Is(err, ErrNotFound) {
		t.Errorf("UpdateBookmark unknown key: %v", err)
	}
	if err := s.UpdateBookmark(key, "nope", ""); !errors.Is(err, ErrBookmarkNotFound) {
		t.Errorf("UpdateBookmark unknown bookmark: %v", err)
	}
	if err := s.RemoveBookmark("nope", b.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("RemoveBookmark unknown key: %v", err)
	}
	if err := s.RemoveBookmark(key, "nope"); !errors.Is(err, ErrBookmarkNotFound) {
		t.Errorf("RemoveBookmark unknown bookmark: %v", err)
	}
	// A video without a thumbnail is fine.
	v := testVideo(dir, "PL1", "vid2")
	v.Thumbnail = ""
	if _, err := s.SetStarred(v, true); err != nil {
		t.Errorf("a video without a thumbnail: %v", err)
	}
}

func TestSnapshotRefresh(t *testing.T) {
	var events [][]Entry
	s, file := openStore(t, WithOnChange(func(e []Entry) { events = append(events, e) }))
	dir := t.TempDir()
	v := testVideo(dir, "PL1", "vid1")
	if _, err := s.SetStarred(v, true); err != nil {
		t.Fatal(err)
	}
	before, _ := os.Stat(file)

	// The same state and snapshot: nothing to write, no event.
	if e, err := s.SetStarred(v, true); err != nil || e == nil || !e.Starred {
		t.Fatalf("SetStarred again = %+v, %v", e, err)
	}
	if after, _ := os.Stat(file); len(events) != 1 || !after.ModTime().Equal(before.ModTime()) {
		t.Errorf("an unchanged SetStarred wrote or emitted: %d events", len(events))
	}

	// A renamed playlist folder: the snapshot follows; empty display fields keep theirs.
	moved := v
	moved.Path = filepath.Join(dir, "Renamed", "vid1.mkv")
	moved.Thumbnail, moved.PlaylistTitle, moved.Duration = "", "", 0
	moved.Title = "New title"
	e, err := s.SetStarred(moved, true)
	if err != nil {
		t.Fatal(err)
	}
	want := v
	want.Path, want.Title = moved.Path, "New title"
	if e.Video != want || len(events) != 2 {
		t.Errorf("refreshed snapshot = %+v (%d events), want %+v", e.Video, len(events), want)
	}
	if got := reopen(t, file).List(); len(got) != 1 || got[0].Video != want {
		t.Errorf("refreshed snapshot on disk = %+v", got)
	}
	// A bookmark refreshes the snapshot too.
	moved.Title = "Newer title"
	if _, err := s.AddBookmark(moved, 3, ""); err != nil {
		t.Fatal(err)
	}
	if got := s.List(); got[0].Video.Title != "Newer title" {
		t.Errorf("title after AddBookmark = %q", got[0].Video.Title)
	}
}

func TestOnChangeCarriesTheListInOrder(t *testing.T) {
	var events [][]Entry
	s, _ := openStore(t, WithOnChange(func(e []Entry) { events = append(events, e) }))
	dir := t.TempDir()
	v1, v2 := testVideo(dir, "PL1", "vid1"), testVideo(dir, "PL1", "vid2")
	if _, err := s.SetStarred(v1, true); err != nil {
		t.Fatal(err)
	}
	b, err := s.AddBookmark(v2, 10, "x")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateBookmark(Key(dir, "PL1", "vid2"), b.ID, "x"); err != nil { // unchanged: no event
		t.Fatal(err)
	}
	if err := s.UpdateBookmark(Key(dir, "PL1", "vid2"), b.ID, "y"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetStarred(v1, false); err != nil {
		t.Fatal(err)
	}
	sizes := make([]int, len(events))
	for i, e := range events {
		sizes[i] = len(e)
	}
	if fmt.Sprint(sizes) != "[1 2 2 1]" {
		t.Fatalf("event list sizes %v, want [1 2 2 1]", sizes)
	}
	if events[2][0].Bookmarks[0].Note != "y" || events[3][0].Video.VideoID != "vid2" {
		t.Errorf("events carry stale lists: %+v", events)
	}
	events[3][0].Bookmarks[0].Note = "changed by a listener"
	if s.List()[0].Bookmarks[0].Note != "y" {
		t.Error("the store changed through an event list")
	}
}

func TestOpenStoreUnreadableFileIsKeptAside(t *testing.T) {
	for name, content := range map[string]string{
		"corrupt":       `{"version":1,"entries":[`,
		"newer version": `{"version":2,"entries":[]}`,
	} {
		t.Run(name, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), StoreFileName)
			if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
			s, err := OpenStore(file, nil)
			if err != nil {
				t.Fatal(err)
			}
			if len(s.List()) != 0 {
				t.Error("store not empty")
			}
			aside, _ := filepath.Glob(file + ".corrupt-*")
			if len(aside) != 1 {
				t.Fatalf("aside files = %v, want one", aside)
			}
			if raw, _ := os.ReadFile(aside[0]); string(raw) != content {
				t.Errorf("aside content = %q", raw)
			}
			if _, err := s.SetStarred(testVideo(t.TempDir(), "PL", "v"), true); err != nil {
				t.Errorf("the store does not work after moving the file aside: %v", err)
			}
		})
	}
}

func TestOpenStoreSanitizesLoadedEntries(t *testing.T) {
	dir := t.TempDir()
	v1, v2, v3 := testVideo(dir, "PL1", "v1"), testVideo(dir, "PL1", "v2"), testVideo(dir, "PL1", "v3")
	invalid := testVideo(dir, "PL1", "v4")
	invalid.Path = "relative.mkv"
	dupe := v1
	dupe.Dir = dir + string(filepath.Separator) // another spelling of v1's folder
	file := filepath.Join(t.TempDir(), StoreFileName)
	raw := fmt.Sprintf(`{"version":1,"entries":[
		{"key":"stale","video":%s,"starred":true,"bookmarks":[
			{"id":"a","seconds":30},{"id":"a","seconds":10},{"seconds":20},{"id":"neg","seconds":-1}]},
		{"key":"x","video":%s,"starred":true},
		{"key":"y","video":%s,"starred":false,"starredAt":"2026-01-01T00:00:00Z","bookmarks":[{"id":"b","seconds":1}]},
		{"key":"z","video":%s,"starred":false,"bookmarks":[]},
		{"key":"w","video":%s,"starred":true}]}`,
		jsonOf(t, v1), jsonOf(t, dupe), jsonOf(t, v2), jsonOf(t, v3), jsonOf(t, invalid))
	if err := os.WriteFile(file, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	got := reopen(t, file).List()
	if len(got) != 2 || got[0].Key != Key(dir, "PL1", "v1") || got[1].Key != Key(dir, "PL1", "v2") {
		t.Fatalf("entries = %+v, want v1 (key recomputed, duplicate dropped) and v2", got)
	}
	bm := got[0].Bookmarks
	if len(bm) != 3 || bm[0].Seconds != 10 || bm[1].Seconds != 20 || bm[2].Seconds != 30 {
		t.Fatalf("bookmarks = %+v, want 10, 20, 30 (sorted, the negative one dropped)", bm)
	}
	if bm[0].ID == bm[2].ID || bm[1].ID == "" {
		t.Errorf("bookmark IDs not made unique: %+v", bm)
	}
	if !got[1].StarredAt.IsZero() {
		t.Errorf("unstarred entry keeps starredAt %v", got[1].StarredAt)
	}
}

func jsonOf(t *testing.T, v Video) string {
	t.Helper()
	return fmt.Sprintf(`{"dir":%q,"playlistId":%q,"videoId":%q,"title":%q,"thumbnail":%q,"path":%q}`,
		v.Dir, v.PlaylistID, v.VideoID, v.Title, v.Thumbnail, v.Path)
}

func TestStoreFailedWriteKeepsState(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "blocker"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	events := 0
	// The store's folder is a file, so every write fails.
	s, err := OpenStore(filepath.Join(root, "blocker", StoreFileName), nil, WithOnChange(func([]Entry) { events++ }))
	if err != nil {
		t.Fatal(err)
	}
	v := testVideo(root, "PL", "v")
	if _, err := s.SetStarred(v, true); err == nil {
		t.Fatal("SetStarred succeeded without writing")
	}
	if _, err := s.AddBookmark(v, 1, ""); err == nil {
		t.Fatal("AddBookmark succeeded without writing")
	}
	if len(s.List()) != 0 || events != 0 {
		t.Errorf("state kept in memory or reported after a failed write: %+v, %d events", s.List(), events)
	}
}

func TestStoreReturnsCopies(t *testing.T) {
	s, _ := openStore(t)
	v := testVideo(t.TempDir(), "PL", "v")
	if _, err := s.AddBookmark(v, 1, "note"); err != nil {
		t.Fatal(err)
	}
	list := s.List()
	list[0].Bookmarks[0].Note = "changed"
	list[0].Video.Title = "changed"
	e, err := s.SetStarred(v, true)
	if err != nil {
		t.Fatal(err)
	}
	e.Bookmarks[0].Note = "changed"
	got := s.List()[0]
	if got.Bookmarks[0].Note != "note" || got.Video.Title == "changed" {
		t.Errorf("store changed through a returned copy: %+v", got)
	}
}

func TestStoreConcurrentUse(t *testing.T) {
	var (
		mu     sync.Mutex
		events int
	)
	s, file := openStore(t, WithOnChange(func([]Entry) { mu.Lock(); events++; mu.Unlock() }))
	dir := t.TempDir()
	shared := testVideo(dir, "PL", "shared")
	var wg sync.WaitGroup
	for i := range 10 {
		wg.Go(func() {
			own := testVideo(dir, "PL", fmt.Sprintf("v%d", i))
			if _, err := s.SetStarred(own, true); err != nil {
				t.Error(err)
			}
			for j := range 5 {
				if _, err := s.AddBookmark(shared, float64(i*10+j), ""); err != nil {
					t.Error(err)
				}
			}
			_ = s.List()
		})
	}
	wg.Wait()
	got := reopen(t, file).List()
	if len(got) != 11 {
		t.Fatalf("%d entries on disk, want 11", len(got))
	}
	for _, e := range got {
		if e.Video.VideoID != "shared" {
			continue
		}
		ids := map[string]bool{}
		for k, b := range e.Bookmarks {
			ids[b.ID] = true
			if k > 0 && b.Seconds < e.Bookmarks[k-1].Seconds {
				t.Errorf("bookmarks not sorted at %d", k)
			}
		}
		if len(e.Bookmarks) != 50 || len(ids) != 50 {
			t.Errorf("shared video has %d bookmarks (%d unique IDs), want 50", len(e.Bookmarks), len(ids))
		}
	}
	if events != 60 {
		t.Errorf("%d change events, want 60", events)
	}
	if leftovers, _ := filepath.Glob(filepath.Join(filepath.Dir(file), ".*.tmp")); len(leftovers) != 0 {
		t.Errorf("temporary files left: %v", leftovers)
	}
}
