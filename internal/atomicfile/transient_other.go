//go:build !windows

package atomicfile

// isTransient: a rename over an open file succeeds outside Windows.
func isTransient(error) bool { return false }
