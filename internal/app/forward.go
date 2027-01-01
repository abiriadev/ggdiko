package app

import (
	"context"
	"fmt"
	"image/color"
	"slices"
	"strings"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/markup"
)

// The limits of Discord's Forward To: how many places take a message at
// once, and how many are listed.
const (
	forwardMost   = 5
	forwardListed = 40
)

// forwardPlaces are where a message can be passed on to that a query
// names: first the channels shown last, then the direct messages, then the
// channels one can write in, the shown server's first. Friends there is no
// direct message with yet are found by a query only, and from, where the
// message is, is left out without one.
func forwardPlaces(all placeBook, query string, here, from backend.ID, visited []switchPlace, friends ...backend.Contact) []switchPlace {
	query = strings.ToLower(strings.TrimSpace(query))
	var out []switchPlace
	listed := map[backend.ID]bool{}
	if query == "" {
		listed[from] = true
	}
	add := func(p switchPlace) {
		if len(out) < forwardListed && !listed[p.key()] && !p.channel.ReadOnly && p.writable() &&
			(strings.Contains(strings.ToLower(p.name()), query) || strings.Contains(strings.ToLower(p.username()), query)) {
			listed[p.key()] = true
			out = append(out, p)
		}
	}
	for _, v := range visited {
		for _, p := range all.places {
			if p.channel.ID == v.channel.ID {
				add(p)
			}
		}
	}
	addAll := func(of func(switchPlace) bool) {
		for _, p := range all.places {
			if of(p) {
				add(p)
			}
		}
	}
	addAll(func(p switchPlace) bool { return p.guild.ID == backend.Home })
	if query != "" {
		known := map[backend.ID]bool{}
		for _, p := range all.places {
			if p.channel.Kind == backend.KindDM {
				known[p.channel.Peer.ID] = true
			}
		}
		for _, f := range friends {
			if isFriend(f) && !known[f.User.ID] {
				add(switchPlace{friend: f.User, status: f.Status})
			}
		}
	}
	if here != backend.Home {
		addAll(func(p switchPlace) bool { return p.guild.ID == here })
	}
	addAll(func(switchPlace) bool { return true })
	return out
}

// key tells the place from the others: its channel, or the friend.
func (p switchPlace) key() backend.ID {
	if p.friend.ID.Valid() {
		return p.friend.ID
	}
	return p.channel.ID
}

// writable is whether messages go to the place itself, as they do not to a
// forum.
func (p switchPlace) writable() bool {
	return p.friend.ID.Valid() || p.channel.Kind.Readable()
}

// slow is whether one must wait there between messages, so that it does not
// take a second one right away.
func (p switchPlace) slow() bool { return p.channel.Slowmode > 0 && !p.channel.CanManage }

// sharing is a dialog that sends something to places picked from a list, a
// message of one's own with it.
type sharing struct {
	title string
	// what shows the thing over the message, and tall is how high it is.
	what ggui.Widget
	tall float64
	// from is the channel it is in, if any.
	from backend.ID
	// link, when not empty, can be copied in the place of sending it.
	link string
	// send sends it to a channel, with the message, if there is one.
	send func(ctx context.Context, s backend.Session, to backend.ID, with string) error
	// done is the toast once it is sent, and failed what is said if not.
	done   toastKind
	failed string
}

// forwardDialog passes a message on, as Discord's Forward To does: where
// to is picked from a list, and a message of one's own may go with it.
func (m *Model) forwardDialog(u ggui.UI, msg backend.Message) {
	var said ggui.Widget = widget.Text("(an attachment)").Size(16).LineHeight(22.0 / 16).Color(theme.MutedFg)
	if previewText(m, msg.Content) != "" {
		b := &bodyBuilder{m: m, msg: msg, size: 16, ink: theme.MutedFg}
		said = b.line(onOneLine(markup.Parse(msg.Content)))
	}
	m.share(u, sharing{
		title: "Forward To", what: said, tall: 30, from: msg.ChannelID,
		done: toastSent, failed: "The message was not forwarded",
		send: func(ctx context.Context, s backend.Session, to backend.ID, with string) error {
			if err := s.Forward(ctx, to, msg); err != nil || with == "" {
				return err
			}
			_, err := s.Send(ctx, to, backend.Outgoing{Content: with})
			return err
		},
	})
}

