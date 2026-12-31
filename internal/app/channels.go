package app

import (
	"image/color"
	"maps"
	"math"
	"slices"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// The looks of a row of the channels: quiet until there is something to
// read in it, and on a ground of its own while it is the one shown.
var (
	rowQuiet = ui.NewVariant("row", func(t *theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Hover: rowTint, Label: channelColor, HoverLabel: t.Fg}
	})
	rowUnread = ui.NewVariant("row-unread", func(t *theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Hover: rowTint, Label: strongColor, HoverLabel: strongColor}
	})
	rowShown = ui.NewVariant("row-shown", func(t *theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Fill: t.SidebarAccent, Hover: t.SidebarAccent, Label: strongColor, HoverLabel: strongColor}
	})
)

// listRow is a row of the channels: content that opens something, drawn by
// whether that is shown and whether it has something unread.
func listRow(name string, shown ggui.Source[bool], unread bool, content ggui.Widget, act ggui.Action) *ui.ButtonWidget {
	variant := ggui.Map(shown, func(on bool) *ui.ButtonVariant {
		switch {
		case on:
			return rowShown
		case unread:
			return rowUnread
		}
		return rowQuiet
	})
	return ui.ButtonWith(content, act).BindVariant(variant).Start().Radius(8).Name(name).BindSelected(shown)
}

// bannerHeight is how tall a server's banner is over its channels.
const bannerHeight = 130

