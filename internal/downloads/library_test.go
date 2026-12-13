package downloads

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

func libraryTree(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	tree(t, root, map[string]string{
		"Dev/A： colon/000 - A： colon [PL1].info.json":   playlistInfo("PL1", "A: colon"),
		"Dev/A： colon/000 - A： colon [PL1].description": "",
		"Dev/A： colon/001 - v [vid1].info.json":         `{"id":"vid1"}`,
		// A playlist folder is not descended into.
		"Dev/A： colon/extra/000 - X [PL9].info.json": playlistInfo("PL9", "X"),
		"Dev/archive.txt":                       "youtube vid1\n",
		"Health/Deep/B/000 - B [PL2].info.json": playlistInfo("PL2", "B"),
		// Converted course: a playlist folder without a YouTube URL.
		"Courses/C/000 - C [crs].info.json": `{"id":"crs","title":"C"}`,
		// A "000 - " file without an info.json still marks a playlist folder.
		"Old/D/000 - D [PL3].jpg": "",
		// A video info.json is not a playlist.
		"Misc/E/000 - E [vid].info.json": `{"_type":"video","id":"vid","webpage_url":"https://www.youtube.com/watch?v=vid&list=PL4"}`,
		"Empty/.keep":                    "",
	})
	return root
}

func TestFindPlaylists(t *testing.T) {
	root := libraryTree(t)
	found, withoutURL, err := FindPlaylists(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 2 {
		t.Fatalf("found %+v, want PL1 and PL2", found)
	}
	if found[0].ID != "PL1" || found[0].Title != "A: colon" || found[0].Dir != filepath.Join(root, "Dev", "A： colon") {
		t.Errorf("found[0] = %+v", found[0])
	}
	if found[1].ID != "PL2" || found[1].Dir != filepath.Join(root, "Health", "Deep", "B") {
		t.Errorf("found[1] = %+v", found[1])
	}
	if withoutURL != 3 {
		t.Errorf("withoutURL = %d, want 3 (course, folder without info.json, video info.json)", withoutURL)
	}
}

func TestFindPlaylistsCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := FindPlaylists(ctx, libraryTree(t)); !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want context.Canceled", err)
	}
}

func TestImportLibrary(t *testing.T) {
	root := libraryTree(t)
	s, _ := openStore(t)
	res, err := s.ImportLibrary(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Added) != 2 || res.Existing != 0 || len(res.Conflicts) != 0 || res.WithoutURL != 3 {
		t.Fatalf("first import = %+v", res)
	}
	sub, ok := s.Subscription("PL1")
	if !ok || sub.ParentDir != filepath.Join(root, "Dev") || sub.URL != "https://www.youtube.com/playlist?list=PL1" {
		t.Errorf("PL1 subscription = %+v", sub)
	}

	// Re-import with a differently cased root adds nothing.
	res, err = s.ImportLibrary(context.Background(), strings.ToUpper(root[:1])+root[1:])
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Added) != 0 || res.Existing != 2 || len(res.Conflicts) != 0 {
		t.Errorf("re-import = %+v", res)
	}
}

func TestImportLibraryConflicts(t *testing.T) {
	root := t.TempDir()
	tree(t, root, map[string]string{
		"One/P/000 - P [PL1].info.json":   playlistInfo("PL1", "P"),
		"Two/P/000 - P [PL1].info.json":   playlistInfo("PL1", "P"), // the same playlist twice
		"Three/Q/000 - Q [PL2].info.json": playlistInfo("PL2", "Q"),
	})
	s, _ := openStore(t)
	elsewhere := t.TempDir()
	if _, err := s.Add("https://www.youtube.com/playlist?list=PL2", elsewhere); err != nil {
		t.Fatal(err)
	}
	res, err := s.ImportLibrary(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Added) != 1 || res.Added[0].ParentDir != filepath.Join(root, "One") {
		t.Errorf("added = %+v, want PL1 from One", res.Added)
	}
	want := map[string]ImportConflict{
		"PL1": {PlaylistID: "PL1", Dir: filepath.Join(root, "Two", "P"), ParentDir: filepath.Join(root, "One")},
		"PL2": {PlaylistID: "PL2", Dir: filepath.Join(root, "Three", "Q"), ParentDir: elsewhere},
	}
	if len(res.Conflicts) != len(want) {
		t.Fatalf("conflicts = %+v", res.Conflicts)
	}
	for _, c := range res.Conflicts {
		if c != want[c.PlaylistID] {
			t.Errorf("conflict = %+v, want %+v", c, want[c.PlaylistID])
		}
	}
	if sub, _ := s.Subscription("PL2"); sub.ParentDir != elsewhere {
		t.Error("an import changed the parent folder of an existing subscription")
	}
}

func TestImportLibraryMissingRoot(t *testing.T) {
	s, _ := openStore(t)
	if _, err := s.ImportLibrary(context.Background(), filepath.Join(t.TempDir(), "nope")); err == nil {
		t.Error("import of a missing folder succeeded")
	}
}

func TestFindPlaylistDir(t *testing.T) {
	root := libraryTree(t)
	p, ok, err := FindPlaylistDir(filepath.Join(root, "Dev"), "PL1")
	if err != nil || !ok || p.Dir != filepath.Join(root, "Dev", "A： colon") || p.Title != "A: colon" {
		t.Errorf("FindPlaylistDir = %+v, %v, %v", p, ok, err)
	}
	if _, ok, err := FindPlaylistDir(filepath.Join(root, "Dev"), "PL2"); ok || err != nil {
		t.Errorf("found PL2 in Dev: %v, %v", ok, err)
	}
	if _, _, err := FindPlaylistDir(filepath.Join(root, "nope"), "PL1"); err == nil {
		t.Error("no error for a missing parent folder")
	}
}
