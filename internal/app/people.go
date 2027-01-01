package app

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/platform"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/icons"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// Page is what the wide pane shows: a channel, the friends, or a page
// of the shown server.
type Page int

const (
	PageChat Page = iota
	PageFriends
	// PageRequests is those who ask to write to the account.
	PageRequests
	PageGuide
	PageRoles
	// PageBoosts is what the boosts of a server come to.
	PageBoosts
	// PageMembers is who is in a server.
	PageMembers
	// PageDiscover is Discord's Discover, which belongs to no server.
	PageDiscover
)

// do runs work of the session's away from the UI and then calls after,
// if it went well, or says in a notice what did not. It belongs to the
// client, not to the widget that asked, which may close meanwhile.
func (m *Model) do(failed string, work func(context.Context, backend.Session) error, after ggui.Action) {
	s := m.session
	if s == nil {
		return
	}
	m.port.Post(func(u ggui.UI) {
		u.Async(struct{}{}, func(ctx context.Context, _ struct{}) (struct{}, error) {
			ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
			defer cancel()
			return struct{}{}, work(ctx, s)
		}, func(u ggui.UI, _ struct{}, err error) {
			switch {
			case m.session != s:
			case err != nil:
				m.complain(u, failed, err)
			case after != nil:
				after(u)
			}
		})
	})
}

// withID adds to the entries of a menu the one that copies the ID of what
// the menu is of, for an account in developer mode, as Discord does.
func (m *Model) withID(entries []ui.MenuEntry, name string, id backend.ID) []ui.MenuEntry {
	if !m.shape.opts.Developer {
		// A menu does not end in a line.
		for len(entries) > 0 && entries[len(entries)-1] == ui.MenuSeparator() {
			entries = entries[:len(entries)-1]
		}
		return entries
	}
	return append(entries, ui.MenuSeparator(),
		ui.MenuItem(name, func(ggui.UI) { ggui.CurrentClipboard().Write(id.String()) }).Leading(glyph("id", 20)))
}

// OpenFriends shows the friends in place of a channel.
func (m *Model) OpenFriends(u ggui.UI) {
	if m.session == nil {
		return
	}
	if u.Peek(m.Guild) != backend.Home {
		m.showGuild(u, backend.Home)
	}
	m.showChannel(u, 0)
	u.Set(m.Page, PageFriends)
}

// refreshContacts reads the account's relations again.
func (m *Model) refreshContacts(u ggui.UI) {
	if m.session == nil {
		return
	}
	u.Set(m.Contacts, m.session.Contacts())
	m.countHome(u)
}

// RelationTo is what an account is to this one.
func (m *Model) RelationTo(u ggui.UI, id backend.ID) backend.Relation {
	return relationIn(u.Peek(m.Contacts), id)
}

func relationIn(cs []backend.Contact, id backend.ID) backend.Relation {
	for _, c := range cs {
		if c.User.ID == id {
			return c.Relation
		}
	}
	return backend.RelationNone
}

// SetRelation makes an account a friend, blocks it, or with RelationNone
// ends whatever it is.
func (m *Model) SetRelation(_ ggui.UI, id backend.ID, r backend.Relation) {
	m.do("That did not work", func(ctx context.Context, s backend.Session) error {
		return s.SetRelation(ctx, id, r)
	}, nil)
}

// setBlocked keeps an account away, or lets it write again, and says so.
func (m *Model) setBlocked(who backend.User, on bool) {
	to, done := backend.RelationNone, who.Name+" unblocked"
	if on {
		to, done = backend.RelationBlocked, who.Name+" blocked"
	}
	m.do("That did not work", func(ctx context.Context, s backend.Session) error { return s.SetRelation(ctx, who.ID, to) },
		func(u ggui.UI) { m.say(u, toastGood, done) })
}

// FriendAnswer is what came of the last friend request: nothing yet when
// both are empty.
type FriendAnswer struct{ sent, failed string }

// friendRefused is Discord's answer to a name that nobody can be asked by.
const friendRefused = "Hm, didn\u2019t work. Double check that the username is correct."

// AddFriend asks the account called what is typed to be a friend, with the
// note beside it.
func (m *Model) AddFriend(u ggui.UI) {
	name := strings.TrimPrefix(strings.TrimSpace(u.Peek(m.FriendDraft)), "@")
	if name == "" {
		return
	}
	if strings.ContainsFunc(name, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '.' || r == '\\')
	}) {
		u.Set(m.FriendAnswer, FriendAnswer{failed: friendRefused})
		return
	}
	note := strings.TrimSpace(strings.ReplaceAll(u.Peek(m.FriendNote), "\n", " "))
	m.attempt(func(ctx context.Context, s backend.Session) error {
		return s.Befriend(ctx, name, note)
	}, func(u ggui.UI, err error) {
		if err != nil {
			said := friendRefused
			var refused backend.Refused
			if errors.As(err, &refused) {
				said = string(refused)
			}
			u.Set(m.FriendAnswer, FriendAnswer{failed: said})
			return
		}
		u.Set(m.FriendDraft, "")
		u.Set(m.FriendNote, "")
		u.Set(m.FriendAnswer, FriendAnswer{sent: name})
	})
}

// MessageUser shows the direct messages with an account.
func (m *Model) MessageUser(_ ggui.UI, id backend.ID) { m.openDM(id, nil) }

// CallUser shows the direct messages with an account and calls it there.
func (m *Model) CallUser(_ ggui.UI, id backend.ID) {
	m.openDM(id, func(u ggui.UI, channel backend.ID) { m.JoinCall(u, channel) })
}

func (m *Model) openDM(id backend.ID, then func(ggui.UI, backend.ID)) {
	var channel backend.ID
	m.do("The conversation could not be opened", func(ctx context.Context, s backend.Session) (err error) {
		channel, err = s.OpenDM(ctx, id)
		return err
	}, func(u ggui.UI) {
		m.lastChannel[backend.Home] = channel
		u.Set(m.Page, PageChat)
		m.showGuild(u, backend.Home)
		if then != nil {
			then(u, channel)
		}
	})
}

// friendsTab is a tab of the friends page.
type friendsTab struct {
	label, empty string
	keep         func(backend.Contact) bool
}

func isFriend(c backend.Contact) bool   { return c.Relation == backend.RelationFriend }
func isIncoming(c backend.Contact) bool { return c.Relation == backend.RelationIncoming }
func isOutgoing(c backend.Contact) bool { return c.Relation == backend.RelationOutgoing }

// The tabs of the friends page. The last is where a friend is added.
var friendsTabs = []friendsTab{
	{"Online", "There are no friends online at this time. Check back later!", func(c backend.Contact) bool {
		return isFriend(c) && c.Status != backend.StatusOffline
	}},
	{"All", "There are no current friends. Click \u201cAdd Friend\u201d to send friend requests.", isFriend},
	{"Pending", "There are no pending friend requests. Click \u201cAdd Friend\u201d to send friend requests.", func(c backend.Contact) bool {
		return isIncoming(c) || isOutgoing(c)
	}},
}

// friendsAdd is the tab that adds a friend.
const friendsAdd = 3

// The looks of the friends page's tabs.
var (
	pillQuiet = buttonLook("pill", func(t *theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Hover: t.Secondary, Label: subtleColor, HoverLabel: strongColor}
	})
	pillShown = buttonLook("pill-shown", func(t *theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Fill: t.SidebarAccent, Hover: t.SidebarAccent, Label: strongColor, HoverLabel: strongColor}
	})
	pillBrand = buttonLook("pill-brand", func(t *theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Fill: thin(0x5764f3, 0x29), Hover: t.SidebarAccent, Label: brandColor, HoverLabel: brandColor}
	})
)

// headerIcon is the look of a button of a header's end: an icon of 20 in a square of
// 32 that brightens under the pointer, as Discord's do.
var headerIcon = buttonLook("header-icon", func(*theme.Theme) ui.ButtonStyle {
	return ui.ButtonStyle{Label: subtleColor, HoverLabel: strongColor}
})

func headerButton(icon, name string, act ggui.Action) ggui.Widget {
	return ui.Tooltip(widget.Box(ui.ButtonWith(glyph(icon, 20), act).Variant(headerIcon).Pad(6).Radius(8).Name(name)).Size(32, 32), name)
}

