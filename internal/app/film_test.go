package app

import (
	"context"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ggstaxx/ggau/ggautest"
	"github.com/ironpark/ggui"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/backend/fake"
	"github.com/abiriadev/ggdiko/internal/video"
)

// fileOf is a file on this machine as a video to play.
type fileOf struct {
	*os.File
	size int64
	open *atomic.Int32
	shut sync.Once
}

// Close may come twice: as the player is ended, and as it returns.
func (f *fileOf) Close() error {
	f.shut.Do(func() { f.open.Add(-1) })
	return f.File.Close()
}

func (f *fileOf) Size() int64 { return f.size }

// filmsOpen counts the files that players have open.
var filmsOpen atomic.Int32

// onScreen has every video be the one in testdata, two seconds long, or the
// one that GGDIKO_TEST_VIDEO names.
func onScreen(t *testing.T) (opened *[]string, world *ggautest.World) {
	t.Helper()
	name := "../video/testdata/bframes.mp4"
	if other := os.Getenv("GGDIKO_TEST_VIDEO"); other != "" {
		name = other
	}
	opened = new([]string)
	oldVideo, oldPage := openVideo, openPage
	openVideo = func(context.Context, string) (video.File, error) {
		f, err := os.Open(name)
		if err != nil {
			return nil, err
		}
		info, err := f.Stat()
		if err != nil {
			return nil, err
		}
		filmsOpen.Add(1)
		return &fileOf{File: f, size: info.Size(), open: &filmsOpen}, nil
	}
	openPage = func(url string) { *opened = append(*opened, url) }
	t.Cleanup(func() { openVideo, openPage = oldVideo, oldPage })
	world = onSpeaker(t, time.Second)
	return opened, world
}

// plays waits for a video to play, and skips the test where nothing decodes
// it.
func plays(t *testing.T, h *harness, f *film, opened *[]string) {
	t.Helper()
	h.wait("the video to play", func() bool { return h.p.Read(f.seen) || len(*opened) > 0 })
	if len(*opened) > 0 {
		t.Skip("there is no decoder for the video")
	}
}

func theFilm(t *testing.T, h *harness) *film {
	t.Helper()
	for _, f := range h.m.films {
		return f
	}
	t.Fatal("there is no video")
	return nil
}

func TestVideoInPlace(t *testing.T) {
	opened, world := onScreen(t)
	h := ready(t, desktop)
	h.s.Receive(fake.DemoGeneral, backend.Message{Author: fake.DemoFriend, Attachments: []backend.Attachment{
		{ID: 9101, Name: "tour.mp4", URL: "demo:tour", ContentType: "video/mp4", Size: 4_000_000, Video: true,
			Picture: backend.Picture{URL: "demo:sunset", Width: 1280, Height: 720}}}})
	h.named("Play tour.mp4")
	h.p.Settle(time.Second)
	h.shot("video-poster", desktop)
	f := theFilm(t, h)
	h.p.Tap("Play tour.mp4")
	plays(t, h, f, opened)
	h.named("Pause")
	h.wait("its sound", func() bool { return h.p.Read(f.heard) })
	h.wait("it to go on", func() bool {
		world.Advance(20 * time.Millisecond)
		return h.p.Read(f.at) > 400*time.Millisecond
	})
	h.shot("video-playing", desktop)
	h.p.Tap("Pause")
	h.named("Play")
	h.wait("it to be held", func() bool { return !h.p.Read(f.on) })
	at := h.p.Read(f.at)
	length := h.p.Read(f.length)
	if at <= 0 || at >= length {
		t.Errorf("it is held at %v", at)
	}
	// A press on the line goes there, and stays held.
	line, ok := h.p.FindSemantics(ggui.RoleSlider, "Place in tour.mp4")
	if !ok {
		t.Fatal("no line to seek with")
	}
	h.p.Move(line.Rect.Center())
	h.p.Settle(300 * time.Millisecond)
	h.shot("video-line", desktop)
	h.p.Click(line.Rect.Center())
	h.wait("the middle", func() bool { at := h.p.Read(f.at); return (at - length/2).Abs() < length/20 })
	if h.p.Read(f.on) {
		t.Error("it plays after a press on its line while it was held")
	}
	h.p.Tap("Playback speed")
	h.see("1.75x")
	h.p.Settle(300 * time.Millisecond)
	h.shot("video-speed", desktop)
	h.p.Do(f.pace(2))
	h.p.Do(func(u ggui.UI) { f.seek(u, length*9/10) })
	h.p.Tap("Play")
	h.wait("the end", func() bool { return h.p.Read(f.ended) })
	h.named("Play again")
	h.p.Settle(1200 * time.Millisecond)
	h.shot("video-ended", desktop)
	h.p.Tap("Play again")
	h.wait("it to play again", func() bool { return h.p.Read(f.on) && h.p.Read(f.at) < length/2 })
	// Another channel has nothing of it run on.
	p := f.last
	h.p.Do(func(u ggui.UI) { h.m.SelectChannel(u, fake.DemoDev) })
	h.see("ggui v0.36 is out")
	select {
	case <-p.Done():
	case <-time.After(10 * time.Second):
		t.Error("the video plays on in another channel")
	}
}

