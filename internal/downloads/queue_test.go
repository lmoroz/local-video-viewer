package downloads

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// fakeDownloader blocks every download until the test finishes it.
type fakeDownloader struct {
	mu         sync.Mutex
	running    map[string]bool
	maxRunning int
	started    []string
	results    map[string]chan error
	events     map[string][]DownloadEvent // sent right after the start
	ons        map[string]func(DownloadEvent)
	skips      map[string][]string
}

func newFakeDownloader() *fakeDownloader {
	return &fakeDownloader{
		running: map[string]bool{}, results: map[string]chan error{},
		events: map[string][]DownloadEvent{}, ons: map[string]func(DownloadEvent){},
		skips: map[string][]string{},
	}
}

func (f *fakeDownloader) result(url string) chan error {
	if f.results[url] == nil {
		f.results[url] = make(chan error, 1)
	}
	return f.results[url]
}

func (f *fakeDownloader) Download(ctx context.Context, url, _ string, skip []string, on func(DownloadEvent)) error {
	f.mu.Lock()
	f.running[url] = true
	f.started = append(f.started, url)
	f.skips[url] = skip
	f.maxRunning = max(f.maxRunning, len(f.running))
	f.ons[url] = on
	ch, evs := f.result(url), f.events[url]
	f.mu.Unlock()
	for _, ev := range evs {
		on(ev)
	}
	var err error
	select {
	case err = <-ch:
	case <-ctx.Done():
		err = ctx.Err()
	}
	f.mu.Lock()
	delete(f.running, url)
	f.mu.Unlock()
	return err
}

// finish ends the download of url with err.
func (f *fakeDownloader) finish(url string, err error) {
	f.mu.Lock()
	ch := f.result(url)
	f.mu.Unlock()
	ch <- err
}

func (f *fakeDownloader) startedCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.started)
}

func (f *fakeDownloader) isRunning(url string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.running[url]
}

func (f *fakeDownloader) emit(url string, ev DownloadEvent) {
	f.mu.Lock()
	on := f.ons[url]
	f.mu.Unlock()
	on(ev)
}

