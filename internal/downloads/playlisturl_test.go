package downloads

import (
	"errors"
	"testing"
)

func TestParsePlaylistURL(t *testing.T) {
	const id = "PLGV5ttBCUy7m8UFy0FR26JQSc9yI5HwcX"
	canonical := "https://www.youtube.com/playlist?list=" + id
	for _, raw := range []string{
		canonical,
		"  " + canonical + "\n",
		"http://youtube.com/playlist?list=" + id,
		"https://m.youtube.com/playlist?list=" + id + "&si=abc",
		"https://music.youtube.com/playlist?list=" + id,
		"https://www.youtube.com/watch?v=dQw4w9WgXcQ&list=" + id + "&index=3",
		"https://WWW.YouTube.com/playlist?list=" + id,
	} {
		gotID, gotURL, err := ParsePlaylistURL(raw)
		if err != nil || gotID != id || gotURL != canonical {
			t.Errorf("ParsePlaylistURL(%q) = %q, %q, %v; want %q, %q", raw, gotID, gotURL, err, id, canonical)
		}
	}
	for _, raw := range []string{
		"",
		"PLGV5ttBCUy7m8UFy0FR26JQSc9yI5HwcX",
		"https://www.youtube.com/watch?v=dQw4w9WgXcQ",
		"https://www.youtube.com/playlist?list=",
		"https://www.youtube.com/playlist?list=bad%20id",
		"https://www.youtube.com/watch?v=dQw4w9WgXcQ&list=RDdQw4w9WgXcQ", // mix
		"https://evil.example/playlist?list=" + id,
		"https://youtube.com.evil.example/playlist?list=" + id,
		"ftp://www.youtube.com/playlist?list=" + id,
		"://bad",
	} {
		if _, _, err := ParsePlaylistURL(raw); !errors.Is(err, ErrNotPlaylistURL) {
			t.Errorf("ParsePlaylistURL(%q) error = %v, want ErrNotPlaylistURL", raw, err)
		}
	}
}
