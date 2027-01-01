//go:build !windows

package downloads

import "os"

// lockArchive: the app runs on Windows only.
func lockArchive(*os.File) error { return nil }
