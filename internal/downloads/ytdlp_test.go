package downloads

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeYtDlp returns a YtDlp running the test binary in the given TestMain mode.
func fakeYtDlp(t *testing.T, mode string) YtDlp {
	t.Helper()
	t.Setenv(fakeYtDlpEnv, mode)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return YtDlp{Exe: exe}
}

func TestFlatPlaylistCommand(t *testing.T) {
	dir := t.TempDir()
	out, err := fakeYtDlp(t, "echo").FlatPlaylist(context.Background(), testURL, dir)
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Args []string `json:"args"`
		Dir  string   `json:"dir"`
	}
	if err := json.Unmarshal(out.JSON, &got); err != nil {
		t.Fatalf("output %q: %v", out.JSON, err)
	}
	if len(got.Args) != 9 {
		t.Fatalf("args = %q", got.Args)
	}
	want := []string{"--encoding", "utf-8", "--flat-playlist", "--dump-single-json", "--no-download-archive", "--print-to-file", "%(filename)s"}
	if !slices.Equal(got.Args[:7], want) || got.Args[8] != testURL {
		t.Errorf("args = %q, want %q + <file> + url", got.Args, want)
	}
	if _, err := os.Stat(strings.ReplaceAll(got.Args[7], "%%", "%")); !os.IsNotExist(err) {
		t.Errorf("file names file %s left behind (%v)", got.Args[7], err)
	}
	wantDir, _ := filepath.EvalSymlinks(dir)
	gotDir, _ := filepath.EvalSymlinks(got.Dir)
	if !samePath(gotDir, wantDir) {
		t.Errorf("working dir = %q, want %q", got.Dir, dir)
	}
	if !slices.Equal(out.Filenames, []string{"Пл#\\001 - a.NA", "Пл#\\002 - b.NA"}) {
		t.Errorf("file names = %q", out.Filenames)
	}
}

func TestDownload(t *testing.T) {
	var events []DownloadEvent
	err := fakeYtDlp(t, "download").Download(context.Background(), testURL, t.TempDir(), func(ev DownloadEvent) {
		events = append(events, ev)
	})
	if err == nil || err.Error() != "yt-dlp: [youtube] v3: Private video" {
		t.Errorf("err = %v", err)
	}
	// stdout, stderr and the marks file are read separately: compare per source.
	byKind := map[EventKind][]DownloadEvent{}
	for _, ev := range events {
		byKind[ev.Kind] = append(byKind[ev.Kind], ev)
	}
	check := func(kind EventKind, want ...DownloadEvent) {
		t.Helper()
		got := byKind[kind]
		if len(got) != len(want) {
			t.Errorf("%s events = %+v, want %+v", kind, got, want)
			return
		}
		for i := range want {
			want[i].Kind = kind
			if !reflect.DeepEqual(got[i], want[i]) {
				t.Errorf("%s event %d = %+v, want %+v", kind, i, got[i], want[i])
			}
		}
	}
	check(EventItem, DownloadEvent{Item: 2, Items: 3})
	check(EventStart, DownloadEvent{VideoID: "v1", Title: "Новое видео [часть 1]"}, DownloadEvent{VideoID: "v2", Title: "Second"})
	check(EventFormats, DownloadEvent{VideoID: "v1", Formats: []string{"136", "251"}})
	check(EventSleep, DownloadEvent{Seconds: 1.5})
	check(EventProgress,
		DownloadEvent{VideoID: "v1", FormatID: "136", VCodec: "avc1.4d401e", ACodec: "none", Downloaded: 1024, Total: 4096},
		DownloadEvent{VideoID: "v1", FormatID: "251", VCodec: "none", ACodec: "opus", Downloaded: 10})
	check(EventPostprocess, DownloadEvent{VideoID: "v1", Status: "started", Step: "Merger"})
	check(EventDone, DownloadEvent{VideoID: "v1"})
	check(EventError, DownloadEvent{Message: "[youtube] v3: Private video"})
}

