package downloads

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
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
		Args             []string `json:"args"`
		Dir              string   `json:"dir"`
		PythonIOEncoding string   `json:"pythonioencoding"`
	}
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatalf("output %q: %v", out, err)
	}
	want := []string{"--flat-playlist", "--dump-single-json", "--no-download-archive", testURL}
	if !slices.Equal(got.Args, want) {
		t.Errorf("args = %q, want %q", got.Args, want)
	}
	wantDir, _ := filepath.EvalSymlinks(dir)
	gotDir, _ := filepath.EvalSymlinks(got.Dir)
	if !samePath(gotDir, wantDir) {
		t.Errorf("working dir = %q, want %q", got.Dir, dir)
	}
	if got.PythonIOEncoding != "utf-8" {
		t.Errorf("PYTHONIOENCODING = %q", got.PythonIOEncoding)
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
