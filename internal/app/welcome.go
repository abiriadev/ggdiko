package app

import (
	"context"
	"image/color"
	"slices"
	"strings"
	"time"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/platform"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// welcome is how the channel of a server that is shown first begins: with
// the server, and while that is new with what to do about it. The zero
// welcome is any other channel's.
type welcome struct {
	server string
	// old is whether the server is no longer new, and mine whether the
	// account owns it.
	old, mine bool
	// invites, manages and writes are what the account may do there.
	invites, manages, writes bool
	// met, dressed, written and boosted are what is done already: someone
	// came, it has an icon, the account wrote, and someone boosted it.
	met, dressed, written, boosted bool
}

// serverNew is how long a server is new.
const serverNew = 7 * 24 * time.Hour

// welcomeTo is how c begins, the loaded messages of which are msgs.
func (m *Model) welcomeTo(r ggui.Read, c backend.Channel, msgs []backend.Message) welcome {
	guild := r.Get(m.Guild)
	if guild == backend.Home || !guild.Valid() {
		return welcome{}
	}
	if firstChannel(guild, r.Get(m.Channels)) != c.ID {
		return welcome{}
	}
	for _, g := range r.Get(m.Guilds) {
		if g.ID != guild {
			continue
		}
		w := welcome{server: g.Name, mine: g.Owned, old: m.Now().Sub(guild.Time()) > serverNew}
		if w.old {
			return w
		}
		me := r.Get(m.Me).ID
		w.invites, w.manages, w.writes = c.CanInvite, g.May&backend.MayManageServer != 0, !c.ReadOnly
		w.met, w.dressed, w.boosted = r.Get(m.Members).Total > 1, g.IconURL != "", g.Boosts > 0
		w.written = slices.ContainsFunc(msgs, func(msg backend.Message) bool { return msg.Author.ID == me && msg.System == "" })
		return w
	}
	return welcome{}
}

// startedURL is Discord's guide for those with a new server.
const startedURL = "https://support.discord.com/hc/en-us/articles/360045138571"

// welcomeRow is the beginning of a server. Discord also offers its own
// program, which there is nothing for here.
func welcomeRow(m *Model, w welcome) ggui.Widget {
	big := func(text string) ggui.Widget {
		return widget.Text(text).Size(32).LineHeight(1.25).Weight(ggui.WeightMedium).Color(strongColor).Align(.5)
	}
	note := "This is a brand new, shiny server."
	switch {
	case w.old:
		note = "This is the beginning of this server."
	case w.mine:
		note = "This is your brand new, shiny server."
	}
	var steps []ggui.Widget
	step := func(shown, done bool, icon ggui.Widget, title string, act ggui.Action) {
		if shown {
			steps = append(steps, welcomeStep(icon, title, done, func(ggui.UI) { m.port.Post(act) }))
		}
	}
	if !w.old {
		here := func(u ggui.UI) backend.Channel { return u.Peek(m.Current) }
		step(w.invites, w.met, glyph("invite", 24).Color(brandColor), "Invite your friends", func(u ggui.UI) { m.inviteDialog(u, here(u)) })
		step(w.manages, w.dressed, glyph("palette", 24).Color(rgb(0xff73fa)), "Personalize your server with an icon", func(u ggui.UI) { m.serverSettings(u, u.Peek(m.Guild)) })
		step(w.writes, w.written, glyph("chat", 24).Color(goodColor), "Send your first message", func(ggui.UI) { m.composer.Focus() })
		if w.manages {
			steps = append(steps, firstApp(m))
		}
		step(true, w.boosted, glyph("boost", 24).Color(boostPink), "Unlock perks for everyone with Boosts", m.OpenBoosts)
	}
	spans := []widget.TextSpan{widget.Span(note)}
	if len(steps) > 0 {
		spans = append(spans, widget.Span(" Here are some steps to help you get started. For more, check out our "),
			widget.Span("Getting Started guide").Color(linkColor).OnTap(func() { _ = platform.OpenURL(startedURL) }), widget.Span("."))
	}
	return widget.Padding(widget.Center(widget.Box(widget.Column(
		big("Welcome to"), big(w.server),
		widget.Padding(widget.RichText(spans...).Size(14).LineHeight(18.0/14).Align(.5), 8, 0, 12, 0),
		widget.Column(steps...).Gap(8).Stretch(),
	).Stretch()).Width(400)), 16, 16, 24, 16)
}

// firstApp is the step of adding an app to the server, which is taken once
// it has one.
func firstApp(m *Model) ggui.Widget {
	return ggui.Component(func(ggui.Build) ggui.Widget {
		has := ggui.State(false)
		var guild backend.ID
		ggui.RunAction(func(u ggui.UI) { guild = u.Peek(m.Guild) })
		var apps []backend.App
		m.attempt(func(ctx context.Context, s backend.Session) (err error) {
			apps, err = s.Apps(ctx, guild)
			return err
		}, func(u ggui.UI, err error) { u.Set(has, err == nil && len(apps) > 0) })
		return ggui.View(has, func(done bool) ggui.Widget {
			return welcomeStep(glyph("puzzle", 24).Color(brandColor), "Add your first app", done, func(ggui.UI) { m.port.Post(openApps) })
		})
	})
}

// welcomeStep is a step to take, or one that was taken, which is dim.
func welcomeStep(icon ggui.Widget, title string, done bool, act ggui.Action) ggui.Widget {
	end := ggui.Widget(lucide.ChevronRight.Icon().Size(24).Color(subtleColor))
	text := ggui.Widget(widget.Text(title).Size(14).LineHeight(18.0 / 14).Weight(ggui.WeightSemibold).Color(strongColor).NoWrap().Ellipsis())
	if done {
		end = widget.Opacity(widget.Box(widget.Center(lucide.Check.Icon().Size(16).Color(color.White))).Size(24, 24).Radius(12).Fill(rgb(0x3d9e60)), .6)
		icon, text = widget.Opacity(icon, .6), widget.Opacity(text, .6)
	}
	return ui.ButtonWith(widget.Box(widget.Row(icon, widget.Expanded(text), end).Gap(12).Align(widget.AlignCenter)).Height(56).Pad(0, 15), act).
		Variant(cardButton).Start().Pad(0).Radius(8).Name(title)
}

// seesAlone is whether nobody but the account sees a channel: it owns the
// server, and nobody else was let in.
func (m *Model) seesAlone(c backend.Channel) bool {
	if !c.Private || !c.CanPermit || m.session == nil || !m.guildNow(c.GuildID).Owned {
		return false
	}
	me := m.session.Me().ID
	if slices.ContainsFunc(m.session.Overwrites(c.ID), func(o backend.Overwrite) bool {
		return o.ID != c.GuildID && o.ID != me && o.Allow&backend.MayView != 0
	}) {
		return false
	}
	return !slices.ContainsFunc(m.session.Roles(c.GuildID), func(r backend.Role) bool { return r.Permissions&backend.MayAdminister != 0 })
}

// beginningMore is what a channel's beginning offers to those who may
// change it, or nil.
func beginningMore(m *Model, o opening) ggui.Widget {
	small := func(icon ggui.Widget, label string, act func(ggui.UI, backend.Channel)) ggui.Widget {
		return ui.Button(label, func(ggui.UI) { m.port.Post(func(u ggui.UI) { act(u, u.Peek(m.Current)) }) }).
			Leading(icon).Secondary().Size(ui.ButtonSmall).Radius(8)
	}
	edit := func() ggui.Widget { return small(glyph("pencil", 16), "Edit Channel", m.editChannel) }
	var parts []ggui.Widget
	switch {
	case o.private && o.permits:
		parts = append(parts, widget.Padding(widget.Row(small(glyph("members", 16), "Add members or roles", m.letInDialog), edit()).Gap(8), 12, 0, 0, 0))
		if o.alone {
			me := m.session.Me()
			parts = append(parts, widget.Padding(widget.Row(
				picture(me.AvatarURL, me.Name, 24, 12), widget.EmptyBox().Width(8),
				widget.RichText(widget.Span(me.Name), widget.Span(" (Only you can see this channel)").Color(theme.MutedFg)).Size(16).LineHeight(1.25),
			).Align(widget.AlignCenter), 16, 0, 6, 0))
		}
	case o.edits:
		parts = append(parts, widget.Padding(widget.Row(edit()), 12, 0, 0, 0))
	default:
		return nil
	}
	return widget.Column(parts...)
}

// letInDialog lets roles and members into a channel that is not for all.
func (m *Model) letInDialog(u ggui.UI, c backend.Channel) {
	if m.session == nil {
		return
	}
	var shown ggui.OverlayHandle
	failed, busy, query := ggui.State(""), ggui.State(false), ggui.State("")
	picked := ggui.State([]backend.ID(nil)).WithEqual(slices.Equal[[]backend.ID])
	found := ggui.State([]backend.MemberRecord(nil)).WithEqual(func(a, b []backend.MemberRecord) bool { return false })
	roles := m.session.Roles(c.GuildID)
	// Those picked stay who they are once the field asks for others.
	isMember := map[backend.ID]bool{}
	heading := func(text string) ggui.Widget {
		return widget.Box(widget.Align(widget.Text(text).Size(14).LineHeight(18.0/14).Weight(ggui.WeightSemibold)).At(0, 0)).Height(24)
	}
	rows := ggui.View(query, func(q string) ggui.Widget {
		if name, ok := strings.CutPrefix(strings.TrimSpace(q), "@"); ok {
			m.attempt(func(ctx context.Context, s backend.Session) error {
				list, err := s.SearchMembers(ctx, c.GuildID, name)
				if err == nil {
					m.port.Post(func(u ggui.UI) {
						if strings.TrimSpace(u.Peek(query)) == "@"+name {
							u.Set(found, list)
						}
					})
				}
				return err
			}, func(u ggui.UI, err error) {
				if err != nil {
					u.Set(failed, sentence(err))
				}
			})
			return ggui.View(found, func(list []backend.MemberRecord) ggui.Widget {
				out := []ggui.Widget{heading("Members")}
				for _, r := range list {
					isMember[r.User.ID] = true
					out = append(out, pickRow(picked, r.User.ID, r.User.Name, widget.Row(
						face(r.User, 24), widget.Text(r.User.Name).Size(14).Weight(ggui.WeightMedium).NoWrap(),
						widget.Expanded(widget.Text(r.User.Username).Size(14).Color(theme.MutedFg).NoWrap().Ellipsis()),
					).Gap(8).Align(widget.AlignCenter)))
				}
				return widget.Column(out...).Stretch()
			})
		}
		out := []ggui.Widget{heading("Roles")}
		for _, r := range roles {
			if strings.Contains(strings.ToLower(r.Name), strings.ToLower(strings.TrimSpace(q))) {
				out = append(out, pickRow(picked, r.ID, r.Name, widget.Row(roleMark(r), widget.Expanded(roleName(r))).Gap(10).Align(widget.AlignCenter)))
			}
		}
		if len(roles) == 0 {
			out = append(out, widget.Padding(widget.Text("You haven't created any roles yet").Size(14).Weight(ggui.WeightMedium).Color(theme.MutedFg), 8, 14))
		}
		return widget.Column(out...).Stretch()
	})
	may := backend.MayView
	if c.Kind == backend.KindVoice || c.Kind == backend.KindStage {
		may |= backend.MayConnect
	}
	shown = modal{
		title: "Add members or roles",
		body: widget.Column(
			widget.Row(widget.Spacer(), markOf(c, 20, strongColor), widget.Flexible(widget.Text(c.Name).Size(20).LineHeight(1.2).NoWrap().Ellipsis()), widget.Spacer()).Gap(4).Align(widget.AlignCenter),
			widget.EmptyBox().Height(8),
			litField(36, widget.Padding(widget.Align(widget.AutoFocus(hinted(hintColor, widget.TextInput(query).Name("Search roles and members").
				Placeholder("e.g. Moderators, @wumpus").Style(ggui.TextStyle{Size: 16})))).At(0, .5), 0, 10)),
			widget.Padding(widget.Text("Add individual members by starting with @, or type a role name").Size(12).LineHeight(16.0/12), 4, 0, 20, 0),
			widget.Box(widget.Scroll(widget.Padding(rows, 0, 10, 0, 0))).Height(320),
			said(failed),
		).Stretch(),
		line: true,
		buttons: []*ui.ButtonWidget{
			ui.Button("Cancel", func(ggui.UI) { shown.Dismiss() }).Secondary(),
			ui.Button("Done", func(u ggui.UI) {
				ids := u.Peek(picked)
				if len(ids) == 0 {
					shown.Dismiss()
					return
				}
				u.Set(busy, true)
				u.Set(failed, "")
				was := m.session.Overwrites(c.ID)
				m.attempt(func(ctx context.Context, s backend.Session) error {
					for _, id := range ids {
						o := backend.Overwrite{ID: id, Member: isMember[id]}
						if i := slices.IndexFunc(was, func(o backend.Overwrite) bool { return o.ID == id }); i >= 0 {
							o = was[i]
						}
						o.Allow, o.Deny = o.Allow|may, o.Deny&^may
						if err := s.SetOverwrite(ctx, c.ID, o); err != nil {
							return err
						}
					}
					return nil
				}, func(u ggui.UI, err error) {
					u.Set(busy, false)
					if err != nil {
						u.Set(failed, sentence(err))
						return
					}
					shown.Dismiss()
				})
			}).BindDisabled(busy),
		},
	}.show(u)
}