func TestDownloadArgs(t *testing.T) {
	args := append(append([]string{}, downloadArgs...), marksArgs(`C:\t\marks 100%.txt`)...)
	for _, a := range args {
		switch a {
		// --print forces --quiet: the pauses and post-processing lines would be lost.
		case "--print", "-O", "-q", "--quiet":
			t.Errorf("download args contain %s", a)
		// The user's config decides names, archive and cookies.
		case "-o", "--output", "--paths", "-P", "--download-archive", "--no-download-archive", "--config-location", "--ignore-config", "--cookies":
			t.Errorf("download args override the user's config with %s", a)
		}
	}
	if !slices.Contains(args, "--no-simulate") || !slices.Contains(args, "--encoding") {
		t.Errorf("args = %q", args)
	}
	if !slices.Contains(args, `C:\t\marks 100%%.txt`) {
		t.Errorf("marks file not escaped for the output template: %q", args)
	}
}

func TestParseOutputLine(t *testing.T) {
	for line, want := range map[string]DownloadEvent{
		"[lvv-start] id title with  spaces":                 {Kind: EventStart, VideoID: "id", Title: "title with  spaces"},
		"[lvv-done] id\r":                                   {Kind: EventDone, VideoID: "id"},
		"[lvv-progress] id 136 avc1 none downloading 10 NA": {Kind: EventProgress, VideoID: "id", FormatID: "136", VCodec: "avc1", ACodec: "none", Downloaded: 10},
		"[lvv-progress] id 18 avc1 mp4a finished 10 1.5e3":  {Kind: EventProgress, VideoID: "id", FormatID: "18", VCodec: "avc1", ACodec: "mp4a", Downloaded: 10, Total: 1500},
		"[lvv-pp] id finished EmbedThumbnail":               {Kind: EventPostprocess, VideoID: "id", Status: "finished", Step: "EmbedThumbnail"},
		"[download] Downloading item 20 of 20":              {Kind: EventItem, Item: 20, Items: 20},
		"[download] Sleeping 56.11 seconds ...":             {Kind: EventSleep, Seconds: 56.11},
		"[download] Sleeping 3 seconds ...":                 {Kind: EventSleep, Seconds: 3},
	} {
		if got, ok := parseOutputLine(line); !ok || !reflect.DeepEqual(got, want) {
			t.Errorf("parseOutputLine(%q) = %+v, %v; want %+v", line, got, ok, want)
		}
	}
	got, ok := parseOutputLine("[info] 8DXwkC-j8hA: Downloading 1 format(s): 136+251")
	if !ok || got.Kind != EventFormats || got.VideoID != "8DXwkC-j8hA" || !slices.Equal(got.Formats, []string{"136", "251"}) {
		t.Errorf("formats line = %+v, %v", got, ok)
	}
	for _, line := range []string{"", "[lvv-start] ", "[lvv-done] ", "[lvv-progress] id 10", "[lvv-pp] id started",
		"[download] 10%", "[download] Destination: x.mp4", "[info] Writing video metadata as JSON to: x"} {
		if got, ok := parseOutputLine(line); ok {
			t.Errorf("parseOutputLine(%q) = %+v, want no event", line, got)
		}
	}
}

func TestTailFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "marks.txt")
	var mu sync.Mutex
	var got []string
	stop := tailFile(path, 10*time.Millisecond, func(l string) { mu.Lock(); got = append(got, l); mu.Unlock() })
	appendTo := func(s string) {
		f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY|os.O_CREATE, 0o644)
		if err != nil {
			t.Fatal(err)
		}
		f.WriteString(s)
		f.Close()
	}
	appendTo("one\ntw")
	eventually(t, "first line", func() bool { mu.Lock(); defer mu.Unlock(); return len(got) == 1 })
	appendTo("o\nthree")
	eventually(t, "second line", func() bool { mu.Lock(); defer mu.Unlock(); return len(got) == 2 })
	stop()
	if !slices.Equal(got, []string{"one", "two", "three"}) {
		t.Errorf("lines = %q", got)
	}
}

