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

// Kinds of DownloadEvent, in the order yt-dlp goes through a video.
const (
	EventItem        EventKind = "item"        // the next playlist item is being prepared (Item of Items)
	EventStart       EventKind = "start"       // a video's info is known (VideoID, Title)
	EventFormats     EventKind = "formats"     // the files the video is made of (Formats: video and audio)
	EventSleep       EventKind = "sleep"       // yt-dlp pauses before the next file (Seconds; the user's --sleep-interval)
	EventProgress    EventKind = "progress"    // bytes of the current file (FormatID, VCodec, ACodec)
	EventPostprocess EventKind = "postprocess" // a post-processing step starts or ends (Step, Status)
	EventDone        EventKind = "done"        // a video is downloaded and moved into place
	EventError       EventKind = "error"       // yt-dlp reported an error (it goes on with the next video)
	EventSkip        EventKind = "skip"        // a video nobody can download now was passed over (Reason, Message)
)

// Reasons of an EventSkip.
const (
	SkipUnavailable = "unavailable"  // private or deleted, known from the check (skipped before any request)
	SkipPrivate     = "private"      // yt-dlp: "Private video", "This video is private"
	SkipRemoved     = "removed"      // yt-dlp: "Video unavailable", removed, terminated account
	SkipUpcoming    = "upcoming"     // a premiere or live stream that has not started
	SkipMembersOnly = "members-only" // for the channel's members
)

// DownloadEvent is a progress report of a running download.
type DownloadEvent struct {
	Kind       EventKind
	VideoID    string
	Title      string
	Downloaded int64
	Total      int64 // 0 when unknown
	Message    string

	Item, Items  int      // EventItem
	Formats      []string // EventFormats
	Seconds      float64  // EventSleep
	FormatID     string   // EventProgress
	VCodec       string   // EventProgress: "none" for an audio file
	ACodec       string   // EventProgress: "none" for a video-only file
	Step, Status string   // EventPostprocess: the post-processor name, "started" or "finished"
	Reason       string   // EventSkip: one of the Skip* reasons
}

// Downloader downloads a playlist.
type Downloader interface {
	// Download runs yt-dlp on url in dir and reports progress to on until
	// it exits, never calling on concurrently. skip are IDs of videos known
	// to be unavailable, which yt-dlp should pass over. It returns ctx.Err()
	// when cancelled, and nil when the only failures were skipped videos.
	Download(ctx context.Context, url, dir string, skip []string, on func(DownloadEvent)) error
}

const (
	maxJobErrors     = 10
	maxSkippedVideos = 50 // listed in the state; the count covers all of them
	maxFinishedJobs  = 20
	closeTimeout     = 10 * time.Second
)

// SkippedVideo is a video a download passed over because nobody can download
// it now (private, deleted, not started yet, members-only).
type SkippedVideo struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Reason string `json:"reason"`
	// Message is what yt-dlp said; empty for videos skipped before any request.
	Message string `json:"message"`
}

// Phases of the current video.
const (
	PhasePreparing   = "preparing"   // yt-dlp reads the video page and picks the formats
	PhaseSleeping    = "sleeping"    // the pause before a file (the user's --sleep-interval)
	PhaseDownloading = "downloading" // a file is being transferred
	PhaseProcessing  = "processing"  // merging, metadata, thumbnail, moving into place
)

// CurrentVideo is the video a running playlist is downloading and what yt-dlp
// is doing with it: a video is usually two files (video and audio), each
// preceded by a pause, then merged and tagged.
type CurrentVideo struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Phase string `json:"phase"`
	// Item of Items is the position in the playlist.
	Item  int `json:"item"`
	Items int `json:"items"`
	// File of Files is the file being downloaded; FileKind is "video",
	// "audio" or "" (a single file holding both, or unknown).
	File     int    `json:"file"`
	Files    int    `json:"files"`
	FileKind string `json:"fileKind"`
	// Downloaded and Total are the bytes of the current file.
	Downloaded int64 `json:"downloaded"`
	Total      int64 `json:"total"`
	// SleepUntil is when the current pause ends (PhaseSleeping).
	SleepUntil *time.Time `json:"sleepUntil"`
	// Step is the post-processor at work (PhaseProcessing): Merger, Metadata,
	// EmbedThumbnail, MoveFiles…
	Step string `json:"step"`

	formats []string // format IDs of the files, in download order
}

