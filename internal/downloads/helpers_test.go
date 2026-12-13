package downloads

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fakeYtDlpEnv makes the test binary act as yt-dlp (see TestMain).
const fakeYtDlpEnv = "DOWNLOADS_FAKE_YTDLP"

// TestMain lets the test binary stand in for yt-dlp: with fakeYtDlpEnv set it
// runs before the testing flags are parsed and behaves as the mode says.
func TestMain(m *testing.M) {
	switch os.Getenv(fakeYtDlpEnv) {
	case "":
		os.Exit(m.Run())
	case "echo": // prints its arguments, working directory and encoding env as JSON
		wd, _ := os.Getwd()
		_ = json.NewEncoder(os.Stdout).Encode(map[string]any{
			"args": os.Args[1:], "dir": wd, "pythonioencoding": os.Getenv("PYTHONIOENCODING"),
		})
		os.Exit(0)
	case "fail":
		fmt.Fprint(os.Stderr, "[youtube:tab] Downloading webpage\r\nERROR: [youtube:tab] PLx: The playlist does not exist.\r\n")
		os.Exit(1)
	case "fail-silent":
		os.Exit(2)
	case "hang":
		time.Sleep(time.Minute)
		os.Exit(0)
	}
	os.Exit(3)
}

// tree creates files (relative path -> content) under root.
func tree(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for rel, content := range files {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// playlistInfo is the "000 - *.info.json" yt-dlp writes for a playlist.
func playlistInfo(id, title string) string {
	raw, _ := json.Marshal(map[string]string{
		"_type": "playlist", "id": id, "title": title,
		"webpage_url": "https://www.youtube.com/playlist?list=" + id,
	})
	return string(raw)
}

func openStore(t *testing.T) (*Store, string) {
	t.Helper()
	file := filepath.Join(t.TempDir(), StoreFileName)
	s, err := OpenStore(file, nil)
	if err != nil {
		t.Fatal(err)
	}
	return s, file
}

func ids(entries []Entry) string {
	out := make([]string, len(entries))
	for i, e := range entries {
		out[i] = fmt.Sprintf("%s@%d", e.ID, e.Index)
	}
	return strings.Join(out, ",")
}
