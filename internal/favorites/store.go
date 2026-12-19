// Package favorites keeps favorite videos and timecode bookmarks in the app
// data folder, so they survive a reinstall (localStorage lives in the WebView2
// profile, which the uninstaller removes) and follow portable mode.
package favorites

import (
	"cmp"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"
)

const (
	// StoreFileName is the favorites file in the app data folder
	// (appdata.Paths.DataDir). It is user data, not a cache.
	StoreFileName = "favorites.v1.json"

	storeFormatVersion = 1
)

var (
	// ErrNotFound is returned for an unknown favorite key.
	ErrNotFound = errors.New("favorite not found")
	// ErrBookmarkNotFound is returned for an unknown bookmark ID.
	ErrBookmarkNotFound = errors.New("bookmark not found")
)

// Bookmark is a timecode inside a video.
type Bookmark struct {
	ID      string    `json:"id"`
	Seconds float64   `json:"seconds"`
	Note    string    `json:"note"`
	AddedAt time.Time `json:"addedAt"`
}

// Entry is a favorite video: starred, or holding bookmarks, or both. An entry
// with neither is removed.
type Entry struct {
	// Key is Key(Video.Dir, Video.PlaylistID, Video.VideoID).
	Key   string `json:"key"`
	Video Video  `json:"video"`
	// Starred marks a favorite video; StarredAt is when it was last starred.
	Starred   bool      `json:"starred"`
	StarredAt time.Time `json:"starredAt,omitzero"`
	// AddedAt is when the entry was created (first star or bookmark).
	AddedAt time.Time `json:"addedAt"`
	// Bookmarks are sorted by position.
	Bookmarks []Bookmark `json:"bookmarks"`
}

type storeFile struct {
	Version int     `json:"version"`
	Entries []Entry `json:"entries"`
}

// Option configures a Store.
type Option func(*Store)

// WithOnChange calls fn with the whole list after every committed change, in
// commit order. fn runs with the store locked: it must not call the store.
func WithOnChange(fn func([]Entry)) Option {
	return func(s *Store) { s.onChange = fn }
}

// Store holds the favorites and writes every change to disk at once
// (atomically). It is safe for concurrent use.
type Store struct {
	file     string
	log      *slog.Logger
	onChange func([]Entry)
	now      func() time.Time // replaceable in tests

	mu      sync.Mutex
	entries []Entry // newest first
}

// OpenStore loads the store from file. A missing file starts empty. An
// unreadable file is kept aside as <file>.corrupt-<unix time> (favorites are
// user data, never dropped silently) and the store starts empty.
func OpenStore(file string, log *slog.Logger, opts ...Option) (*Store, error) {
	if log == nil {
		log = slog.Default()
	}
	s := &Store{file: file, log: log, now: time.Now}
	for _, opt := range opts {
		opt(s)
	}
	raw, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, fmt.Errorf("favorites: %w", err)
	}
	var f storeFile
	err = json.Unmarshal(raw, &f)
	if err == nil && f.Version != storeFormatVersion {
		err = fmt.Errorf("unsupported format version %d", f.Version)
	}
	if err != nil {
		aside := fmt.Sprintf("%s.corrupt-%d", file, s.now().Unix())
		if rnErr := os.Rename(file, aside); rnErr != nil {
			return nil, fmt.Errorf("favorites: unreadable %s (%v) and cannot move it aside: %w", file, err, rnErr)
		}
		log.Warn("favorites: unreadable file moved aside, starting empty", "file", file, "aside", aside, "err", err)
		return s, nil
	}
	s.entries = sanitize(f.Entries, log)
	return s, nil
}

