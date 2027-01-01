package downloads

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"time"
)

// State is what the UI shows about downloads.
type State struct {
	Queue QueueState `json:"queue"`
	// Checking lists the playlists being checked right now.
	Checking []string `json:"checking"`
	Settings Settings `json:"settings"`
	// SubscriptionsRev changes whenever the subscriptions change: the UI
	// reloads them then instead of receiving them with every progress update.
	SubscriptionsRev int `json:"subscriptionsRev"`
	// CheckingAll is set while a full check runs (on start or "Check all");
	// CheckAllDone of CheckAllTotal playlists are done.
	CheckingAll   bool `json:"checkingAll"`
	CheckAllDone  int  `json:"checkAllDone"`
	CheckAllTotal int  `json:"checkAllTotal"`
	// YtDlpError says why yt-dlp cannot run (not found); empty when it can.
	YtDlpError string `json:"ytDlpError"`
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

	checkingAll atomic.Bool

	mu            sync.Mutex
	checking      map[string]int // playlist ID -> number of checks running
	checkAllDone  int
	checkAllTotal int
	ytDlpErr      string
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
	_, _ = m.resolveExe()
	return m
}

// State returns a snapshot for the UI.
func (m *Manager) State() State {
	m.mu.Lock()
	checking := make([]string, 0, len(m.checking))
	for id := range m.checking {
		checking = append(checking, id)
	}
	done, total, ytDlpErr := m.checkAllDone, m.checkAllTotal, m.ytDlpErr
	m.mu.Unlock()
	slices.Sort(checking)
	return State{
		Queue:            m.queue.State(),
		Checking:         checking,
		Settings:         m.store.Settings(),
		SubscriptionsRev: m.store.Revision(),
		CheckingAll:      m.checkingAll.Load(),
		CheckAllDone:     done,
		CheckAllTotal:    total,
		YtDlpError:       ytDlpErr,
	}
}

// Subscriptions returns the subscriptions in the order they were added.
func (m *Manager) Subscriptions() []Subscription { return m.store.Subscriptions() }

// Add subscribes to a playlist; yt-dlp will run in parentDir.
func (m *Manager) Add(rawURL, parentDir string) (Subscription, error) {
	defer m.onChange()
	return m.store.Add(rawURL, parentDir)
}

// Remove unsubscribes from a playlist and drops it from the queue (a running
// download is stopped). Downloaded files are not touched.
func (m *Manager) Remove(id string) error {
	defer m.onChange()
	m.queue.Cancel(id)
	return m.store.Remove(id)
}

// SetAuto switches automatic downloading of a playlist on or off. Switching
// it off leaves a queued or running download alone.
func (m *Manager) SetAuto(id string, auto bool) error {
	defer m.onChange()
	return m.store.SetAuto(id, auto)
}

// Import subscribes to every YouTube playlist folder under root.
func (m *Manager) Import(ctx context.Context, root string) (ImportResult, error) {
	defer m.onChange()
	return m.store.ImportLibrary(ctx, root)
}

// SetSettings stores the settings and applies the concurrency at once.
func (m *Manager) SetSettings(s Settings) error {
	defer m.onChange()
	if err := m.store.SetSettings(s); err != nil {
		return err
	}
	m.queue.SetLimit(s.Concurrency)
	_, _ = m.resolveExe()
	return nil
}

// CheckPlaylist checks one subscription, records the outcome and queues the
// playlist when videos are missing, if automatic download is on for it.
//
// When the download would start a second folder (FolderMismatch: the title
// changed on YouTube or yt-dlp sanitizes it differently now), the existing
// playlist folder is renamed to the one yt-dlp will use. When that is not
// possible (the target exists, a file is in use), the playlist is not queued.
func (m *Manager) CheckPlaylist(ctx context.Context, id string) (CheckResult, error) {
	return m.checkAndQueue(ctx, id, false)
}

// Download checks one subscription and queues it, automatic download or not.
func (m *Manager) Download(ctx context.Context, id string) (CheckResult, error) {
	return m.checkAndQueue(ctx, id, true)
}

