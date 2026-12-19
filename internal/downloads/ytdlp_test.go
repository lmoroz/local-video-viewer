package downloads

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeYtDlp returns a YtDlp running the test binary in the given TestMain mode.
func fakeYtDlp(t *testing.T, mode string) YtDlp {
	t.Helper()
	t.Setenv(fakeYtDlpEnv, mode)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return YtDlp{Exe: exe}
}

func TestFlatPlaylistCommand(t *testing.T) {
	dir := t.TempDir()
	out, err := fakeYtDlp(t, "echo").FlatPlaylist(context.Background(), testURL, dir)
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Args []string `json:"args"`
		Dir  string   `json:"dir"`
	}
	if err := json.Unmarshal(out.JSON, &got); err != nil {
		t.Fatalf("output %q: %v", out.JSON, err)
	}
	if len(got.Args) != 9 {
		t.Fatalf("args = %q", got.Args)
	}
	want := []string{"--encoding", "utf-8", "--flat-playlist", "--dump-single-json", "--no-download-archive", "--print-to-file", "%(filename)s"}
	if !slices.Equal(got.Args[:7], want) || got.Args[8] != testURL {
		t.Errorf("args = %q, want %q + <file> + url", got.Args, want)
	}
	if _, err := os.Stat(strings.ReplaceAll(got.Args[7], "%%", "%")); !os.IsNotExist(err) {
		t.Errorf("file names file %s left behind (%v)", got.Args[7], err)
	}
	wantDir, _ := filepath.EvalSymlinks(dir)
	gotDir, _ := filepath.EvalSymlinks(got.Dir)
	if !samePath(gotDir, wantDir) {
		t.Errorf("working dir = %q, want %q", got.Dir, dir)
	}
	if !slices.Equal(out.Filenames, []string{"Пл#\\001 - a.NA", "Пл#\\002 - b.NA"}) {
		t.Errorf("file names = %q", out.Filenames)
	}
}

func TestDownload(t *testing.T) {
	var events []DownloadEvent
	err := fakeYtDlp(t, "download").Download(context.Background(), testURL, t.TempDir(), nil, func(ev DownloadEvent) {
		events = append(events, ev)
	})
	// The failure is the last real error, not the skipped video.
	if err == nil || err.Error() != "yt-dlp: [youtube] v4: Sign in to confirm you're not a bot" {
		t.Errorf("err = %v", err)
	}
	// stdout, stderr and the marks file are read separately: compare per source.
	byKind := map[EventKind][]DownloadEvent{}
	for _, ev := range events {
		byKind[ev.Kind] = append(byKind[ev.Kind], ev)
	}
	check := func(kind EventKind, want ...DownloadEvent) {
		t.Helper()
		got := byKind[kind]
		if len(got) != len(want) {
			t.Errorf("%s events = %+v, want %+v", kind, got, want)
			return
		}
		for i := range want {
			want[i].Kind = kind
			if !reflect.DeepEqual(got[i], want[i]) {
				t.Errorf("%s event %d = %+v, want %+v", kind, i, got[i], want[i])
			}
		}
	}
	check(EventItem, DownloadEvent{Item: 2, Items: 3})
	check(EventStart, DownloadEvent{VideoID: "v1", Title: "Новое видео [часть 1]"}, DownloadEvent{VideoID: "v2", Title: "Second"})
	check(EventFormats, DownloadEvent{VideoID: "v1", Formats: []string{"136", "251"}})
	check(EventSleep, DownloadEvent{Seconds: 1.5})
	check(EventProgress,
		DownloadEvent{VideoID: "v1", FormatID: "136", VCodec: "avc1.4d401e", ACodec: "none", Downloaded: 1024, Total: 4096},
		DownloadEvent{VideoID: "v1", FormatID: "251", VCodec: "none", ACodec: "opus", Downloaded: 10})
	check(EventPostprocess, DownloadEvent{VideoID: "v1", Status: "started", Step: "Merger"})
	check(EventDone, DownloadEvent{VideoID: "v1"})
	check(EventSkip, DownloadEvent{VideoID: "v3", Reason: SkipPrivate,
		Message: "[youtube] v3: Private video. If the owner of this video has granted you access, please sign in."})
	check(EventError, DownloadEvent{Message: "[youtube] v4: Sign in to confirm you're not a bot"})
}

