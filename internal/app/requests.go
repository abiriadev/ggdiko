package app

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/platform"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// requestsKey is the page of the message requests among the channels of
// the direct messages.
const requestsKey = "requests"

// requestsURL is where Discord's own client has the requests.
const requestsURL = "https://discord.com/message-requests"

// pendingRequests counts the requests that wait, which those taken for
// spam do not.
func pendingRequests(asked []backend.Channel) int {
	n := 0
	for _, c := range asked {
		if !c.Spam {
			n++
		}
	}
	return n
}

// OpenRequests shows the message requests in place of a channel.
func (m *Model) OpenRequests(u ggui.UI) {
	if m.session == nil {
		return
	}
	if u.Peek(m.Guild) != backend.Home {
		m.showGuild(u, backend.Home)
	}
	m.showChannel(u, 0)
	u.Set(m.Page, PageRequests)
}

// isRequest is whether a channel is one of the requests.
func (m *Model) isRequest(u ggui.UI, id backend.ID) bool {
	return slices.ContainsFunc(u.Peek(m.Requests), func(c backend.Channel) bool { return c.ID == id })
}

// answerRequest takes a request up, and with open shows it if it was the
// only one, or turns it down.
func (m *Model) answerRequest(c backend.Channel, accept, open bool) {
	m.do("The message request was not answered", func(ctx context.Context, s backend.Session) error {
		return s.AnswerRequest(ctx, c.ID, accept)
	}, func(u ggui.UI) {
		switch {
		case accept && open:
			m.lastChannel[backend.Home] = c.ID
			u.Set(m.Page, PageChat)
			m.showGuild(u, backend.Home)
		case !accept && u.Peek(m.Channel) == c.ID:
			m.OpenRequests(u)
		}
	})
}

// requestsRow is the way to the requests over the direct messages, while
// there are any.
func requestsRow(m *Model, shownKey ggui.Source[string]) ggui.Widget {
	some := ggui.Map(m.Requests, func(cs []backend.Channel) bool { return len(cs) > 0 })
	return ggui.If(some, func() ggui.Widget {
		return homeRow(m, "mail", "Message Requests", ggui.Equal(shownKey, requestsKey),
			ggui.View(ggui.Map(m.Requests, pendingRequests), func(n int) ggui.Widget {
				if n == 0 {
					return ggui.Empty()
				}
				return mentionBadge(n)
			}), m.OpenRequests)
	})
}

// requestsHeader is the head of the page: its name and its two tabs.
func requestsHeader(m *Model, spam *ggui.StateValue[bool]) ggui.Widget {
	type head struct {
		spam  bool
		count int
	}
	now := ggui.Combine(spam, m.Requests, func(spam bool, cs []backend.Channel) head { return head{spam, len(cs) - pendingRequests(cs)} })
	return ggui.View(now, func(h head) ggui.Widget {
		tab := func(label string, on, to bool) ggui.Widget {
			look := pillQuiet
			if on {
				look = pillShown
			}
			return widget.Box(ui.ButtonWith(widget.Text(label).Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).NoWrap(), ggui.SetTo(spam, to)).
				Variant(look).Pad(4, 12).Radius(8).Selected(on).Name(label)).Height(32)
		}
		second := "Spam"
		if h.count > 0 {
			second = fmt.Sprintf("Spam (%d)", h.count)
		}
		return widget.Row(
			glyph("mail", 20).Color(channelColor),
			widget.Padding(headerTitle(ggui.Const("Message Requests")), 0, 12, 0, 6),
			widget.EmptyBox().Size(4, 4).Radius(2).Fill(theme.SidebarAccent),
			widget.Padding(widget.Row(tab("Requests", !h.spam, false), tab(second, h.spam, true)).Gap(16).Align(widget.AlignCenter), 0, 0, 0, 12),
		).Align(widget.AlignCenter)
	})
}

// requestsKnown is what the page has read about those who ask.
type requestsKnown struct {
	last   map[backend.ID]backend.Message
	read   bool
	mutual map[backend.ID][]backend.MutualGuild
}

