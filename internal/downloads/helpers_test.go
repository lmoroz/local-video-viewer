package downloads

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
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
	case "download", "download-skips":
		if slices.Contains(os.Args, "-v") { // the config probe: yt-dlp -v without a URL
			fakeConfigHeader()
			os.Exit(2)
		}
		// Records the arguments for the test; prints the flat-stage skip
		// line for every id of the match filter, as yt-dlp does.
		_ = os.WriteFile(fakeArgsFile, []byte(strings.Join(os.Args[1:], "\n")), 0o644)
		for i, a := range os.Args {
			if a == "--match-filters" && i+1 < len(os.Args) {
				for _, m := range regexp.MustCompile(`id!='([^']+)'`).FindAllStringSubmatch(os.Args[i+1], -1) {
					fmt.Printf("[download] %s does not pass filter (%s), skipping ..\n", m[1], os.Args[i+1])
				}
			}
		}
		if os.Getenv(fakeYtDlpEnv) == "download-skips" {
			fmt.Fprint(os.Stderr, "ERROR: [youtube] v3: Video unavailable. This video is private\r\n"+
				"WARNING: [youtube] v5: slow\nERROR: [youtube] v5: This live event will begin in 2 days.\n")
			os.Exit(1) // also when the only failures are skipped videos
		}
		fakeDownload()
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

const (
	// fakeConfigEnv picks the config the fake yt-dlp -v reports: "" none,
	// "filter" a portable config with --match-filters, "none" no config lines.
	fakeConfigEnv = "DOWNLOADS_FAKE_YTDLP_CONFIG"
	// fakeArgsFile is where the fake download records its arguments (in its working folder).
	fakeArgsFile = "fake-args.txt"
)

func fakeConfigHeader() {
	switch os.Getenv(fakeConfigEnv) {
	case "none":
		fmt.Fprint(os.Stderr, "Usage: yt-dlp.exe [OPTIONS] URL [URL...]\n")
		return
	case "filter":
		fmt.Fprint(os.Stderr, "[debug] Command-line config: ['-v']\r\n"+
			`[debug] Portable config "C:\\y\\yt-dlp.conf": ['--cookies', 'c.txt', "--match-filter=title!='x'"]`+"\r\n")
	default:
		fmt.Fprint(os.Stderr, "[debug] Command-line config: ['-v', '--no-cookies']\r\n"+
			`[debug] Portable config "C:\\y\\yt-dlp.conf": ['--cookies', 'c.txt', '-o', '%(title)s [%(id)s].%(ext)s']`+"\r\n")
	}
	fmt.Fprint(os.Stderr, "[debug] Encodings: locale cp1251\r\n\r\nyt-dlp.exe: error: You must provide at least one URL.\r\n")
}

// fakeDownload prints yt-dlp's own lines and the progress templates on
// stdout, writes the marks to the --print-to-file file and ends with a
// skipped video and a real failure on stderr.
func fakeDownload() {
	marks := ""
	for i, a := range os.Args {
		if a == "--print-to-file" && i+2 < len(os.Args) {
			marks = strings.ReplaceAll(os.Args[i+2], "%%", "%")
		}
	}
	mark := func(s string) {
		f, _ := os.OpenFile(marks, os.O_APPEND|os.O_WRONLY|os.O_CREATE, 0o644)
		f.WriteString(s)
		f.Close()
	}
	fmt.Print("[youtube:tab] PLx: Downloading webpage\n[download] v0: Old has already been recorded in the archive\n")
	fmt.Print("[download] Downloading item 2 of 3\r\n")
	mark("[lvv-start] v1 Новое видео [часть 1]\n")
	fmt.Print("[info] v1: Downloading 1 format(s): 136+251\n")
	fmt.Print("[download] Sleeping 1.50 seconds ...\n")
	fmt.Print("[lvv-progress] v1 136 avc1.4d401e none downloading 1024 4096.5\n")
	fmt.Print("[lvv-progress] v1 251 none opus finished 10 NA\n")
	fmt.Print("unrelated line\n[lvv-progress] broken\n")
	fmt.Print("[lvv-pp] v1 started Merger\n[Merger] Merging formats into \"x.mkv\"\n")
	mark("[lvv-done] v1\n[lvv-sta")
	mark("rt] v2 Second") // no newline at the end: read when the watch stops
	fmt.Fprint(os.Stderr, "WARNING: slow\nERROR: [youtube] v3: Private video. If the owner of this video has granted you access, please sign in.\n"+
		"ERROR: [youtube] v4: Sign in to confirm you're not a bot\n")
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
