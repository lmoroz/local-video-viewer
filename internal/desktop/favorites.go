package desktop

import (
	"context"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/lmoroz/local-video-viewer/internal/favorites"
)

// FavoritesChangedEvent carries the whole favorites list after every change,
// so every window stays in sync without calling List (300 entries measured
// 150 KB; Wails delivers events over 8 KB by reference, one fetch per window).
const FavoritesChangedEvent = "favorites:changed"

func init() {
	application.RegisterEvent[[]favorites.Entry](FavoritesChangedEvent)
}

// FavoritesService is bound to the frontend. Every exported method becomes a
// frontend binding, so it has no others.
type FavoritesService struct {
	s *favorites.Store
}

// NewFavoritesService binds the favorites store.
func NewFavoritesService(s *favorites.Store) *FavoritesService {
	return &FavoritesService{s: s}
}

// List returns every favorite, newest first. Later changes arrive as
// FavoritesChangedEvent.
func (f *FavoritesService) List() []favorites.Entry { return f.s.List() }

// SetStarred stars or unstars a video and refreshes its snapshot; it returns
// the entry, or null when the video has none left.
func (f *FavoritesService) SetStarred(video favorites.Video, starred bool) (*favorites.Entry, error) {
	return f.s.SetStarred(video, starred)
}

// AddBookmark adds a timecode bookmark (seconds, optional note) to a video.
func (f *FavoritesService) AddBookmark(video favorites.Video, seconds float64, note string) (favorites.Bookmark, error) {
	return f.s.AddBookmark(video, seconds, note)
}

// UpdateBookmark replaces the note of a bookmark.
func (f *FavoritesService) UpdateBookmark(key, bookmarkID, note string) error {
	return f.s.UpdateBookmark(key, bookmarkID, note)
}

// RemoveBookmark deletes a bookmark (and the entry, when it is not starred
// and has no bookmarks left).
func (f *FavoritesService) RemoveBookmark(key, bookmarkID string) error {
	return f.s.RemoveBookmark(key, bookmarkID)
}

// Missing returns the keys of the favorites whose video file is gone.
func (f *FavoritesService) Missing(ctx context.Context) ([]string, error) {
	return favorites.Missing(ctx, f.s.List())
}

// EmitFavorites sends the favorites list to every window of the running app.
func EmitFavorites(entries []favorites.Entry) {
	if app := application.Get(); app != nil {
		app.Event.Emit(FavoritesChangedEvent, entries)
	}
}