// shareProfile sends the address of an account's profile, as Discord's
// Share Profile does.
func (m *Model) shareProfile(u ggui.UI, who backend.User, status backend.Status) {
	link := profileLink(who.ID)
	m.share(u, sharing{
		title: "Share Profile", link: link, tall: 42, done: toastGood, failed: "The profile was not shared",
		what: widget.Row(
			withStatus(picture(who.AvatarURL, who.Name, 40, 20), status, theme.Card),
			widget.Flexible(widget.Column(
				widget.Text(who.Name).Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).NoWrap().Ellipsis(),
				widget.Text(who.Username).Style(line18).Weight(ggui.WeightMedium).Color(theme.MutedFg).NoWrap().Ellipsis(),
			).Gap(4)),
		).Gap(12).Align(widget.AlignCenter),
		send: func(ctx context.Context, s backend.Session, to backend.ID, with string) error {
			_, err := s.Send(ctx, to, backend.Outgoing{Content: strings.TrimSpace(link + "\n" + with)})
			return err
		},
	})
}

// profileLink is the address of an account's profile.
func profileLink(who backend.ID) string { return "https://discord.com/users/" + who.String() }

func (m *Model) share(u ggui.UI, sh sharing) {
	if m.session == nil {
		return
	}
	here, friends, visited := u.Peek(m.Guild), u.Peek(m.Contacts), slices.Clone(m.visited)
	query, note := ggui.State(""), ggui.State("")
	picked := ggui.State([]switchPlace(nil)).WithEqual(func(a, b []switchPlace) bool { return false })
	var dialog ggui.OverlayHandle
	toggle := func(p switchPlace) ggui.Action {
		return func(u ggui.UI) {
			now := slices.Clone(u.Peek(picked))
			if i := slices.IndexFunc(now, func(have switchPlace) bool { return have.key() == p.key() }); i >= 0 {
				now = slices.Delete(now, i, i+1)
			} else if len(now) < forwardMost {
				now = append([]switchPlace{p}, now...)
				u.Set(query, "")
			}
			u.Set(picked, now)
		}
	}
	send := func(u ggui.UI) {
		to, with := u.Peek(picked), strings.TrimSpace(u.Peek(note))
		if len(to) == 0 {
			return
		}
		dialog.Dismiss()
		// A single place is gone to.
		if len(to) == 1 {
			m.port.Post(func(u ggui.UI) { m.goToPlace(u, to[0]) })
		}
		m.do(sh.failed, func(ctx context.Context, s backend.Session) error {
			for _, p := range to {
				id := p.channel.ID
				if !id.Valid() {
					var err error
					if id, err = s.OpenDM(ctx, p.friend.ID); err != nil {
						return err
					}
				}
				words := with
				if p.slow() {
					words = ""
				}
				if err := sh.send(ctx, s, id, words); err != nil {
					return err
				}
			}
			return nil
		}, func(u ggui.UI) { m.say(u, sh.done, "Message forwarded!") })
	}

	known := m.readPlaces(nil)
	type listing struct {
		read   bool
		places []switchPlace
	}
	found := ggui.Derived(func(r ggui.Read) listing {
		all, q := r.Get(known), r.Get(query)
		if all == nil {
			return listing{}
		}
		return listing{true, forwardPlaces(*all, q, here, sh.from, visited, friends...)}
	}).WithEqual(func(a, b listing) bool { return false })
	// What was found by a query and is not in the list without one heads
	// it, so that it can be seen and taken back.
	shown := ggui.Derived(func(r ggui.Read) listing {
		l := r.Get(found)
		if r.Get(query) != "" {
			return l
		}
		var over []switchPlace
		for _, p := range r.Get(picked) {
			if !slices.ContainsFunc(l.places, func(have switchPlace) bool { return have.key() == p.key() }) {
				over = append(over, p)
			}
		}
		return listing{l.read, append(over, l.places...)}
	}).WithEqual(func(a, b listing) bool {
		return a.read == b.read && slices.EqualFunc(a.places, b.places, func(a, b switchPlace) bool { return a.key() == b.key() })
	})
	full := ggui.Map(picked, func(to []switchPlace) bool { return len(to) >= forwardMost })
	list := ggui.View(shown, func(l listing) ggui.Widget {
		if !l.read {
			return widget.EmptyBox()
		}
		if len(l.places) == 0 {
			return widget.Padding(widget.Text("We searched far and wide. Unfortunately, no results were found.").Size(16).LineHeight(1.25).
				Color(theme.MutedFg).Align(.5), 28, 64)
		}
		rows := make([]ggui.Widget, len(l.places))
		for i, p := range l.places {
			on := ggui.Map(picked, func(to []switchPlace) bool {
				return slices.ContainsFunc(to, func(have switchPlace) bool { return have.key() == p.key() })
			})
			rows[i] = shareRow(p, on, full, toggle(p))
		}
		return widget.Scroll(widget.Padding(widget.Column(rows...).Stretch(), 12, 16))
	})

	none := ggui.IsEmpty(picked)
	label := ggui.Map(picked, func(to []switchPlace) string {
		if len(to) > 1 {
			return fmt.Sprintf("Send (%d)", len(to))
		}
		return "Send"
	})
	under := ggui.Map(full, func(full bool) string {
		if full {
			return fmt.Sprintf("Maximum %d places at once.", forwardMost)
		}
		return "Select where you want to share this message."
	})
	actions := []ggui.Widget{widget.Expanded(shareNote(m, note, send))}
	if sh.link != "" {
		actions = append(actions, ui.Tooltip(ui.ButtonWith(lucide.Link.Icon().Size(20), func(u ggui.UI) {
			ggui.CurrentClipboard().Write(sh.link)
			m.say(u, toastGood, "Link Copied!")
		}).Secondary().Size(tool40).Name("Copy Link"), "Copy Link"))
	}
	actions = append(actions, ui.ButtonWith(widget.Box(widget.Row(
		widget.TextOf(label).Size(16).Weight(ggui.WeightMedium).NoWrap(), glyph("send", 20),
	).Gap(4).Justify(widget.JustifyCenter).Align(widget.AlignCenter)).MinWidth(68), send).Size(ui.ButtonLarge).Pad(10, 16).BindDisabled(none).BindName(label))

	head := widget.Padding(widget.Column(
		widget.Text(sh.title).Size(20).LineHeight(1.2).Weight(ggui.WeightSemibold).Color(strongColor),
		widget.TextOf(under).Size(16).LineHeight(1.25).Color(subtleColor),
		widget.Padding(shareSearch(query), 16, 0, 0, 0),
	).Gap(8).Stretch(), 24, 24, 0, 24)
	quote := widget.Row(widget.EmptyBox().Size(4, sh.tall).Radius(2).Fill(theme.Border), widget.Expanded(widget.Box(widget.Align(sh.what).At(0, .5)).Height(sh.tall))).Gap(12)
	warning := ggui.View(ggui.Derived(func(r ggui.Read) string {
		var slow []string
		for _, p := range r.Get(picked) {
			if p.slow() {
				slow = append(slow, p.name())
			}
		}
		if len(slow) == 0 || sh.link != "" || strings.TrimSpace(r.Get(note)) == "" {
			return ""
		}
		what := "channel"
		if len(slow) > 1 {
			what = "channels"
		}
		return "The message you added will not be sent to slowmode " + what + ": " + strings.Join(slow, ", ") + "."
	}), func(text string) ggui.Widget {
		if text == "" {
			return ggui.Empty()
		}
		return widget.Padding(widget.Text(text).Style(line18).Color(crownColor), 8, 24, 0, 24)
	})
	dialog = modal{
		title: sh.title, width: 480, head: head, tall: true, flush: true,
		more: widget.Expanded(widget.Column(
			widget.Expanded(list),
			ui.Divider(),
			widget.Padding(quote, 16, 24, 0, 24),
			warning,
			widget.Padding(widget.Row(actions...).Gap(8).Align(widget.AlignCenter), 16, 24, 24, 24),
		).Stretch()),
	}.show(u)
}

