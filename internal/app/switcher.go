package app

import (
	"image/color"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// The sizes of the quick switcher, as Discord's are measured.
const (
	switcherWidth = 680.0
	switcherField = 70.0
	switcherRow   = 34.0
	switcherList  = 236.0
	switcherMost  = 30
)

// switchPlace is somewhere the quick switcher goes: a channel, a direct
// message, or a server when channel is zero, or a friend there is no
// direct message with yet.
type switchPlace struct {
	guild    backend.Guild
	channel  backend.Channel
	friend   backend.User
	status   backend.Status // of friend
	category string
	// head, when not empty, is said over the place in the list.
	head string
}

func (p switchPlace) name() string {
	if p.friend.ID.Valid() {
		return p.friend.Name
	}
	if !p.channel.ID.Valid() {
		return p.guild.Name
	}
	return p.channel.Name
}

// visitedMost is how many of the channels shown before are listed.
const visitedMost = 5

// useRoom notes a channel as shown, for the quick switcher to offer it
// again.
func (m *Model) useRoom(p switchPlace) {
	m.visited = slices.DeleteFunc(m.visited, func(have switchPlace) bool { return have.channel.ID == p.channel.ID })
	m.visited = append([]switchPlace{p}, m.visited...)
	m.visited = m.visited[:min(len(m.visited), visitedMost+1)]
}

// placesBefore are the places to go to before anything is typed: the
// channels shown before this one, those that mention the account, and
// those with something new, each kind under a heading.
func placesBefore(known placeBook, visited []switchPlace, here backend.ID) []switchPlace {
	var before, mentions, unread []switchPlace
	listed := map[backend.ID]bool{here: true}
	for _, v := range visited {
		for _, p := range known.places {
			if p.channel.ID == v.channel.ID && !listed[p.channel.ID] {
				listed[p.channel.ID] = true
				before = append(before, p)
			}
		}
	}
	for _, p := range known.places {
		switch {
		case listed[p.channel.ID]:
		case p.channel.Mentions > 0:
			mentions = append(mentions, p)
		case p.channel.Unread && !p.channel.Muted:
			unread = append(unread, p)
		}
	}
	var out []switchPlace
	for _, part := range []struct {
		head   string
		places []switchPlace
	}{{"Previous Channels", before}, {"Mentions", mentions}, {"Unread Channels", unread}} {
		if len(part.places) > 0 {
			part.places[0].head = part.head
			out = append(out, part.places...)
		}
	}
	return out[:min(len(out), switcherMost)]
}

// placeBook is what the quick switcher looks through: every channel that
// can be shown, the direct messages first, and the servers. It is read once
// as the switcher opens: in an account of a hundred servers reading it
// takes longer than a frame may.
type placeBook struct {
	places []switchPlace
	guilds []backend.Guild
}

func readPlaces(s backend.Session) placeBook {
	if s == nil {
		return placeBook{}
	}
	out := placeBook{guilds: s.Guilds()}
	for _, g := range append([]backend.Guild{{ID: backend.Home, Name: "Direct Messages"}}, out.guilds...) {
		all := s.Channels(g.ID)
		named := map[backend.ID]string{}
		for _, c := range all {
			named[c.ID] = c.Name
		}
		for _, c := range all {
			if c.Kind.Opens() {
				out.places = append(out.places, switchPlace{guild: g, channel: c, category: named[c.ParentID]})
			}
		}
	}
	return out
}

// readPlaces reads them off the UI thread. It is nil until that is done,
// and then, which may be nil, is called.
func (m *Model) readPlaces(then ggui.Action) *ggui.StateValue[*placeBook] {
	known, s := ggui.State((*placeBook)(nil)), m.session
	go func() {
		all := readPlaces(s)
		m.port.Post(func(u ggui.UI) {
			u.Set(known, &all)
			if then != nil {
				then(u)
			}
		})
	}()
	return known
}

// switchPlaces are the places a query names, the best first. A query
// begins with "@" for people only, "#" for a channel to write in, "!" for
// one to talk in and "*" for a server, as Discord's does, and the list
// says so over it. friends are those of the account.
func switchPlaces(all placeBook, query string, here backend.ID, friends ...backend.Contact) []switchPlace {
	query = strings.ToLower(strings.TrimSpace(query))
	var kind byte
	if query != "" && strings.IndexByte("@#!*", query[0]) >= 0 {
		kind, query = query[0], strings.TrimSpace(query[1:])
	}
	type scored struct {
		switchPlace
		score int
	}
	var found []scored
	// A name that begins with the query comes before one that holds it,
	// what is unread before what is not, and the shown server's first.
	add := func(p switchPlace, unread bool, mentions int) {
		name := strings.ToLower(p.name())
		score := 0
		switch {
		case query == "":
		case strings.HasPrefix(name, query):
			score += 8
		case strings.Contains(name, query):
			score += 4
		case strings.Contains(strings.ToLower(p.username()), query):
			score += 2
		default:
			return
		}
		if mentions > 0 {
			score += 3
		}
		if unread {
			score += 2
		}
		if p.guild.ID == here {
			score++
		}
		found = append(found, scored{p, score})
	}
	known := map[backend.ID]bool{}
	for _, p := range all.places {
		of := byte('#')
		switch {
		case p.guild.ID == backend.Home:
			of = '@'
			known[p.channel.Peer.ID] = true
		case p.channel.Kind.Speaks():
			of = '!'
		}
		if kind == 0 || kind == of {
			add(p, p.channel.Unread, p.channel.Mentions)
		}
	}
	if kind == 0 || kind == '@' {
		for _, c := range friends {
			if c.Relation == backend.RelationFriend && !known[c.User.ID] {
				add(switchPlace{guild: backend.Guild{ID: backend.Home}, friend: c.User, status: c.Status}, false, 0)
			}
		}
	}
	if kind == 0 || kind == '*' {
		for _, g := range all.guilds {
			add(switchPlace{guild: g}, g.Unread, g.Mentions)
		}
	}
	slices.SortStableFunc(found, func(a, b scored) int { return b.score - a.score })
	out := make([]switchPlace, min(len(found), switcherMost))
	for i := range out {
		out[i] = found[i].switchPlace
	}
	if len(out) > 0 {
		out[0].head = map[byte]string{
			'@': "Searching All Users", '#': "Searching Text Channels", '!': "Searching Voice Channels", '*': "Searching Servers",
		}[kind]
	}
	return out
}

// username is the name of the account a place is a conversation with.
func (p switchPlace) username() string {
	if p.friend.ID.Valid() {
		return p.friend.Username
	}
	return p.channel.Peer.Username
}

// goToPlace shows a place of the quick switcher.
func (m *Model) goToPlace(u ggui.UI, p switchPlace) {
	if p.friend.ID.Valid() {
		m.MessageUser(u, p.friend.ID)
		return
	}
	if u.Peek(m.Guild) != p.guild.ID {
		m.SelectGuild(u, p.guild.ID)
	}
	if !p.channel.ID.Valid() {
		return
	}
	// The channels of a server just shown are known a turn later.
	m.port.Post(func(u ggui.UI) {
		m.SelectChannel(u, p.channel.ID)
		if u.Peek(m.Channel) != p.channel.ID && p.channel.Kind == backend.KindThread {
			m.OpenThread(u, p.channel.ID)
		}
	})
}

// OpenSwitcher opens the quick switcher: a field that finds a channel, a
// direct message or a server by its name and goes there.
func (m *Model) OpenSwitcher(u ggui.UI) {
	if m.session == nil || m.switcher != nil {
		return
	}
	query, at, scrolled := ggui.State(""), ggui.State(0), ggui.State(0.0)
	here, shown, friends, visited := u.Peek(m.Guild), u.Peek(m.Channel), u.Peek(m.Contacts), slices.Clone(m.visited)
	// Enter pressed before the places are read goes to the first of them
	// once they are, unless what is looked for changes or the switcher is
	// shut before that.
	var early bool
	var take func(u ggui.UI, i int)
	known := m.readPlaces(func(u ggui.UI) {
		if early {
			early = false
			take(u, 0)
		}
	})
	places := ggui.Derived(func(r ggui.Read) []switchPlace {
		q, all := r.Get(query), r.Get(known)
		switch {
		case all == nil:
			return nil
		case strings.TrimSpace(q) == "":
			return placesBefore(*all, visited, shown)
		}
		return switchPlaces(*all, q, here, friends...)
	})
	var overlay ggui.OverlayHandle
	shut := func() {
		early = false
		if m.switcher != nil {
			m.switcher = nil
			overlay.Dismiss()
		}
	}
	take = func(u ggui.UI, i int) {
		if u.Peek(known) == nil {
			early = true
			return
		}
		found := u.Peek(places)
		if i < 0 || i >= len(found) {
			return
		}
		shut()
		m.goToPlace(u, found[i])
	}
	field := widget.TextInput(query).Name("Quick switcher").Placeholder("Where would you like to go?").
		Style(ggui.TextStyle{Size: 20}).
		OnChange(func(string) {
			ggui.RunAction(func(u ggui.UI) {
				early = false
				u.Set(at, 0)
				u.Set(scrolled, 0)
			})
		}).
		OnSubmit(func(string) { ggui.RunAction(func(u ggui.UI) { take(u, u.Peek(at)) }) }).
		OnKey(func(ev ggui.KeyEvent) bool {
			if ev.Kind != ggui.KeyPress || ev.Key != ggui.KeyArrowUp && ev.Key != ggui.KeyArrowDown {
				return false
			}
			ggui.RunAction(func(u ggui.UI) {
				n, by := len(u.Peek(places)), 1
				if ev.Key == ggui.KeyArrowUp {
					by = -1
				}
				if n > 0 {
					now := (u.Peek(at) + by + n) % n
					u.Set(at, now)
					// The row is kept in sight, with the heading over it.
					top := switchTop(u.Peek(places), now)
					from := top
					if u.Peek(places)[now].head != "" {
						from -= switcherRow
					}
					u.Set(scrolled, min(max(u.Peek(scrolled), top+switcherRow-switcherList), from))
				}
			})
			return true
		})
	type listed struct {
		places []switchPlace
		at     int
		read   bool
	}
	now := ggui.Derived(func(r ggui.Read) listed { return listed{r.Get(places), r.Get(at), r.Get(known) != nil} }).WithEqual(func(a, b listed) bool { return false })
	list := ggui.View(now, func(s listed) ggui.Widget {
		if !s.read {
			return ggui.Empty()
		}
		if len(s.places) == 0 {
			return widget.Box(widget.Center(widget.Text("Can't seem to find what you're looking for?").Size(16).Color(theme.MutedFg))).Height(switcherList)
		}
		var rows []ggui.Widget
		for i, p := range s.places {
			if p.head != "" {
				rows = append(rows, widget.Box(widget.Align(widget.Text(p.head).Style(line18).Color(subtleColor).NoWrap()).Left()).Height(switcherRow).Pad(0, 10))
			}
			box := widget.Box(switchRow(p)).Height(switcherRow).Pad(0, 10).Radius(3)
			if i == s.at {
				box = box.Fill(theme.SidebarAccent)
			}
			rows = append(rows, widget.Pointer(widget.Within(box).OnHover(func(over bool) {
				if over {
					ggui.RunAction(ggui.SetTo(at, i))
				}
			})).Cursor(ggui.CursorShapePointer).OnTap(func(u ggui.UI) { take(u, i) }))
		}
		// The bar has a track here, which no other list of Discord's has.
		return widget.Stack(widget.Align(widget.Padding(widget.EmptyBox().Size(8, switcherList-8).Radius(4).Fill(hoveredFill), 0, 4, 0, 0)).Right()).
			Over(wideBar(widget.Scroll(widget.Padding(widget.Column(rows...).Stretch(), 0, 16, 0, 0)).BindOffset(scrolled)), ggui.EdgeInsets{})
	})
	key := func(s string) ggui.Widget {
		return widget.Box(widget.Center(widget.Text(s).Size(12).Color(theme.Fg).NoWrap())).Size(15, 20).Radius(4).Fill(theme.Sidebar)
	}
	small := func(s string) *widget.TextWidget {
		return widget.Text(s).Size(12).LineHeight(16.0 / 12).Color(subtleColor).NoWrap()
	}
	tip := widget.Row(
		small("Protip:").Weight(ggui.WeightSemibold).Color(goodColor),
		small("Start searches with"), key("@"), key("#"), key("!"), key("*"), small("to narrow results."),
	).Gap(3).Align(widget.AlignCenter)
	title := ggui.Derived(func(r ggui.Read) string {
		if strings.TrimSpace(r.Get(query)) != "" && len(r.Get(places)) > 0 {
			return "Select a result and press ENTER to jump to it"
		}
		return "Search for servers, channels or DMs"
	})
	// The arrows point at the row that is taken, or before anything is
	// typed at the field.
	arrows := ggui.View(ggui.Derived(func(r ggui.Read) float64 {
		found := r.Get(places)
		if strings.TrimSpace(r.Get(query)) == "" || len(found) == 0 {
			return 0
		}
		return 20 + switcherField + 16 + switchTop(found, r.Get(at)) - r.Get(scrolled) + switcherRow/2
	}), switchArrows)
	// The line over the tip is there once something is typed.
	line := ggui.If(ggui.Map(query, func(s string) bool { return s != "" }), func() ggui.Widget { return ui.Divider() })
	m.switcher = shut
	overlay = u.Present(ggui.NewOverlay(ggui.OverlaySpec{
		Layer: ggui.LayerModal, Modal: true, TrapFocus: true, DismissOnEsc: true, DismissOnScrim: true,
		Scrim:     windowScrim,
		OnDismiss: func() { m.switcher, early = nil, false },
		Build: func(func()) ggui.Widget {
			box := widget.Box(widget.Column(
				widget.Padding(widget.Box(widget.Row(widget.Expanded(field)).Align(widget.AlignCenter)).Height(switcherField).Pad(0, 12).Radius(8).Fill(inputFill).Border(1, theme.InputBorder), 0, 17, 0, 0),
				widget.Padding(widget.Box(list).Height(switcherList), 16, 0, 10, 0),
				widget.Padding(line, 0, 17, 0, 0),
				widget.Padding(tip, 10, 17, 13, 0),
			).Stretch()).Width(switcherWidth).Pad(20, 3, 0, 20).Radius(12).Fill(theme.Card).Border(1, theme.Border)
			return widget.Center(widget.Column(
				widget.TextOf(title).Size(18).LineHeight(24.0/18).Weight(ggui.WeightMedium).Color(color.White),
				widget.Stack(box).Over(arrows),
				widget.EmptyBox().Height(24),
			).Gap(7).Align(widget.AlignCenter))
		},
	}))
}

// smallStatus puts a status on the corner of a picture of 20.
func smallStatus(pic ggui.Widget, s backend.Status) ggui.Widget {
	return widget.Stack(pic).Over(nudged(widget.Align(statusMark(s, 6, 2, theme.Card)).Right().Bottom(), 2, 2))
}

// switchBadge is a count of mentions in the list, which is square here.
func switchBadge(n int) ggui.Widget {
	return widget.Box(widget.Text(strconv.Itoa(n)).Size(12).LineHeight(1).Weight(ggui.WeightMedium).Color(badgeText).NoWrap()).
		Pad(3, 5).Radius(3).Fill(badgeFill)
}

// switchTop is where in the list the row of a place begins.
func switchTop(places []switchPlace, i int) float64 {
	top := 0.0
	for j, p := range places[:min(i+1, len(places))] {
		if p.head != "" {
			top += switcherRow
		}
		if j < i {
			top += switcherRow
		}
	}
	return top
}

// switchArrows are the arrows beside the quick switcher that point into
// it: at a height of it, or at zero around its field.
func switchArrows(at float64) ggui.Widget {
	type arrow struct{ x, y, turn float64 }
	all := []arrow{{-36, at, 0}}
	if at == 0 {
		all = []arrow{{-36, 55, 0}, {-34, -23, .7}, {28, -46, 1.25}}
	}
	var out []ggui.Widget
	put := func(x, y, turn float64) {
		out = append(out, nudged(widget.Align(
			widget.Transform(widget.SVGFrom(art("arrow")).Size(44, 20).Color(viewerInk)).Rotate(turn)).Top().Left(), x-22, y-10))
	}
	for _, a := range all {
		put(a.x, a.y, a.turn)
		put(switcherWidth-a.x, a.y, math.Pi-a.turn)
	}
	return widget.Stack(out...)
}

// switchRow is a place in the list: its mark, its name with the account's
// or what it is in small beside it, and its server at the end.
func switchRow(p switchPlace) ggui.Widget {
	server, direct := !p.channel.ID.Valid() && !p.friend.ID.Valid(), p.guild.ID == backend.Home
	ink, unread := color.Color(subtleColor), p.channel.Unread
	var lead ggui.Widget
	note, end := p.category, p.guild.Name
	switch {
	case server:
		lead = serverFace(p.guild.IconURL, p.guild.Name, 20, 3)
		unread, note, end = p.guild.Unread, "Server", ""
	case p.friend.ID.Valid():
		lead, end = smallStatus(picture(p.friend.AvatarURL, p.friend.Name, 20, 10), p.status), ""
	case direct:
		lead, end = picture(p.channel.IconURL, p.channel.Name, 20, 10), ""
		if p.channel.Kind == backend.KindDM {
			lead = smallStatus(lead, p.channel.Status)
		}
	default:
		lead = markOf(p.channel, 16, subtleColor)
	}
	if unread {
		ink = strongColor
	}
	name := []ggui.Widget{widget.Flexible(widget.Text(p.name()).Size(16).Weight(ggui.WeightMedium).Color(ink).NoWrap().Ellipsis())}
	if who := p.username(); who != "" && !server {
		name = append(name, widget.Opacity(widget.Text(who).Size(16).Color(subtleColor).NoWrap(), .6))
	}
	if n := p.channel.Mentions; n > 0 {
		name = append(name, switchBadge(n))
	}
	if note != "" {
		name = append(name, widget.Padding(widget.Text(note).Size(10).LineHeight(1.4).Weight(ggui.WeightSemibold).Color(theme.MutedFg).NoWrap(), 3, 0, 0, 0))
	}
	parts := []ggui.Widget{widget.Box(widget.Center(lead)).Size(20, 20), widget.Expanded(widget.Row(name...).Gap(4).Align(widget.AlignCenter))}
	if end != "" {
		parts = append(parts, widget.Opacity(widget.Text(end).Style(line18).Color(subtleColor).NoWrap(), .6))
	}
	return widget.Row(parts...).Gap(5).Align(widget.AlignCenter)
}
