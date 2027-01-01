package library

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestVideoFiles(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"000 - P [PL1].info.json": `{"id":"PL1","title":"P"}`,
		"000 - P [PL1].webp":      "",

		"001 - Видео [aaa].mkv":             "",
		"001 - Видео [aaa].info.json":       `{"id":"aaa","title":"Видео"}`,
		"001 - Видео [aaa].description":     "",
		"001 - Видео [aaa].WEBP":            "",
		"001 - Видео [aaa].en-US.vtt":       "",
		"001 - Видео [aaa].srt":             "",
		"001 - Видео [aaa].mkv.llc":         "", // a LosslessCut project
		"001 - Видео [aaa]-proj.llc":        "",
		"001 - Видео [aaa]-cut-merged.mkv":  "", // a cut: a video of its own
		"001 - Видео [aaa]-cut-merged.webp": "",
		"001 - Видео [aaa].notes.txt":       "",

		// One video in two containers shares the metadata.
		"099 - Two [bbb].mkv":       "",
		"099 - Two [bbb].mp4":       "",
		"099 - Two [bbb].info.json": `{"id":"bbb"}`,

		// Names without an ID: one video's name starts with the other's.
		"Intro.mp4":               "",
		"Intro.description":       "",
		"Intro.Part 2.mp4":        "",
		"Intro.Part2.mp4":         "",
		"Intro.Part2.webp":        "",
		"Intro.Part 2.info.json":  `{"title":"Second"}`,
		"Intro.Part2.description": "",
	}
	in := map[string]string{}
	for name, content := range files {
		in["P/"+name] = content
	}
	tree(t, root, in)
	ix := newTestIndexer(t, 0)

	for video, want := range map[string][]string{
		"001 - Видео [aaa].mkv": {
			"001 - Видео [aaa].WEBP", "001 - Видео [aaa].description", "001 - Видео [aaa].en-US.vtt",
			"001 - Видео [aaa].info.json", "001 - Видео [aaa].srt",
		},
		"001 - Видео [aaa]-cut-merged.mkv": {"001 - Видео [aaa]-cut-merged.webp"},
		"099 - Two [bbb].mkv":              nil,
		"Intro.mp4":                        {"Intro.description"},
		"Intro.Part2.mp4":                  {"Intro.Part2.description", "Intro.Part2.webp"},
		"Intro.Part 2.mp4":                 {"Intro.Part 2.info.json"},
	} {
		t.Run(video, func(t *testing.T) {
			got, err := ix.VideoFiles(context.Background(), filepath.Join(root, "P", video))
			if err != nil {
				t.Fatal(err)
			}
			var names []string
			for _, p := range got.Sidecars {
				if filepath.Dir(p) != filepath.Join(root, "P") {
					t.Errorf("%s is outside the folder", p)
				}
				names = append(names, filepath.Base(p))
			}
			slices.Sort(names)
			if !slices.Equal(names, want) {
				t.Errorf("sidecars = %q\nwant %q", names, want)
			}
			if got.PlaylistID != "PL1" {
				t.Errorf("playlist = %q", got.PlaylistID)
			}
			if strings.HasPrefix(video, "001 - Видео [aaa].") && got.Title != "Видео" {
				t.Errorf("title = %q", got.Title)
			}
		})
	}
}

func TestVideoFilesRejects(t *testing.T) {
	root := t.TempDir()
	tree(t, root, map[string]string{"P/a.info.json": "{}", "P/dir.mkv/x.txt": ""})
	ix := newTestIndexer(t, 0)
	for name, want := range map[string]error{"a.info.json": ErrNotAVideo, "dir.mkv": ErrNotAVideo, "none.mkv": fs.ErrNotExist} {
		if _, err := ix.VideoFiles(context.Background(), filepath.Join(root, "P", name)); !errors.Is(err, want) {
			t.Errorf("%s: err = %v, want %v", name, err, want)
		}
	}
}