// JobState is a playlist waiting in or running in the queue.
type JobState struct {
	PlaylistID string `json:"playlistId"`
	Title      string `json:"title"`
	ParentDir  string `json:"parentDir"`
	// Total is the number of videos the check found missing; Done how many of
	// them are downloaded; Remaining how many are still to come (the missing
	// videos that were skipped count in neither).
	Total     int           `json:"total"`
	Done      int           `json:"done"`
	Remaining int           `json:"remaining"`
	Current   *CurrentVideo `json:"current"`
	Errors    []string      `json:"errors"`
	// Skipped counts the videos passed over; SkippedVideos lists the first of them.
	Skipped       int            `json:"skipped"`
	SkippedVideos []SkippedVideo `json:"skippedVideos"`
	StartedAt     *time.Time     `json:"startedAt"`
}

// FinishedJob is a playlist download that ended.
type FinishedJob struct {
	PlaylistID    string         `json:"playlistId"`
	Title         string         `json:"title"`
	Downloaded    int            `json:"downloaded"`
	Remaining     int            `json:"remaining"`
	Errors        []string       `json:"errors"`
	Skipped       int            `json:"skipped"`
	SkippedVideos []SkippedVideo `json:"skippedVideos"`
	Error         string         `json:"error"` // why yt-dlp failed; empty on success or cancel
	Cancelled     bool           `json:"cancelled"`
	FinishedAt    time.Time      `json:"finishedAt"`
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
	pending   map[string]bool // IDs of missing videos not downloaded or skipped yet
	skip      []string        // IDs of unavailable videos for yt-dlp to pass over
	errors    []string
	skipped   skippedVideos
	current   *CurrentVideo
	startedAt time.Time
	cancel    context.CancelFunc
}

// skippedVideos are the videos a download passed over.
type skippedVideos struct {
	count   int
	missing int // how many of them were missing videos
	list    []SkippedVideo
	ids     map[string]bool
}

func newJob(sub Subscription, res CheckResult) *job {
	j := &job{sub: sub}
	j.update(res)
	return j
}

// update takes a new check result for a job that has not started.
func (j *job) update(res CheckResult) {
	j.title = res.Title
	j.skip = slices.Clone(res.skip)
	j.missing = slices.Clone(res.Missing)
	j.pending = make(map[string]bool, len(res.Missing))
	for _, e := range res.Missing {
		j.pending[e.ID] = true
	}
}

// addSkipped records a skipped video once; a missing one is no longer pending.
func (j *job) addSkipped(ev DownloadEvent) {
	s := &j.skipped
	if ev.VideoID != "" {
		if s.ids[ev.VideoID] {
			return
		}
		if s.ids == nil {
			s.ids = map[string]bool{}
		}
		s.ids[ev.VideoID] = true
	}
	s.count++
	if j.pending[ev.VideoID] {
		delete(j.pending, ev.VideoID)
		s.missing++
	}
	if len(s.list) < maxSkippedVideos {
		title := ev.Title
		if title == "" {
			title = j.titleOf(ev.VideoID)
		}
		s.list = append(s.list, SkippedVideo{ID: ev.VideoID, Title: title, Reason: ev.Reason, Message: ev.Message})
	}
	if j.current != nil && ev.VideoID != "" && j.current.ID == ev.VideoID {
		j.current = nil
	}
}

// titleOf is the title the check found for a missing video ("" if unknown).
func (j *job) titleOf(id string) string {
	if id == "" {
		return ""
	}
	if i := slices.IndexFunc(j.missing, func(e Entry) bool { return e.ID == id }); i >= 0 {
		return j.missing[i].Title
	}
	return ""
}

// downloaded counts the missing videos that are neither pending nor skipped.
func (j *job) downloaded() int { return len(j.missing) - len(j.pending) - j.skipped.missing }

