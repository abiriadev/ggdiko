package app

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/backend/fake"
	"github.com/abiriadev/ggdiko/internal/markup"
)

// Pictures stand side by side in Discord's shapes, whatever their number.
func TestMosaic(t *testing.T) {
	for n, want := range map[int]float64{2: 273, 3: 350, 4: 350, 5: 273 + 4 + 542.0/3, 6: 4 + 2*542.0/3, 7: 280 + 8 + 2*542.0/3, 9: 8 + 542} {
		cells := make([]cell, n)
		var asked [][2]float64
		for i := range cells {
			cells[i] = func(w, h float64) ggui.Widget {
				asked = append(asked, [2]float64{w, h})
				return widget.EmptyBox()
			}
		}
		got := ggui.MeasureWidget(mosaic(cells, mediaMaxWidth, mediaMaxWidth), ggui.Loose(ggui.Sz(800, math.Inf(1))), ggui.Env{})
		if d := got.H - want; d > 0.01 || d < -0.01 {
			t.Errorf("%d pictures are %v high, want %v", n, got.H, want)
		}
		if len(asked) != n {
			t.Errorf("%d pictures of %d are drawn", len(asked), n)
		}
	}
}

func TestShowsText(t *testing.T) {
	for _, tc := range []struct {
		file backend.Attachment
		want bool
	}{
		{backend.Attachment{Name: "notes.txt", ContentType: "text/plain; charset=utf-8", Size: 40}, true},
		{backend.Attachment{Name: "main.go", Size: 40}, true},
		// Discord shows the beginning of one that is long.
		{backend.Attachment{Name: "long.txt", ContentType: "text/plain", Size: 9 << 20}, true},
		// It goes by the name, and not by what the file is sent as.
		{backend.Attachment{Name: "notes.unheard", ContentType: "text/plain", Size: 40}, false},
		{backend.Attachment{Name: "bundle.zip", ContentType: "application/zip", Size: 40}, false},
	} {
		if got := showsText(tc.file); got != tc.want {
			t.Errorf("showsText(%s) = %v", tc.file.Name, got)
		}
	}
}

// A text file unfolds in its card.
func TestTextCard(t *testing.T) {
	h := ready(t, desktop)
	h.p.Resize(ggui.Sz(1100, 1400))
	h.p.Tap("announcements")
	h.named("Expand (8 lines)")
	h.p.Tap("Expand (8 lines)")
	h.named("Collapse (8 lines)")
}

func TestJumboCount(t *testing.T) {
	for src, want := range map[string]int{
		"\U0001F600 \u2764\uFE0F":         2,
		"\U0001F600 yes":                  0,
		"<:pot:123> \U0001F44D\U0001F3FD": 2,
	} {
		if got := jumboCount(markup.ParseInline(src)); got != want {
			t.Errorf("jumboCount(%q) = %d, want %d", src, got, want)
		}
	}
}

// embedSize is how large a card of e is in a message with room enough.
func embedSize(t *testing.T, e backend.Embed) ggui.Size {
	t.Helper()
	h := ready(t, desktop)
	return ggui.MeasureWidget(embedView(h.m, backend.Message{}, e), ggui.Loose(ggui.Sz(800, math.Inf(1))), ggui.Env{})
}

// A card is as wide as its large picture, which is as large as Discord
// has it, and one that has no size is not there.
func TestEmbedPictures(t *testing.T) {
	long := strings.Repeat("The kettle is on again. ", 12)
	pic := func(w, h int) backend.Picture { return backend.Picture{URL: "demo:ocean", Width: w, Height: h} }
	for name, tc := range map[string]struct {
		embed backend.Embed
		want  float64
	}{
		"wide":     {backend.Embed{Description: long, Image: pic(1200, 600)}, 432},
		"portrait": {backend.Embed{Description: long, Image: pic(1080, 1255)}, embedMaxWidth},
		"just":     {backend.Embed{Description: long, Image: pic(300, 300)}, 300 + 32},
		"small":    {backend.Embed{Description: long, Image: pic(200, 300)}, embedMaxWidth},
		"film":     {backend.Embed{Title: long, Video: true, VideoWidth: 1552, VideoHeight: 1200, Image: pic(1280, 720)}, 388 + 32},
		"short":    {backend.Embed{Title: long, Video: true, VideoWidth: 405, VideoHeight: 720, Image: pic(1280, 720)}, 253.1 + 32},
	} {
		if got := embedWidth(tc.embed); math.Abs(got-tc.want) > 0.2 {
			t.Errorf("%s: the card gets %v wide, want %v", name, got, tc.want)
		}
	}
	bare := backend.Embed{Title: "Kettle"}
	lost := bare
	lost.Image = backend.Picture{URL: "demo:ocean"}
	if a, b := embedSize(t, bare), embedSize(t, lost); a.H != b.H {
		t.Errorf("with a picture of no size the card is %v high, without %v", b.H, a.H)
	}
	if got := embedSize(t, backend.Embed{Image: pic(800, 800)}).H; math.Abs(got-300) > 0.1 {
		t.Errorf("a bare picture is %v high, want 300", got)
	}
}

