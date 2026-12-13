package downloads

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

type fakeRunner struct {
	out   string
	err   error
	calls int
	url   string
	dir   string
}

func (f *fakeRunner) FlatPlaylist(_ context.Context, url, dir string) ([]byte, error) {
	f.calls++
	f.url, f.dir = url, dir
	return []byte(f.out), f.err
}

// flatJSON is trimmed real `--flat-playlist -J` output: entries carry ie_key,
// live_status and the placeholder titles YouTube shows for inaccessible videos.
const flatJSON = `{"_type":"playlist","id":"PL1","title":"New title","playlist_count":7,"entries":[
	{"_type":"url","ie_key":"Youtube","id":"a","title":"Downloaded A","live_status":null},
	{"_type":"url","ie_key":"Youtube","id":"b","title":"Downloaded B"},
	{"_type":"url","ie_key":"Youtube","id":"c","title":"Новое видео"},
	{"_type":"url","ie_key":"Youtube","id":"p","title":"[Private video]"},
	{"_type":"url","ie_key":"Youtube","id":"d","title":"[Deleted video]"},
	{"_type":"url","ie_key":"Youtube","id":"u","title":"Premiere","live_status":"is_upcoming"},
	null,
	{"_type":"url","id":"e","title":"No ie_key"}
]}`

func checkFixture(t *testing.T, files map[string]string) Subscription {
	t.Helper()
	parent := t.TempDir()
	tree(t, parent, files)
	return Subscription{PlaylistID: "PL1", URL: "https://www.youtube.com/playlist?list=PL1", ParentDir: parent}
}

func TestCheck(t *testing.T) {
	sub := checkFixture(t, map[string]string{
		ArchiveFileName: "youtube a\r\nYoutube b\n\nyoutube other\n",
		"Old title/000 - Old title [PL1].info.json": playlistInfo("PL1", "Old title"),
	})
	r := &fakeRunner{out: flatJSON}
	res, err := Check(context.Background(), r, sub)
	if err != nil {
		t.Fatal(err)
	}
	if r.url != sub.URL || r.dir != sub.ParentDir {
		t.Errorf("runner got %q in %q", r.url, r.dir)
	}
	if res.PlaylistID != "PL1" || res.Title != "New title" || res.Total != 7 {
		t.Errorf("result = %+v", res)
	}
	if got := ids(res.Missing); got != "c@3,e@8" {
		t.Errorf("missing = %s", got)
	}
	if got := ids(res.Unavailable); got != "p@4,d@5" {
		t.Errorf("unavailable = %s", got)
	}
	if got := ids(res.Upcoming); got != "u@6" {
		t.Errorf("upcoming = %s", got)
	}
	if res.Missing[0].Title != "Новое видео" {
		t.Errorf("title = %q", res.Missing[0].Title)
	}
	if res.ExistingDir != filepath.Join(sub.ParentDir, "Old title") || res.ExistingTitle != "Old title" || !res.TitleChanged {
		t.Errorf("existing = %q %q changed=%v", res.ExistingDir, res.ExistingTitle, res.TitleChanged)
	}
	at := time.Unix(100, 0)
	if s := res.Summary(at); s != (CheckSummary{At: at, Title: "New title", Total: 7, Missing: 2, Unavailable: 2, Upcoming: 1}) {
		t.Errorf("summary = %+v", s)
	}
}

func TestCheckNewPlaylistWithoutArchive(t *testing.T) {
	sub := checkFixture(t, nil)
	res, err := Check(context.Background(), &fakeRunner{out: flatJSON}, sub)
	if err != nil {
		t.Fatal(err)
	}
	if got := ids(res.Missing); got != "a@1,b@2,c@3,e@8" {
		t.Errorf("missing = %s", got)
	}
	if res.ExistingDir != "" || res.TitleChanged {
		t.Errorf("existing = %q changed=%v", res.ExistingDir, res.TitleChanged)
	}
}

func TestCheckSameTitle(t *testing.T) {
	sub := checkFixture(t, map[string]string{"P/000 - P [PL1].info.json": playlistInfo("PL1", "New title")})
	res, err := Check(context.Background(), &fakeRunner{out: flatJSON}, sub)
	if err != nil || res.TitleChanged || res.ExistingDir == "" {
		t.Errorf("result = %+v, %v", res, err)
	}
}

func TestCheckErrors(t *testing.T) {
	runErr := errors.New("yt-dlp: The playlist does not exist.")
	cases := map[string]struct {
		runner *fakeRunner
		want   error
	}{
		"runner error":   {&fakeRunner{err: runErr}, runErr},
		"malformed JSON": {&fakeRunner{out: `{"_type":`}, nil},
		"not a playlist": {&fakeRunner{out: `{"_type":"video","id":"x"}`}, nil},
	}
	for name, c := range cases {
		_, err := Check(context.Background(), c.runner, checkFixture(t, nil))
		if err == nil || (c.want != nil && !errors.Is(err, c.want)) {
			t.Errorf("%s: err = %v, want %v", name, err, c.want)
		}
	}

	r := &fakeRunner{out: flatJSON}
	sub := checkFixture(t, nil)
	sub.ParentDir = filepath.Join(sub.ParentDir, "gone")
	if _, err := Check(context.Background(), r, sub); err == nil || r.calls != 0 {
		t.Errorf("missing parent: err = %v, runner calls = %d (want an error before any request)", err, r.calls)
	}
}

func TestReadArchive(t *testing.T) {
	dir := t.TempDir()
	tree(t, dir, map[string]string{ArchiveFileName: "youtube Ev723nF8OYg\r\n  youtube  Fy4ZFhG3T9I  \n\ngarbage\nvimeo 123\n"})
	a, err := ReadArchive(filepath.Join(dir, ArchiveFileName))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		ie, id string
		want   bool
	}{
		{"Youtube", "Ev723nF8OYg", true},
		{"", "Fy4ZFhG3T9I", true},
		{"Vimeo", "123", true},
		{"Youtube", "ev723nf8oyg", false}, // video IDs are case-sensitive
		{"Youtube", "garbage", false},
	} {
		if got := a.Has(c.ie, c.id); got != c.want {
			t.Errorf("Has(%q, %q) = %v, want %v", c.ie, c.id, got, c.want)
		}
	}
	if len(a) != 3 {
		t.Errorf("archive has %d entries, want 3", len(a))
	}
	empty, err := ReadArchive(filepath.Join(dir, "missing.txt"))
	if err != nil || len(empty) != 0 {
		t.Errorf("missing archive = %v, %v", empty, err)
	}
	if _, err := ReadArchive(dir); err == nil {
		t.Error("no error when the archive path is a folder")
	}
}