// requestsPage lists those who ask to write to the account.
func requestsPage(m *Model) ggui.Widget {
	return ggui.Component(func(b ggui.Build) ggui.Widget {
		spam := ggui.State(false)
		known := ggui.State(requestsKnown{}).WithEqual(func(a, b requestsKnown) bool { return false })
		asked := map[backend.ID]bool{}
		b.Watch(m.Requests, func(u ggui.UI, cs []backend.Channel) ggui.Cleanup {
			s := m.session
			var ids []backend.ID
			for _, c := range cs {
				if asked[c.ID] {
					continue
				}
				asked[c.ID] = true
				ids = append(ids, c.ID)
				u.Async(c.Peer.ID, func(ctx context.Context, who backend.ID) (backend.Profile, error) {
					return s.Profile(ctx, backend.Home, who)
				}, func(u ggui.UI, p backend.Profile, err error) {
					if err != nil {
						return // an account that is gone has none
					}
					now := u.Peek(known)
					if now.mutual == nil {
						now.mutual = map[backend.ID][]backend.MutualGuild{}
					}
					now.mutual[c.Peer.ID] = p.Mutual
					u.Set(known, now)
				})
			}
			if len(ids) == 0 {
				return nil
			}
			u.Async(ids, func(ctx context.Context, ids []backend.ID) (map[backend.ID]backend.Message, error) {
				return s.RequestPreviews(ctx, ids)
			}, func(u ggui.UI, got map[backend.ID]backend.Message, err error) {
				now := u.Peek(known)
				if now.last == nil {
					now.last = map[backend.ID]backend.Message{}
				}
				for id, msg := range got {
					now.last[id] = msg
				}
				now.read = now.read || err == nil
				u.Set(known, now)
			})
			return nil
		})
		type shown struct {
			spam bool
			cs   []backend.Channel
		}
		now := ggui.Combine(spam, m.Requests, func(spam bool, cs []backend.Channel) shown {
			return shown{spam, slices.DeleteFunc(slices.Clone(cs), func(c backend.Channel) bool { return c.Spam != spam })}
		}).WithEqual(func(a, b shown) bool { return a.spam == b.spam && slices.Equal(a.cs, b.cs) })
		list := ggui.View(now, func(s shown) ggui.Widget {
			if len(s.cs) == 0 {
				none := "There are no pending message requests. Here's Wumpus for now."
				if s.spam {
					none = "There are no spam requests. Here's Wumpus for now."
				}
				return widget.Center(widget.Box(widget.Text(none).Size(16).LineHeight(1.25).Color(theme.MutedFg).Align(0.5)).MaxWidth(440))
			}
			title := fmt.Sprintf("Pending Requests \u2014 %d", len(s.cs))
			if s.spam {
				title = fmt.Sprintf("Spam - %d", len(s.cs))
			}
			rows := []ggui.Widget{widget.Padding(widget.Text(title).Size(14).LineHeight(18.0/14).Weight(ggui.WeightMedium).Color(subtleColor), 0, 0, 10, 10)}
			for i, c := range s.cs {
				rows = append(rows, requestRow(m, c, i == 0, len(s.cs) == 1, known))
			}
			return widget.Scroll(widget.Padding(widget.Column(rows...).Stretch(), 24))
		})
		return widget.Column(
			widget.Box(requestsHeader(m, spam)).Height(headerHeight).Pad(0, 16, 0, m.shape.pad()+6),
			ui.Divider(),
			widget.Expanded(list),
		).Stretch()
	})
}

