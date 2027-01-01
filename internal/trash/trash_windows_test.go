package trash

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

func newFile(t *testing.T, name string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("trash test"), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func noRetry(t *testing.T) {
	t.Helper()
	old := retryDelays
	retryDelays = nil
	t.Cleanup(func() { retryDelays = old })
}

func TestRecycleMissingFile(t *testing.T) {
	if err := Recycle(filepath.Join(t.TempDir(), "none.mkv")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("err = %v, want fs.ErrNotExist", err)
	}
}

// Windows deletes a file with a path of 260+ characters permanently when asked
// to recycle it: Recycle must leave it alone.
func TestRecycleKeepsFileWithLongPath(t *testing.T) {
	path := newFile(t, filepath.Join(strings.Repeat("d", 120), strings.Repeat("f", 130)+" [id].info.json"))
	if len(path) < 260 {
		t.Fatalf("path has %d characters", len(path))
	}
	if err := Recycle(path); !errors.Is(err, ErrNotRecyclable) {
		t.Fatalf("err = %v, want ErrNotRecyclable", err)
	}
	if !exists(path) {
		t.Fatal("the file is gone")
	}
	if err := Remove(path); err != nil || exists(path) {
		t.Fatalf("Remove: err = %v, still there: %v", err, exists(path))
	}
}

func TestRecycleFileInUse(t *testing.T) {
	noRetry(t)
	path := newFile(t, "locked [id].mkv")
	f, err := os.Open(path) // no FILE_SHARE_DELETE
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := Recycle(path); err == nil || errors.Is(err, ErrNotRecyclable) {
		t.Fatalf("err = %v, want a file in use", err)
	}
	if !exists(path) {
		t.Fatal("the file is gone")
	}
}

func TestRemoveRetriesWhileInUse(t *testing.T) {
	path := newFile(t, "busy.mkv")
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	time.AfterFunc(80*time.Millisecond, func() { f.Close() })
	if err := Remove(path); err != nil {
		t.Fatal(err)
	}
}

// TestLiveRecycle puts two small files into the real Recycle Bin. It is
// skipped unless TRASH_LIVE is set.
func TestLiveRecycle(t *testing.T) {
	if os.Getenv("TRASH_LIVE") == "" {
		t.Skip("TRASH_LIVE not set")
	}
	path := newFile(t, "Видео： тест [abc_-1].mkv")
	if err := Recycle(path); err != nil || exists(path) {
		t.Fatalf("err = %v, still there: %v", err, exists(path))
	}

	// A file open with FILE_SHARE_DELETE (the media server streaming it).
	path = newFile(t, "streamed.mkv")
	name, _ := windows.UTF16PtrFromString(path)
	h, err := windows.CreateFile(name, windows.GENERIC_READ,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatal(err)
	}
	f := os.NewFile(uintptr(h), path)
	defer f.Close()
	if err := Recycle(path); err != nil || exists(path) {
		t.Fatalf("open file: err = %v, still there: %v", err, exists(path))
	}
	if data, err := io.ReadAll(f); err != nil || string(data) != "trash test" {
		t.Fatalf("read after recycling: %q, %v", data, err)
	}
}
