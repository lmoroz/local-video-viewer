package desktop

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/lmoroz/local-video-viewer/internal/downloads"
)

// DownloadsStateEvent carries downloads.State to the frontend after changes.
const DownloadsStateEvent = "downloads:state"

func init() {
	application.RegisterEvent[downloads.State](DownloadsStateEvent)
}

// DownloadService is bound to the frontend. Every exported method becomes a
// frontend binding, so it has no others.
type DownloadService struct {
	m           *downloads.Manager
	checkingAll atomic.Bool
}

// NewDownloadService binds the download manager.
func NewDownloadService(m *downloads.Manager) *DownloadService {
	return &DownloadService{m: m}
}

// State returns the queue and the running checks. Later changes arrive as
// DownloadsStateEvent.
func (s *DownloadService) State() downloads.State { return s.m.State() }

// Subscriptions returns the subscriptions with their last check; reload
// them when State.SubscriptionsRev changes.
func (s *DownloadService) Subscriptions() []downloads.Subscription { return s.m.Subscriptions() }

// AddSubscription subscribes to a YouTube playlist; yt-dlp will run in
// parentDir, which must exist.
func (s *DownloadService) AddSubscription(url, parentDir string) (downloads.Subscription, error) {
	return s.m.Add(url, parentDir)
}

// RemoveSubscription unsubscribes (stopping its download); files stay.
func (s *DownloadService) RemoveSubscription(playlistID string) error { return s.m.Remove(playlistID) }

// SetAuto turns automatic downloading of a playlist on or off (off by default).
func (s *DownloadService) SetAuto(playlistID string, auto bool) error {
	return s.m.SetAuto(playlistID, auto)
}

// ImportLibrary subscribes to every YouTube playlist folder under root.
func (s *DownloadService) ImportLibrary(ctx context.Context, root string) (downloads.ImportResult, error) {
	return s.m.Import(ctx, root)
}

// SetSettings validates and stores the download settings.
func (s *DownloadService) SetSettings(settings downloads.Settings) error {
	return s.m.SetSettings(settings)
}

// CheckPlaylist checks one subscription on YouTube and queues it when videos
// are missing, if automatic download is on for it.
func (s *DownloadService) CheckPlaylist(ctx context.Context, playlistID string) (downloads.CheckResult, error) {
	return s.m.CheckPlaylist(ctx, playlistID)
}

// Download checks one subscription and queues it, automatic download or not.
func (s *DownloadService) Download(ctx context.Context, playlistID string) (downloads.CheckResult, error) {
	return s.m.Download(ctx, playlistID)
}

// CheckAll checks every subscription in the background, one at a time, and
// returns at once; it reports false when a full check is already running.
func (s *DownloadService) CheckAll() bool {
	if !s.checkingAll.CompareAndSwap(false, true) {
		return false
	}
	go func() {
		defer s.checkingAll.Store(false)
		_, _ = s.m.CheckAll(context.Background(), 0) // outcomes are recorded per playlist
	}()
	return true
}

// Cancel removes a playlist from the queue or stops its download.
func (s *DownloadService) Cancel(playlistID string) bool { return s.m.Cancel(playlistID) }

// StateEmitter sends the download state to the frontend at most once per
// interval: progress changes many times a second.
type StateEmitter struct {
	interval time.Duration
	emit     func(downloads.State)

	mu      sync.Mutex
	state   func() downloads.State
	timer   *time.Timer
	stopped bool
}

// NewStateEmitter returns an emitter calling emit with the latest state;
// AppEmit sends it as DownloadsStateEvent.
func NewStateEmitter(interval time.Duration, emit func(downloads.State)) *StateEmitter {
	return &StateEmitter{interval: interval, emit: emit}
}

// AppEmit emits the state to every window of the running app.
func AppEmit(s downloads.State) {
	if app := application.Get(); app != nil {
		app.Event.Emit(DownloadsStateEvent, s)
	}
}

// Attach sets where the state comes from; changes before it are ignored.
func (e *StateEmitter) Attach(state func() downloads.State) {
	e.mu.Lock()
	e.state = state
	e.mu.Unlock()
}

// Changed schedules an emit, unless one is already scheduled.
func (e *StateEmitter) Changed() {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.stopped || e.state == nil || e.timer != nil {
		return
	}
	e.timer = time.AfterFunc(e.interval, e.fire)
}

func (e *StateEmitter) fire() {
	e.mu.Lock()
	e.timer = nil
	state, stopped := e.state, e.stopped
	e.mu.Unlock()
	if !stopped {
		e.emit(state())
	}
}

// Stop drops a scheduled emit and ignores later changes (app shutdown).
func (e *StateEmitter) Stop() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.stopped = true
	if e.timer != nil {
		e.timer.Stop()
		e.timer = nil
	}
}
