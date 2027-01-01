package app

import (
	"image/color"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"
)

// The ground of Discord's login page: violet that turns blue to the right,
// and bright in the lower corner.
var (
	loginGround = ggui.LinearGradient(0, ggui.GradientStop{Offset: 0, Color: rgb(0x18004d)}, ggui.GradientStop{Offset: .5, Color: rgb(0x1c085c)},
		ggui.GradientStop{Offset: 1, Color: rgb(0x1f2a9c)})
	loginSky = ggui.RadialGradient(ggui.GradientStop{Offset: 0, Color: rgb(0x1e57de)}, ggui.GradientStop{Offset: .45, Color: color.NRGBA{32, 72, 210, 190}},
		ggui.GradientStop{Offset: 1, Color: color.NRGBA{34, 40, 170, 0}}).Center(1, .12).Radius(1.15)
	loginCorner = ggui.RadialGradient(ggui.GradientStop{Offset: 0, Color: rgb(0x009cff)}, ggui.GradientStop{Offset: .4, Color: color.NRGBA{27, 107, 231, 200}},
		ggui.GradientStop{Offset: 1, Color: color.NRGBA{32, 72, 210, 0}}).Center(1, 1).Radius(.9)
)

// loginView is the form that signs in, of the shape of Discord's: on its
// box of 480 with 32 around. What is asked for is a token, and the page
// says whose it is, for it is not Discord's own.
func loginView(m *Model) ggui.Widget {
	busy := ggui.Equal(m.Phase, PhaseConnecting)
	shown := ggui.State(false) // the token, while it is typed
	eye := ggui.View(shown, func(on bool) ggui.Widget {
		name, tip := "eye", "View Token"
		if on {
			name, tip = "eye-off", "Hide Token"
		}
		return ui.ButtonWith(glyph(name, 16).Color(strongColor), func(u ggui.UI) { u.Toggle(shown) }).Variant(bareLook).Size(tool32).Name(tip)
	})
	field := litField(40, widget.Row(
		widget.Expanded(widget.Padding(widget.Align(ggui.View(shown, func(on bool) ggui.Widget {
			in := widget.TextInput(m.TokenDraft).Name("Token").BindDisabled(busy).
				OnSubmit(func(string) { ggui.RunAction(m.SubmitToken) }).Style(ggui.TextStyle{Size: 16})
			if !on {
				in.Password()
			}
			return widget.AutoFocus(in)
		})).At(0, .5), 0, 0, 0, 12)),
		widget.Padding(eye, 0, 4, 0, 0),
	).Gap(4).Align(widget.AlignCenter))
	said := ggui.View(m.LoginErr, func(s string) ggui.Widget {
		if s == "" {
			return widget.Text("It is kept in this system's keychain.").Style(plain18).Color(subtleColor)
		}
		return widget.Text(s).Style(plain18).Color(theme.Destructive)
	})
	press := ui.ButtonWith(ggui.View(busy, func(on bool) ggui.Widget {
		if on {
			return widget.Center(ui.Spinner().Size(20).Name("Logging in"))
		}
		return widget.Center(widget.Text("Log In").Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).NoWrap())
	}), m.SubmitToken).Size(ui.ButtonLarge).Name("Log In").BindDisabled(busy)
	form := widget.Column(
		widget.Padding(widget.Column(
			widget.Text("Welcome back!").Size(24).LineHeight(32.0/24).Weight(ggui.WeightSemibold).Color(strongColor).Align(.5),
			widget.Text("Sign in with the token of your Discord account.").Size(16).LineHeight(1.25).Align(.5),
		).Gap(8).Stretch(), 0, 0, 20, 0),
		keptAccounts(m, busy),
		needed("Token"),
		widget.Padding(field, 8, 0, 4, 0),
		said,
		widget.Padding(press, 20, 0, 0, 0),
	).Stretch()
	card := widget.Box(widget.Padding(form, 32)).Width(480).Fill(theme.Card).Radius(8).
		Shadow(ggui.ShadowStyle{Offset: ggui.Pt(0, 2), Blur: 10, Color: color.NRGBA{0, 0, 0, 51}})
	ground := func(g ggui.Gradient) ggui.Widget { return widget.EmptyBox().Gradient(g) }
	mark := widget.Text("ggdiko").Size(24).LineHeight(1).Weight(ggui.WeightBold).Color(color.White)
	// The first of a stack is as small as it can be, so the grounds are all
	// over it.
	return widget.Stack(widget.EmptyBox()).Expand().
		Over(ground(loginGround), ggui.EdgeInsets{}).
		Over(ground(loginSky), ggui.EdgeInsets{}).
		Over(ground(loginCorner), ggui.EdgeInsets{}).
		Over(widget.Align(mark).Left().Top(), ggui.EdgeInsets{Left: 48, Top: 48}).
		Over(widget.Center(card), ggui.EdgeInsets{})
}

// keptAccounts are the accounts one can go back to without their token,
// as Discord's switcher shows them.
func keptAccounts(m *Model, busy ggui.Readable[bool]) ggui.Widget {
	return ggui.View(m.Accounts, func(accounts []Account) ggui.Widget {
		if len(accounts) == 0 {
			return ggui.Empty()
		}
		var rows []ggui.Widget
		for _, a := range accounts {
			face := widget.Row(
				picture(a.AvatarURL, a.Name, 32, 16),
				widget.Expanded(widget.Column(
					widget.Text(a.Name).Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).Color(strongColor).NoWrap().Ellipsis(),
					widget.Text(a.Username).Size(12).LineHeight(16.0/12).Color(subtleColor).NoWrap().Ellipsis(),
				).Stretch()),
			).Gap(12).Align(widget.AlignCenter)
			rows = append(rows, widget.Row(
				widget.Expanded(ui.ButtonWith(face, func(u ggui.UI) { m.SwitchAccount(u, a.ID) }).
					Variant(framedCard).Start().Pad(8, 12).Radius(8).Name("Continue as "+a.Name).BindDisabled(busy)),
				ui.Tooltip(ui.ButtonWith(lucide.X.Icon().Size(16), func(u ggui.UI) { m.ForgetAccount(u, a.ID) }).
					Variant(bareLook).Size(tool32).Name("Forget "+a.Name).BindDisabled(busy), "Forget this account"),
			).Gap(4).Align(widget.AlignCenter))
		}
		list := ggui.Widget(widget.Column(rows...).Gap(8).Stretch())
		if len(rows) > 3 {
			list = widget.Box(widget.Scroll(list)).Height(200)
		}
		return widget.Padding(widget.Column(fieldLabel("Continue as"), list).Gap(8).Stretch(), 0, 0, 20, 0)
	})
}