// requestRow is one who asks: under the pointer what was written, else the
// servers both are in, and the answers.
func requestRow(m *Model, c backend.Channel, first, alone bool, known ggui.Source[requestsKnown]) ggui.Widget {
	hover := ggui.State(false)
	ask := func(accept bool) ggui.Action { return func(ggui.UI) { m.answerRequest(c, accept, accept && alone) } }
	small := func(label string, act ggui.Action) *ui.ButtonWidget {
		return ui.Button(label, act).Size(ui.ButtonSmall).Radius(8).Name(label + " " + c.Peer.Name)
	}
	answers := []ggui.Widget{widget.Box(small("Decline", ask(false)).Secondary()).Height(32), widget.Box(small("Accept DM", ask(true))).Height(32)}
	gap := 16.0
	if c.Spam {
		gap = 8
		answers = []ggui.Widget{
			widget.Box(small("Accept DM", ask(true)).Secondary()).Height(32),
			// What a report asks is Discord's: it opens in the browser.
			widget.Box(small("Report Spam", func(ggui.UI) { _ = platform.OpenURL(requestsURL) }).Destructive()).Height(32),
		}
	}
	quiet := func(text string) *widget.TextWidget {
		return widget.Text(text).Size(14).LineHeight(18.0 / 14).Color(theme.MutedFg).NoWrap().Ellipsis()
	}
	type line struct {
		over bool
		k    requestsKnown
	}
	said := ggui.View(ggui.Combine(hover, known, func(over bool, k requestsKnown) line { return line{over, k} }).
		WithEqual(func(a, b line) bool { return false }), func(l line) ggui.Widget {
		if l.over {
			msg, ok := l.k.last[c.ID]
			switch {
			case ok && msg.Content != "":
				return previewLine(m, msg, theme.MutedFg)
			case ok:
				return quiet(noteBody(m, msg)).Italic()
			case l.k.read:
				return quiet("The last message was deleted.").Italic()
			}
			return quiet("")
		}
		in := l.k.mutual[c.Peer.ID]
		if len(in) == 0 {
			return quiet("No Mutual Servers")
		}
		var faces []ggui.Widget
		for _, g := range in[:min(len(in), 3)] {
			faces = append(faces, serverFace(g.IconURL, g.Name, 20, 6))
		}
		return widget.Padding(widget.Row(widget.Row(faces...).Gap(-4), quiet(plural(len(in), "Mutual Server", "Mutual Servers"))).Gap(4).Align(widget.AlignCenter), 4, 0, 0, 0)
	})
	at := ""
	if m.session != nil {
		at = shortAgo(m.session.LastActivity(c.ID), m.Now())
	}
	names := []ggui.Widget{widget.Flexible(widget.Text(c.Peer.Name).Size(16).LineHeight(1.25).Weight(ggui.WeightSemibold).Color(strongColor).NoWrap().Ellipsis())}
	if c.Peer.Username != "" && c.Peer.Username != c.Peer.Name {
		names = append(names, widget.Padding(widget.Text(c.Peer.Username).Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).Color(theme.MutedFg).NoWrap(), 0, 0, 0, 5))
	}
	names = append(names, widget.Padding(widget.Text(at).Size(12).LineHeight(16.0/12).Color(theme.MutedFg).NoWrap(), 0, 0, 0, 8))
	// The servers take more room than words do, and keep it.
	type state struct {
		over, mutual bool
	}
	row := ggui.View(ggui.Combine(hover, known, func(over bool, k requestsKnown) state { return state{over, len(k.mutual[c.Peer.ID]) > 0} }), func(s state) ggui.Widget {
		over, under := s.over, 18.0
		if s.mutual {
			under = 24
		}
		face := widget.Box(widget.Row(
			livingFace(c.Peer, 40, hover),
			widget.Expanded(widget.Padding(widget.Column(widget.Padding(widget.Row(names...).Align(widget.AlignCenter), 2, 0, 0, 0), widget.Box(said).Height(under)).Stretch(), 0, 16, 0, 12)),
			widget.Row(answers...).Gap(gap),
		).Align(widget.AlignCenter)).Pad(16, 10).Radius(8)
		if over {
			face.Fill(theme.Secondary)
		}
		return face
	})
	parts := []ggui.Widget{}
	if !first {
		parts = append(parts, ui.Divider())
	}
	// The page that asks is gone with it, and what it began to read would
	// be too.
	open := ui.ButtonWith(row, func(ggui.UI) { m.port.Post(func(u ggui.UI) { m.SelectChannel(u, c.ID) }) }).Variant(bareRow).Pad(0).Radius(8).Name("Message request from " + c.Peer.Name)
	parts = append(parts, open)
	return ui.ContextMenuFunc(widget.Within(widget.Column(parts...).Stretch()).OnHover(func(over bool) { ggui.RunAction(ggui.SetTo(hover, over)) }),
		func() []ui.MenuEntry { return m.userEntries(c.Peer) })
}

// How long a group is quiet to be one that is cleaned up, and how many are
// left at once.
const (
	groupQuiet  = 180 * 24 * time.Hour
	groupsAtOne = 1000
)

