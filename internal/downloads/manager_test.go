package downloads

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

// countingRunner counts checks and can block until the context ends.
type countingRunner struct {
	fakeRunner
	n     atomic.Int32
	block bool
}

func (r *countingRunner) FlatPlaylist(ctx context.Context, url, dir string) (Listing, error) {
	r.n.Add(1)
	if r.block {
		<-ctx.Done()
		return Listing{}, ctx.Err()
	}
	return Listing{JSON: []byte(r.out), Filenames: r.names}, r.err
}

// newTestManager returns a manager with one subscription PL1 whose parent
// folder has archive.txt with videos a and b (flatJSON misses c and e).
func newTestManager(t *testing.T, r Runner, dl Downloader) (*Manager, *Store, Subscription) {
	t.Helper()
	s, _ := openStore(t)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	settings := s.Settings()
	settings.YtDlpPath = exe // any existing file: yt-dlp itself is faked
	if err := s.SetSettings(settings); err != nil {
		t.Fatal(err)
	}
	parent := t.TempDir()
	tree(t, parent, map[string]string{ArchiveFileName: "youtube a\nyoutube b\n"})
	sub, err := s.Add("https://www.youtube.com/playlist?list=PL1", parent)
	if err != nil {
		t.Fatal(err)
	}
	m := NewManager(s, nil, WithRunner(r), WithDownloader(dl))
	t.Cleanup(m.Close)
	return m, s, sub
}

func TestManagerCheckQueuesAndRecords(t *testing.T) {
	dl := newFakeDownloader()
	m, s, sub := newTestManager(t, &fakeRunner{out: flatJSON}, dl)
	res, err := m.CheckPlaylist(context.Background(), "PL1")
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Missing) != 2 {
		t.Fatalf("missing = %v", res.Missing)
	}
	got, _ := s.Subscription("PL1")
	if lc := got.LastCheck; lc == nil || lc.Missing != 2 || lc.Total != 7 || lc.Error != "" || time.Since(lc.At) > time.Minute {
		t.Errorf("recorded = %+v", lc)
	}
	eventually(t, "download started", func() bool { return dl.isRunning(sub.URL) })
	st := m.State()
	if st.Queue.QueuedVideos != 2 || len(st.Checking) != 0 {
		t.Errorf("state = %+v", st)
	}

	// The download records c; archive.txt then says only e is missing.
	f, err := os.OpenFile(filepath.Join(sub.ParentDir, ArchiveFileName), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	f.WriteString("youtube c\n")
	f.Close()
	dl.finish(sub.URL, nil)
	eventually(t, "recount", func() bool {
		got, _ := s.Subscription("PL1")
		return got.LastCheck.Missing == 1
	})
	if got, _ := s.Subscription("PL1"); got.LastCheck.Total != 7 {
		t.Errorf("recount changed other fields: %+v", got.LastCheck)
	}
}

func TestManagerDoesNotQueueFolderMismatch(t *testing.T) {
	dl := newFakeDownloader()
	r := &fakeRunner{out: flatJSON, names: []string{`Lessons#\001 - c [c].NA`}}
	m, s, sub := newTestManager(t, r, dl)
	tree(t, sub.ParentDir, map[string]string{"Lessons/000 - Lessons. [PL1].info.json": playlistInfo("PL1", "New title")})
	res, err := m.CheckPlaylist(context.Background(), "PL1")
	if err != nil || !res.FolderMismatch {
		t.Fatalf("check = %+v, %v", res, err)
	}
	got, _ := s.Subscription("PL1")
	if lc := got.LastCheck; !lc.FolderMismatch || lc.TargetDir != filepath.Join(sub.ParentDir, "Lessons#") || lc.ExistingDir != filepath.Join(sub.ParentDir, "Lessons") {
		t.Errorf("recorded = %+v", lc)
	}
	time.Sleep(50 * time.Millisecond)
	if len(dl.started) != 0 || m.State().Queue.QueuedVideos != 0 {
		t.Error("a playlist that would get a second folder was queued")
	}
}

