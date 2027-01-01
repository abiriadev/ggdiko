package app

import (
	"context"
	"image/color"
	"regexp"
	"strings"
	"time"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/platform"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/icons"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// serverTemplates are what Discord's Create Your Server offers to start
// a server from.
var serverTemplates = []struct {
	name     string
	icon     *icons.Glyph
	template backend.GuildTemplate
}{
	{"Gaming", lucide.Gamepad2, backend.TemplateGaming},
	{"Friends", lucide.Heart, backend.TemplateFriends},
	{"Study Group", lucide.BookOpen, backend.TemplateStudyGroup},
	{"School Club", lucide.GraduationCap, backend.TemplateSchoolClub},
	{"Local Community", lucide.House, backend.TemplateLocal},
	{"Artists & Creators", lucide.Palette, backend.TemplateCreators},
}

// CreateGuild makes a server and shows it once Discord has it.
func (m *Model) CreateGuild(_ ggui.UI, name string, template backend.GuildTemplate, icon []byte, done func(ggui.UI, error)) {
	s := m.session
	if s == nil {
		return
	}
	m.port.Post(func(u ggui.UI) {
		u.Async(struct{}{}, func(ctx context.Context, _ struct{}) (backend.ID, error) {
			ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
			defer cancel()
			id, err := s.CreateGuild(ctx, name, template)
			if err == nil && len(icon) > 0 {
				// The server stands without its icon too: that it was not
				// taken is no reason to say the server was not made.
				_ = s.SetGuildIcon(ctx, id, icon)
			}
			return id, err
		}, func(u ggui.UI, id backend.ID, err error) {
			if m.session != s {
				return
			}
			if err == nil {
				// It is shown as soon as it is among the servers, which
				// may be only once Discord says so.
				m.wantGuild = id
				m.refreshGuilds(u)
			}
			done(u, err)
		})
	})
}

// wideRow is a choice of a step of a dialog, that goes on to the next.
var wideRow = ui.NewVariant("wide-row", func(t *theme.Theme) ui.ButtonStyle {
	return ui.ButtonStyle{Fill: color.NRGBA{0x99, 0x99, 0x99, 0x14}, Hover: rowTint, Label: t.Fg, HoverLabel: t.Fg, Border: rowTint}
})

// plainLook is a button that is nothing but its words.
var plainLook = ui.NewVariant("plain", func(*theme.Theme) ui.ButtonStyle { return ui.ButtonStyle{Label: strongColor} })

// serverStep is a step of the dialog that adds a server.
type serverStep int

const (
	serverJoin serverStep = iota
	serverFrom
	serverWhom
	serverName
)

// inviteCode is the code of an invite as one may write it: alone, or in
// its link.
var inviteCode = regexp.MustCompile(`^(?:(?:https?://)?(?:(?:www\.|ptb\.|canary\.)?discord(?:app)?\.com/invite|discord\.gg)/)?([A-Za-z0-9-]+)/?(?:[?#].*)?$`)

// newServerDialog is Discord's Join a Server, and from there its Create
// Your Server: what to start from, who it is for, then the server's name
// and icon.
func (m *Model) newServerDialog(u ggui.UI) {
	if m.session == nil {
		return
	}
	step := ggui.State(serverJoin)
	to := func(at serverStep) ggui.Action { return ggui.SetTo(step, at) }
	invite, wrong := ggui.State(""), ggui.State(false)
	template := ggui.State(backend.TemplateBlank)
	name := ggui.State(u.Peek(m.Me).Name + "'s server")
	busy, failed := ggui.State(false), ggui.State("")
	var dialog ggui.OverlayHandle
	head := func(title, under string) ggui.Widget {
		return widget.Padding(widget.Column(
			widget.Text(title).Size(24).LineHeight(32.0/24).Weight(ggui.WeightBold).Color(strongColor).Align(.5),
			widget.Text(under).Size(16).LineHeight(1.25).Align(.5),
		).Gap(8).Stretch(), 24, 24, 0, 24)
	}
	choice := func(label string, icon *icons.Glyph, press ggui.Action) ggui.Widget {
		return ui.ButtonWith(widget.Box(widget.Row(
			icon.Icon().Size(20).Color(blurple),
			widget.Expanded(widget.Text(label).Size(16).LineHeight(1.25).Weight(ggui.WeightRegular).NoWrap().Ellipsis()),
			lucide.ChevronRight.Icon().Size(20).Color(theme.MutedFg),
		).Gap(16).Align(widget.AlignCenter)).Height(54), press).Variant(wideRow).Pad(0, 16).Radius(8).Name(label)
	}
	back := func(at serverStep) ggui.Widget {
		return ui.ButtonWith(widget.Text("Back").Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).NoWrap(), to(at)).Variant(plainLook).Pad(0).BindDisabled(busy).Name("Back")
	}
	// An invite is taken in the browser, which may ask for more than
	// Discord lets another client answer.
	accept := func(u ggui.UI) {
		code := inviteCode.FindStringSubmatch(strings.TrimSpace(u.Peek(invite)))
		if code == nil {
			u.Set(wrong, strings.TrimSpace(u.Peek(invite)) != "")
			return
		}
		_ = platform.OpenURL("https://discord.gg/" + code[1])
		dialog.Dismiss()
	}
	join := func() ggui.Widget {
		hint := ggui.View(wrong, func(wrong bool) ggui.Widget {
			if wrong {
				return widget.Text("The invite is invalid or has expired.").Size(12).LineHeight(16.0 / 12).Color(theme.Destructive)
			}
			return widget.Text("Invites look like hTKzmak or discord.gg/hTKzmak").Size(12).LineHeight(16.0 / 12).Color(subtleColor)
		})
		half := func(b *ui.ButtonWidget) ggui.Widget { return widget.Expanded(b.Size(ui.ButtonLarge)) }
		return widget.Column(
			widget.Padding(widget.Column(
				widget.Text("Join a Server").Size(24).LineHeight(32.0/24).Weight(ggui.WeightBold).Color(strongColor).Align(.5),
				widget.Text("Enter an invite below to join an existing server").Style(plain18).Align(.5),
			).Gap(8).Stretch(), 24, 16, 0, 16),
			widget.Padding(widget.Column(
				widget.Column(litField(40, widget.Padding(widget.Align(widget.AutoFocus(hinted(hintColor, widget.TextInput(invite).Name("Invite link").Placeholder("https://discord.gg/hTKzmak").
					OnSubmit(func(string) { ggui.RunAction(accept) }).Style(ggui.TextStyle{Size: 16})))).At(0, .5), 0, 12)), hint).Gap(4).Stretch(),
				widget.Row(
					half(ui.Button("Browse", func(ggui.UI) {
						dialog.Dismiss()
						m.port.Post(m.OpenDiscover)
					}).Secondary().Name("Browse servers")),
					half(ui.Button("Join", accept).BindDisabled(ggui.Map(invite, func(s string) bool { return strings.TrimSpace(s) == "" })).Name("Join the server")),
				).Gap(8),
			).Gap(16).Stretch(), 24, 24, 16, 24),
			widget.Padding(widget.Center(widget.Row(
				widget.Text("Want to start your own? ").Style(plain18).NoWrap(),
				ui.ButtonWith(widget.Text("Create a server").Style(plain18).NoWrap(), to(serverFrom)).Variant(textLink).Pad(0).Radius(0).Name("Create a server"),
			).Gap(3)), 0, 24, 16, 24),
		).Stretch()
	}
	pick := func() ggui.Widget {
		from := func(t backend.GuildTemplate) ggui.Action {
			return func(u ggui.UI) {
				u.Set(template, t)
				u.Set(step, serverWhom)
			}
		}
		rows := []ggui.Widget{
			choice("Create My Own", lucide.Pencil, from(backend.TemplateBlank)),
			widget.Padding(widget.Text("Start from a template").Size(14).LineHeight(18.67/14).Weight(ggui.WeightMedium), 8, 0, 0, 0),
		}
		for _, t := range serverTemplates {
			rows = append(rows, choice(t.name, t.icon, from(t.template)))
		}
		return widget.HugY(widget.Column(
			head("Create Your Server", "Your server is where you and your friends hang out. Make yours and start talking."),
			widget.Box(widget.Scroll(widget.Padding(widget.Column(rows...).Gap(8).Stretch(), 8, 16, 8, 24))).Height(330),
			widget.Padding(widget.Column(
				widget.Text("Have an invite already?").Size(20).LineHeight(1.2).Weight(ggui.WeightSemibold).Color(strongColor).Align(.5),
				ui.Button("Join a Server", to(serverJoin)).Secondary().Size(ui.ButtonLarge).Name("Join a Server"),
			).Gap(8).Stretch(), 16, 24),
		).Stretch())
	}
	whom := func() ggui.Widget {
		return widget.Column(
			widget.Padding(widget.Column(
				widget.Text("Tell Us More About Your Server").Size(24).LineHeight(32.0/24).Weight(ggui.WeightBold).Color(strongColor).Align(.5),
				widget.Text("In order to help you with your setup, is your new server for just a few friends or a larger community?").Size(16).LineHeight(1.25).Align(.5),
			).Gap(8).Stretch(), 24, 16, 24, 16),
			widget.Padding(widget.Column(
				choice("For me and my friends", lucide.Armchair, to(serverName)),
				choice("For a club or community", lucide.Globe, to(serverName)),
			).Gap(8).Stretch(), 0, 24, 0, 16),
			widget.Padding(widget.Center(widget.Row(
				widget.Text("Not sure? You can").Style(plain18).NoWrap(),
				ui.ButtonWith(widget.Text("skip this question").Style(plain18).NoWrap(), to(serverName)).Variant(textLink).Pad(0).Radius(0).Name("Skip this question"),
				widget.Text("for now.").Style(plain18).NoWrap(),
			).Gap(4)), 18, 16, 0, 16),
			widget.Padding(widget.Row(back(serverFrom)), 50, 24, 26, 24),
		).Stretch()
	}
	// The icon, if one was chosen: Discord's dashed circle to upload one.
	icon := ggui.State([]byte(nil)).WithEqual(func(a, b []byte) bool { return false })
	upload := ggui.View(icon, func(data []byte) ggui.Widget {
		small := func(text string) ggui.Widget {
			return widget.Text(text).Size(12).LineHeight(16.0 / 12).Weight(ggui.WeightSemibold).Color(subtleColor).NoWrap()
		}
		name := "Upload a server icon"
		inside := widget.Column(lucide.Camera.Icon().Size(24).Color(subtleColor), small("Upload"))
		if len(data) > 0 {
			name = "Change the server icon"
			inside = widget.Column(lucide.CircleCheck.Icon().Size(24).Color(goodColor), small("Change"))
		}
		plus := widget.Box(widget.Center(lucide.Plus.Icon().Size(16).Color(color.White))).Size(24, 24).Radius(12).Fill(blurple)
		ring := widget.Stack(glyph("upload-ring", 80).Color(subtleColor)).
			Over(widget.Center(inside.Align(widget.AlignCenter)), ggui.EdgeInsets{}).
			Over(widget.Align(plus).At(1, 0), ggui.EdgeInsets{})
		return widget.Center(ui.ButtonWith(ring, func(u ggui.UI) {
			m.choosePicture(u, "Choose an icon", iconPicture, func(u ggui.UI, _ string, picture []byte) { u.Set(icon, picture) })
		}).Variant(bareLook).Pad(0).Radius(40).Name(name))
	})
	create := func(u ggui.UI) {
		u.Set(busy, true)
		u.Set(failed, "")
		m.CreateGuild(u, strings.TrimSpace(u.Peek(name)), u.Peek(template), u.Peek(icon), func(u ggui.UI, err error) {
			u.Set(busy, false)
			if err != nil {
				u.Set(failed, "The server was not created: "+err.Error())
				return
			}
			dialog.Dismiss()
		})
	}
	unfit := ggui.Derived(func(r ggui.Read) bool {
		n := len([]rune(strings.TrimSpace(r.Get(name))))
		return r.Get(busy) || n < 2 || n > backend.MaxGuildName
	})
	customize := func() ggui.Widget {
		const rules = "https://discord.com/guidelines"
		return widget.Column(
			head("Customize Your Server", "Give your new server a personality with a name and an icon. You can always change it later."),
			widget.Padding(widget.Column(
				widget.Box(upload).Height(84),
				widget.Column(
					widget.RichText(widget.Span("Server Name").Weight(ggui.WeightMedium).Color(strongColor), widget.Span(" *").Color(theme.Destructive)).Size(16).LineHeight(1.25),
					litField(40, widget.Padding(widget.Align(widget.AutoFocus(widget.TextInput(name).Lines(1).Name("Server Name").Style(ggui.TextStyle{Size: 16}))).At(0, .5), 0, 12)),
				).Gap(8).Stretch(),
				widget.RichText(widget.Span("By creating a server, you agree to Discord's "),
					widget.Span("Community Guidelines").URL(rules).Weight(ggui.WeightSemibold).Color(linkColor).OnTap(func() { _ = platform.OpenURL(rules) }), widget.Span(".")).
					Size(12).LineHeight(16.0/12).Color(theme.MutedFg),
				said(failed),
			).Gap(16).Stretch(), 24, 24, 0, 24),
			widget.Padding(widget.Row(
				back(serverWhom),
				widget.Spacer(),
				widget.Box(widget.Column(ui.Button("Create", create).Size(ui.ButtonLarge).BindDisabled(unfit).Name("Create server")).Stretch()).Width(100),
			).Align(widget.AlignCenter), 20, 24, 16, 24),
		).Stretch()
	}
	page := ggui.View(step, func(at serverStep) ggui.Widget {
		switch at {
		case serverFrom:
			return pick()
		case serverWhom:
			return whom()
		case serverName:
			return customize()
		}
		return join()
	})
	shut := ui.ButtonWith(lucide.X.Icon().Size(24).Color(strongColor), func(ggui.UI) { dialog.Dismiss() }).
		Variant(bareLook).Pad(4).Radius(4).Name("Close")
	box := widget.Stack(widget.Box(page).Width(444).Radius(12).Clip().Fill(theme.Card).
		Border(1, cardLine).Shadow(dialogShadow)).
		Over(widget.Align(widget.Opacity(shut, .5)).At(1, 0), ggui.EdgeInsets{Top: 11, Right: 14})
	dialog = u.Present(ggui.NewOverlay(ggui.OverlaySpec{
		Layer: ggui.LayerModal, Modal: true, TrapFocus: true, DismissOnEsc: true, DismissOnScrim: true,
		Scrim: windowScrim,
		Build: func(func()) ggui.Widget {
			return widget.Padding(widget.Center(widget.Semantics(box, ggui.RoleDialog, "Add a Server")), 56, 24)
		},
	}))
}
