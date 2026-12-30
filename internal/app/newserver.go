package app

import (
	"context"
	"strings"
	"time"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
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
	{"Friends", lucide.Heart, backend.TemplateFriends},
	{"Study Group", lucide.BookOpen, backend.TemplateStudyGroup},
	{"School Club", lucide.GraduationCap, backend.TemplateSchoolClub},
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

// newServerDialog is Discord's Create Your Server: what to start from,
// then the server's name.
func (m *Model) newServerDialog(u ggui.UI) {
	if m.session == nil {
		return
	}
	// The template chosen, or none while that is still asked.
	template := ggui.State(backend.GuildTemplate(""))
	name := ggui.State(u.Peek(m.Me).Name + "'s server")
	busy, failed := ggui.State(false), ggui.State("")
	var dialog ggui.OverlayHandle
	choice := func(label string, icon *icons.Glyph, t backend.GuildTemplate) ggui.Widget {
		return ui.ButtonWith(widget.Row(
			widget.Box(widget.Center(icon.Icon().Size(22).Color(blurple))).Size(40, 40).Radius(20).Fill(theme.Secondary),
			widget.Expanded(widget.Text(label).Size(16).Weight(ggui.WeightSemibold).Color(strongColor)),
			lucide.ChevronRight.Icon().Size(18).Color(theme.MutedFg),
		).Gap(12).Align(widget.AlignCenter), ggui.SetTo(template, t)).Outline().Start().Pad(10, 12).Radius(8).Name(label)
	}
	pick := func() ggui.Widget {
		rows := []ggui.Widget{
			widget.Text("Your server is where you and your friends hang out. Make yours and start talking.").Size(14).Color(theme.MutedFg),
			choice("Create My Own", lucide.Sparkles, backend.TemplateBlank),
			widget.Padding(widget.Text("Start from a template").Size(12).Weight(ggui.WeightSemibold).Color(theme.MutedFg), 8, 0, 0, 0),
		}
		for _, t := range serverTemplates {
			rows = append(rows, choice(t.name, t.icon, t.template))
		}
		return widget.Column(rows...).Gap(8).Stretch()
	}
	// The icon, if one was chosen: Discord's dashed circle to upload one.
	icon := ggui.State([]byte(nil)).WithEqual(func(a, b []byte) bool { return false })
	upload := ggui.View(icon, func(data []byte) ggui.Widget {
		var inside ggui.Widget = widget.Column(
			lucide.Camera.Icon().Size(22).Color(theme.MutedFg),
			widget.Text("UPLOAD").Size(11).Weight(ggui.WeightBold).Color(theme.MutedFg),
		).Gap(2).Align(widget.AlignCenter)
		name := "Upload a server icon"
		if len(data) > 0 {
			inside, name = widget.Column(
				lucide.CircleCheck.Icon().Size(22).Color(rgb(0x23a55a)),
				widget.Text("CHANGE").Size(11).Weight(ggui.WeightBold).Color(theme.MutedFg),
			).Gap(2).Align(widget.AlignCenter), "Change the server icon"
		}
		return widget.Center(ui.ButtonWith(widget.Box(widget.Center(inside)).Size(80, 80).Radius(40).Border(2, theme.Border), func(u ggui.UI) {
			m.choosePicture(u, "Choose an icon", iconPicture, func(u ggui.UI, _ string, picture []byte) { u.Set(icon, picture) })
		}).Ghost().Pad(0).Radius(40).Name(name))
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
		return widget.Column(
			widget.Text("Give your new server a personality with a name and an icon. You can always change it later.").Size(14).Color(theme.MutedFg),
			upload,
			widget.Text("Server Name").Size(14).Weight(ggui.WeightMedium),
			widget.Box(widget.TextInput(name).Name("Server Name").Style(ggui.TextStyle{Size: 16})).
				MinHeight(40).Pad(8, 12).Radius(8).Fill(theme.Bg).Border(1, theme.Border),
			ggui.View(failed, func(msg string) ggui.Widget {
				if msg == "" {
					return ggui.Empty()
				}
				return widget.Text(msg).Size(13).Color(theme.Destructive)
			}),
			widget.Padding(widget.Row(
				ui.Button("Back", ggui.SetTo(template, backend.GuildTemplate(""))).Ghost().BindDisabled(busy).Name("Back"),
				widget.Spacer(),
				ui.Button("Create", create).BindDisabled(unfit).Name("Create server"),
			).Align(widget.AlignCenter), 8, 0, 0, 0),
		).Gap(8).Stretch()
	}
	asked := ggui.Map(template, func(t backend.GuildTemplate) bool { return t == "" })
	dialog = u.Present(ui.Dialog("Create Your Server", ggui.If(asked, pick).Else(customize)).Name("Create Your Server").Width(440))
}
