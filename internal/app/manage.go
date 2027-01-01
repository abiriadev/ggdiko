package app

import (
	"image/color"

	"context"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// guildNow is a server as the session has it, or the zero one.
func (m *Model) guildNow(id backend.ID) backend.Guild {
	for _, g := range m.guilds {
		if g.ID == id {
			return g
		}
	}
	return backend.Guild{}
}

// managed are the permissions that open the server's settings.
const managed = backend.MayManageServer | backend.MayManageRoles | backend.MayBan | backend.MayManageEmoji | backend.MaySeeAuditLog

// posted is an entry of a menu that opens something once the menu is
// closed.
func (m *Model) posted(label string, open func(ggui.UI)) ui.MenuItemEntry {
	return ui.MenuItem(label, func(ggui.UI) { m.port.Post(open) })
}

// makeEntries are what a server's menu offers to make in it.
func (m *Model) makeEntries(g backend.Guild) []serverEntry {
	var out []serverEntry
	if g.May.Has(backend.MayManageChannels) {
		out = append(out,
			serverEntry{"plus-circle", m.posted("Create Channel", func(u ggui.UI) { m.newChannelDialog(u, g.ID, 0) })},
			serverEntry{"folder-add", m.posted("Create Category", func(u ggui.UI) { m.newCategoryDialog(u, g.ID) })})
	}
	if g.May.Has(backend.MayMakeEvents) {
		out = append(out, serverEntry{"calendar-new", m.posted("Create Event", func(u ggui.UI) { m.eventSteps(u, g.ID, backend.GuildEvent{}) })})
	}
	return out
}

// serverEntry is an entry of a server's menu with the icon it has in the
// menu under the server's name: that of its icon in the rail has none.
type serverEntry struct {
	icon  string
	entry ui.MenuItemEntry
}

// hideMuted is the entry that leaves the muted channels of a server out.
func (m *Model) hideMuted(guild backend.ID) ui.MenuCheckEntry {
	return ui.MenuCheck("Hide Muted Channels", ggui.Bind(
		func(r ggui.Read) bool { return r.Get(m.HideMuted)[guild] },
		func(u ggui.UI, on bool) {
			hidden := maps.Clone(u.Peek(m.HideMuted))
			if hidden == nil {
				hidden = map[backend.ID]bool{}
			}
			hidden[guild] = on
			u.Set(m.HideMuted, hidden)
		}))
}

// listEntries is the menu of the room around the channels.
func (m *Model) listEntries(guild backend.ID) []ui.MenuEntry {
	entries := []ui.MenuEntry{m.hideMuted(guild)}
	if m.guildNow(guild).Community {
		entries = append(entries, m.showAll(guild))
	}
	var more []ui.MenuEntry
	if g := m.guildNow(guild); g.May.Has(backend.MayManageChannels) {
		more = append(more,
			m.posted("Create Channel", func(u ggui.UI) { m.newChannelDialog(u, guild, 0) }),
			m.posted("Create Category", func(u ggui.UI) { m.newCategoryDialog(u, guild) }))
	}
	for _, e := range m.inviteEntries(guild) {
		more = append(more, e)
	}
	if len(more) > 0 {
		entries = append(append(entries, ui.MenuSeparator()), more...)
	}
	return entries
}

// securityEntry opens what of a community can be paused, for one who may.
func (m *Model) securityEntry(g backend.Guild) (ui.MenuItemEntry, bool) {
	name := "Security Actions"
	if g.Secured {
		name = "Edit Security Actions"
	}
	return m.posted(name, func(u ggui.UI) { m.openSecurity(u, g.ID) }).Destructive(), g.Community && g.May.Has(backend.MayManageServer)
}

// withInfo ends the menu of a server with what of it can be copied, for one
// who writes programs: its ID, and where its pictures are.
func (m *Model) withInfo(entries []ui.MenuEntry, g backend.Guild, icons bool) []ui.MenuEntry {
	if !m.shape.opts.Developer {
		return m.withID(entries, "", g.ID)
	}
	var out []ui.MenuEntry
	add := func(name, text string, mark ggui.Widget) {
		if text == "" {
			return
		}
		e := ui.MenuItem(name, func(ggui.UI) { ggui.CurrentClipboard().Write(text) })
		if icons {
			e = e.Leading(mark)
		}
		out = append(out, e)
	}
	// The pictures are asked for larger than the client shows them.
	large := func(at string) string {
		if before, _, ok := strings.Cut(at, "size="); ok {
			return before + "size=1024"
		}
		return at
	}
	add("Copy Server ID", g.ID.String(), menuGlyph("id"))
	add("Copy Server Icon Image Link", large(g.IconURL), lucide.Link.Icon().Size(20))
	add("Copy Server Banner Image Link", large(g.BannerURL), lucide.Link.Icon().Size(20))
	info := ui.Submenu("Copy Server Info", out...)
	if icons {
		info = info.Leading(menuGlyph("info"))
	}
	for len(entries) > 0 && entries[len(entries)-1] == ui.MenuSeparator() {
		entries = entries[:len(entries)-1]
	}
	return append(entries, ui.MenuSeparator(), info)
}

// serverMenuWidth is how wide the menu of the shown server is.
const serverMenuWidth = 220

// serverButton opens the shown server's menu, where there is anything in
// it.
func serverButton(m *Model, ink color.Color) ggui.Widget {
	shown := ggui.Combine(m.Guilds, m.Guild, func(gs []backend.Guild, id backend.ID) backend.Guild {
		for _, g := range gs {
			if g.ID == id {
				return backend.Guild{ID: g.ID, Name: g.Name, May: g.May, Notify: g.Notify, Owned: g.Owned, Community: g.Community, Discoverable: g.Discoverable, Secured: g.Secured, IconURL: g.IconURL, BannerURL: g.BannerURL}
			}
		}
		return backend.Guild{}
	})
	open := m.serverMenuOpen
	return ggui.View(shown, func(g backend.Guild) ggui.Widget {
		if !g.ID.Valid() {
			return ggui.Empty()
		}
		// In the order of Discord's menu, whose every entry has an icon.
		marked := func(e ui.MenuItemEntry, icon string) ui.MenuEntry { return e.Leading(menuGlyph(icon)) }
		entries := []ui.MenuEntry{marked(m.posted("Server Boost", m.OpenBoosts), "boost"), ui.MenuSeparator()}
		for _, e := range m.inviteEntries(g.ID) {
			entries = append(entries, marked(e, "invite"))
		}
		if g.May&managed != 0 {
			entries = append(entries, marked(m.posted("Server Settings", func(u ggui.UI) { m.serverSettings(u, g.ID) }), "gear"))
		}
		if g.Community && g.May.Has(backend.MaySeeInsights) {
			entries = append(entries, marked(m.posted("Server Insights", func(u ggui.UI) { m.serverSettingsAt(u, g.ID, "Server Insights") }), "insights"))
		}
		for _, e := range m.makeEntries(g) {
			entries = append(entries, marked(e.entry, e.icon))
		}
		entries = append(entries, marked(ui.MenuItem("App Directory", openApps), "apps"), ui.MenuSeparator())
		if g.Community {
			entries = append(entries, m.showAll(g.ID).Leading(menuGlyph("eye")))
		}
		entries = append(entries,
			marked(m.posted("Notification Settings", func(u ggui.UI) { m.serverNotifyDialog(u, g.ID) }), "bell"),
			marked(m.posted("Privacy Settings", func(u ggui.UI) { m.serverPrivacyDialog(u, g) }), "shield"),
			ui.MenuSeparator(),
			marked(m.posted("Edit Per-server Profile", func(u ggui.UI) { m.openServerProfile(u, g.ID) }), "pencil"),
			m.hideMuted(g.ID).Leading(menuGlyph("eye-off")), ui.MenuSeparator(),
		)
		if secure, ok := m.securityEntry(g); ok {
			mark := "lock"
			if g.Secured {
				mark = "lock-open"
			}
			entries = append(entries, marked(secure, mark),
				marked(m.posted("Report Raid", func(u ggui.UI) { m.reportRaidDialog(u, g.ID) }).Destructive(), "shield"))
		}
		if !g.Owned {
			entries = append(entries, marked(m.leaveEntry(g), "leave"))
		}
		entries = m.withInfo(entries, g, true)
		face := []ggui.Widget{
			widget.Flexible(widget.Text(g.Name).Size(16).Weight(ggui.WeightSemibold).Color(ink).NoWrap().Ellipsis()),
			// The arrow turns over while the menu is open.
			widget.Padding(ggui.View(open, func(open bool) ggui.Widget {
				if open {
					return lucide.ChevronUp.Icon().Size(16).Color(ink)
				}
				return lucide.ChevronDown.Icon().Size(16).Color(ink)
			}), 0, 0, 0, 2),
		}
		if g.Community {
			// A community wears a badge before its name.
			var badgeInk color.Color = theme.Sidebar
			if ink == color.White {
				badgeInk = color.Black
			}
			badge := communityBadge(g, 20, ink, badgeInk)
			face = append([]ggui.Widget{widget.Padding(badge, 0, m.shape.room(), 0, 0)}, face...)
		}
		menu := ui.MenuWith(widget.HugX(widget.Row(face...).Align(widget.AlignCenter)), entries...).Name("Server Menu")
		menu.Trigger().BindVariant(ggui.Map(open, func(open bool) *ui.ButtonVariant {
			if open {
				return nameHeld
			}
			return nameLook
		})).Pad(6, m.shape.room()).Radius(8)
		// The menu is in the middle of the channels, not of the name.
		menu.Width(serverMenuWidth).Popup().BindOpen(open).Side(widget.PopupBottom).Align(widget.PopupStart).Gap(13)
		return ggui.View(m.SideWidth, func(w float64) ggui.Widget {
			rail := m.shape.railWidth()
			menu.Popup().AlignOffset((w-rail-serverMenuWidth)/2 - m.shape.room())
			return menu
		})
	})
}

// communityBadge is the badge of a community: the globe if anyone can find
// it, and a house if it takes an invite.
func communityBadge(g backend.Guild, size float64, ink, in color.Color) ggui.Widget {
	mark, tip := glyph("house", size*.55), "People with an invite link can join."
	if g.Discoverable {
		return widget.Stack(glyph("seal", size).Color(ink)).Over(widget.Center(lucide.Globe.Icon().Size(size * .55).Color(in)))
	}
	return ui.Tooltip(widget.Stack(glyph("seal", size).Color(ink)).Over(widget.Center(mark.Color(in))), "Community Server: "+tip)
}

// leaveEntry is the entry of a server's menu that leaves it, once that
// is confirmed.
func (m *Model) leaveEntry(g backend.Guild) ui.MenuItemEntry {
	return ui.MenuItem("Leave Server", func(ggui.UI) {
		m.port.Post(func(u ggui.UI) {
			var shown ggui.OverlayHandle
			shown = modal{
				title: "Leave '" + g.Name + "'", width: 400, sure: true,
				under: widget.RichText(
					widget.Span("Are you sure you want to leave "), widget.Span(g.Name).Weight(ggui.WeightSemibold),
					widget.Span("? You won't be able to rejoin this server unless you are re-invited."),
				).Size(16).LineHeight(1.25).Color(subtleColor),
				buttons: []*ui.ButtonWidget{
					ui.Button("Cancel", func(ggui.UI) { shown.Dismiss() }).Secondary(),
					ui.Button("Leave Server", func(ggui.UI) {
						shown.Dismiss()
						m.port.Post(func(u ggui.UI) { m.LeaveGuild(u, g.ID) })
					}).Destructive(),
				},
			}.show(u)
		})
	}).Destructive()
}

// LeaveGuild takes the account out of a server.
func (m *Model) LeaveGuild(_ ggui.UI, guild backend.ID) {
	m.do("The server was not left", func(ctx context.Context, s backend.Session) error {
		return s.LeaveGuild(ctx, guild)
	}, func(u ggui.UI) {
		if u.Peek(m.Guild) == guild {
			m.SelectGuild(u, backend.Home)
		}
	})
}

// categoryAdd makes a channel in a category, beside whose name it is.
func categoryAdd(m *Model, c backend.Channel) ggui.Widget {
	return ui.Tooltip(ui.ButtonWith(lucide.Plus.Icon().Size(16), func(u ggui.UI) { m.newChannelDialog(u, c.GuildID, c.ID) }).
		Variant(bareLook).Size(tool24).Name("Create Channel in "+c.Name), "Create Channel")
}

// slowModes are the waits between messages Discord's own client offers.
var slowModes = []time.Duration{
	0, 5 * time.Second, 10 * time.Second, 15 * time.Second, 30 * time.Second, time.Minute, 2 * time.Minute, 5 * time.Minute,
	10 * time.Minute, 15 * time.Minute, 30 * time.Minute, time.Hour, 2 * time.Hour, 6 * time.Hour,
}

// span says how long d is: "30 seconds", "2 hours".
func span(d time.Duration) string {
	switch {
	case d%(24*time.Hour) == 0:
		return countOf(int(d/(24*time.Hour)), "day")
	case d%time.Hour == 0:
		return countOf(int(d/time.Hour), "hour")
	case d%time.Minute == 0:
		return countOf(int(d/time.Minute), "minute")
	}
	return countOf(int(d/time.Second), "second")
}

// spans are durations to choose from, by their seconds. none names 0.
func spans(ds []time.Duration, none string) []backend.Choice {
	out := make([]backend.Choice, len(ds))
	for i, d := range ds {
		out[i] = backend.Choice{Label: span(d), Value: strconv.Itoa(int(d / time.Second))}
		if d == 0 {
			out[i].Label = none
		}
	}
	return out
}

func answered(a backend.Answers, field string) string {
	if v := a[field]; len(v) > 0 {
		return strings.TrimSpace(v[0])
	}
	return ""
}

func firstSpan(a backend.Answers, field string) time.Duration {
	n, _ := strconv.Atoi(answered(a, field))
	return time.Duration(n) * time.Second
}

func idsIn(values []string) []backend.ID {
	var out []backend.ID
	for _, v := range values {
		if id, err := strconv.ParseUint(v, 10, 64); err == nil && id != 0 {
			out = append(out, backend.ID(id))
		}
	}
	return out
}

func roleChoices(roles []backend.Role) []backend.Choice {
	out := make([]backend.Choice, len(roles))
	for i, r := range roles {
		out[i] = backend.Choice{Label: r.Name, Value: r.ID.String()}
	}
	return out
}

func nameField(value string) backend.Field {
	return backend.Field{ID: "name", Label: "Name", Kind: backend.FieldText, Required: true, MaxLength: 100, Values: []string{value}}
}

// say is what a channel says about one permission of a role.
type say int

const (
	sayNothing say = iota
	sayNo
	sayYes
)

func sayOf(o backend.Overwrite, p backend.Permissions) say {
	switch {
	case o.Allow.Has(p):
		return sayYes
	case o.Deny.Has(p):
		return sayNo
	}
	return sayNothing
}

// roleList lists the roles, the highest first. open edits one of them, and
// create makes one.
func roleList(m *Model, g backend.Guild, open func(ggui.UI, backend.ID, roleTab), create ggui.Action) ggui.Widget {
	query := ggui.State("")
	everyone := ui.ButtonWith(widget.Row(
		widget.Box(widget.Center(glyph("members", 20).Color(subtleColor))).Size(32, 32).Radius(16).Fill(panelFill),
		widget.Expanded(widget.Column(
			widget.Text("Default Permissions").Size(16).LineHeight(1.25).Weight(ggui.WeightSemibold).Color(subtleColor),
			widget.Text("@everyone \u2022 applies to all server members").Size(12).LineHeight(16.0/12).Color(subtleColor),
		).Gap(4).Stretch()),
		lucide.ChevronRight.Icon().Size(24).Color(subtleColor),
	).Gap(16).Align(widget.AlignCenter), func(u ggui.UI) { open(u, g.ID, rolePermits) }).
		Variant(leadingCard).Start().Pad(16).Radius(8).Name("Edit role @everyone")
	const counts, tools = 112.0, 243.0
	members := ggui.State(map[backend.ID]int(nil)).WithEqual(func(a, b map[backend.ID]int) bool { return false })
	var sizes map[backend.ID]int
	m.attempt(func(ctx context.Context, s backend.Session) (err error) {
		sizes, err = s.RoleCounts(ctx, g.ID)
		return err
	}, func(u ggui.UI, _ error) { u.Set(members, sizes) })
	type shown struct {
		query string
		sizes map[backend.ID]int
	}
	now := ggui.Derived(func(r ggui.Read) shown {
		r.Get(m.Changes)
		return shown{strings.ToLower(strings.TrimSpace(r.Get(query))), r.Get(members)}
	}).WithEqual(func(a, b shown) bool { return false })
	list := ggui.View(now, func(now shown) ggui.Widget {
		if m.session == nil {
			return ggui.Empty()
		}
		all := m.session.Roles(g.ID)
		q := now.query
		head := func(text string) *widget.TextWidget {
			return widget.Text(text).Size(14).LineHeight(18.0 / 14).Weight(ggui.WeightSemibold).NoWrap()
		}
		rows := []ggui.Widget{widget.Padding(widget.Row(
			widget.Expanded(head("Roles \u2014 "+strconv.Itoa(len(all)))),
			widget.Box(widget.Align(head("Members")).Right()).Width(counts), widget.EmptyBox().Width(tools),
		).Gap(16), 0, 0, 8, 0)}
		for _, r := range all {
			if q != "" && !strings.Contains(strings.ToLower(r.Name), q) {
				continue
			}
			edit := func(u ggui.UI) { open(u, r.ID, roleDisplay) }
			face := "pencil"
			if !r.Below {
				face = "eye"
			}
			count := "\u2014"
			if n, ok := now.sizes[r.ID]; ok {
				count = strconv.Itoa(n)
			}
			more := ui.MenuWith(lucide.Ellipsis.Icon().Size(20), m.roleEntries(g, r)...).Name("More about role " + r.Name)
			more.Trigger().Secondary().Size(square40)
			line := widget.Row(
				widget.Expanded(widget.Row(shieldOf(r, 24), widget.Flexible(widget.Text(r.Name).Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).Color(strongColor).NoWrap().Ellipsis()),
					roleIcon(backend.User{RoleIcon: r.Icon}, 20)).Gap(8).Align(widget.AlignCenter)),
				widget.Box(widget.Align(widget.Row(widget.Text(count).Size(16).LineHeight(1.25).Color(subtleColor).NoWrap(), glyph("user", 20).Color(subtleColor)).
					Gap(4).Align(widget.AlignCenter)).Right()).Width(counts),
				widget.Box(widget.Align(widget.Row(
					ui.Tooltip(ui.ButtonWith(glyph(face, 20), edit).Secondary().Size(square40).Name("Edit role "+r.Name), "Edit"),
					more,
				).Gap(8)).Right()).Width(tools),
			).Gap(16).Align(widget.AlignCenter)
			rows = append(rows, thinRule(), widget.Box(widget.Align(line).At(0, .5)).Height(60))
		}
		if len(all) > 0 {
			rows = append(rows, thinRule())
		}
		return widget.Column(rows...).Stretch()
	})
	search := inField(19, 12, lucide.Search.Icon().Size(16),
		widget.Expanded(widget.TextInput(query).Name("Search Roles").Placeholder("Search Roles").Style(ggui.TextStyle{Size: 16})))
	return widget.Column(
		pageTitle("Roles", ""),
		saidText(widget.Span("Use roles to group your server members and assign permissions.")),
		widget.Padding(everyone, 16, 0, 32, 0),
		widget.Row(widget.Expanded(search),
			ui.Button("Create Role", create).Size(ui.ButtonSmall).Name("Create Role"),
		).Gap(16).Align(widget.AlignCenter),
		widget.Padding(saidText(widget.Span("Members use the color of the highest role they have on this list. "),
			widget.Span("Reorder Roles").Color(linkColor).OnTap(func() { m.port.Post(func(u ggui.UI) { m.reorderRolesDialog(u, g.ID) }) }),
			widget.Span(" to have one outrank another. "), help("Need help with permissions?", "206029707")), 8, 0, 32, 0),
		list,
	).Stretch()
}