// friendsHeader is the head of the friends page: its name, its tabs beside
// it, of which only those with something in them show, and at the end the
// button that makes a group.
func friendsHeader(m *Model) ggui.Widget {
	type head struct {
		tab, asked int
		tabs       [friendsAdd]bool
	}
	now := ggui.Derived(func(r ggui.Read) head {
		cs := r.Get(m.Contacts)
		h := head{tab: r.Get(m.FriendsTab), asked: incoming(cs)}
		for i, t := range friendsTabs {
			h.tabs[i] = slices.ContainsFunc(cs, t.keep)
		}
		return h
	})
	return ggui.View(now, func(h head) ggui.Widget {
		var tabs []ggui.Widget
		for i, t := range friendsTabs {
			if !h.tabs[i] {
				continue
			}
			var label ggui.Widget = widget.Text(t.label).Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).NoWrap()
			if t.label == "Pending" && h.asked > 0 {
				label = widget.Row(label, mentionBadge(h.asked)).Gap(8).Align(widget.AlignCenter)
			}
			look := pillQuiet
			if h.tab == i {
				look = pillShown
			}
			tabs = append(tabs, widget.Box(ui.ButtonWith(label, ggui.SetTo(m.FriendsTab, i)).Variant(look).Pad(4, 12).Radius(8).
				Selected(h.tab == i).Name(t.label)).Height(32))
		}
		look := ui.ButtonPrimary
		if h.tab == friendsAdd {
			look = pillBrand
		}
		tabs = append(tabs, widget.Box(ui.ButtonWith(widget.Text("Add Friend").Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).NoWrap(),
			ggui.SetTo(m.FriendsTab, friendsAdd)).Variant(look).Pad(4, 12).Radius(8).Name("Add Friend")).Height(32))
		return widget.Row(
			// What a narrow window has no room for is scrolled to.
			widget.Expanded(widget.Scroll(widget.Row(
				glyph("person", 20).Color(channelColor),
				widget.Padding(headerTitle(ggui.Const("Friends")), 0, 12, 0, 6),
				widget.EmptyBox().Size(4, 4).Radius(2).Fill(theme.SidebarAccent),
				widget.Padding(widget.Row(tabs...).Gap(16).Align(widget.AlignCenter), 0, 0, 0, 12),
			).Align(widget.AlignCenter)).Horizontal().Bar(nil)),
			ggui.If(ggui.Map(m.window, func(s ggui.Size) bool { return s.W > 940 }), func() ggui.Widget {
				return headerButton("chat-new", "New Group DM", m.newMessageDialog)
			}),
		).Align(widget.AlignCenter)
	})
}

// friendsPage lists the account's friends, its requests, or adds a friend;
// beside it is what the friends are doing.
func friendsPage(m *Model) ggui.Widget {
	// What is searched for in each of the tabs is its own.
	queries := make([]*ggui.StateValue[string], len(friendsTabs))
	for i := range queries {
		queries[i] = ggui.State("")
	}
	lists := ggui.View(m.FriendsTab, func(tab int) ggui.Widget {
		if tab >= friendsAdd {
			return addFriendPage(m)
		}
		t, query := friendsTabs[tab], queries[tab]
		none := ggui.Map(m.Contacts, func(cs []backend.Contact) bool { return !slices.ContainsFunc(cs, t.keep) })
		return ggui.If(none, func() ggui.Widget {
			said := []ggui.Widget{widget.Text(t.empty).Size(16).LineHeight(1.25).Color(theme.MutedFg).Align(0.5)}
			if t.label == "All" {
				said = append(said, ui.Button("Add Friend", ggui.SetTo(m.FriendsTab, friendsAdd)).Name("Add a friend"))
			}
			return widget.Center(widget.Box(widget.Column(said...).Gap(20).Align(widget.AlignCenter)).MaxWidth(440))
		}).Else(func() ggui.Widget {
			find := field(widget.Row(
				lucide.Search.Icon().Size(16).Color(theme.Fg),
				widget.Expanded(widget.TextInput(query).Name("Search friends").Placeholder("Search").Style(ggui.TextStyle{Size: 16})),
			).Gap(11).Align(widget.AlignCenter), 40)
			return widget.Column(widget.Padding(find, 12, 16, 8, 24), widget.Expanded(friendsList(m, tab, query))).Stretch()
		})
	})

	// What the friends are doing is beside the list in a window that is wide
	// enough, and has some of a wider one.
	room := ggui.State(ggui.Size{})
	active := ggui.If(ggui.Map(m.window, func(s ggui.Size) bool { return s.W > 1200 }), func() ggui.Widget {
		return widget.Row(ui.Divider().Vertical(), activeNow(m, ggui.Map(room, func(s ggui.Size) float64 {
			return math.Round(min(420, max(360, s.W*.3))) - 1
		}))).Stretch()
	})
	return widget.Measured(widget.Row(widget.Expanded(lists), active).Stretch(), room)
}

// friendsList is the accounts of a tab that a query names.
func friendsList(m *Model, tab int, query ggui.Source[string]) ggui.Widget {
	type shown struct {
		query string
		cs    []backend.Contact
	}
	now := ggui.Derived(func(r ggui.Read) shown {
		return shown{strings.ToLower(strings.TrimSpace(r.Get(query))), r.Get(m.Contacts)}
	}).WithEqual(func(a, b shown) bool { return a.query == b.query && slices.Equal(a.cs, b.cs) })
	return ggui.View(now, func(s shown) ggui.Widget {
		var rows []ggui.Widget
		add := func(title string, keep func(backend.Contact) bool) {
			var found []ggui.Widget
			for _, c := range s.cs {
				if keep(c) && (s.query == "" || strings.Contains(strings.ToLower(c.User.Name), s.query) ||
					strings.Contains(strings.ToLower(c.User.Username), s.query)) {
					found = append(found, contactRow(m, c))
				}
			}
			if len(found) == 0 {
				return
			}
			rows = append(rows, widget.Padding(widget.Text(title+" \u2014 "+strconv.Itoa(len(found))).
				Size(14).LineHeight(18.0/14).Weight(ggui.WeightMedium).Color(theme.Fg), 16, 20, 16, 24))
			rows = append(rows, found...)
		}
		switch t := friendsTabs[tab]; t.label {
		case "Pending":
			add("Received", isIncoming)
			add("Sent", isOutgoing)
		case "All":
			add("All friends", t.keep)
		default:
			add(t.label, t.keep)
		}
		return widget.Scroll(widget.Padding(widget.Column(rows...).Stretch(), 0, 0, 8, 0))
	})
}

// addFriendPage asks an account to be a friend by its name.
func addFriendPage(m *Model) ggui.Widget {
	noName := ggui.Map(m.FriendDraft, isBlank)
	left := ggui.Map(m.FriendNote, func(s string) int { return friendNoteMost - utf8.RuneCountInString(s) })
	who, what := new(ggui.FocusRef), new(ggui.FocusRef)
	ask := widget.Row(
		widget.Expanded(widget.TextInput(m.FriendDraft).Name("Username").
			Placeholder("Enter a username").Style(ggui.TextStyle{Size: 16}).
			OnChange(func(string) { ggui.RunAction(ggui.SetTo(m.FriendAnswer, FriendAnswer{})) }).
			OnSubmit(func(string) { ggui.RunAction(m.AddFriend) })),
		ui.Button("Send Friend Request", m.AddFriend).BindDisabled(noName).Size(ui.ButtonSmall),
	).Gap(16).Align(widget.AlignCenter)
	note := widget.Column(
		widget.Box(widget.TextInput(m.FriendNote).Multiline().Name("Friend request note").Placeholder("Personalize your request (Optional)").
			Filter(func(s string) string { return cutTo(s, friendNoteMost) }).Style(ggui.TextStyle{Size: 16})).Height(41),
		widget.Padding(ggui.View(left, func(n int) ggui.Widget {
			tint := color.Color(subtleColor)
			if n <= 0 {
				tint = theme.Destructive
			}
			return widget.Align(widget.Text(strconv.Itoa(n)).Size(14).LineHeight(18.0 / 14).Color(tint)).Right()
		}), 6, 0, 0, 0),
	).Stretch()
	edge := ggui.Map(m.FriendAnswer, func(a FriendAnswer) color.Color {
		switch {
		case a.failed != "":
			return theme.Destructive
		case a.sent != "":
			return goodColor
		}
		return theme.InputBorder
	})
	answer := ggui.View(m.FriendAnswer, func(a FriendAnswer) ggui.Widget {
		text := func(c color.Color, spans ...widget.TextSpan) ggui.Widget {
			return widget.RichText(spans...).Size(14).LineHeight(18.0 / 14).Color(c)
		}
		switch {
		case a.failed != "":
			return text(theme.Destructive, widget.Span(a.failed))
		case a.sent != "":
			return text(goodColor, widget.Span("Success! Your friend request to "),
				widget.Span(a.sent).Weight(ggui.WeightBold), widget.Span(" was sent."))
		}
		return text(subtleColor, widget.Span("What you write here will also show up in your DM if you become friends."))
	})
	heading := func(s string) ggui.Widget {
		return widget.Text(s).Size(20).LineHeight(1.2).Weight(ggui.WeightSemibold).Color(strongColor)
	}
	under := func(s string) ggui.Widget {
		return widget.Text(s).Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).Color(theme.Fg)
	}
	discover := ui.ButtonWith(widget.Row(
		widget.Box(widget.Center(lucide.Compass.Icon().Size(24).Color(color.White))).Size(36, 36).Radius(8).Fill(statusOnline),
		widget.Text("Explore Discoverable Servers").Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).NoWrap(),
		lucide.ChevronRight.Icon().Size(20).Color(subtleColor),
	).Gap(8).Align(widget.AlignCenter), m.OpenDiscover).Variant(framedCard).Pad(10, 23, 10, 15).Radius(8).Name("Explore Discoverable Servers")
	return widget.Scroll(widget.Column(
		widget.Padding(widget.Column(
			heading("Add Friend"),
			widget.Padding(under("You can add friends with their Discord username."), 8, 0, 16, 0),
			widget.Box(widget.Column(
				reached(who, widget.Box(who.Attach(ask)).Height(55)),
				ui.Divider(),
				reached(what, widget.Padding(what.Attach(note), 12, 0)),
			).Stretch()).Pad(1, 13).Radius(16).Fill(inputFill).Border(1, theme.InputBorder).BindBorderColor(edge),
			widget.Padding(answer, 8, 0, 0, 0),
		).Stretch(), 20, 30),
		ui.Divider(),
		widget.Padding(widget.Column(heading("Other Places to Make Friends"),
			under("Find friends through other accounts or explore new communities.")).Gap(8).Stretch(), 20, 30),
		widget.Padding(widget.Align(discover).Left(), 0, 20, 20, 20),
	).Stretch())
}

