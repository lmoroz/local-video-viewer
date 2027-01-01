package downloads

import (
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

	"github.com/lmoroz/local-video-viewer/internal/atomicfile"
)

const (
	// StoreFileName is the subscriptions and settings file in the app data
	// folder (appdata.Paths.DataDir). It is user data, not a cache.
	StoreFileName = "downloads.v1.json"

	storeFormatVersion = 1
)

// Limits and defaults of Settings.
const (
	MinConcurrency            = 1
	MaxConcurrency            = 5
	DefaultConcurrency        = 1 // the user's yt-dlp config sleeps 20–120 s between downloads to avoid throttling
	MinCheckIntervalHours     = 0 // 0: check every playlist on every start
	MaxCheckIntervalHours     = 24 * 30
	DefaultCheckIntervalHours = 6
)

var (
	// ErrExists is returned when adding a playlist that is already subscribed.
	ErrExists = errors.New("playlist is already subscribed")
	// ErrNotFound is returned for an unknown playlist ID.
	ErrNotFound = errors.New("subscription not found")
	// ErrInvalidSettings is returned by SetSettings for out-of-range values.
	ErrInvalidSettings = errors.New("invalid download settings")
)

// Settings configure downloads.
type Settings struct {
	// YtDlpPath is the yt-dlp executable; empty means yt-dlp from PATH.
	YtDlpPath string `json:"ytDlpPath"`
	// Concurrency is how many playlists download at once.
	Concurrency int `json:"concurrency"`
	// CheckOnStart checks the subscriptions when the app starts.
	CheckOnStart bool `json:"checkOnStart"`
	// CheckIntervalHours skips, on start, playlists checked less than this many
	// hours ago.
	CheckIntervalHours int `json:"checkIntervalHours"`
}

// DefaultSettings are the settings of a fresh install.
func DefaultSettings() Settings {
	return Settings{
		Concurrency:        DefaultConcurrency,
		CheckOnStart:       true,
		CheckIntervalHours: DefaultCheckIntervalHours,
	}
}

// Validate reports out-of-range values.
func (s Settings) Validate() error {
	if s.Concurrency < MinConcurrency || s.Concurrency > MaxConcurrency {
		return fmt.Errorf("%w: concurrency %d is outside %d–%d", ErrInvalidSettings, s.Concurrency, MinConcurrency, MaxConcurrency)
	}
	if s.CheckIntervalHours < MinCheckIntervalHours || s.CheckIntervalHours > MaxCheckIntervalHours {
		return fmt.Errorf("%w: check interval %d h is outside %d–%d", ErrInvalidSettings, s.CheckIntervalHours, MinCheckIntervalHours, MaxCheckIntervalHours)
	}
	if s.YtDlpPath != "" && !filepath.IsAbs(s.YtDlpPath) {
		return fmt.Errorf("%w: yt-dlp path %q is not absolute", ErrInvalidSettings, s.YtDlpPath)
	}
	return nil
}

// CheckSummary is the persisted outcome of the last check of a playlist.
type CheckSummary struct {
	At          time.Time `json:"at"`
	Title       string    `json:"title,omitempty"`
	Total       int       `json:"total"`
	Missing     int       `json:"missing"`
	Unavailable int       `json:"unavailable"`
	Upcoming    int       `json:"upcoming"`
	// TitleChanged and FolderMismatch copy the CheckResult flags; a playlist
	// with FolderMismatch is not downloaded (it would get a second folder).
	TitleChanged   bool   `json:"titleChanged,omitempty"`
	FolderMismatch bool   `json:"folderMismatch,omitempty"`
	ExistingDir    string `json:"existingDir,omitempty"`
	TargetDir      string `json:"targetDir,omitempty"`
	// RenamedFrom is the old playlist folder the check renamed to TargetDir
	// to avoid a second folder; RenameError says why it could not.
	RenamedFrom string `json:"renamedFrom,omitempty"`
	RenameError string `json:"renameError,omitempty"`
	// Local counts the video files in the playlist folder, LocalOnly those
	// whose video is unavailable on YouTube or no longer in the playlist (all
	// of them when the playlist is Inaccessible). nil: not known (checks made before
	// 2.4.0, or no playlist folder found for a failed check).
	Local     *int `json:"local,omitempty"`
	LocalOnly *int `json:"localOnly,omitempty"`
	// Inaccessible is set when the check failed because YouTube says the
	// playlist does not exist: deleted, or private to another account than the
	// one in the cookies. The JSON name predates that finding.
	Inaccessible bool `json:"gone,omitempty"`
	// Error is set when the check failed; the counts are zero then.
	Error string `json:"error,omitempty"`
}