// TestVideoOutOfSight has a video end with the last view of it, as that of
// a message that is scrolled far away.
func TestVideoOutOfSight(t *testing.T) {
	opened, _ := onScreen(t)
	h := ready(t, desktop)
	pic := backend.Picture{URL: "demo:sunset", Width: 720, Height: 1280}
	h.s.Receive(fake.DemoGeneral, backend.Message{Author: fake.DemoFriend, Attachments: []backend.Attachment{
		{ID: 9102, Name: "up.mp4", URL: "demo:up", ContentType: "video/mp4", Video: true, Picture: pic}}})
	h.p.Tap("Play up.mp4")
	f := theFilm(t, h)
	plays(t, h, f, opened)
	h.p.Settle(300 * time.Millisecond)
	h.shot("video-upright", desktop)
	p := f.last
	for range 20 {
		h.s.Receive(fake.DemoGeneral, backend.Message{Author: fake.DemoFriend, Content: "one\ntwo\nthree\nfour\nfive\nsix"})
	}
	h.wait("the video to end", func() bool { return h.p.Read(f.player) == nil })
	select {
	case <-p.Done():
	case <-time.After(10 * time.Second):
		t.Error("its player runs on")
	}
}

// TestVideosSideBySide has two videos of one message, and one of them in the
// viewer.
func TestVideosSideBySide(t *testing.T) {
	opened, _ := onScreen(t)
	h := ready(t, roomy)
	pic := backend.Picture{URL: "demo:sunset", Width: 1280, Height: 720}
	h.s.Receive(fake.DemoGeneral, backend.Message{Author: fake.DemoFriend, Attachments: []backend.Attachment{
		{ID: 9103, Name: "left.mp4", URL: "demo:left", ContentType: "video/mp4", Size: 4_000_000, Video: true, Picture: pic},
		{ID: 9104, Name: "right.mp4", URL: "demo:right", ContentType: "video/mp4", Video: true, Picture: pic}}})
	h.p.Tap("Play left.mp4")
	left := h.m.films[filmKey{h.last().ID, "demo:left"}]
	plays(t, h, left, opened)
	h.named("Pause")
	h.p.Settle(300 * time.Millisecond)
	h.shot("video-mosaic", roomy)
	h.p.Tap("Open in media viewer")
	h.named("Save Video")
	h.wait("the one behind to be held", func() bool { return !h.p.Read(left.on) })
	h.p.Settle(300 * time.Millisecond)
	h.p.Move(ggui.Pt(roomy.W/2, roomy.H/2))
	h.named("Pause")
	h.p.Settle(time.Second)
	h.shot("video-viewer", roomy)
	h.p.Tap("Toggle full screen")
	h.p.Settle(300 * time.Millisecond)
	h.shot("video-full", roomy)
	h.p.Key("escape")
	h.wait("the viewer again", func() bool { _, ok := h.p.Find("Save Video"); return ok })
	h.p.Settle(300 * time.Millisecond)
	// The other one plays there as well.
	thumb, ok := h.p.FindSemantics(ggui.RoleButton, "Item 2 of 2")
	if !ok {
		t.Fatal("the other video is not at the foot of the viewer")
	}
	h.p.Click(thumb.Rect.Center())
	h.p.Move(ggui.Pt(roomy.W/2, roomy.H/2+10))
	h.named("Pause")
	h.p.Tap("Close")
	h.gone("Save Video")
	h.wait("only the one behind to be open", func() bool { return filmsOpen.Load() == 1 })
}

// TestVideoThatCannotBePlayed goes to the browser, the next time at once.
func TestVideoThatCannotBePlayed(t *testing.T) {
	opened, _ := onScreen(t)
	openVideo = func(context.Context, string) (video.File, error) { return nil, video.ErrFormat }
	h := ready(t, desktop)
	h.s.Receive(fake.DemoGeneral, backend.Message{Author: fake.DemoFriend, Attachments: []backend.Attachment{
		{ID: 9105, Name: "odd.mkv", URL: "demo:odd", ContentType: "video/x-matroska", Video: true,
			Picture: backend.Picture{URL: "demo:sunset", Width: 640, Height: 360}}}})
	for n := 1; n <= 2; n++ {
		h.p.Tap("Play odd.mkv")
		h.wait("the browser", func() bool { return len(*opened) == n })
	}
}

// TestLinkedVideo plays what a link leads to, in the older player, and a GIF
// that is a video by itself.
func TestLinkedVideo(t *testing.T) {
	opened, _ := onScreen(t)
	h := ready(t, desktop)
	pic := backend.Picture{URL: "demo:forest", Width: 640, Height: 360}
	h.s.Receive(fake.DemoGeneral, backend.Message{Author: fake.DemoFriend, Content: "https://example.com/a.mp4", Embeds: []backend.Embed{
		{URL: "https://example.com/a.mp4", Video: true, VideoURL: "demo:a", Image: pic, VideoWidth: 640, VideoHeight: 360}}})
	h.p.Tap("Play video")
	f := theFilm(t, h)
	plays(t, h, f, opened)
	h.named("Full screen")
	h.p.Settle(300 * time.Millisecond)
	h.shot("video-linked", desktop)
	gif := pic
	gif.Moving = "demo:moving-forest"
	h.s.Receive(fake.DemoGeneral, backend.Message{Author: fake.DemoFriend, Content: "https://example.com/g", Embeds: []backend.Embed{
		{URL: "https://example.com/g", Video: true, VideoURL: "demo:g", Image: gif, GIF: backend.GIF{URL: "https://example.com/g", Preview: gif}, VideoWidth: 640, VideoHeight: 360}}})
	h.p.Settle(time.Second)
	h.shot("video-gif", desktop)
}