// cleanUpDialog leaves the groups nobody writes in any more, those that
// are checked.
func (m *Model) cleanUpDialog(u ggui.UI) {
	if m.session == nil {
		return
	}
	type quietGroup struct {
		c  backend.Channel
		at time.Time
	}
	var all []quietGroup
	for _, c := range m.session.Channels(backend.Home) {
		if c.Kind != backend.KindGroupDM {
			continue
		}
		if at := m.session.LastActivity(c.ID); m.Now().Sub(at) > groupQuiet {
			all = append(all, quietGroup{c, at})
		}
	}
	slices.SortStableFunc(all, func(a, b quietGroup) int { return a.at.Compare(b.at) })
	head := modal{
		title: "Clean Up Inactive Group DMs",
		under: widget.Text("Leave up to 1,000 Group DMs at once without notifying anyone. Only Group DMs inactive for ~6 months are shown.").
			Size(16).LineHeight(1.25).Color(subtleColor),
	}
	var shown ggui.OverlayHandle
	if len(all) == 0 {
		head.body = widget.Box(widget.Center(widget.Column(
			widget.Text("No Group DMs to Clean Up").Size(16).LineHeight(1.25).Weight(ggui.WeightMedium),
			widget.Text("Looks like everything is tidy already.").Size(14).LineHeight(18.0/14).Weight(ggui.WeightMedium).Color(theme.MutedFg),
		).Align(widget.AlignCenter))).Height(360)
		head.buttons = []*ui.ButtonWidget{ui.Button("Cancel", func(ggui.UI) { shown.Dismiss() }).Secondary()}
		shown = head.show(u)
		return
	}
	first := func(newest bool) []backend.ID {
		ids := make([]backend.ID, len(all))
		for i, g := range all {
			if newest {
				ids[len(all)-1-i] = g.c.ID
			} else {
				ids[i] = g.c.ID
			}
		}
		return ids[:min(len(ids), groupsAtOne)]
	}
	newest, picked := ggui.State(false), ggui.State(first(false))
	most := min(len(all), groupsAtOne)
	full := ggui.Map(picked, func(ids []backend.ID) bool { return len(ids) >= most })
	every := ggui.View(full, func(full bool) ggui.Widget {
		label := "Select All"
		switch {
		case full:
			label = "Unselect All"
		case len(all) > groupsAtOne:
			label = "Select 1,000"
		}
		return ui.ButtonWith(widget.Text(label).Size(14).LineHeight(18.0/14).Weight(ggui.WeightMedium).Color(brandColor), func(u ggui.UI) {
			if full {
				u.Set(picked, nil)
				return
			}
			u.Set(picked, first(u.Peek(newest)))
		}).Variant(bareRow).Pad(0).Name(label)
	})
	order := ui.MenuWith(widget.Row(
		widget.Text("Sort").Size(14).LineHeight(18.0/14).Weight(ggui.WeightMedium), lucide.ArrowUpDown.Icon().Size(12),
	).Gap(4).Align(widget.AlignCenter), ui.MenuRadio("Newest", newest, true), ui.MenuRadio("Oldest", newest, false)).Name("Sort Group DMs")
	order.Trigger().Variant(bareRow).Pad(0)
	head.body = widget.Row(order, widget.Spacer(), every).Align(widget.AlignCenter)
	rows := ggui.View(newest, func(newest bool) ggui.Widget {
		out := make([]ggui.Widget, len(all))
		for i, g := range all {
			c := g.c
			on := ggui.Map(picked, func(ids []backend.ID) bool { return slices.Contains(ids, c.ID) })
			row := ui.ButtonWith(widget.Row(
				groupFace(c, 32, theme.Card),
				widget.Expanded(widget.Column(
					widget.Text(c.Name).Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).Color(theme.Fg).NoWrap().Ellipsis(),
					widget.Text(plural(c.Members, "Member", "Members")).Size(12).LineHeight(16.0/12).Color(theme.MutedFg).NoWrap(),
				).Stretch()),
				ggui.View(on, checkMark),
			).Gap(12).Align(widget.AlignCenter), func(u ggui.UI) {
				now := slices.Clone(u.Peek(picked))
				if i := slices.Index(now, c.ID); i >= 0 {
					now = slices.Delete(now, i, i+1)
				} else if len(now) < groupsAtOne {
					now = append(now, c.ID)
				}
				u.Set(picked, now)
			}).Ghost().Start().Pad(6, 8).Radius(8).BindSelected(on).Name("Leave " + c.Name)
			if newest {
				i = len(all) - 1 - i
			}
			out[i] = row
		}
		return widget.Scroll(widget.Padding(widget.Column(out...).Stretch(), 14, 16, 16, 16))
	})
	head.more, head.line = widget.Box(rows).Height(372), true
	label := ggui.Map(picked, func(ids []backend.ID) string {
		switch len(ids) {
		case 0:
			return "Leave Group DMs Silently"
		case 1:
			return "Leave 1 Group DM Silently"
		}
		return fmt.Sprintf("Leave %d Group DMs Silently", len(ids))
	})
	head.buttons = []*ui.ButtonWidget{ui.ButtonWith(widget.TextOf(label).NoWrap(), func(u ggui.UI) {
		ids := u.Peek(picked)
		if len(ids) == 0 {
			return
		}
		m.do("Couldn't leave those Group DMs", func(ctx context.Context, s backend.Session) error { return s.LeaveGroups(ctx, ids) }, func(u ggui.UI) {
			shown.Dismiss()
			m.say(u, toastGood, "Left "+plural(len(ids), "Group DM", "Group DMs"))
			if slices.Contains(ids, u.Peek(m.Channel)) {
				m.OpenFriends(u)
			}
		})
	}).Destructive().BindName(label).BindDisabled(ggui.Map(picked, func(ids []backend.ID) bool { return len(ids) == 0 }))}
	shown = head.show(u)
}
