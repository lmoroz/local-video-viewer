package desktop

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/lmoroz/local-video-viewer/internal/downloads"
	"github.com/lmoroz/local-video-viewer/internal/library"
	"github.com/lmoroz/local-video-viewer/internal/trash"
)

type libraryFixture struct {
	s        *LibraryService
	m        *downloads.Manager
	root     string
	recycled []string
	events   []VideoDeleted
}

const (
	videoA = "001 - A [aaaaaaaaaaa].mkv"
	infoA  = "001 - A [aaaaaaaaaaa].info.json"
)

func newLibraryFixture(t *testing.T) *libraryFixture {
	t.Helper()
	f := &libraryFixture{root: t.TempDir()}
	for name, content := range map[string]string{
		"000 - P [PL1].info.json":    `{"_type":"playlist","id":"PL1","title":"P","webpage_url":"https://www.youtube.com/playlist?list=PL1"}`,
		videoA:                       "12345",
		infoA:                        `{"id":"aaaaaaaaaaa","title":"A","extractor_key":"Youtube"}`,
		"001 - A [aaaaaaaaaaa].webp": "",
		"002 - B [bbbbbbbbbbb].mkv":  "",
		"002 - B [bbbbbbbbbbb].webp": "",
	} {
		path := filepath.Join(f.root, "P", name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cache, err := library.NewMetadataCache(filepath.Join(t.TempDir(), library.CacheFileName))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cache.Close() })
	store, err := downloads.OpenStore(filepath.Join(t.TempDir(), downloads.StoreFileName), nil)
	if err != nil {
		t.Fatal(err)
	}
	f.m = downloads.NewManager(store, nil)
	t.Cleanup(f.m.Close)
	f.s = NewLibraryService(library.NewIndexer(cache, 0), func(p string) bool { return library.IsWithin(p, f.root) }, f.m, slog.Default())
	f.s.recycle = func(p string) error {
		f.recycled = append(f.recycled, filepath.Base(p))
		return os.Remove(p)
	}
	f.s.emit = func(v VideoDeleted) { f.events = append(f.events, v) }
	return f
}

func (f *libraryFixture) path(name string) string { return filepath.Join(f.root, "P", name) }

func (f *libraryFixture) names(t *testing.T) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(f.root, "P"))
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		out = append(out, e.Name())
	}
	return out
}

func (f *libraryFixture) excluded(t *testing.T, id string) bool {
	t.Helper()
	a, err := downloads.ReadArchive(filepath.Join(f.root, downloads.ArchiveFileName))
	if err != nil {
		t.Fatal(err)
	}
	return a.Has("youtube", id)
}

func TestDeleteVideo(t *testing.T) {
	f := newLibraryFixture(t)
	p, err := f.s.PreviewDeletion(context.Background(), f.path(videoA))
	if err != nil {
		t.Fatal(err)
	}
	info, _ := os.Stat(f.path(infoA))
	if p.Sidecars != 2 || p.Size != 5+info.Size() || p.Archive != filepath.Join(f.root, "archive.txt") {
		t.Errorf("preview = %+v", p)
	}
	if f.excluded(t, "aaaaaaaaaaa") {
		t.Error("the preview changed the archive")
	}

	res, err := f.s.DeleteVideo(context.Background(), f.path(videoA), false)
	if err != nil || res.NotRecyclable {
		t.Fatalf("%+v, %v", res, err)
	}
	if len(f.recycled) != 3 || f.recycled[0] != videoA {
		t.Errorf("recycled %q, want the video first", f.recycled)
	}
	if got := f.names(t); !slices.Equal(got, []string{"000 - P [PL1].info.json", "002 - B [bbbbbbbbbbb].mkv", "002 - B [bbbbbbbbbbb].webp"}) {
		t.Errorf("left: %q", got)
	}
	if !f.excluded(t, "aaaaaaaaaaa") {
		t.Error("not in the archive")
	}
	marks := f.s.DeletedVideos(f.root, "PL1")
	if len(marks) != 1 || marks[0].VideoID != "aaaaaaaaaaa" || marks[0].Title != "A" {
		t.Errorf("marks = %+v", marks)
	}
	if want := (VideoDeleted{Path: f.path(videoA), Folder: filepath.Join(f.root, "P")}); !slices.Equal(f.events, []VideoDeleted{want}) {
		t.Errorf("events = %+v", f.events)
	}
}

func TestDeleteVideoInUseKeepsMetadata(t *testing.T) {
	f := newLibraryFixture(t)
	before := f.names(t)
	f.s.recycle = func(string) error { return errors.New("in use") }
	if _, err := f.s.DeleteVideo(context.Background(), f.path(videoA), false); err == nil {
		t.Fatal("no error")
	}
	if got := f.names(t); !slices.Equal(got, before) {
		t.Errorf("left: %q", got)
	}
	if len(f.events) != 0 || len(f.s.DeletedVideos(f.root, "PL1")) != 0 {
		t.Errorf("events %+v, marks %+v", f.events, f.s.DeletedVideos(f.root, "PL1"))
	}
}

func TestDeleteVideoNotRecyclable(t *testing.T) {
	f := newLibraryFixture(t)
	before := f.names(t)
	f.s.recycle = func(string) error { return trash.ErrNotRecyclable }
	res, err := f.s.DeleteVideo(context.Background(), f.path(videoA), false)
	if err != nil || !res.NotRecyclable {
		t.Fatalf("%+v, %v", res, err)
	}
	if got := f.names(t); !slices.Equal(got, before) || len(f.events) != 0 {
		t.Errorf("left %q, events %+v", got, f.events)
	}
	res, err = f.s.DeleteVideo(context.Background(), f.path(videoA), true)
	if err != nil || res.NotRecyclable || len(f.names(t)) != 3 || len(f.events) != 1 {
		t.Errorf("permanent: %+v, %v, left %q, events %+v", res, err, f.names(t), f.events)
	}
}

// Only the metadata file's path is too long for the Recycle Bin.
func TestDeleteVideoRemovesUnrecyclableMetadata(t *testing.T) {
	f := newLibraryFixture(t)
	recycle := f.s.recycle
	f.s.recycle = func(p string) error {
		if filepath.Base(p) == infoA {
			return trash.ErrNotRecyclable
		}
		return recycle(p)
	}
	if _, err := f.s.DeleteVideo(context.Background(), f.path(videoA), false); err != nil {
		t.Fatal(err)
	}
	if got := f.names(t); slices.Contains(got, infoA) {
		t.Errorf("left: %q", got)
	}
}

func TestDeleteVideoOutsideLibrary(t *testing.T) {
	f := newLibraryFixture(t)
	outside := filepath.Join(t.TempDir(), "x.mkv")
	if err := os.WriteFile(outside, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.DeleteVideo(context.Background(), outside, true); err == nil {
		t.Error("deleted outside the library")
	}
	if _, err := os.Stat(outside); err != nil {
		t.Error("the file is gone")
	}
	if _, err := f.s.DeleteVideo(context.Background(), f.path(infoA), true); !errors.Is(err, library.ErrNotAVideo) {
		t.Errorf("metadata file as a video: %v", err)
	}
}