// roleEntries is the menu of a role in the list of them.
func (m *Model) roleEntries(g backend.Guild, r backend.Role) []ui.MenuEntry {
	return m.roleEntriesThen(g, r, nil)
}

// roleEntriesThen is that menu where gone is done once the role is deleted.
func (m *Model) roleEntriesThen(g backend.Guild, r backend.Role, gone ggui.Action) []ui.MenuEntry {
	var out []ui.MenuEntry
	if r.Below && !r.Managed && r.ID != g.ID {
		out = append(out, m.posted("Delete", func(u ggui.UI) { m.deleteRole(u, g, r, gone) }).Destructive().Leading(menuGlyph("trash")))
	}
	if m.shape.opts.Developer || len(out) == 0 {
		out = append(out, ui.MenuItem("Copy Role ID", func(ggui.UI) { ggui.CurrentClipboard().Write(r.ID.String()) }).Leading(menuGlyph("id")))
	}
	return out
}

// deleteRole takes a role away, once that is confirmed.
func (m *Model) deleteRole(u ggui.UI, g backend.Guild, r backend.Role, then ggui.Action) {
	m.confirm(u, "Delete Role", []widget.TextSpan{widget.Span("Are you sure you want to delete the "), widget.Span(r.Name).Weight(ggui.WeightSemibold).Color(strongColor),
		widget.Span(" role? This action cannot be undone.")}, "Okay", func(ggui.UI) {
		m.do("The role was not deleted", func(ctx context.Context, s backend.Session) error { return s.DeleteRole(ctx, g.ID, r.ID) }, then)
	})
}

