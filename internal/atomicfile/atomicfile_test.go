package atomicfile

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func readFile(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// noTempFiles fails when a temp file of Write is left in dir.
func noTempFiles(t *testing.T, dir string) {
	t.Helper()
	left, err := filepath.Glob(filepath.Join(dir, ".*.tmp"))
	if err != nil {
		t.Fatal(err)
	}
	if len(left) > 0 {
		t.Fatalf("temp files left: %v", left)
	}
}

func TestWriteCreatesFolderAndFile(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "a", "b")
	file := filepath.Join(dir, "store.json")
	if err := Write(file, []byte("one")); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, file); got != "one" {
		t.Fatalf("content = %q", got)
	}
	noTempFiles(t, dir)
}

func TestWriteReplaces(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "store.json")
	for _, content := range []string{"one", "two"} {
		if err := Write(file, []byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if got := readFile(t, file); got != "two" {
		t.Fatalf("content = %q", got)
	}
	noTempFiles(t, dir)
}

func TestReplaceDoesNotRetryOtherErrors(t *testing.T) {
	dir := t.TempDir()
	start := time.Now()
	err := replace(filepath.Join(dir, "missing.tmp"), filepath.Join(dir, "store.json"))
	if err == nil {
		t.Fatal("no error for a missing source")
	}
	// A retry would wait out the delays (about a second).
	if elapsed := time.Since(start); elapsed > retryDelays[0]+retryDelays[1] {
		t.Fatalf("returned after %v: the error was retried", elapsed)
	}
}

func TestWriteFolderIsAFile(t *testing.T) {
	parent := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(parent, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Write(filepath.Join(parent, "store.json"), []byte("x")); err == nil {
		t.Fatal("no error for a folder that is a file")
	}
}
