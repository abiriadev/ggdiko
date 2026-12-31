package app

import (
	"context"
	"image/color"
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

// newServerDialog is Discord's Create Your Server: what to start from,
// then the server's name and icon.
func (m *Model) newServerDialog(u ggui.UI) {
	if m.session == nil {
		return
	}
	// The template chosen, or none while that is still asked.
	template := ggui.State(backend.GuildTemplate(""))
	name := ggui.State(u.Peek(m.Me).Name + "'s server")
	busy, failed := ggui.State(false), ggui.State("")
	var dialog ggui.OverlayHandle
	head := func(title, under string) ggui.Widget {
		return widget.Padding(widget.Column(
			widget.Text(title).Size(24).LineHeight(32.0/24).Weight(ggui.WeightBold).Color(strongColor).Align(.5),
			widget.Text(under).Size(16).LineHeight(1.25).Align(.5),
		).Gap(8).Stretch(), 24, 24, 0, 24)
	}
	choice := func(label string, icon *icons.Glyph, t backend.GuildTemplate) ggui.Widget {
		return ui.ButtonWith(widget.Box(widget.Row(
			icon.Icon().Size(20).Color(blurple),
			widget.Expanded(widget.Text(label).Size(16).LineHeight(1.25).Weight(ggui.WeightRegular).NoWrap().Ellipsis()),
			lucide.ChevronRight.Icon().Size(20).Color(theme.MutedFg),
		).Gap(16).Align(widget.AlignCenter)).Height(54), ggui.SetTo(template, t)).Variant(wideRow).Pad(0, 16).Radius(8).Name(label)
	}
	pick := func() ggui.Widget {
		rows := []ggui.Widget{
			choice("Create My Own", lucide.Pencil, backend.TemplateBlank),
			widget.Padding(widget.Text("Start from a template").Size(14).LineHeight(18.67/14).Weight(ggui.WeightMedium), 8, 0, 0, 0),
		}
		for _, t := range serverTemplates {
			rows = append(rows, choice(t.name, t.icon, t.template))
		}
		return widget.HugY(widget.Column(
			head("Create Your Server", "Your server is where you and your friends hang out. Make yours and start talking."),
			widget.Flexible(widget.Scroll(widget.Padding(widget.Column(rows...).Gap(8).Stretch(), 8, 16, 24, 24))),
		).Gap(24).Stretch())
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
				ui.ButtonWith(widget.Text("Back").Size(16).LineHeight(1.25).NoWrap(), ggui.SetTo(template, backend.GuildTemplate(""))).Variant(plainLook).Pad(0).BindDisabled(busy).Name("Back"),
				widget.Spacer(),
				widget.Box(widget.Column(ui.Button("Create", create).Size(ui.ButtonLarge).BindDisabled(unfit).Name("Create server")).Stretch()).Width(100),
			).Align(widget.AlignCenter), 20, 24, 16, 24),
		).Stretch()
	}
	asked := ggui.Equal(template, "")
	shut := ui.ButtonWith(lucide.X.Icon().Size(24).Color(strongColor), func(ggui.UI) { dialog.Dismiss() }).
		Variant(bareLook).Pad(4).Radius(4).Name("Close")
	box := widget.Stack(widget.Box(ggui.If(asked, pick).Else(customize)).Width(444).Radius(12).Clip().Fill(theme.Card).
		Border(1, cardLine).Shadow(dialogShadow)).
		Over(widget.Align(widget.Opacity(shut, .5)).At(1, 0), ggui.EdgeInsets{Top: 11, Right: 14})
	dialog = u.Present(ggui.NewOverlay(ggui.OverlaySpec{
		Layer: ggui.LayerModal, Modal: true, TrapFocus: true, DismissOnEsc: true, DismissOnScrim: true,
		Scrim: theme.Scrim,
		Build: func(func()) ggui.Widget {
			return widget.Padding(widget.Center(widget.Semantics(box, ggui.RoleDialog, "Create Your Server")), 56, 24)
		},
	}))
}
