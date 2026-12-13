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

// ErrNotPlaylistURL is returned for a URL that is not something yt-dlp can
// keep up to date as a playlist.
var ErrNotPlaylistURL = errors.New("not a playlist URL")

var playlistIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{2,64}$`)

var youtubeHosts = map[string]bool{
	"youtube.com":       true,
	"www.youtube.com":   true,
	"m.youtube.com":     true,
	"music.youtube.com": true,
}

// Channel tabs that list videos. "playlists" is left out: it lists playlists,
// not videos.
var channelTabs = map[string]bool{"videos": true, "shorts": true, "streams": true, "podcasts": true}

// ParseSubscriptionURL turns a URL into the subscription ID and the URL yt-dlp
// is run on:
//
//   - a YouTube URL with list= (a playlist page or a video watched inside a
//     playlist): the playlist ID and its canonical page URL; mixes ("RD…")
//     are rejected, YouTube generates them per viewer;
//   - a YouTube channel (@handle, /channel/UC…, /c/…, /user/…) with a video
//     tab: the canonical tab URL, which is also the ID (the handle in lower
//     case, YouTube ignores its case); a channel without a tab means its
//     /videos tab, which is what the folder "<channel> - Videos" comes from;
//   - any other YouTube URL (a single video, a search) is rejected;
//   - a URL of another site: the URL itself; the ID is the URL with the host
//     in lower case and without a fragment or a trailing slash. Whether it is
//     a playlist is up to yt-dlp, the check tells.
//
// YouTube playlists keep the ID used before channel tabs were supported, so
// existing subscriptions keep working.
func ParseSubscriptionURL(raw string) (id, canonical string, err error) {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if err != nil {
		return "", "", fmt.Errorf("%w: %v", ErrNotPlaylistURL, err)
	}
	host := strings.ToLower(u.Hostname())
	if (u.Scheme != "https" && u.Scheme != "http") || host == "" {
		return "", "", fmt.Errorf("%w: %q", ErrNotPlaylistURL, raw)
	}
	if !youtubeHosts[host] {
		u.Fragment, u.RawFragment = "", ""
		u.Host = strings.ToLower(u.Host)
		canonical = u.String()
		return strings.TrimSuffix(canonical, "/"), canonical, nil
	}
	if list := u.Query().Get("list"); list != "" {
		if !playlistIDPattern.MatchString(list) || strings.HasPrefix(list, "RD") {
			return "", "", fmt.Errorf("%w: %q", ErrNotPlaylistURL, raw)
		}
		return list, PlaylistURL(list), nil
	}
	if tab, ok := channelTab(u.Path); ok {
		return tab, tab, nil
	}
	return "", "", fmt.Errorf("%w: %q (a YouTube playlist or channel URL is needed)", ErrNotPlaylistURL, raw)
}

// channelTab returns the canonical URL of the channel tab a YouTube path
// points at.
func channelTab(path string) (string, bool) {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	var channel []string
	switch {
	case len(parts) >= 1 && strings.HasPrefix(parts[0], "@") && len(parts[0]) > 1:
		channel, parts = []string{strings.ToLower(parts[0])}, parts[1:]
	case len(parts) >= 2 && (parts[0] == "channel" || parts[0] == "c" || parts[0] == "user") && parts[1] != "":
		channel, parts = parts[:2], parts[2:]
	default:
		return "", false
	}
	tab := "videos"
	switch len(parts) {
	case 0:
	case 1:
		tab = strings.ToLower(parts[0])
		if !channelTabs[tab] {
			return "", false
		}
	default:
		return "", false
	}
	return "https://www.youtube.com/" + strings.Join(channel, "/") + "/" + tab, true
}

// PlaylistURL is the canonical page URL of the YouTube playlist with the given ID.
func PlaylistURL(id string) string {
	return "https://www.youtube.com/playlist?list=" + url.QueryEscape(id)
}
