package downloads

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

type fakeRunner struct {
	out   string
	names []string
	err   error
	calls int
	url   string
	dir   string
}

func (f *fakeRunner) FlatPlaylist(_ context.Context, url, dir string) (Listing, error) {
	f.calls++
	f.url, f.dir = url, dir
	return Listing{JSON: []byte(f.out), Filenames: f.names}, f.err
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
	if res.TargetDir != "" || res.FolderMismatch {
		t.Errorf("target = %q mismatch=%v without file names", res.TargetDir, res.FolderMismatch)
	}
	at := time.Unix(100, 0)
	want := CheckSummary{At: at, Title: "New title", Total: 7, Missing: 2, Unavailable: 2, Upcoming: 1,
		TitleChanged: true, ExistingDir: res.ExistingDir}
	s := res.Summary(at)
	if s.Local == nil || *s.Local != 0 || s.LocalOnly == nil || *s.LocalOnly != 0 {
		t.Errorf("local counts = %v, %v; want 0, 0", s.Local, s.LocalOnly)
	}
	s.Local, s.LocalOnly = nil, nil
	if s != want {
		t.Errorf("summary = %+v, want %+v", s, want)
	}
}

func TestCheckLocalCounts(t *testing.T) {
	sub := checkFixture(t, map[string]string{
		// a and the private p were downloaded; p and d are unavailable now.
		ArchiveFileName:                               "youtube a\nyoutube p\n",
		"P/000 - P [PL1].info.json":                   playlistInfo("PL1", "New title"),
		"P/001 - Downloaded A [a].mkv":                "",
		"P/004 - Was public [p].mp4":                  "",
		"P/009 - Removed from the playlist [zz].webm": "",
		"P/010 - No id in the name.MP4":               "",
		"P/001 - Downloaded A [a].info.json":          "{}",
		"P/sub/011 - nested [y].mkv":                  "",
	})
	res, err := Check(context.Background(), &fakeRunner{out: flatJSON}, sub)
	if err != nil {
		t.Fatal(err)
	}
	if res.Local != 4 || res.LocalOnly != 2 {
		t.Errorf("local %d, local only %d; want 4 and 2 (p is private now, zz left the playlist)", res.Local, res.LocalOnly)
	}
	// Unavailable counts every private/deleted entry, downloaded or not.
	if got := ids(res.Unavailable); got != "p@4,d@5" {
		t.Errorf("unavailable = %s", got)
	}
	if got := ids(res.Missing); got != "b@2,c@3,e@8" {
		t.Errorf("missing = %s", got)
	}
	// Only the unavailable videos that were never downloaded are skipped.
	if !slices.Equal(res.skip, []string{"d"}) {
		t.Errorf("skip = %q", res.skip)
	}
}

// TestCheckUntitledEntries: yt-dlp 2026.12 lists private and deleted YouTube
// videos without a title and with every other field null (measured in #57).
func TestCheckUntitledEntries(t *testing.T) {
	const flat = `{"_type":"playlist","id":"PL1","title":"P","entries":[
		{"_type":"url","ie_key":"Youtube","id":"l06M-dsQf3Q","url":"https://www.youtube.com/watch?v=l06M-dsQf3Q","title":null,"duration":null,"live_status":null,"availability":null},
		{"_type":"url","ie_key":"Youtube","id":"n1PCW0C1aiM","title":"Shadow Of The Day","duration":258,"live_status":null,"availability":null},
		{"_type":"url","ie_key":"Youtube","id":"TN7s1q3L-S0","title":null,"duration":null},
		{"_type":"url","id":"noie","title":""},
		{"_type":"url","ie_key":"Rutube","id":"0a1b","title":null}
	]}`
	sub := checkFixture(t, map[string]string{ArchiveFileName: "youtube TN7s1q3L-S0\n"})
	res, err := Check(context.Background(), &fakeRunner{out: flat}, sub)
	if err != nil {
		t.Fatal(err)
	}
	if got := ids(res.Unavailable); got != "l06M-dsQf3Q@1,TN7s1q3L-S0@3,noie@4" {
		t.Errorf("unavailable = %s", got)
	}
	// Another site's entry without a title is still downloaded.
	if got := ids(res.Missing); got != "n1PCW0C1aiM@2,0a1b@5" {
		t.Errorf("missing = %s", got)
	}
	if !slices.Equal(res.skip, []string{"l06M-dsQf3Q", "noie"}) {
		t.Errorf("skip = %q", res.skip)
	}
	if s := res.Summary(time.Unix(0, 0)); s.Unavailable != 3 || s.Missing != 2 || s.Total != 5 {
		t.Errorf("summary = %+v", s)
	}
}