// Subscription is a playlist kept up to date: yt-dlp runs on URL with
// ParentDir as the working directory, so the playlist folder, the file names
// and archive.txt come from the user's yt-dlp config exactly as in a manual run.
type Subscription struct {
	// PlaylistID identifies the subscription: the playlist ID for a YouTube
	// playlist, the normalized URL for a channel tab or another site (see
	// ParseSubscriptionURL). The JSON name predates channel tabs.
	PlaylistID string `json:"playlistId"`
	URL        string `json:"url"`
	ParentDir  string `json:"parentDir"`
	// Title is the playlist title from the library (on import) or from the
	// last successful check.
	Title string `json:"title,omitempty"`
	// Auto: a check queues the playlist when videos are missing. Off by
	// default: a check only reports, and the playlist downloads on request
	// (an imported library holds large backlogs kept partial on purpose).
	Auto      bool          `json:"auto,omitempty"`
	AddedAt   time.Time     `json:"addedAt"`
	LastCheck *CheckSummary `json:"lastCheck,omitempty"`
	// Deleted counts the videos the user deleted in the app. It is not stored:
	// Store.Subscriptions counts the marks (DeletedVideo).
	Deleted int `json:"deleted,omitempty"`
}

type storeFile struct {
	Version       int            `json:"version"`
	Settings      Settings       `json:"settings"`
	Subscriptions []Subscription `json:"subscriptions"`
	Deleted       []DeletedVideo `json:"deleted,omitempty"`
}

// Store holds the subscriptions and settings and writes every change to disk
// at once (atomically). It is safe for concurrent use.
type Store struct {
	file string
	log  *slog.Logger
	now  func() time.Time // replaceable in tests

	mu       sync.Mutex
	settings Settings
	subs     []Subscription // in the order they were added
	deleted  []DeletedVideo // videos deleted in the app, in that order
	rev      int            // bumped on every committed change
}

// OpenStore loads the store from file. A missing file starts with the default
// settings and no subscriptions. An unreadable file is kept aside as
// <file>.corrupt-<unix time> (subscriptions are user data, never dropped
// silently) and the store starts empty.
func OpenStore(file string, log *slog.Logger) (*Store, error) {
	if log == nil {
		log = slog.Default()
	}
	s := &Store{file: file, log: log, now: time.Now, settings: DefaultSettings()}
	raw, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, fmt.Errorf("download store: %w", err)
	}
	var f storeFile
	err = json.Unmarshal(raw, &f)
	if err == nil && f.Version != storeFormatVersion {
		err = fmt.Errorf("unsupported format version %d", f.Version)
	}
	if err != nil {
		aside := fmt.Sprintf("%s.corrupt-%d", file, s.now().Unix())
		if rnErr := os.Rename(file, aside); rnErr != nil {
			return nil, fmt.Errorf("download store: unreadable %s (%v) and cannot move it aside: %w", file, err, rnErr)
		}
		log.Warn("download store: unreadable file moved aside, starting empty", "file", file, "aside", aside, "err", err)
		return s, nil
	}
	s.settings = sanitize(f.Settings)
	for _, sub := range f.Subscriptions {
		if sub.PlaylistID == "" || slices.ContainsFunc(s.subs, func(x Subscription) bool { return x.PlaylistID == sub.PlaylistID }) {
			continue
		}
		sub.Deleted = 0
		s.subs = append(s.subs, sub)
	}
	s.deleted = f.Deleted
	return s, nil
}

// sanitize replaces out-of-range values loaded from disk with defaults, so a
// hand-edited file cannot break the app.
func sanitize(in Settings) Settings {
	def := DefaultSettings()
	out := in
	if out.Concurrency < MinConcurrency || out.Concurrency > MaxConcurrency {
		out.Concurrency = def.Concurrency
	}
	if out.CheckIntervalHours < MinCheckIntervalHours || out.CheckIntervalHours > MaxCheckIntervalHours {
		out.CheckIntervalHours = def.CheckIntervalHours
	}
	if out.YtDlpPath != "" && !filepath.IsAbs(out.YtDlpPath) {
		out.YtDlpPath = ""
	}
	return out
}

// Settings returns the current settings.
func (s *Store) Settings() Settings {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.settings
}

// SetSettings validates and stores new settings.
func (s *Store) SetSettings(v Settings) error {
	if v.YtDlpPath != "" {
		v.YtDlpPath = filepath.Clean(v.YtDlpPath)
	}
	if err := v.Validate(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.commit(v, s.subs)
}

// Subscriptions returns a copy of the subscriptions in the order they were added.
func (s *Store) Subscriptions() []Subscription {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Subscription, len(s.subs))
	for i, sub := range s.subs {
		out[i] = sub.clone()
		out[i].Deleted = s.countDeleted(sub)
	}
	return out
}

// Revision changes whenever the stored state changes, so a client can tell
// when to reload the subscriptions.
func (s *Store) Revision() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.rev
}

