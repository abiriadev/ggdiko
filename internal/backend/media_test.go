package backend

import "testing"

func TestStickerAt(t *testing.T) {
	const at = "https://media.discordapp.net/stickers/71.webp?size=320&quality=lossless"
	for pixels, want := range map[int]string{
		20: "size=56", 56: "size=56", 180: "size=240", 320: "size=320", 900: "size=320",
	} {
		if got := StickerAt(at, pixels); got != "https://media.discordapp.net/stickers/71.webp?"+want+"&quality=lossless" {
			t.Errorf("%d pixels are at %s", pixels, got)
		}
	}
	if got := StickerAt("demo:sunset", 56); got != "demo:sunset" {
		t.Errorf("another address became %s", got)
	}
}
