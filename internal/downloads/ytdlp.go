package downloads

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ErrYtDlpNotFound is returned when no yt-dlp executable is configured or on PATH.
var ErrYtDlpNotFound = errors.New("yt-dlp not found")

// ResolveExe returns the yt-dlp executable: the configured path when set,
// yt-dlp from PATH otherwise.
func ResolveExe(configured string) (string, error) {
	if configured == "" {
		exe, err := exec.LookPath("yt-dlp")
		if err != nil {
			return "", fmt.Errorf("%w on PATH: set its path in the settings", ErrYtDlpNotFound)
		}
		return exe, nil
	}
	info, err := os.Stat(configured)
	if err != nil || info.IsDir() {
		return "", fmt.Errorf("%w at %s", ErrYtDlpNotFound, configured)
	}
	return configured, nil
}

// YtDlp runs the yt-dlp executable Exe. The user's yt-dlp.conf next to it is
// picked up by yt-dlp itself (portable configuration); the flags added here
// change only what yt-dlp prints, never what it downloads or where.
//
// Every run passes --encoding utf-8: yt-dlp writes to a pipe in the ANSI code
// page otherwise (cp1251 here), and PYTHONIOENCODING does not change that.
type YtDlp struct {
	Exe string
}

// FlatPlaylist implements Runner.
//
// --no-download-archive matters: with the config's archive in the working
// directory, yt-dlp drops downloaded videos from the flat listing, so the
// playlist would look empty (measured: 0 of 130 entries).
//
// --print-to-file records the file name yt-dlp would give every entry, from
// the user's output template and yt-dlp's own sanitizing, at no extra cost.
func (y YtDlp) FlatPlaylist(ctx context.Context, url, dir string) (Listing, error) {
	names, err := os.CreateTemp("", "lvv-names-*.txt")
	if err != nil {
		return Listing{}, err
	}
	namesPath := names.Name()
	names.Close()
	defer os.Remove(namesPath)

	cmd := exec.Command(y.Exe, "--encoding", "utf-8", "--flat-playlist", "--dump-single-json", "--no-download-archive",
		"--print-to-file", "%(filename)s", strings.ReplaceAll(namesPath, "%", "%%"), url)
	cmd.Dir = dir
	var stdout bytes.Buffer
	stderr := &tailBuffer{max: 8 << 10}
	cmd.Stdout, cmd.Stderr = &stdout, stderr
	if err := run(ctx, cmd); err != nil {
		return Listing{}, ytDlpError(err, stderr.String())
	}
	raw, err := os.ReadFile(namesPath)
	if err != nil {
		return Listing{}, fmt.Errorf("read file names: %w", err)
	}
	return Listing{JSON: stdout.Bytes(), Filenames: splitLines(string(raw))}, nil
}

// Markers of the lines Download asks yt-dlp to write. Start and done go to a
// file (--print-to-file, UTF-8; --print would force --quiet and hide the
// pauses and post-processing lines). Progress lines come from the progress
// templates on stdout.
const (
	markStart       = "[lvv-start] "
	markDone        = "[lvv-done] "
	markProgress    = "[lvv-progress] "
	markPostprocess = "[lvv-pp] "
)

// downloadArgs are added in front of the playlist URL; marksArgs add the marks
// file. The title is not in the progress template: yt-dlp writes progress
// lines in a legacy encoding even with --encoding utf-8 (measured: U+FFFD).
var downloadArgs = []string{
	"--encoding", "utf-8",
	"--newline", "--progress", "--progress-delta", "1",
	"--progress-template", "download:" + markProgress +
		"%(info.id)s %(info.format_id)s %(info.vcodec)s %(info.acodec)s %(progress.status)s %(progress.downloaded_bytes)s %(progress.total_bytes,total_bytes_estimate)s",
	"--progress-template", "postprocess:" + markPostprocess + "%(info.id)s %(progress.status)s %(progress.postprocessor)s",
	"--no-simulate",
}

func marksArgs(file string) []string {
	f := strings.ReplaceAll(file, "%", "%%")
	return []string{
		"--print-to-file", "video:" + markStart + "%(id)s %(title)s", f,
		"--print-to-file", "after_move:" + markDone + "%(id)s", f,
	}
}