// channelPane is the shown server's name and its channels.
func channelPane(m *Model) ggui.Widget {
	// The server's name is the button of its menu, as in Discord.
	header := widget.Box(
		widget.Row(
			widget.Expanded(widget.Align(serverButton(m)).Left()),
			inviteButton(m),
		).Gap(4).Align(widget.AlignCenter),
	).Height(headerHeight).Pad(8)

	// Over the direct messages is what finds a conversation: the quick
	// switcher, as in Discord.
	find := widget.Box(widget.Column(widget.Expanded(ui.ButtonWith(
		widget.Text("Find or start a conversation").Size(14).Weight(ggui.WeightMedium).NoWrap().Ellipsis(), m.OpenSwitcher,
	).Secondary().Radius(8).Name("Find or start a conversation"))).Stretch()).Height(headerHeight).Pad(8)
	// shownKey is the row that is shown: the friends page, or a channel.
	shownKey := ggui.Derived(func(r ggui.Read) string {
		switch r.Get(m.Page) {
		case PageFriends:
			return friendsKey
		case PageGuide:
			return guideKey
		case PageRoles:
			return rolesKey
		}
		return r.Get(m.Channel).String()
	})
	atHome := ggui.Equal(m.Guild, backend.Home)
	// offset is how far the channels are scrolled, and offsetOf the server
	// it is of: another server's begin at their top.
	offset := ggui.State(0.0)
	var offsetOf backend.ID
	list := ggui.View(atHome, func(home bool) ggui.Widget {
		type shown struct {
			channels []backend.Channel
			voices   int
			// quiet is whether the muted channels are left out.
			quiet bool
			// guild is the server, which may have pages of its own.
			guild backend.Guild
			// folded are the categories whose channels are put away.
			folded map[backend.ID]bool
		}
		list := ggui.Derived(func(r ggui.Read) shown {
			id := r.Get(m.Guild)
			var guild backend.Guild
			if i := slices.IndexFunc(r.Get(m.Guilds), func(g backend.Guild) bool { return g.ID == id }); i >= 0 {
				guild = r.Get(m.Guilds)[i]
			}
			return shown{r.Get(m.Channels), r.Get(m.Voices), r.Get(m.HideMuted)[id], guild, r.Get(m.Folded)}
		}).WithEqual(func(a, b shown) bool {
			return a.voices == b.voices && a.quiet == b.quiet && slices.Equal(a.channels, b.channels) && maps.Equal(a.folded, b.folded) &&
				a.guild.Guided == b.guild.Guided && a.guild.Community == b.guild.Community
		})
		return ggui.View(list, func(s shown) ggui.Widget {
			if s.quiet {
				// The shown one stays, and one that mentions the account.
				var at backend.ID
				ggui.RunAction(func(u ggui.UI) { at = u.Peek(m.Channel) })
				s.channels = slices.DeleteFunc(slices.Clone(s.channels), func(c backend.Channel) bool {
					return c.Muted && c.Mentions == 0 && c.ID != at
				})
			}
			if !home {
				var at backend.ID
				ggui.RunAction(func(u ggui.UI) { at = u.Peek(m.Channel) })
				s.channels = unfolded(m, s.channels, s.folded, at)
			}
			rows := channelRows(m, s.channels, shownKey)
			if home {
				heading := widget.Padding(widget.Row(
					widget.Expanded(widget.Text("Direct Messages").Size(14).Weight(ggui.WeightMedium).Color(theme.MutedFg).NoWrap()),
					ui.Tooltip(ui.ButtonWith(lucide.Plus.Icon().Size(16).Color(theme.MutedFg), m.newMessageDialog).
						Ghost().Size(ui.ButtonIconSmall).Name("Create DM"), "Create DM"),
				).Align(widget.AlignCenter), 8, 4, 0, 8)
				rows = append([]ggui.Widget{friendsRow(m, shownKey), widget.Padding(ui.Divider(), 8, 0, 0, 0), heading}, rows...)
			}
			if !home {
				rows = append(pageRows(m, s.guild, shownKey), rows...)
			}
			body := widget.Padding(widget.Column(rows...).Gap(2).Stretch(), 13, 8, 17, 8)
			if home {
				return sideScroll(widget.Scroll(body))
			}
			if s.guild.ID != offsetOf {
				offsetOf = s.guild.ID
				ggui.RunAction(ggui.SetTo(offset, 0))
			}
			// A server's banner is over its channels, as in Discord.
			banner := ggui.View(ggui.Combine(m.Guilds, m.Guild, func(gs []backend.Guild, id backend.ID) string {
				for _, g := range gs {
					if g.ID == id {
						return g.BannerURL
					}
				}
				return ""
			}), func(url string) ggui.Widget {
				if url == "" {
					return ggui.Empty()
				}
				return widget.AsyncImage(url).Loader(loadImage).Height(bannerHeight).Fit(ggui.FitCover).
					Placeholder(widget.Box(widget.EmptyBox()).Height(bannerHeight).Fill(theme.Muted)).Alt("Server banner")
			})
			return sideScroll(widget.Scroll(widget.Column(banner, body).Stretch()).BindOffset(offset))
		})
	})

	// A server's banner begins at the top, behind its name, as in Discord:
	// the name takes a ground of its own once the banner is scrolled away.
	bannered := ggui.Combine(m.Guilds, m.Guild, func(gs []backend.Guild, id backend.ID) bool {
		return slices.ContainsFunc(gs, func(g backend.Guild) bool { return g.ID == id && g.BannerURL != "" })
	})
	server := ggui.View(bannered, func(has bool) ggui.Widget {
		if !has {
			return widget.Column(header, ui.Divider(), widget.Expanded(list)).Stretch()
		}
		away := ggui.Map(offset, func(o float64) bool { return o > bannerHeight-headerHeight })
		ground := ggui.View(away, func(away bool) ggui.Widget {
			if away {
				return widget.Column(widget.Expanded(widget.Box(widget.EmptyBox()).Fill(theme.Sidebar)), ui.Divider()).Stretch()
			}
			// A shade keeps the name readable over a light picture.
			return widget.Box(widget.EmptyBox()).Gradient(ggui.LinearGradient(math.Pi/2,
				ggui.Stops(color.NRGBA{0, 0, 0, 0x73}, color.NRGBA{0, 0, 0, 0})...))
		})
		return widget.Stack(list).Over(widget.Align(widget.Stack(header).Under(ground)).Top())
	})
	pane := ggui.If(atHome, func() ggui.Widget {
		return widget.Column(find, ui.Divider(), widget.Expanded(list)).Stretch()
	}).Else(func() ggui.Widget { return server })
	// Discover belongs to no server, and has a column of its own.
	discovering := ggui.Equal(m.Page, PageDiscover)
	return ggui.If(discovering, discoverColumn).Else(func() ggui.Widget { return pane })
}

// friendsKey is the friends page among the channels of the direct messages.
const friendsKey = "friends"

func friendsRow(m *Model, shownKey ggui.Source[string]) ggui.Widget {
	shown := ggui.Equal(shownKey, friendsKey)
	return listRow("Friends", shown, false, widget.Row(
		lucide.Users.Icon().Size(20),
		widget.Expanded(widget.Text("Friends").Size(textSize).NoWrap()),
		ggui.View(m.Contacts, func(cs []backend.Contact) ggui.Widget {
			if n := incoming(cs); n > 0 {
				return mentionBadge(n)
			}
			return ggui.Empty()
		}),
	).Gap(12).Align(widget.AlignCenter), m.OpenFriends).Pad(m.shape.rowPad()+4, 10)
}