func (m *Manager) checkAndQueue(ctx context.Context, id string, force bool) (CheckResult, error) {
	sub, ok := m.store.Subscription(id)
	if !ok {
		return CheckResult{}, fmt.Errorf("%w: %s", ErrNotFound, id)
	}
	ctx, stop := m.join(ctx)
	defer stop()
	m.setChecking(id, 1)
	defer m.setChecking(id, -1)

	exe, err := m.resolveExe()
	if err != nil {
		return CheckResult{}, err // a setup problem, not the playlist's: keep its previous outcome
	}
	res, err := Check(ctx, m.runner(exe), sub)
	if errors.Is(err, context.Canceled) {
		return CheckResult{}, err // nothing learned; keep the previous outcome
	}
	var renamedFrom, renameErr string
	if err == nil && res.FolderMismatch {
		if from, rerr := renameToTarget(&res); rerr != nil {
			renameErr = rerr.Error()
			m.log.Warn("downloads: cannot rename the playlist folder", "playlist", id, "err", rerr)
		} else {
			renamedFrom = from
			m.log.Info("downloads: renamed the playlist folder", "playlist", id, "from", from, "to", res.ExistingDir)
		}
	}
	now := time.Now()
	sum := CheckSummary{At: now, Error: errString(err)}
	if err == nil {
		sum = res.Summary(now)
		sum.RenamedFrom, sum.RenameError = renamedFrom, renameErr
	} else {
		sum.Inaccessible = IsPlaylistInaccessible(err)
		sum.Local, sum.LocalOnly = localCounts(sub, sum.Inaccessible)
	}
	if recErr := m.store.RecordCheck(id, sum); recErr != nil {
		m.log.Error("downloads: cannot record check", "playlist", id, "err", recErr)
	}
	if err != nil {
		m.log.Warn("downloads: check failed", "playlist", id, "err", err)
		return CheckResult{}, err
	}
	// A deleted video that is back in the folder (restored from the Recycle
	// Bin) is a downloaded one again.
	if err := m.store.RemoveDeleted(func(v DeletedVideo) bool {
		return v.SubscriptionID == id && samePath(v.ParentDir, sub.ParentDir) && slices.Contains(res.onDisk, v.VideoID)
	}); err != nil {
		m.log.Error("downloads: cannot drop the marks of restored videos", "playlist", id, "err", err)
	}
	if !res.FolderMismatch && (force || sub.Auto) {
		m.queue.Enqueue(sub, res)
	}
	m.onChange()
	return res, nil
}

// localCounts counts the videos of a playlist whose check failed. For a
// playlist that is not accessible every local video is local-only; otherwise that
// is unknown. Both are nil when no playlist folder is found.
func localCounts(sub Subscription, inaccessible bool) (local, localOnly *int) {
	p, ok, err := FindPlaylistDir(sub.ParentDir, sub.PlaylistID)
	if err != nil || !ok {
		return nil, nil
	}
	videos, err := LocalVideos(p.Dir)
	if err != nil {
		return nil, nil
	}
	local = intPtr(len(videos))
	if inaccessible {
		localOnly = intPtr(len(videos))
	}
	return local, localOnly
}

// renameToTarget renames the existing playlist folder to the folder yt-dlp
// will download into and updates res. It never merges folders.
func renameToTarget(res *CheckResult) (from string, err error) {
	if _, err := os.Lstat(res.TargetDir); err == nil {
		return "", fmt.Errorf("%s already exists next to %s", filepath.Base(res.TargetDir), filepath.Base(res.ExistingDir))
	} else if !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	if err := os.Rename(res.ExistingDir, res.TargetDir); err != nil {
		return "", err
	}
	from = res.ExistingDir
	res.ExistingDir, res.FolderMismatch = res.TargetDir, false
	return from, nil
}

