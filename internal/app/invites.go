package app

import (
	"context"
	"time"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// inviteAges and inviteUses are the limits Discord's own client offers.
var (
	inviteAges = []time.Duration{30 * time.Minute, time.Hour, 6 * time.Hour, 12 * time.Hour, 24 * time.Hour, 7 * 24 * time.Hour, 0}
	inviteUses = []int{0, 1, 5, 10, 25, 50, 100}
)

func ageLabel(d time.Duration) string {
	switch {
	case d == 0:
		return "Never"
	case d < time.Hour:
		return countOf(int(d/time.Minute), "minute")
	case d < 24*time.Hour:
		return countOf(int(d/time.Hour), "hour")
	}
	return countOf(int(d/(24*time.Hour)), "day")
}

func usesLabel(n int) string {
	if n == 0 {
		return "No limit"
	}
	return countOf(n, "use")
}

// aboutInvite says how long an invite lasts.
func aboutInvite(o backend.InviteOptions) string {
	switch {
	case o.MaxAge == 0 && o.MaxUses == 0:
		return "This link never expires, and any number of people can use it."
	case o.MaxAge == 0:
		return "This link expires after " + countOf(o.MaxUses, "use") + "."
	case o.MaxUses == 0:
		return "This link expires after " + ageLabel(o.MaxAge) + ", and any number of people can use it."
	}
	return "This link expires after " + ageLabel(o.MaxAge) + " or " + countOf(o.MaxUses, "use") + "."
}

// inviteTarget is the channel an invite to a server leads to: the shown
// one, or the one a shown thread is in, if the account may invite there,
// else the first it may, one to read before one to talk in. It is the zero
// channel where the account may not invite at all.
func inviteTarget(channels []backend.Channel, shown backend.ID) backend.Channel {
	for _, c := range channels {
		if c.ID == shown && c.Kind == backend.KindThread {
			shown = c.ParentID
			break
		}
	}
	var first backend.Channel
	for _, c := range channels {
		switch {
		case !c.CanInvite:
		case c.ID == shown:
			return c
		case !first.ID.Valid(), first.Kind.Speaks() && !c.Kind.Speaks():
			first = c
		}
	}
	return first
}

// inviteButton makes an invite to the shown server. It is there only where
// the account may.
func inviteButton(m *Model) ggui.Widget {
	can := ggui.Combine(m.Channels, m.Channel, func(chs []backend.Channel, shown backend.ID) bool {
		return inviteTarget(chs, shown).ID.Valid()
	})
	return ggui.If(can, func() ggui.Widget {
		return ui.Tooltip(ui.ButtonWith(lucide.UserPlus.Icon().Size(20).Color(theme.MutedFg), func(u ggui.UI) {
			m.inviteDialog(u, inviteTarget(u.Peek(m.Channels), u.Peek(m.Channel)))
		}).Ghost().Size(ui.ButtonIconSmall).Name("Invite People"), "Invite People")
	})
}

// inviteEntries are what a server's menu offers to invite to it: nothing
// where the account may not.
func (m *Model) inviteEntries(guild backend.ID) []ui.MenuEntry {
	if m.session == nil || !inviteTarget(m.session.Channels(guild), 0).ID.Valid() {
		return nil
	}
	return []ui.MenuEntry{ui.MenuItem("Invite People", func(ggui.UI) {
		m.port.Post(func(u ggui.UI) {
			if m.session != nil {
				m.inviteDialog(u, inviteTarget(m.session.Channels(guild), u.Peek(m.Channel)))
			}
		})
	}).Leading(lucide.UserPlus.Icon().Size(16))}
}

// inviteState is the link an invite's dialog shows, and what it was made
// with.
type inviteState struct {
	loading bool
	err     string
	link    string
	options backend.InviteOptions
	copied  bool
}

// inviteDialog makes an invite to a channel and shows its link. Another
// one is made only when asked for: each stays good until it runs out.
func (m *Model) inviteDialog(u ggui.UI, to backend.Channel) {
	s := m.session
	if s == nil || !to.ID.Valid() {
		return
	}
	server := ""
	for _, g := range u.Peek(m.Guilds) {
		if g.ID == to.GuildID {
			server = g.Name
		}
	}
	age, uses := ggui.State(backend.DefaultInvite.MaxAge), ggui.State(backend.DefaultInvite.MaxUses)
	state := ggui.State(inviteState{loading: true})
	create := func(u ggui.UI) {
		o := backend.InviteOptions{MaxAge: u.Peek(age), MaxUses: u.Peek(uses)}
		u.Set(state, inviteState{loading: true, options: o})
		m.port.Post(func(u ggui.UI) {
			u.Async(to.ID, func(ctx context.Context, id backend.ID) (string, error) {
				ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
				defer cancel()
				return s.CreateInvite(ctx, id, o)
			}, func(u ggui.UI, link string, err error) {
				if err != nil {
					u.Set(state, inviteState{err: "The link was not made: " + err.Error(), options: o})
					return
				}
				u.Set(state, inviteState{link: link, options: o})
			})
		})
	}
	link := ggui.View(state, func(st inviteState) ggui.Widget {
		var content ggui.Widget
		switch {
		case st.loading:
			content = widget.Text("Making a link...").Color(theme.MutedFg)
		case st.err != "":
			return widget.Text(st.err).Color(theme.Destructive)
		default:
			content = widget.Text(st.link).NoWrap().Ellipsis().Selectable()
		}
		label := "Copy"
		if st.copied {
			label = "Copied"
		}
		return widget.Row(
			widget.Expanded(widget.Box(content).Pad(8, 12).Radius(8).Fill(theme.Muted)),
			ui.Button(label, func(u ggui.UI) {
				ggui.CurrentClipboard().Write(st.link)
				st.copied = true
				u.Set(state, st)
			}).Leading(lucide.Copy.Icon().Size(16)).Name(label+" link").Disabled(st.link == ""),
		).Gap(8).Align(widget.AlignCenter)
	})
	about := ggui.Map(state, func(st inviteState) string {
		if st.link == "" {
			return ""
		}
		return aboutInvite(st.options)
	})
	// The same choices again would get the same link from Discord.
	same := ggui.Derived(func(r ggui.Read) bool {
		st := r.Get(state)
		return st.loading || st.err == "" && st.options == backend.InviteOptions{MaxAge: r.Get(age), MaxUses: r.Get(uses)}
	})
	u.Present(ui.Dialog("Invite People to "+server, widget.Column(
		ui.Caption("Anyone with the link can join. They arrive in "+to.Title()+"."),
		link,
		ui.CaptionOf(about),
		widget.Row(
			widget.Expanded(ui.Field("Expires after", ui.Select(age).Options(inviteAges).Format(ageLabel).Name("Expires after"))),
			widget.Expanded(ui.Field("Can be used", ui.Select(uses).Options(inviteUses).Format(usesLabel).Name("Can be used"))),
		).Gap(12),
	).Gap(12).Stretch()).Width(480).
		Footer(ui.Button("Make New Link", create).Outline().BindDisabled(same)))
	create(u)
}