// shareSearch is the field that looks for a place, with a cross to clear it
// once something is in it.
func shareSearch(query *ggui.StateValue[string]) ggui.Widget {
	clear := ggui.View(ggui.Map(query, func(s string) bool { return s != "" }), func(some bool) ggui.Widget {
		if !some {
			return ggui.Empty()
		}
		return ui.ButtonWith(glyph("circle-x", 20).Color(subtleColor), ggui.SetTo(query, "")).Variant(bareLook).Size(tool20).Name("Clear")
	})
	return inField(8, 10, lucide.Search.Icon().Size(20).Color(theme.Fg),
		widget.Expanded(widget.AutoFocus(widget.TextInput(query).Name("Search places").Placeholder("Search").Style(ggui.TextStyle{Size: 16}))), clear)
}

// shareNote is the message of one's own, which Enter sends with the rest.
func shareNote(m *Model, note *ggui.StateValue[string], send ggui.Action) ggui.Widget {
	const hint = "Add an optional message..."
	field := widget.TextInput(note).Lines(1).Name("Optional message").Placeholder(hint).Style(ggui.TextStyle{Size: 16, LineHeight: 22.0 / 16}).
		OnKey(func(ev ggui.KeyEvent) bool {
			if ev.Kind != ggui.KeyPress || ev.Key != ggui.KeyEnter || ev.Mods.Shift {
				return false
			}
			m.port.Post(send)
			return true
		})
	at := new(ggui.FocusRef)
	return widget.Box(widget.Row(
		widget.Expanded(reached(at, widget.Padding(at.Attach(field), 8, 0, 8, 16))),
		widget.Padding(widget.Box(emojiInto(m, glyph("emoji", 20).Color(subtleColor), note)).Size(32, 32), 0, 12, 0, 0),
	).Align(widget.AlignCenter)).MinHeight(40).Radius(8).Fill(inputFill).Border(1, theme.InputBorder)
}