// CheckAll checks the subscriptions one after another (yt-dlp requests from
// one account stay sequential). skipNewerThan > 0 skips playlists checked
// more recently than that (see recentlyChecked). Failed checks are recorded
// and do not stop the others; a missing yt-dlp stops it before any check. It
// returns how many playlists were checked.
func (m *Manager) CheckAll(ctx context.Context, skipNewerThan time.Duration) (int, error) {
	if _, err := m.resolveExe(); err != nil {
		return 0, err
	}
	var todo []Subscription
	for _, sub := range m.store.Subscriptions() {
		if skipNewerThan <= 0 || !recentlyChecked(sub, skipNewerThan) {
			todo = append(todo, sub)
		}
	}
	m.setCheckAllProgress(0, len(todo))
	n := 0
	for _, sub := range todo {
		if err := ctx.Err(); err != nil {
			return n, err
		}
		if _, err := m.CheckPlaylist(ctx, sub.PlaylistID); errors.Is(err, context.Canceled) || errors.Is(err, ErrYtDlpNotFound) {
			return n, err
		}
		n++
		m.setCheckAllProgress(n, len(todo))
	}
	return n, nil
}

// StartCheckAll runs CheckAll in the background, unless a full check is
// already running (it reports false then). Close stops it.
func (m *Manager) StartCheckAll(skipNewerThan time.Duration) bool {
	if !m.checkingAll.CompareAndSwap(false, true) {
		return false
	}
	m.onChange()
	go func() {
		defer func() {
			m.checkingAll.Store(false)
			m.setCheckAllProgress(0, 0)
		}()
		n, err := m.CheckAll(context.Background(), skipNewerThan)
		if err != nil && !errors.Is(err, context.Canceled) {
			m.log.Warn("downloads: full check stopped", "checked", n, "err", err)
			return
		}
		m.log.Info("downloads: full check done", "checked", n)
	}()
	return true
}

// StartupCheck starts the check on start when the settings ask for it:
// playlists checked less than CheckIntervalHours ago are skipped (0: none).
func (m *Manager) StartupCheck() bool {
	s := m.store.Settings()
	if !s.CheckOnStart {
		return false
	}
	return m.StartCheckAll(time.Duration(s.CheckIntervalHours) * time.Hour)
}

// recentlyChecked reports a check newer than d that leaves nothing to do on
// this start. A playlist with automatic download whose check found missing
// videos is never skipped: they would drop out of the queue after a restart.
// A failed check is skipped like a clean one: of 80 real playlists 37 failed
// with "The playlist does not exist", and retrying them on every start only
// costs requests. A folder mismatch is always checked again.
func recentlyChecked(sub Subscription, d time.Duration) bool {
	c := sub.LastCheck
	if c == nil || c.FolderMismatch || time.Since(c.At) >= d {
		return false
	}
	return c.Missing == 0 || !sub.Auto
}

// Cancel removes a playlist from the queue or stops its download.
func (m *Manager) Cancel(id string) bool { return m.queue.Cancel(id) }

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
	if sum.Local != nil && sum.ExistingDir == "" && sum.TargetDir != "" {
		sum.ExistingDir = sum.TargetDir // the first download created the folder
	}
	if sum.ExistingDir != "" {
		if videos, err := LocalVideos(sum.ExistingDir); err == nil {
			sum.Local = intPtr(len(videos))
		}
	}
	if err := m.store.RecordCheck(sub.PlaylistID, sum); err != nil {
		m.log.Error("downloads: cannot record check", "playlist", sub.PlaylistID, "err", err)
	}
}

// resolveExe finds yt-dlp and records the outcome for the UI.
func (m *Manager) resolveExe() (string, error) {
	exe, err := ResolveExe(m.store.Settings().YtDlpPath)
	m.mu.Lock()
	changed := m.ytDlpErr != errString(err)
	m.ytDlpErr = errString(err)
	m.mu.Unlock()
	if changed {
		m.onChange()
	}
	return exe, err
}

func (m *Manager) setCheckAllProgress(done, total int) {
	m.mu.Lock()
	m.checkAllDone, m.checkAllTotal = done, total
	m.mu.Unlock()
	m.onChange()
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

func (d settingsDownloader) Download(ctx context.Context, url, dir string, skip []string, on func(DownloadEvent)) error {
	exe, err := ResolveExe(d.store.Settings().YtDlpPath)
	if err != nil {
		return err
	}
	return YtDlp{Exe: exe}.Download(ctx, url, dir, skip, on)
}
