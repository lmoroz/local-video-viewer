package downloads

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// ErrDownloading is returned for a video a running yt-dlp is still going to
// download: it has read archive.txt already, so it would bring the video back.
var ErrDownloading = errors.New("yt-dlp is downloading this video or is about to: wait for its playlist to finish, or cancel it")

// DeletedVideo marks a video the user deleted in the app. What keeps yt-dlp
// from downloading it again is its line in archive.txt; the mark tells it from
// a downloaded video there, so the app can list it and take the line back.
type DeletedVideo struct {
	// Extractor and VideoID are the line in archive.txt ("youtube", the ID).
	Extractor string `json:"extractor"`
	VideoID   string `json:"videoId"`
	Title     string `json:"title"`
	// ParentDir is the folder yt-dlp runs in, with archive.txt.
	ParentDir string `json:"parentDir"`
	// PlaylistID is the playlist the video was deleted from, as the library
	// knows it (library.Playlist.ID); SubscriptionID as Subscription.PlaylistID
	// (they differ for channel tabs and other sites), "" without a URL.
	PlaylistID     string    `json:"playlistId"`
	SubscriptionID string    `json:"subscriptionId,omitempty"`
	DeletedAt      time.Time `json:"deletedAt"`
}

func (v DeletedVideo) archiveFile() string { return filepath.Join(v.ParentDir, ArchiveFileName) }

// sameVideo reports the same line of the same archive.txt.
func (v DeletedVideo) sameVideo(o DeletedVideo) bool {
	return samePath(v.ParentDir, o.ParentDir) && archiveKey(v.Extractor, v.VideoID) == archiveKey(o.Extractor, o.VideoID)
}

var youtubeID = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)

// IdentifyVideo tells which line of archive.txt stands for the video file at
// path, in a playlist folder. The extractor and the ID come from its
// *.info.json; without one, a video of a YouTube playlist has them in the
// file name. ok is false for a video yt-dlp does not know (a converted
// course): there is nothing to exclude. PlaylistID, Title and DeletedAt are
// left to the caller.
func IdentifyVideo(path string) (v DeletedVideo, ok bool) {
	dir := filepath.Dir(path)
	parent := filepath.Dir(dir)
	entries, err := os.ReadDir(dir)
	if err != nil || parent == dir {
		return DeletedVideo{}, false
	}
	playlist, isPlaylist := playlistInEntries(dir, entries)
	if !isPlaylist {
		return DeletedVideo{}, false // yt-dlp's working folder is not known
	}
	v = DeletedVideo{ParentDir: parent, SubscriptionID: playlist.ID}
	var info struct {
		ID           string `json:"id"`
		ExtractorKey string `json:"extractor_key"`
	}
	base := strings.TrimSuffix(path, filepath.Ext(path))
	if raw, err := os.ReadFile(base + infoSuffix); err == nil && json.Unmarshal(raw, &info) == nil &&
		info.ID != "" && info.ExtractorKey != "" && !strings.ContainsAny(info.ID+info.ExtractorKey, " \t\r\n") {
		v.Extractor, v.VideoID = strings.ToLower(info.ExtractorKey), info.ID
		return v, true
	}
	id := idOfName(filepath.Base(path))
	if !youtubeID.MatchString(id) || !strings.Contains(playlist.URL, "youtube.com/") {
		return DeletedVideo{}, false
	}
	v.Extractor, v.VideoID = "youtube", id
	return v, true
}

// ExcludeVideo records the video in archive.txt, before its file is deleted:
// if the deletion then fails, the file is on disk and in the archive, like any
// downloaded video.
func (m *Manager) ExcludeVideo(v DeletedVideo) error {
	if m.queue.willDownload(v.ParentDir, v.VideoID) {
		return ErrDownloading
	}
	return AppendArchive(v.archiveFile(), v.Extractor, v.VideoID)
}

