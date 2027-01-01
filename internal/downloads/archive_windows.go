package downloads

import (
	"errors"
	"os"
	"time"

	"golang.org/x/sys/windows"
)

// lockTimeout is how long to wait for yt-dlp, which holds the lock while it
// writes one line. Replaceable in tests.
var lockTimeout = 2 * time.Second

// lockArchive takes the exclusive lock yt-dlp takes (utils.locked_file:
// LockFileEx over the whole file). Closing the file releases it.
func lockArchive(f *os.File) error {
	deadline := time.Now().Add(lockTimeout)
	for {
		err := windows.LockFileEx(windows.Handle(f.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY,
			0, 0xffffffff, 0x7fffffff, new(windows.Overlapped))
		if err == nil || !errors.Is(err, windows.ERROR_LOCK_VIOLATION) || time.Now().After(deadline) {
			return err
		}
		time.Sleep(20 * time.Millisecond)
	}
}
