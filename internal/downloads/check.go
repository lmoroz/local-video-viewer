package downloads

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// ArchiveFileName is the yt-dlp download archive in the folder yt-dlp runs in
// (the user's config has --download-archive archive.txt, a relative path).
const ArchiveFileName = "archive.txt"

// Runner lists a playlist with yt-dlp.
type Runner interface {
	// FlatPlaylist runs
	// `yt-dlp --flat-playlist --dump-single-json --no-download-archive <url>`
	// in dir.
	FlatPlaylist(ctx context.Context, url, dir string) (Listing, error)
}

// Listing is the flat listing of a playlist.
type Listing struct {
	JSON []byte // the --dump-single-json output
	// Filenames are the paths yt-dlp would give the entries, relative to the
	// folder it runs in (or absolute, if the output template is).
	Filenames []string
}

// Entry is a video of a playlist.
type Entry struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Index int    `json:"index"` // 1-based position in the playlist
}

// CheckResult is what a check of one playlist found.
type CheckResult struct {
	PlaylistID string `json:"playlistId"`
	Title      string `json:"title"`
	Total      int    `json:"total"`
	// Missing are the videos to download: not in archive.txt (never
	// downloaded, or interrupted: a .part file is resumed by yt-dlp).
	Missing []Entry `json:"missing"`
	// Unavailable are private or deleted videos, downloaded or not; they
	// cannot be downloaded.
	Unavailable []Entry `json:"unavailable"`
	// Upcoming are scheduled premieres and streams that have not started.
	Upcoming []Entry `json:"upcoming"`
	// ExistingDir is the playlist folder in the parent folder ("" before the
	// first download) and ExistingTitle the title recorded there.
	ExistingDir   string `json:"existingDir"`
	ExistingTitle string `json:"existingTitle"`
	// TitleChanged is set when the playlist was renamed on YouTube: yt-dlp
	// names the folder after the current title, so it would start a new one.
	TitleChanged bool `json:"titleChanged"`
	// TargetDir is the folder yt-dlp will download into ("" if unknown).
	TargetDir string `json:"targetDir"`
	// FolderMismatch is set when TargetDir differs from ExistingDir: a
	// download would start a second folder for the playlist. Besides a rename
	// on YouTube this happens when yt-dlp changes how it sanitizes names
	// (2026.12: a trailing "." became "#").
	FolderMismatch bool `json:"folderMismatch"`
	// Local counts the video files in the playlist folder; LocalOnly those of
	// them whose video is unavailable on YouTube or no longer in the playlist
	// (files without an [id] in the name are not counted there).
	Local     int `json:"local"`
	LocalOnly int `json:"localOnly"`

	// skip are the IDs of the unavailable videos that are not in archive.txt:
	// the download asks yt-dlp to pass over them (see YtDlp.Download).
	skip []string
	// onDisk are the IDs of the downloaded videos in the playlist folder.
	onDisk []string
}

// Summary is the persisted form of the result.
func (r CheckResult) Summary(at time.Time) CheckSummary {
	return CheckSummary{
		At:          at,
		Title:       r.Title,
		Total:       r.Total,
		Missing:     len(r.Missing),
		Unavailable: len(r.Unavailable),
		Upcoming:    len(r.Upcoming),

		TitleChanged:   r.TitleChanged,
		FolderMismatch: r.FolderMismatch,
		ExistingDir:    r.ExistingDir,
		TargetDir:      r.TargetDir,

		Local:     intPtr(r.Local),
		LocalOnly: intPtr(r.LocalOnly),
	}
}

// Titles YouTube shows in place of videos the viewer cannot access.
var unavailableTitles = map[string]bool{
	"[Private video]":     true,
	"[Deleted video]":     true,
	"[Unavailable video]": true,
}

// unavailable reports a flat entry of a video nobody can download: one with a
// placeholder title, or a YouTube entry without a title. yt-dlp 2026.12 lists
// private and deleted videos with every field but the id empty, signed in or
// not (measured in #57); other sites may leave titles out of flat listings.
func (e *flatEntry) unavailable() bool {
	if unavailableTitles[e.Title] {
		return true
	}
	return e.Title == "" && (e.IEKey == "" || strings.EqualFold(e.IEKey, "youtube"))
}

type flatPlaylist struct {
	Type    string       `json:"_type"`
	ID      string       `json:"id"`
	Title   string       `json:"title"`
	Entries []*flatEntry `json:"entries"`
}

type flatEntry struct {
	ID         string `json:"id"`
	Title      string `json:"title"`
	IEKey      string `json:"ie_key"`
	LiveStatus string `json:"live_status"`
}

