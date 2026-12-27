package app

import (
	"testing"
	"time"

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
	h.wait("the other sticker", func() bool { st := h.last().Stickers; return len(st) == 1 && st[0].URL == "" })
	h.p.Settle(time.Second)
	h.shot("stickers", desktop)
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
