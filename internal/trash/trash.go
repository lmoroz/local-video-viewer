// Package trash deletes files: to the Windows Recycle Bin or permanently.
package trash

import (
	"errors"
	"io/fs"
	"os"
	"time"
)

// ErrNotRecyclable is returned by Recycle for a file Windows would delete
// permanently: its path has 260 characters or more, its drive has no Recycle
// Bin (a network share), or the bin is off or too small. The file stays.
var ErrNotRecyclable = errors.New("the file cannot be moved to the Recycle Bin")

// retryDelays are the waits before the second, third, ... attempt: another
// program (an antivirus, a thumbnailer, the library scan) may hold the file
// open for a moment. Replaceable in tests.
var retryDelays = []time.Duration{
	50 * time.Millisecond,
	100 * time.Millisecond,
	200 * time.Millisecond,
	400 * time.Millisecond,
}

// Recycle moves the file at path to the Recycle Bin, without any dialog.
func Recycle(path string) error { return retry(func() error { return recycle(path) }) }

// Remove deletes the file at path permanently.
func Remove(path string) error { return retry(func() error { return os.Remove(path) }) }

func retry(fn func() error) error {
	err := fn()
	for _, d := range retryDelays {
		if err == nil || errors.Is(err, ErrNotRecyclable) || errors.Is(err, fs.ErrNotExist) {
			break
		}
		time.Sleep(d)
		err = fn()
	}
	return err
}
