package app

import (
	"image/color"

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
	inviteAges = []time.Duration{30 * time.Minute, time.Hour, 6 * time.Hour, 12 * time.Hour, 24 * time.Hour, 7 * 24 * time.Hour, 30 * 24 * time.Hour, 0}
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
		return "Your invite link will never expire."
	case o.MaxAge == 0:
		return "Your invite link expires after " + countOf(o.MaxUses, "use") + "."
	case o.MaxUses == 0:
		return "Your invite link expires in " + ageLabel(o.MaxAge) + "."
	}
	return "Your invite link expires in " + ageLabel(o.MaxAge) + ", or after " + countOf(o.MaxUses, "use") + "."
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
func inviteButton(m *Model, ink color.Color) ggui.Widget {
	can := ggui.Combine(m.Channels, m.Channel, func(chs []backend.Channel, shown backend.ID) bool {
		return inviteTarget(chs, shown).ID.Valid()
	})
	return ggui.If(can, func() ggui.Widget {
		return ui.Tooltip(ui.ButtonWith(glyph("invite", 20).Color(ink), func(u ggui.UI) {
			m.inviteDialog(u, inviteTarget(u.Peek(m.Channels), u.Peek(m.Channel)))
		}).Variant(nameLook).Size(tool32).Name("Invite to Server"), "Invite to Server")
	})
}