func TestRunKillsProcessTree(t *testing.T) {
	y := fakeYtDlp(t, "spawn")
	ctx, cancel := context.WithCancel(context.Background())
	pids := make(chan int, 1)
	errc := make(chan error, 1)
	cmd := exec.Command(y.Exe)
	cmd.Stdout = &lineWriter{fn: func(line string) {
		if pid, err := strconv.Atoi(strings.TrimSpace(line)); err == nil {
			pids <- pid
		}
	}}
	go func() { errc <- run(ctx, cmd) }()
	var child int
	select {
	case child = <-pids:
	case <-time.After(20 * time.Second):
		t.Fatal("child never started")
	}
	if !processAlive(t, child) {
		t.Fatal("child not running before cancel")
	}
	cancel()
	select {
	case err := <-errc:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("run = %v, want context.Canceled", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("run did not return after cancel")
	}
	deadline := time.Now().Add(5 * time.Second)
	for processAlive(t, child) {
		if time.Now().After(deadline) {
			t.Fatal("the child process survived the cancel")
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func TestFlatPlaylistErrors(t *testing.T) {
	_, err := fakeYtDlp(t, "fail").FlatPlaylist(context.Background(), testURL, t.TempDir())
	if err == nil || err.Error() != "yt-dlp: [youtube:tab] PLx: The playlist does not exist." {
		t.Errorf("fail: err = %v", err)
	}
	_, err = fakeYtDlp(t, "fail-silent").FlatPlaylist(context.Background(), testURL, t.TempDir())
	if err == nil || !strings.HasPrefix(err.Error(), "yt-dlp: exit status 2") {
		t.Errorf("fail-silent: err = %v", err)
	}
}

func TestFlatPlaylistCancel(t *testing.T) {
	y := fakeYtDlp(t, "hang")
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := y.FlatPlaylist(ctx, testURL, t.TempDir())
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("err = %v, want DeadlineExceeded", err)
	}
	if d := time.Since(start); d > 10*time.Second {
		t.Errorf("cancel took %v", d)
	}
}

func TestResolveExe(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "yt-dlp.exe")
	tree(t, dir, map[string]string{"yt-dlp.exe": ""})
	if got, err := ResolveExe(exe); err != nil || got != exe {
		t.Errorf("ResolveExe(file) = %q, %v", got, err)
	}
	for _, bad := range []string{filepath.Join(dir, "missing.exe"), dir} {
		if _, err := ResolveExe(bad); !errors.Is(err, ErrYtDlpNotFound) {
			t.Errorf("ResolveExe(%q) = %v, want ErrYtDlpNotFound", bad, err)
		}
	}
	t.Setenv("PATH", dir)
	t.Setenv("PATHEXT", ".EXE")
	if got, err := ResolveExe(""); err != nil || !samePath(got, exe) {
		t.Errorf("ResolveExe from PATH = %q, %v", got, err)
	}
	t.Setenv("PATH", t.TempDir())
	if _, err := ResolveExe(""); !errors.Is(err, ErrYtDlpNotFound) {
		t.Errorf("ResolveExe without yt-dlp on PATH = %v", err)
	}
}

func TestLastError(t *testing.T) {
	for in, want := range map[string]string{
		"":                                      "",
		"WARNING: x\r\nERROR: boom\r\nmore\r\n": "boom",
		"line one\nline two\n\n":                "line two",
		"ERROR: first\nERROR: second\n":         "second",
		"[youtube:tab] PL: Downloading webpage\n": "[youtube:tab] PL: Downloading webpage",
	} {
		if got := lastError(in); got != want {
			t.Errorf("lastError(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestTailBuffer(t *testing.T) {
	b := &tailBuffer{max: 5}
	for _, s := range []string{"ab", "cdef", "gh"} {
		if n, err := b.Write([]byte(s)); n != len(s) || err != nil {
			t.Fatalf("Write = %d, %v", n, err)
		}
	}
	if got := b.String(); got != "defgh" {
		t.Errorf("tail = %q, want defgh", got)
	}
}