// openChannel shows a channel of the list; a voice channel is joined as it
// is shown.
func (m *Model) openChannel(u ggui.UI, c backend.Channel) {
	if c.Kind.Speaks() {
		if call := u.Peek(m.Call); call.Channel != c.ID || call.State == backend.CallNone {
			m.JoinCall(u, c.ID)
		}
	}
	m.SelectChannel(u, c.ID)
}

// channelRows turns a guild's channels, sorted as the backend sorts them,
// into the rows of the list: a heading for each category, a row for each
// channel.
func channelRows(m *Model, channels []backend.Channel, shownKey ggui.Source[string]) []ggui.Widget {
	rows := make([]ggui.Widget, 0, len(channels))
	for i, c := range channels {
		if c.Kind == backend.KindCategory {
			rows = append(rows, categoryRow(m, c))
			continue
		}
		// The last thread of a channel ends the line they hang on.
		last := i+1 == len(channels) || channels[i+1].Kind != backend.KindThread
		rows = append(rows, channelRow(m, c, shownKey, last))
		if c.Kind.Speaks() {
			rows = append(rows, talkerRows(m, c)...)
		}
	}
	return rows
}

// unfolded leaves out the channels of the categories that are folded, but
// for those Discord keeps in sight: the shown one, one with something
// unread that is not muted, and a voice channel someone is in.
func unfolded(m *Model, channels []backend.Channel, folded map[backend.ID]bool, at backend.ID) []backend.Channel {
	if len(folded) == 0 {
		return channels
	}
	out := make([]backend.Channel, 0, len(channels))
	var category backend.ID
	for _, c := range channels {
		switch {
		case c.Kind == backend.KindCategory:
			category = c.ID
			out = append(out, c)
			continue
		case c.Kind != backend.KindThread && !c.ParentID.Valid():
			category = 0
		}
		if !folded[category] || c.ID == at || c.Mentions > 0 || c.Unread && !c.Muted ||
			c.Kind.Speaks() && m.session != nil && len(m.session.Talkers(c.ID)) > 0 {
			out = append(out, c)
		}
	}
	return out
}

// ToggleCategory folds a category, or opens it again.
func (m *Model) ToggleCategory(u ggui.UI, id backend.ID) {
	folded := maps.Clone(u.Peek(m.Folded))
	if folded == nil {
		folded = map[backend.ID]bool{}
	}
	if folded[id] {
		delete(folded, id)
	} else {
		folded[id] = true
	}
	u.Set(m.Folded, folded)
}

// FoldAll folds every category of the shown server, as Discord's
// "Collapse All Categories" does.
func (m *Model) FoldAll(u ggui.UI) {
	folded := maps.Clone(u.Peek(m.Folded))
	if folded == nil {
		folded = map[backend.ID]bool{}
	}
	for _, c := range u.Peek(m.Channels) {
		if c.Kind == backend.KindCategory {
			folded[c.ID] = true
		}
	}
	u.Set(m.Folded, folded)
}

// categoryEntries is the menu of a category, as Discord's: it marks its
// channels read, folds it or all of them, mutes it and says what the
// account is told of in it.
func (m *Model) categoryEntries(c backend.Channel) []ui.MenuEntry {
	var within []backend.ID
	unread := false
	ggui.RunAction(func(u ggui.UI) {
		for _, ch := range u.Peek(m.Channels) {
			if ch.ParentID == c.ID {
				within = append(within, ch.ID)
				unread = unread || ch.Unread
			}
		}
	})
	folded := ggui.Bind(func(r ggui.Read) bool { return r.Get(m.Folded)[c.ID] }, func(u ggui.UI, _ bool) { m.ToggleCategory(u, c.ID) })
	entries := []ui.MenuEntry{
		ui.MenuItem("Mark As Read", func(u ggui.UI) { m.MarkAllRead(u, within...) }).Disabled(!unread),
		ui.MenuSeparator(),
		ui.MenuCheck("Collapse Category", folded),
		ui.MenuItem("Collapse All Categories", func(u ggui.UI) { m.FoldAll(u) }),
		ui.MenuSeparator(),
	}
	entries = append(entries, muteEntries("Category", c.Muted, func(u ggui.UI, mute backend.Mute) { m.SetMuted(u, c.GuildID, c.ID, mute) })...)
	entries = append(entries, ui.Submenu("Notification Settings", notifyEntries(m, c.GuildID, c.ID, c.Notify)...))
	if c.CanManage {
		entries = append(entries, ui.MenuSeparator(),
			ui.MenuItem("Edit Category", func(ggui.UI) { m.port.Post(func(u ggui.UI) { m.editChannelDialog(u, c) }) }),
			ui.MenuItem("Create Channel", func(ggui.UI) { m.port.Post(func(u ggui.UI) { m.newChannelDialog(u, c.GuildID, c.ID) }) }))
	}
	return m.withID(entries, "Copy Category ID", c.ID)
}