// Code too long for its block goes on in the next line.
func TestLongCodeWraps(t *testing.T) {
	high := func(text string) float64 {
		return ggui.MeasureWidget(codeBlock(markup.Block{Kind: markup.Code, Text: text}), ggui.Loose(ggui.Sz(300, math.Inf(1))), ggui.Env{}).H
	}
	if one, long := high("tea"), high(strings.Repeat("tea ", 40)); long < one+36 {
		t.Errorf("a long line is %v high, a short one %v", long, one)
	}
}

// Fields have the room they ask for, and share what is too little or left.
func TestGridWidths(t *testing.T) {
	three := func(cells ...[2]float64) (asks []gridAsk) {
		for i, c := range cells {
			asks = append(asks, gridAsk{i * 4, 4, c[0], c[1]})
		}
		return asks
	}
	for _, tc := range []struct {
		name string
		asks []gridAsk
		most float64
		want []float64
	}{
		{"all fits", three([2]float64{120, 262}, [2]float64{142, 142}, [2]float64{40, 68}), 488, []float64{262, 142, 68}},
		{"the longest is broken", three([2]float64{120, 400}, [2]float64{142, 142}, [2]float64{40, 68}), 488, []float64{262, 142, 68}},
		{"a wide one under them", append(three([2]float64{40, 100}, [2]float64{40, 100}, [2]float64{40, 100}), gridAsk{0, 12, 50, 376}), 488, []float64{120, 120, 120}},
	} {
		widths := gridWidths(tc.asks, 8, 0, tc.most)
		for i, want := range tc.want {
			if got := spanned(widths, i*4, 4, 8); math.Abs(got-want) > 0.1 {
				t.Errorf("%s: cell %d is %.1f wide, want %.1f", tc.name, i, got, want)
			}
		}
	}
}

// An account that a card mentions and that is not known goes by its number.
func TestUnknownInCard(t *testing.T) {
	h := ready(t, desktop)
	h.open(fake.DemoRandom)
	h.s.Receive(fake.DemoRandom, backend.Message{Author: fake.DemoBot, Embeds: []backend.Embed{{Description: "gone: <@4242424242>"}}})
	h.see("gone: <@4242424242>")
}

// Files of all kinds are covered as pictures are, and a tap uncovers them.
func TestCoveredFiles(t *testing.T) {
	h := ready(t, desktop)
	h.p.Set(h.m.ShowMembers, false)
	h.s.Receive(fake.DemoGeneral, backend.Message{Author: fake.DemoFriend, Attachments: []backend.Attachment{
		{ID: 1, Name: "hum.mp3", ContentType: "audio/mpeg", URL: "demo:hum", Size: 4000, Spoiler: true},
		{ID: 2, Name: "thing.bin", URL: "demo:thing", Size: 4000, Spoiler: true},
	}})
	covers := func() int {
		n := 0
		for _, f := range h.p.FindAll("") {
			if f.Label == "Show spoiler" {
				n++
			}
		}
		return n
	}
	h.wait("both covers", func() bool { return covers() == 2 })
	h.gone("thing.bin")
	h.p.Settle(time.Second)
	h.shot("covered-files", desktop)
	h.p.Tap("Show spoiler")
	h.wait("the first alone to show", func() bool { return covers() == 1 })
	h.p.Tap("Show spoiler")
	h.see("thing.bin")
	h.p.Settle(time.Second)
	h.shot("uncovered-files", desktop)
}