// groupWith says who is in a group beside the account.
func groupWith(c backend.Channel) string {
	var names []string
	for _, name := range c.With {
		if name != "" {
			names = append(names, name)
		}
	}
	said := strings.Join(names, ", ")
	if more := c.Members - 1 - len(names); more > 0 && said != "" {
		said += ", and " + plural(more, "other", "others")
	}
	return cmp(said, plural(c.Members, "Member", "Members"))
}

// shareRow is a place to send to: what it is, and a box that is checked
// once it is picked. With as many picked as may be the others are faint.
func shareRow(p switchPlace, on, full ggui.Source[bool], act ggui.Action) ggui.Widget {
	direct := p.guild.ID == backend.Home
	var face ggui.Widget
	var under ggui.Widget
	note := func(text string) ggui.Widget {
		return widget.Text(text).Size(12).LineHeight(16.0 / 12).Color(subtleColor).NoWrap().Ellipsis()
	}
	switch {
	case p.friend.ID.Valid():
		face, under = withStatus(picture(p.friend.AvatarURL, p.friend.Name, 32, 16), p.status, theme.Card), note(p.friend.Username)
	case p.channel.Kind == backend.KindGroupDM:
		face, under = groupFace(p.channel, 32, theme.Card), note(groupWith(p.channel))
	case direct:
		face, under = withStatus(picture(p.channel.IconURL, p.channel.Name, 32, 16), p.channel.Status, theme.Card), note(p.username())
	default:
		badge := widget.Box(widget.Box(widget.Center(markOf(p.channel, 12, subtleColor))).Size(20, 20).Radius(10).Fill(color.NRGBA{0x97, 0x97, 0x9f, 0x33})).
			Pad(2).Radius(12).Fill(theme.Card)
		face = widget.Box(widget.Stack(widget.Align(serverFace(p.guild.IconURL, p.guild.Name, 24, 8)).Left().Top()).
			Over(nudged(widget.Align(badge).Right().Bottom(), 2, 2))).Size(32, 32)
		under = note(p.guild.Name)
		if p.channel.Kind == backend.KindThread && p.category != "" {
			under = widget.Row(glyph("hash", 12).Color(theme.Fg), note(p.category)).Gap(2).Align(widget.AlignCenter)
		}
	}
	row := widget.Row(
		face,
		widget.Expanded(widget.Column(
			widget.Text(p.name()).Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).NoWrap().Ellipsis(), under,
		).Stretch()),
		ggui.View(on, checkMark),
	).Gap(12).Align(widget.AlignCenter)
	shut := ggui.Combine(on, full, func(on, full bool) bool { return full && !on })
	return widget.Box(ui.ButtonWith(row, act).Ghost().Start().Pad(0, 8).Radius(8).
		BindDisabled(shut).Name("Send to " + p.name())).Height(48)
}