// sanitize keeps the valid entries of a loaded file, so a hand-edited file
// cannot break the app: keys are recomputed, duplicates and invalid entries
// dropped, bookmarks checked, sorted and given unique IDs.
func sanitize(in []Entry, log *slog.Logger) []Entry {
	out := make([]Entry, 0, len(in))
	seen := make(map[string]bool, len(in))
	for _, e := range in {
		v, err := e.Video.normalize()
		if err != nil {
			log.Warn("favorites: invalid entry dropped", "key", e.Key, "err", err)
			continue
		}
		e.Video, e.Key = v, Key(v.Dir, v.PlaylistID, v.VideoID)
		if seen[e.Key] {
			log.Warn("favorites: duplicate entry dropped", "key", e.Key)
			continue
		}
		bookmarks := make([]Bookmark, 0, len(e.Bookmarks))
		ids := make(map[string]bool, len(e.Bookmarks))
		for _, b := range e.Bookmarks {
			var errS, errN error
			b.Seconds, errS = normalizeSeconds(b.Seconds)
			b.Note, errN = normalizeNote(b.Note)
			if err := cmp.Or(errS, errN); err != nil {
				log.Warn("favorites: invalid bookmark dropped", "key", e.Key, "err", err)
				continue
			}
			if b.ID == "" || ids[b.ID] {
				b.ID = newBookmarkID(ids)
			}
			ids[b.ID] = true
			bookmarks = append(bookmarks, b)
		}
		e.Bookmarks = sortBookmarks(bookmarks)
		if !e.Starred {
			e.StarredAt = time.Time{}
		}
		if !e.Starred && len(e.Bookmarks) == 0 {
			continue
		}
		seen[e.Key] = true
		out = append(out, e)
	}
	return out
}

// List returns a copy of every entry, newest first.
func (s *Store) List() []Entry {
	s.mu.Lock()
	defer s.mu.Unlock()
	return cloneEntries(s.entries)
}

// SetStarred stars or unstars a video and refreshes its snapshot. It returns
// the entry after the change, or nil when the video has no entry left (or
// never had one). Calling it with the current state only refreshes the
// snapshot, and writes nothing when that did not change either.
func (s *Store) SetStarred(v Video, starred bool) (*Entry, error) {
	v, err := v.normalize()
	if err != nil {
		return nil, err
	}
	key := Key(v.Dir, v.PlaylistID, v.VideoID)
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now().UTC()
	i := s.index(key)
	if i < 0 {
		if !starred {
			return nil, nil
		}
		e := Entry{Key: key, Video: v, Starred: true, StarredAt: now, AddedAt: now, Bookmarks: []Bookmark{}}
		if err := s.commit(append([]Entry{e}, s.entries...)); err != nil {
			return nil, err
		}
		return new(e.clone()), nil
	}
	old := s.entries[i]
	e := old.clone()
	e.Video = old.Video.merge(v)
	if starred != old.Starred {
		e.Starred, e.StarredAt = starred, time.Time{}
		if starred {
			e.StarredAt = now
		}
	}
	entries := slices.Clone(s.entries)
	switch {
	case !e.Starred && len(e.Bookmarks) == 0:
		if err := s.commit(slices.Delete(entries, i, i+1)); err != nil {
			return nil, err
		}
		return nil, nil
	case e.Video == old.Video && e.Starred == old.Starred:
		return new(e), nil // nothing changed: no write, no event
	}
	entries[i] = e
	if err := s.commit(entries); err != nil {
		return nil, err
	}
	return new(e.clone()), nil
}

// AddBookmark adds a bookmark at seconds with an optional note, creating an
// unstarred entry for the video when it has none, and refreshes the snapshot.
func (s *Store) AddBookmark(v Video, seconds float64, note string) (Bookmark, error) {
	v, err := v.normalize()
	if err != nil {
		return Bookmark{}, err
	}
	if seconds, err = normalizeSeconds(seconds); err != nil {
		return Bookmark{}, err
	}
	if note, err = normalizeNote(note); err != nil {
		return Bookmark{}, err
	}
	key := Key(v.Dir, v.PlaylistID, v.VideoID)
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now().UTC()
	entries := slices.Clone(s.entries)
	var e Entry
	i := s.index(key)
	if i < 0 {
		e = Entry{Key: key, Video: v, AddedAt: now}
		entries = append([]Entry{e}, entries...)
		i = 0
	} else {
		e = entries[i].clone()
		e.Video = e.Video.merge(v)
	}
	ids := make(map[string]bool, len(e.Bookmarks))
	for _, b := range e.Bookmarks {
		ids[b.ID] = true
	}
	b := Bookmark{ID: newBookmarkID(ids), Seconds: seconds, Note: note, AddedAt: now}
	e.Bookmarks = sortBookmarks(append(e.Bookmarks, b))
	entries[i] = e
	if err := s.commit(entries); err != nil {
		return Bookmark{}, err
	}
	return b, nil
}