// leadingCard is a card that leads somewhere.
var leadingCard = buttonLook("leading-card", func(t *theme.Theme) ui.ButtonStyle {
	return ui.ButtonStyle{Fill: t.Card, Hover: overlayFill, Border: t.Border, Label: t.Fg, HoverLabel: t.Fg}
})

// square40 is a button as tall as a field, for an icon.
var square40 = ui.NewVariant("square-40", func(*theme.Theme) ui.ButtonSize { return square(40, 8) })

// colorOf reads "#3498db". Nothing is no color.
func colorOf(text string) (uint32, bool) {
	text = strings.TrimPrefix(strings.TrimSpace(text), "#")
	if text == "" {
		return 0, true
	}
	n, err := strconv.ParseUint(text, 16, 32)
	return uint32(n), err == nil && len(text) == 6
}

func colorText(c uint32) string {
	if c == 0 {
		return ""
	}
	hex := strconv.FormatUint(uint64(c), 16)
	return "#" + strings.Repeat("0", 6-len(hex)) + hex
}

// fetched is a list a page asks for, with how that went.
type fetched[T any] struct {
	loading bool
	err     string
	list    []T
}

// fetchedPage shows a list that must be asked for. row makes a row of an
// item, given a way to ask again. Of none, empty is said, and hint under
// it.
func fetchedPage[T any](m *Model, empty, hint string, fetch func(context.Context, backend.Session) ([]T, error), row func(T, ggui.Action) ggui.Widget) ggui.Widget {
	return ggui.Component(func(ggui.Build) ggui.Widget {
		state := ggui.State(fetched[T]{loading: true}).WithEqual(func(a, b fetched[T]) bool { return false })
		load := func(ggui.UI) {
			var got []T
			m.attempt(func(ctx context.Context, s backend.Session) (err error) {
				got, err = fetch(ctx, s)
				return err
			}, func(u ggui.UI, err error) {
				next := fetched[T]{list: got}
				if err != nil {
					next.err = sentence(err)
				}
				u.Set(state, next)
			})
		}
		ggui.RunAction(load)
		return ggui.View(state, func(st fetched[T]) ggui.Widget {
			switch {
			case st.loading:
				return widget.Row(ui.Spinner().Size(14).Name("Loading list"), ui.Caption("Loading...")).Gap(8)
			case st.err != "":
				return widget.Column(widget.Text(st.err).Color(theme.Destructive), ui.Button("Retry", load).Outline()).Gap(8)
			case len(st.list) == 0:
				if empty == "" {
					return widget.Text(hint).Size(14).LineHeight(18.0 / 14).Color(theme.MutedFg)
				}
				return widget.Padding(emptyNote(empty, hint), 20, 0)
			}
			rows := make([]ggui.Widget, len(st.list))
			for i, item := range st.list {
				rows[i] = row(item, load)
			}
			return widget.Column(rows...).Stretch()
		})
	})
}

