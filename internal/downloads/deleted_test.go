package downloads

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestIdentifyVideo(t *testing.T) {
	root := t.TempDir()
	tree(t, root, map[string]string{
		"YT/000 - P [PL1].info.json":         playlistInfo("PL1", "P"),
		"YT/001 - A [aaaaaaaaaaa].mkv":       "",
		"YT/001 - A [aaaaaaaaaaa].info.json": `{"id":"aaaaaaaaaaa","extractor_key":"Youtube"}`,
		"YT/002 - B [x] [bbbbbbbbbbb].mkv":   "", // no info.json: the last [id] of the name
		"YT/003 - C [short].mkv":             "",
		"YT/004 - Rutube [r1].mkv":           "",
		"YT/004 - Rutube [r1].info.json":     `{"id":"r1","extractor_key":"Rutube"}`,
		// A course converted by process-courses.js: IDs of its own, no extractor.
		"Course/000 - Course [c1].info.json":        `{"_type":"playlist","id":"c1","title":"Course"}`,
		"Course/001 - L [ccccccccccc].mp4":          "",
		"Course/001 - L [ccccccccccc].info.json":    `{"id":"ccccccccccc"}`,
		"Loose/001 - No playlist [ddddddddddd].mkv": "",
	})
	for path, want := range map[string]string{
		"YT/001 - A [aaaaaaaaaaa].mkv":              "youtube aaaaaaaaaaa",
		"YT/002 - B [x] [bbbbbbbbbbb].mkv":          "youtube bbbbbbbbbbb",
		"YT/003 - C [short].mkv":                    "",
		"YT/004 - Rutube [r1].mkv":                  "rutube r1",
		"Course/001 - L [ccccccccccc].mp4":          "",
		"Loose/001 - No playlist [ddddddddddd].mkv": "",
	} {
		v, ok := IdentifyVideo(filepath.Join(root, filepath.FromSlash(path)))
		if ok != (want != "") || (ok && v.Extractor+" "+v.VideoID != want) {
			t.Errorf("%s: %+v, %v; want %q", path, v, ok, want)
		}
		if ok && (v.ParentDir != root || v.SubscriptionID != "PL1") {
			t.Errorf("%s: parent %q, subscription %q", path, v.ParentDir, v.SubscriptionID)
		}
	}
}

// The whole round trip: a video not in the archive is deleted, stays excluded
// in the next check, is allowed again and comes back as missing.
func TestDeleteVideoRoundTrip(t *testing.T) {
	m, s, sub := newTestManager(t, &fakeRunner{out: flatJSON}, newFakeDownloader())
	if err := s.SetAuto("PL1", false); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(sub.ParentDir, "P")
	tree(t, dir, map[string]string{
		"000 - P [PL1].info.json": playlistInfo("PL1", "New title"),
		"001 - A [a].mkv":         "",
		"002 - C [c].mkv":         "",
		"003 - C [c].mkv":         "", // the playlist lists c twice
		"002 - C [c]-cut.mkv":     "",
		"002 - C [c].info.json":   `{"id":"c","extractor_key":"Youtube"}`,
	})
	check := func() CheckResult {
		t.Helper()
		res, err := m.CheckPlaylist(context.Background(), "PL1")
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	if res := check(); ids(res.Missing) != "c@3,e@8" {
		t.Fatalf("missing before = %s", ids(res.Missing))
	}

	video := filepath.Join(dir, "002 - C [c].mkv")
	v, ok := IdentifyVideo(video)
	if !ok {
		t.Fatal("not identified")
	}
	v.PlaylistID, v.Title = "PL1", "C"
	remove := func(path string) {
		t.Helper()
		if err := m.ExcludeVideo(v); err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		if err := m.VideoDeleted(v, dir); err != nil {
			t.Fatal(err)
		}
	}
	remove(video)
	if got := m.DeletedVideos(sub.ParentDir, "PL1"); len(got) != 0 {
		t.Errorf("marked while a second copy is there: %+v", got)
	}
	rev := s.Revision()
	remove(filepath.Join(dir, "003 - C [c].mkv"))
	got := m.DeletedVideos(sub.ParentDir, "PL1")
	if len(got) != 1 || got[0].VideoID != "c" || got[0].Title != "C" || got[0].DeletedAt.IsZero() {
		t.Fatalf("marks = %+v", got)
	}
	if got := m.DeletedVideos(sub.ParentDir, "PL2"); len(got) != 0 {
		t.Errorf("marks of another playlist = %+v", got)
	}
	subs := m.Subscriptions()
	if subs[0].Deleted != 1 || *subs[0].LastCheck.Local != 2 {
		t.Errorf("subscription: deleted %d, local %d", subs[0].Deleted, *subs[0].LastCheck.Local)
	}
	if s.Revision() == rev {
		t.Error("the revision did not change: the page would not reload the subscriptions")
	}

	if res := check(); ids(res.Missing) != "e@8" {
		t.Errorf("missing after the deletion = %s", ids(res.Missing))
	}
	reopened, err := OpenStore(s.file, nil)
	if err != nil || len(reopened.Deleted()) != 1 {
		t.Errorf("after a restart: %+v, %v", reopened.Deleted(), err)
	}

	if err := m.AllowDownload(got[0]); err != nil {
		t.Fatal(err)
	}
	if n := len(s.Deleted()); n != 0 {
		t.Errorf("%d marks left", n)
	}
	if res := check(); ids(res.Missing) != "c@3,e@8" {
		t.Errorf("missing after allowing = %s", ids(res.Missing))
	}
	if err := m.AllowDownload(got[0]); !errors.Is(err, ErrNotFound) {
		t.Errorf("allowed twice: err = %v", err)
	}
}

// A video restored from the Recycle Bin loses its mark on the next check and
// stays in the archive.
func TestCheckDropsMarkOfRestoredVideo(t *testing.T) {
	m, s, sub := newTestManager(t, &fakeRunner{out: flatJSON}, newFakeDownloader())
	tree(t, sub.ParentDir, map[string]string{
		"P/000 - P [PL1].info.json": playlistInfo("PL1", "New title"),
		"P/001 - A [a].mkv":         "",
	})
	for _, id := range []string{"a", "b"} {
		if err := s.AddDeleted(DeletedVideo{Extractor: "youtube", VideoID: id, ParentDir: sub.ParentDir, PlaylistID: "PL1", SubscriptionID: "PL1"}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := m.CheckPlaylist(context.Background(), "PL1"); err != nil {
		t.Fatal(err)
	}
	if got := s.Deleted(); len(got) != 1 || got[0].VideoID != "b" {
		t.Errorf("marks = %+v, want b only", got)
	}
}

// A running yt-dlp has read the archive already: it would bring the video back.
func TestExcludeVideoRefusedWhileDownloading(t *testing.T) {
	dl := newFakeDownloader()
	m, _, sub := newTestManager(t, &fakeRunner{out: flatJSON}, dl)
	if _, err := m.CheckPlaylist(context.Background(), "PL1"); err != nil {
		t.Fatal(err)
	}
	eventually(t, "download started", func() bool { return dl.isRunning(sub.URL) })
	c := DeletedVideo{Extractor: "youtube", VideoID: "c", ParentDir: sub.ParentDir}
	if err := m.ExcludeVideo(c); !errors.Is(err, ErrDownloading) {
		t.Errorf("pending video: err = %v, want ErrDownloading", err)
	}
	dl.emit(sub.URL, DownloadEvent{Kind: EventDone, VideoID: "c"})
	if err := m.ExcludeVideo(c); err != nil {
		t.Errorf("downloaded video: %v", err)
	}
}
