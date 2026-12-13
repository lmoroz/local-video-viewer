// Package downloads keeps yt-dlp playlists of the library up to date:
// subscriptions (playlist URL + the folder yt-dlp runs in), their settings and
// the check that finds videos not downloaded yet.
package downloads

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

// ErrNotPlaylistURL is returned for a URL that is not a YouTube playlist.
var ErrNotPlaylistURL = errors.New("not a YouTube playlist URL")

var playlistIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{2,64}$`)

var youtubeHosts = map[string]bool{
	"youtube.com":       true,
	"www.youtube.com":   true,
	"m.youtube.com":     true,
	"music.youtube.com": true,
}

// ParsePlaylistURL extracts the playlist ID from a YouTube URL carrying a
// list= parameter (a playlist page or a video watched inside a playlist) and
// returns the canonical playlist page URL.
//
// Mixes (IDs starting with "RD") are rejected: YouTube generates them per
// viewer and they have no stable content to keep up to date.
func ParsePlaylistURL(raw string) (id, canonical string, err error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return "", "", fmt.Errorf("%w: %v", ErrNotPlaylistURL, err)
	}
	if (u.Scheme != "https" && u.Scheme != "http") || !youtubeHosts[strings.ToLower(u.Hostname())] {
		return "", "", fmt.Errorf("%w: %q", ErrNotPlaylistURL, raw)
	}
	id = u.Query().Get("list")
	if !playlistIDPattern.MatchString(id) || strings.HasPrefix(id, "RD") {
		return "", "", fmt.Errorf("%w: %q", ErrNotPlaylistURL, raw)
	}
	return id, PlaylistURL(id), nil
}

// PlaylistURL is the canonical page URL of the playlist with the given ID.
func PlaylistURL(id string) string {
	return "https://www.youtube.com/playlist?list=" + url.QueryEscape(id)
}
