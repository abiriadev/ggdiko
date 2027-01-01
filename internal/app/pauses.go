package app

import (
	"context"
	"time"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// pauseTimes are the hours something of a server can be paused for.
var pauseTimes = []int{1, 2, 4, 6, 12, 24}

// pauseButton pauses the invites of a server, or opens them again.
func pauseButton(m *Model, guild backend.ID, look *ui.Variant[ui.ButtonStyle], size *ui.Variant[ui.ButtonSize]) ggui.Widget {
	return refreshing(func(again ggui.Action) ggui.Widget {
		now := ggui.State(backend.Pauses{})
		return ggui.Component(func(ggui.Build) ggui.Widget {
			var got backend.Pauses
			m.port.Post(func(ggui.UI) {
				m.attempt(func(ctx context.Context, s backend.Session) (err error) {
					got, err = s.Pauses(ctx, guild)
					return err
				}, func(u ggui.UI, err error) {
					if err == nil {
						u.Set(now, got)
					}
				})
			})
			return ggui.View(now, func(p backend.Pauses) ggui.Widget {
				open := func(u ggui.UI) { m.securityDialog(u, guild, p, again) }
				if p.Invites.After(m.Now()) {
					return ui.Button("Enable Invites", open).Size(size).Name("Enable Invites")
				}
				return ui.Button("Pause Invites", open).Variant(look).Size(size).Name("Pause Invites")
			})
		})
	})
}

// securityDialog is Discord's Security Actions: what of a server to pause,
// and for how long.
func (m *Model) securityDialog(u ggui.UI, guild backend.ID, was backend.Pauses, after ggui.Action) {
	type edit struct {
		hours             int
		invites, messages bool
	}
	first := edit{hours: 2, invites: was.Invites.After(m.Now()), messages: was.Messages.After(m.Now())}
	now := ggui.State(first)
	card := func(title, note string, on ggui.Binding[bool]) ggui.Widget {
		return widget.Box(widget.Row(
			widget.Expanded(widget.Column(
				widget.Text(title).Size(16).LineHeight(1.25).Weight(ggui.WeightSemibold).Color(strongColor),
				widget.Text(note).Style(plain18).Color(theme.MutedFg),
			).Gap(8).Stretch()),
			toggle(title, on, nil),
		).Gap(32).Align(widget.AlignStart)).Pad(12).Radius(12).Border(1, rowTint)
	}
	var shown ggui.OverlayHandle
	save := func(u ggui.UI) {
		e := u.Peek(now)
		until := func(on bool) time.Time {
			if !on {
				return time.Time{}
			}
			return m.Now().Add(time.Duration(e.hours) * time.Hour)
		}
		shown.Dismiss()
		m.do("The server was not changed", func(ctx context.Context, s backend.Session) error {
			return s.SetPauses(ctx, guild, backend.Pauses{Invites: until(e.invites), Messages: until(e.messages)})
		}, after)
	}
	shown = modal{
		title: "Security Actions", width: 480,
		body: widget.Column(
			tallSelect(ui.Select(of(now, func(e edit) int { return e.hours }, func(e *edit, v int) { e.hours = v })).Options(pauseTimes).
				Format(func(n int) string { return countOf(n, "hour") }).Name("Select a time")),
			card("Pause Invites", "Temporarily stop new members from joining this server via invite or vanity links.",
				of(now, func(e edit) bool { return e.invites }, func(e *edit, v bool) { e.invites = v })),
			card("Pause DMs", "Temporarily stop new direct messages from being sent between members in your server. Friends can still DM each other, moderators can still DM members, and your Apps can still DM members.",
				of(now, func(e edit) bool { return e.messages }, func(e *edit, v bool) { e.messages = v })),
		).Gap(16).Stretch(),
		buttons: []*ui.ButtonWidget{
			ui.Button("Cancel", func(ggui.UI) { shown.Dismiss() }).Secondary(),
			ui.Button("Save", save).BindDisabled(ggui.Equal(now, first)),
		},
	}.show(u)
}
