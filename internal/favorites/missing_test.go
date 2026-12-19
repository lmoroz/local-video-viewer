package favorites

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestMissing(t *testing.T) {
	lib := t.TempDir()
	present := testVideo(lib, "PL", "present")
	deleted := testVideo(lib, "PL", "deleted")
	folder := testVideo(lib, "PL", "folder") // its "file" is a folder
	gone := testVideo(filepath.Join(t.TempDir(), "unplugged"), "PL", "gone")
	for _, p := range []string{present.Path, deleted.Path} {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Remove(deleted.Path); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(folder.Path, 0o755); err != nil {
		t.Fatal(err)
	}

	s, _ := openStore(t)
	for _, v := range []Video{present, deleted, folder, gone} {
		if _, err := s.SetStarred(v, true); err != nil {
			t.Fatal(err)
		}
	}
	got, err := Missing(context.Background(), s.List())
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(got)
	want := []string{Key(lib, "PL", "deleted"), Key(lib, "PL", "folder"), Key(gone.Dir, "PL", "gone")}
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("Missing = %q, want %q", got, want)
	}

	if got, err := Missing(context.Background(), nil); err != nil || got == nil || len(got) != 0 {
		t.Errorf("Missing(nil) = %#v, %v; want an empty non-nil list", got, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Missing(ctx, s.List()); !errors.Is(err, context.Canceled) {
		t.Errorf("Missing with a cancelled context: err = %v", err)
	}
}
