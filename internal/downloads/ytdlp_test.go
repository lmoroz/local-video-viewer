package downloads

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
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
	want := []DownloadEvent{
		{Kind: EventStart, VideoID: "v1", Title: "Новое видео [часть 1]"},
		{Kind: EventProgress, VideoID: "v1", Downloaded: 1024, Total: 4096},
		{Kind: EventProgress, VideoID: "v1"},
		{Kind: EventDone, VideoID: "v1"},
		{Kind: EventStart, VideoID: "v2", Title: "Second"},
	}
	var stdout []DownloadEvent
	var stderr []string
	for _, ev := range events {
		if ev.Kind == EventError {
			stderr = append(stderr, ev.Message)
		} else {
			stdout = append(stdout, ev)
		}
	}
	if !slices.Equal(stdout, want) {
		t.Errorf("events = %+v, want %+v", stdout, want)
	}
	if !slices.Equal(stderr, []string{"[youtube] v3: Private video"}) {
		t.Errorf("errors = %q", stderr)
	}
}

func TestDownloadArgs(t *testing.T) {
	// --print implies --simulate: without --no-simulate nothing would be downloaded.
	if !slices.Contains(downloadArgs, "--no-simulate") || !slices.Contains(downloadArgs, "--encoding") {
		t.Errorf("downloadArgs = %q", downloadArgs)
	}
	for _, a := range downloadArgs {
		for _, banned := range []string{"-o", "--output", "--paths", "-P", "--download-archive", "--no-download-archive", "--config-location", "--ignore-config"} {
			if a == banned {
				t.Errorf("downloadArgs override the user's config with %s", a)
			}
		}
	}
}

func TestParseDownloadLine(t *testing.T) {
	for line, want := range map[string]DownloadEvent{
		"[lvv-start] id title with  spaces": {Kind: EventStart, VideoID: "id", Title: "title with  spaces"},
		"[lvv-start] id":                    {Kind: EventStart, VideoID: "id"},
		"[lvv-progress] id 10 NA":           {Kind: EventProgress, VideoID: "id", Downloaded: 10},
		"[lvv-progress] id 10 1.5e3":        {Kind: EventProgress, VideoID: "id", Downloaded: 10, Total: 1500},
		"[lvv-done] id\r":                   {Kind: EventDone, VideoID: "id"},
	} {
		if got, ok := parseDownloadLine(line); !ok || got != want {
			t.Errorf("parseDownloadLine(%q) = %+v, %v; want %+v", line, got, ok, want)
		}
	}
	for _, line := range []string{"", "[lvv-start] ", "[lvv-done] ", "[lvv-progress] id 10", "[download] 10%"} {
		if got, ok := parseDownloadLine(line); ok {
			t.Errorf("parseDownloadLine(%q) = %+v, want no event", line, got)
		}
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