// Download implements Downloader: the manual `yt-dlp <url>` run in dir, with
// machine-readable progress.
func (y YtDlp) Download(ctx context.Context, url, dir string, on func(DownloadEvent)) error {
	marks, err := os.CreateTemp("", "lvv-marks-*.txt")
	if err != nil {
		return err
	}
	marksPath := marks.Name()
	marks.Close()
	defer os.Remove(marksPath)

	// stdout, stderr and the marks file are read by three goroutines:
	// serialize the callbacks.
	var mu sync.Mutex
	report := on
	on = func(ev DownloadEvent) {
		mu.Lock()
		defer mu.Unlock()
		report(ev)
	}
	args := append(append(append([]string{}, downloadArgs...), marksArgs(marksPath)...), url)
	cmd := exec.Command(y.Exe, args...)
	cmd.Dir = dir
	cmd.Stdout = &lineWriter{fn: func(line string) {
		if ev, ok := parseOutputLine(line); ok {
			on(ev)
		}
	}}
	stderr := &tailBuffer{max: 16 << 10}
	cmd.Stderr = &lineWriter{tee: stderr, fn: func(line string) {
		if msg, ok := strings.CutPrefix(strings.TrimSpace(line), "ERROR: "); ok {
			on(DownloadEvent{Kind: EventError, Message: msg})
		}
	}}
	stop := tailFile(marksPath, 250*time.Millisecond, func(line string) {
		if ev, ok := parseOutputLine(line); ok {
			on(ev)
		}
	})
	err = run(ctx, cmd)
	stop() // reads what is left
	if err != nil {
		return ytDlpError(err, stderr.String())
	}
	return nil
}

var (
	itemLine    = regexp.MustCompile(`^\[download\] Downloading item (\d+) of (\d+)`)
	formatsLine = regexp.MustCompile(`^\[info\] (\S+): Downloading \d+ format\(s\): (\S+)`)
	sleepLine   = regexp.MustCompile(`^\[download\] Sleeping ([\d.]+) seconds`)
)

// parseOutputLine turns a line of yt-dlp's output or of the marks file into
// an event. The plain lines it reads ("Downloading item", the formats, the
// pause) are yt-dlp's own messages (yt-dlp 2026.12; see the #41 measurement).
func parseOutputLine(line string) (DownloadEvent, bool) {
	line = strings.TrimRight(line, "\r\n")
	switch {
	case strings.HasPrefix(line, markStart):
		id, title, _ := strings.Cut(line[len(markStart):], " ")
		return DownloadEvent{Kind: EventStart, VideoID: id, Title: title}, id != ""
	case strings.HasPrefix(line, markDone):
		id := strings.TrimSpace(line[len(markDone):])
		return DownloadEvent{Kind: EventDone, VideoID: id}, id != ""
	case strings.HasPrefix(line, markProgress):
		f := strings.Fields(line[len(markProgress):])
		if len(f) != 7 {
			return DownloadEvent{}, false
		}
		ev := DownloadEvent{Kind: EventProgress, VideoID: f[0], FormatID: f[1], VCodec: f[2], ACodec: f[3]}
		ev.Downloaded, _ = strconv.ParseInt(f[5], 10, 64) // "NA" stays 0
		total, _ := strconv.ParseFloat(f[6], 64)          // the estimate is a float
		ev.Total = int64(total)
		return ev, true
	case strings.HasPrefix(line, markPostprocess):
		f := strings.Fields(line[len(markPostprocess):])
		if len(f) != 3 {
			return DownloadEvent{}, false
		}
		return DownloadEvent{Kind: EventPostprocess, VideoID: f[0], Status: f[1], Step: f[2]}, true
	}
	if m := itemLine.FindStringSubmatch(line); m != nil {
		item, _ := strconv.Atoi(m[1])
		items, _ := strconv.Atoi(m[2])
		return DownloadEvent{Kind: EventItem, Item: item, Items: items}, true
	}
	if m := formatsLine.FindStringSubmatch(line); m != nil {
		return DownloadEvent{Kind: EventFormats, VideoID: m[1], Formats: strings.Split(m[2], "+")}, true
	}
	if m := sleepLine.FindStringSubmatch(line); m != nil {
		secs, _ := strconv.ParseFloat(m[1], 64)
		return DownloadEvent{Kind: EventSleep, Seconds: secs}, true
	}
	return DownloadEvent{}, false
}

