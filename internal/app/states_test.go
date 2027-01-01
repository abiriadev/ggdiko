package app

import (
	"image"
	"image/color"
	"math"
	"testing"
	"time"

	"github.com/ggstaxx/ggfx"
	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"
)

var everyTheme = []ThemeChoice{ThemeLight, ThemeAsh, ThemeDark, ThemeOnyx}

// over is c, or nothing, as it looks on a ground.
func over(c color.Color, ground color.RGBA) color.RGBA {
	if c == nil {
		return ground
	}
	r, g, b, a := c.RGBA()
	mix := func(c uint32, under uint8) uint8 { return uint8((c + uint32(under)*(0xffff-a)/0xff) >> 8) }
	return color.RGBA{mix(r, ground.R), mix(g, ground.G), mix(b, ground.B), 0xff}
}

// apart is how far two colors are from one another, in steps of 255.
func apart(a, b color.RGBA) float64 {
	far := func(x, y uint8) float64 { return math.Abs(float64(x) - float64(y)) }
	return max(far(a.R, b.R), far(a.G, b.G), far(a.B, b.B))
}

// Nothing that shows a state is lost on its ground in any theme: what is
// chosen, and what is under the pointer, has a fill that can be told from
// what is beside it, and lines and words are seen.
func TestStatesAreSeen(t *testing.T) {
	for _, choice := range everyTheme {
		th := Theme(choice, 1)
		solid := func(c color.Color) color.RGBA { return over(c, color.RGBA{A: 0xff}) }
		grounds := map[string]color.RGBA{
			"the page": solid(th.Bg), "the sidebar": solid(th.Sidebar), "a card": solid(th.Card), "a menu": solid(th.Popover),
		}
		// Discord's own faintest change is that of a secondary button, whose
		// gray goes from .12 to .16 under the pointer.
		const fill, hover, line, words = 7, 3, 9, 45
		for where, ground := range grounds {
			for name, look := range map[string]*ui.ButtonVariant{
				"a channel": rowShown, "a page of the settings": settingsPageOn, "a tab of the friends": pillShown,
				"a server's name while its menu is open": nameHeld,
			} {
				if d := apart(over(look.Style(th).Fill, ground), ground); d < fill {
					t.Errorf("%s: %s that is chosen is %v from %s; want %v", choice, name, d, where, fill)
				}
			}
			for name, look := range map[string]*ui.ButtonVariant{
				"a channel": rowQuiet, "a page of the settings": settingsPageOff, "a tab of the friends": pillQuiet, "a ghost button": ui.ButtonGhost,
				"a tool of the composer": composeTool, "a tool of the panel": panelTool, "a tool of a message": barButton, "a cell": cellLook,
				"an entry that is dangerous": rowDanger, "an outline button": ui.ButtonOutline, "a secondary button": ui.ButtonSecondary,
			} {
				s := look.Style(th)
				if d := apart(over(s.Hover, ground), over(s.Fill, ground)); d < hover {
					t.Errorf("%s: %s under the pointer is %v from one that is not, on %s; want %v", choice, name, d, where, hover)
				}
			}
			for name, c := range map[string]color.Color{"a border": th.Border, "the line of a field": th.InputBorder, "the line of a card": cardLine.In(th)} {
				if d := apart(over(c, ground), ground); d < line {
					t.Errorf("%s: %s is %v from %s; want %v", choice, name, d, where, line)
				}
			}
			for name, c := range map[string]color.Color{
				"strong text": strongColor.In(th), "text": th.Fg, "muted text": th.MutedFg, "subtle text": subtleColor.In(th), "a channel": channelColor.In(th),
				"a link": linkColor.In(th), "what warns": th.Destructive, "a hint": hintColor.In(th),
			} {
				if d := apart(over(c, ground), ground); d < words {
					t.Errorf("%s: %s is %v from %s; want %v", choice, name, d, where, words)
				}
			}
		}
	}
}

// What was just chosen has its fill at once, and not when something next
// moves: a look names its colors by the theme, which ggui alone finds out
// only as it lays a button out.
func TestLooksAreOfTheTheme(t *testing.T) {
	for name, look := range map[string]*ui.ButtonVariant{
		"settings page": settingsPageOn, "panel tool": panelTool, "inbox tab": inboxTabShown, "channel": rowShown, "tab": tabQuiet, "rail": railLook,
	} {
		s := look.Style(Theme(ThemeOnyx, 1))
		for _, c := range []color.Color{s.Fill, s.Hover, s.Label, s.HoverLabel, s.Border} {
			if _, named := c.(theme.Color); named || c != nil && ggui.IsEnvColor(c) {
				t.Errorf("the look of a %s has a color that is found out later: %v", name, c)
			}
		}
	}
}

// A page of the settings that was just tapped is lit before anything else
// moves.
func TestChosenPageIsLit(t *testing.T) {
	h := ready(t, ggui.Sz(1280, 800))
	h.p.Set(h.m.ThemeMode, ThemeOnyx)
	h.p.Tap("Settings")
	h.p.Tap("Appearance")
	at, ok := h.p.FindRole(ggui.RoleButton, "Appearance")
	if !ok {
		t.Fatal("no page Appearance")
	}
	img := ggfx.NewImage(1280, 800)
	defer img.Deallocate()
	h.p.Draw(img)
	out := image.NewRGBA(img.Bounds())
	img.ReadPixels(out.Pix)
	// Between the edge of the row and its icon.
	x, y := int(at.Rect.Origin.X)+4, int(at.Rect.Origin.Y+at.Rect.Size.H/2)
	if got := out.RGBAAt(x, y); got.R < 0x18 {
		t.Errorf("the shown page is %v; want it lit", got)
	}
}

// Under the pointer a row of a list is lit in the same frame, where a
// button fades.
func TestRowsLightAtOnce(t *testing.T) {
	const wide, tall = 60, 20
	lit := func(w ggui.Widget) color.RGBA {
		p := ggui.NewProbe(provideLook(ggui.Const(Theme(ThemeDark, 1)), widget.Box(w).Size(wide, tall).Fill(color.Black)), ggui.Sz(wide, tall))
		defer p.Close()
		img := ggfx.NewImage(wide, tall)
		defer img.Deallocate()
		p.Advance(0)
		p.Draw(img)
		p.Move(ggui.Pt(wide/2, tall/2))
		// One frame sees the pointer, and the next is drawn.
		for range 2 {
			p.Advance(time.Second / 60)
			p.Draw(img)
		}
		out := image.NewRGBA(img.Bounds())
		img.ReadPixels(out.Pix)
		return out.RGBAAt(4, tall/2)
	}
	row := func() ggui.Widget {
		return ui.ButtonWith(widget.EmptyBox().Size(wide, tall), func(ggui.UI) {}).Variant(rowQuiet).Pad(0).Name("A row")
	}
	faded, atonce := lit(row()), lit(atOnce(row()))
	if atonce.R < 0x10 || faded.R >= atonce.R {
		t.Errorf("a frame after the pointer came a row is %v at once and %v faded", atonce, faded)
	}
}
