package library

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// ErrNotAVideo is returned for a path that is not a video file.
var ErrNotAVideo = errors.New("not a video file")

// VideoFiles are the files one video consists of.
type VideoFiles struct {
	Video string // absolute path of the video file
	// Sidecars are the absolute paths of its metadata: *.info.json,
	// *.description, thumbnails, subtitles.
	Sidecars   []string
	PlaylistID string // of its folder, as Playlist.ID; "" when it has none
	Title      string
}

// sidecarRest is what follows the video's base name in the name of a file
// yt-dlp wrote next to it. Anything else stays: a LosslessCut project
// ("….mkv.llc") or a cut is the user's own work.
var sidecarRest = regexp.MustCompile(`(?i)^(` +
	`\.(info\.json|description|annotations\.xml|live_chat\.json|comments\.json|url|webloc|desktop)` +
	`|(\.[\w-]+)?\.(webp|jpe?g|png|gif|avif)` + // --write-all-thumbnails adds an ID
	`|(\.[\w-]+)?\.(vtt|srt|ass|ssa|lrc|ttml|srv[123]|json3|sbv)` + // subtitles have a language
	`)$`)

// VideoFiles finds the files that belong to the video file at path. When
// another video file has the same base name (a .mkv next to the .mp4 of one
// video), the metadata is that one's too and is left out.
func (ix *Indexer) VideoFiles(ctx context.Context, path string) (VideoFiles, error) {
	path = filepath.Clean(path)
	dir, name := filepath.Split(path)
	dir = filepath.Clean(dir)
	if !slices.Contains(videoExts, strings.ToLower(filepath.Ext(name))) {
		return VideoFiles{}, fmt.Errorf("%w: %s", ErrNotAVideo, name)
	}
	var (
		l   listing
		err error
	)
	if lerr := ix.leaf(ctx, func() {
		var info os.FileInfo
		if info, err = os.Lstat(path); err != nil {
			return
		}
		if info.IsDir() {
			err = fmt.Errorf("%w: %s is a folder", ErrNotAVideo, name)
			return
		}
		l, err = readListing(dir)
	}); lerr != nil {
		return VideoFiles{}, lerr
	}
	if err != nil {
		return VideoFiles{}, err
	}
	pi, _, err := ix.playlistInfo(ctx, dir, l)
	if err != nil {
		return VideoFiles{}, err
	}
	out := VideoFiles{Video: path}
	if pi.id != nil {
		out.PlaylistID = *pi.id
	}
	if err := ix.leaf(ctx, func() { out.Title = ix.video(dir, l, name, false).Title }); err != nil {
		return VideoFiles{}, err
	}

	base := baseName(name)
	var longer []string // base names of other videos that start with base + "."
	for _, other := range l.videos() {
		if strings.EqualFold(other, name) {
			continue
		}
		b := baseName(other)
		if strings.EqualFold(b, base) {
			return out, nil
		}
		if _, ok := cutPrefixFold(b, base+"."); ok {
			longer = append(longer, b)
		}
	}
	for _, f := range l.files {
		rest, ok := cutPrefixFold(f, base)
		if !ok || !sidecarRest.MatchString(rest) {
			continue
		}
		if slices.ContainsFunc(longer, func(b string) bool { _, ok := cutPrefixFold(f, b+"."); return ok }) {
			continue
		}
		out.Sidecars = append(out.Sidecars, filepath.Join(dir, f))
	}
	return out, nil
}

// cutPrefixFold is strings.CutPrefix without regard to letter case, as Windows
// compares file names.
func cutPrefixFold(s, prefix string) (string, bool) {
	if len(s) < len(prefix) || !strings.EqualFold(s[:len(prefix)], prefix) {
		return s, false
	}
	return s[len(prefix):], true
}
