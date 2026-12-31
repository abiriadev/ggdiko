package app

import (
	"embed"
	"image/color"
	"sync"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

//go:embed fonts/*.ttf
var nameFontFiles embed.FS

// nameFontNames are Discord's fonts for a display name, by their numbers,
// as far as they are free to ship: Compagnon (5), Neo-Castel (7), Ribes
// (9) and Sinistre (10) are drawn in the client's own font.
var nameFontNames = map[int]string{
	1: "bangers", 2: "biorhyme", 3: "cherrybomb", 4: "chicle", 6: "museomoderno", 8: "pixelify", 12: "zillaslab",
	13: "playpensans", 14: "orbitron", 15: "newrocker", 16: "kalam",
}

var (
	nameFontsMu sync.Mutex
	nameFonts   = map[int]*ggui.Font{}
)

// nameFont is the font of a name style, or nil for the client's own. A
// font is read when first asked for.
func nameFont(id int) *ggui.Font {
	name, ok := nameFontNames[id]
	if !ok {
		return nil
	}
	nameFontsMu.Lock()
	defer nameFontsMu.Unlock()
	if f, ok := nameFonts[id]; ok {
		return f
	}
	var f *ggui.Font
	if data, err := nameFontFiles.ReadFile("fonts/" + name + ".ttf"); err == nil {
		f, _ = ggui.LoadFont(data)
	}
	nameFonts[id] = f
	return f
}

// The effects of a name style, by Discord's numbers.
const (
	nameSolid    = 1
	nameGradient = 2
	nameNeon     = 3
	nameToon     = 4
	namePop      = 5
	namePrism    = 7
	nameGummy    = 8
)

// styledName is a display name as its account styled it: in the style's
// font, each letter in the color the effect gives it. What an effect does
// besides coloring (a glow, an outline, letters that move) is left out.
// light is whether the ground under the name is a light one.
func styledName(name string, st backend.NameStyle, light bool) *widget.RichTextWidget {
	font := nameFont(st.Font)
	colors := make([]color.RGBA, 0, len(st.Colors))
	for _, c := range st.Colors {
		colors = append(colors, legible(rgb(c), light))
	}
	letters := []rune(name)
	at := func(i int) (color.Color, bool) {
		switch {
		case len(colors) == 0 || st.Effect == nameNeon:
			// Neon is the plain color with a glow in the style's.
			return nil, false
		case st.Effect == nameGummy:
			return colors[i%len(colors)], true
		case st.Effect == nameGradient || st.Effect == namePrism:
			stops := colors
			if st.Effect == namePrism {
				// The prism comes round to its first color.
				stops = append(stops[:len(stops):len(stops)], stops[0])
			}
			if len(stops) == 1 || len(letters) < 2 {
				return stops[0], true
			}
			x := float64(i) / float64(len(letters)-1) * float64(len(stops)-1)
			k := min(int(x), len(stops)-2)
			return mixed(stops[k], stops[k+1], x-float64(k)), true
		}
		return colors[0], true
	}
	// Letters of one color are one span, so that they are shaped together.
	var spans []widget.TextSpan
	var run []rune
	var runColor color.Color
	var runHas bool
	flush := func() {
		if len(run) == 0 {
			return
		}
		sp := widget.Span(string(run))
		if runHas {
			sp = sp.Color(runColor)
		}
		if font != nil {
			sp = sp.Font(font)
		}
		spans = append(spans, sp)
		run = nil
	}
	for i, r := range letters {
		c, has := at(i)
		if len(run) > 0 && (has != runHas || c != runColor) {
			flush()
		}
		run, runColor, runHas = append(run, r), c, has
	}
	flush()
	return widget.RichText(spans...)
}

// legible keeps a color of a name readable on its ground: Discord darkens
// a pale one on a light profile and lightens a dark one on a dark profile.
func legible(c color.RGBA, light bool) color.RGBA {
	lum := (0.2126*float64(c.R) + 0.7152*float64(c.G) + 0.0722*float64(c.B)) / 255
	switch {
	case light && lum > 0.62:
		return mixed(c, color.RGBA{A: 0xff}, 0.3)
	case !light && lum < 0.3:
		return mixed(c, color.RGBA{0xff, 0xff, 0xff, 0xff}, 0.45)
	}
	return c
}
