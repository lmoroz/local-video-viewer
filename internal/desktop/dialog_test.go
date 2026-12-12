package desktop

import (
	"os"
	"path/filepath"
	"testing"
)

func TestExistingDir(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "video.mp4")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	if got := existingDir(dir); got != dir {
		t.Errorf("existingDir(%q) = %q, want the folder itself", dir, got)
	}
	for _, path := range []string{"", file, filepath.Join(dir, "missing")} {
		if got := existingDir(path); got != "" {
			t.Errorf("existingDir(%q) = %q, want \"\"", path, got)
		}
	}
}
