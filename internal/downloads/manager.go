package downloads

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"slices"
	"sync"
	"time"
)

// State is what the UI shows about downloads.
type State struct {
	Queue QueueState `json:"queue"`
	// Checking lists the playlists being checked right now.
	Checking []string `json:"checking"`
}

// Manager ties the store, the check and the queue together: a check records
// its outcome and queues the playlist; a finished download updates the
// recorded missing count from archive.txt.
type Manager struct {
	store    *Store
	queue    *Queue
	log      *slog.Logger
	runner   func(exe string) Runner
	onChange func()

	ctx    context.Context // cancelled by Close: stops running checks
	cancel context.CancelFunc

	mu       sync.Mutex
	checking map[string]int // playlist ID -> number of checks running
}

// ManagerOption configures a Manager.
type ManagerOption func(*managerOptions)

type managerOptions struct {
	runner     func(exe string) Runner
	downloader Downloader
	onChange   func()
}

// WithRunner replaces yt-dlp for the check (tests).
func WithRunner(r Runner) ManagerOption {
	return func(o *managerOptions) { o.runner = func(string) Runner { return r } }
}

// WithDownloader replaces yt-dlp for downloads (tests).
func WithDownloader(d Downloader) ManagerOption {
	return func(o *managerOptions) { o.downloader = d }
}

// WithOnChange sets a callback run after every change of State. It may be
// called often (download progress) and from any goroutine.
func WithOnChange(fn func()) ManagerOption { return func(o *managerOptions) { o.onChange = fn } }

// NewManager returns a manager over store. Without options, checks and
// downloads run the yt-dlp from the settings (or PATH).
func NewManager(store *Store, log *slog.Logger, opts ...ManagerOption) *Manager {
	if log == nil {
		log = slog.Default()
	}
	o := managerOptions{
		runner:     func(exe string) Runner { return YtDlp{Exe: exe} },
		downloader: settingsDownloader{store},
		onChange:   func() {},
	}
	for _, opt := range opts {
		opt(&o)
	}
	ctx, cancel := context.WithCancel(context.Background())
	m := &Manager{
		store: store, log: log, runner: o.runner, onChange: o.onChange,
		ctx: ctx, cancel: cancel, checking: map[string]int{},
	}
	m.queue = NewQueue(o.downloader, store.Settings().Concurrency, o.onChange, m.finished)
	return m
}

// State returns a snapshot for the UI.
func (m *Manager) State() State {
	m.mu.Lock()
	checking := make([]string, 0, len(m.checking))
	for id := range m.checking {
		checking = append(checking, id)
	}
	m.mu.Unlock()
	slices.Sort(checking)
	return State{Queue: m.queue.State(), Checking: checking}
}

// CheckPlaylist checks one subscription, records the outcome and queues the
// playlist when videos are missing. A playlist whose download would start a
// second folder (FolderMismatch) is recorded but not queued.
func (m *Manager) CheckPlaylist(ctx context.Context, id string) (CheckResult, error) {
	sub, ok := m.store.Subscription(id)
	if !ok {
		return CheckResult{}, fmt.Errorf("%w: %s", ErrNotFound, id)
	}
	ctx, stop := m.join(ctx)
	defer stop()
	m.setChecking(id, 1)
	defer m.setChecking(id, -1)

	res, err := m.check(ctx, sub)
	if errors.Is(err, context.Canceled) {
		return CheckResult{}, err // nothing learned; keep the previous outcome
	}
	now := time.Now()
	sum := CheckSummary{At: now, Error: errString(err)}
	if err == nil {
		sum = res.Summary(now)
	}
	if recErr := m.store.RecordCheck(id, sum); recErr != nil {
		m.log.Error("downloads: cannot record check", "playlist", id, "err", recErr)
	}
	if err != nil {
		m.log.Warn("downloads: check failed", "playlist", id, "err", err)
		return CheckResult{}, err
	}
	if res.FolderMismatch {
		m.log.Warn("downloads: not queued, yt-dlp would start a second folder",
			"playlist", id, "existing", res.ExistingDir, "target", res.TargetDir)
		m.onChange()
		return res, nil
	}
	m.queue.Enqueue(sub, res)
	m.onChange()
	return res, nil
}

