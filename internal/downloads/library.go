package downloads

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

const (
	playlistMarker = "000 - " // yt-dlp prefix of the playlist's own files (--write-playlist-metafiles)
	infoSuffix     = ".info.json"
	maxImportDepth = 8 // folder levels below the import root
)

// FoundPlaylist is a playlist folder of the library whose playlist yt-dlp can
// download again: a YouTube playlist, a YouTube channel tab or a playlist of
// another site.
type FoundPlaylist struct {
	ID    string // the subscription ID (ParseSubscriptionURL)
	URL   string // the URL yt-dlp is run on
	Title string
	Dir   string // the playlist folder; yt-dlp runs in its parent
}

// ImportConflict is a playlist found in a parent folder other than the one it
// is subscribed with (or found twice in one import). The existing
// subscription is kept.
type ImportConflict struct {
	PlaylistID string `json:"playlistId"`
	Dir        string `json:"dir"`
	ParentDir  string `json:"parentDir"` // the parent folder kept for the playlist
}

// ImportResult describes what ImportLibrary did.
type ImportResult struct {
	Added []Subscription `json:"added"`
	// Existing counts playlists that were already subscribed with the same parent folder.
	Existing  int              `json:"existing"`
	Conflicts []ImportConflict `json:"conflicts"`
	// WithoutURL counts playlist folders with no playlist URL in their
	// "000 - *.info.json" (courses converted by process-courses.js, old
	// downloads without the metafile).
	WithoutURL int `json:"withoutUrl"`
}

// ImportLibrary subscribes to every YouTube playlist folder found under root.
func (s *Store) ImportLibrary(ctx context.Context, root string) (ImportResult, error) {
	dir, err := checkDir(root)
	if err != nil {
		return ImportResult{}, err
	}
	found, withoutURL, err := FindPlaylists(ctx, dir)
	if err != nil {
		return ImportResult{}, err
	}
	res := ImportResult{WithoutURL: withoutURL}
	// A playlist found twice in this import keeps its first folder.
	seen := make(map[string]string, len(found))
	unique := found[:0:0]
	for _, p := range found {
		if first, dup := seen[p.ID]; dup {
			res.Conflicts = append(res.Conflicts, ImportConflict{PlaylistID: p.ID, Dir: p.Dir, ParentDir: filepath.Dir(first)})
			continue
		}
		seen[p.ID] = p.Dir
		unique = append(unique, p)
	}
	added, known, err := s.addFound(unique)
	if err != nil {
		return ImportResult{}, err
	}
	res.Added = added
	for _, sub := range known {
		parent := filepath.Dir(seen[sub.PlaylistID])
		if samePath(parent, sub.ParentDir) {
			res.Existing++
			continue
		}
		res.Conflicts = append(res.Conflicts, ImportConflict{PlaylistID: sub.PlaylistID, Dir: seen[sub.PlaylistID], ParentDir: sub.ParentDir})
	}
	return res, nil
}

// FindPlaylists walks root and returns the YouTube playlist folders in it, in
// directory order. A playlist folder is not descended into. withoutURL counts
// playlist folders that carry no YouTube playlist URL. Unreadable folders are
// skipped.
func FindPlaylists(ctx context.Context, root string) (found []FoundPlaylist, withoutURL int, err error) {
	var walk func(dir string, depth int) error
	walk = func(dir string, depth int) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			return nil
		}
		p, isPlaylist := playlistInEntries(dir, entries)
		if isPlaylist {
			if p.ID == "" {
				withoutURL++
			} else {
				found = append(found, p)
			}
			return nil
		}
		if depth >= maxImportDepth {
			return nil
		}
		for _, e := range entries {
			if e.IsDir() && !skipDir(e.Name()) {
				if err := walk(filepath.Join(dir, e.Name()), depth+1); err != nil {
					return err
				}
			}
		}
		return nil
	}
	if err := walk(root, 0); err != nil {
		return nil, 0, err
	}
	return found, withoutURL, nil
}

// FindPlaylistDir returns the playlist folder directly inside parent whose
// "000 - *.info.json" names the playlist id, or ok=false.
func FindPlaylistDir(parent, id string) (p FoundPlaylist, ok bool, err error) {
	entries, err := os.ReadDir(parent)
	if err != nil {
		return FoundPlaylist{}, false, fmt.Errorf("read %s: %w", parent, err)
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		dir := filepath.Join(parent, e.Name())
		sub, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		if p, isPlaylist := playlistInEntries(dir, sub); isPlaylist && p.ID == id {
			return p, true, nil
		}
	}
	return FoundPlaylist{}, false, nil
}

type playlistInfoFile struct {
	Type       string `json:"_type"`
	ID         string `json:"id"`
	Title      string `json:"title"`
	WebpageURL string `json:"webpage_url"`
}

// playlistInEntries reports whether dir is a playlist folder (it has a
// "000 - " file) and, when its "000 - *.info.json" describes a playlist with
// a URL ParseSubscriptionURL accepts, returns it with a non-empty ID.
func playlistInEntries(dir string, entries []os.DirEntry) (FoundPlaylist, bool) {
	isPlaylist := false
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasPrefix(name, playlistMarker) {
			continue
		}
		isPlaylist = true
		if !hasSuffixFold(name, infoSuffix) {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			continue
		}
		var info playlistInfoFile
		if json.Unmarshal(raw, &info) != nil || info.Type != "playlist" {
			continue
		}
		id, canonical, err := ParseSubscriptionURL(info.WebpageURL)
		if err != nil {
			continue
		}
		// Some sites leave the title out of the metafile (Rutube): the folder
		// name, which yt-dlp made from the title, stands in for it.
		title := info.Title
		if title == "" {
			title = filepath.Base(dir)
		}
		return FoundPlaylist{ID: id, URL: canonical, Title: title, Dir: dir}, true
	}
	return FoundPlaylist{Dir: dir}, isPlaylist
}

// skipDir leaves out Windows system folders found at drive roots.
func skipDir(name string) bool {
	return strings.EqualFold(name, "$RECYCLE.BIN") || strings.EqualFold(name, "System Volume Information")
}

func hasSuffixFold(s, suffix string) bool {
	return len(s) >= len(suffix) && strings.EqualFold(s[len(s)-len(suffix):], suffix)
}

// samePath compares cleaned folder paths; Windows paths are case-insensitive.
func samePath(a, b string) bool {
	a, b = filepath.Clean(a), filepath.Clean(b)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}