// friendNoteMost is how long the note of a friend request may be.
const friendNoteMost = 120

// framedCard is the look of the way to the public servers.
var framedCard = buttonLook("framed-card", func(t *theme.Theme) ui.ButtonStyle {
	return ui.ButtonStyle{Hover: t.Secondary, Label: t.Fg, HoverLabel: t.Fg, Border: t.Border}
})

func incoming(cs []backend.Contact) int {
	n := 0
	for _, c := range cs {
		if c.Relation == backend.RelationIncoming {
			n++
		}
	}
	return n
}

// bareRow is the look of a row that draws its own ground.
var bareRow = buttonLook("bare-row", func(t *theme.Theme) ui.ButtonStyle {
	return ui.ButtonStyle{Label: t.Fg, HoverLabel: t.Fg}
})

// contactRow is one account of the friends page, with what can be done
// about it: 61 tall, over a line that hides while the pointer is there. The
// scrollbar has room of its own beside it.
func contactRow(m *Model, c backend.Contact) ggui.Widget {
	id, name := c.User.ID, c.User.Name
	hover := ggui.State(false)
	pending := isIncoming(c) || isOutgoing(c)
	line, lineColor := c.Activity, color.Color(theme.MutedFg)
	if c.Ignored {
		line = "Ignored"
	}
	label := "Open conversation with " + name
	act := func(u ggui.UI) { m.MessageUser(u, id) }
	switch {
	case pending:
		line, lineColor = c.User.Username, subtleColor
		label = "View pending friend request from " + name
		if isOutgoing(c) {
			label = "View pending friend request to " + name
		}
		act = func(u ggui.UI) { m.ShowProfile(u, c.User) }
	case line == "":
		line = statusName(c.Status)
	}
	row := ggui.View(hover, func(over bool) ggui.Widget {
		ground, circle := color.Color(color.Transparent), theme.Bg
		if over {
			ground, circle = theme.Secondary, theme.Sidebar
		}
		pic := livingFace(c.User, 32, hover)
		if isFriend(c) {
			pic = withStatus(pic, c.Status, theme.Bg)
		}
		style := c.User.Style()
		if !over {
			style.Effect, style.Colors = 0, nil // which shows under the pointer
		}
		names := []ggui.Widget{widget.Flexible(styledName(name, style, nameType{size: 16, line: 1.25, weight: ggui.WeightSemibold, lines: 1, moves: over}))}
		if over && !pending && c.User.Username != "" {
			names = append(names, widget.Padding(widget.Text(c.User.Username).Size(14).LineHeight(16.0/14).Weight(ggui.WeightMedium).NoWrap(), 0, 0, 0, 5))
		}
		if c.User.Tag != "" {
			names = append(names, widget.Padding(listTag(m, c.User), 0, 0, 0, 4))
		}
		button := func(icon ggui.Widget, label, name string, lit color.Color, act ggui.Action) ggui.Widget {
			look := buttonLook("contact", func(t *theme.Theme) ui.ButtonStyle {
				return ui.ButtonStyle{Fill: circle.In(t), Hover: circle.In(t), Label: subtleColor, HoverLabel: lit}
			})
			return ui.Tooltip(widget.Box(ui.ButtonWith(icon, act).Variant(look).Pad(8).Radius(18).Name(name)).Size(36, 36), label)
		}
		var buttons []ggui.Widget
		none := func(u ggui.UI) { m.SetRelation(u, id, backend.RelationNone) }
		switch {
		case isFriend(c):
			more := ui.MenuWith(lucide.EllipsisVertical.Icon().Size(20),
				ui.MenuItem("Start Voice Call", func(u ggui.UI) { m.CallUser(u, id) }),
				ui.MenuItem("Remove Friend", func(ggui.UI) { m.port.Post(func(u ggui.UI) { m.confirmUnfriend(u, c.User) }) }).Destructive(),
			).Name("More options for " + name)
			more.Trigger().Variant(buttonLook("contact-more", func(t *theme.Theme) ui.ButtonStyle {
				return ui.ButtonStyle{Fill: circle.In(t), Hover: circle.In(t), Label: subtleColor, HoverLabel: strongColor}
			})).Pad(8).Radius(18)
			buttons = append(buttons, button(glyph("chat", 20), "Message", "Message "+name, strongColor, act),
				ui.Tooltip(widget.Box(more).Size(36, 36), "More"))
		case isIncoming(c):
			buttons = append(buttons,
				button(lucide.Check.Icon(), "Accept", "Accept friend request from "+name, goodColor, func(u ggui.UI) { m.SetRelation(u, id, backend.RelationFriend) }),
				button(lucide.X.Icon(), "Ignore", "Ignore friend request from "+name, theme.Destructive, none))
		default:
			buttons = append(buttons, button(lucide.X.Icon().Size(20), "Cancel", "Cancel friend request to "+name, theme.Destructive, none))
		}
		var said ggui.Widget = widget.Text(line).Size(14).LineHeight(18.0 / 14).Weight(ggui.WeightMedium).Color(lineColor).NoWrap().Ellipsis()
		if doing := doingWords(c.Doing, !c.User.Bot, false, 14); doing != nil && isFriend(c) {
			said = doing
		}
		face := widget.Box(widget.Row(
			pic,
			widget.Expanded(widget.Column(
				widget.Row(names...).Align(widget.AlignCenter),
				said,
			).Stretch()),
			widget.EmptyBox().Width(float64(len(buttons)*46-10)),
		).Gap(12).Align(widget.AlignCenter)).Height(61).Pad(0, 10).Radius(8).Fill(ground)
		return widget.Stack(ui.ButtonWith(face, act).Variant(bareRow).Start().Pad(0).Radius(8).Name(label)).
			Over(widget.Align(widget.Row(buttons...).Gap(10)).Right(), ggui.EdgeInsets{Right: 10})
	})
	edge := ggui.View(hover, func(over bool) ggui.Widget {
		if over {
			return widget.EmptyBox().Height(1)
		}
		return ui.Divider()
	})
	return ui.ContextMenuFunc(widget.Within(widget.Column(
		widget.Padding(edge, 0, 35, 0, 30),
		widget.Padding(row, 0, 25, 0, 14),
	).Stretch()).OnHover(func(over bool) { ggui.RunAction(ggui.SetTo(hover, over)) }),
		func() []ui.MenuEntry { return m.userEntries(c.User) })
}

func (m *Model) confirmUnfriend(u ggui.UI, who backend.User) {
	m.confirm(u, "Remove '"+who.Name+"'", []widget.TextSpan{
		widget.Span("Are you sure you want to remove "), widget.Span(who.Name).Weight(ggui.WeightBold), widget.Span(" from your friends?"),
	}, "Remove Friend", func(u ggui.UI) { m.SetRelation(u, who.ID, backend.RelationNone) })
}

func statusName(s backend.Status) string {
	switch s {
	case backend.StatusInvisible:
		return "Invisible"
	case backend.StatusOnline, backend.StatusPhone:
		return "Online"
	case backend.StatusIdle:
		return "Idle"
	case backend.StatusDND:
		return "Do Not Disturb"
	}
	return "Offline"
}

// profileState is what a profile's dialog has to show. Until the profile
// arrives it is the name alone.
type profileState struct {
	loading bool
	err     string
	profile backend.Profile
}

// profileNow is a profile, and whether its account is blocked or ignored.
type profileNow struct {
	profileState
	away bool
}