// tailFile calls fn for every complete line appended to path, checking every
// interval. The returned stop reads what is left and ends the watch.
func tailFile(path string, interval time.Duration, fn func(string)) (stop func()) {
	var offset int64
	partial := ""
	read := func() {
		f, err := os.Open(path)
		if err != nil {
			return
		}
		defer f.Close()
		if _, err := f.Seek(offset, io.SeekStart); err != nil {
			return
		}
		buf, err := io.ReadAll(f)
		if err != nil || len(buf) == 0 {
			return
		}
		offset += int64(len(buf))
		text := partial + string(buf)
		lines := strings.Split(text, "\n")
		partial = lines[len(lines)-1]
		for _, l := range lines[:len(lines)-1] {
			fn(l)
		}
	}
	done := make(chan struct{})
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		t := time.NewTicker(interval)
		defer t.Stop()
		for {
			select {
			case <-done:
				return
			case <-t.C:
				read()
			}
		}
	}()
	return func() {
		close(done)
		<-finished
		read()
		if partial != "" {
			fn(partial)
		}
	}
}

// run starts cmd (hidden, in its own job object), kills its whole process
// tree when ctx is done and waits for it.
func run(ctx context.Context, cmd *exec.Cmd) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	// Output copying ends when the last process holding the pipe exits; the
	// job kill ends all of them, WaitDelay only guards against the unexpected.
	cmd.WaitDelay = 5 * time.Second
	p, err := startProcess(cmd)
	if err != nil {
		return err
	}
	done := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			p.kill()
		case <-done:
		}
	}()
	err = p.wait()
	close(done)
	if ctxErr := ctx.Err(); ctxErr != nil {
		return ctxErr
	}
	return err
}

func ytDlpError(err error, stderr string) error {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		if msg := lastError(stderr); msg != "" {
			return fmt.Errorf("yt-dlp: %s", msg)
		}
	}
	return fmt.Errorf("yt-dlp: %w", err)
}

// lastError picks the most useful line of yt-dlp's stderr: the last "ERROR:"
// line, else the last non-empty one.
func lastError(stderr string) string {
	lines := splitLines(stderr)
	last := ""
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimSpace(lines[i])
		if after, ok := strings.CutPrefix(line, "ERROR: "); ok {
			return after
		}
		if last == "" {
			last = line
		}
	}
	return last
}

// splitLines splits text into its non-empty lines (LF or CRLF).
func splitLines(s string) []string {
	var out []string
	for line := range strings.SplitSeq(strings.ReplaceAll(s, "\r\n", "\n"), "\n") {
		if strings.TrimSpace(line) != "" {
			out = append(out, line)
		}
	}
	return out
}

// lineWriter calls fn for every complete line written to it and copies the
// bytes to tee, if set. exec.Cmd writes from one goroutine, so no locking.
type lineWriter struct {
	fn      func(string)
	tee     *tailBuffer
	partial []byte
}

func (w *lineWriter) Write(p []byte) (int, error) {
	if w.tee != nil {
		w.tee.Write(p)
	}
	w.partial = append(w.partial, p...)
	for {
		i := bytes.IndexByte(w.partial, '\n')
		if i < 0 {
			break
		}
		w.fn(string(w.partial[:i]))
		w.partial = w.partial[i+1:]
	}
	if len(w.partial) > 64<<10 { // a line that never ends: drop it
		w.partial = w.partial[:0]
	}
	return len(p), nil
}

// tailBuffer keeps the last max bytes written to it.
type tailBuffer struct {
	max int
	buf []byte
}

func (t *tailBuffer) Write(p []byte) (int, error) {
	t.buf = append(t.buf, p...)
	if over := len(t.buf) - t.max; over > 0 {
		t.buf = append(t.buf[:0], t.buf[over:]...)
	}
	return len(p), nil
}

func (t *tailBuffer) String() string { return string(t.buf) }
