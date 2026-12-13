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
// Automatic download is on for it; new subscriptions have it off.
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
	if err := s.SetAuto("PL1", true); err != nil {
		t.Fatal(err)
	}
	sub.Auto = true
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

func TestManagerRenamesFolderOnMismatch(t *testing.T) {
	dl := newFakeDownloader()
	r := &fakeRunner{out: flatJSON, names: []string{`Lessons#\001 - c [c].NA`}}
	m, s, sub := newTestManager(t, r, dl)
	tree(t, sub.ParentDir, map[string]string{
		"Lessons/000 - Lessons. [PL1].info.json": playlistInfo("PL1", "New title"),
		"Lessons/001 - a [a].mkv":                "video",
	})
	res, err := m.CheckPlaylist(context.Background(), "PL1")
	if err != nil || res.FolderMismatch || res.ExistingDir != filepath.Join(sub.ParentDir, "Lessons#") {
		t.Fatalf("check = %+v, %v", res, err)
	}
	if _, err := os.Stat(filepath.Join(sub.ParentDir, "Lessons#", "001 - a [a].mkv")); err != nil {
		t.Errorf("video not in the renamed folder: %v", err)
	}
	if _, err := os.Stat(filepath.Join(sub.ParentDir, "Lessons")); !os.IsNotExist(err) {
		t.Errorf("old folder still there: %v", err)
	}
	got, _ := s.Subscription("PL1")
	if lc := got.LastCheck; lc.FolderMismatch || lc.RenamedFrom != filepath.Join(sub.ParentDir, "Lessons") || lc.RenameError != "" {
		t.Errorf("recorded = %+v", lc)
	}
	eventually(t, "queued after the rename", func() bool { return dl.isRunning(sub.URL) })
}

func TestManagerDoesNotQueueWhenRenameFails(t *testing.T) {
	dl := newFakeDownloader()
	r := &fakeRunner{out: flatJSON, names: []string{`Lessons#\001 - c [c].NA`}}
	m, s, sub := newTestManager(t, r, dl)
	tree(t, sub.ParentDir, map[string]string{
		"Lessons/000 - Lessons. [PL1].info.json": playlistInfo("PL1", "New title"),
		"Lessons#/000 - Lessons. [PL1].jpg":      "", // left by an earlier run of yt-dlp
	})
	res, err := m.CheckPlaylist(context.Background(), "PL1")
	if err != nil || !res.FolderMismatch {
		t.Fatalf("check = %+v, %v", res, err)
	}
	got, _ := s.Subscription("PL1")
	if lc := got.LastCheck; !lc.FolderMismatch || lc.RenameError == "" || lc.RenamedFrom != "" ||
		lc.TargetDir != filepath.Join(sub.ParentDir, "Lessons#") || lc.ExistingDir != filepath.Join(sub.ParentDir, "Lessons") {
		t.Errorf("recorded = %+v", lc)
	}
	time.Sleep(50 * time.Millisecond)
	if dl.startedCount() != 0 || m.State().Queue.QueuedVideos != 0 {
		t.Error("a playlist that would get a second folder was queued")
	}
}