// itemRow is a row of a list: a face, two lines and a button.
func itemRow(face ggui.Widget, title, line string, button ggui.Widget) ggui.Widget {
	return widget.Column(widget.Box(widget.Row(
		face,
		widget.Expanded(widget.Column(
			widget.Text(title).Size(16).LineHeight(1.25).Color(strongColor).NoWrap().Ellipsis(),
			widget.Text(line).Size(12).LineHeight(16.0/12).NoWrap().Ellipsis(),
		).Stretch()),
		button,
	).Gap(12).Align(widget.AlignCenter)).Height(62), thinRule()).Stretch()
}

// leftOf is how long is left to a moment, as a clock has it: days, hours,
// minutes and seconds.
func leftOf(d time.Duration) string {
	if d <= 0 {
		return "00:00:00:00"
	}
	n := int(d / time.Second)
	return fmt.Sprintf("%02d:%02d:%02d:%02d", n/86400, n/3600%24, n/60%60, n%60)
}

func invitesPage(m *Model, guild backend.ID) ggui.Widget {
	return refreshing(func(again ggui.Action) ggui.Widget { return inviteTable(m, guild, 0, again) })
}

// inviteTable is the invites of a server, or those to one channel.
func inviteTable(m *Model, guild, channel backend.ID, again ggui.Action) ggui.Widget {
	// How wide the columns are, of 660.
	const code, uses, expires, roles = 163.0, 71.0, 121.0, 102.0
	head := func(text string) ggui.Widget {
		return widget.Text(text).Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).NoWrap()
	}
	mono := func(text string) ggui.Widget {
		return widget.Text(text).Size(14).LineHeight(18.0 / 14).Font(ggui.DefaultMonoFont()).NoWrap().Ellipsis()
	}
	return ggui.Component(func(ggui.Build) ggui.Widget {
		any := ggui.State(false)
		list := fetchedPage(m, "", "", func(ctx context.Context, s backend.Session) ([]backend.Invite, error) {
			all, err := s.Invites(ctx, guild)
			if channel.Valid() {
				all = slices.DeleteFunc(all, func(in backend.Invite) bool { return in.ChannelID != channel })
			}
			some := len(all) > 0
			m.port.Post(ggui.SetTo(any, some))
			return all, err
		}, func(in backend.Invite, reload ggui.Action) ggui.Widget {
			left := ggui.Widget(mono("\u221e"))
			if !in.Expires.IsZero() {
				left = tickingText(m.Now, func(now time.Time) string { return leftOf(in.Expires.Sub(now)) }, func(s string) *widget.TextWidget {
					return widget.Text(s).Size(14).LineHeight(18.0 / 14).Font(ggui.DefaultMonoFont()).NoWrap()
				})
			}
			used := strconv.Itoa(in.Uses)
			if in.MaxUses > 0 {
				used += "/" + strconv.Itoa(in.MaxUses)
			}
			over := ggui.State(false)
			// One press ends it: Discord does not ask.
			revoke := widget.Opacity(ui.ButtonWith(glyph("circle-x", 16).Color(subtleColor), func(u ggui.UI) {
				m.do("The invite was not revoked", func(ctx context.Context, s backend.Session) error { return s.RevokeInvite(ctx, in.Code) }, reload)
			}).Variant(bareLook).Size(tool16).Name("Revoke "+in.Code), 1).BindOpacity(ease(over, 100*time.Millisecond))
			who := []ggui.Widget{widget.Text(in.By.Name).Size(16).LineHeight(1.25).NoWrap().Ellipsis()}
			if !channel.Valid() {
				who = append(who, widget.Text("#"+in.Channel).Size(12).LineHeight(16.0/12).NoWrap().Ellipsis())
			}
			// Under the pointer it stands on a plate wider than the list, with
			// what ends it over the corner.
			plate := widget.Opacity(widget.EmptyBox().Radius(5).Fill(rowTint).Border(1, rowTint), 1).BindOpacity(ggui.Map(over, func(on bool) float64 {
				if on {
					return 1
				}
				return 0
			}))
			line := widget.Column(widget.Box(widget.Row(
				widget.Expanded(widget.Row(picture(in.By.AvatarURL, in.By.Name, 24, 12), widget.Expanded(widget.Column(who...).Stretch())).Gap(12).Align(widget.AlignCenter)),
				widget.Box(widget.Padding(mono(in.Code), 0, 7)).Width(code),
				widget.Box(widget.Padding(mono(used), 0, 7)).Width(uses),
				widget.Box(widget.Padding(left, 0, 3)).Width(expires),
				widget.EmptyBox().Width(roles),
			).Align(widget.AlignCenter)).Height(62), thinRule()).Stretch()
			return widget.Pointer(widget.Stack(widget.Row(widget.Expanded(widget.EmptyBox().Height(63)))).
				Over(widget.Pointer(plate).OnHover(func(bool) {}), ggui.EdgeInsets{Left: -20, Right: -20}).
				Over(line, ggui.EdgeInsets{}).
				Over(nudged(widget.Align(revoke).Right().Top(), 31, -12))).OnHover(func(in bool) { ggui.RunAction(ggui.SetTo(over, in)) })
		})
		add := func(u ggui.UI) {
			to := channel
			if !to.Valid() && m.session != nil {
				to = inviteTarget(m.session.Channels(guild), u.Peek(m.Channel)).ID
			}
			m.do("The invite was not made", func(ctx context.Context, s backend.Session) error {
				_, err := s.CreateInvite(ctx, to, backend.InviteOptions{})
				return err
			}, again)
		}
		heads := func(over float64) ggui.Widget {
			return ggui.If(any, func() ggui.Widget {
				return widget.Padding(widget.Row(widget.Expanded(head("Inviter")), widget.Box(head("Invite Code")).Width(code),
					widget.Box(head("Uses")).Width(uses), widget.Box(head("Expires")).Width(expires), widget.Box(head("Roles")).Width(roles)), over, 0, 0, 0)
			})
		}
		if channel.Valid() {
			// Under a channel the way to make one is a word in the text.
			return widget.Column(
				pageTitle("Invites", ""),
				widget.Padding(widget.RichText(
					widget.Span("Here's a list of all active invite links. You can revoke any one or "),
					widget.Span("create one").Color(linkColor).OnTap(func() { ggui.RunAction(add) }), widget.Span(".")).Size(14).LineHeight(18.0/14).Color(subtleColor), 40, 0, 20, 0),
				widget.Padding(widget.Align(pauseButton(m, guild, ui.ButtonDestructive, ui.ButtonSmall)).Left(), 0, 0, 16, 0),
				thinRule(),
				heads(20), list,
			).Stretch()
		}
		create := ui.Button("Create Invite Link", add).Size(ui.ButtonLarge).Name("Create Invite Link")
		return widget.Column(
			pageTitle("Invites", ""),
			widget.Padding(widget.Text("Create an invite link anyone can use to join, or invite friends directly.").Size(16).LineHeight(1.25).Weight(ggui.WeightMedium), 8, 0, 40, 0),
			widget.Row(widget.Expanded(widget.TextOf(ggui.Map(any, func(any bool) string {
				if any {
					return "Active invite links"
				}
				return "No active invite links"
			})).Style(line18).Color(theme.MutedFg)), pauseButton(m, guild, dangerOutline, ui.ButtonLarge), create).
				Gap(8).Align(widget.AlignCenter),
			heads(24),
			list,
		).Stretch()
	})
}

