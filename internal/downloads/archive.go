package downloads

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"runtime"
	"strings"
)

// AppendArchive records a video in the yt-dlp download archive at path, which
// is created if needed: yt-dlp passes over the video from then on, in the app
// and in a manual run. A yt-dlp already running has read the archive on its
// start and does not notice.
func AppendArchive(path, extractor, id string) error {
	key := archiveKey(extractor, id)
	return editArchive(path, os.O_RDWR|os.O_CREATE, func(f *os.File, content []byte) error {
		found := false
		archiveLines(content, func(_ int, line string) { found = found || archiveLineKey(line) == key })
		if found {
			return nil
		}
		eol := "\n"
		if runtime.GOOS == "windows" {
			eol = "\r\n" // yt-dlp appends in text mode
		}
		text := key + eol
		if n := len(content); n > 0 && content[n-1] != '\n' {
			text = eol + text // a hand-edited file without a final newline
		}
		_, err := f.WriteAt([]byte(text), int64(len(content)))
		return err
	})
}

// RemoveFromArchive makes yt-dlp download the video again. The line is turned
// into a comment of the same length ("youtube abc" → "#youtubeabc"), which
// matches no video: the file never shrinks or moves, so neither a crash nor a
// yt-dlp appending at the same time can lose the other lines.
func RemoveFromArchive(path, extractor, id string) error {
	key := archiveKey(extractor, id)
	err := editArchive(path, os.O_RDWR, func(f *os.File, content []byte) error {
		var err error
		archiveLines(content, func(offset int, line string) {
			if err != nil || archiveLineKey(line) != key {
				return
			}
			space := strings.IndexAny(line, " \t")
			_, err = f.WriteAt([]byte("#"+line[:space]+line[space+1:]), int64(offset))
		})
		return err
	})
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

// archiveLines calls fn for every line, trimmed, with its offset.
func archiveLines(content []byte, fn func(offset int, line string)) {
	for start := 0; start < len(content); {
		end := len(content)
		if i := bytes.IndexByte(content[start:], '\n'); i >= 0 {
			end = start + i
		}
		raw := string(content[start:end])
		indent := len(raw) - len(strings.TrimLeft(raw, " \t"))
		fn(start+indent, strings.TrimSpace(raw))
		start = end + 1
	}
}

// archiveLineKey is the archiveKey of a line, "" for a line of another form.
func archiveLineKey(line string) string {
	fields := strings.Fields(line)
	if len(fields) != 2 {
		return ""
	}
	return archiveKey(fields[0], fields[1])
}

// editArchive runs fn on the archive and its content under the lock yt-dlp
// takes for every append.
func editArchive(path string, flag int, fn func(f *os.File, content []byte) error) error {
	f, err := os.OpenFile(path, flag, 0o644)
	if err != nil {
		return err // names the file already
	}
	defer f.Close() // releases the lock too
	if err := lockArchive(f); err != nil {
		return fmt.Errorf("lock %s: %w", path, err)
	}
	content, err := io.ReadAll(f)
	if err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	if err := fn(f, content); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return f.Close()
}
