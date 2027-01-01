package app

import (
	"context"
	"image/color"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// railEntry is one entry of the server rail: a folder with its servers,
// or with a zero folder one server.
type railEntry struct {
	folder backend.Folder
	guilds []backend.Guild
}

func (e railEntry) key() string {
	if e.folder.ID != 0 {
		return "folder " + strconv.FormatInt(e.folder.ID, 10)
	}
	return e.guilds[0].ID.String()
}

// railEntries gathers the servers of each folder, where its first one is.
func railEntries(guilds []backend.Guild) []railEntry {
	var out []railEntry
	at := map[int64]int{}
	for _, g := range guilds {
		if i, ok := at[g.Folder.ID]; ok && g.Folder.ID != 0 {
			out[i].guilds = append(out[i].guilds, g)
			continue
		}
		at[g.Folder.ID] = len(out)
		out = append(out, railEntry{folder: g.Folder, guilds: []backend.Guild{g}})
	}
	return out
}

// ToggleFolder opens or closes a folder of servers.
func (m *Model) ToggleFolder(u ggui.UI, id int64) {
	open := slices.Clone(u.Peek(m.OpenFolders))
	if i := slices.Index(open, id); i >= 0 {
		open = slices.Delete(open, i, i+1)
	} else {
		open = append(open, id)
	}
	u.Set(m.OpenFolders, open)
}

// SetMuted mutes a channel, or without one a whole server, or ends that.
func (m *Model) SetMuted(_ ggui.UI, guild, channel backend.ID, mute backend.Mute) {
	m.do("That did not work", func(ctx context.Context, s backend.Session) error {
		return s.SetMuted(ctx, guild, channel, mute)
	}, nil)
}

// muteTimes are for how long something can be muted.
var muteTimes = []struct {
	label string
	d     time.Duration
}{
	{"For 15 Minutes", 15 * time.Minute}, {"For 1 Hour", time.Hour}, {"For 3 Hours", 3 * time.Hour},
	{"For 8 Hours", 8 * time.Hour}, {"For 24 Hours", 24 * time.Hour}, {"Until I turn it back on", 0},
}

// muteEntries are what a menu offers to mute something, or to end that.
func (m *Model) muteEntries(what string, muted bool, until time.Time, set func(ggui.UI, backend.Mute)) []ui.MenuEntry {
	if muted {
		off := ui.MenuItem("Unmute "+what, func(u ggui.UI) { set(u, backend.Mute{}) })
		if !until.IsZero() {
			off = off.Description("Muted until " + until.Local().Format("1/2, "+m.shape.clock()))
		}
		return []ui.MenuEntry{off}
	}
	var times []ui.MenuEntry
	for _, t := range muteTimes {
		times = append(times, ui.MenuItem(t.label, func(u ggui.UI) { set(u, backend.Mute{On: true, For: t.d}) }))
	}
	return []ui.MenuEntry{ui.Submenu("Mute "+what, times...)}
}

// SetNotify sets which messages of a channel, or of a server when channel
// is zero, the account is told of.
func (m *Model) SetNotify(_ ggui.UI, guild, channel backend.ID, n backend.Notify) {
	m.do("That did not work", func(ctx context.Context, s backend.Session) error {
		return s.SetNotify(ctx, guild, channel, n)
	}, nil)
}

// notifyEntries are the choices of what to be told of, for a channel
// when it is given and else for the server.
func notifyEntries(m *Model, guild, channel backend.ID, now backend.Notify) []ui.MenuEntry {
	if !channel.Valid() && now == backend.NotifyDefault {
		now = backend.NotifyAll
	}
	// The mark moves at once; the menu is made again with what Discord
	// then says.
	chosen := ggui.State(now)
	at := ggui.Bind(func(r ggui.Read) backend.Notify { return r.Get(chosen) }, func(u ggui.UI, n backend.Notify) {
		u.Set(chosen, n)
		m.SetNotify(u, guild, channel, n)
	})
	levels := []backend.Notify{backend.NotifyAll, backend.NotifyMentions, backend.NotifyNothing}
	if channel.Valid() && guild != backend.Home {
		levels = append([]backend.Notify{backend.NotifyDefault}, levels...)
	}
	out := make([]ui.MenuEntry, len(levels))
	for i, n := range levels {
		if n != backend.NotifyDefault {
			out[i] = ui.MenuRadio(n.String(), at, n)
			continue
		}
		// What is taken over says what that is now.
		from := backend.Channel{GuildID: guild, ID: channel}
		if m.session != nil {
			for _, c := range m.session.Channels(guild) {
				if c.ID == channel {
					from.ParentID = c.ParentID
				}
			}
		}
		label := n.String()
		if from.ParentID.Valid() {
			label = "Use Category Default"
		}
		out[i] = ui.MenuRadio(label, at, n).Description(m.toldOf(from).String())
	}
	return out
}

// muteButton is the header's menu of what the account is told of in the
// shown channel: to mute it, and which of its messages notify.
func muteButton(m *Model) ggui.Widget {
	type state struct {
		id, guild backend.ID
		muted     bool
		until     time.Time
		notify    backend.Notify
		// told is what that comes to, with what the category and the
		// server say.
		told backend.Notify
	}
	cur := ggui.Combine(m.Current, m.Guilds, func(c backend.Channel, _ []backend.Guild) state {
		if c.Kind == backend.KindThread || c.Kind == backend.KindDM || c.Kind == backend.KindGroupDM {
			// A thread has a bell of its own, and a direct message is muted
			// from its menu.
			return state{}
		}
		return state{c.ID, c.GuildID, c.Muted, c.MutedUntil, c.Notify, m.toldOf(c)}
	})
	return ggui.View(cur, func(s state) ggui.Widget {
		if !s.id.Valid() {
			return ggui.Empty()
		}
		// The bell is struck through unless every message rings.
		icon := "bell"
		if s.muted || s.told != backend.NotifyAll {
			icon = "bell-off"
		}
		entries := m.muteEntries("Channel", s.muted, s.until, func(u ggui.UI, mute backend.Mute) { m.SetMuted(u, s.guild, s.id, mute) })
		entries = append(entries, ui.MenuSeparator())
		entries = append(entries, notifyEntries(m, s.guild, s.id, s.notify)...)
		menu := ui.MenuWith(glyph(icon, 20), entries...).Name("Notification Settings")
		menu.Trigger().Variant(toolLook).Size(tool32)
		return ui.Tooltip(menu, "Notification Settings")
	})
}

// guildRail is the column of servers on the window's left edge.
func guildRail(m *Model) ggui.Widget {
	// Where a server being dragged is over the rail.
	over := ggui.State(railHover{})
	guilds := widget.EachKeyed(ggui.Map(m.Guilds, railEntries), railEntry.key,
		func(_ ggui.Build, key string, e ggui.Source[railEntry]) ggui.Widget {
			return ggui.View(e, func(e railEntry) ggui.Widget {
				if e.folder.ID == 0 {
					return guildEntry(m, e.guilds[0], over)
				}
				return folderEntry(m, e, over)
			})
		},
	).Gap(m.shape.railGap())
	homeSelected := m.guildShown(backend.Home)
	homeButton := ui.Tooltip(
		ui.ButtonWith(
			widget.Box(widget.Center(widget.SVGFrom(art("discord")).Size(24, 24))).Size(guildIconSize, guildIconSize),
			func(u ggui.UI) { m.SelectGuild(u, backend.Home) },
		).BindVariant(ggui.Map(homeSelected, func(on bool) *ui.ButtonVariant {
			// The shown one is in Discord's own color.
			if on {
				return railShown
			}
			return railLook
		})).Pad(0).Radius(guildIconRadius).Name("Direct Messages").BindSelected(homeSelected),
		"Direct Messages",
	).Side(widget.PopupRight)
	home := railRow(m, homeSelected, ggui.Map(m.HomeUnread, func(n int) bool { return n > 0 }),
		ggui.View(m.HomeUnread, func(n int) ggui.Widget { return railBadge(homeButton, n) }),
	)
	rule := widget.Padding(widget.Box(ui.Divider()).Width(32), 0, 0, 0, m.shape.pad()+4)
	// Under the servers, as in Discord: what makes one.
	action := func(name, icon string, act ggui.Action) ggui.Widget {
		return railRow(m, ggui.Const(false), ggui.Const(false),
			ui.Tooltip(ui.ButtonWith(
				widget.Box(widget.Center(glyph(icon, 20))).Size(guildIconSize, guildIconSize), act,
			).Variant(railLook).Pad(0).Radius(guildIconRadius).Name(name), name).Side(widget.PopupRight),
		)
	}
	add := action("Add a Server", "plus-circle", func(ggui.UI) { m.port.Post(m.newServerDialog) })
	discovering := ggui.Equal(m.Page, PageDiscover)
	discover := railRow(m, discovering, ggui.Const(false),
		ui.Tooltip(ui.ButtonWith(
			widget.Box(widget.Center(glyph("compass", 20))).Size(guildIconSize, guildIconSize), m.OpenDiscover,
		).BindVariant(ggui.Map(discovering, func(on bool) *ui.ButtonVariant {
			if on {
				return railShown
			}
			return railLook
		})).Pad(0).Radius(guildIconRadius).Name("Discover").BindSelected(discovering), "Discover").Side(widget.PopupRight),
	)
	return widget.Box(
		newWaitScroll("NEW", ggui.State(0.0)).over(
			widget.Scroll(widget.Padding(widget.Column(home, rule, guilds, add, discover).Gap(m.shape.railGap()), 0, 0, 24, 0)), m.waitingGuilds()),
	).Width(m.shape.railWidth())
}

// guildEntry is a server's icon, with its marks and its menu.
func guildEntry(m *Model, g backend.Guild, over *ggui.StateValue[railHover]) ggui.Widget {
	selected := m.guildShown(g.ID)
	icon := picture(g.IconURL, g.Name, guildIconSize, guildIconRadius)
	if g.IconURL == "" {
		// A server with no icon is its initials.
		icon = lettered(widget.Text(initials(g.Name)).Size(railInitialsSize(g.Name)).Weight(ggui.WeightMedium), guildIconSize)
	}
	button := ui.ButtonWith(icon, func(u ggui.UI) { m.SelectGuild(u, g.ID) }).
		BindVariant(ggui.Map(selected, func(on bool) *ui.ButtonVariant {
			switch {
			case g.IconURL != "":
				return ui.ButtonGhost
			case on:
				return railShown
			}
			return railLook
		})).Pad(0).Radius(guildIconRadius).Name(g.Name).BindSelected(selected)
	tip := g.Name
	if g.Muted {
		tip += " (muted)"
	}
	// Only those who can open it again are told.
	paused := g.InvitesPaused && g.May.Has(backend.MayManageServer)
	if paused {
		tip += "\nInvites paused for this server"
	}
	// It is dragged to another place, into a folder, or onto a server
	// on its own to make a folder of the two.
	spot, drag := railSpot{guild: g.ID}, railDrag{guild: g.ID}
	var marked ggui.Widget = ui.Tooltip(button, tip).Side(widget.PopupRight)
	if paused && g.Mentions == 0 {
		marked = cornerMark(marked, pausedBadge())
	}
	badged := voiceBadge(m, []backend.Guild{g}, railBadge(marked, g.Mentions))
	face := icon
	if g.IconURL == "" {
		face = widget.Box(icon).Radius(guildIconRadius).Fill(rowTint)
	}
	entry := railZone(m, over, spot, drag, g.Folder.ID == 0, guildIconSize, face,
		// It shows the folder it would become.
		ggui.View(ggui.Equal(over, railHover{spot, dropInto}), func(on bool) ggui.Widget {
			if on {
				return shaking(folderFace([]backend.Guild{g}, rowTint, guildIconSize))
			}
			return badged
		}))
	return railRow(m, selected, ggui.Const(g.Unread),
		ui.ContextMenuFunc(entry, func() []ui.MenuEntry {
			// In the order of Discord's menu, which has no icons here.
			entries := []ui.MenuEntry{
				ui.MenuItem("Mark As Read", func(u ggui.UI) {
					if m.session == nil {
						return
					}
					var ids []backend.ID
					for _, c := range m.session.Channels(g.ID) {
						ids = append(ids, c.ID)
					}
					m.MarkAllRead(u, ids...)
				}).Disabled(!g.Unread),
				ui.MenuSeparator(),
			}
			if invites := m.inviteEntries(g.ID); len(invites) > 0 {
				for _, e := range invites {
					entries = append(entries, e)
				}
				entries = append(entries, ui.MenuSeparator())
			}
			entries = append(entries,
				m.muteEntries("Server", g.Muted, g.MutedUntil, func(u ggui.UI, mute backend.Mute) { m.SetMuted(u, g.ID, 0, mute) })...)
			now := g.Notify
			if now == backend.NotifyDefault {
				now = backend.NotifyAll
			}
			entries = append(entries,
				told(ui.Submenu("Notification Settings", notifyEntries(m, g.ID, 0, g.Notify)...), now.String()),
				m.hideMuted(g.ID))
			if g.Community {
				entries = append(entries, m.showAll(g.ID))
			}
			entries = append(entries, ui.MenuSeparator())
			if g.May&managed != 0 {
				entries = append(entries, m.serverSettingsMenu(g)...)
			}
			entries = append(entries, m.posted("Privacy Settings", func(u ggui.UI) { m.serverPrivacyDialog(u, g) }), m.posted("Edit Per-server Profile", func(u ggui.UI) { m.openServerProfile(u, g.ID) }))
			if makes := m.makeEntries(g); len(makes) > 0 {
				entries = append(entries, ui.MenuSeparator())
				for _, e := range makes {
					entries = append(entries, e.entry)
				}
			}
			entries = append(entries, ui.MenuSeparator(), m.moveMenu(drag))
			entries = append(entries, ui.MenuSeparator())
			if secure, ok := m.securityEntry(g); ok {
				entries = append(entries, secure)
			}
			if !g.Owned {
				entries = append(entries, m.leaveEntry(g))
			}
			return m.withInfo(entries, g, false)
		}),
	)
}

// initials are the first letters of a name's words, as Discord abbreviates
// a server with no icon: what is not a Latin word stays as it is.
func initials(name string) string {
	name = latinWord.ReplaceAllStringFunc(strings.ReplaceAll(name, "'s ", " "), func(word string) string { return word[:1] })
	return strings.Join(strings.Fields(name), "")
}

var latinWord = regexp.MustCompile(`[A-Za-z0-9_]+`)

// initialsSize is the size of a server's initials in an icon of size: the
// more of them, the smaller.
func initialsSize(size float64, name string) float64 {
	// The sizes for an icon of 16, 20, 24, 30, 40 and up, by how many
	// there are.
	table := []struct {
		upTo  float64
		sizes []float64
	}{
		{16, []float64{10, 8, 6, 6, 4}},
		{20, []float64{12, 10, 10, 8, 6, 4}},
		{24, []float64{13, 11, 11, 9, 7, 5}},
		{32, []float64{14, 12, 12, 10, 8, 6}},
		{48, []float64{16, 14, 14, 12, 10, 8}},
		{56, []float64{18, 16, 16, 14, 12, 10}},
		{math.Inf(1), []float64{19, 17, 17, 15, 13, 11}},
	}
	n := max(utf8.RuneCountInString(initials(name)), 1)
	for _, t := range table {
		if size <= t.upTo {
			return t.sizes[min(n, len(t.sizes))-1]
		}
	}
	return 10
}

// railInitialsSize is that of the initials on the rail, which are larger.
func railInitialsSize(name string) float64 {
	sizes := []float64{18, 18, 16, 16, 14, 12, 10}
	return sizes[min(max(utf8.RuneCountInString(initials(name)), 1), len(sizes))-1]
}

// serverFace is a server's icon, or while there is none its initials.
func serverFace(url, name string, size, radius float64) ggui.Widget {
	if url != "" {
		return picture(url, name, size, radius)
	}
	return widget.Box(lettered(widget.Text(initials(name)).Size(initialsSize(size, name)).Color(theme.Fg), size)).
		Radius(radius).Fill(theme.Bg).Clip()
}

// lettered is a server's initials in the middle of an icon of size. Where
// they are too long it shows their middle.
func lettered(text *widget.TextWidget, size float64) ggui.Widget {
	const beyond = 200
	return widget.Box(widget.Stack(widget.EmptyBox().Size(size, size)).
		Over(widget.Center(text.NoWrap()), ggui.EdgeInsets{Left: -beyond, Right: -beyond})).Size(size, size).Clip()
}

// folderSize is how wide and tall a folder is, folderRadius how round.
const (
	folderSize   = guildIconSize + 8
	folderRadius = 16
)

// folderFace is a closed folder: the first four of its servers, small. The
// corners that are the folder's are rounder than the others.
func folderFace(guilds []backend.Guild, fill color.Color, size float64) ggui.Widget {
	mini, round, radius := 19.0, 13.0, float64(folderRadius)
	if size < folderSize {
		mini, round, radius = 16, 10, guildIconRadius
	}
	var lines []ggui.Widget
	for i, pair := range slices.Collect(slices.Chunk(guilds[:min(len(guilds), 4)], 2)) {
		var small []ggui.Widget
		for j, g := range pair {
			corners := ggui.AllCorners(4)
			switch 2*i + j {
			case 0:
				corners.TopLeft = round
			case 1:
				corners.TopRight = round
			case 2:
				corners.BottomLeft = round
			case 3:
				corners.BottomRight = round
			}
			small = append(small, widget.Box(serverFace(g.IconURL, g.Name, mini, 0)).Corners(corners).Clip())
		}
		lines = append(lines, widget.Row(small...).Gap(2))
	}
	pad := (size - 2*mini - 2) / 2
	return widget.Box(widget.Column(lines...).Gap(2)).Size(size, size).Pad(pad).Radius(radius).Fill(fill)
}

// folderEntry is a folder: a button that opens it, and once open its
// servers under it, on a ground of their own.
func folderEntry(m *Model, e railEntry, over *ggui.StateValue[railHover]) ggui.Widget {
	name := e.folder.Name
	if name == "" {
		name = "Folder"
	}
	// The folder's color is its icon's, and thinned out the ground's: 15
	// parts of 100 while it is open, and 40 while it is closed.
	var tint, openFill, shutFill color.Color = blurple, rowTint, rowTint
	if c := e.folder.Color; c != 0 {
		tint = rgb(c)
		openFill = color.NRGBA{uint8(c >> 16), uint8(c >> 8), uint8(c), 0x26}
		shutFill = color.NRGBA{uint8(c >> 16), uint8(c >> 8), uint8(c), 0x66}
	}
	open := ggui.Map(m.OpenFolders, func(ids []int64) bool { return slices.Contains(ids, e.folder.ID) })
	holdsShown := ggui.Map(m.Guild, func(cur backend.ID) bool {
		return slices.ContainsFunc(e.guilds, func(g backend.Guild) bool { return g.ID == cur })
	})
	// Something dragged would go into it.
	spot := railSpot{folder: e.folder.ID}
	takes := ggui.Equal(over, railHover{spot, dropInto})
	unread, mentions := false, 0
	for _, g := range e.guilds {
		unread = unread || g.Unread
		mentions += g.Mentions
	}
	drag := railDrag{folder: e.folder.ID}
	button := func(content ggui.Widget) ggui.Widget {
		tip := ui.Tooltip(
			ui.ButtonWith(content, func(u ggui.UI) { m.ToggleFolder(u, e.folder.ID) }).
				Ghost().Pad(0).Radius(folderRadius).Name(name),
			name,
		).Side(widget.PopupRight)
		// The folder is dragged as a whole, and takes a server dropped
		// on it.
		zone := railZone(m, over, spot, drag, true, folderSize, folderFace(e.guilds, shutFill, folderSize), tip)
		return ui.ContextMenuFunc(zone, func() []ui.MenuEntry {
			return []ui.MenuEntry{
				ui.MenuItem("Mark Folder As Read", func(u ggui.UI) {
					if m.session == nil {
						return
					}
					var ids []backend.ID
					for _, g := range e.guilds {
						for _, c := range m.session.Channels(g.ID) {
							ids = append(ids, c.ID)
						}
					}
					m.MarkAllRead(u, ids...)
				}).Disabled(!unread),
				ui.MenuSeparator(),
				m.moveMenu(drag),
				ui.MenuSeparator(),
				ui.MenuItem("Folder Settings", func(ggui.UI) {
					m.port.Post(func(u ggui.UI) { m.folderDialog(u, e.folder) })
				}),
				ui.MenuItem("Close All Folders", func(u ggui.UI) { u.Set(m.OpenFolders, nil) }),
			}
		})
	}
	lead := m.shape.pad() - 4
	return ggui.View(open, func(open bool) ggui.Widget {
		if !open {
			face := widget.Stack(folderFace(e.guilds, shutFill, folderSize)).Under(ggui.View(takes, func(on bool) ggui.Widget {
				if !on {
					return ggui.Empty()
				}
				return widget.EmptyBox().Radius(guildIconRadius).Fill(dropTint).Border(1, dropFill)
			}))
			return railRowAt(lead, holdsShown, ggui.Const(unread), voiceBadge(m, e.guilds, railBadge(button(face), mentions)))
		}
		icon := widget.Box(widget.Center(glyph("folder", 18).Color(tint))).Size(folderSize, folderSize)
		rows := make([]ggui.Widget, len(e.guilds))
		for i, g := range e.guilds {
			rows[i] = guildEntry(m, g, over)
		}
		// The ground is as wide as the icons, with a little around them.
		ground := widget.Row(
			widget.EmptyBox().Width(lead),
			ggui.View(takes, func(on bool) ggui.Widget {
				if on {
					return widget.EmptyBox().Width(folderSize).Radius(folderRadius).Fill(dropTint).Border(1, dropFill)
				}
				return widget.EmptyBox().Width(folderSize).Radius(folderRadius).Fill(openFill).Border(1, theme.Border)
			}),
		).Stretch()
		return widget.Stack(widget.Column(
			railRowAt(lead, ggui.Const(false), ggui.Const(false), button(icon)),
			widget.Padding(widget.Column(rows...).Gap(m.shape.railGap()), 4, 0),
		)).Under(ground)
	})
}