// Check lists the playlist of sub on YouTube and compares it with the
// download archive in sub.ParentDir.
func Check(ctx context.Context, r Runner, sub Subscription) (CheckResult, error) {
	// A missing parent folder fails before any request to YouTube.
	if _, err := checkDir(sub.ParentDir); err != nil {
		return CheckResult{}, err
	}
	listing, err := r.FlatPlaylist(ctx, sub.URL, sub.ParentDir)
	if err != nil {
		return CheckResult{}, err
	}
	var pl flatPlaylist
	if err := json.Unmarshal(listing.JSON, &pl); err != nil {
		return CheckResult{}, fmt.Errorf("parse yt-dlp output: %w", err)
	}
	if pl.Type != "playlist" {
		return CheckResult{}, fmt.Errorf("yt-dlp returned %q instead of a playlist", pl.Type)
	}
	archive, err := ReadArchive(filepath.Join(sub.ParentDir, ArchiveFileName))
	if err != nil {
		return CheckResult{}, err
	}
	res := CheckResult{PlaylistID: sub.PlaylistID, Title: pl.Title}
	// Without a playlist title the flat file names use "NA" for it (measured
	// on Rutube), while a real download fills it in: the target folder is
	// unknown then, and nothing may be renamed after it.
	if pl.Title != "" {
		res.TargetDir = targetDir(sub.ParentDir, listing.Filenames)
	}
	available := make(map[string]bool, len(pl.Entries))
	for i, e := range pl.Entries {
		if e == nil || e.ID == "" {
			continue
		}
		res.Total++
		entry := Entry{ID: e.ID, Title: e.Title, Index: i + 1}
		if e.unavailable() {
			res.Unavailable = append(res.Unavailable, entry)
			if !archive.Has(e.IEKey, e.ID) {
				res.skip = append(res.skip, e.ID)
			}
			continue
		}
		available[e.ID] = true
		if archive.Has(e.IEKey, e.ID) {
			continue
		}
		if e.LiveStatus == "is_upcoming" {
			res.Upcoming = append(res.Upcoming, entry)
		} else {
			res.Missing = append(res.Missing, entry)
		}
	}
	existing, ok, err := FindPlaylistDir(sub.ParentDir, sub.PlaylistID)
	if err != nil {
		return CheckResult{}, err
	}
	if ok {
		res.ExistingDir, res.ExistingTitle = existing.Dir, existing.Title
		res.TitleChanged = existing.Title != "" && pl.Title != "" && existing.Title != pl.Title
		res.FolderMismatch = res.TargetDir != "" && !samePath(res.TargetDir, existing.Dir)
		videos, err := LocalVideos(existing.Dir)
		if err != nil {
			return CheckResult{}, err
		}
		res.Local = len(videos)
		res.onDisk = downloadedIDs(videos)
		for _, v := range videos {
			if v.ID != "" && !available[v.ID] {
				res.LocalOnly++
			}
		}
	}
	return res, nil
}

// LocalVideo is a video file of a playlist folder.
type LocalVideo struct {
	Name string
	ID   string // from the last [id] in the name; "" when there is none
}

var (
	videoExts = []string{".mp4", ".mkv", ".webm"} // as in internal/library
	idInName  = regexp.MustCompile(`\[([A-Za-z0-9_-]+)\]`)
)

// LocalVideos lists the video files directly in a playlist folder. The video
// ID is the last [id] of the name: yt-dlp's template ends with " [%(id)s]",
// and a title may contain brackets of its own.
func LocalVideos(dir string) ([]LocalVideo, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read playlist folder: %w", err)
	}
	var out []LocalVideo
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !slices.Contains(videoExts, strings.ToLower(filepath.Ext(name))) {
			continue
		}
		out = append(out, LocalVideo{Name: name, ID: idOfName(name)})
	}
	return out, nil
}

// idOfName is the last [id] in a video's file name, "" when there is none.
func idOfName(name string) string {
	m := idInName.FindAllStringSubmatch(strings.TrimSuffix(name, filepath.Ext(name)), -1)
	if len(m) == 0 {
		return ""
	}
	return m[len(m)-1][1]
}

// IsPlaylistInaccessible reports a check error saying the playlist does not
// exist. YouTube answers so for a deleted playlist and for a private one when
// the cookies belong to another account; the two cannot be told apart.
func IsPlaylistInaccessible(err error) bool {
	return err != nil && strings.Contains(err.Error(), "The playlist does not exist")
}

func intPtr(n int) *int { return &n }

// targetDir is the folder of the first file name yt-dlp reported. All entries
// of a playlist share it (the output template starts with the playlist title).
func targetDir(parent string, filenames []string) string {
	if len(filenames) == 0 {
		return ""
	}
	name := filepath.FromSlash(strings.TrimSpace(filenames[0]))
	if !filepath.IsAbs(name) {
		name = filepath.Join(parent, name)
	}
	if dir := filepath.Dir(name); !samePath(dir, parent) {
		return dir
	}
	return "" // the template puts files straight into the parent folder
}

// Archive is the set of videos recorded in a yt-dlp download archive.
type Archive map[string]struct{}

// Has reports whether the video is in the archive. ieKey is the extractor key
// from the flat playlist entry ("Youtube"); yt-dlp records it lower-cased.
func (a Archive) Has(ieKey, id string) bool {
	if ieKey == "" {
		ieKey = "youtube"
	}
	_, ok := a[archiveKey(ieKey, id)]
	return ok
}

func archiveKey(extractor, id string) string { return strings.ToLower(extractor) + " " + id }

// ReadArchive reads a yt-dlp download archive: one "<extractor> <id>" per
// line. A missing file is an empty archive.
func ReadArchive(path string) (Archive, error) {
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Archive{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read download archive: %w", err)
	}
	defer f.Close()
	a := Archive{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) == 2 {
			a[archiveKey(fields[0], fields[1])] = struct{}{}
		}
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("read download archive %s: %w", path, err)
	}
	return a, nil
}