func TestManagerAutoDownloadIsOffByDefault(t *testing.T) {
	dl := newFakeDownloader()
	m, s, sub := newTestManager(t, &fakeRunner{out: flatJSON}, dl)
	added, err := m.Add("https://www.youtube.com/playlist?list=PL2", sub.ParentDir)
	if err != nil || added.Auto {
		t.Fatalf("Add = %+v, %v; want auto off", added, err)
	}
	tree(t, sub.ParentDir, map[string]string{"Other/000 - Other [PL3].info.json": playlistInfo("PL3", "Other")})
	imp, err := m.Import(context.Background(), sub.ParentDir)
	if err != nil || len(imp.Added) != 1 || imp.Added[0].Auto {
		t.Fatalf("Import = %+v, %v; want one subscription with auto off", imp, err)
	}

	if _, err := m.CheckPlaylist(context.Background(), "PL2"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(50 * time.Millisecond)
	if dl.startedCount() != 0 {
		t.Error("a check queued a playlist with automatic download off")
	}
	if got, _ := s.Subscription("PL2"); got.LastCheck == nil || got.LastCheck.Missing != 2 || got.Title != "New title" {
		t.Errorf("check not recorded: %+v", got)
	}
	if _, err := m.Download(context.Background(), "PL2"); err != nil {
		t.Fatal(err)
	}
	eventually(t, "download on request", func() bool { return dl.startedCount() == 1 })

	rev := m.State().SubscriptionsRev
	if err := m.SetAuto("PL3", true); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Subscription("PL3"); !got.Auto || m.State().SubscriptionsRev == rev {
		t.Errorf("SetAuto not stored: %+v", got)
	}
	if err := m.SetAuto("nope", true); !errors.Is(err, ErrNotFound) {
		t.Errorf("SetAuto unknown: %v", err)
	}
}

func TestManagerRemoveStopsDownload(t *testing.T) {
	dl := newFakeDownloader()
	m, s, sub := newTestManager(t, &fakeRunner{out: flatJSON}, dl)
	if _, err := m.CheckPlaylist(context.Background(), "PL1"); err != nil {
		t.Fatal(err)
	}
	eventually(t, "running", func() bool { return dl.isRunning(sub.URL) })
	if err := m.Remove("PL1"); err != nil {
		t.Fatal(err)
	}
	eventually(t, "stopped", func() bool { return !dl.isRunning(sub.URL) })
	if _, ok := s.Subscription("PL1"); ok {
		t.Error("subscription not removed")
	}
	if err := m.Remove("PL1"); !errors.Is(err, ErrNotFound) {
		t.Errorf("second Remove: %v", err)
	}
}

func TestManagerSettingsAndState(t *testing.T) {
	m, s, sub := newTestManager(t, &fakeRunner{}, newFakeDownloader())
	want := s.Settings()
	want.Concurrency, want.CheckOnStart, want.CheckIntervalHours = 4, false, 12
	if err := m.SetSettings(want); err != nil {
		t.Fatal(err)
	}
	st := m.State()
	if st.Settings != want || st.Queue.Concurrency != 4 {
		t.Errorf("state = %+v", st)
	}
	bad := want
	bad.Concurrency = 0
	if err := m.SetSettings(bad); !errors.Is(err, ErrInvalidSettings) || m.State().Queue.Concurrency != 4 {
		t.Errorf("invalid settings: %v", err)
	}

	tree(t, sub.ParentDir, map[string]string{"Other/000 - Other [PL2].info.json": playlistInfo("PL2", "Other title")})
	rev := m.State().SubscriptionsRev
	res, err := m.Import(context.Background(), sub.ParentDir)
	if err != nil || len(res.Added) != 1 || res.Added[0].Title != "Other title" {
		t.Fatalf("import = %+v, %v", res, err)
	}
	if m.State().SubscriptionsRev == rev || len(m.Subscriptions()) != 2 {
		t.Error("import not visible in the state")
	}
	if _, err := m.Add("https://www.youtube.com/playlist?list=PL3", sub.ParentDir); err != nil {
		t.Fatal(err)
	}
	if n := len(m.Subscriptions()); n != 3 {
		t.Errorf("%d subscriptions after Add", n)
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
	if err := m.SetSettings(settings); err != nil {
		t.Fatal(err)
	}
	if st := m.State(); st.YtDlpError == "" {
		t.Error("no yt-dlp error in the state")
	}
	if _, err := m.CheckPlaylist(context.Background(), "PL1"); !errors.Is(err, ErrYtDlpNotFound) {
		t.Errorf("missing yt-dlp: %v", err)
	}
	// A setup problem must not overwrite the playlist's own outcome.
	if after, _ := s.Subscription("PL1"); after.LastCheck.Error != "yt-dlp: The playlist does not exist." {
		t.Errorf("last check overwritten: %+v", after.LastCheck)
	}
	if n, err := m.CheckAll(context.Background(), 0); n != 0 || !errors.Is(err, ErrYtDlpNotFound) {
		t.Errorf("CheckAll without yt-dlp = %d, %v", n, err)
	}
}

func TestManagerCheckAllSkipsRecentCompleteChecks(t *testing.T) {
	r := &countingRunner{fakeRunner: fakeRunner{out: `{"_type":"playlist","id":"x","title":"T","entries":[]}`}}
	m, s, sub := newTestManager(t, r, newFakeDownloader())
	add := func(id string, auto bool, lc *CheckSummary) {
		if _, err := s.Add("https://www.youtube.com/playlist?list="+id, sub.ParentDir); err != nil {
			t.Fatal(err)
		}
		if err := s.SetAuto(id, auto); err != nil {
			t.Fatal(err)
		}
		if lc != nil {
			if err := s.RecordCheck(id, *lc); err != nil {
				t.Fatal(err)
			}
		}
	}
	now := time.Now()
	hourAgo := now.Add(-time.Hour)
	add("PLrecent", false, &CheckSummary{At: hourAgo})                       // skipped
	add("PLmissing", true, &CheckSummary{At: hourAgo, Missing: 3})           // checked: auto, videos to queue
	add("PLmanual", false, &CheckSummary{At: hourAgo, Missing: 762})         // skipped: nothing would be queued
	add("PLfailed", false, &CheckSummary{At: hourAgo, Error: "boom"})        // skipped: failed recently
	add("PLfolder", false, &CheckSummary{At: hourAgo, FolderMismatch: true}) // checked: needs attention
	add("PLold", false, &CheckSummary{At: now.Add(-7 * time.Hour)})          // checked: expired
	n, err := m.CheckAll(context.Background(), 6*time.Hour)                  // PL1 has never been checked
	if err != nil || n != 4 || r.n.Load() != 4 {
		t.Errorf("CheckAll = %d, %v; runner calls %d; want 4 (PL1, missing, folder, old)", n, err, r.n.Load())
	}
	n, _ = m.CheckAll(context.Background(), 0) // 0: check everything
	if n != 7 {
		t.Errorf("CheckAll without skipping = %d, want 7", n)
	}
}

func TestManagerStartupCheck(t *testing.T) {
	r := &countingRunner{block: true}
	m, s, _ := newTestManager(t, r, newFakeDownloader())
	settings := s.Settings()
	settings.CheckOnStart = false
	if err := m.SetSettings(settings); err != nil {
		t.Fatal(err)
	}
	if m.StartupCheck() {
		t.Fatal("check on start ran while switched off")
	}

	settings.CheckOnStart = true
	if err := m.SetSettings(settings); err != nil {
		t.Fatal(err)
	}
	if !m.StartupCheck() {
		t.Fatal("check on start did not start")
	}
	eventually(t, "full check running", func() bool {
		st := m.State()
		return st.CheckingAll && st.CheckAllTotal == 1 && len(st.Checking) == 1
	})
	if m.StartCheckAll(0) {
		t.Error("a second full check started while one runs")
	}
	m.Close() // stops the blocked check
	eventually(t, "full check stopped", func() bool {
		st := m.State()
		return !st.CheckingAll && st.CheckAllTotal == 0
	})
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

func TestManagerCountsInaccessiblePlaylist(t *testing.T) {
	r := &fakeRunner{err: errors.New("yt-dlp: [youtube:tab] PL1: YouTube said: The playlist does not exist.")}
	m, s, sub := newTestManager(t, r, newFakeDownloader())
	tree(t, sub.ParentDir, map[string]string{
		"P/000 - P [PL1].info.json": playlistInfo("PL1", "P"),
		"P/001 - a [a].mkv":         "",
		"P/002 - b [b].mp4":         "",
	})
	if _, err := m.CheckPlaylist(context.Background(), "PL1"); err == nil {
		t.Fatal("no error")
	}
	got, _ := s.Subscription("PL1")
	lc := got.LastCheck
	if lc == nil || !lc.Inaccessible || lc.Local == nil || *lc.Local != 2 || lc.LocalOnly == nil || *lc.LocalOnly != 2 {
		t.Fatalf("recorded = %+v", lc)
	}

	r.err = errors.New("yt-dlp: HTTP Error 429: Too Many Requests")
	if _, err := m.CheckPlaylist(context.Background(), "PL1"); err == nil {
		t.Fatal("no error")
	}
	got, _ = s.Subscription("PL1")
	if lc := got.LastCheck; lc.Inaccessible || lc.Local == nil || *lc.Local != 2 || lc.LocalOnly != nil {
		t.Errorf("other failure recorded = %+v (local known, local-only unknown)", lc)
	}
}

func TestManagerRecountsLocalAfterDownload(t *testing.T) {
	dl := newFakeDownloader()
	m, s, sub := newTestManager(t, &fakeRunner{out: flatJSON}, dl)
	tree(t, sub.ParentDir, map[string]string{
		"P/000 - P [PL1].info.json": playlistInfo("PL1", "New title"),
		"P/001 - a [a].mkv":         "",
	})
	if _, err := m.CheckPlaylist(context.Background(), "PL1"); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Subscription("PL1"); got.LastCheck.Local == nil || *got.LastCheck.Local != 1 {
		t.Fatalf("local before = %v", got.LastCheck.Local)
	}
	eventually(t, "downloading", func() bool { return dl.isRunning(sub.URL) })
	tree(t, sub.ParentDir, map[string]string{"P/003 - c [c].mkv": ""}) // what the download writes
	dl.finish(sub.URL, nil)
	eventually(t, "local recounted", func() bool {
		got, _ := s.Subscription("PL1")
		return got.LastCheck.Local != nil && *got.LastCheck.Local == 2
	})
}
