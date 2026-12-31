package app

import (
	"math"
	"testing"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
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
		got := ggui.MeasureWidget(mosaic(cells, mediaMaxWidth), ggui.Loose(ggui.Sz(800, math.Inf(1))), ggui.Env{})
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
		{backend.Attachment{Name: "long.txt", ContentType: "text/plain", Size: maxTextBytes + 1}, false},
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
	h.named("Expand (7 lines)")
	h.p.Tap("Expand (7 lines)")
	h.named("Collapse")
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
