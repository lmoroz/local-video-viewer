package downloads

import (
	"context"
	"errors"
	"slices"
	"sync"
	"time"
)

// EventKind is the kind of a DownloadEvent.
type EventKind string

// Kinds of DownloadEvent.
const (
	EventStart    EventKind = "start"    // a video starts downloading
	EventProgress EventKind = "progress" // bytes of the current file
	EventDone     EventKind = "done"     // a video is downloaded and moved into place
	EventError    EventKind = "error"    // yt-dlp reported an error (it goes on with the next video)
)

// DownloadEvent is a progress report of a running download.
type DownloadEvent struct {
	Kind       EventKind
	VideoID    string
	Title      string
	Downloaded int64
	Total      int64 // 0 when unknown
	Message    string
}

// Downloader downloads a playlist.
type Downloader interface {
	// Download runs yt-dlp on url in dir and reports progress to on until
	// it exits, never calling on concurrently. It returns ctx.Err() when cancelled.
	Download(ctx context.Context, url, dir string, on func(DownloadEvent)) error
}

const (
	maxJobErrors    = 10
	maxFinishedJobs = 20
	closeTimeout    = 10 * time.Second
)

// CurrentVideo is the video a running playlist is downloading.
type CurrentVideo struct {
	ID         string `json:"id"`
	Title      string `json:"title"`
	Downloaded int64  `json:"downloaded"`
	Total      int64  `json:"total"`
}

// JobState is a playlist waiting in or running in the queue.
type JobState struct {
	PlaylistID string `json:"playlistId"`
	Title      string `json:"title"`
	ParentDir  string `json:"parentDir"`
	// Total is the number of videos the check found missing; Done how many of
	// them are downloaded; Remaining = Total - Done.
	Total     int           `json:"total"`
	Done      int           `json:"done"`
	Remaining int           `json:"remaining"`
	Current   *CurrentVideo `json:"current"`
	Errors    []string      `json:"errors"`
	StartedAt *time.Time    `json:"startedAt"`
}

// FinishedJob is a playlist download that ended.
type FinishedJob struct {
	PlaylistID string    `json:"playlistId"`
	Title      string    `json:"title"`
	Downloaded int       `json:"downloaded"`
	Remaining  int       `json:"remaining"`
	Errors     []string  `json:"errors"`
	Error      string    `json:"error"` // why yt-dlp failed; empty on success or cancel
	Cancelled  bool      `json:"cancelled"`
	FinishedAt time.Time `json:"finishedAt"`
}

// QueueState is a snapshot of the queue.
type QueueState struct {
	Concurrency int `json:"concurrency"`
	// QueuedVideos counts the videos still to download in running and queued playlists.
	QueuedVideos int           `json:"queuedVideos"`
	Running      []JobState    `json:"running"`
	Queued       []JobState    `json:"queued"`
	Finished     []FinishedJob `json:"finished"` // newest first
}

type job struct {
	sub       Subscription
	title     string
	missing   []Entry
	pending   map[string]bool // IDs of missing videos not downloaded yet
	errors    []string
	current   *CurrentVideo
	startedAt time.Time
	cancel    context.CancelFunc
}

func newJob(sub Subscription, res CheckResult) *job {
	j := &job{sub: sub, title: res.Title}
	j.setMissing(res.Missing)
	return j
}

func (j *job) setMissing(missing []Entry) {
	j.missing = slices.Clone(missing)
	j.pending = make(map[string]bool, len(missing))
	for _, e := range missing {
		j.pending[e.ID] = true
	}
}

func (j *job) state() JobState {
	s := JobState{
		PlaylistID: j.sub.PlaylistID,
		Title:      j.title,
		ParentDir:  j.sub.ParentDir,
		Total:      len(j.missing),
		Remaining:  len(j.pending),
		Errors:     append([]string{}, j.errors...), // [] rather than null in JSON
	}
	s.Done = s.Total - s.Remaining
	if j.current != nil {
		c := *j.current
		s.Current = &c
	}
	if !j.startedAt.IsZero() {
		t := j.startedAt
		s.StartedAt = &t
	}
	return s
}

// Queue downloads playlists, up to a limit at once, in the order they were
// queued. When a playlist finishes, the next queued one starts.
type Queue struct {
	dl         Downloader
	onChange   func()
	onFinished func(sub Subscription, missing []Entry, fin FinishedJob)
	now        func() time.Time

	ctx       context.Context
	cancelAll context.CancelFunc
	wg        sync.WaitGroup

	mu       sync.Mutex
	limit    int
	queued   []*job
	running  []*job
	finished []FinishedJob
	closed   bool
}

// NewQueue returns a queue running up to limit downloads at once. onChange
// (may be nil) is called after every change of the state, outside the lock;
// onFinished (may be nil) after a playlist download ends, with the videos
// that were missing when it was queued.
func NewQueue(dl Downloader, limit int, onChange func(), onFinished func(sub Subscription, missing []Entry, fin FinishedJob)) *Queue {
	ctx, cancel := context.WithCancel(context.Background())
	if onChange == nil {
		onChange = func() {}
	}
	return &Queue{
		dl: dl, onChange: onChange, onFinished: onFinished, now: time.Now,
		ctx: ctx, cancelAll: cancel, limit: clampLimit(limit),
	}
}

func clampLimit(n int) int { return min(max(n, MinConcurrency), MaxConcurrency) }