func eventually(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// qsub is a subscription whose URL is its ID, so the fake downloader can be
// driven by playlist ID.
func qsub(id string) Subscription { return Subscription{PlaylistID: id, URL: id, ParentDir: `C:\lib`} }

func missing(ids ...string) CheckResult {
	res := CheckResult{Title: "T"}
	for i, id := range ids {
		res.Missing = append(res.Missing, Entry{ID: id, Index: i + 1})
	}
	return res
}

func runningIDs(s QueueState) []string {
	var out []string
	for _, j := range s.Running {
		out = append(out, j.PlaylistID)
	}
	slices.Sort(out)
	return out
}

func queuedIDs(s QueueState) []string {
	var out []string
	for _, j := range s.Queued {
		out = append(out, j.PlaylistID)
	}
	return out
}

func TestQueueRunsUpToLimitAndStartsNext(t *testing.T) {
	dl := newFakeDownloader()
	q := NewQueue(dl, 2, nil, nil)
	defer q.Close()
	q.Enqueue(qsub("A"), missing("a1", "a2"))
	q.Enqueue(qsub("B"), missing("b1"))
	q.Enqueue(qsub("C"), missing("c1", "c2", "c3"))
	eventually(t, "A and B running", func() bool { return dl.isRunning("A") && dl.isRunning("B") })
	s := q.State()
	if got := runningIDs(s); !slices.Equal(got, []string{"A", "B"}) {
		t.Errorf("running = %v", got)
	}
	if got := queuedIDs(s); !slices.Equal(got, []string{"C"}) {
		t.Errorf("queued = %v", got)
	}
	if s.QueuedVideos != 6 || s.Concurrency != 2 {
		t.Errorf("queued videos %d, concurrency %d", s.QueuedVideos, s.Concurrency)
	}
	dl.finish("B", nil)
	eventually(t, "C started after B", func() bool { return dl.isRunning("C") })
	s = q.State()
	if got := runningIDs(s); !slices.Equal(got, []string{"A", "C"}) {
		t.Errorf("running after B = %v", got)
	}
	if len(s.Finished) != 1 || s.Finished[0].PlaylistID != "B" || s.Finished[0].Error != "" || s.Finished[0].Cancelled {
		t.Errorf("finished = %+v", s.Finished)
	}
	if dl.maxRunning != 2 {
		t.Errorf("max running = %d", dl.maxRunning)
	}
}

func TestQueueSetLimit(t *testing.T) {
	dl := newFakeDownloader()
	q := NewQueue(dl, 1, nil, nil)
	defer q.Close()
	for _, id := range []string{"A", "B", "C", "D"} {
		q.Enqueue(qsub(id), missing(id+"1"))
	}
	eventually(t, "A running", func() bool { return dl.isRunning("A") })

	q.SetLimit(3) // raising starts queued playlists at once
	eventually(t, "B and C running", func() bool { return dl.isRunning("B") && dl.isRunning("C") })
	if got := queuedIDs(q.State()); !slices.Equal(got, []string{"D"}) {
		t.Errorf("queued = %v", got)
	}

	q.SetLimit(1) // lowering lets the running ones finish
	if got := runningIDs(q.State()); len(got) != 3 {
		t.Errorf("running after lowering = %v", got)
	}
	dl.finish("A", nil)
	dl.finish("B", nil)
	eventually(t, "A and B done", func() bool { return len(q.State().Finished) == 2 })
	if dl.isRunning("D") {
		t.Error("D started while 1 playlist runs with limit 1")
	}
	dl.finish("C", nil)
	eventually(t, "D started", func() bool { return dl.isRunning("D") })

	q.SetLimit(99)
	if c := q.State().Concurrency; c != MaxConcurrency {
		t.Errorf("limit clamped to %d", c)
	}
	q.SetLimit(-1)
	if c := q.State().Concurrency; c != MinConcurrency {
		t.Errorf("limit clamped to %d", c)
	}
}

func TestQueueProgress(t *testing.T) {
	dl := newFakeDownloader()
	q := NewQueue(dl, 1, nil, nil)
	defer q.Close()
	q.Enqueue(qsub("A"), missing("a1", "a2", "a3"))
	eventually(t, "A running", func() bool { return dl.isRunning("A") })

	dl.emit("A", DownloadEvent{Kind: EventStart, VideoID: "a1", Title: "First"})
	dl.emit("A", DownloadEvent{Kind: EventProgress, VideoID: "a1", Downloaded: 5, Total: 10})
	j := q.State().Running[0]
	if j.Errors == nil {
		t.Error("errors is nil (null in JSON), want an empty list")
	}
	if c := j.Current; c == nil || c.ID != "a1" || c.Title != "First" || c.Downloaded != 5 || c.Total != 10 || c.Phase != PhaseDownloading {
		t.Errorf("current = %+v", j.Current)
	}
	if j.StartedAt == nil || j.Total != 3 || j.Done != 0 || j.Remaining != 3 {
		t.Errorf("job = %+v", j)
	}

	dl.emit("A", DownloadEvent{Kind: EventDone, VideoID: "a1"})
	dl.emit("A", DownloadEvent{Kind: EventDone, VideoID: "new"}) // added to the playlist after the check
	dl.emit("A", DownloadEvent{Kind: EventDone, VideoID: "a1"})  // reported twice
	dl.emit("A", DownloadEvent{Kind: EventError, Message: "a2: Private video"})
	s := q.State()
	j = s.Running[0]
	if j.Current != nil || j.Done != 1 || j.Remaining != 2 || s.QueuedVideos != 2 {
		t.Errorf("after done: job %+v, queued videos %d", j, s.QueuedVideos)
	}
	if !slices.Equal(j.Errors, []string{"a2: Private video"}) {
		t.Errorf("errors = %q", j.Errors)
	}
	for range maxJobErrors + 5 {
		dl.emit("A", DownloadEvent{Kind: EventError, Message: "x"})
	}
	if n := len(q.State().Running[0].Errors); n != maxJobErrors {
		t.Errorf("%d errors kept, want %d", n, maxJobErrors)
	}

	dl.finish("A", errors.New("yt-dlp: a2: Private video"))
	eventually(t, "A finished", func() bool { return len(q.State().Finished) == 1 })
	f := q.State().Finished[0]
	if f.Downloaded != 1 || f.Remaining != 2 || f.Error != "yt-dlp: a2: Private video" || f.Cancelled || f.FinishedAt.IsZero() {
		t.Errorf("finished = %+v", f)
	}
}

// TestQueueSkipped: videos nobody can download are counted apart from the
// errors and from the downloaded ones, and do not make the job look failed.
func TestQueueSkipped(t *testing.T) {
	dl := newFakeDownloader()
	q := NewQueue(dl, 1, nil, nil)
	defer q.Close()
	res := missing("a1", "a2", "a3")
	res.Missing[1].Title = "Second"
	res.skip = []string{"p1", "p2"}
	q.Enqueue(qsub("A"), res)
	eventually(t, "A running", func() bool { return dl.isRunning("A") })
	dl.mu.Lock()
	skip := dl.skips["A"]
	dl.mu.Unlock()
	if !slices.Equal(skip, []string{"p1", "p2"}) {
		t.Errorf("downloader got skip %q", skip)
	}

	dl.emit("A", DownloadEvent{Kind: EventSkip, VideoID: "p1", Reason: SkipUnavailable}) // before any request
	dl.emit("A", DownloadEvent{Kind: EventSkip, Title: "[Private video]", Reason: SkipUnavailable})
	dl.emit("A", DownloadEvent{Kind: EventDone, VideoID: "a1"})
	dl.emit("A", DownloadEvent{Kind: EventItem, Item: 2, Items: 3})
	dl.emit("A", DownloadEvent{Kind: EventSkip, VideoID: "a2", Reason: SkipPrivate, Message: "[youtube] a2: Private video"})
	dl.emit("A", DownloadEvent{Kind: EventSkip, VideoID: "a2", Reason: SkipPrivate, Message: "[youtube] a2: Private video"}) // reported twice
	s := q.State()
	j := s.Running[0]
	if j.Total != 3 || j.Done != 1 || j.Remaining != 1 || s.QueuedVideos != 1 || len(j.Errors) != 0 {
		t.Errorf("job = %+v, queued videos %d", j, s.QueuedVideos)
	}
	want := []SkippedVideo{
		{ID: "p1", Reason: SkipUnavailable},
		{Title: "[Private video]", Reason: SkipUnavailable},
		{ID: "a2", Title: "Second", Reason: SkipPrivate, Message: "[youtube] a2: Private video"},
	}
	if j.Skipped != 3 || !slices.Equal(j.SkippedVideos, want) {
		t.Errorf("skipped = %d %+v", j.Skipped, j.SkippedVideos)
	}
	for i := range maxSkippedVideos + 5 {
		dl.emit("A", DownloadEvent{Kind: EventSkip, VideoID: "x" + strconv.Itoa(i), Reason: SkipRemoved})
	}
	if j := q.State().Running[0]; j.Skipped != maxSkippedVideos+8 || len(j.SkippedVideos) != maxSkippedVideos {
		t.Errorf("%d skipped, %d listed", j.Skipped, len(j.SkippedVideos))
	}

	dl.emit("A", DownloadEvent{Kind: EventDone, VideoID: "a3"})
	dl.finish("A", nil) // YtDlp.Download returns nil when the only failures were skips
	eventually(t, "A finished", func() bool { return len(q.State().Finished) == 1 })
	f := q.State().Finished[0]
	if f.Error != "" || f.Cancelled || f.Downloaded != 2 || f.Remaining != 0 || f.Skipped != maxSkippedVideos+8 ||
		len(f.SkippedVideos) != maxSkippedVideos || len(f.Errors) != 0 {
		t.Errorf("finished = %+v", f)
	}
}

// TestQueueRequeueUpdatesSkip: a new check of a queued playlist replaces
// the videos to skip with the ones it found.
func TestQueueRequeueUpdatesSkip(t *testing.T) {
	dl := newFakeDownloader()
	q := NewQueue(dl, 1, nil, nil)
	defer q.Close()
	q.Enqueue(qsub("A"), missing("a1"))
	eventually(t, "A running", func() bool { return dl.isRunning("A") })
	res := missing("b1")
	res.skip = []string{"p1"}
	q.Enqueue(qsub("B"), res)
	res.skip = []string{"p1", "p2"}
	q.Enqueue(qsub("B"), res)
	dl.finish("A", nil)
	eventually(t, "B running", func() bool { return dl.isRunning("B") })
	dl.mu.Lock()
	defer dl.mu.Unlock()
	if !slices.Equal(dl.skips["B"], []string{"p1", "p2"}) {
		t.Errorf("skip = %q", dl.skips["B"])
	}
}

// TestQueuePhases follows one video the way yt-dlp reports it (#41 measurement):
// item, info, formats, a pause, the video file, a pause, the audio file,
// post-processing, done.
func TestQueuePhases(t *testing.T) {
	dl := newFakeDownloader()
	q := NewQueue(dl, 1, nil, nil)
	defer q.Close()
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	q.now = func() time.Time { return now }
	q.Enqueue(qsub("A"), missing("v1"))
	eventually(t, "A running", func() bool { return dl.isRunning("A") })
	cur := func() CurrentVideo {
		t.Helper()
		c := q.State().Running[0].Current
		if c == nil {
			t.Fatal("no current video")
		}
		return *c
	}

	dl.emit("A", DownloadEvent{Kind: EventItem, Item: 20, Items: 20})
	if c := cur(); c.Phase != PhasePreparing || c.Item != 20 || c.Items != 20 || c.ID != "" {
		t.Errorf("after item: %+v", c)
	}
	dl.emit("A", DownloadEvent{Kind: EventStart, VideoID: "v1", Title: "С Новым Годом"})
	dl.emit("A", DownloadEvent{Kind: EventFormats, VideoID: "v1", Formats: []string{"136", "251"}})
	dl.emit("A", DownloadEvent{Kind: EventSleep, Seconds: 56.11})
	c := cur()
	if c.Phase != PhaseSleeping || c.SleepUntil == nil || !c.SleepUntil.Equal(now.Add(56110*time.Millisecond)) || c.Files != 2 || c.Item != 20 || c.Title != "С Новым Годом" {
		t.Errorf("sleeping: %+v", c)
	}

	dl.emit("A", DownloadEvent{Kind: EventProgress, VideoID: "v1", FormatID: "136", VCodec: "avc1", ACodec: "none", Downloaded: 5, Total: 10})
	if c := cur(); c.Phase != PhaseDownloading || c.File != 1 || c.Files != 2 || c.FileKind != "video" || c.SleepUntil != nil || c.Downloaded != 5 {
		t.Errorf("video file: %+v", c)
	}
	dl.emit("A", DownloadEvent{Kind: EventSleep, Seconds: 20})
	if c := cur(); c.Phase != PhaseSleeping || c.Downloaded != 0 || c.Total != 0 || c.File != 1 {
		t.Errorf("second pause: %+v", c)
	}
	dl.emit("A", DownloadEvent{Kind: EventProgress, VideoID: "v1", FormatID: "251", VCodec: "none", ACodec: "opus", Downloaded: 3, Total: 4})
	if c := cur(); c.Phase != PhaseDownloading || c.File != 2 || c.FileKind != "audio" {
		t.Errorf("audio file: %+v", c)
	}
	dl.emit("A", DownloadEvent{Kind: EventPostprocess, VideoID: "v1", Status: "started", Step: "Merger"})
	if c := cur(); c.Phase != PhaseProcessing || c.Step != "Merger" {
		t.Errorf("merging: %+v", c)
	}
	dl.emit("A", DownloadEvent{Kind: EventPostprocess, VideoID: "PLx", Status: "started", Step: "Concat"}) // the playlist's own step
	if c := cur(); c.Step != "Merger" || c.ID != "v1" {
		t.Errorf("a playlist step changed the video: %+v", c)
	}
	dl.emit("A", DownloadEvent{Kind: EventDone, VideoID: "v1"})
	if s := q.State(); s.Running[0].Current != nil || s.Running[0].Done != 1 {
		t.Errorf("after done: %+v", s.Running[0])
	}
}

func TestFileKind(t *testing.T) {
	for _, c := range []struct{ v, a, want string }{
		{"avc1.4d401e", "none", "video"},
		{"none", "opus", "audio"},
		{"avc1", "mp4a", ""},
		{"NA", "NA", ""},
		{"", "", ""},
	} {
		if got := fileKind(c.v, c.a); got != c.want {
			t.Errorf("fileKind(%q, %q) = %q, want %q", c.v, c.a, got, c.want)
		}
	}
}

func TestQueueEnqueue(t *testing.T) {
	dl := newFakeDownloader()
	q := NewQueue(dl, 1, nil, nil)
	defer q.Close()
	if q.Enqueue(qsub("A"), missing()) {
		t.Error("a playlist with nothing missing was queued")
	}
	q.Enqueue(qsub("A"), missing("a1"))
	eventually(t, "A running", func() bool { return dl.isRunning("A") })
	if !q.Enqueue(qsub("A"), missing("a1", "a2")) {
		t.Error("Enqueue of a running playlist reported false")
	}
	if j := q.State().Running[0]; j.Total != 1 {
		t.Errorf("a running job changed: %+v", j)
	}

	q.Enqueue(qsub("B"), missing("b1"))
	q.Enqueue(qsub("B"), missing("b1", "b2")) // a new check refreshes a queued playlist
	if s := q.State(); len(s.Queued) != 1 || s.Queued[0].Total != 2 {
		t.Errorf("queued = %+v", s.Queued)
	}
	if q.Enqueue(qsub("B"), missing()) || len(q.State().Queued) != 0 {
		t.Error("a queued playlist with nothing missing any more stayed queued")
	}
}

func TestQueueCancel(t *testing.T) {
	dl := newFakeDownloader()
	var finished []FinishedJob
	var mu sync.Mutex
	q := NewQueue(dl, 1, nil, func(_ Subscription, missing []Entry, fin FinishedJob) {
		mu.Lock()
		finished = append(finished, fin)
		mu.Unlock()
		if len(missing) != 2 {
			t.Errorf("onFinished got %d missing entries", len(missing))
		}
	})
	defer q.Close()
	q.Enqueue(qsub("A"), missing("a1", "a2"))
	q.Enqueue(qsub("B"), missing("b1", "b2"))
	eventually(t, "A running", func() bool { return dl.isRunning("A") })

	if !q.Cancel("B") || len(q.State().Queued) != 0 {
		t.Error("cancel of a queued playlist")
	}
	if q.Cancel("nope") {
		t.Error("cancel of an unknown playlist reported true")
	}
	if !q.Cancel("A") {
		t.Error("cancel of a running playlist reported false")
	}
	eventually(t, "A cancelled", func() bool { return len(q.State().Running) == 0 })
	eventually(t, "onFinished", func() bool { mu.Lock(); defer mu.Unlock(); return len(finished) == 1 })
	if f := finished[0]; !f.Cancelled || f.Error != "" || f.PlaylistID != "A" {
		t.Errorf("finished = %+v", f)
	}
	if slices.Contains(dl.started, "B") {
		t.Error("the cancelled queued playlist started")
	}
}

func TestQueueClose(t *testing.T) {
	dl := newFakeDownloader()
	var changes atomic.Int32
	q := NewQueue(dl, 2, func() { changes.Add(1) }, nil)
	q.Enqueue(qsub("A"), missing("a1"))
	q.Enqueue(qsub("B"), missing("b1"))
	q.Enqueue(qsub("C"), missing("c1"))
	eventually(t, "A and B running", func() bool { return dl.isRunning("A") && dl.isRunning("B") })

	done := make(chan struct{})
	go func() { q.Close(); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Close did not return")
	}
	if dl.isRunning("A") || dl.isRunning("B") {
		t.Error("downloads still running after Close")
	}
	s := q.State()
	if len(s.Running) != 0 || len(s.Queued) != 0 || slices.Contains(dl.started, "C") {
		t.Errorf("state after Close = %+v, started %v", s, dl.started)
	}
	if q.Enqueue(qsub("D"), missing("d1")) {
		t.Error("Enqueue accepted after Close")
	}
	if changes.Load() == 0 {
		t.Error("onChange never called")
	}
}

func TestQueueKeepsRecentFinished(t *testing.T) {
	dl := newFakeDownloader()
	q := NewQueue(dl, MaxConcurrency, nil, nil)
	defer q.Close()
	for i := range maxFinishedJobs + 3 {
		id := string(rune('a' + i))
		dl.finish(id, nil) // the result is ready before the download starts
		q.Enqueue(qsub(id), missing(id+"1"))
		eventually(t, "finished "+id, func() bool { s := q.State(); return len(s.Finished) > 0 && s.Finished[0].PlaylistID == id })
	}
	s := q.State()
	if len(s.Finished) != maxFinishedJobs || s.Finished[0].PlaylistID != string(rune('a'+maxFinishedJobs+2)) {
		t.Errorf("%d finished, newest %s", len(s.Finished), s.Finished[0].PlaylistID)
	}
}
