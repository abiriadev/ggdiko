package app

import (
	"image/color"
	"slices"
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
	switcherField = 68.0
	switcherRow   = 34.0
	switcherMost  = 10
)

// switchPlace is somewhere the quick switcher goes: a channel, a direct
// message, or a server when channel is zero.
type switchPlace struct {
	guild   backend.Guild
	channel backend.Channel
}

func (p switchPlace) name() string {
	if !p.channel.ID.Valid() {
		return p.guild.Name
	}
	return p.channel.Name
}

// switchPlaces are the places a query names, the best first. A query
// begins with "@" for a direct message only, "#" for a channel and "*"
// for a server, as Discord's does. Without one, they are what is unread
// and then the direct messages.
func switchPlaces(s backend.Session, query string, here backend.ID) []switchPlace {
	if s == nil {
		return nil
	}
	query = strings.ToLower(strings.TrimSpace(query))
	var kind byte
	if query != "" && strings.IndexByte("@#*", query[0]) >= 0 {
		kind, query = query[0], strings.TrimSpace(query[1:])
	}
	home := backend.Guild{ID: backend.Home, Name: "Direct Messages"}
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
			if !unread && p.guild.ID != backend.Home {
				return
			}
		case strings.HasPrefix(name, query):
			score += 8
		case strings.Contains(name, query):
			score += 4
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
	if kind == 0 || kind == '@' {
		for _, c := range s.Channels(backend.Home) {
			add(switchPlace{home, c}, c.Unread, c.Mentions)
		}
	}
	for _, g := range s.Guilds() {
		if (kind == 0 || kind == '*') && query != "" {
			add(switchPlace{guild: g}, g.Unread, g.Mentions)
		}
		if kind == 0 || kind == '#' {
			for _, c := range s.Channels(g.ID) {
				if c.Kind.Opens() {
					add(switchPlace{g, c}, c.Unread, c.Mentions)
				}
			}
		}
	}
	slices.SortStableFunc(found, func(a, b scored) int { return b.score - a.score })
	out := make([]switchPlace, min(len(found), switcherMost))
	for i := range out {
		out[i] = found[i].switchPlace
	}
	return out
}

// goToPlace shows a place of the quick switcher.
func (m *Model) goToPlace(u ggui.UI, p switchPlace) {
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
	query, at := ggui.State(""), ggui.State(0)
	here := u.Peek(m.Guild)
	places := ggui.Map(query, func(q string) []switchPlace { return switchPlaces(m.session, q, here) })
	var overlay ggui.OverlayHandle
	shut := func() {
		if m.switcher != nil {
			m.switcher = nil
			overlay.Dismiss()
		}
	}
	take := func(u ggui.UI, i int) {
		found := u.Peek(places)
		if i < 0 || i >= len(found) {
			return
		}
		shut()
		m.goToPlace(u, found[i])
	}
	field := widget.TextInput(query).Name("Quick switcher").Placeholder("Where would you like to go?").
		Style(ggui.TextStyle{Size: 22}).
		OnChange(func(string) { ggui.RunAction(ggui.SetTo(at, 0)) }).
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
					u.Set(at, (u.Peek(at)+by+n)%n)
				}
			})
			return true
		})
	type shown struct {
		places []switchPlace
		at     int
	}
	list := ggui.View(ggui.Derived(func(r ggui.Read) shown { return shown{r.Get(places), r.Get(at)} }), func(s shown) ggui.Widget {
		if len(s.places) == 0 {
			return widget.Padding(widget.Text("Can't seem to find what you're looking for.").Size(14).Color(theme.MutedFg).Align(0.5), 24, 0)
		}
		rows := make([]ggui.Widget, len(s.places))
		for i, p := range s.places {
			var lead ggui.Widget
			switch {
			case !p.channel.ID.Valid():
				lead = picture(p.guild.IconURL, p.guild.Name, 20, 6)
			case p.guild.ID == backend.Home:
				lead = picture(p.channel.IconURL, p.channel.Name, 20, 10)
			default:
				lead = channelIcon(p.channel.Kind).Size(18).Color(theme.MutedFg)
			}
			weight := ggui.WeightMedium
			if p.channel.Unread || !p.channel.ID.Valid() && p.guild.Unread {
				weight = ggui.WeightSemibold
			}
			parts := []ggui.Widget{
				widget.Box(widget.Center(lead)).Size(20, 20),
				widget.Expanded(widget.Text(p.name()).Size(16).Weight(weight).NoWrap().Ellipsis()),
			}
			if n := p.channel.Mentions; n > 0 {
				parts = append(parts, mentionBadge(n))
			}
			if p.channel.ID.Valid() && p.guild.ID != backend.Home {
				parts = append(parts, widget.Text(p.guild.Name).Size(14).Color(theme.MutedFg).NoWrap())
			}
			box := widget.Box(widget.Row(parts...).Gap(8).Align(widget.AlignCenter)).Height(switcherRow).Pad(0, 10).Radius(4)
			if i == s.at {
				box = box.Fill(theme.Muted)
			}
			rows[i] = widget.Pointer(box).Cursor(ggui.CursorShapePointer).OnTap(func(u ggui.UI) { take(u, i) })
		}
		return widget.Column(rows...).Gap(0).Stretch()
	})
	key := func(s string) ggui.Widget {
		return widget.Box(widget.Text(s).Size(12).Weight(ggui.WeightSemibold)).Pad(1, 5).Radius(3).Fill(theme.Muted)
	}
	tip := widget.Row(
		widget.Text("Protip:").Size(12).Weight(ggui.WeightSemibold).Color(protipColor),
		widget.Text("Start searches with").Size(12).Color(theme.MutedFg),
		key("@"), key("#"), key("*"),
		widget.Text("to narrow results.").Size(12).Color(theme.MutedFg),
	).Gap(4).Align(widget.AlignCenter)
	m.switcher = shut
	overlay = u.Present(ggui.NewOverlay(ggui.OverlaySpec{
		Layer: ggui.LayerModal, Modal: true, TrapFocus: true, DismissOnEsc: true, DismissOnScrim: true,
		Scrim:     color.NRGBA{A: 0xb3},
		OnDismiss: func() { m.switcher = nil },
		Build: func(func()) ggui.Widget {
			box := widget.Box(widget.Column(
				widget.Box(widget.Center(field)).Height(switcherField).Pad(0, 12).Radius(8).Fill(theme.Bg).Border(1, theme.Border),
				widget.Box(list).MinHeight(8*switcherRow),
				ui.Divider(),
				tip,
			).Gap(16).Stretch()).Width(switcherWidth).Pad(20).Radius(12).Fill(theme.Popover).Border(1, theme.Border)
			return widget.Align(widget.Padding(widget.Column(
				widget.Text("Select a result and press ENTER to jump to it").Size(16).Weight(ggui.WeightMedium).Color(viewerInk).Align(0.5),
				box,
			).Gap(10).Align(widget.AlignCenter), 90, 0, 0, 0)).At(0.5, 0)
		},
	}))
}