// categoryRow is the heading over the channels of a category: a tap on it
// folds the category.
func categoryRow(m *Model, c backend.Channel) ggui.Widget {
	chevron := ggui.View(ggui.Map(m.Folded, func(f map[backend.ID]bool) bool { return f[c.ID] }), func(folded bool) ggui.Widget {
		if folded {
			return lucide.ChevronRight.Icon().Size(12)
		}
		return lucide.ChevronDown.Icon().Size(12)
	})
	parts := []ggui.Widget{
		widget.Expanded(widget.Align(ui.ButtonWith(widget.Row(
			widget.Flexible(widget.Text(c.Name).Size(14).LineHeight(18.0/14).Weight(ggui.WeightMedium).NoWrap().Ellipsis()),
			chevron,
		).Gap(4).Align(widget.AlignCenter), func(u ggui.UI) { m.ToggleCategory(u, c.ID) }).
			Variant(bareLook).Pad(0).Name("Fold " + c.Name)).Left()),
	}
	if c.CanManage {
		parts = append(parts, categoryMenu(m, c))
	}
	gap := m.shape.categoryGap()
	// A channel dropped on the heading goes into the category.
	row := channelZone(m, c, widget.Box(widget.Row(parts...).Gap(4).Align(widget.AlignCenter)).Height(22+gap).Pad(gap-1, 4, 0, 8))
	return ui.ContextMenuFunc(row, func() []ui.MenuEntry { return m.categoryEntries(c) })
}

// channelRow is one channel, or one conversation of the direct messages.
func channelRow(m *Model, c backend.Channel, shownKey ggui.Source[string], last bool) ggui.Widget {
	key := c.ID.String()
	shown := ggui.Equal(shownKey, key)
	open := func(u ggui.UI) { m.openChannel(u, c) }
	name := widget.Expanded(widget.Text(c.Name).Size(textSize).Weight(ggui.WeightMedium).NoWrap().Ellipsis())

	menu := func(row ggui.Widget) ggui.Widget {
		return ui.ContextMenuFunc(row, func() []ui.MenuEntry { return m.channelEntries(c) })
	}
	if c.Kind == backend.KindDM || c.Kind == backend.KindGroupDM {
		// A conversation is a taller row, with a face.
		face := picture(c.IconURL, c.Name, 32, 16)
		if c.Kind == backend.KindDM {
			face = withStatus(face, c.Status, theme.Sidebar)
		}
		parts := []ggui.Widget{face, name}
		if c.Unread {
			parts = append(parts, unreadMark(c))
		}
		return menu(listRow(c.Name, shown, c.Unread, widget.Row(parts...).Gap(12).Align(widget.AlignCenter), open).Pad(m.shape.rowPad(), 8))
	}

	if c.Kind == backend.KindThread {
		return threadRow(m, c, shown, open, menu, last)
	}
	// The name of one with something unread is lit, and its icon a little.
	icon := channelMark(c.Kind, 20)
	if c.Unread {
		icon = ggui.View(shown, func(on bool) ggui.Widget {
			if on {
				return channelMark(c.Kind, 20)
			}
			return inked(c.Kind, 20, subtleColor)
		})
	}
	parts := []ggui.Widget{widget.Box(widget.Center(icon)).Size(20, m.shape.rowHeight()), name}
	switch {
	case c.Mentions > 0:
		parts = append(parts, mentionBadge(c.Mentions))
	case c.Muted:
		parts = append(parts, lucide.BellOff.Icon().Size(14))
	}
	row := listRow(c.Name, shown, c.Unread, widget.Row(parts...).Gap(8).Align(widget.AlignCenter), open).Pad(0, 8)
	if !c.Kind.Opens() {
		row = row.Disabled(true)
	}
	// One who may change the channel drags it to another place.
	out := menu(channelZone(m, c, row))
	if c.CanManage && c.Mentions == 0 && !c.Muted {
		// The way to its settings shows while the pointer is over the row.
		hover := ggui.State(false)
		gear := ggui.If(hover, func() ggui.Widget {
			return ui.ButtonWith(glyph("gear", 16), func(u ggui.UI) { m.editChannelDialog(u, c) }).
				Variant(rowTool).Size(tool24).Name("Edit " + c.Name)
		})
		out = widget.Within(
			widget.Stack(out).Over(widget.Align(gear).Right(), ggui.EdgeInsets{Right: 6}),
		).OnHover(func(over bool) { ggui.RunAction(ggui.SetTo(hover, over)) })
	}
	if c.Unread && c.Mentions == 0 {
		// Something unread shows as a mark at the list's edge.
		out = edgeMark(out)
	}
	return out
}

