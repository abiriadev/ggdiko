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

// manageEntries are what a server's menu offers to run it with.
func (m *Model) manageEntries(g backend.Guild) []serverEntry {
	var out []serverEntry
	if g.May&managed != 0 {
		out = append(out, serverEntry{"gear", m.posted("Server Settings", func(u ggui.UI) { m.serverSettings(u, g.ID) })})
	}
	return append(out, m.makeEntries(g)...)
}

// makeEntries are what a server's menu offers to make in it.
func (m *Model) makeEntries(g backend.Guild) []serverEntry {
	var out []serverEntry
	if g.May.Has(backend.MayManageChannels) {
		out = append(out,
			serverEntry{"add", m.posted("Create Channel", func(u ggui.UI) { m.newChannelDialog(u, g.ID, 0) })},
			serverEntry{"folder-add", m.posted("Create Category", func(u ggui.UI) { m.newCategoryDialog(u, g.ID) })})
	}
	if g.May.Has(backend.MayManageEvents) {
		out = append(out, serverEntry{"calendar-new", m.posted("Create Event", func(u ggui.UI) { m.newEventDialog(u, g.ID, nil) })})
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

// serverMenuWidth is how wide the menu of the shown server is.
const serverMenuWidth = 220

// serverButton opens the shown server's menu, where there is anything in
// it.
func serverButton(m *Model, ink color.Color) ggui.Widget {
	shown := ggui.Combine(m.Guilds, m.Guild, func(gs []backend.Guild, id backend.ID) backend.Guild {
		for _, g := range gs {
			if g.ID == id {
				return backend.Guild{ID: g.ID, Name: g.Name, May: g.May, Notify: g.Notify, Owned: g.Owned, Community: g.Community}
			}
		}
		return backend.Guild{}
	})
	open := ggui.State(false)
	return ggui.View(shown, func(g backend.Guild) ggui.Widget {
		if !g.ID.Valid() {
			return ggui.Empty()
		}
		// In the order of Discord's menu, whose every entry has an icon.
		marked := func(e ui.MenuItemEntry, icon string) ui.MenuEntry { return e.Leading(menuGlyph(icon)) }
		var entries []ui.MenuEntry
		for _, e := range m.inviteEntries(g.ID) {
			entries = append(entries, marked(e, "invite"))
		}
		for _, e := range m.manageEntries(g) {
			entries = append(entries, marked(e.entry, e.icon))
		}
		if len(entries) > 0 {
			entries = append(entries, ui.MenuSeparator())
		}
		entries = append(entries,
			ui.Submenu("Notification Settings", notifyEntries(m, g.ID, 0, g.Notify)...).Leading(menuGlyph("bell")),
			ui.MenuSeparator(),
			marked(m.posted("Edit Per-server Profile", func(u ggui.UI) { m.openServerProfile(u, g.ID) }), "pencil"),
			m.hideMuted(g.ID).Leading(menuGlyph("hidden")),
		)
		if !g.Owned {
			entries = append(entries, ui.MenuSeparator(), marked(m.leaveEntry(g), "leave"))
		}
		entries = m.withID(entries, "Copy Server ID", g.ID)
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
			// A server that may be found wears a badge before its name.
			var badgeInk color.Color = theme.Sidebar
			if ink == color.White {
				badgeInk = color.Black
			}
			badge := widget.Stack(glyph("seal", 20).Color(ink)).Over(widget.Center(lucide.Globe.Icon().Size(11).Color(badgeInk)))
			face = append([]ggui.Widget{widget.Padding(badge, 0, 8, 0, 0)}, face...)
		}
		menu := ui.MenuWith(widget.HugX(widget.Row(face...).Align(widget.AlignCenter)), entries...).Name("Server Menu")
		menu.Trigger().BindVariant(ggui.Map(open, func(open bool) *ui.ButtonVariant {
			if open {
				return nameHeld
			}
			return nameLook
		})).Pad(6, 8).Radius(8)
		// The menu is in the middle of the channels, not of the name.
		menu.Width(serverMenuWidth).Popup().BindOpen(open).Side(widget.PopupBottom).Align(widget.PopupStart).Gap(13)
		return ggui.View(m.SideWidth, func(w float64) ggui.Widget {
			rail := m.shape.railWidth()
			menu.Popup().AlignOffset((w-rail-serverMenuWidth)/2 - 8)
			return menu
		})
	})
}

// leaveEntry is the entry of a server's menu that leaves it, once that
// is confirmed.
func (m *Model) leaveEntry(g backend.Guild) ui.MenuItemEntry {
	return ui.MenuItem("Leave Server", func(ggui.UI) {
		m.port.Post(func(u ggui.UI) {
			u.Present(ui.AlertDialog("Leave '"+g.Name+"'",
				"Are you sure you want to leave "+g.Name+"? You won't be able to rejoin this server unless you are re-invited.").
				Confirm("Leave Server", func(u ggui.UI) { m.LeaveGuild(u, g.ID) }).Destructive())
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

func firstID(a backend.Answers, field string) backend.ID {
	for _, id := range idsIn(a[field]) {
		return id
	}
	return 0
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

// categoryField asks for one of a guild's categories. It is nothing for a
// guild that has none.
func (m *Model) categoryField(guild, now backend.ID) []backend.Field {
	choices := []backend.Choice{{Label: "No category", Value: "0"}}
	for _, c := range m.session.Channels(guild) {
		if c.Kind == backend.KindCategory {
			choices = append(choices, backend.Choice{Label: c.Name, Value: c.ID.String()})
		}
	}
	if len(choices) == 1 {
		return nil
	}
	return []backend.Field{{ID: "parent", Label: "Category", Kind: backend.FieldChoice, Required: true, Choices: choices, Values: []string{now.String()}}}
}

// editChannelDialog changes a channel or a category.
func (m *Model) editChannelDialog(u ggui.UI, c backend.Channel) {
	if m.session == nil {
		return
	}
	now := m.session.ChannelSettings(c.ID)
	fields := []backend.Field{nameField(now.Name)}
	title, what := "Edit Channel", "Channel"
	writes := now.Kind == backend.KindText || now.Kind == backend.KindAnnouncement || now.Kind == backend.KindForum
	if now.Kind == backend.KindCategory {
		title, what = "Edit Category", "Category"
	} else {
		if writes {
			topic := backend.Field{ID: "topic", Label: "Topic", Kind: backend.FieldText, MaxLength: 1024, Lines: true}
			if now.Topic != "" {
				topic.Values = []string{now.Topic}
			}
			fields = append(fields, topic)
		}
		fields = append(fields, m.categoryField(c.GuildID, now.Parent)...)
		slow := slowModes
		if !slices.Contains(slow, now.Slow) {
			slow = append(slices.Clone(slow), now.Slow)
		}
		fields = append(fields,
			backend.Field{ID: "slow", Label: "Slow mode", Description: "How long one must wait between messages.", Kind: backend.FieldChoice, Required: true,
				Choices: spans(slow, "Off"), Values: []string{strconv.Itoa(int(now.Slow / time.Second))}},
			backend.Field{ID: "adult", Label: "Age-restricted", Kind: backend.FieldBool, Required: true, Values: []string{strconv.FormatBool(now.Adult)}})
	}
	m.present(u, sheet{
		title: title, button: "Save", fields: fields,
		submit: func(ctx context.Context, s backend.Session, a backend.Answers) error {
			next := now
			next.Name = answered(a, "name")
			if writes {
				next.Topic = answered(a, "topic")
			}
			if now.Kind != backend.KindCategory {
				next.Slow, next.Adult = firstSpan(a, "slow"), answered(a, "adult") == "true"
				if len(a["parent"]) > 0 {
					next.Parent = firstID(a, "parent")
				}
			}
			return s.EditChannel(ctx, c.ID, next)
		},
		extra: func(dismiss func()) []ggui.Widget {
			out := []ggui.Widget{ui.Button("Delete "+what, func(u ggui.UI) { m.confirmDeleteChannel(u, c, ggui.Do(dismiss)) }).Destructive()}
			if c.CanPermit {
				out = append(out, ui.Button("Permissions", func(u ggui.UI) { m.permissionsDialog(u, c.ID, now) }).Outline())
			}
			return out
		},
	})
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

// permissionsDialog changes what a channel allows whom, whatever their
// roles say.
func (m *Model) permissionsDialog(u ggui.UI, channel backend.ID, now backend.ChannelEdit) {
	if m.session == nil {
		return
	}
	was := m.session.Overwrites(channel)
	if len(was) == 0 {
		return
	}
	guild := was[0].ID
	list := slices.Clone(was)
	for _, r := range m.session.Roles(guild) {
		if !slices.ContainsFunc(list, func(o backend.Overwrite) bool { return o.ID == r.ID }) {
			list = append(list, backend.Overwrite{ID: r.ID, Name: r.Name})
		}
	}
	before := slices.Clone(list)
	edits := ggui.State(list).WithEqual(slices.Equal[[]backend.Overwrite])
	who := ggui.State(guild)
	names := make([]backend.ID, len(list))
	label := func(id backend.ID) string {
		for _, o := range before {
			if o.ID == id {
				if o.Member {
					return o.Name + " (member)"
				}
				return "@" + o.Name
			}
		}
		return ""
	}
	for i, o := range list {
		names[i] = o.ID
	}
	at := func(list []backend.Overwrite, id backend.ID) int {
		return slices.IndexFunc(list, func(o backend.Overwrite) bool { return o.ID == id })
	}
	rows := ggui.View(who, func(id backend.ID) ggui.Widget {
		var out []ggui.Widget
		group := ""
		for _, p := range backend.PermissionsIn(now.Kind) {
			if p.Group != group {
				group = p.Group
				out = append(out, widget.Padding(ui.Caption(group), 6, 0, 0, 0))
			}
			value := ggui.Bind(func(r ggui.Read) say {
				l := r.Get(edits)
				return sayOf(l[at(l, id)], p.Bit)
			}, func(u ggui.UI, v say) {
				l := slices.Clone(u.Peek(edits))
				o := &l[at(l, id)]
				o.Allow, o.Deny = o.Allow.With(p.Bit, v == sayYes), o.Deny.With(p.Bit, v == sayNo)
				u.Set(edits, l)
			})
			out = append(out, widget.Row(
				widget.Expanded(widget.Text(p.Name)),
				ui.ToggleGroup(value).Options([]say{sayNo, sayNothing, sayYes}).Outline().Size(ui.ButtonSmall).Name(p.Name).
					Format(func(v say) string { return [...]string{"By role", "Deny", "Allow"}[v] }),
			).Gap(12).Align(widget.AlignCenter))
		}
		return widget.Column(out...).Gap(8).Stretch()
	})
	m.ask(u, question{
		title: "Permissions of " + now.Name, width: 560, button: "Save Permissions",
		body: widget.Column(
			ui.Field("Who", ui.Select(who).Options(names).Format(label).Name("Who")),
			rows,
		).Gap(12).Stretch(),
		held: func(r ggui.Read) bool { return slices.Equal(r.Get(edits), before) },
		submit: func(u ggui.UI) func(context.Context, backend.Session) error {
			next := u.Peek(edits)
			return func(ctx context.Context, s backend.Session) error {
				for i, o := range next {
					if o == before[i] {
						continue
					}
					if err := s.SetOverwrite(ctx, channel, o); err != nil {
						return err
					}
					before[i] = o // not to send it again if a later one fails
				}
				return nil
			}
		},
	})
}

// rolesPage lists the roles, the highest first.
func rolesPage(m *Model, g backend.Guild) ggui.Widget {
	query := ggui.State("")
	everyone := ui.ButtonWith(widget.Row(
		widget.Box(widget.Center(glyph("members", 20).Color(subtleColor))).Size(32, 32).Radius(16).Fill(panelFill),
		widget.Expanded(widget.Column(
			widget.Text("Default Permissions").Size(16).LineHeight(1.25).Weight(ggui.WeightSemibold).Color(subtleColor),
			widget.Text("@everyone \u2022 applies to all server members").Size(12).LineHeight(16.0/12).Color(subtleColor),
		).Gap(4).Stretch()),
		lucide.ChevronRight.Icon().Size(24).Color(subtleColor),
	).Gap(16).Align(widget.AlignCenter), func(u ggui.UI) { m.roleDialog(u, g, m.session.Everyone(g.ID)) }).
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
			edit := func(u ggui.UI) { m.roleDialog(u, g, r) }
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
				widget.Expanded(widget.Row(roleShield(r), widget.Flexible(widget.Text(r.Name).Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).Color(strongColor).NoWrap().Ellipsis()),
					roleIcon(backend.User{RoleIcon: r.Icon})).Gap(8).Align(widget.AlignCenter)),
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
		widget.Expanded(widget.TextInput(query).Lines(1).Name("Search Roles").Placeholder("Search Roles").Style(ggui.TextStyle{Size: 16})))
	return widget.Column(
		pageTitle("Roles", ""),
		saidText(widget.Span("Use roles to group your server members and assign permissions.")),
		widget.Padding(everyone, 16, 0, 32, 0),
		widget.Row(widget.Expanded(search),
			ui.Button("Create Role", func(u ggui.UI) { m.roleDialog(u, g, backend.Role{}) }).Size(ui.ButtonSmall).Name("Create Role"),
		).Gap(16).Align(widget.AlignCenter),
		widget.Padding(saidText(widget.Span("Members use the color of the highest role they have on this list. "),
			widget.Span("Reorder Roles").Color(linkColor).OnTap(func() { m.port.Post(func(u ggui.UI) { m.reorderRolesDialog(u, g.ID) }) }),
			widget.Span(" to have one outrank another. "), help("Need help with permissions?", "206029707")), 8, 0, 32, 0),
		list,
	).Stretch()
}

// roleEntries is the menu of a role in the list of them.
func (m *Model) roleEntries(g backend.Guild, r backend.Role) []ui.MenuEntry {
	var out []ui.MenuEntry
	if r.Below && !r.Managed {
		out = append(out, m.posted("Delete", func(u ggui.UI) { m.deleteRole(u, g, r, nil) }).Destructive().Leading(menuGlyph("trash")))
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

// roleShield is the mark of a role in its color.
func roleShield(r backend.Role) ggui.Widget {
	ink := color.Color(rgb(0x99aab5))
	if r.Color != 0 {
		ink = rgb(r.Color)
	}
	return glyph("shield-user", 24).Color(ink)
}

// leadingCard is a card that leads somewhere.
var leadingCard = ui.NewVariant("leading-card", func(t *theme.Theme) ui.ButtonStyle {
	return ui.ButtonStyle{Fill: t.Card, Hover: overlayFill, Border: t.Border, Label: t.Fg, HoverLabel: t.Fg}
})

// square40 is a button as tall as a field, for an icon.
var square40 = ui.NewVariant("square-40", func(*theme.Theme) ui.ButtonSize { return square(40, 8) })

// roleColors are the colors offered at a tap, 0 being none.
var roleColors = []uint32{0, 0x1abc9c, 0x2ecc71, 0x3498db, 0x9b59b6, 0xe91e63, 0xf1c40f, 0xe67e22, 0xe74c3c, 0x95a5a6}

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

// roleDialog changes a role, or makes one when r is the zero one.
func (m *Model) roleDialog(u ggui.UI, g backend.Guild, r backend.Role) {
	if m.session == nil {
		return
	}
	isNew, everyone := !r.ID.Valid(), r.ID == g.ID
	was := r.Edit()
	name, tint := ggui.State(was.Name), ggui.State(colorText(was.Color))
	hoist, mentionable := ggui.State(was.Hoist), ggui.State(was.Mentionable)
	may := ggui.State(was.Permissions)

	var parts []ggui.Widget
	if everyone {
		parts = append(parts, ui.Caption("What every member may do, whatever their other roles."))
	} else {
		var swatches []ggui.Widget
		for _, c := range roleColors {
			label := "No color"
			if c != 0 {
				label = "Color " + colorText(c)
			}
			swatches = append(swatches, ui.ButtonWith(roleDot(c), ggui.SetTo(tint, colorText(c))).
				Ghost().Size(ui.ButtonIconSmall).Name(label).
				BindSelected(ggui.Map(tint, func(t string) bool { now, ok := colorOf(t); return ok && now == c })))
		}
		parts = append(parts,
			ui.Field("Name", ui.TextField(name).Name("Role name").Filter(func(s string) string { return cutTo(s, 100) })),
			ui.Field("Color", ui.TextField(tint).Name("Role color").Placeholder("None, or #3498db")).
				BindError(ggui.Map(tint, func(t string) string {
					if _, ok := colorOf(t); !ok {
						return "Six hexadecimal digits, like #3498db."
					}
					return ""
				})),
			widget.Wrap(swatches...).Gap(2),
			ui.Switch(hoist, "Show its members apart in the member list"),
			ui.Switch(mentionable, "Let anyone mention it"),
		)
	}
	group := ""
	for _, p := range backend.AllPermissions {
		if p.Group != group {
			group = p.Group
			parts = append(parts, widget.Padding(ui.Caption(group+" permissions"), 8, 0, 0, 0))
		}
		// Nobody can hand out what they may not do themselves.
		parts = append(parts, ui.Switch(ggui.Bind(
			func(r ggui.Read) bool { return r.Get(may).Has(p.Bit) },
			func(u ggui.UI, on bool) { u.Set(may, u.Peek(may).With(p.Bit, on)) },
		), p.Name).Disabled(!g.May.Has(p.Bit)))
	}
	read := func(get func(ggui.Source[string]) string, on func(ggui.Source[bool]) bool, p backend.Permissions) backend.RoleEdit {
		c, _ := colorOf(get(tint))
		return backend.RoleEdit{Name: strings.TrimSpace(get(name)), Color: c, Permissions: p, Hoist: on(hoist), Mentionable: on(mentionable)}
	}
	q := question{
		title: "Role " + r.Name, width: 520, button: "Save Role", body: widget.Column(parts...).Gap(12).Stretch(),
		held: func(r ggui.Read) bool {
			next := read(func(s ggui.Source[string]) string { return r.Get(s) }, func(s ggui.Source[bool]) bool { return r.Get(s) }, r.Get(may))
			_, ok := colorOf(r.Get(tint))
			return !ok || next.Name == "" || next == was
		},
		submit: func(u ggui.UI) func(context.Context, backend.Session) error {
			next := read(func(s ggui.Source[string]) string { return u.Peek(s) }, func(s ggui.Source[bool]) bool { return u.Peek(s) }, u.Peek(may))
			return func(ctx context.Context, s backend.Session) error {
				if isNew {
					return s.CreateRole(ctx, g.ID, next)
				}
				return s.EditRole(ctx, g.ID, r.ID, next)
			}
		},
	}
	if isNew {
		q.title, q.button = "Create Role", "Create"
	} else if !everyone && !r.Managed {
		q.extra = func(dismiss func()) []ggui.Widget {
			return []ggui.Widget{ui.Button("Delete Role", func(u ggui.UI) {
				m.deleteRole(u, g, r, ggui.Do(dismiss))
			}).Destructive()}
		}
	}
	m.ask(u, q)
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
				name := m.channelName(channel)
				all = slices.DeleteFunc(all, func(in backend.Invite) bool { return in.Channel != name })
			}
			some := len(all) > 0
			m.port.Post(ggui.SetTo(any, some))
			return all, err
		}, func(in backend.Invite, reload ggui.Action) ggui.Widget {
			left := ggui.Widget(widget.Text("\u221e").Size(14).LineHeight(18.0 / 14))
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
			revoke := widget.Opacity(ui.ButtonWith(glyph("circle-x", 16).Color(theme.Destructive), func(u ggui.UI) {
				m.confirm(u, "Revoke Invite", []widget.TextSpan{widget.Span("The link "), widget.Span(in.Code).Weight(ggui.WeightSemibold), widget.Span(" stops working for everyone who has it.")},
					"Revoke", func(ggui.UI) {
						m.do("The invite was not revoked", func(ctx context.Context, s backend.Session) error { return s.RevokeInvite(ctx, in.Code) }, reload)
					})
			}).Variant(bareLook).Size(tool24).Name("Revoke "+in.Code), 1).BindOpacity(ggui.Map(over, func(over bool) float64 {
				if over {
					return 1
				}
				return 0
			}))
			return widget.Pointer(widget.Column(widget.Box(widget.Row(
				widget.Expanded(widget.Row(picture(in.By.AvatarURL, in.By.Name, 24, 12), widget.Expanded(widget.Column(
					widget.Text(in.By.Name).Size(16).LineHeight(1.25).NoWrap().Ellipsis(),
					widget.Text("#"+in.Channel).Size(12).LineHeight(16.0/12).NoWrap().Ellipsis(),
				).Stretch())).Gap(12).Align(widget.AlignCenter)),
				widget.Box(widget.Padding(mono(in.Code), 0, 7)).Width(code),
				widget.Box(widget.Padding(mono(used), 0, 7)).Width(uses),
				widget.Box(left).Width(expires),
				widget.Box(widget.Align(revoke).Right()).Width(roles),
			).Align(widget.AlignCenter)).Height(62), thinRule()).Stretch()).OnHover(func(in bool) { ggui.RunAction(ggui.SetTo(over, in)) })
		})
		create := ui.Button("Create Invite Link", func(u ggui.UI) {
			to := channel
			if !to.Valid() && m.session != nil {
				to = inviteTarget(m.session.Channels(guild), u.Peek(m.Channel)).ID
			}
			m.do("The invite was not made", func(ctx context.Context, s backend.Session) error {
				_, err := s.CreateInvite(ctx, to, backend.InviteOptions{})
				return err
			}, again)
		}).Size(ui.ButtonLarge).Name("Create Invite Link")
		return widget.Column(
			pageTitle("Invites", ""),
			widget.Padding(widget.Text("Create an invite link anyone can use to join, or invite friends directly.").Size(16).LineHeight(1.25).Weight(ggui.WeightMedium), 8, 0, 40, 0),
			widget.Row(widget.Expanded(widget.TextOf(ggui.Map(any, func(any bool) string {
				if any {
					return "Active invite links"
				}
				return "No active invite links"
			})).Style(line18).Color(theme.MutedFg)), create).Align(widget.AlignCenter),
			ggui.If(any, func() ggui.Widget {
				return widget.Padding(widget.Row(widget.Expanded(head("Inviter")), widget.Box(head("Invite Code")).Width(code),
					widget.Box(head("Uses")).Width(uses), widget.Box(head("Expires")).Width(expires), widget.EmptyBox().Width(roles)), 24, 0, 0, 0)
			}),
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
		widget.Expanded(widget.TextInput(query).Lines(1).Name("Search bans").Placeholder("Search Bans by User Id or Username").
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
