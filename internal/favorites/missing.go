package favorites

import (
	"context"
	"os"
	"strings"
	"sync"
)

// Missing returns the keys of the entries whose video file cannot be found.
// The library folders are checked first: every entry of a folder that is gone
// (a drive unplugged) is missing without a look at its files. Folders are
// checked in parallel, so one slow drive does not hold up the others.
// A stat costs about 5 µs on a local SSD (100 µs uncached), so hundreds of
// entries take milliseconds; Missing still stays out of List, so listing never
// waits for a drive.
func Missing(ctx context.Context, entries []Entry) ([]string, error) {
	type group struct {
		dir     string
		entries []Entry
	}
	var groups []*group
	byDir := map[string]*group{}
	for _, e := range entries {
		k := strings.ToLower(e.Video.Dir)
		g := byDir[k]
		if g == nil {
			g = &group{dir: e.Video.Dir}
			byDir[k] = g
			groups = append(groups, g)
		}
		g.entries = append(g.entries, e)
	}
	missing := make([][]string, len(groups))
	var wg sync.WaitGroup
	for i, g := range groups {
		wg.Go(func() {
			if info, err := os.Stat(g.dir); err != nil || !info.IsDir() {
				for _, e := range g.entries {
					missing[i] = append(missing[i], e.Key)
				}
				return
			}
			for _, e := range g.entries {
				if ctx.Err() != nil {
					return
				}
				if info, err := os.Stat(e.Video.Path); err != nil || info.IsDir() {
					missing[i] = append(missing[i], e.Key)
				}
			}
		})
	}
	// A stat on a hung network drive cannot be interrupted: a cancelled call
	// returns at once and leaves the goroutines to finish on their own.
	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-ctx.Done():
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	out := []string{}
	for _, m := range missing {
		out = append(out, m...)
	}
	return out, nil
}
