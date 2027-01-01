package app

import (
	"math"
	"math/rand/v2"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/platform"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// nitroTries are looks an account without Nitro can see itself in. The
// first is the one it begins with.
var nitroTries = []attire{
	{theme: [2]uint32{0xd846bb | 1<<24, 0x431192 | 1<<24}, style: backend.NameStyle{Font: 8, Effect: nameNeon, Colors: []uint32{0x5b21ff}}},
	{theme: [2]uint32{0x2fb5a7 | 1<<24, 0x123a63 | 1<<24}, style: backend.NameStyle{Font: 14, Effect: nameNeon, Colors: []uint32{0x14b8a6}}},
	{theme: [2]uint32{0xf59e0b | 1<<24, 0x7c1d3f | 1<<24}, style: backend.NameStyle{Font: 4, Effect: nameNeon, Colors: []uint32{0xea580c}}},
	{theme: [2]uint32{0x4f7cff | 1<<24, 0x1b1464 | 1<<24}, style: backend.NameStyle{Font: 3, Effect: nameNeon, Colors: []uint32{0x3b82f6}}},
}

// styleGroup is a part of the styles under its name.
func styleGroup(title string, nitro bool, body ggui.Widget) ggui.Widget {
	head := []ggui.Widget{widget.Text(title).Size(14).LineHeight(18.0 / 14).Weight(ggui.WeightMedium).Color(strongColor).NoWrap()}
	if nitro {
		head = append(head, nitroMark())
	}
	return widget.Column(widget.Row(head...).Gap(4).Align(widget.AlignCenter), body).Gap(8)
}

// wearTry puts a look on that is only to be seen.
func (ed *profileEdits) wearTry(u ggui.UI, look attire) {
	ed.change(u, func(a *attire) { a.theme, a.style = look.theme, look.style })
}

// try shows the account as it could look with Nitro.
func (ed *profileEdits) try(u ggui.UI) {
	ed.kept, ed.premium = u.Peek(ed.now), true
	ed.wearTry(u, nitroTries[0])
	u.Set(ed.trying, true)
}

// endTry goes back to how the account looks.
func (ed *profileEdits) endTry(u ggui.UI) {
	ed.premium = false
	u.Set(ed.now, ed.kept)
	u.Set(ed.trying, false)
}

// lockedStyles are the styles that take Nitro, as they could be: a press on
// one shows them all on the profile.
func (ed *profileEdits) lockedStyles() ggui.Widget {
	look := nitroTries[0]
	sample := func(name string, high float64, inside ggui.Widget) ggui.Widget {
		return ui.ButtonWith(widget.Box(inside).Size(tileBar, high).Radius(8).Clip().Fill(tileGround), ed.try).
			Ghost().Pad(0).Radius(8).Name("Try out " + name)
	}
	named := styledName(cutTo(ed.me(ed.was).Name, 16), look.style, nameType{size: 24, weight: ggui.WeightSemibold, lines: 1})
	dot := func(c uint32) ggui.Widget {
		return widget.Padding(widget.EmptyBox().Size(24, 24).Radius(8).Border(2, rgb(0xffffff)).Fill(rgb(c&0xffffff)), 4)
	}
	blend := ggui.LinearGradient(math.Pi/2, ggui.Stops(rgb(look.theme[0]&0xffffff), rgb(look.theme[1]&0xffffff))...)
	colors := widget.Stack(widget.EmptyBox().Size(tileBar, tileSquare).Gradient(blend)).
		Over(widget.Align(dot(look.theme[0])).At(.5, 0)).Over(widget.Align(dot(look.theme[1])).At(.5, 1))
	body := widget.Padding(widget.Column(
		widget.RichText(widget.Span("Level up your look, only with "), widget.Span("Nitro").Color(linkColor).OnTap(func() { _ = platform.OpenURL(nitroPage) })).
			Size(16).LineHeight(1.25).Color(strongColor),
		widget.Padding(widget.Box(ui.ButtonWith(widget.Center(widget.Row(lucide.Eye.Icon().Size(16), widget.Text("Preview Nitro").Style(line18).NoWrap()).
			Gap(4).Align(widget.AlignCenter)), ed.try).Name("Preview Nitro")).Height(32), 8, 0, 32, 0),
		styleGroup("Display Name Style", false, sample("display name style", 42, widget.Padding(widget.Align(named).At(0, .5), 0, 8))),
		widget.EmptyBox().Height(24),
		styleGroup("Profile Theme", false, sample("profile theme", tileSquare, colors)),
		widget.EmptyBox().Height(24),
		styleGroup("Profile Banner", false, sample("profile banner image", tileSquare, widget.EmptyBox().Size(tileBar, tileSquare).Gradient(loginGround))),
		widget.Padding(widget.Box(nitroButton(14, 16)).Height(32), 32, 0, 0, 0),
	).Stretch(), 21, 16, 16, 16)
	lock := widget.Box(widget.Center(glyph("lock", 16).Color(strongColor))).Size(30, 30).Radius(15).Fill(theme.Popover).Border(1, lockedLine)
	ground := widget.Column(widget.EmptyBox().Height(1).Fill(lockedLine), widget.Box(body).Gradient(lockedGround)).Stretch()
	return widget.Stack(widget.Padding(ground, 24, 0, 0, 0)).Over(widget.Padding(widget.Align(lock).Top(), 9, 0, 0, 0), ggui.EdgeInsets{})
}

// tryStyles stand in the place of the styles while the account sees itself
// with Nitro.
func (ed *profileEdits) tryStyles() ggui.Widget {
	of := func(draw func(a attire) ggui.Widget) ggui.Widget { return ggui.View(ed.now, draw) }
	head := widget.Padding(widget.Column(
		widget.Row(
			ui.ButtonWith(lucide.ArrowLeft.Icon().Size(16), ed.endTry).Variant(bareLook).Size(tool24).Name("Back to your styles"),
			widget.Text("Preview Nitro").Size(16).LineHeight(1.25).Weight(ggui.WeightMedium),
		).Gap(12).Align(widget.AlignCenter),
		widget.Text("You're previewing what your profile could look like with Nitro").Style(plain18),
		widget.Box(ui.ButtonWith(widget.Center(widget.Row(lucide.Dices.Icon().Size(16), widget.Text("Surprise Me!").Style(line18).NoWrap()).
			Gap(4).Align(widget.AlignCenter)), func(u ggui.UI) {
			// Another than the one that is on.
			at := rand.IntN(len(nitroTries))
			if nitroTries[at].theme == u.Peek(ed.now).theme {
				at = (at + 1) % len(nitroTries)
			}
			ed.wearTry(u, nitroTries[at])
		}).Secondary().Name("Surprise Me!")).Height(32),
	).Gap(10).Stretch(), 12, 16, 16, 16)
	return widget.Box(widget.Column(
		head, ui.Divider(),
		widget.Expanded(widget.Scroll(widget.Padding(widget.Column(
			styleGroup("Display Name Style", false, of(ed.styleTile)),
			styleGroup("Profile Theme", false, ed.themeTile(tileBar)),
			styleGroup("Profile Banner", false, of(ed.wideBanner)),
		).Gap(24), 16))),
	).Stretch()).Width(stylesWidth - 1).Fill(theme.Card)
}

// tryBar says that what is seen is not how the account looks.
func (ed *profileEdits) tryBar() ggui.Widget {
	return widget.Align(widget.Padding(widget.Box(widget.Row(
		widget.Expanded(widget.Text("You're previewing what your profile could look like with Nitro").Style(plain18).Color(strongColor)),
		widget.Box(ui.Button("Exit Preview", ed.endTry).Secondary()).Height(32),
		widget.Box(nitroButton(14, 16)).Width(100).Height(32),
	).Gap(8).Align(widget.AlignCenter)).Width(640).Pad(8, 8, 8, 12).Radius(12).Fill(theme.Popover).Border(1, theme.Border), 0, 16, 24, 16)).At(.5, 1)
}