// TestDownloadOnlySkips: yt-dlp exits 1 when the only failures are videos
// nobody can download, and the download is not failed then. The unavailable
// videos of the check are skipped by an id filter before any request.
func TestDownloadOnlySkips(t *testing.T) {
	dir := t.TempDir()
	var events []DownloadEvent
	err := fakeYtDlp(t, "download-skips").Download(context.Background(), testURL, dir, []string{"p1", "-d2"}, func(ev DownloadEvent) {
		events = append(events, ev)
	})
	if err != nil {
		t.Errorf("err = %v, want nil", err)
	}
	want := []DownloadEvent{
		{Kind: EventSkip, VideoID: "p1", Reason: SkipUnavailable},
		{Kind: EventSkip, VideoID: "-d2", Reason: SkipUnavailable},
		{Kind: EventSkip, VideoID: "v3", Reason: SkipPrivate, Message: "[youtube] v3: Video unavailable. This video is private"},
		{Kind: EventSkip, VideoID: "v5", Reason: SkipUpcoming, Message: "[youtube] v5: This live event will begin in 2 days."},
	}
	// stdout (the filter skips) and stderr (the errors) are read separately.
	slices.SortStableFunc(events, func(a, b DownloadEvent) int { return strings.Compare(a.Message, b.Message) })
	if !reflect.DeepEqual(events, want) {
		t.Errorf("events = %+v\nwant %+v", events, want)
	}
	args := readFakeArgs(t, dir)
	if i := slices.Index(args, "--match-filters"); i < 0 || args[i+1] != "id!='p1' & id!='-d2'" || args[len(args)-1] != testURL {
		t.Errorf("args = %q", args)
	}
}

// TestDownloadKeepsUserMatchFilter: yt-dlp ORs every --match-filters, so none
// is added when the user's config has one (or the config is unknown).
func TestDownloadKeepsUserMatchFilter(t *testing.T) {
	for _, config := range []string{"filter", "none"} {
		t.Run(config, func(t *testing.T) {
			t.Setenv(fakeConfigEnv, config)
			dir := t.TempDir()
			var skips []DownloadEvent
			err := fakeYtDlp(t, "download-skips").Download(context.Background(), testURL, dir, []string{"p1"}, func(ev DownloadEvent) {
				if ev.Kind == EventSkip {
					skips = append(skips, ev)
				}
			})
			if err != nil {
				t.Errorf("err = %v", err)
			}
			if args := readFakeArgs(t, dir); slices.Contains(args, "--match-filters") {
				t.Errorf("match filter added: %q", args)
			}
			if len(skips) != 2 { // the two error lines
				t.Errorf("skips = %+v", skips)
			}
		})
	}
}

func readFakeArgs(t *testing.T, dir string) []string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, fakeArgsFile))
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(string(raw), "\n")
}

