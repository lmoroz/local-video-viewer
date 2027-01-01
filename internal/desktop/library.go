package desktop

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/lmoroz/local-video-viewer/internal/downloads"
	"github.com/lmoroz/local-video-viewer/internal/library"
	"github.com/lmoroz/local-video-viewer/internal/trash"
)

// VideoDeletedEvent tells every window that a video file is gone, so each
// drops it from its lists.
const VideoDeletedEvent = "library:video-deleted"

func init() {
	application.RegisterEvent[VideoDeleted](VideoDeletedEvent)
}

// VideoDeleted is the payload of VideoDeletedEvent.
type VideoDeleted struct {
	Path   string `json:"path"`   // the video file
	Folder string `json:"folder"` // its playlist folder
}

// DeletionPreview is what deleting a video will do, for the confirmation.
type DeletionPreview struct {
	// Sidecars counts the metadata files that go with the video; Size is the
	// size of all of them and the video, in bytes.
	Sidecars int   `json:"sidecars"`
	Size     int64 `json:"size"`
	// Archive is the archive.txt the video is recorded in, so that yt-dlp
	// skips it; "" for a video yt-dlp does not know.
	Archive string `json:"archive"`
}

// DeletionResult is the outcome of DeleteVideo.
type DeletionResult struct {
	// NotRecyclable is set when Windows cannot move the video to the Recycle
	// Bin. Nothing is deleted then: ask, and call again with permanent.
	NotRecyclable bool `json:"notRecyclable"`
}

// LibraryService is bound to the frontend. Every exported method becomes a
// frontend binding, so it has no others.
type LibraryService struct {
	ix      *library.Indexer
	allowed func(path string) bool
	m       *downloads.Manager
	log     *slog.Logger

	// Replaceable in tests.
	recycle func(path string) error
	remove  func(path string) error
	emit    func(VideoDeleted)

	mu sync.Mutex // one deletion at a time
}

// NewLibraryService binds the deletion of library videos. allowed limits it to
// the library folders scanned in this session.
func NewLibraryService(ix *library.Indexer, allowed func(path string) bool, m *downloads.Manager, log *slog.Logger) *LibraryService {
	return &LibraryService{
		ix: ix, allowed: allowed, m: m, log: log,
		recycle: trash.Recycle, remove: trash.Remove, emit: emitVideoDeleted,
	}
}

// PreviewDeletion tells what DeleteVideo will do with the video file at path.
func (s *LibraryService) PreviewDeletion(ctx context.Context, path string) (DeletionPreview, error) {
	files, err := s.files(ctx, path)
	if err != nil {
		return DeletionPreview{}, err
	}
	p := DeletionPreview{Sidecars: len(files.Sidecars)}
	for _, f := range append([]string{files.Video}, files.Sidecars...) {
		if info, err := os.Lstat(f); err == nil {
			p.Size += info.Size()
		}
	}
	if v, ok := downloads.IdentifyVideo(files.Video); ok {
		p.Archive = filepath.Join(v.ParentDir, downloads.ArchiveFileName)
	}
	return p, nil
}

// DeleteVideo excludes the video file at path from downloads and deletes it
// with its metadata: to the Recycle Bin, or permanently when asked to.
func (s *LibraryService) DeleteVideo(ctx context.Context, path string, permanent bool) (DeletionResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	files, err := s.files(ctx, path)
	if err != nil {
		return DeletionResult{}, err
	}
	v, known := downloads.IdentifyVideo(files.Video)
	if known {
		if err := s.m.ExcludeVideo(v); err != nil {
			return DeletionResult{}, fmt.Errorf("exclude the video from downloads: %w", err)
		}
	}

	// The video goes first and alone: when it cannot be deleted (in use), its
	// metadata stays with it.
	del := s.recycle
	if permanent {
		del = s.remove
	}
	if err := del(files.Video); errors.Is(err, trash.ErrNotRecyclable) {
		return DeletionResult{NotRecyclable: true}, nil
	} else if err != nil {
		return DeletionResult{}, fmt.Errorf("delete the video: %w", err)
	}
	for _, f := range files.Sidecars {
		err := del(f)
		if errors.Is(err, trash.ErrNotRecyclable) {
			// Its path is longer than the video's (".info.json"), too long for
			// the Recycle Bin: a metadata file is not worth another question.
			s.log.Warn("library: metadata file deleted permanently", "file", f)
			err = s.remove(f)
		}
		if err != nil {
			s.log.Error("library: cannot delete a metadata file", "file", f, "err", err)
		}
	}
	s.log.Info("library: video deleted", "file", files.Video, "sidecars", len(files.Sidecars), "permanent", permanent)

	folder := filepath.Dir(files.Video)
	if known {
		v.PlaylistID, v.Title = files.PlaylistID, files.Title
		if err := s.m.VideoDeleted(v, folder); err != nil {
			// The exclusion itself is in archive.txt.
			s.log.Error("library: cannot mark the deleted video", "file", files.Video, "err", err)
		}
	}
	s.emit(VideoDeleted{Path: files.Video, Folder: folder})
	return DeletionResult{}, nil
}

// DeletedVideos returns the videos deleted in the app from a playlist, newest
// first. dir is the library folder the playlist folder is in.
func (s *LibraryService) DeletedVideos(dir, playlistID string) []downloads.DeletedVideo {
	return s.m.DeletedVideos(dir, playlistID)
}

// AllowDownload lets yt-dlp download a deleted video again.
func (s *LibraryService) AllowDownload(video downloads.DeletedVideo) error {
	return s.m.AllowDownload(video)
}

func (s *LibraryService) files(ctx context.Context, path string) (library.VideoFiles, error) {
	if !s.allowed(path) {
		return library.VideoFiles{}, fmt.Errorf("%s is outside the opened libraries", path)
	}
	return s.ix.VideoFiles(ctx, path)
}

func emitVideoDeleted(v VideoDeleted) {
	if app := application.Get(); app != nil {
		app.Event.Emit(VideoDeletedEvent, v)
	}
}