// newProfileState is the profile of an account before anything of it is
// here. The same profile read again changes nothing that is shown.
func newProfileState(who backend.User) *ggui.StateValue[profileState] {
	return ggui.State(profileState{loading: true, profile: backend.Profile{User: who}}).
		WithEqual(func(a, b profileState) bool { return reflect.DeepEqual(a, b) })
}

// profileMenus say which menus of a profile are open. They outlive the
// buttons, which are made anew as more of the profile gets here: a menu
// opened before that stays open.
type profileMenus struct{ friend, more, moderate *ggui.StateValue[bool] }

func newProfileMenus() profileMenus {
	return profileMenus{friend: ggui.State(false), more: ggui.State(false), moderate: ggui.State(false)}
}

// The sizes of a profile, as Discord's own window of one is measured.
const (
	profileWidth        = 962
	profileHeight       = 800
	profileCard         = 400
	profileBannerHeight = 140
	profileFace120      = 120
	profileRing         = 8
)

// ShowProfile opens the profile of an account, as the shown server knows
// it.
func (m *Model) ShowProfile(u ggui.UI, who backend.User) { m.showProfile(u, who, false) }

// serverView is where a profile is seen from when its main one is shown: the
// server it can go back to, and the name it has there.
type serverView struct {
	guild backend.ID
	name  string
}

// showProfile does so at once if asked is true, or after asking whether an
// account that is blocked or ignored is to be seen.
func (m *Model) showProfile(u ggui.UI, who backend.User, asked bool) {
	m.showProfileIn(u, u.Peek(m.Guild), who, asked, serverView{})
}

// showProfileIn shows the profile as a server has it, or with Home the main
// one, which from may lead back from.
func (m *Model) showProfileIn(u ggui.UI, guild backend.ID, who backend.User, asked bool, from serverView) {
	if m.session == nil {
		return
	}
	m.noteOf = 0
	state := newProfileState(who)
	note := ggui.State("")
	var shown ggui.OverlayHandle
	dismiss := func() { shown.Dismiss() }
	s := m.session
	// What a change in the profile asks for again is read anew.
	reload := func() { m.loadProfile(s, guild, who, state, note, true) }
	view := m.askFirst(who, ggui.State(asked), func(why unheard, yes, never ggui.Action) ggui.Widget {
		return askInWindow(&profileFrame{}, m.profileLook(backend.Profile{User: who}).light, who, why, yes, never, ggui.Do(dismiss))
	}, func() ggui.Widget { return profileView(m, m.guildNow(guild), from, state, note, reload, dismiss) })
	shown = arrive(u, ggui.OverlaySpec{
		Layer: ggui.LayerModal, Modal: true, TrapFocus: true, DismissOnEsc: true, DismissOnScrim: true,
		Scrim: windowScrim,
		Build: func(func()) ggui.Widget { return view },
	})
	m.loadProfile(s, guild, who, state, note, false)
}

// profileKey names a profile that is kept: an account's, as a server
// shows it.
type profileKey struct{ guild, user backend.ID }

// keptProfile is a profile as Discord last gave it, and when.
type keptProfile struct {
	profile backend.Profile
	at      time.Time
}

const (
	// profileFresh is how long a kept profile is shown without asking
	// Discord for it again; an older one is shown too, and asked for
	// behind it.
	profileFresh = time.Minute
	// profilesKept is how many are kept at most.
	profilesKept = 500
)

// loadProfile shows a profile in state and note: at once the one kept
// from the last time it was asked for, if there is one, and then what
// Discord says now, unless the kept one is fresh. With force Discord is
// asked whatever is kept, as after a change to it.
func (m *Model) loadProfile(s backend.Session, guild backend.ID, who backend.User, state *ggui.StateValue[profileState], note *ggui.StateValue[string], force bool) {
	m.port.Post(func(u ggui.UI) {
		key := profileKey{guild, who.ID}
		kept, has := m.profiles[key]
		if has {
			u.Set(note, kept.profile.Note)
			u.Set(state, profileState{profile: kept.profile})
			if !force && m.Now().Sub(kept.at) < profileFresh {
				return
			}
		} else if g := s.Glimpse(guild, who.ID); g.User.ID.Valid() || len(g.Roles) > 0 || g.Activity != "" {
			// What is known already is shown while Discord is asked: who it
			// is here, its roles, what it is doing.
			if !g.User.ID.Valid() {
				g.User = who
			}
			u.Set(state, profileState{loading: true, profile: g})
		}
		show := func(u ggui.UI, p backend.Profile, err error) {
			switch {
			case err == nil:
				u.Set(note, p.Note)
				u.Set(state, profileState{profile: p})
			case !has: // a kept profile stays where a newer one could not be had
				u.Set(state, profileState{err: "Unable to load parts of profile", profile: backend.Profile{User: who}})
			}
		}
		// Asked for already, as by the start of a conversation and the
		// panel beside it, it is not asked for twice.
		if !force {
			waiting, asked := m.profileAsks[key]
			if m.profileAsks == nil {
				m.profileAsks = map[profileKey][]func(ggui.UI, backend.Profile, error){}
			}
			m.profileAsks[key] = append(waiting, show)
			if asked {
				return
			}
		}
		u.Async(who.ID, func(ctx context.Context, id backend.ID) (backend.Profile, error) {
			ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
			defer cancel()
			return s.Profile(ctx, guild, id)
		}, func(u ggui.UI, p backend.Profile, err error) {
			if s != m.session {
				return // of an account that was left meanwhile
			}
			if err == nil {
				m.keepProfile(key, p)
			}
			if force {
				show(u, p, err)
				return
			}
			for _, show := range m.profileAsks[key] {
				show(u, p, err)
			}
			delete(m.profileAsks, key)
		})
	})
}

// keepProfile keeps a profile for the next time it is shown.
func (m *Model) keepProfile(key profileKey, p backend.Profile) {
	if m.profiles == nil || len(m.profiles) >= profilesKept {
		m.profiles = map[profileKey]keptProfile{}
	}
	m.profiles[key] = keptProfile{profile: p, at: m.Now()}
}

// forgetProfile drops what is kept of an account's profile, in every
// server: it has changed.
func (m *Model) forgetProfile(user backend.ID) {
	for key := range m.profiles {
		if key.user == user {
			delete(m.profiles, key)
		}
	}
}

// bannerColors are the colors of Discord's stock avatars, which an account
// without a banner of its own has one of behind its picture.
var bannerColors = []color.Color{rgb(0x5865f2), rgb(0x757e8a), rgb(0x3ba55c), rgb(0xfaa61a), rgb(0xed4245), rgb(0xeb459e)}

func bannerColor(id backend.ID) color.Color {
	return bannerColors[(uint64(id)>>22)%uint64(len(bannerColors))]
}

// memberNow is the account as the shown channel's members have it, for
// whether it is around and what it is doing.
func memberNow(l backend.MemberList, id backend.ID) (backend.Member, bool) {
	for _, r := range l.Rows {
		if r.Section == "" && r.Member.User.ID == id {
			return r.Member, true
		}
	}
	return backend.Member{}, false
}

// profileSection is a part of a profile under its small heading.
func profileSection(title string, body ggui.Widget) ggui.Widget {
	return widget.Column(
		widget.Text(title).Size(12).LineHeight(16.0/12).Weight(ggui.WeightMedium).Color(subtleColor),
		body,
	).Gap(8).Stretch()
}

