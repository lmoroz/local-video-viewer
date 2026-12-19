package atomicfile

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// hold opens path the way an antivirus or the search indexer does: shared for
// reading and writing, not for deletion, so the file cannot be replaced.
func hold(t *testing.T, path string) windows.Handle {
	t.Helper()
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	h, err := windows.CreateFile(name, windows.GENERIC_READ, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func TestRenameOverHeldFileIsRefused(t *testing.T) {
	// The premise of the retry: without it the replace fails at once.
	dir := t.TempDir()
	file := filepath.Join(dir, "store.json")
	other := filepath.Join(dir, "new.json")
	for _, p := range []string{file, other} {
		if err := os.WriteFile(p, []byte(p), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	h := hold(t, file)
	defer windows.CloseHandle(h)
	err := os.Rename(other, file)
	if !isTransient(err) {
		t.Fatalf("rename over a held file: err = %v, want ERROR_ACCESS_DENIED or ERROR_SHARING_VIOLATION", err)
	}
}

func TestWriteWaitsForHeldFile(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "store.json")
	if err := Write(file, []byte("old")); err != nil {
		t.Fatal(err)
	}
	h := hold(t, file)
	const heldFor = 150 * time.Millisecond
	released := make(chan struct{})
	go func() {
		time.Sleep(heldFor)
		windows.CloseHandle(h)
		close(released)
	}()
	start := time.Now()
	err := Write(file, []byte("new"))
	elapsed := time.Since(start)
	<-released
	if err != nil {
		t.Fatalf("write once the file is released: %v", err)
	}
	if elapsed < heldFor {
		t.Fatalf("write returned after %v, before the file was released (%v)", elapsed, heldFor)
	}
	if got := readFile(t, file); got != "new" {
		t.Fatalf("content = %q, want new", got)
	}
	noTempFiles(t, dir)
}

func TestWriteGivesUpAfterTheBound(t *testing.T) {
	saved := retryDelays
	retryDelays = []time.Duration{5 * time.Millisecond, 5 * time.Millisecond, 5 * time.Millisecond}
	defer func() { retryDelays = saved }()

	dir := t.TempDir()
	file := filepath.Join(dir, "store.json")
	if err := Write(file, []byte("old")); err != nil {
		t.Fatal(err)
	}
	h := hold(t, file)
	defer windows.CloseHandle(h)
	start := time.Now()
	err := Write(file, []byte("new"))
	elapsed := time.Since(start)
	if err == nil {
		t.Fatal("write over a file held for good succeeded")
	}
	if !errors.Is(err, windows.ERROR_ACCESS_DENIED) && !errors.Is(err, windows.ERROR_SHARING_VIOLATION) {
		t.Fatalf("err = %v, want the rename error", err)
	}
	if !strings.Contains(err.Error(), "gave up after 4 attempts") {
		t.Fatalf("err = %v, want the attempt count", err)
	}
	if elapsed < 15*time.Millisecond || elapsed > time.Second {
		t.Fatalf("gave up after %v, want the three short delays", elapsed)
	}
	windows.CloseHandle(h)
	if got := readFile(t, file); got != "old" {
		t.Fatalf("content = %q, want the old content kept", got)
	}
	noTempFiles(t, dir)
}

func TestDefaultBound(t *testing.T) {
	var total time.Duration
	for _, d := range retryDelays {
		total += d
	}
	if n := len(retryDelays) + 1; n != 10 || total < 900*time.Millisecond || total > 1100*time.Millisecond {
		t.Fatalf("%d attempts within %v, want 10 within about a second", n, total)
	}
}

func TestIsTransient(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want bool
	}{
		{&os.LinkError{Op: "rename", Err: windows.ERROR_ACCESS_DENIED}, true},
		{&os.LinkError{Op: "rename", Err: windows.ERROR_SHARING_VIOLATION}, true},
		{&os.LinkError{Op: "rename", Err: windows.ERROR_FILE_NOT_FOUND}, false},
		{&os.LinkError{Op: "rename", Err: windows.ERROR_PATH_NOT_FOUND}, false},
	} {
		if got := isTransient(tc.err); got != tc.want {
			t.Errorf("isTransient(%v) = %v, want %v", tc.err, got, tc.want)
		}
	}
}