// bansPage lists who is kept out of a server.
func bansPage(m *Model, guild backend.ID) ggui.Widget {
	query, asked := ggui.State(""), ggui.State("")
	search := func(u ggui.UI) { u.Set(asked, strings.ToLower(strings.TrimSpace(u.Peek(query)))) }
	list := ggui.View(asked, func(q string) ggui.Widget {
		title, hint := "No Bans", "You haven't banned anybody... but if and when you must, do not hesitate!"
		if q != "" {
			title, hint = "No results", "Nobody who is banned has that name or ID."
		}
		return fetchedPage(m, title, hint, func(ctx context.Context, s backend.Session) ([]backend.Ban, error) {
			all, err := s.Bans(ctx, guild)
			return slices.DeleteFunc(all, func(b backend.Ban) bool {
				return q != "" && !strings.Contains(strings.ToLower(b.User.Name+" "+b.User.Username), q) && b.User.ID.String() != q
			}), err
		}, func(b backend.Ban, reload ggui.Action) ggui.Widget {
			return itemRow(picture(b.User.AvatarURL, b.User.Name, 32, 16), b.User.Name, cmp(b.Reason, "No reason given"),
				ui.Button("Unban", func(ggui.UI) {
					m.do("The ban was not lifted", func(ctx context.Context, s backend.Session) error { return s.Unban(ctx, guild, b.User.ID) }, reload)
				}).Variant(dangerOutline).Size(ui.ButtonSmall).Name("Unban "+b.User.Name))
		})
	})
	field := inField(19, 12, lucide.Search.Icon().Size(16),
		widget.Expanded(widget.TextInput(query).Name("Search bans").Placeholder("Search Bans by User Id or Username").
			Style(ggui.TextStyle{Size: 16}).OnSubmit(func(string) { ggui.RunAction(search) })))
	return widget.Padding(widget.Column(
		widget.Column(pageTitle("Server Ban List", ""),
			saidText(widget.Span("Bans by default are by account and IP. A user can circumvent an IP ban by using a proxy. Ban circumvention can be made very hard by enabling phone verification in "),
				widget.Span("Safety Setup").Color(linkColor).OnTap(func() { ggui.RunAction(ggui.SetTo(m.settingsAt, "Safety Setup")) }), widget.Span("."))).Stretch(),
		widget.Row(widget.Expanded(field), widget.Box(ui.Button("Search", search).Size(ui.ButtonLarge).Name("Search")).Width(100)).Gap(8).Align(widget.AlignCenter),
		widget.Box(list).Pad(8, 16).MinHeight(320).Radius(12).Fill(theme.Card).Border(1, theme.Border),
	).Gap(16).Stretch(), 0, 24)
}

