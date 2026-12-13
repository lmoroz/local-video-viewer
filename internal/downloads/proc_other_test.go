//go:build !windows

package downloads

import "testing"

// Killing the whole tree is Windows-only (job objects).
func processAlive(t *testing.T, _ int) bool {
	t.Skip("process tree kill is implemented for Windows only")
	return false
}
