package app

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/backend/fake"
	"github.com/abiriadev/ggdiko/internal/video"
)

// countedFile tells once that it was closed.
type countedFile struct {
	video.File
	closed func()
}

func (f *countedFile) Close() error {
	f.closed()
	return f.File.Close()
}

// A GIF that is a video is open only while it is in view, and a while after.
func TestLoopsOutOfViewAreClosed(t *testing.T) {
	defer func(was time.Duration) { loopSleep = was }(loopSleep)
	loopSleep = 2 * loopRest
	onScreen(t)
	// Those of other tests may still be open.
	var count atomic.Int32
	was := openVideo
	openVideo = func(ctx context.Context, url string) (video.File, error) {
		f, err := was(ctx, url)
		if err == nil {
			count.Add(1)
			f = &countedFile{File: f, closed: sync.OnceFunc(func() { count.Add(-1) })}
		}
		return f, err
	}
	open := func() int { return int(count.Load()) }
	h := ready(t, desktop)
	gif := backend.Picture{URL: "demo:forest", Width: 640, Height: 360}
	for i := range 40 {
		u := fmt.Sprint("https://example.com/g", i)
		h.s.Receive(fake.DemoGeneral, backend.Message{Author: fake.DemoFriend, Content: u, Embeds: []backend.Embed{{
			URL: u, Video: true, VideoURL: "demo:g", Image: gif, GIF: backend.GIF{URL: u, Preview: gif}, VideoWidth: 640, VideoHeight: 360,
		}}})
	}
	h.wait("those in view to be opened", func() bool { return open() > 0 })
	if n := open(); n > 6 {
		t.Errorf("%d are open at once", n)
	}
	for i := range 20 {
		h.s.Receive(fake.DemoGeneral, backend.Message{Author: fake.DemoFriend, Content: fmt.Sprint(strings.Repeat("words\n", 8), i)})
	}
	if !h.p.WaitFor(func() bool { return open() == 0 }, 15*time.Second) {
		t.Errorf("%d are open out of view", open())
	}
}
