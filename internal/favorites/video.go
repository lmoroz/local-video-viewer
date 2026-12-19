package favorites

import (
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"runtime"
	"strings"
	"unicode/utf8"
)

// MaxNoteLength caps a bookmark note, in characters.
const MaxNoteLength = 500

// ErrInvalid is returned for a video snapshot or bookmark that fails validation.
var ErrInvalid = errors.New("invalid favorite")

// keySeparator joins the parts of a key. It cannot occur in a Windows path or
// a file name, and checkID rejects IDs that contain it.
const keySeparator = "|"

// Video is the snapshot of a library video that the Favorites page shows
// without scanning the library. Dir, PlaylistID and VideoID are the video
// page route: /video/{playlistId}/{videoId}?dir={dir}.
type Video struct {
	// Dir is the library folder the video was opened from (the dir query
	// parameter), normalized like normalizePath in
	// frontend/src/shared/lib/libraryPath.js.
	Dir        string `json:"dir"`
	PlaylistID string `json:"playlistId"`
	// VideoID is the route's video ID: the *.info.json id, else the file name.
	VideoID       string  `json:"videoId"`
	PlaylistTitle string  `json:"playlistTitle"`
	Title         string  `json:"title"`
	Uploader      string  `json:"uploader"`
	Duration      float64 `json:"duration"` // seconds; 0 when unknown
	// Thumbnail and Path are absolute paths inside Dir; Thumbnail is empty
	// when the video has none.
	Thumbnail string `json:"thumbnail"`
	Path      string `json:"path"`
}

// Key identifies the favorite of a video: the same video maps to one key
// whatever the spelling of its library folder. It equals
// normalizePath(dir).toLowerCase() + "|" + playlistId + "|" + videoId in the
// frontend (Windows compares paths without regard to letter case; the IDs
// are compared exactly).
func Key(dir, playlistID, videoID string) string {
	return strings.ToLower(NormalizeDir(dir)) + keySeparator + playlistID + keySeparator + videoID
}

// NormalizeDir is normalizePath of frontend/src/shared/lib/libraryPath.js on
// Windows (quotes, separators, drive letter, trailing separator) and
// filepath.Clean elsewhere. It works on the text only.
func NormalizeDir(raw string) string {
	p := strings.TrimSpace(strings.Trim(strings.TrimSpace(raw), `"`))
	if p == "" {
		return ""
	}
	if runtime.GOOS != "windows" {
		return filepath.Clean(p)
	}
	p = strings.ReplaceAll(p, "/", `\`)
	unc := strings.HasPrefix(p, `\\`)
	for strings.Contains(p, `\\`) {
		p = strings.ReplaceAll(p, `\\`, `\`)
	}
	if unc {
		p = `\` + p
	}
	if len(p) >= 2 && p[1] == ':' && 'a' <= p[0] && p[0] <= 'z' {
		p = string(p[0]-'a'+'A') + p[1:]
	}
	// A drive root keeps its separator: "E:" alone is the current folder of that drive.
	if len(p) >= 2 && p[1] == ':' && 'A' <= p[0] && p[0] <= 'Z' && (len(p) == 2 || p == p[:2]+`\`) {
		return p[:2] + `\`
	}
	if len(p) > 1 {
		p = strings.TrimSuffix(p, `\`)
	}
	return p
}

// normalize validates a snapshot and returns it in its stored form.
func (v Video) normalize() (Video, error) {
	v.Dir = NormalizeDir(v.Dir)
	if v.Dir == "" || !filepath.IsAbs(v.Dir) {
		return v, fmt.Errorf("%w: library folder %q is not an absolute path", ErrInvalid, v.Dir)
	}
	if err := checkID("playlist", v.PlaylistID); err != nil {
		return v, err
	}
	if err := checkID("video", v.VideoID); err != nil {
		return v, err
	}
	var err error
	if v.Path, err = fileIn(v.Dir, v.Path, "video file"); err != nil {
		return v, err
	}
	if v.Path == "" {
		return v, fmt.Errorf("%w: no video file path", ErrInvalid)
	}
	if v.Thumbnail, err = fileIn(v.Dir, v.Thumbnail, "thumbnail"); err != nil {
		return v, err
	}
	if math.IsNaN(v.Duration) || math.IsInf(v.Duration, 0) || v.Duration < 0 {
		return v, fmt.Errorf("%w: duration %v", ErrInvalid, v.Duration)
	}
	v.Title = strings.TrimSpace(v.Title)
	v.PlaylistTitle = strings.TrimSpace(v.PlaylistTitle)
	v.Uploader = strings.TrimSpace(v.Uploader)
	return v, nil
}

func checkID(what, id string) error {
	if id == "" || strings.Contains(id, keySeparator) {
		return fmt.Errorf("%w: %s ID %q is empty or contains %q", ErrInvalid, what, id, keySeparator)
	}
	return nil
}

// fileIn cleans path, which must be empty or an absolute path inside dir.
func fileIn(dir, path, what string) (string, error) {
	if path == "" {
		return "", nil
	}
	if !filepath.IsAbs(path) {
		return "", fmt.Errorf("%w: %s %q is not an absolute path", ErrInvalid, what, path)
	}
	path = filepath.Clean(path)
	if !isWithin(path, filepath.Clean(dir)) {
		return "", fmt.Errorf("%w: %s %q is outside the library folder %q", ErrInvalid, what, path, dir)
	}
	return path, nil
}

// isWithin reports whether the cleaned path lies inside the cleaned dir,
// comparing case-insensitively on Windows (library.IsWithin, without the
// import).
func isWithin(path, dir string) bool {
	if len(path) <= len(dir) {
		return false
	}
	if !samePath(path[:len(dir)], dir) {
		return false
	}
	return path[len(dir)] == filepath.Separator || dir[len(dir)-1] == filepath.Separator
}

func samePath(a, b string) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

// merge refreshes a stored snapshot with a newer one; empty display fields of
// the newer one keep the stored values (a card may not know the playlist
// title), and so do paths that differ only in letter case on Windows (the
// API spells video paths after the dir query parameter), so a library
// opened under another spelling does not rewrite every entry it touches.
func (v Video) merge(newer Video) Video {
	out := newer
	for _, p := range []struct{ stored, newer *string }{{&v.Dir, &out.Dir}, {&v.Path, &out.Path}, {&v.Thumbnail, &out.Thumbnail}} {
		if samePath(*p.stored, *p.newer) {
			*p.newer = *p.stored
		}
	}
	if out.PlaylistTitle == "" {
		out.PlaylistTitle = v.PlaylistTitle
	}
	if out.Title == "" {
		out.Title = v.Title
	}
	if out.Uploader == "" {
		out.Uploader = v.Uploader
	}
	if out.Duration == 0 {
		out.Duration = v.Duration
	}
	if out.Thumbnail == "" {
		out.Thumbnail = v.Thumbnail
	}
	return out
}

// normalizeNote trims a bookmark note and checks its length.
func normalizeNote(note string) (string, error) {
	note = strings.TrimSpace(note)
	if n := utf8.RuneCountInString(note); n > MaxNoteLength {
		return "", fmt.Errorf("%w: note is %d characters long, at most %d allowed", ErrInvalid, n, MaxNoteLength)
	}
	return note, nil
}

// normalizeSeconds checks a bookmark position and rounds it to milliseconds.
func normalizeSeconds(seconds float64) (float64, error) {
	if math.IsNaN(seconds) || math.IsInf(seconds, 0) || seconds < 0 {
		return 0, fmt.Errorf("%w: bookmark position %v s", ErrInvalid, seconds)
	}
	return math.Round(seconds*1000) / 1000, nil
}