// UpdateBookmark replaces the note of a bookmark.
func (s *Store) UpdateBookmark(key, bookmarkID, note string) error {
	note, err := normalizeNote(note)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	i, j, err := s.bookmark(key, bookmarkID)
	if err != nil {
		return err
	}
	if s.entries[i].Bookmarks[j].Note == note {
		return nil
	}
	entries := slices.Clone(s.entries)
	e := entries[i].clone()
	e.Bookmarks[j].Note = note
	entries[i] = e
	return s.commit(entries)
}

// RemoveBookmark deletes a bookmark; an unstarred entry without bookmarks
// left is removed too.
func (s *Store) RemoveBookmark(key, bookmarkID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	i, j, err := s.bookmark(key, bookmarkID)
	if err != nil {
		return err
	}
	entries := slices.Clone(s.entries)
	e := entries[i].clone()
	e.Bookmarks = slices.Delete(e.Bookmarks, j, j+1)
	if !e.Starred && len(e.Bookmarks) == 0 {
		return s.commit(slices.Delete(entries, i, i+1))
	}
	entries[i] = e
	return s.commit(entries)
}

func (s *Store) index(key string) int {
	return slices.IndexFunc(s.entries, func(e Entry) bool { return e.Key == key })
}

// bookmark finds an entry and its bookmark. Callers hold s.mu.
func (s *Store) bookmark(key, id string) (entry, bookmark int, err error) {
	i := s.index(key)
	if i < 0 {
		return 0, 0, fmt.Errorf("%w: %s", ErrNotFound, key)
	}
	j := slices.IndexFunc(s.entries[i].Bookmarks, func(b Bookmark) bool { return b.ID == id })
	if j < 0 {
		return 0, 0, fmt.Errorf("%w: %s in %s", ErrBookmarkNotFound, id, key)
	}
	return i, j, nil
}

// commit writes the new state and adopts it only when the write succeeded,
// so memory and disk never disagree; then it reports the change. Callers
// hold s.mu.
func (s *Store) commit(entries []Entry) error {
	if entries == nil {
		entries = []Entry{}
	}
	raw, err := json.MarshalIndent(storeFile{Version: storeFormatVersion, Entries: entries}, "", "  ")
	if err != nil {
		return fmt.Errorf("favorites: encode: %w", err)
	}
	if err := writeAtomic(s.file, raw); err != nil {
		return fmt.Errorf("favorites: %w", err)
	}
	s.entries = entries
	if s.onChange != nil {
		s.onChange(cloneEntries(entries))
	}
	return nil
}

func (e Entry) clone() Entry {
	e.Bookmarks = slices.Clone(e.Bookmarks)
	if e.Bookmarks == nil {
		e.Bookmarks = []Bookmark{}
	}
	return e
}

func cloneEntries(in []Entry) []Entry {
	out := make([]Entry, len(in))
	for i, e := range in {
		out[i] = e.clone()
	}
	return out
}

func sortBookmarks(b []Bookmark) []Bookmark {
	if b == nil {
		return []Bookmark{}
	}
	slices.SortStableFunc(b, func(x, y Bookmark) int {
		return cmp.Or(cmp.Compare(x.Seconds, y.Seconds), x.AddedAt.Compare(y.AddedAt))
	})
	return b
}

// newBookmarkID returns a random ID that is not in taken.
func newBookmarkID(taken map[string]bool) string {
	buf := make([]byte, 6)
	for {
		_, _ = rand.Read(buf) // never fails (crypto/rand, Go 1.24+)
		if id := hex.EncodeToString(buf); !taken[id] {
			return id
		}
	}
}

func writeAtomic(file string, raw []byte) error {
	dir := filepath.Dir(file)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(file)+"-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // no-op after a successful rename
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return fmt.Errorf("write: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("write: %w", err)
	}
	if err := os.Rename(tmp.Name(), file); err != nil {
		return fmt.Errorf("replace: %w", err)
	}
	return nil
}