// profileView is a profile laid out as Discord's: the account's card, with
// its banner and its picture over it and what it says of itself under
// them, and beside the card what it is doing and what it has in common
// with this one. A profile with a theme is drawn in its colors throughout.
func profileView(m *Model, g backend.Guild, from serverView, state ggui.Source[profileState], note *ggui.StateValue[string], reload, dismiss func()) ggui.Widget {
	tab, menus, frame := ggui.State(0), newProfileMenus(), &profileFrame{}
	said := (*emptyWords)(nil)
	now := ggui.Derived(func(r ggui.Read) profileNow {
		st := r.Get(state)
		return profileNow{st, unheardIn(r.Get(m.Contacts), st.profile.User.ID) != heard}
	}).WithEqual(func(a, b profileNow) bool { return reflect.DeepEqual(a, b) })
	return ggui.View(now, func(now profileNow) ggui.Widget {
		st, p := now.profileState, now.profile
		look := m.profileLook(p)
		if said == nil {
			said = someWords(p.User.Name)
		}
		self := p.User.ID == m.self
		loaded := !st.loading && st.err == ""
		// The picture stands half over the banner.
		face := profileFace(m, st, profileFace120, profileRing, 24)
		head := widget.Stack(widget.Column(
			profileBanner(p, profileBannerHeight),
			widget.EmptyBox().Height(76),
		).Stretch()).Over(widget.Align(widget.Padding(face, 80-profileRing, 0, 0, 32-profileRing)).Left().Top()).
			Over(widget.Align(profileSaying(m, st, look)).Left().Top())

		handle := []ggui.Widget{widget.Text(p.User.Username).Size(14).LineHeight(18.0 / 14).Color(strongColor).NoWrap()}
		if p.Discrim != "" {
			handle[0] = widget.Text(p.User.Username + "#" + p.Discrim).Size(14).LineHeight(18.0 / 14).Color(strongColor).NoWrap()
		}
		if p.Pronouns != "" {
			handle = append(handle, widget.Padding(widget.EmptyBox().Size(4, 4).Radius(2).Fill(theme.Fg), 0, 1), widget.Text(p.Pronouns).Size(14).LineHeight(18.0/14).NoWrap())
		}
		// The server's tag and the badges follow the handle, as in Discord.
		if !p.User.Bot && p.User.Tag != "" {
			handle = append(handle, popoutTag(m, p.User))
		}
		handle = append(handle, profileBadges(m, p, look, 20))
		name, below := styledName(p.User.Name, m.shape.styleOf(p), nameType{size: 24, line: 32.0 / 24, weight: ggui.WeightSemibold, light: look.light, ink: theme.Fg, moves: true}), 0.0
		if p.User.Bot {
			// A bot's tag is by its name, and its handle a little lower.
			name, below = widget.Row(widget.Flexible(name), listTag(m, p.User)).Gap(4).Align(widget.AlignCenter), 8
		}
		parts := []ggui.Widget{widget.Column(name, widget.Wrap(handle...).Gap(6).RunGap(4).Align(widget.AlignCenter)).Gap(below).Stretch()}
		switch {
		case st.loading:
			parts = append(parts, widget.Row(ui.Spinner().Size(14).Name("Loading profile"), ui.Caption("Loading...")).Gap(8))
		case st.err != "":
			parts = append(parts, notWhole(st.err))
		}
		if now.away {
			parts = append(parts, m.awayNote(p.User, look, 12))
		}
		if p.Private {
			parts = append(parts, privateNote(p, look))
		}
		// The buttons come before what the account says of itself, as in
		// Discord.
		if !self {
			parts = append(parts, ggui.View(m.Contacts, func(cs []backend.Contact) ggui.Widget {
				var moderate ggui.Widget
				if loaded && !p.Joined.IsZero() { // a member still, and it is known what may be done
					if menu := moderateButton(m, g, p, reload, dismiss); menu != nil {
						menu.Popup().BindOpen(menus.moderate)
						moderate = menu
					}
				}
				return profileActions(m, p, relationIn(cs, p.User.ID), dismiss, moderate, m.otherView(p, g.ID, from, dismiss), menus)
			}))
		} else {
			buttons := []ggui.Widget{ui.ButtonWith(widget.Row(
				lucide.Pencil.Icon().Size(16), widget.Text("Edit Profile").NoWrap(),
			).Gap(6).Align(widget.AlignCenter), func(ggui.UI) {
				dismiss()
				m.port.Post(m.openProfiles)
			}).Name("Edit Profile")}
			if !p.Joined.IsZero() && g.May.Has(backend.MayRenameSelf) {
				buttons = append(buttons, ui.Button("Change Nickname", func(u ggui.UI) { m.nicknameDialog(u, g, p.User, p.Nick, reload) }).Secondary())
			}
			parts = append(parts, widget.Wrap(buttons...).Gap(8))
		}
		if p.Bio != "" {
			parts = append(parts, widget.Styled(messageBody(m, backend.Message{Content: p.Bio})).Size(14))
		}
		if !p.TimedOut.IsZero() {
			parts = append(parts, widget.Box(widget.Text("Timed out until "+p.TimedOut.Local().Format("January 2, 15:04")+".").
				Size(14).Color(theme.Destructive)).Pad(12).Radius(8).Fill(theme.Muted))
		}
		// When it came to Discord and, after the server's mark, to here.
		// Where there is no server there is no mark either.
		date := func(mark ggui.Widget, at time.Time) ggui.Widget {
			return widget.Row(mark, widget.Text(at.Local().Format("Jan 2, 2006")).Size(14).LineHeight(18.0/14).NoWrap()).Gap(4).Align(widget.AlignCenter)
		}
		var since ggui.Widget = widget.Text(p.User.ID.Time().Local().Format("Jan 2, 2006")).Size(14).LineHeight(18.0 / 14).NoWrap()
		if !p.Joined.IsZero() {
			since = widget.Row(
				date(widget.SVGFrom(art("discord")).Size(16, 16).Color(subtleColor), p.User.ID.Time()),
				widget.EmptyBox().Size(4, 4).Radius(2).Fill(subtleColor),
				date(serverFace(g.IconURL, g.Name, 16, 4), p.Joined),
			).Gap(8).Align(widget.AlignCenter)
		}
		came := "Member Since"
		if p.User.Bot {
			came = "Created On"
		}
		parts = append(parts, profileSection(came, since))
		if !p.FriendsSince.IsZero() {
			parts = append(parts, profileSection("Friends Since", widget.Text(p.FriendsSince.Local().Format("Jan 2, 2006")).Size(14).LineHeight(18.0/14).NoWrap()))
		}
		if len(p.Roles) > 0 {
			chips := make([]ggui.Widget, len(p.Roles))
			for i, r := range p.Roles {
				chips[i] = roleChip(r)
			}
			parts = append(parts, profileSection("Roles", widget.Wrap(chips...).Gap(4).RunGap(4)))
		}
		if len(p.Connections) > 0 {
			parts = append(parts, profileSection("Connections", widget.Padding(connectionRows(p.Connections), 4, 0, 0, 0)))
		}
		if !self && loaded {
			parts = append(parts, profileSection("Note (only visible to you)", noteField(m, p, note)))
		}
		facts := widget.Padding(widget.Column(parts...).Gap(24).Stretch(), 4, 32, 32, 32)
		// The card reaches to the foot of the window, and what the account
		// says of itself scrolls under its picture. In a narrow window it is
		// as high as it needs to be, and the window scrolls.
		framed := func(facts ggui.Widget, foot float64) ggui.Widget {
			return widget.Box(look.under(widget.Stack(widget.Column(head, facts).Stretch()).Over(profileEffect(m, p.Effect, profileCard)), look.card, profileBannerHeight, 0)).
				Corners(ggui.Corners{TopLeft: 16, TopRight: 16, BottomLeft: foot, BottomRight: foot}).Clip().Fill(theme.Card).Outline(1, barLine)
		}

		// Beside the card: what the account is doing, and what it has in
		// common with this one.
		activity := func(hold func(ggui.Widget) ggui.Widget) ggui.Widget {
			head, words := p.User.Name+" doesn't have any activity to share here", said.activity
			if self {
				head, words = "You don't have any activity here", "Connect your accounts to share your in-game status and activity. You're in control of what you share."
			}
			var write []ggui.Widget
			if !self && !p.User.Bot {
				write = append(write, ui.ButtonWith(widget.Row(
					glyph("chat", 16), widget.Text("Message").Size(14).LineHeight(18.0/14).Weight(ggui.WeightMedium).NoWrap(),
				).Gap(4).Align(widget.AlignCenter), func(u ggui.UI) {
					dismiss()
					m.MessageUser(u, p.User.ID)
				}).Secondary().Size(ui.ButtonSmall).Name("Write to "+p.User.Name))
			}
			return activityPane(m, p, look, hold, nothingHere(head, words, write...))
		}
		var tabs []string
		var panes []func(hold func(ggui.Widget) ggui.Widget) ggui.Widget
		if len(p.Widgets) > 0 {
			tabs = append(tabs, "Board")
			panes = append(panes, func(hold func(ggui.Widget) ggui.Widget) ggui.Widget {
				return hold(profileBoard(m, p.Widgets, look))
			})
		}
		tabs = append(tabs, "Activity")
		panes = append(panes, activity)
		if !self && loaded {
			friends := "No Mutual Friends"
			switch n := p.MutualFriends; n {
			case 0:
			case 1:
				friends = "1 Mutual Friend"
			default:
				friends = strconv.Itoa(n) + " Mutual Friends"
			}
			tabs = append(tabs, friends)
			panes = append(panes, func(hold func(ggui.Widget) ggui.Widget) ggui.Widget {
				if len(p.Friends) == 0 {
					if p.MutualFriends > 0 {
						return hold(widget.Text("Discord did not name them.").Size(14).Color(theme.MutedFg))
					}
					return nothingHere("You don't have any friends in common", said.friends)
				}
				rows := make([]ggui.Widget, len(p.Friends))
				for i, f := range p.Friends {
					rows[i] = sharedRow("Mutual friend "+f.Name, func(ggui.UI) {
						dismiss()
						m.port.Post(func(u ggui.UI) { m.ShowProfile(u, f) })
					}, adorned(picture(f.AvatarURL, f.Name, 40, 20), f, 40), f.Name, f.Username)
				}
				return hold(widget.Column(rows...).Gap(2).Stretch())
			})
			servers := "No Mutual Servers"
			switch n := len(p.Mutual); n {
			case 0:
			case 1:
				servers = "1 Mutual Server"
			default:
				servers = strconv.Itoa(n) + " Mutual Servers"
			}
			tabs = append(tabs, servers)
			panes = append(panes, func(hold func(ggui.Widget) ggui.Widget) ggui.Widget {
				if len(p.Mutual) == 0 {
					return nothingHere("You don't have any servers in common", said.servers)
				}
				rows := make([]ggui.Widget, len(p.Mutual))
				for i, mg := range p.Mutual {
					rows[i] = sharedRow("Mutual server "+mg.Name, func(ggui.UI) {
						dismiss()
						m.port.Post(func(u ggui.UI) { m.SelectGuild(u, mg.ID) })
					}, serverFace(mg.IconURL, mg.Name, 40, 12), mg.Name, mg.Nick)
				}
				return hold(widget.Column(rows...).Gap(2).Stretch())
			})
		}
		heads := make([]ggui.Widget, len(tabs))
		for i, name := range tabs {
			on := ggui.Map(tab, func(now int) bool { return min(now, len(tabs)-1) == i })
			bar := ggui.Map(on, func(on bool) color.Color {
				if on {
					return strongColor
				}
				return color.RGBA{}
			})
			heads[i] = ui.ButtonWith(widget.Column(
				widget.Padding(widget.Text(name).Size(14).LineHeight(1).Weight(ggui.WeightMedium).NoWrap(), 0, 0, 14, 0),
				widget.EmptyBox().Height(2).BindFill(bar),
			).Stretch(), ggui.SetTo(tab, i)).BindVariant(ggui.Map(on, func(on bool) *ui.ButtonVariant {
				if on {
					return tabShown
				}
				return tabQuiet
			})).Pad(0).Radius(0).Name(name).BindSelected(on)
		}
		// The bar of the shown one lies on the line under them all.
		names := widget.Stack(widget.Row(append(heads, widget.Spacer())...).Gap(24)).Under(widget.Align(widget.Column(ui.Divider()).Stretch()).Bottom())
		pane := func(hold func(ggui.Widget) ggui.Widget) ggui.Widget {
			return ggui.View(tab, func(now int) ggui.Widget { return panes[min(now, len(panes)-1)](hold) })
		}
		body := widget.Responsive(700,
			frame.columns(framed(widget.Expanded(widget.Scroll(facts)), 0), widget.Column(
				widget.Padding(names, 0, 16, 0, 0),
				widget.Expanded(pane(func(w ggui.Widget) ggui.Widget { return widget.Scroll(widget.Padding(w, 19, 16, 16, 0)) })),
			).Stretch()),
			widget.Scroll(widget.Padding(widget.Column(framed(facts, 16), names, pane(func(w ggui.Widget) ggui.Widget { return w })).Gap(24).Stretch(), 48, 32, 32, 48)),
		)
		shut := ui.ButtonWith(lucide.X.Icon().Size(16), ggui.Do(dismiss)).Secondary().Size(ui.ButtonIcon).Name("Close profile")
		var ground ggui.Widget = body
		if p.Private {
			ground = widget.Column(look.privateBand(), widget.Expanded(body)).Stretch()
		}
		if look.themed && p.Banner != "" {
			ground = widget.Stack(ground).Under(look.backdrop(p.Banner))
		}
		ground = look.under(ground, look.ground, 0, groundTall)
		return look.over(frame.window(widget.Box(widget.Stack(ground).Over(widget.Align(widget.Padding(shut, 8, 8, 0, 0)).Right().Top())).
			Fill(theme.Bg).Border(1, theme.Border)))
	})
}

