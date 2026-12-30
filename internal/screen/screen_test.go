package screen

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/ggstaxx/ggvd"
	"github.com/ggstaxx/ggvd/auto"
	"github.com/ggstaxx/ggvd/ggvdtest"
)

// codec skips a test on a machine that cannot code H.264.
func codec(t *testing.T) {
	t.Helper()
	enc, err := auto.NewEncoder(ggvd.EncoderConfig{Width: 64, Height: 64})
	if errors.Is(err, ggvd.ErrUnavailable) {
		t.Skipf("no H.264 here: %v", err)
	}
	if err != nil {
		t.Fatal(err)
	}
	enc.Close()
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); !ok(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("it did not come: %s", what)
		}
	}
}

// A screen that is shared comes out of a viewer as it went in, at its own
// pace, and from a key picture on after one was lost.
func TestShareAndWatch(t *testing.T) {
	codec(t)
	var mu sync.Mutex
	asked, keys, sent := 0, 0, 0
	var size [2]int
	var share *Share
	view, err := NewViewer(func() {
		mu.Lock()
		asked++
		mu.Unlock()
		share.KeyFrame()
	})
	if err != nil {
		t.Fatal(err)
	}
	defer view.Close()
	// 641 wide: an odd size, as a window may have.
	share = Start(ShareConfig{
		Source: ggvdtest.NewSource(641, 360, 60),
		Size:   func(w, h int) { mu.Lock(); size = [2]int{w, h}; mu.Unlock() },
		Send: func(stamp uint32, data []byte, key bool) bool {
			mu.Lock()
			sent++
			n := sent
			if key {
				keys++
			}
			mu.Unlock()
			// The third picture is lost on its way; the fifth is refused.
			if n == 5 {
				return false
			}
			if n != 3 {
				view.Show(append([]byte(nil), data...), key && n != 1)
			}
			return true
		},
	})
	defer share.Close()

	waitFor(t, "a picture shown", func() bool { w, h := view.Video.Size(); return w == 640 && h == 360 })
	waitFor(t, "a second of pictures", func() bool { mu.Lock(); defer mu.Unlock(); return sent >= Rate })
	mu.Lock()
	defer mu.Unlock()
	if size != [2]int{640, 360} {
		t.Errorf("the size told is %v", size)
	}
	// The first key picture was shown as if it were none, so one was
	// asked for; the picture refused brought another.
	if asked == 0 || keys < 3 {
		t.Errorf("%d key pictures of %d, %d asked for", keys, sent, asked)
	}
	if err := share.Err(); err != nil {
		t.Error(err)
	}
}

// A source that ends, ends the sharing.
func TestShareEnds(t *testing.T) {
	codec(t)
	src := ggvdtest.NewSource(320, 240, 30)
	share := Start(ShareConfig{Source: src, Send: func(uint32, []byte, bool) bool { return true }})
	src.Close()
	select {
	case <-share.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("the sharing went on")
	}
	if share.Err() == nil {
		t.Error("it ended without saying why")
	}
}