// inviteEntries are what a server's menu offers to invite to it: nothing
// where the account may not.
func (m *Model) inviteEntries(guild backend.ID) []ui.MenuItemEntry {
	if m.session == nil || !inviteTarget(m.session.Channels(guild), 0).ID.Valid() {
		return nil
	}
	return []ui.MenuItemEntry{ui.MenuItem("Invite to Server", func(ggui.UI) {
		m.port.Post(func(u ggui.UI) {
			if m.session != nil {
				m.inviteDialog(u, inviteTarget(m.session.Channels(guild), u.Peek(m.Channel)))
			}
		})
	})}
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

// inviteHigh is how tall the dialog that invites is at most.
const inviteHigh = 800.0

// inviteDialog makes an invite to a channel, to send to friends or to copy.
func (m *Model) inviteDialog(u ggui.UI, to backend.Channel) { m.inviteTo(u, to, 0) }

// inviteTo is inviteDialog, with an event of the server that the link then
// leads to, or none.
func (m *Model) inviteTo(u ggui.UI, to backend.Channel, event backend.ID) {
	s := m.session
	if s == nil || !to.ID.Valid() {
		return
	}
	title, other := "Invite friends to "+m.guildNow(to.GuildID).Name, "Or, send a server invite link to a friend"
	if event.Valid() {
		title, other = "Invite friends to event", "Or, send an event invite link to a friend"
	}
	state := ggui.State(inviteState{loading: true, options: backend.DefaultInvite})
	create := func(u ggui.UI, o backend.InviteOptions) {
		u.Set(state, inviteState{loading: true, options: o})
		var link string
		m.attempt(func(ctx context.Context, s backend.Session) (err error) {
			link, err = s.CreateInvite(ctx, to.ID, o)
			return err
		}, func(u ggui.UI, err error) {
			if err != nil {
				u.Set(state, inviteState{err: "The link was not made: " + err.Error(), options: o})
				return
			}
			if event.Valid() {
				link += "?event=" + event.String()
			}
			u.Set(state, inviteState{link: link, options: o})
		})
	}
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
				return sendTo(ctx, s, who.ID, link)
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
	type offered struct {
		query string
		ready bool
	}
	people := ggui.View(ggui.Derived(func(r ggui.Read) offered {
		return offered{strings.ToLower(strings.TrimSpace(r.Get(query))), r.Get(state).link != ""}
	}), func(v offered) ggui.Widget {
		var rows []ggui.Widget
		for _, who := range friends {
			if v.query != "" && !strings.Contains(strings.ToLower(who.Name), v.query) && !strings.Contains(strings.ToLower(who.Username), v.query) {
				continue
			}
			button := ggui.View(ggui.Map(sent, func(done map[backend.ID]bool) bool { return done[who.ID] }), func(done bool) ggui.Widget {
				if done {
					return ui.Button("Sent", nil).Secondary().Size(ui.ButtonSmall).Disabled(true)
				}
				return ui.Button("Invite", send(who)).Secondary().Size(ui.ButtonSmall).Disabled(!v.ready).Name("Invite " + who.Name)
			})
			rows = append(rows, widget.Box(widget.Row(
				picture(who.AvatarURL, who.Name, 32, 16),
				widget.Expanded(widget.Column(
					widget.Text(who.Name).Size(16).LineHeight(1.25).Weight(ggui.WeightSemibold).NoWrap().Ellipsis(),
					widget.Text(who.Username).Size(12).LineHeight(16.0/12).Color(theme.MutedFg).NoWrap().Ellipsis(),
				).Gap(0).Stretch()),
				button,
			).Gap(10).Align(widget.AlignCenter)).Height(48))
		}
		if len(rows) == 0 {
			return widget.Padding(widget.Text("No friends to invite here.").Style(plain18).Color(subtleColor), 12, 24)
		}
		return widget.Scroll(widget.Padding(widget.Column(rows...).Stretch(), 8, 24, 8, 24))
	})
	edit := func() { m.port.Post(func(u ggui.UI) { m.inviteSettings(u, to, u.Peek(state).options, create) }) }
	about := ggui.View(state, func(st inviteState) ggui.Widget {
		if st.loading {
			return widget.EmptyBox().Height(16)
		}
		text := ""
		if st.err == "" {
			text = aboutInvite(st.options)
		}
		small := func(words string) *widget.TextWidget {
			return widget.Text(words).Size(12).LineHeight(16.0 / 12).NoWrap()
		}
		return widget.Row(
			small(text).Color(theme.MutedFg),
			ui.ButtonWith(small("Edit invite link."), func(ggui.UI) { edit() }).Variant(textLink).Pad(0).Radius(0).Name("Edit invite link"),
		).Gap(3)
	})
	mark, name := ggui.Widget(ggui.Empty()), to.Name
	if kindGlyph(to.Kind) != "" {
		mark = inked(to.Kind, 16, subtleColor)
	}
	var shown ggui.OverlayHandle
	shut := ui.ButtonWith(lucide.X.Icon().Size(20).Color(subtleColor), func(ggui.UI) { shown.Dismiss() }).Ghost().Pad(0).Radius(8).Name("Close")
	box := widget.Stack(widget.Box(widget.HugY(widget.Column(
		widget.Padding(widget.Column(
			widget.Text(title).Size(20).LineHeight(1.2).Weight(ggui.WeightSemibold).Color(strongColor).NoWrap().Ellipsis(),
			widget.Row(
				widget.Text("Recipients will land in ").Size(16).LineHeight(1.25).Color(subtleColor).NoWrap(), mark,
				widget.Flexible(widget.Text(name).Size(16).LineHeight(1.25).Color(subtleColor).NoWrap().Ellipsis()),
			).Gap(2).Align(widget.AlignCenter),
		).Gap(8).Stretch(), 24, 60, 24, 24),
		widget.Padding(findField(query, "Search for friends"), 0, 24),
		widget.Flexible(people),
		widget.EmptyBox().Height(1).Fill(rowTint),
		widget.Padding(widget.Column(
			fieldLabel(other),
			widget.Padding(copyLine(state), 0, 0, 8, 0),
			about,
		).Gap(8).Stretch(), 24),
	).Stretch())).Width(modalWidth).MaxHeight(inviteHigh).Radius(12).Clip().Fill(theme.Card).Border(1, theme.Border).Shadow(dialogShadow)).
		Over(widget.Align(widget.Box(shut).Size(40, 40)).At(1, 0), ggui.EdgeInsets{Top: 9, Right: 9})
	shown = present(u, "Invite friends", box)
	create(u, backend.DefaultInvite)
}

// copyLine is a field with a link, once there is one, and the button that
// copies it.
func copyLine(state *ggui.StateValue[inviteState]) ggui.Widget {
	return ggui.View(state, func(st inviteState) ggui.Widget {
		if st.err != "" {
			return widget.Text(st.err).Style(plain18).Color(theme.Destructive)
		}
		label := "Copy"
		if st.copied {
			label = "Copied"
		}
		button := ui.Button(label, func(u ggui.UI) {
			ggui.CurrentClipboard().Write(st.link)
			st.copied = true
			u.Set(state, st)
		}).Size(copyButton).Name(label + " link").Disabled(st.link == "")
		if st.copied {
			button = button.Variant(successButton)
		}
		return widget.Box(widget.Row(
			widget.Expanded(widget.Padding(widget.Text(st.link).Size(16).LineHeight(1.25).NoWrap().Ellipsis().Selectable(), 0, 0, 0, 10)), button,
		).Gap(10).Align(widget.AlignCenter)).Height(40).Pad(4).Radius(8).Fill(inputFill).Border(1, theme.InputBorder)
	})
}

// textLink is a button that looks like a link in a text.
var textLink = ui.NewVariant("text-link", func(*theme.Theme) ui.ButtonStyle {
	return ui.ButtonStyle{Label: linkColor, HoverLabel: linkColor, Underline: true}
})

var copyButton = ui.NewVariant("copy-link", func(*theme.Theme) ui.ButtonSize {
	return ui.ButtonSize{Height: 30, Pad: ggui.Insets(0, 20), Radius: 4}
})

// inviteSettings asks how long a link is to last and what it gives, and
// has another made.
func (m *Model) inviteSettings(u ggui.UI, to backend.Channel, was backend.InviteOptions, create func(ggui.UI, backend.InviteOptions)) {
	now := ggui.State(was).WithEqual(func(a, b backend.InviteOptions) bool { return false })
	age := of(now, func(o backend.InviteOptions) time.Duration { return o.MaxAge }, func(o *backend.InviteOptions, v time.Duration) { o.MaxAge = v })
	uses := of(now, func(o backend.InviteOptions) int { return o.MaxUses }, func(o *backend.InviteOptions, v int) { o.MaxUses = v })
	parts := []ggui.Widget{
		questioned("Expire After", false, tallSelect(ui.Select(age).Options(inviteAges).Format(ageLabel).Name("Expire After"))),
		questioned("Max Number of Uses", false, tallSelect(ui.Select(uses).Options(inviteUses).Format(usesLabel).Name("Max Number of Uses"))),
	}
	// A role can be given by who may give it otherwise.
	if g := m.guildNow(to.GuildID); g.May.Has(backend.MayManageRoles) && m.session != nil {
		names := map[backend.ID]string{}
		var offered []backend.ID
		for _, r := range m.session.Roles(to.GuildID) {
			if r.ID != to.GuildID && r.Below {
				offered, names[r.ID] = append(offered, r.ID), r.Name
			}
		}
		if len(offered) > 0 {
			roles := of(now, func(o backend.InviteOptions) []backend.ID { return o.Roles }, func(o *backend.InviteOptions, v []backend.ID) {
				// Discord gives no role to who is there for a while only.
				o.Roles, o.Temporary = v, o.Temporary && len(v) == 0
			})
			parts = append(parts, questioned("Roles (Optional)", false, tallSelect(ui.ComboboxMultiple(roles).Options(offered).Name("Roles").Placeholder("Select Roles").
				Format(func(id backend.ID) string { return names[id] }))))
		}
	}
	name, note := "Grant temporary membership", "Temporary members are automatically kicked when they disconnect unless a role has been assigned"
	lent := of(now, func(o backend.InviteOptions) bool { return o.Temporary }, func(o *backend.InviteOptions, v bool) {
		o.Temporary = v
		if v {
			o.Roles = nil
		}
	})
	if to.Kind.Speaks() {
		name, note = "Invite a Guest", "Guests are automatically kicked when they leave the voice channel. They cannot see other channels in the server."
		lent = of(now, func(o backend.InviteOptions) bool { return o.Guest }, func(o *backend.InviteOptions, v bool) { o.Guest = v })
	}
	parts = append(parts, widget.Row(widget.Expanded(label(name, note)), ui.Switch(lent, "").Name(name)).Gap(24).Align(widget.AlignStart))
	var shown ggui.OverlayHandle
	shown = modal{
		title: "Server invite link settings", body: widget.Column(parts...).Gap(20).Stretch(),
		buttons: []*ui.ButtonWidget{
			ui.Button("Cancel", func(ggui.UI) { shown.Dismiss() }).Secondary(),
			ui.Button("Generate a New Link", func(u ggui.UI) {
				shown.Dismiss()
				create(u, u.Peek(now))
			}),
		},
	}.show(u)
}