// VideoDeleted marks the excluded video as deleted once its file in the
// playlist folder dir is gone, and recounts the local videos of the playlist.
// A playlist can hold the video twice: the mark comes with the last copy.
func (m *Manager) VideoDeleted(v DeletedVideo, dir string) error {
	defer m.onChange()
	videos, err := LocalVideos(dir)
	if err != nil {
		return err
	}
	if !slices.Contains(downloadedIDs(videos), v.VideoID) {
		v.DeletedAt = time.Now()
		if err := m.store.AddDeleted(v); err != nil {
			return err
		}
	}
	sub, ok := m.store.Subscription(v.SubscriptionID)
	if !ok || !samePath(sub.ParentDir, v.ParentDir) || sub.LastCheck == nil || sub.LastCheck.Local == nil {
		return nil
	}
	sum := *sub.LastCheck
	sum.Local = intPtr(len(videos))
	if sum.LocalOnly != nil {
		// Whether the deleted one was among them is not known until the next check.
		sum.LocalOnly = intPtr(min(*sum.LocalOnly, len(videos)))
	}
	return m.store.RecordCheck(sub.PlaylistID, sum)
}

// DeletedVideos returns the videos deleted from a playlist, newest first.
// playlistID is the library's (library.Playlist.ID), parentDir the folder the
// playlist folder is in.
func (m *Manager) DeletedVideos(parentDir, playlistID string) []DeletedVideo {
	out := []DeletedVideo{}
	for _, v := range m.store.Deleted() {
		if v.PlaylistID == playlistID && samePath(v.ParentDir, parentDir) {
			out = append(out, v)
		}
	}
	slices.SortStableFunc(out, func(a, b DeletedVideo) int { return b.DeletedAt.Compare(a.DeletedAt) })
	return out
}

// AllowDownload takes a deleted video off archive.txt and drops its marks: the
// next check finds it missing.
func (m *Manager) AllowDownload(v DeletedVideo) error {
	defer m.onChange()
	if !slices.ContainsFunc(m.store.Deleted(), v.sameVideo) {
		return fmt.Errorf("%w: no deleted video %s", ErrNotFound, v.VideoID)
	}
	if err := RemoveFromArchive(v.archiveFile(), v.Extractor, v.VideoID); err != nil {
		return err
	}
	return m.store.RemoveDeleted(v.sameVideo)
}

// AddDeleted marks a deleted video; a mark of the same video in the same
// playlist is replaced.
func (s *Store) AddDeleted(v DeletedVideo) error {
	v.DeletedAt = v.DeletedAt.UTC()
	s.mu.Lock()
	defer s.mu.Unlock()
	kept := slices.DeleteFunc(slices.Clone(s.deleted), func(x DeletedVideo) bool {
		return x.PlaylistID == v.PlaylistID && x.sameVideo(v)
	})
	return s.write(s.settings, s.subs, append(kept, v))
}

// RemoveDeleted drops the marks match reports; without any it writes nothing.
func (s *Store) RemoveDeleted(match func(DeletedVideo) bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	kept := slices.DeleteFunc(slices.Clone(s.deleted), match)
	if len(kept) == len(s.deleted) {
		return nil
	}
	return s.write(s.settings, s.subs, kept)
}

// Deleted returns a copy of the marks, in the order they were added.
func (s *Store) Deleted() []DeletedVideo {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.deleted)
}

// countDeleted counts the marks of a subscription. Callers hold s.mu.
func (s *Store) countDeleted(sub Subscription) int {
	n := 0
	for _, v := range s.deleted {
		if v.SubscriptionID == sub.PlaylistID && samePath(v.ParentDir, sub.ParentDir) {
			n++
		}
	}
	return n
}

// downloadedIDs are the IDs of the videos named as yt-dlp names them, with the
// [id] at the end: a LosslessCut export ("… [id]-cut.mkv") is not the video.
func downloadedIDs(videos []LocalVideo) []string {
	var ids []string
	for _, v := range videos {
		if v.ID != "" && strings.HasSuffix(strings.TrimSuffix(v.Name, filepath.Ext(v.Name)), "["+v.ID+"]") {
			ids = append(ids, v.ID)
		}
	}
	return ids
}

// willDownload reports a video the running yt-dlp of a playlist in parentDir
// is downloading or has not reached yet.
func (q *Queue) willDownload(parentDir, id string) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	return slices.ContainsFunc(q.running, func(j *job) bool {
		return samePath(j.sub.ParentDir, parentDir) && (j.pending[id] || (j.current != nil && j.current.ID == id))
	})
}