// sharedRow is a friend or a server in common, which opens it.
func sharedRow(label string, open ggui.Action, pic ggui.Widget, name, under string) ggui.Widget {
	lines := []ggui.Widget{widget.Text(name).Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).NoWrap().Ellipsis()}
	if under != "" {
		lines = append(lines, widget.Text(under).Size(14).LineHeight(18.0/14).NoWrap().Ellipsis())
	}
	return ui.ButtonWith(widget.Row(pic, widget.Expanded(widget.Column(lines...).Stretch())).Gap(10).Align(widget.AlignCenter), open).
		Variant(sharedLook).Start().Pad(4).Radius(4).Name(label)
}

// notWhole warns that there is more of a profile than is shown.
func notWhole(text string) ggui.Widget {
	return widget.Box(widget.Row(
		glyph("warning", 16).Color(crownColor), widget.Expanded(widget.Text(text).Size(14).LineHeight(18.0/14)),
	).Gap(8).Align(widget.AlignCenter)).Pad(12).Radius(8).Fill(mentionedFill).Border(1, warnLine)
}

// nothingHere stands in the middle of a tab with nothing in it: that there
// is not, a word on that, and what may be done about it.
func nothingHere(head, words string, acts ...ggui.Widget) ggui.Widget {
	parts := []ggui.Widget{widget.Box(widget.Column(
		widget.Text(head).Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).Color(strongColor).Align(.5),
		widget.Text(words).Size(14).LineHeight(18.0/14).Align(.5),
	).Gap(8).Stretch()).Width(340)}
	if len(acts) > 0 {
		parts = append(parts, widget.Row(acts...).Gap(8))
	}
	return widget.Padding(widget.Center(widget.Column(parts...).Gap(24).Align(widget.AlignCenter)), 8, 16, 0, 0)
}

// The headings of a profile's tabs: the shown one is marked under it.
var (
	tabQuiet = buttonLook("tab-quiet", func(t *theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Label: subtleColor, HoverLabel: strongColor}
	})
	tabShown = buttonLook("tab-shown", func(t *theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Label: strongColor, HoverLabel: strongColor}
	})
	sharedLook = buttonLook("shared", func(t *theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Hover: rowTint, Label: theme.Fg, HoverLabel: theme.Fg}
	})
)

// addApp is the button that has a bot added to a server, on Discord's page
// for that.
func addApp(bot backend.ID, glyph *icons.Widget) ggui.Widget {
	page := "https://discord.com/oauth2/authorize?client_id=" + bot.String()
	return ui.ButtonWith(widget.Row(
		glyph.Size(16), widget.Text("Add App").Size(14).Weight(ggui.WeightMedium).NoWrap(),
	).Gap(4).Align(widget.AlignCenter), func(ggui.UI) { _ = platform.OpenURL(page) }).
		Secondary().Size(ui.ButtonSmall).Radius(8).Name("Add App")
}

// copyEntries are what there is to copy of an account.
func copyEntries(who backend.User, banner string) []ui.MenuEntry {
	entry := func(name, text string) ui.MenuEntry {
		return ui.MenuItem(name, func(ggui.UI) { ggui.CurrentClipboard().Write(text) })
	}
	out := []ui.MenuEntry{
		entry("Copy User ID", who.ID.String()),
		entry("Copy Profile Link", profileLink(who.ID)),
	}
	if who.AvatarURL != "" {
		out = append(out, entry("Copy Avatar Image Link", who.AvatarURL))
	}
	if banner != "" {
		out = append(out, entry("Copy Banner Image Link", banner))
	}
	return out
}

// noteField is this account's own note about another: plain words until
// the pointer is over them, that are written into where they stand.
func noteField(m *Model, p backend.Profile, note *ggui.StateValue[string]) ggui.Widget {
	over, saved := ggui.State(false), p.Note
	var field ggui.Widget = widget.TextInput(note).Lines(1).Name("Note").
		Style(ggui.TextStyle{Size: 14, LineHeight: 18.0 / 14}).
		OnCommit(func(text string) {
			if text == saved {
				return
			}
			saved = text
			m.do("The note was not saved", func(ctx context.Context, s backend.Session) error {
				return s.SetNote(ctx, p.User.ID, text)
			}, func(ggui.UI) { m.forgetProfile(p.User.ID) })
		})
	if m.noteOf == p.User.ID {
		field = widget.AutoFocus(field)
	}
	// An empty one is asked for in words that lean.
	asks := ggui.View(ggui.Map(note, func(s string) bool { return s == "" }), func(empty bool) ggui.Widget {
		if !empty {
			return ggui.Empty()
		}
		return widget.Text("Click to add a note").Size(14).LineHeight(18.0 / 14).Italic().Color(theme.MutedFg).NoWrap()
	})
	edge := ggui.Map(over, func(over bool) color.Color {
		if over {
			return theme.InputBorder
		}
		return color.Transparent
	})
	box := widget.Box(widget.Stack(field).Over(widget.Align(asks).Left().Top())).Pad(4, 7).Radius(8).Border(1, color.Transparent).BindBorderColor(edge)
	return widget.Transform(widget.Pointer(box).OnHover(func(on bool) { ggui.RunAction(ggui.SetTo(over, on)) })).Translate(-8, -8)
}