func TestErrorEvent(t *testing.T) {
	// Real lines of yt-dlp 2026.12 (#57) and other YouTube messages.
	for msg, reason := range map[string]string{
		"[youtube] l06M-dsQf3Q: Private video. If the owner of this video has granted you access, please sign in. Use --cookies-from-browser or --cookies for the authentication.": SkipPrivate,
		"[youtube] flAvh1o-s5E: Video unavailable. This video is private":                                                                                         SkipPrivate,
		"[youtube] TN7s1q3L-S0: Video unavailable. It was removed following a copyright removal request by WMG":                                                   SkipRemoved,
		"[youtube] FnG_RvJmefo: Video unavailable. This video is no longer available because the YouTube account associated with this video has been terminated.": SkipRemoved,
		"[youtube] abc: Video unavailable. This video has been removed by the uploader":                                                                           SkipRemoved,
		"[youtube] abc: This video has been removed for violating YouTube's Terms of Service":                                                                     SkipRemoved,
		"[youtube] abc: Video unavailable":                             SkipRemoved,
		"[youtube] CkgYbtpew7E: This live event will begin in 2 days.": SkipUpcoming,
		"[youtube] abc: Premieres in 5 hours":                          SkipUpcoming,
		"[youtube] abc: Premiere will begin shortly":                   SkipUpcoming,
		"[youtube] ZRmUYhtNk6Q: This video is available to this channel's members on level: LTT Members Plus (or any higher level). Join this channel to get access to members-only content and other exclusive perks.": SkipMembersOnly,
		"[youtube] abc: Join this channel to get access to members-only content like this video, and other exclusive perks.":                                                                                            SkipMembersOnly,
	} {
		ev := errorEvent(msg)
		if ev.Kind != EventSkip || ev.Reason != reason || ev.Message != msg || ev.VideoID == "" || strings.Contains(ev.VideoID, ":") {
			t.Errorf("errorEvent(%q) = %+v, want a %s skip", msg, ev, reason)
		}
	}
	for _, msg := range []string{
		"[youtube] abc: Video unavailable. The uploader has not made this video available in your country",
		"[youtube] abc: The uploader has not made this video available in your country. This video is available in US.",
		"[youtube] abc: Sign in to confirm your age. This video may be inappropriate for some users.",
		"[youtube] abc: Sign in to confirm you’re not a bot. Use --cookies-from-browser or --cookies for the authentication.",
		"[youtube] abc: Requested format is not available. Use --list-formats for a list of available formats",
		"[youtube:tab] PLx: The playlist does not exist.",
		"Postprocessing: Conversion failed!",
		"expected string or bytes-like object, got 'NoneType'",
		"Private video", // no "[extractor] id:" prefix: not about one video
	} {
		if ev := errorEvent(msg); ev.Kind != EventError || ev.Message != msg {
			t.Errorf("errorEvent(%q) = %+v, want an error", msg, ev)
		}
	}
}

func TestSkipFilter(t *testing.T) {
	if got := skipFilter([]string{"a", "-b_9", "bad'id", "x&y"}); got != "id!='a' & id!='-b_9'" {
		t.Errorf("filter = %q", got)
	}
	if got := skipFilter(nil); got != "" {
		t.Errorf("empty filter = %q", got)
	}
	many := make([]string, maxSkipFilterIDs+10)
	for i := range many {
		many[i] = strconv.Itoa(i)
	}
	if n := strings.Count(skipFilter(many), "id!="); n != maxSkipFilterIDs {
		t.Errorf("%d ids in the filter", n)
	}
}

func TestParseFilterSkip(t *testing.T) {
	filter := "id!='p1' & id!='-d2'"
	skip := map[string]bool{"p1": true, "-d2": true}
	for line, want := range map[string]DownloadEvent{
		"[download] p1 does not pass filter (id!='p1' & id!='-d2'), skipping ..\r":            {Kind: EventSkip, VideoID: "p1", Reason: SkipUnavailable},
		"[download] [Private video] does not pass filter (id!='p1' & id!='-d2'), skipping ..": {Kind: EventSkip, Title: "[Private video]", Reason: SkipUnavailable},
	} {
		if got, ok := parseFilterSkip(line, filter, skip); !ok || !reflect.DeepEqual(got, want) {
			t.Errorf("parseFilterSkip(%q) = %+v, %v", line, got, ok)
		}
	}
	for _, line := range []string{
		"[download] Long video does not pass filter (duration<600), skipping ..", // the user's filter
		"[download] Downloading item 1 of 4",
		"",
	} {
		if got, ok := parseFilterSkip(line, filter, skip); ok {
			t.Errorf("parseFilterSkip(%q) = %+v", line, got)
		}
	}
	if _, ok := parseFilterSkip("[download] p1 does not pass filter (), skipping ..", "", skip); ok {
		t.Error("a skip line matched without a filter")
	}
}

func TestConfigsHaveMatchFilter(t *testing.T) {
	const cmdline = "[debug] Command-line config: ['-v', '--no-cookies']\n"
	for stderr, want := range map[string][2]bool{
		cmdline + `[debug] Portable config "E:\Progs\yt-dlp\yt-dlp.conf": ['--js-runtimes', 'node', '--match-filters', 'duration<600']`:  {true, true},
		cmdline + `[debug] Home config "yt-dlp.conf": ["--match-filter=title!='x'"]`:                                                     {true, true},
		cmdline + `[debug] User config "C:\Users\u\AppData\Roaming\yt-dlp\config": ['--match-f', '!is_live']`:                            {true, true},
		cmdline + `[debug] Portable config "E:\yt-dlp.conf": ['--cookies', 'c.txt', '--break-match-filters', 'x', '--no-match-filters']`: {false, true},
		cmdline + "[debug] Encodings: locale cp1251\n[debug] Loaded 1746 extractors\n":                                                   {false, true},
		"yt-dlp.exe: error: no such option: -v\n":                                                                                        {false, false},
	} {
		has, known := configsHaveMatchFilter(stderr)
		if [2]bool{has, known} != want {
			t.Errorf("configsHaveMatchFilter(%q) = %v, %v; want %v", stderr, has, known, want)
		}
	}
}

