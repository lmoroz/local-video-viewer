package downloads

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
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
// picked up by yt-dlp itself (portable configuration) and is never overridden
// except where noted.
type YtDlp struct {
	Exe string
}

// FlatPlaylist implements Runner.
//
// --no-download-archive matters: with the config's archive in the working
// directory, yt-dlp drops downloaded videos from the flat listing, so the
// playlist would look empty (measured: 0 of 130 entries).
func (y YtDlp) FlatPlaylist(ctx context.Context, url, dir string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, y.Exe, "--flat-playlist", "--dump-single-json", "--no-download-archive", url)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "PYTHONIOENCODING=utf-8")
	cmd.WaitDelay = 3 * time.Second
	hideWindow(cmd)
	var stdout bytes.Buffer
	stderr := &tailBuffer{max: 8 << 10}
	cmd.Stdout, cmd.Stderr = &stdout, stderr
	if err := cmd.Run(); err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, ctxErr
		}
		if msg := lastError(stderr.String()); msg != "" {
			return nil, fmt.Errorf("yt-dlp: %s", msg)
		}
		return nil, fmt.Errorf("yt-dlp: %w", err)
	}
	return stdout.Bytes(), nil
}

// lastError picks the most useful line of yt-dlp's stderr: the last "ERROR:"
// line, else the last non-empty one.
func lastError(stderr string) string {
	lines := strings.Split(strings.ReplaceAll(stderr, "\r\n", "\n"), "\n")
	last := ""
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimSpace(lines[i])
		if line == "" {
			continue
		}
		if after, ok := strings.CutPrefix(line, "ERROR: "); ok {
			return after
		}
		if last == "" {
			last = line
		}
	}
	return last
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