// Enqueue queues the playlist when the check found missing videos. A queued
// playlist gets the new list of missing videos; a running one is left alone
// (it downloads everything missing anyway). It reports whether the playlist
// is queued or running afterwards.
func (q *Queue) Enqueue(sub Subscription, res CheckResult) bool {
	q.mu.Lock()
	if q.closed {
		q.mu.Unlock()
		return false
	}
	if q.findRunning(sub.PlaylistID) >= 0 {
		q.mu.Unlock()
		return true
	}
	i := slices.IndexFunc(q.queued, func(j *job) bool { return j.sub.PlaylistID == sub.PlaylistID })
	switch {
	case len(res.Missing) == 0 && i >= 0:
		q.queued = slices.Delete(q.queued, i, i+1)
	case len(res.Missing) == 0:
		q.mu.Unlock()
		return false
	case i >= 0:
		q.queued[i].sub, q.queued[i].title = sub, res.Title
		q.queued[i].setMissing(res.Missing)
	default:
		q.queued = append(q.queued, newJob(sub, res))
	}
	q.pump()
	q.mu.Unlock()
	q.onChange()
	return len(res.Missing) > 0
}

// Cancel removes a queued playlist or stops a running one (killing yt-dlp
// with its children). It reports whether the playlist was in the queue.
func (q *Queue) Cancel(id string) bool {
	q.mu.Lock()
	if i := slices.IndexFunc(q.queued, func(j *job) bool { return j.sub.PlaylistID == id }); i >= 0 {
		q.queued = slices.Delete(q.queued, i, i+1)
		q.mu.Unlock()
		q.onChange()
		return true
	}
	i := q.findRunning(id)
	if i >= 0 {
		q.running[i].cancel() // the job's goroutine records the outcome
	}
	q.mu.Unlock()
	return i >= 0
}

// SetLimit changes how many playlists download at once. Raising it starts
// queued playlists at once; lowering it lets running ones finish.
func (q *Queue) SetLimit(n int) {
	q.mu.Lock()
	q.limit = clampLimit(n)
	q.pump()
	q.mu.Unlock()
	q.onChange()
}

// State returns a snapshot of the queue.
func (q *Queue) State() QueueState {
	q.mu.Lock()
	defer q.mu.Unlock()
	s := QueueState{
		Concurrency: q.limit,
		Running:     make([]JobState, 0, len(q.running)),
		Queued:      make([]JobState, 0, len(q.queued)),
		Finished:    make([]FinishedJob, len(q.finished)),
	}
	for _, j := range q.running {
		js := j.state()
		s.Running = append(s.Running, js)
		s.QueuedVideos += js.Remaining
	}
	for _, j := range q.queued {
		js := j.state()
		s.Queued = append(s.Queued, js)
		s.QueuedVideos += js.Remaining
	}
	for i, f := range q.finished {
		f.Errors = append([]string{}, f.Errors...)
		s.Finished[i] = f
	}
	return s
}

// Close drops the queued playlists, kills every running yt-dlp process tree
// and waits (bounded) for them to exit. The queue accepts nothing afterwards.
func (q *Queue) Close() {
	q.mu.Lock()
	q.closed = true
	q.queued = nil
	q.mu.Unlock()
	q.cancelAll()
	done := make(chan struct{})
	go func() { q.wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(closeTimeout):
	}
}

// pump starts queued playlists while there are free slots. Callers hold q.mu.
func (q *Queue) pump() {
	for !q.closed && len(q.running) < q.limit && len(q.queued) > 0 {
		j := q.queued[0]
		q.queued = q.queued[1:]
		ctx, cancel := context.WithCancel(q.ctx)
		j.cancel, j.startedAt = cancel, q.now()
		q.running = append(q.running, j)
		q.wg.Add(1)
		go q.run(ctx, j)
	}
}

func (q *Queue) run(ctx context.Context, j *job) {
	defer q.wg.Done()
	defer j.cancel()
	err := q.dl.Download(ctx, j.sub.URL, j.sub.ParentDir, func(ev DownloadEvent) { q.handle(j, ev) })

	q.mu.Lock()
	if i := slices.Index(q.running, j); i >= 0 {
		q.running = slices.Delete(q.running, i, i+1)
	}
	fin := FinishedJob{
		PlaylistID: j.sub.PlaylistID,
		Title:      j.title,
		Downloaded: len(j.missing) - len(j.pending),
		Remaining:  len(j.pending),
		Errors:     append([]string{}, j.errors...),
		Cancelled:  errors.Is(err, context.Canceled),
		FinishedAt: q.now(),
	}
	if err != nil && !fin.Cancelled {
		fin.Error = err.Error()
	}
	q.finished = slices.Insert(q.finished, 0, fin)
	if len(q.finished) > maxFinishedJobs {
		q.finished = q.finished[:maxFinishedJobs]
	}
	q.pump()
	q.mu.Unlock()

	if q.onFinished != nil {
		q.onFinished(j.sub, slices.Clone(j.missing), fin)
	}
	q.onChange()
}

func (q *Queue) handle(j *job, ev DownloadEvent) {
	q.mu.Lock()
	switch ev.Kind {
	case EventStart:
		j.current = &CurrentVideo{ID: ev.VideoID, Title: ev.Title}
	case EventProgress:
		if j.current == nil || j.current.ID != ev.VideoID {
			j.current = &CurrentVideo{ID: ev.VideoID}
		}
		j.current.Downloaded, j.current.Total = ev.Downloaded, ev.Total
	case EventDone:
		delete(j.pending, ev.VideoID)
		j.current = nil
	case EventError:
		j.errors = append(j.errors, ev.Message)
		if len(j.errors) > maxJobErrors {
			j.errors = j.errors[len(j.errors)-maxJobErrors:]
		}
	}
	q.mu.Unlock()
	q.onChange()
}

func (q *Queue) findRunning(id string) int {
	return slices.IndexFunc(q.running, func(j *job) bool { return j.sub.PlaylistID == id })
}