// threadRow is a thread under its channel, as Discord draws one: its name
// alone, smaller, hung on a line that comes down from the channel.
func threadRow(m *Model, c backend.Channel, shown ggui.Source[bool], open ggui.Action, menu func(ggui.Widget) ggui.Widget, last bool) ggui.Widget {
	parts := []ggui.Widget{widget.Expanded(widget.Text(c.Name).Size(14).Weight(ggui.WeightMedium).NoWrap().Ellipsis())}
	if c.Mentions > 0 {
		parts = append(parts, mentionBadge(c.Mentions))
	}
	row := listRow(c.Name, shown, c.Unread, widget.Row(parts...).Gap(8).Align(widget.AlignCenter), open).Pad(m.shape.rowPad()+1, 8)
	line := func() ggui.Widget { return widget.Expanded(widget.Box(widget.EmptyBox()).Width(2).Fill(replySpine)) }
	elbow, below := "thread-tee", line()
	if last {
		elbow, below = "thread-elbow", widget.Expanded(widget.EmptyBox())
	}
	spine := widget.Column(line(), widget.SVGFrom(art(elbow)).Size(10, 16).Color(replySpine), below)
	// The line reaches over the gap between the rows.
	out := widget.Stack(widget.Padding(menu(row), 0, 0, 0, 28)).Over(nudged(widget.Align(spine).Left(), 0, -2), ggui.EdgeInsets{Left: 16})
	if c.Unread && c.Mentions == 0 {
		return edgeMark(out)
	}
	return out
}

// MarkAllRead marks channels read up to their latest messages.
func (m *Model) MarkAllRead(u ggui.UI, channels ...backend.ID) {
	if m.session == nil {
		return
	}
	if slices.Contains(channels, m.heldUnread) {
		m.heldUnread = 0
	}
	m.session.MarkAllRead(channels)
	if slices.Contains(channels, u.Peek(m.Channel)) {
		u.Set(m.Fresh, 0)
	}
}

// channelEntries are what the menu of a channel in the list offers, in
// the order of Discord's.
func (m *Model) channelEntries(c backend.Channel) []ui.MenuEntry {
	direct := c.Kind == backend.KindDM || c.Kind == backend.KindGroupDM
	guild := c.GuildID
	if direct {
		guild = backend.Home
	}
	copies := func(text string) ggui.Action { return func(ggui.UI) { ggui.CurrentClipboard().Write(text) } }
	entries := []ui.MenuEntry{
		ui.MenuItem("Mark As Read", func(u ggui.UI) { m.MarkAllRead(u, c.ID) }).Disabled(!c.Unread).Leading(lucide.CheckCheck.Icon().Size(16)),
		ui.MenuSeparator(),
	}
	if c.CanInvite {
		entries = append(entries, ui.MenuItem("Invite to Channel", func(ggui.UI) {
			m.port.Post(func(u ggui.UI) { m.inviteDialog(u, c) })
		}).Leading(lucide.UserPlus.Icon().Size(16)))
	}
	if !direct {
		where := "https://discord.com/channels/" + guild.String() + "/" + c.ID.String()
		entries = append(entries, ui.MenuItem("Copy Link", copies(where)).Leading(lucide.Link.Icon().Size(16)), ui.MenuSeparator())
	}
	if c.Kind != backend.KindThread {
		what := "Channel"
		if direct {
			what = "Conversation"
		}
		entries = append(entries, muteEntries(what, c.Muted, func(u ggui.UI, mute backend.Mute) { m.SetMuted(u, guild, c.ID, mute) })...)
		if !direct {
			entries = append(entries, ui.Submenu("Notification Settings", notifyEntries(m, guild, c.ID, c.Notify)...).
				Leading(lucide.BellRing.Icon().Size(16)))
		}
	}
	if c.CanManage && !direct {
		entries = append(entries, ui.MenuSeparator(), ui.MenuItem("Edit Channel", func(ggui.UI) {
			m.port.Post(func(u ggui.UI) { m.editChannelDialog(u, c) })
		}).Leading(lucide.Settings.Icon().Size(16)))
	}
	return m.withID(entries, "Copy Channel ID", c.ID)
}