func TestDownloadArgs(t *testing.T) {
	args := append(append([]string{}, downloadArgs...), marksArgs(`C:\t\marks 100%.txt`)...)
	for _, a := range args {
		switch a {
		// --print forces --quiet: the pauses and post-processing lines would be lost.
		case "--print", "-O", "-q", "--quiet":
			t.Errorf("download args contain %s", a)
		// The user's config decides names, archive and cookies.
		case "-o", "--output", "--paths", "-P", "--download-archive", "--no-download-archive", "--config-location", "--ignore-config", "--cookies":
			t.Errorf("download args override the user's config with %s", a)
		}
	}
	if !slices.Contains(args, "--no-simulate") || !slices.Contains(args, "--encoding") {
		t.Errorf("args = %q", args)
	}
	if !slices.Contains(args, `C:\t\marks 100%%.txt`) {
		t.Errorf("marks file not escaped for the output template: %q", args)
	}
}

func TestParseOutputLine(t *testing.T) {
	for line, want := range map[string]DownloadEvent{
		"[lvv-start] id title with  spaces":                 {Kind: EventStart, VideoID: "id", Title: "title with  spaces"},
		"[lvv-done] id\r":                                   {Kind: EventDone, VideoID: "id"},
		"[lvv-progress] id 136 avc1 none downloading 10 NA": {Kind: EventProgress, VideoID: "id", FormatID: "136", VCodec: "avc1", ACodec: "none", Downloaded: 10},
		"[lvv-progress] id 18 avc1 mp4a finished 10 1.5e3":  {Kind: EventProgress, VideoID: "id", FormatID: "18", VCodec: "avc1", ACodec: "mp4a", Downloaded: 10, Total: 1500},
		"[lvv-pp] id finished EmbedThumbnail":               {Kind: EventPostprocess, VideoID: "id", Status: "finished", Step: "EmbedThumbnail"},
		"[download] Downloading item 20 of 20":              {Kind: EventItem, Item: 20, Items: 20},
		"[download] Sleeping 56.11 seconds ...":             {Kind: EventSleep, Seconds: 56.11},
		"[download] Sleeping 3 seconds ...":                 {Kind: EventSleep, Seconds: 3},
	} {
		if got, ok := parseOutputLine(line); !ok || !reflect.DeepEqual(got, want) {
			t.Errorf("parseOutputLine(%q) = %+v, %v; want %+v", line, got, ok, want)
		}
	}
	got, ok := parseOutputLine("[info] 8DXwkC-j8hA: Downloading 1 format(s): 136+251")
	if !ok || got.Kind != EventFormats || got.VideoID != "8DXwkC-j8hA" || !slices.Equal(got.Formats, []string{"136", "251"}) {
		t.Errorf("formats line = %+v, %v", got, ok)
	}
	for _, line := range []string{"", "[lvv-start] ", "[lvv-done] ", "[lvv-progress] id 10", "[lvv-pp] id started",
		"[download] 10%", "[download] Destination: x.mp4", "[info] Writing video metadata as JSON to: x"} {
		if got, ok := parseOutputLine(line); ok {
			t.Errorf("parseOutputLine(%q) = %+v, want no event", line, got)
		}
	}
}

func TestTailFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "marks.txt")
	var mu sync.Mutex
	var got []string
	stop := tailFile(path, 10*time.Millisecond, func(l string) { mu.Lock(); got = append(got, l); mu.Unlock() })
	appendTo := func(s string) {
		f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY|os.O_CREATE, 0o644)
		if err != nil {
			t.Fatal(err)
		}
		f.WriteString(s)
		f.Close()
	}
	appendTo("one\ntw")
	eventually(t, "first line", func() bool { mu.Lock(); defer mu.Unlock(); return len(got) == 1 })
	appendTo("o\nthree")
	eventually(t, "second line", func() bool { mu.Lock(); defer mu.Unlock(); return len(got) == 2 })
	stop()
	if !slices.Equal(got, []string{"one", "two", "three"}) {
		t.Errorf("lines = %q", got)
	}
}