// timeouts are how long a member can be kept from writing.
var timeouts = []time.Duration{time.Minute, 5 * time.Minute, 10 * time.Minute, time.Hour, 24 * time.Hour, 7 * 24 * time.Hour}

// moderateButton is the menu of what the account may do to a member of a
// server, or nothing.
func moderateButton(m *Model, g backend.Guild, p backend.Profile, reload func(), dismiss func()) *ui.MenuWidget {
	var entries []ui.MenuEntry
	post := func(open func(ggui.UI)) ggui.Action { return func(ggui.UI) { m.port.Post(open) } }
	who := p.User
	if g.May.Has(backend.MayManageRoles) {
		entries = append(entries, ui.MenuItem("Change Roles", post(func(u ggui.UI) { m.memberRolesDialog(u, g.ID, p, reload) })).
			Leading(lucide.Shield.Icon().Size(16)))
	}
	if p.Below {
		if g.May.Has(backend.MayRenameOthers) {
			entries = append(entries, ui.MenuItem("Change Nickname", post(func(u ggui.UI) { m.nicknameDialog(u, g, who, p.Nick, reload) })).
				Leading(lucide.Pencil.Icon().Size(16)))
		}
		if g.May.Has(backend.MayTimeOut) && !who.Bot {
			set := func(d time.Duration) ggui.Action {
				return func(ggui.UI) {
					m.do("That did not work", func(ctx context.Context, s backend.Session) error { return s.TimeOut(ctx, g.ID, who.ID, d) },
						ggui.Do(reload))
				}
			}
			if p.TimedOut.IsZero() {
				var fors []ui.MenuEntry
				for _, d := range timeouts {
					fors = append(fors, ui.MenuItem("For "+span(d), set(d)))
				}
				entries = append(entries, ui.Submenu("Time Out", fors...).Leading(lucide.Clock.Icon().Size(16)))
			} else {
				entries = append(entries, ui.MenuItem("End Time-out", set(0)).Leading(lucide.Clock.Icon().Size(16)))
			}
		}
		if g.May.Has(backend.MayKick) {
			entries = append(entries, ui.MenuItem("Kick", post(func(u ggui.UI) { m.kickDialog(u, g, who, dismiss) })).
				Destructive().Leading(lucide.UserMinus.Icon().Size(16)))
		}
		if g.May.Has(backend.MayBan) {
			entries = append(entries, ui.MenuItem("Ban", post(func(u ggui.UI) { m.banDialog(u, g, who, dismiss) })).
				Destructive().Leading(lucide.Gavel.Icon().Size(16)))
		}
	}
	if len(entries) == 0 {
		return nil
	}
	menu := ui.Menu("Moderate", entries...).Name("Moderate " + who.Name)
	menu.Trigger().Outline()
	return menu
}