// otherView leads from the profile a server has of an account to its main
// one, and back. It is nil where there is no other.
func (m *Model) otherView(p backend.Profile, guild backend.ID, from serverView, dismiss func()) ui.MenuEntry {
	show := func(label, name string, guild backend.ID, from serverView) ui.MenuEntry {
		return ui.MenuItem(label, func(ggui.UI) {
			dismiss()
			m.port.Post(func(u ggui.UI) { m.showProfileIn(u, guild, p.User, true, from) })
		}).Description("AKA " + name)
	}
	switch {
	case from.guild.Valid():
		return show("View Per-server Profile", from.name, from.guild, serverView{})
	case guild != backend.Home && !p.Joined.IsZero():
		return show("View Main Profile", p.Main, backend.Home, serverView{guild, p.User.Name})
	}
	return nil
}

// profileActions are the buttons of a profile, by what the account is to
// this one: to write to it, what there is to do about being friends, and
// the rest under a menu, as Discord has them.
func profileActions(m *Model, p backend.Profile, r backend.Relation, dismiss func(), moderate ggui.Widget, view ui.MenuEntry, menus profileMenus) ggui.Widget {
	who := p.User
	if r == backend.RelationBlocked {
		return ggui.Empty() // the line over it has what there is to do
	}
	set := func(to backend.Relation) ggui.Action {
		return func(u ggui.UI) { m.SetRelation(u, who.ID, to) }
	}
	icon := func(name string, mark ggui.Widget, act ggui.Action) ggui.Widget {
		return ui.Tooltip(ui.ButtonWith(mark, act).Secondary().Size(ui.ButtonIcon).Name(name), name)
	}
	write := func(u ggui.UI) {
		dismiss()
		m.MessageUser(u, who.ID)
	}
	var buttons []ggui.Widget
	// To one who is no friend yet Discord offers that first, and writing
	// to it as the small button after.
	stranger := r == backend.RelationNone && !who.Bot
	switch {
	case who.Bot && r != backend.RelationBlocked:
		buttons = append(buttons, addApp(who.ID, lucide.ArrowUpRight.Icon()), icon("Message "+who.Name, glyph("chat", 16), write))
	case stranger:
		buttons = append(buttons, ui.ButtonWith(widget.Row(
			glyph("invite", 16), widget.Text("Add Friend").NoWrap(),
		).Gap(4).Align(widget.AlignCenter), set(backend.RelationFriend)).Name("Add Friend"),
			icon("Message "+who.Name, glyph("chat", 16), write))
	case r != backend.RelationBlocked:
		buttons = append(buttons, ui.ButtonWith(widget.Row(
			glyph("chat", 16), widget.Text("Message").NoWrap(),
		).Gap(4).Align(widget.AlignCenter), write).Name("Message "+who.Name))
	}
	// The menus open to the right of their buttons.
	menu := func(glyph *icons.Widget, name string, open *ggui.StateValue[bool], entries ...ui.MenuEntry) ggui.Widget {
		menu := ui.MenuWith(glyph.Size(16), entries...).Name(name + " " + who.Name)
		menu.Trigger().Secondary().Size(ui.ButtonIcon)
		menu.Popup().BindOpen(open).Side(widget.PopupRight).Gap(8)
		return menu
	}
	switch r {
	case backend.RelationNone:
	case backend.RelationFriend:
		buttons = append(buttons, ui.Tooltip(menu(lucide.UserCheck.Icon(), "Friends with", menus.friend, ui.MenuItem("Remove Friend", func(ggui.UI) {
			m.port.Post(func(u ggui.UI) { m.confirmUnfriend(u, who) })
		}).Destructive()), "Friend"))
	case backend.RelationIncoming:
		buttons = append(buttons, icon("Accept Friend Request", lucide.UserCheck.Icon().Size(16), set(backend.RelationFriend)))
	case backend.RelationOutgoing:
		buttons = append(buttons, icon("Cancel Friend Request", lucide.UserX.Icon().Size(16), set(backend.RelationNone)))
	}
	buttons = append(buttons, ui.Tooltip(menu(lucide.Ellipsis.Icon(), "More about", menus.more,
		m.profileEntries(p, r, view)...), "More"))
	if moderate != nil {
		buttons = append(buttons, moderate)
	}
	return widget.Wrap(buttons...).Gap(8)
}

// profileBanner is what is across the top of a profile: its banner, else
// its color, else as Discord has it the color its picture is mostly of.
func profileBanner(p backend.Profile, height float64) ggui.Widget {
	if p.Banner != "" || p.Accent != 0 {
		fill := bannerColor(p.User.ID)
		if p.Accent != 0 {
			fill = rgb(p.Accent & 0xffffff)
		}
		ground := widget.EmptyBox().Height(height).Fill(fill)
		if p.Banner == "" {
			return ground
		}
		return widget.Stack(ground).Over(widget.AsyncImage(p.Banner).Loader(loadImage).Fit(ggui.FitCover).Alt("Banner of " + p.User.Name))
	}
	url := p.User.AvatarURL
	if c, ok := pictureTints.Load(url); ok {
		return widget.EmptyBox().Height(height).Fill(c.(color.RGBA))
	}
	// Until the picture is read the banner is of the card's own ground.
	tint := ggui.State(color.RGBA{})
	ggui.RunAction(func(u ggui.UI) {
		u.Async(url, func(ctx context.Context, url string) (color.RGBA, error) {
			// Of 80 wide, as Discord has it: of another size the color is a
			// little another.
			img, err := loadImage(ctx, sizeIn.ReplaceAllString(url, "size=80"))
			if err != nil {
				return color.RGBA{}, err
			}
			return mostly(img), nil
		}, func(u ggui.UI, c color.RGBA, err error) {
			if err != nil {
				c = bannerColor(p.User.ID).(color.RGBA)
			}
			pictureTints.Store(url, c)
			u.Set(tint, c)
		})
	})
	return ggui.View(tint, func(c color.RGBA) ggui.Widget {
		if c.A == 0 {
			return widget.EmptyBox().Height(height).Fill(theme.Secondary)
		}
		return widget.EmptyBox().Height(height).Fill(c)
	})
}

// sizeIn finds the size in the address of a picture.
var sizeIn = regexp.MustCompile(`\bsize=\d+`)

// pictureTints are the colors pictures are mostly of, by their addresses.
var pictureTints sync.Map

// mostly is the color Discord takes a picture to be of. One that is seen
// through all over is black.
func mostly(img image.Image) color.RGBA {
	if c, ok := foremost(img); ok {
		return c
	}
	return color.RGBA{A: 0xff}
}

// profileFace is a profile's picture, ringed in the card's ground, with
// whether the account is around at its foot: as the profile says once it
// is here, and as the shown channel's members have it until then.
func profileFace(m *Model, st profileState, size, ring, dot float64) ggui.Widget {
	p := st.profile
	return ggui.View(m.Members, func(l backend.MemberList) ggui.Widget {
		var pic ggui.Widget = widget.Box(picture(backend.MovingFace(p.User.AvatarURL), p.User.Name, size, size/2)).
			Pad(ring).Radius(size/2 + ring).Fill(theme.Card)
		if p.User.Decoration != "" {
			// The frame is around the picture, not around its ring.
			pic = widget.Stack(pic).Over(withFrame(widget.EmptyBox().Size(size, size), p.User.Decoration, backend.MovingFrame(p.User.Decoration), size),
				ggui.EdgeInsets{Left: ring, Top: ring, Right: ring, Bottom: ring})
		}
		status, known := p.Status, !st.loading && st.err == ""
		if mem, ok := memberNow(l, p.User.ID); ok && !known {
			status, known = mem.Status, true
		}
		if !known || p.User.System {
			return pic
		}
		mark := statusMark(status, dot, ring, theme.Card)
		in := size/5 - 4 - dot/2 // its middle is further in the larger the picture
		return widget.Stack(pic).Over(widget.Align(widget.Padding(mark, 0, in, in, 0)).Right().Bottom())
	})
}

// cardGap is between a name and the card it opens, whose line is around it.
const cardGap = 7

// profilePopup makes anchor open the small card of an account beside it.
// anchor is given what opens the card.
func profilePopup(m *Model, who backend.User, side widget.PopupSide, anchor func(open ggui.Action) ggui.Widget) ggui.Widget {
	open := ggui.State(false)
	card := ggui.If(open, func() ggui.Widget { return profilePopout(m, who, ggui.SetTo(open, false)) })
	popup := widget.Popup(anchor(ggui.SetTo(open, true)), card).BindOpen(open).Side(side).Gap(cardGap)
	return ui.ContextMenuFunc(popup, func() []ui.MenuEntry { return m.userEntries(who) })
}

