package downloads

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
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
	case "echo": // prints its arguments and working directory as JSON, fills a --print-to-file file
		wd, _ := os.Getwd()
		_ = json.NewEncoder(os.Stdout).Encode(map[string]any{"args": os.Args[1:], "dir": wd})
		for i, a := range os.Args {
			if a == "--print-to-file" && i+2 < len(os.Args) {
				_ = os.WriteFile(strings.ReplaceAll(os.Args[i+2], "%%", "%"), []byte("Пл#\\001 - a.NA\r\nПл#\\002 - b.NA\r\n"), 0o644)
			}
		}
		os.Exit(0)
	case "download": // what Download asks yt-dlp to print, with noise around it
		fmt.Print("[lvv-start] v1 Новое видео [часть 1]\r\n")
		fmt.Print("[lvv-progress] v1 1024 4096.5\n[lvv-progress] v1 NA NA\n")
		fmt.Print("unrelated line\n[lvv-progress] broken\n")
		fmt.Print("[lvv-done] v1\r\n[lvv-sta")
		fmt.Print("rt] v2 Second\n")
		fmt.Fprint(os.Stderr, "WARNING: slow\nERROR: [youtube] v3: Private video\n")
		os.Exit(1) // yt-dlp exits 1 when any video failed
	case "fail":
		fmt.Fprint(os.Stderr, "[youtube:tab] Downloading webpage\r\nERROR: [youtube:tab] PLx: The playlist does not exist.\r\n")
		os.Exit(1)
	case "fail-silent":
		os.Exit(2)
	case "spawn": // like the PyInstaller bootloader: starts a child at once, then waits
		self, _ := os.Executable()
		child := exec.Command(self)
		child.Env = append(os.Environ(), fakeYtDlpEnv+"=hang")
		if err := child.Start(); err != nil {
			os.Exit(4)
		}
		fmt.Printf("%d\n", child.Process.Pid)
		time.Sleep(time.Minute)
		os.Exit(0)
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
