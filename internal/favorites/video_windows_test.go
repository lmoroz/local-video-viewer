package favorites

import "testing"

// The cases of normalizePath in frontend/src/shared/lib/libraryPath.js: keys
// computed by the frontend must match the store's.
func TestNormalizeDirMatchesTheFrontend(t *testing.T) {
	for in, want := range map[string]string{
		`V:\Develop`:             `V:\Develop`,
		`v:/Develop/`:            `V:\Develop`,
		` "V:\Develop\" `:        `V:\Develop`,
		`V:\\Develop\\\Курсы`:    `V:\Develop\Курсы`,
		`e:`:                     `E:\`,
		`E:\`:                    `E:\`,
		`e:/`:                    `E:\`,
		`\\server\share\Videos\`: `\\server\share\Videos`,
		`//server//share/Videos`: `\\server\share\Videos`,
		`V:\Develop\..\Develop`:  `V:\Develop\..\Develop`, // text only, like the frontend
		`"`:                      ``,
		``:                       ``,
		`V:\Плейлисты с пробелом\ `: `V:\Плейлисты с пробелом`,
	} {
		if got := NormalizeDir(in); got != want {
			t.Errorf("NormalizeDir(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestOneEntryWhateverTheFolderSpelling(t *testing.T) {
	events := 0
	s, file := openStore(t, WithOnChange(func([]Entry) { events++ }))
	spellings := []string{`V:\Develop`, `v:/develop/`, `"V:\DEVELOP\"`, `V:\\develop`}
	paths := []string{`V:\Develop\Playlist\vid1.mkv`, `v:\develop\playlist\vid1.mkv`, `V:\DEVELOP\PLAYLIST\VID1.MKV`, `V:\develop\Playlist\vid1.mkv`}
	for i, dir := range spellings {
		v := Video{
			Dir: dir, PlaylistID: "PL1", VideoID: "vid1", Title: "T",
			Path: paths[i], Thumbnail: `v:\develop\playlist\vid1.webp`,
		}
		if i%2 == 0 {
			if _, err := s.SetStarred(v, true); err != nil {
				t.Fatalf("SetStarred(%q): %v", dir, err)
			}
		} else if _, err := s.AddBookmark(v, float64(i), ""); err != nil {
			t.Fatalf("AddBookmark(%q): %v", dir, err)
		}
	}
	got := reopen(t, file).List()
	if len(got) != 1 {
		t.Fatalf("%d entries for one video, want 1: %+v", len(got), got)
	}
	e := got[0]
	if e.Key != `v:\develop|PL1|vid1` || !e.Starred || len(e.Bookmarks) != 2 {
		t.Errorf("entry = %+v", e)
	}
	// Spellings that differ only in letter case keep the first one: the
	// starred-again call wrote nothing.
	if e.Video.Dir != `V:\Develop` || e.Video.Path != paths[0] || events != 3 {
		t.Errorf("stored %q, %q after %d writes; want the first spelling and 3 writes", e.Video.Dir, e.Video.Path, events)
	}
	// IDs are compared exactly: another letter case is another video.
	if _, err := s.SetStarred(Video{Dir: `V:\Develop`, PlaylistID: "PL1", VideoID: "VID1", Path: `V:\Develop\P\VID1.mkv`}, true); err != nil {
		t.Fatal(err)
	}
	if n := len(s.List()); n != 2 {
		t.Errorf("%d entries, want 2 (video IDs are case-sensitive)", n)
	}
	// The library folder is compared without regard to letter case.
	if err := s.UpdateBookmark(Key(`v:\DEVELOP\`, "PL1", "vid1"), e.Bookmarks[0].ID, "n"); err != nil {
		t.Errorf("UpdateBookmark with a key from another spelling: %v", err)
	}
}
