package atomicfile

import (
	"errors"

	"golang.org/x/sys/windows"
)

// isTransient reports a rename refused because another process has the
// target or the source open without FILE_SHARE_DELETE.
func isTransient(err error) bool {
	return errors.Is(err, windows.ERROR_ACCESS_DENIED) || errors.Is(err, windows.ERROR_SHARING_VIOLATION)
}
