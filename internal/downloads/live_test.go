package downloads

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestLiveLibrary runs the import and the check against a real library and the
// real yt-dlp. It is skipped unless DOWNLOADS_LIVE_ROOTS is set:
//
//	DOWNLOADS_LIVE_ROOTS="V:\;B:\" DOWNLOADS_LIVE_CHECK=3 go test -run TestLiveLibrary -v ./internal/downloads/
//
// DOWNLOADS_LIVE_ROOTS: library folders separated by ";" (read only).
// DOWNLOADS_LIVE_CHECK: how many found playlists to check on YouTube (default 0),
// or a ";"-separated list of playlist IDs. DOWNLOADS_LIVE_YTDLP: yt-dlp path
// (default: from PATH). The store is written to a temporary folder.
func TestLiveLibrary(t *testing.T) {
	roots := os.Getenv("DOWNLOADS_LIVE_ROOTS")
	if roots == "" {
		t.Skip("DOWNLOADS_LIVE_ROOTS not set")
	}
	s, _ := openStore(t)
	for root := range strings.SplitSeq(roots, ";") {
		start := time.Now()
		res, err := s.ImportLibrary(context.Background(), root)
		if err != nil {
			t.Fatalf("import %s: %v", root, err)
		}
		t.Logf("import %s in %v: added %d, existing %d, conflicts %d, without URL %d",
			root, time.Since(start).Round(time.Millisecond), len(res.Added), res.Existing, len(res.Conflicts), res.WithoutURL)
		for _, c := range res.Conflicts {
			t.Logf("  conflict %s: %s (kept parent %s)", c.PlaylistID, c.Dir, c.ParentDir)
		}
	}
	subs := s.Subscriptions()
	t.Logf("%d subscriptions", len(subs))

	var toCheck []Subscription
	sel := os.Getenv("DOWNLOADS_LIVE_CHECK")
	for i, sub := range subs {
		if strings.Contains(";"+sel+";", ";"+sub.PlaylistID+";") || (sel != "" && sel[0] >= '0' && sel[0] <= '9' && i < atoi(sel)) {
			toCheck = append(toCheck, sub)
		}
	}
	if len(toCheck) == 0 {
		return
	}
	exe, err := ResolveExe(os.Getenv("DOWNLOADS_LIVE_YTDLP"))
	if err != nil {
		t.Fatal(err)
	}
	for _, sub := range toCheck {
		start := time.Now()
		res, err := Check(context.Background(), YtDlp{Exe: exe}, sub)
		if err != nil {
			t.Errorf("check %s (%s): %v", sub.PlaylistID, sub.ParentDir, err)
			continue
		}
		t.Logf("check %s in %v: %q total %d, missing %d %s, unavailable %d, upcoming %d, folder %q, title changed %v",
			sub.PlaylistID, time.Since(start).Round(time.Millisecond), res.Title, res.Total, len(res.Missing), ids(res.Missing),
			len(res.Unavailable), len(res.Upcoming), filepath.Base(res.ExistingDir), res.TitleChanged)
		if res.FolderMismatch {
			t.Logf("  FOLDER MISMATCH: existing %q, yt-dlp would use %q", res.ExistingDir, res.TargetDir)
		}
	}
}

func atoi(s string) int {
	n := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			break
		}
		n = n*10 + int(c-'0')
	}
	return n
}