func (j *job) state() JobState {
	s := JobState{
		PlaylistID:    j.sub.PlaylistID,
		Title:         j.title,
		ParentDir:     j.sub.ParentDir,
		Total:         len(j.missing),
		Done:          j.downloaded(),
		Remaining:     len(j.pending),
		Errors:        append([]string{}, j.errors...), // [] rather than null in JSON
		Skipped:       j.skipped.count,
		SkippedVideos: append([]SkippedVideo{}, j.skipped.list...),
	}
	if j.current != nil {
		c := *j.current
		c.formats = nil
		if c.SleepUntil != nil {
			t := *c.SleepUntil
			c.SleepUntil = &t
		}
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
		q.queued[i].sub = sub
		q.queued[i].update(res)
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
		f.SkippedVideos = append([]SkippedVideo{}, f.SkippedVideos...)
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
	err := q.dl.Download(ctx, j.sub.URL, j.sub.ParentDir, slices.Clone(j.skip), func(ev DownloadEvent) { q.handle(j, ev) })

	q.mu.Lock()
	if i := slices.Index(q.running, j); i >= 0 {
		q.running = slices.Delete(q.running, i, i+1)
	}
	fin := FinishedJob{
		PlaylistID:    j.sub.PlaylistID,
		Title:         j.title,
		Downloaded:    j.downloaded(),
		Remaining:     len(j.pending),
		Errors:        append([]string{}, j.errors...),
		Skipped:       j.skipped.count,
		SkippedVideos: append([]SkippedVideo{}, j.skipped.list...),
		Cancelled:     errors.Is(err, context.Canceled),
		FinishedAt:    q.now(),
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
	case EventItem:
		j.current = &CurrentVideo{Phase: PhasePreparing, Item: ev.Item, Items: ev.Items}
	case EventStart:
		c := j.video(ev.VideoID)
		c.Title = ev.Title
	case EventFormats:
		c := j.video(ev.VideoID)
		c.formats, c.Files = slices.Clone(ev.Formats), len(ev.Formats)
	case EventSleep:
		c := j.video("")
		until := q.now().Add(time.Duration(ev.Seconds * float64(time.Second)))
		c.Phase, c.SleepUntil, c.Downloaded, c.Total = PhaseSleeping, &until, 0, 0
	case EventProgress:
		c := j.video(ev.VideoID)
		c.Phase, c.SleepUntil, c.Step = PhaseDownloading, nil, ""
		c.Downloaded, c.Total = ev.Downloaded, ev.Total
		if i := slices.Index(c.formats, ev.FormatID); i >= 0 {
			c.File = i + 1
		} else if c.File == 0 {
			c.File = 1
		}
		c.FileKind = fileKind(ev.VCodec, ev.ACodec)
	case EventPostprocess:
		// Steps of another ID belong to the playlist itself (its metafiles).
		if j.current != nil && (j.current.ID == "" || j.current.ID == ev.VideoID) && ev.Status == "started" {
			j.current.ID = ev.VideoID
			j.current.Phase, j.current.SleepUntil, j.current.Step = PhaseProcessing, nil, ev.Step
		}
	case EventDone:
		delete(j.pending, ev.VideoID)
		if j.current != nil && j.current.ID == ev.VideoID {
			j.current = nil
		}
	case EventError:
		j.errors = append(j.errors, ev.Message)
		if len(j.errors) > maxJobErrors {
			j.errors = j.errors[len(j.errors)-maxJobErrors:]
		}
	case EventSkip:
		j.addSkipped(ev)
	}
	q.mu.Unlock()
	q.onChange()
}

// video returns the current video, starting a new one when id names another
// video (an empty id matches whatever is current).
func (j *job) video(id string) *CurrentVideo {
	c := j.current
	if c == nil || (id != "" && c.ID != "" && c.ID != id) {
		c = &CurrentVideo{Phase: PhasePreparing}
		if j.current != nil {
			c.Item, c.Items = j.current.Item, j.current.Items
		}
		j.current = c
	}
	if id != "" {
		c.ID = id
	}
	return c
}

// fileKind tells a video-only from an audio-only file by its codecs.
func fileKind(vcodec, acodec string) string {
	switch {
	case vcodec == "none" && acodec != "" && acodec != "none":
		return "audio"
	case acodec == "none" && vcodec != "" && vcodec != "none":
		return "video"
	}
	return ""
}

func (q *Queue) findRunning(id string) int {
	return slices.IndexFunc(q.running, func(j *job) bool { return j.sub.PlaylistID == id })
}