func TestLocalVideos(t *testing.T) {
	dir := t.TempDir()
	tree(t, dir, map[string]string{
		"001 - Title [part 1] [abc_DEF-12].mkv": "",
		"002 - [HD] Title [x1].MP4":             "",
		"003 - Plain.webm":                      "",
		"003 - Plain.webm.part":                 "",
		"004 - Thumb [x2].webp":                 "",
		"sub/005 - Nested [x3].mkv":             "",
	})
	videos, err := LocalVideos(dir)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, v := range videos {
		got[v.Name] = v.ID
	}
	want := map[string]string{"001 - Title [part 1] [abc_DEF-12].mkv": "abc_DEF-12", "002 - [HD] Title [x1].MP4": "x1", "003 - Plain.webm": ""}
	if len(got) != len(want) {
		t.Fatalf("videos = %v", got)
	}
	for name, id := range want {
		if got[name] != id {
			t.Errorf("%s: id %q, want %q", name, got[name], id)
		}
	}
	if _, err := LocalVideos(filepath.Join(dir, "missing")); err == nil {
		t.Error("no error for a missing folder")
	}
}

func TestIsPlaylistInaccessible(t *testing.T) {
	if !IsPlaylistInaccessible(errors.New("yt-dlp: [youtube:tab] PLx: YouTube said: The playlist does not exist.")) {
		t.Error("inaccessible playlist not recognised")
	}
	if IsPlaylistInaccessible(errors.New("yt-dlp: HTTP Error 429")) || IsPlaylistInaccessible(nil) {
		t.Error("other errors taken for an inaccessible playlist")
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

func TestCheckTargetFolder(t *testing.T) {
	// The playlist "Lessons." on disk: Windows drops the trailing "." of a
	// folder name, while yt-dlp 2026.12 turns it into "#" itself.
	files := map[string]string{"Lessons/000 - Lessons. [PL1].info.json": playlistInfo("PL1", "New title")}
	names := []string{`Lessons#\001 - a [a].NA`, `Lessons#\002 - b [b].NA`}
	cases := map[string]struct {
		files       map[string]string
		names       []string
		target      string
		mismatch    bool
		existingDir string
	}{
		"renamed by sanitizing": {files, names, "Lessons#", true, "Lessons"},
		"same folder":           {files, []string{`Lessons\001 - a [a].NA`}, "Lessons", false, "Lessons"},
		"first download":        {nil, names, "Lessons#", false, ""},
		"case only":             {files, []string{`LESSONS\001 - a [a].NA`}, "LESSONS", false, "Lessons"},
		"files in parent":       {files, []string{`001 - a [a].NA`}, "", false, "Lessons"},
	}
	for name, c := range cases {
		sub := checkFixture(t, c.files)
		res, err := Check(context.Background(), &fakeRunner{out: flatJSON, names: c.names}, sub)
		if err != nil {
			t.Fatal(err)
		}
		wantTarget := ""
		if c.target != "" {
			wantTarget = filepath.Join(sub.ParentDir, c.target)
		}
		if res.TargetDir != wantTarget || res.FolderMismatch != c.mismatch {
			t.Errorf("%s: target %q mismatch %v, want %q %v", name, res.TargetDir, res.FolderMismatch, wantTarget, c.mismatch)
		}
		if c.existingDir != "" && res.ExistingDir != filepath.Join(sub.ParentDir, c.existingDir) {
			t.Errorf("%s: existing %q", name, res.ExistingDir)
		}
	}
	abs := filepath.Join(t.TempDir(), "Elsewhere", "001 - a.NA")
	if got := targetDir(`C:\parent`, []string{abs}); got != filepath.Dir(abs) {
		t.Errorf("absolute file name: target %q", got)
	}
}

func TestCheckWithoutPlaylistTitle(t *testing.T) {
	// Rutube's flat listing has no title: the file names say "NA" for it.
	const flat = `{"_type":"playlist","id":"1207331","title":null,"entries":[{"_type":"url","ie_key":"Rutube","id":"0a1b","title":"Part 15"}]}`
	sub := checkFixture(t, map[string]string{
		ArchiveFileName: "rutube 0a1b\n",
		"JavaScript： The Hard Parts, v3/000 - JS [1207331].info.json": `{"_type":"playlist","id":"1207331","title":"JavaScript: The Hard Parts, v3","webpage_url":"https://rutube.ru/plst/1207331/"}`,
		"JavaScript： The Hard Parts, v3/001 - Part 15 [0a1b].mp4":     "",
	})
	sub.PlaylistID, sub.URL = "https://rutube.ru/plst/1207331", "https://rutube.ru/plst/1207331/"
	res, err := Check(context.Background(), &fakeRunner{out: flat, names: []string{`NA\001 - Part 15 [0a1b].NA`}}, sub)
	if err != nil {
		t.Fatal(err)
	}
	if res.TargetDir != "" || res.FolderMismatch || res.TitleChanged {
		t.Errorf("target %q mismatch %v title changed %v: a missing title must not rename the folder to NA", res.TargetDir, res.FolderMismatch, res.TitleChanged)
	}
	if res.ExistingDir == "" || res.Total != 1 || len(res.Missing) != 0 || res.Local != 1 || res.LocalOnly != 0 {
		t.Errorf("result = %+v", res)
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