func TestManagerRecordsFailedCheck(t *testing.T) {
	m, s, _ := newTestManager(t, &fakeRunner{err: errors.New("yt-dlp: The playlist does not exist.")}, newFakeDownloader())
	if _, err := m.CheckPlaylist(context.Background(), "PL1"); err == nil {
		t.Fatal("no error")
	}
	got, _ := s.Subscription("PL1")
	if lc := got.LastCheck; lc == nil || lc.Error != "yt-dlp: The playlist does not exist." || lc.Total != 0 {
		t.Errorf("recorded = %+v", lc)
	}
	if _, err := m.CheckPlaylist(context.Background(), "nope"); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown playlist: %v", err)
	}

	settings := s.Settings()
	settings.YtDlpPath = filepath.Join(t.TempDir(), "yt-dlp.exe")
	if err := s.SetSettings(settings); err != nil {
		t.Fatal(err)
	}
	if _, err := m.CheckPlaylist(context.Background(), "PL1"); !errors.Is(err, ErrYtDlpNotFound) {
		t.Errorf("missing yt-dlp: %v", err)
	}
}

func TestManagerCheckAllSkipsRecentCompleteChecks(t *testing.T) {
	r := &countingRunner{fakeRunner: fakeRunner{out: `{"_type":"playlist","id":"x","title":"T","entries":[]}`}}
	m, s, sub := newTestManager(t, r, newFakeDownloader())
	add := func(id string, lc *CheckSummary) {
		if _, err := s.Add("https://www.youtube.com/playlist?list="+id, sub.ParentDir); err != nil {
			t.Fatal(err)
		}
		if lc != nil {
			if err := s.RecordCheck(id, *lc); err != nil {
				t.Fatal(err)
			}
		}
	}
	now := time.Now()
	add("PLrecent", &CheckSummary{At: now.Add(-time.Hour)})                       // skipped
	add("PLmissing", &CheckSummary{At: now.Add(-time.Hour), Missing: 3})          // checked: found videos
	add("PLfailed", &CheckSummary{At: now.Add(-time.Hour), Error: "boom"})        // skipped: failed recently
	add("PLfolder", &CheckSummary{At: now.Add(-time.Hour), FolderMismatch: true}) // checked: needs attention
	add("PLold", &CheckSummary{At: now.Add(-7 * time.Hour)})                      // checked: expired
	n, err := m.CheckAll(context.Background(), 6*time.Hour)                       // PL1 has never been checked
	if err != nil || n != 4 || r.n.Load() != 4 {
		t.Errorf("CheckAll = %d, %v; runner calls %d; want 4 (PL1, missing, folder, old)", n, err, r.n.Load())
	}
	n, _ = m.CheckAll(context.Background(), 0) // 0: check everything
	if n != 6 {
		t.Errorf("CheckAll without skipping = %d, want 6", n)
	}
}

func TestManagerCloseStopsChecks(t *testing.T) {
	r := &countingRunner{block: true}
	m, s, _ := newTestManager(t, r, newFakeDownloader())
	errc := make(chan error, 1)
	go func() { _, err := m.CheckPlaylist(context.Background(), "PL1"); errc <- err }()
	eventually(t, "checking", func() bool { return len(m.State().Checking) == 1 })
	m.Close()
	select {
	case err := <-errc:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("err = %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("check still running after Close")
	}
	if got, _ := s.Subscription("PL1"); got.LastCheck != nil {
		t.Errorf("a cancelled check was recorded: %+v", got.LastCheck)
	}
}

func TestManagerSetConcurrency(t *testing.T) {
	m, s, _ := newTestManager(t, &fakeRunner{}, newFakeDownloader())
	if err := m.SetConcurrency(9); !errors.Is(err, ErrInvalidSettings) {
		t.Errorf("SetConcurrency(9) = %v", err)
	}
	if err := m.SetConcurrency(3); err != nil {
		t.Fatal(err)
	}
	if s.Settings().Concurrency != 3 || m.State().Queue.Concurrency != 3 {
		t.Errorf("settings %d, queue %d", s.Settings().Concurrency, m.State().Queue.Concurrency)
	}
}