var reasonField = backend.Field{ID: "reason", Label: "Reason", Description: "Kept in the server's audit log.", Kind: backend.FieldText, MaxLength: 300}

func (m *Model) kickDialog(u ggui.UI, g backend.Guild, who backend.User, dismiss func()) {
	m.present(u, sheet{
		title: "Kick " + who.Name + "?", note: "They leave " + g.Name + ", and can come back with an invite.",
		fields: []backend.Field{reasonField}, button: "Kick",
		submit: func(ctx context.Context, s backend.Session, a backend.Answers) error {
			return s.Kick(ctx, g.ID, who.ID, answered(a, "reason"))
		},
		danger: true, after: func(ggui.UI) { dismiss() },
	})
}

// banWrote are the spans of messages that can go with a ban.
var banWrote = []time.Duration{0, time.Hour, 6 * time.Hour, 24 * time.Hour, 3 * 24 * time.Hour, 7 * 24 * time.Hour}

func (m *Model) banDialog(u ggui.UI, g backend.Guild, who backend.User, dismiss func()) {
	m.present(u, sheet{
		title: "Ban " + who.Name + "?", note: "They leave " + g.Name + ", and cannot come back until the ban is lifted.",
		fields: []backend.Field{reasonField, {
			ID: "wrote", Label: "Delete what they wrote in the last", Kind: backend.FieldChoice, Required: true,
			Choices: spans(banWrote, "Delete nothing"), Values: []string{"0"},
		}}, button: "Ban",
		submit: func(ctx context.Context, s backend.Session, a backend.Answers) error {
			return s.Ban(ctx, g.ID, who.ID, answered(a, "reason"), firstSpan(a, "wrote"))
		},
		danger: true, after: func(ggui.UI) { dismiss() },
	})
}

