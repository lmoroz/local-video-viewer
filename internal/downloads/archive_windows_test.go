package downloads

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// yt-dlp holds the same lock while it appends a line.
func TestAppendArchiveWaitsForLock(t *testing.T) {
	path := filepath.Join(t.TempDir(), ArchiveFileName)
	other, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	if err := lockArchive(other); err != nil {
		t.Fatal(err)
	}
	time.AfterFunc(100*time.Millisecond, func() {
		_, _ = other.WriteString("youtube x\r\n")
		_ = other.Close()
	})
	if err := AppendArchive(path, "youtube", "abc"); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(path); string(got) != "youtube x\r\nyoutube abc\r\n" {
		t.Errorf("archive = %q", got)
	}
}

func TestAppendArchiveLockTimeout(t *testing.T) {
	old := lockTimeout
	lockTimeout = 50 * time.Millisecond
	t.Cleanup(func() { lockTimeout = old })
	path := filepath.Join(t.TempDir(), ArchiveFileName)
	other, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	if err := lockArchive(other); err != nil {
		t.Fatal(err)
	}
	if err := AppendArchive(path, "youtube", "abc"); err == nil {
		t.Fatal("no error while the archive is locked")
	}
}