func TestRunKillsProcessTree(t *testing.T) {
	y := fakeYtDlp(t, "spawn")
	ctx, cancel := context.WithCancel(context.Background())
	pids := make(chan int, 1)
	errc := make(chan error, 1)
	cmd := exec.Command(y.Exe)
	cmd.Stdout = &lineWriter{fn: func(line string) {
		if pid, err := strconv.Atoi(strings.TrimSpace(line)); err == nil {
			pids <- pid
		}
	}}
	go func() { errc <- run(ctx, cmd) }()
	var child int
	select {
	case child = <-pids:
	case <-time.After(20 * time.Second):
		t.Fatal("child never started")
	}
	if !processAlive(t, child) {
		t.Fatal("child not running before cancel")
	}
	cancel()
	select {
	case err := <-errc:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("run = %v, want context.Canceled", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("run did not return after cancel")
	}
	deadline := time.Now().Add(5 * time.Second)
	for processAlive(t, child) {
		if time.Now().After(deadline) {
			t.Fatal("the child process survived the cancel")
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func TestFlatPlaylistErrors(t *testing.T) {
	_, err := fakeYtDlp(t, "fail").FlatPlaylist(context.Background(), testURL, t.TempDir())
	if err == nil || err.Error() != "yt-dlp: [youtube:tab] PLx: The playlist does not exist." {
		t.Errorf("fail: err = %v", err)
	}
	_, err = fakeYtDlp(t, "fail-silent").FlatPlaylist(context.Background(), testURL, t.TempDir())
	if err == nil || !strings.HasPrefix(err.Error(), "yt-dlp: exit status 2") {
		t.Errorf("fail-silent: err = %v", err)
	}
}

func TestFlatPlaylistCancel(t *testing.T) {
	y := fakeYtDlp(t, "hang")
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := y.FlatPlaylist(ctx, testURL, t.TempDir())
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("err = %v, want DeadlineExceeded", err)
	}
	if d := time.Since(start); d > 10*time.Second {
		t.Errorf("cancel took %v", d)
	}
}

func TestResolveExe(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "yt-dlp.exe")
	tree(t, dir, map[string]string{"yt-dlp.exe": ""})
	if got, err := ResolveExe(exe); err != nil || got != exe {
		t.Errorf("ResolveExe(file) = %q, %v", got, err)
	}
	for _, bad := range []string{filepath.Join(dir, "missing.exe"), dir} {
		if _, err := ResolveExe(bad); !errors.Is(err, ErrYtDlpNotFound) {
			t.Errorf("ResolveExe(%q) = %v, want ErrYtDlpNotFound", bad, err)
		}
	}
	t.Setenv("PATH", dir)
	t.Setenv("PATHEXT", ".EXE")
	if got, err := ResolveExe(""); err != nil || !samePath(got, exe) {
		t.Errorf("ResolveExe from PATH = %q, %v", got, err)
	}
	t.Setenv("PATH", t.TempDir())
	if _, err := ResolveExe(""); !errors.Is(err, ErrYtDlpNotFound) {
		t.Errorf("ResolveExe without yt-dlp on PATH = %v", err)
	}
}

func TestLastError(t *testing.T) {
	for in, want := range map[string]string{
		"":                                      "",
		"WARNING: x\r\nERROR: boom\r\nmore\r\n": "boom",
		"line one\nline two\n\n":                "line two",
		"ERROR: first\nERROR: second\n":         "second",
		"[youtube:tab] PL: Downloading webpage\n": "[youtube:tab] PL: Downloading webpage",
	} {
		if got := lastError(in); got != want {
			t.Errorf("lastError(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestTailBuffer(t *testing.T) {
	b := &tailBuffer{max: 5}
	for _, s := range []string{"ab", "cdef", "gh"} {
		if n, err := b.Write([]byte(s)); n != len(s) || err != nil {
			t.Fatalf("Write = %d, %v", n, err)
		}
	}
	if got := b.String(); got != "defgh" {
		t.Errorf("tail = %q, want defgh", got)
	}
}