// SetAuto switches automatic downloading of a playlist on or off.
func (s *Store) SetAuto(id string, auto bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.index(id)
	if i < 0 {
		return fmt.Errorf("%w: %s", ErrNotFound, id)
	}
	subs := slices.Clone(s.subs)
	subs[i].Auto = auto
	return s.commit(s.settings, subs)
}

// Subscription returns the subscription for a playlist ID.
func (s *Store) Subscription(id string) (Subscription, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if i := s.index(id); i >= 0 {
		return s.subs[i].clone(), true
	}
	return Subscription{}, false
}

// Add subscribes to the playlist at rawURL; yt-dlp will run in parentDir,
// which must be an existing folder.
func (s *Store) Add(rawURL, parentDir string) (Subscription, error) {
	id, canonical, err := ParseSubscriptionURL(rawURL)
	if err != nil {
		return Subscription{}, err
	}
	dir, err := checkDir(parentDir)
	if err != nil {
		return Subscription{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.index(id) >= 0 {
		return Subscription{}, fmt.Errorf("%w: %s", ErrExists, id)
	}
	sub := Subscription{PlaylistID: id, URL: canonical, ParentDir: dir, AddedAt: s.now().UTC()}
	if err := s.commit(s.settings, append(slices.Clip(s.subs), sub)); err != nil {
		return Subscription{}, err
	}
	return sub.clone(), nil
}

// Remove unsubscribes from a playlist. Downloaded files are not touched.
func (s *Store) Remove(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.index(id)
	if i < 0 {
		return fmt.Errorf("%w: %s", ErrNotFound, id)
	}
	return s.commit(s.settings, slices.Delete(slices.Clone(s.subs), i, i+1))
}

// RecordCheck stores the outcome of the last check of a playlist.
func (s *Store) RecordCheck(id string, sum CheckSummary) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.index(id)
	if i < 0 {
		return fmt.Errorf("%w: %s", ErrNotFound, id)
	}
	subs := slices.Clone(s.subs)
	sum.At = sum.At.UTC()
	subs[i].LastCheck = &sum
	if sum.Title != "" {
		subs[i].Title = sum.Title
	}
	return s.commit(s.settings, subs)
}

// addFound subscribes to playlists found in the library, skipping known IDs.
// It returns the new subscriptions and the existing ones that were skipped.
func (s *Store) addFound(found []FoundPlaylist) (added []Subscription, known []Subscription, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	subs := slices.Clone(s.subs)
	now := s.now().UTC()
	for _, p := range found {
		if i := slices.IndexFunc(subs, func(x Subscription) bool { return x.PlaylistID == p.ID }); i >= 0 {
			known = append(known, subs[i].clone())
			continue
		}
		sub := Subscription{PlaylistID: p.ID, URL: p.URL, ParentDir: filepath.Dir(p.Dir), Title: p.Title, AddedAt: now}
		subs = append(subs, sub)
		added = append(added, sub)
	}
	if len(added) == 0 {
		return nil, known, nil
	}
	if err := s.commit(s.settings, subs); err != nil {
		return nil, nil, err
	}
	return added, known, nil
}

func (s *Store) index(id string) int {
	return slices.IndexFunc(s.subs, func(x Subscription) bool { return x.PlaylistID == id })
}

// commit writes new settings and subscriptions. Callers hold s.mu.
func (s *Store) commit(settings Settings, subs []Subscription) error {
	return s.write(settings, subs, s.deleted)
}

// write writes the new state and adopts it only when the write succeeded,
// so memory and disk never disagree. Callers hold s.mu.
func (s *Store) write(settings Settings, subs []Subscription, deleted []DeletedVideo) error {
	if subs == nil {
		subs = []Subscription{}
	}
	raw, err := json.MarshalIndent(storeFile{Version: storeFormatVersion, Settings: settings, Subscriptions: subs, Deleted: deleted}, "", "  ")
	if err != nil {
		return fmt.Errorf("download store: encode: %w", err)
	}
	if err := atomicfile.Write(s.file, raw); err != nil {
		return fmt.Errorf("download store: %w", err)
	}
	s.settings, s.subs, s.deleted = settings, subs, deleted
	s.rev++
	return nil
}

func (sub Subscription) clone() Subscription {
	if sub.LastCheck != nil {
		c := *sub.LastCheck
		c.Local, c.LocalOnly = clonePtr(c.Local), clonePtr(c.LocalOnly)
		sub.LastCheck = &c
	}
	return sub
}

func clonePtr(p *int) *int {
	if p == nil {
		return nil
	}
	n := *p
	return &n
}

func checkDir(dir string) (string, error) {
	if !filepath.IsAbs(dir) {
		return "", fmt.Errorf("folder %q is not an absolute path", dir)
	}
	dir = filepath.Clean(dir)
	info, err := os.Stat(dir)
	if err != nil {
		return "", fmt.Errorf("folder %s: %w", dir, err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("%s is not a folder", dir)
	}
	return dir, nil
}
