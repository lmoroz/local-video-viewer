package downloads

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func archiveEOL() string {
	if runtime.GOOS == "windows" {
		return "\r\n"
	}
	return "\n"
}

func TestAppendArchive(t *testing.T) {
	eol := archiveEOL()
	for name, tc := range map[string]struct{ before, want string }{
		"new file":         {"", "youtube abc" + eol},
		"appended":         {"youtube x\r\n", "youtube x\r\nyoutube abc" + eol},
		"no final newline": {"youtube x", "youtube x" + eol + "youtube abc" + eol},
		"already there":    {"youtube abc\r\nyoutube x\r\n", "youtube abc\r\nyoutube x\r\n"},
		"other case of ID": {"youtube ABC\n", "youtube ABC\nyoutube abc" + eol},
		"other extractor":  {"rutube abc\n", "rutube abc\nyoutube abc" + eol},
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), ArchiveFileName)
			if tc.before != "" {
				if err := os.WriteFile(path, []byte(tc.before), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if err := AppendArchive(path, "Youtube", "abc"); err != nil {
				t.Fatal(err)
			}
			if got, _ := os.ReadFile(path); string(got) != tc.want {
				t.Errorf("archive = %q, want %q", got, tc.want)
			}
			a, err := ReadArchive(path)
			if err != nil || !a.Has("Youtube", "abc") {
				t.Errorf("Has = false, err %v", err)
			}
		})
	}
}

func TestRemoveFromArchive(t *testing.T) {
	path := filepath.Join(t.TempDir(), ArchiveFileName)
	if err := RemoveFromArchive(path, "youtube", "abc"); err != nil {
		t.Fatalf("no archive: %v", err)
	}
	if _, err := os.Stat(path); err == nil {
		t.Fatal("an archive was created")
	}
	before := "youtube x\r\nyoutube abc\r\nyoutube abcd\r\n  youtube  abc \r\nrutube abc"
	if err := os.WriteFile(path, []byte(before), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := RemoveFromArchive(path, "Youtube", "abc"); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(path)
	if want := "youtube x\r\n#youtubeabc\r\nyoutube abcd\r\n  #youtube abc \r\nrutube abc"; string(got) != want {
		t.Errorf("archive = %q\nwant      %q", got, want)
	}
	a, _ := ReadArchive(path)
	if a.Has("youtube", "abc") || !a.Has("youtube", "x") || !a.Has("youtube", "abcd") || !a.Has("rutube", "abc") {
		t.Errorf("archive = %v", a)
	}
	// Downloaded again later: a new line.
	if err := AppendArchive(path, "youtube", "abc"); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(path); !strings.HasSuffix(string(got), "rutube abc"+archiveEOL()+"youtube abc"+archiveEOL()) {
		t.Errorf("archive = %q", got)
	}
}
