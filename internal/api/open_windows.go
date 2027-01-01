package api

import (
	"os"
	"strings"

	"golang.org/x/sys/windows"
)

// openShared opens a file for reading and lets others delete or rename it
// meanwhile: os.Open does not share deletion, so a video could not be deleted
// while the player reads it. The open handle keeps working after that.
func openShared(path string) (*os.File, error) {
	name, err := windows.UTF16PtrFromString(extendedPath(path))
	if err != nil {
		return nil, &os.PathError{Op: "open", Path: path, Err: err}
	}
	// FILE_FLAG_BACKUP_SEMANTICS opens folders too, as os.Open does.
	h, err := windows.CreateFile(name, windows.GENERIC_READ,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil,
		windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL|windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return nil, &os.PathError{Op: "open", Path: path, Err: err}
	}
	return os.NewFile(uintptr(h), path), nil
}

// extendedPath gives a long absolute path the \\?\ prefix, as the os package
// does: without it, paths of 260+ characters open only where long paths are
// enabled in the registry.
func extendedPath(path string) string {
	switch {
	case len(path) < 248, strings.HasPrefix(path, `\\?\`):
		return path
	case strings.HasPrefix(path, `\\`):
		return `\\?\UNC\` + path[2:]
	}
	return `\\?\` + path
}
