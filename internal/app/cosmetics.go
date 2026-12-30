package app

import (
	"image/color"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// gradientStops are the colors a name runs through: one for a plain
// role, two for a gradient, and three for a holographic one, which comes
// back to its first.
func gradientStops(first, second, third uint32) []color.RGBA {
	of := func(c uint32) color.RGBA { return color.RGBA{uint8(c >> 16), uint8(c >> 8), uint8(c), 0xff} }
	switch {
	case second == 0:
		return []color.RGBA{of(first)}
	case third == 0:
		return []color.RGBA{of(first), of(second)}
	}
	return []color.RGBA{of(first), of(second), of(third)}
}

// along is the color at t, from 0 to 1, of a run through stops.
func along(stops []color.RGBA, t float64) color.RGBA {
	if len(stops) == 1 || t <= 0 {
		return stops[0]
	}
	if t >= 1 {
		return stops[len(stops)-1]
	}
	at := t * float64(len(stops)-1)
	i := int(at)
	f := at - float64(i)
	a, b := stops[i], stops[i+1]
	mix := func(x, y uint8) uint8 { return uint8(float64(x)*(1-f) + float64(y)*f + 0.5) }
	return color.RGBA{mix(a.R, b.R), mix(a.G, b.G), mix(a.B, b.B), 0xff}
}

// gradientName writes a name in the colors of a gradient role: letter by
// letter, from the first color to the last.
func gradientName(name string, first, second, third uint32) *widget.RichTextWidget {
	stops := gradientStops(first, second, third)
	letters := []rune(name)
	spans := make([]widget.TextSpan, len(letters))
	for i, r := range letters {
		t := 0.0
		if len(letters) > 1 {
			t = float64(i) / float64(len(letters)-1)
		}
		spans[i] = widget.Span(string(r)).Color(along(stops, t))
	}
	return widget.RichText(spans...)
}

// nameLabel is an account's name in the color of its role: one color, or
// for a gradient role each letter in its own. plain leaves the colors
// out.
func nameLabel(u backend.User, size float64, weight ggui.FontWeight, ellipsis, plain bool) ggui.Widget {
	if u.Color2 != 0 && !plain {
		rich := gradientName(u.Name, u.Color, u.Color2, u.Color3).Size(size).Weight(weight).NoWrap()
		if ellipsis {
			rich = rich.Ellipsis()
		}
		return rich
	}
	ink := nameInk(u)
	if plain {
		ink = strongColor
	}
	text := widget.Text(u.Name).Size(size).Weight(weight).Color(ink).NoWrap()
	if ellipsis {
		text = text.Ellipsis()
	}
	return text
}

// decorationScale is how much wider than the avatar its frame is, as
// Discord draws it.
const decorationScale = 1.2

// adorned puts the frame an account wears around its picture. The frame
// reaches past the picture without taking room.
func adorned(pic ggui.Widget, u backend.User, size float64) ggui.Widget {
	if u.Decoration == "" {
		return pic
	}
	whole := size * decorationScale
	out := (whole - size) / 2
	frame := widget.AsyncImage(u.Decoration).Loader(loadImage).Size(whole, whole).Fit(ggui.FitContain).Alt("Avatar decoration")
	return widget.Stack(pic).Over(frame, ggui.EdgeInsets{Left: -out, Top: -out, Right: -out, Bottom: -out})
}

// face is an account's picture with the frame it wears.
func face(u backend.User, size float64) ggui.Widget {
	return adorned(picture(u.AvatarURL, u.Name, size, size/2), u, size)
}

// nameplated puts the picture an account wears behind its name under a
// row of a list.
func nameplated(row ggui.Widget, u backend.User, radius float64) ggui.Widget {
	if u.Nameplate == "" {
		return row
	}
	plate := widget.Box(widget.Row(widget.Expanded(
		widget.AsyncImage(u.Nameplate).Loader(loadImage).Fit(ggui.FitCover).Alt("Nameplate"),
	)).Stretch()).Radius(radius).Clip()
	return widget.Stack(row).Under(widget.Opacity(plate, 0.85))
}

// roleName is a role's name as its members' names are written: in its
// colors, if it is a gradient role.
func roleName(r backend.Role) ggui.Widget {
	if r.Color2 == 0 {
		return widget.Text(r.Name).NoWrap().Ellipsis()
	}
	return gradientName(r.Name, r.Color, r.Color2, r.Color3).NoWrap().Ellipsis()
}