// userEntries are what the menu of an account offers, in the order of
// Discord's, and as there without icons.
func (m *Model) userEntries(who backend.User) []ui.MenuEntry {
	if who.ID == m.self {
		return m.withID([]ui.MenuEntry{m.posted("Profile", func(u ggui.UI) { m.ShowProfile(u, who) }), m.mentionEntry(who)}, "Copy User ID", who.ID)
	}
	if who.System {
		return m.withID([]ui.MenuEntry{m.posted("Profile", func(u ggui.UI) { m.ShowProfile(u, who) })}, "Copy User ID", who.ID)
	}
	var cur backend.Channel
	var chat bool
	ggui.RunAction(func(u ggui.UI) { cur, chat = u.Peek(m.Current), u.Peek(m.Page) == PageChat })
	if chat && cur.Kind == backend.KindDM && cur.Peer.ID == who.ID {
		return m.directEntries(cur, false)
	}
	entries := m.knowEntries(who, true)
	if chat {
		entries = slices.Insert(entries, 1, m.mentionEntry(who))
	}
	entries = append(append(entries, ui.MenuSeparator()), m.standingEntries(who, cur.GuildID)...)
	return m.withID(entries, "Copy User ID", who.ID)
}

// relationWith is how this account stands with another.
func (m *Model) relationWith(who backend.ID) (r backend.Relation) {
	ggui.RunAction(func(u ggui.UI) { r = relationIn(u.Peek(m.Contacts), who) })
	return r
}

// mentionEntry puts a mention of an account into the draft.
func (m *Model) mentionEntry(who backend.User) ui.MenuEntry {
	return ui.MenuItem("Mention", func(u ggui.UI) { m.mention(u, who) })
}

func (m *Model) mention(u ggui.UI, who backend.User) {
	draft := u.Peek(m.Draft)
	if draft != "" && !strings.HasSuffix(draft, " ") {
		draft += " "
	}
	u.Set(m.Draft, draft+"@"+cmp(who.Username, who.Name)+" ")
}

// relationEntries are to befriend an account or to end that, and to block
// it.
func (m *Model) relationEntries(who backend.User) []ui.MenuEntry {
	post := func(do func(ggui.UI)) ggui.Action { return func(ggui.UI) { m.port.Post(do) } }
	var entries []ui.MenuEntry
	if who.System {
		return nil
	}
	var r backend.Relation
	ggui.RunAction(func(u ggui.UI) { r = relationIn(u.Peek(m.Contacts), who.ID) })
	set := func(to backend.Relation) ggui.Action { return func(u ggui.UI) { m.SetRelation(u, who.ID, to) } }
	switch r {
	case backend.RelationNone:
		if !who.Bot {
			entries = append(entries, ui.MenuItem("Add Friend", set(backend.RelationFriend)))
		}
	case backend.RelationFriend:
		entries = append(entries, ui.MenuItem("Remove Friend", post(func(u ggui.UI) { m.confirmUnfriend(u, who) })))
	case backend.RelationIncoming:
		entries = append(entries, ui.MenuItem("Accept Friend Request", set(backend.RelationFriend)))
	case backend.RelationOutgoing:
		entries = append(entries, ui.MenuItem("Cancel Friend Request", set(backend.RelationNone)))
	}
	if r == backend.RelationBlocked {
		if !who.Bot {
			entries = append(entries, ui.MenuItem("Add Friend", nil).Disabled(true))
		}
		entries = append(entries, ui.MenuItem("Unblock", func(ggui.UI) { m.setBlocked(who, false) }))
	} else {
		entries = append(entries, m.ignoreEntry(who))
		entries = append(entries, ui.MenuItem("Block", post(func(u ggui.UI) { m.confirmBlock(u, who) })).
			Destructive())
	}
	return entries
}

// sendTo writes to an account in its direct messages, and shows them.
func (m *Model) sendTo(who backend.ID, text string) {
	var channel backend.ID
	m.do("The message was not sent", func(ctx context.Context, s backend.Session) error {
		c, err := s.OpenDM(ctx, who)
		if err != nil {
			return err
		}
		channel = c
		_, err = s.Send(ctx, c, backend.Outgoing{Content: text})
		return err
	}, func(u ggui.UI) {
		m.lastChannel[backend.Home] = channel
		u.Set(m.Page, PageChat)
		m.showGuild(u, backend.Home)
	})
}

// roleDot is a role's color, or gray for none.
func roleDot(c uint32) ggui.Widget {
	var dot color.Color = theme.MutedFg
	if c != 0 {
		dot = rgb(c)
	}
	return widget.EmptyBox().Size(10, 10).Radius(5).Fill(dot)
}

func roleChip(r backend.Role) ggui.Widget { return rolePill(r, 0) }

// roleMark is a role's dot: of its color, or for a gradient role of its
// colors from one side to the other.
func roleMark(r backend.Role) ggui.Widget {
	if r.Color2 == 0 {
		return roleDot(r.Color)
	}
	stops := gradientStops(r.Color, r.Color2, r.Color3)
	colors := make([]color.Color, len(stops))
	for i, c := range stops {
		colors[i] = c
	}
	return widget.EmptyBox().Size(10, 10).Radius(5).Gradient(ggui.LinearGradient(0, ggui.Stops(colors...)...))
}

// opensProfile makes a tap on w open an account's profile.
func opensProfile(m *Model, who backend.User, w ggui.Widget) ggui.Widget {
	return profilePopup(m, who, widget.PopupRight, func(open ggui.Action) ggui.Widget {
		return widget.Pointer(w).Cursor(ggui.CursorShapePointer).OnTap(open)
	})
}

// newMessageDialog picks friends to write to, as Discord's New Message
// does: one opens the direct message with them, more make a group.
func (m *Model) newMessageDialog(u ggui.UI) { m.pickFriends(u, 0) }

// pickFriends picks friends to write to. With the other of a direct
// message those picked make a group with them.
func (m *Model) pickFriends(u ggui.UI, with backend.ID) {
	friends := slices.DeleteFunc(slices.Clone(u.Peek(m.Contacts)), func(c backend.Contact) bool { return !isFriend(c) || c.User.ID == with })
	query := ggui.State("")
	picked := ggui.State([]backend.ID(nil))
	var dialog ggui.OverlayHandle
	// already is how many the group has before any are picked.
	already := 1
	if with.Valid() {
		already = 2
	}
	create := func(u ggui.UI) {
		ids := u.Peek(picked)
		if len(ids) == 0 {
			return
		}
		dialog.Dismiss()
		if with.Valid() {
			ids = append([]backend.ID{with}, ids...)
		}
		if len(ids) == 1 {
			m.MessageUser(u, ids[0])
			return
		}
		var channel backend.ID
		m.do("The group could not be made", func(ctx context.Context, s backend.Session) (err error) {
			channel, err = s.OpenGroup(ctx, ids)
			return err
		}, func(u ggui.UI) {
			m.lastChannel[backend.Home] = channel
			u.Set(m.Page, PageChat)
			m.showGuild(u, backend.Home)
		})
	}
	list := friendPicker(friends, query, picked, backend.GroupLimit-already)
	count := ggui.Map(picked, func(ids []backend.ID) string {
		return fmt.Sprintf("%d / %d member limit", len(ids)+already, backend.GroupLimit)
	})
	label := ggui.Map(picked, func(ids []backend.ID) string {
		if len(ids)+already > 2 {
			return "Create Group Message"
		}
		return "Create Message"
	})
	title := "New Message"
	if with.Valid() {
		title = "Add to DM"
	}
	dialog = modal{
		title: title,
		under: widget.TextOf(count).Size(16).LineHeight(1.25).Color(subtleColor),
		body: widget.Column(
			field(widget.AutoFocus(widget.TextInput(query).Name("Search friends").Placeholder("Search").Style(ggui.TextStyle{Size: 16})), 42),
			widget.Text("Add friends or server members to group DMs.").Size(12).LineHeight(16.0/12).Color(subtleColor),
		).Gap(4).Stretch(),
		more: widget.Box(list).Height(356), line: true,
		buttons: []*ui.ButtonWidget{
			ui.Button("Cancel", func(ggui.UI) { dialog.Dismiss() }).Secondary(),
			ui.ButtonWith(widget.TextOf(label).NoWrap(), create).BindName(label),
		},
	}.show(u)
}

// checkMark is the box of a choice that may be made with others, 20 to a
// side.
func checkMark(on bool) ggui.Widget {
	if on {
		return widget.Box(widget.Center(lucide.Check.Icon().Size(16).Color(color.White))).Size(20, 20).Radius(4).Fill(blurple)
	}
	return widget.EmptyBox().Size(20, 20).Radius(4).Fill(color.NRGBA{A: 0x14}).Border(1, checkEdge)
}

// checkEdge is the line around a box that is not checked.
var checkEdge = color.NRGBA{0x97, 0x97, 0x9f, 0xa3}

// field is a line to type in as Discord draws one.
func field(input ggui.Widget, height float64) ggui.Widget {
	return litField(height, widget.Box(widget.Row(widget.Expanded(input)).Align(widget.AlignCenter)).Height(height).Pad(0, 12))
}
