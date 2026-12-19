// Package atomicfile replaces a file atomically: the new content goes to a
// temp file in the same folder, which is then renamed over the target, so a
// reader sees either the old or the new content, never a partial one.
package atomicfile

import (
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// retryDelays are the waits before the second, third, ... replace attempt:
// ten attempts within about a second. Replaceable in tests.
var retryDelays = []time.Duration{
	10 * time.Millisecond,
	20 * time.Millisecond,
	40 * time.Millisecond,
	80 * time.Millisecond,
	120 * time.Millisecond,
	150 * time.Millisecond,
	150 * time.Millisecond,
	200 * time.Millisecond,
	200 * time.Millisecond,
}

// Write replaces file with raw, creating its folder if needed.
//
// On Windows the rename fails while another process holds the target (or the
// fresh temp file) open without FILE_SHARE_DELETE, as an antivirus or the
// search indexer does for a moment after every write: ERROR_ACCESS_DENIED or
// ERROR_SHARING_VIOLATION. Such a failure is retried with a short backoff,
// for about a second; any other failure is returned at once.
func Write(file string, raw []byte) error {
	dir := filepath.Dir(file)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(file)+"-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // no-op after a successful rename
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return fmt.Errorf("write: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("write: %w", err)
	}
	if err := replace(tmp.Name(), file); err != nil {
		return fmt.Errorf("replace: %w", err)
	}
	return nil
}

func replace(from, to string) error {
	err := os.Rename(from, to)
	for i := 0; err != nil && isTransient(err) && i < len(retryDelays); i++ {
		time.Sleep(retryDelays[i])
		err = os.Rename(from, to)
	}
	if err != nil && isTransient(err) {
		return fmt.Errorf("%w (gave up after %d attempts)", err, len(retryDelays)+1)
	}
	return err
}
