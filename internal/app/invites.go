package app

import (
	"context"
	"maps"
	"strings"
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
		return ui.Tooltip(ui.ButtonWith(lucide.UserPlus.Icon().Size(20).Color(subtleColor), func(u ggui.UI) {
			m.inviteDialog(u, inviteTarget(u.Peek(m.Channels), u.Peek(m.Channel)))
		}).Ghost().Size(ui.ButtonIconSmall).Name("Invite to Server"), "Invite to Server")
	})
}

// inviteEntries are what a server's menu offers to invite to it: nothing
// where the account may not.
func (m *Model) inviteEntries(guild backend.ID) []ui.MenuEntry {
	if m.session == nil || !inviteTarget(m.session.Channels(guild), 0).ID.Valid() {
		return nil
	}
	return []ui.MenuEntry{ui.MenuItem("Invite to Server", func(ggui.UI) {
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
	// As Discord's: the friends, each with a button that sends the link
	// to them, over the link itself.
	query := ggui.State("")
	sent := ggui.State(map[backend.ID]bool(nil)).WithEqual(func(a, b map[backend.ID]bool) bool { return false })
	send := func(who backend.User) ggui.Action {
		return func(u ggui.UI) {
			link := u.Peek(state).link
			if link == "" {
				return
			}
			m.do("The invite was not sent", func(ctx context.Context, s backend.Session) error {
				dm, err := s.OpenDM(ctx, who.ID)
				if err != nil {
					return err
				}
				_, err = s.Send(ctx, dm, backend.Outgoing{Content: link})
				return err
			}, func(u ggui.UI) {
				done := maps.Clone(u.Peek(sent))
				if done == nil {
					done = map[backend.ID]bool{}
				}
				done[who.ID] = true
				u.Set(sent, done)
			})
		}
	}
	var friends []backend.User
	for _, c := range u.Peek(m.Contacts) {
		if c.Relation == backend.RelationFriend {
			friends = append(friends, c.User)
		}
	}
	type shown struct {
		query string
		ready bool
	}
	people := ggui.View(ggui.Derived(func(r ggui.Read) shown {
		return shown{strings.ToLower(strings.TrimSpace(r.Get(query))), r.Get(state).link != ""}
	}), func(v shown) ggui.Widget {
		var rows []ggui.Widget
		for _, who := range friends {
			if v.query != "" && !strings.Contains(strings.ToLower(who.Name), v.query) && !strings.Contains(strings.ToLower(who.Username), v.query) {
				continue
			}
			button := ggui.View(ggui.Map(sent, func(done map[backend.ID]bool) bool { return done[who.ID] }), func(done bool) ggui.Widget {
				if done {
					return ui.Button("Sent", nil).Outline().Size(ui.ButtonSmall).Disabled(true)
				}
				return ui.Button("Invite", send(who)).Outline().Size(ui.ButtonSmall).Disabled(!v.ready).Name("Invite " + who.Name)
			})
			rows = append(rows, widget.Row(
				picture(who.AvatarURL, who.Name, 32, 16),
				widget.Expanded(widget.Column(
					widget.Text(who.Name).Size(16).Weight(ggui.WeightMedium).NoWrap().Ellipsis(),
					widget.Text(who.Username).Size(12).Color(theme.MutedFg).NoWrap().Ellipsis(),
				).Gap(0).Stretch()),
				button,
			).Gap(12).Align(widget.AlignCenter))
		}
		if len(rows) == 0 {
			return widget.Padding(ui.Caption("No friends to invite here."), 8, 0)
		}
		return widget.Box(widget.Scroll(widget.Column(rows...).Gap(12).Stretch())).MaxHeight(200)
	})
	find := widget.Box(widget.Row(
		lucide.Search.Icon().Size(16).Color(theme.MutedFg),
		widget.Expanded(widget.TextInput(query).Name("Search for friends").Placeholder("Search for friends").Style(ggui.TextStyle{Size: 16})),
	).Gap(8).Align(widget.AlignCenter)).Height(40).Pad(0, 12).Radius(8).Fill(theme.Bg).Border(1, theme.Border)
	u.Present(ui.Dialog("Invite friends to "+server, widget.Column(
		widget.Text("Recipients will land in "+to.Title()).Size(14).Color(theme.MutedFg),
		find,
		people,
		ui.Divider(),
		widget.Text("Or, send a server invite link to a friend").Size(14).Weight(ggui.WeightMedium),
		link,
		ui.CaptionOf(about),
		widget.Row(
			widget.Expanded(ui.Field("Expires after", ui.Select(age).Options(inviteAges).Format(ageLabel).Name("Expires after"))),
			widget.Expanded(ui.Field("Can be used", ui.Select(uses).Options(inviteUses).Format(usesLabel).Name("Can be used"))),
		).Gap(12),
	).Gap(12).Stretch()).Width(480).Name("Invite friends").
		Footer(ui.Button("Make New Link", create).Outline().BindDisabled(same)))
	create(u)
}
