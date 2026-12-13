package downloads

import (
	"context"
	"errors"
	"slices"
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
}

func newFakeDownloader() *fakeDownloader {
	return &fakeDownloader{
		running: map[string]bool{}, results: map[string]chan error{},
		events: map[string][]DownloadEvent{}, ons: map[string]func(DownloadEvent){},
	}
}

func (f *fakeDownloader) result(url string) chan error {
	if f.results[url] == nil {
		f.results[url] = make(chan error, 1)
	}
	return f.results[url]
}

func (f *fakeDownloader) Download(ctx context.Context, url, _ string, on func(DownloadEvent)) error {
	f.mu.Lock()
	f.running[url] = true
	f.started = append(f.started, url)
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
	if j.Current == nil || *j.Current != (CurrentVideo{ID: "a1", Title: "First", Downloaded: 5, Total: 10}) {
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