// memberRolesDialog changes which roles a member has, among those the
// account may give.
func (m *Model) memberRolesDialog(u ggui.UI, guild backend.ID, p backend.Profile, reload func()) {
	if m.session == nil {
		return
	}
	var offered []backend.Role
	var kept []backend.ID
	var held []string
	for _, r := range m.session.Roles(guild) {
		has := slices.ContainsFunc(p.Roles, func(o backend.Role) bool { return o.ID == r.ID })
		switch {
		case r.Below && !r.Managed:
			offered = append(offered, r)
			if has {
				held = append(held, r.ID.String())
			}
		case has:
			kept = append(kept, r.ID)
		}
	}
	if len(offered) == 0 {
		m.say(u, toastPlain, "There is no role below yours to give.")
		return
	}
	m.present(u, sheet{
		title: "Roles of " + p.User.Name, button: "Save Roles",
		fields: []backend.Field{{ID: "roles", Label: "Roles", Kind: backend.FieldChoice, Max: len(offered) + 1, Choices: roleChoices(offered), Values: held}},
		submit: func(ctx context.Context, s backend.Session, a backend.Answers) error {
			return s.SetRoles(ctx, guild, p.User.ID, append(slices.Clone(kept), idsIn(a["roles"])...))
		},
		after: func(ggui.UI) { reload() },
	})
}
