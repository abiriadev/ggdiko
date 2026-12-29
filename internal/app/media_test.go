package app

import (
	"context"
	"errors"
	"image"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/ironpark/ggfx"
	"github.com/ironpark/ggui"

	"github.com/abiriadev/ggdiko/internal/backend"
)

func (h *harness) last() backend.Message {
	msgs := h.p.Read(h.m.Messages)
	if len(msgs) == 0 {
		return backend.Message{}
	}
	return msgs[len(msgs)-1]
}

func TestStickers(t *testing.T) {
	h := ready(t, desktop)
	h.p.Do(func(u ggui.UI) { u.Set(h.m.Draft, "half written") })
	h.p.Tap("Stickers")
	h.named("Sticker sunset")
	h.shot("sticker-picker", desktop)
	h.p.Tap("Sticker sunset")
	h.wait("the sticker", func() bool { st := h.last().Stickers; return len(st) == 1 && st[0].Name == "sunset" })
	if got := h.p.Read(h.m.Draft); got != "half written" {
		t.Errorf("the draft became %q", got)
	}
	h.p.Do(func(u ggui.UI) { h.m.SendSticker(u, backend.Sticker{ID: 704}) })
	h.wait("the other sticker", func() bool { st := h.last().Stickers; return len(st) == 1 && st[0].Lottie })
	h.p.Settle(time.Second) // scrolled into view
	// It has its name once it is there to be drawn.
	h.wait("the teapot", func() bool { _, ok := h.p.FindSemantics(ggui.RoleImage, "dancing teapot"); return ok })
	h.shot("stickers", desktop) // which has its first frame drawn
	time.Sleep(100 * time.Millisecond)
	h.shot("stickers", desktop)
}

func TestStickerThatCannotBeDrawnIsNamed(t *testing.T) {
	p := ggui.NewProbe(stickerView(backend.Sticker{Name: "torn page", URL: "demo:torn", Lottie: true}, stickerSize), desktop)
	defer p.Close()
	if !p.WaitFor(func() bool { _, ok := p.FindText("torn page"); return ok }, 5*time.Second) {
		t.Error("nothing says which sticker it is")
	}
}

func TestLottieFilesAreKept(t *testing.T) {
	asked := map[string]int{}
	files := fileCache{limit: 2, load: func(_ context.Context, url string) ([]byte, error) {
		asked[url]++
		if url == "bad" {
			return nil, errors.New("not there")
		}
		return []byte(url), nil
	}}
	for _, url := range []string{"a", "b", "a", "c", "a", "b", "bad", "bad"} {
		got, err := files.get(t.Context(), url)
		if (err != nil) != (url == "bad") || err == nil && string(got) != url {
			t.Errorf("%s: %q, %v", url, got, err)
		}
	}
	// b was the one used longest ago when c came.
	if want := map[string]int{"a": 1, "b": 2, "c": 1, "bad": 2}; !maps.Equal(asked, want) {
		t.Errorf("asked for %v, want %v", asked, want)
	}
}

func TestGIFs(t *testing.T) {
	h := ready(t, desktop)
	h.p.Tap("GIFs")
	h.named("GIF Waves")
	h.shot("gif-picker", desktop)
	h.p.Tap("Search GIFs")
	h.p.TypeText(ggui.Mods{}, 0, "tea")
	h.wait("the search", func() bool {
		_, waves := h.p.Find("GIF Waves")
		_, tea := h.p.Find("GIF Tea time")
		return !waves && tea
	})
	h.p.Tap("GIF Tea time")
	h.wait("the GIF", func() bool { return h.last().Content == "https://example.com/tea" })
	if !justItsPicture(h.last()) {
		t.Error("the address is shown beside its picture")
	}
	h.p.Settle(time.Second)
	h.shot("gif", desktop)
	h.p.Tap("GIFs")
	h.named("GIF Waves")
	h.p.Tap("Search GIFs")
	h.p.TypeText(ggui.Mods{}, 0, "nothing like it")
	h.see("No GIFs found.")
}

func TestGIFPlays(t *testing.T) {
	size := ggui.Sz(320, 240)
	draw := func(p *ggui.Probe) []byte {
		img := ggfx.NewImage(int(size.W), int(size.H))
		defer img.Deallocate()
		p.Draw(img)
		out := image.NewRGBA(img.Bounds())
		img.ReadPixels(out.Pix)
		return out.Pix
	}
	view := func(moving string) *ggui.Probe {
		p := ggui.NewProbe(pictureView(backend.Picture{URL: "demo:ocean", Moving: moving, Width: 320, Height: 240}, "waves", "", size.W, size.H, true), size)
		t.Cleanup(p.Close)
		return p
	}
	p := view("demo:moving-ocean")
	var seen [][]byte
	if !p.WaitFor(func() bool {
		p.Advance(80 * time.Millisecond)
		if now := draw(p); !slices.ContainsFunc(seen, func(b []byte) bool { return slices.Equal(b, now) }) {
			seen = append(seen, now)
		}
		return len(seen) >= 8 // no more than three are of its loading
	}, 10*time.Second) {
		t.Errorf("the GIF showed %d pictures", len(seen))
	}

	p = view("")
	if !p.WaitFor(func() bool { _, ok := p.FindSemantics(ggui.RoleImage, "waves"); return ok }, 5*time.Second) {
		t.Fatal("the still picture does not come")
	}
	still := draw(p)
	p = view("https://127.0.0.1:1/lost.gif")
	if !p.WaitFor(func() bool { return slices.Equal(draw(p), still) }, 5*time.Second) {
		t.Error("the still picture is not there in place of a GIF that is not")
	}
}

func TestEmojiURL(t *testing.T) {
	for animated, want := range map[bool]string{false: ".png", true: ".gif"} {
		if got := emojiURL(77, animated); got != "https://cdn.discordapp.com/emojis/77"+want+"?size=96" {
			t.Errorf("animated %t is at %q", animated, got)
		}
	}
}
