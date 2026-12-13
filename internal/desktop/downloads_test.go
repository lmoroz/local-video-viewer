package desktop

import (
	"sync"
	"testing"
	"time"

	"github.com/lmoroz/local-video-viewer/internal/downloads"
)

func TestStateEmitterCoalesces(t *testing.T) {
	var (
		mu    sync.Mutex
		sent  []int
		value int
	)
	e := NewStateEmitter(30*time.Millisecond, func(s downloads.State) {
		mu.Lock()
		sent = append(sent, s.Queue.QueuedVideos)
		mu.Unlock()
	})
	e.Changed() // before Attach: ignored
	e.Attach(func() downloads.State {
		mu.Lock()
		defer mu.Unlock()
		return downloads.State{Queue: downloads.QueueState{QueuedVideos: value}}
	})
	for i := 1; i <= 50; i++ {
		mu.Lock()
		value = i
		mu.Unlock()
		e.Changed()
	}
	time.Sleep(150 * time.Millisecond)
	mu.Lock()
	if len(sent) != 1 || sent[0] != 50 {
		t.Errorf("sent %v, want one emit with the latest state", sent)
	}
	mu.Unlock()

	e.Changed()
	e.Stop()
	e.Changed()
	time.Sleep(100 * time.Millisecond)
	mu.Lock()
	defer mu.Unlock()
	if len(sent) != 1 {
		t.Errorf("emitted after Stop: %v", sent)
	}
}
