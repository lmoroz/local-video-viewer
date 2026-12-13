package downloads

import (
	"errors"
	"testing"
)

func TestParseSubscriptionURL(t *testing.T) {
	const pl = "PLGV5ttBCUy7m8UFy0FR26JQSc9yI5HwcX"
	plURL := "https://www.youtube.com/playlist?list=" + pl
	alex := "https://www.youtube.com/@thealexlichter/videos"
	for raw, want := range map[string][2]string{
		// YouTube playlists keep the playlist ID as the subscription ID.
		plURL:                                    {pl, plURL},
		"  " + plURL + "\n":                      {pl, plURL},
		"http://youtube.com/playlist?list=" + pl: {pl, plURL},
		"https://m.youtube.com/playlist?list=" + pl + "&si=abc":               {pl, plURL},
		"https://music.youtube.com/playlist?list=" + pl:                       {pl, plURL},
		"https://www.youtube.com/watch?v=dQw4w9WgXcQ&list=" + pl + "&index=3": {pl, plURL},
		"https://WWW.YouTube.com/playlist?list=" + pl:                         {pl, plURL},
		"https://www.youtube.com/@TheAlexLichter/videos":                      {alex, alex},
		"https://www.youtube.com/@TheAlexLichter/videos/":                     {alex, alex},
		"https://www.youtube.com/@TheAlexLichter":                             {alex, alex}, // a channel means its videos
		"https://m.youtube.com/@thealexlichter?si=x":                          {alex, alex},
		"https://www.youtube.com/@shifuio/shorts":                             {"https://www.youtube.com/@shifuio/shorts", "https://www.youtube.com/@shifuio/shorts"},
		"https://www.youtube.com/@x/Streams":                                  {"https://www.youtube.com/@x/streams", "https://www.youtube.com/@x/streams"},
		"https://www.youtube.com/channel/UCVJ5qp8Vw8gXQ9RkuNdYWMw/videos":     {"https://www.youtube.com/channel/UCVJ5qp8Vw8gXQ9RkuNdYWMw/videos", "https://www.youtube.com/channel/UCVJ5qp8Vw8gXQ9RkuNdYWMw/videos"},
		"https://www.youtube.com/channel/UCVJ5qp8Vw8gXQ9RkuNdYWMw":            {"https://www.youtube.com/channel/UCVJ5qp8Vw8gXQ9RkuNdYWMw/videos", "https://www.youtube.com/channel/UCVJ5qp8Vw8gXQ9RkuNdYWMw/videos"},
		"https://www.youtube.com/c/SomeName/podcasts":                         {"https://www.youtube.com/c/SomeName/podcasts", "https://www.youtube.com/c/SomeName/podcasts"},
		// Another site: the URL as given; the ID without the trailing slash.
		"https://rutube.ru/plst/1207331/":           {"https://rutube.ru/plst/1207331", "https://rutube.ru/plst/1207331/"},
		"https://RUTUBE.ru/plst/1207331/#comments":  {"https://rutube.ru/plst/1207331", "https://rutube.ru/plst/1207331/"},
		"https://vimeo.com/showcase/123?share=copy": {"https://vimeo.com/showcase/123?share=copy", "https://vimeo.com/showcase/123?share=copy"},
	} {
		id, canonical, err := ParseSubscriptionURL(raw)
		if err != nil || id != want[0] || canonical != want[1] {
			t.Errorf("ParseSubscriptionURL(%q) = %q, %q, %v; want %q, %q", raw, id, canonical, err, want[0], want[1])
		}
	}
	for _, raw := range []string{
		"",
		pl,
		"https://www.youtube.com/watch?v=dQw4w9WgXcQ", // a single video
		"https://www.youtube.com/playlist?list=",
		"https://www.youtube.com/playlist?list=bad%20id",
		"https://www.youtube.com/watch?v=dQw4w9WgXcQ&list=RDdQw4w9WgXcQ", // mix
		"https://www.youtube.com/@TheAlexLichter/playlists",              // lists playlists, not videos
		"https://www.youtube.com/@TheAlexLichter/videos/extra",
		"https://www.youtube.com/@",
		"https://www.youtube.com/results?search_query=go",
		"ftp://www.youtube.com/playlist?list=" + pl,
		"file:///C:/videos",
		"://bad",
	} {
		if _, _, err := ParseSubscriptionURL(raw); !errors.Is(err, ErrNotPlaylistURL) {
			t.Errorf("ParseSubscriptionURL(%q) error = %v, want ErrNotPlaylistURL", raw, err)
		}
	}
}