// CheckAll checks the subscriptions one after another (yt-dlp requests from
// one account stay sequential). skipNewerThan > 0 skips playlists checked
// more recently than that, unless that check found videos to download or a
// folder mismatch. Failed checks are recorded and do not stop the others. It
// returns how many playlists were checked.
func (m *Manager) CheckAll(ctx context.Context, skipNewerThan time.Duration) (int, error) {
	n := 0
	for _, sub := range m.store.Subscriptions() {
		if err := ctx.Err(); err != nil {
			return n, err
		}
		if skipNewerThan > 0 && recentlyComplete(sub.LastCheck, skipNewerThan) {
			continue
		}
		if _, err := m.CheckPlaylist(ctx, sub.PlaylistID); errors.Is(err, context.Canceled) {
			return n, err
		}
		n++
	}
	return n, nil
}

// recentlyComplete reports a check newer than d that left nothing to do. A
// check that found missing videos is never skipped: after a restart they
// would otherwise drop out of the queue until it expires. A failed check is
// skipped like a clean one: of 80 real playlists 37 failed with "The playlist
// does not exist", and retrying them on every start only costs requests.
func recentlyComplete(c *CheckSummary, d time.Duration) bool {
	return c != nil && c.Missing == 0 && !c.FolderMismatch && time.Since(c.At) < d
}

// Cancel removes a playlist from the queue or stops its download.
func (m *Manager) Cancel(id string) bool { return m.queue.Cancel(id) }

// SetConcurrency stores and applies how many playlists download at once.
func (m *Manager) SetConcurrency(n int) error {
	s := m.store.Settings()
	s.Concurrency = n
	if err := m.store.SetSettings(s); err != nil {
		return err
	}
	m.queue.SetLimit(n)
	return nil
}

// Close stops running checks and downloads, killing every yt-dlp process the
// manager started, and waits (bounded) for them to exit.
func (m *Manager) Close() {
	m.cancel()
	m.queue.Close()
}

// finished runs after a playlist download ends: archive.txt is the truth on
// what is still missing (it also covers videos whose "done" line was missed).
func (m *Manager) finished(sub Subscription, missing []Entry, fin FinishedJob) {
	if fin.Error != "" {
		m.log.Warn("downloads: yt-dlp failed", "playlist", sub.PlaylistID, "err", fin.Error)
	}
	cur, ok := m.store.Subscription(sub.PlaylistID)
	if !ok || cur.LastCheck == nil {
		return
	}
	archive, err := ReadArchive(filepath.Join(sub.ParentDir, ArchiveFileName))
	if err != nil {
		m.log.Warn("downloads: cannot recount missing videos", "playlist", sub.PlaylistID, "err", err)
		return
	}
	remaining := 0
	for _, e := range missing {
		if !archive.Has("", e.ID) {
			remaining++
		}
	}
	sum := *cur.LastCheck
	sum.Missing = remaining
	if err := m.store.RecordCheck(sub.PlaylistID, sum); err != nil {
		m.log.Error("downloads: cannot record check", "playlist", sub.PlaylistID, "err", err)
	}
}

func (m *Manager) check(ctx context.Context, sub Subscription) (CheckResult, error) {
	exe, err := ResolveExe(m.store.Settings().YtDlpPath)
	if err != nil {
		return CheckResult{}, err
	}
	return Check(ctx, m.runner(exe), sub)
}

func (m *Manager) setChecking(id string, delta int) {
	m.mu.Lock()
	if m.checking[id] += delta; m.checking[id] <= 0 {
		delete(m.checking, id)
	}
	m.mu.Unlock()
	m.onChange()
}

// join returns a context cancelled with ctx or by Close.
func (m *Manager) join(ctx context.Context) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(m.ctx, cancel)
	return ctx, func() { stop(); cancel() }
}

func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// settingsDownloader runs the yt-dlp from the current settings.
type settingsDownloader struct{ store *Store }

func (d settingsDownloader) Download(ctx context.Context, url, dir string, on func(DownloadEvent)) error {
	exe, err := ResolveExe(d.store.Settings().YtDlpPath)
	if err != nil {
		return err
	}
	return YtDlp{Exe: exe}.Download(ctx, url, dir, on)
}
