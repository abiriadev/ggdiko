package app

import (
	"image/color"

	"context"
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
	if g.May.Has(backend.MayManageChannels) {
		out = append(out,
			serverEntry{"add", m.posted("Create Channel", func(u ggui.UI) { m.newChannelDialog(u, g.ID, 0) })},
			serverEntry{"folder-add", m.posted("Create Category", func(u ggui.UI) { m.newCategoryDialog(u, g.ID) })},
			serverEntry{"reorder", m.posted("Reorder Channels", func(u ggui.UI) { m.reorderChannelsDialog(u, g.ID) })})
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

// categoryMenu is what can be done about a category, beside its name.
func categoryMenu(m *Model, c backend.Channel) ggui.Widget {
	menu := ui.MenuWith(lucide.Plus.Icon().Size(16),
		ui.MenuItem("Create Channel", func(ggui.UI) {
			m.port.Post(func(u ggui.UI) { m.newChannelDialog(u, c.GuildID, c.ID) })
		}).Leading(lucide.CirclePlus.Icon().Size(16)),
		ui.MenuItem("Edit Category", func(ggui.UI) {
			m.port.Post(func(u ggui.UI) { m.editChannelDialog(u, c) })
		}).Leading(lucide.Pencil.Icon().Size(16)),
	).Name("Category " + c.Name)
	menu.Trigger().Variant(bareLook).Size(tool24)
	return menu
}

// newKinds are the kinds of channel offered for a new one. The others need
// the server to be a community.
var newKinds = []backend.Choice{
	{Label: "Text", Value: "text"},
	{Label: "Voice", Value: "voice"},
	{Label: "Announcement (community servers only)", Value: "news"},
	{Label: "Forum (community servers only)", Value: "forum"},
	{Label: "Stage (community servers only)", Value: "stage"},
}

var kindNamed = map[string]backend.ChannelKind{
	"text": backend.KindText, "voice": backend.KindVoice, "news": backend.KindAnnouncement,
	"forum": backend.KindForum, "stage": backend.KindStage,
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

// privacyFields ask who can see a new channel.
func (m *Model) privacyFields(guild backend.ID) []backend.Field {
	fields := []backend.Field{{ID: "private", Label: "Private", Description: "Only you, administrators and the roles you choose can see it.",
		Kind: backend.FieldBool, Required: true, Values: []string{"false"}}}
	if roles := roleChoices(m.session.Roles(guild)); len(roles) > 0 {
		fields = append(fields, backend.Field{ID: "for", Label: "Roles that see it", Description: "For a private one.",
			Kind: backend.FieldChoice, Max: len(roles) + 1, Choices: roles})
	}
	return fields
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

// newChannelDialog makes a channel, in a category or in none.
func (m *Model) newChannelDialog(u ggui.UI, guild, parent backend.ID) {
	if m.session == nil {
		return
	}
	fields := []backend.Field{
		nameField(""),
		{ID: "kind", Label: "Kind", Kind: backend.FieldChoice, Required: true, Choices: newKinds, Values: []string{"text"}},
	}
	fields = append(fields, m.categoryField(guild, parent)...)
	fields = append(fields, m.privacyFields(guild)...)
	var made backend.ID
	m.present(u, sheet{
		title: "Create Channel", button: "Create", fields: fields,
		submit: func(ctx context.Context, s backend.Session, a backend.Answers) (err error) {
			made, err = s.CreateChannel(ctx, guild, backend.ChannelEdit{
				Name: answered(a, "name"), Kind: kindNamed[answered(a, "kind")], Parent: firstID(a, "parent"),
				Private: answered(a, "private") == "true", For: idsIn(a["for"]),
			})
			return err
		},
		after: func(u ggui.UI) {
			if u.Peek(m.Guild) != guild {
				return
			}
			u.Set(m.Channels, m.session.Channels(guild))
			m.SelectChannel(u, made)
		},
	})
}

func (m *Model) newCategoryDialog(u ggui.UI, guild backend.ID) {
	if m.session == nil {
		return
	}
	m.present(u, sheet{
		title: "Create Category", button: "Create", fields: append([]backend.Field{nameField("")}, m.privacyFields(guild)...),
		submit: func(ctx context.Context, s backend.Session, a backend.Answers) error {
			_, err := s.CreateChannel(ctx, guild, backend.ChannelEdit{
				Name: answered(a, "name"), Kind: backend.KindCategory, Private: answered(a, "private") == "true", For: idsIn(a["for"]),
			})
			return err
		},
	})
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
			out := []ggui.Widget{ui.Button("Delete "+what, func(u ggui.UI) { m.confirmDeleteChannel(u, c, now, dismiss) }).Destructive()}
			if c.CanPermit {
				out = append(out, ui.Button("Permissions", func(u ggui.UI) { m.permissionsDialog(u, c.ID, now) }).Outline())
			}
			return out
		},
	})
}

func (m *Model) confirmDeleteChannel(u ggui.UI, c backend.Channel, now backend.ChannelEdit, dismiss func()) {
	text := "Its messages go with it. This cannot be undone."
	if now.Kind == backend.KindCategory {
		text = "Its channels stay, outside any category. This cannot be undone."
	}
	u.Present(ui.AlertDialog("Delete "+now.Name+"?", text).
		Confirm("Delete", func(ggui.UI) {
			m.do("It was not deleted", func(ctx context.Context, s backend.Session) error { return s.DeleteChannel(ctx, c.ID) },
				ggui.Do(dismiss))
		}).Destructive())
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

func overviewPage(m *Model, g backend.Guild) ggui.Widget {
	name, saved := ggui.State(g.Name), ggui.State(g.Name)
	save := func(u ggui.UI) {
		next := strings.TrimSpace(u.Peek(name))
		m.do("The server was not renamed", func(ctx context.Context, s backend.Session) error { return s.RenameGuild(ctx, g.ID, next) },
			func(u ggui.UI) {
				u.Set(saved, next)
				u.Set(name, next)
				ui.Toast("Server renamed", "It is now called "+next+".").Success().Show(u)
			})
	}
	held := ggui.Combine(name, saved, func(name, saved string) bool {
		name = strings.TrimSpace(name)
		return len([]rune(name)) < 2 || name == saved
	})
	return widget.Column(
		iconRow(m, g.ID),
		ui.Field("Server name", ui.TextField(name).Name("Server name").Filter(func(s string) string { return cutTo(s, 100) })).
			Help("2 to 100 characters."),
		widget.Row(widget.Spacer(), ui.Button("Save", save).Name("Save server name").BindDisabled(held)),
	).Gap(12).Stretch()
}

// rolesPage lists the roles, the highest first.
func rolesPage(m *Model, g backend.Guild) ggui.Widget {
	list := ggui.View(m.Changes, func(int) ggui.Widget {
		if m.session == nil {
			return ggui.Empty()
		}
		var rows []ggui.Widget
		for _, r := range append(m.session.Roles(g.ID), m.session.Everyone(g.ID)) {
			note := ""
			switch {
			case !r.Below:
				note = "Ranks above you"
			case r.Managed:
				note = "Belongs to an app"
			}
			rows = append(rows, ui.ButtonWith(widget.Row(
				roleMark(r), widget.Expanded(widget.Row(widget.Flexible(roleName(r)), roleIcon(backend.User{RoleIcon: r.Icon})).Gap(6).Align(widget.AlignCenter)),
				ui.Caption(note).NoWrap(),
			).Gap(10).Align(widget.AlignCenter), func(u ggui.UI) { m.roleDialog(u, g, r) }).
				Ghost().Start().Pad(8).Name("Edit role "+r.Name).Disabled(!r.Below))
		}
		return widget.Scroll(widget.Column(rows...).Stretch())
	})
	return widget.Column(
		widget.Row(widget.Expanded(ui.Caption("The higher a role is, the more it outranks.")),
			ui.Button("Reorder Roles", func(u ggui.UI) { m.reorderRolesDialog(u, g.ID) }).Outline().Size(ui.ButtonSmall),
			ui.Button("Create Role", func(u ggui.UI) { m.roleDialog(u, g, backend.Role{}) }).Size(ui.ButtonSmall),
		).Gap(8).Align(widget.AlignCenter),
		widget.Expanded(list),
	).Gap(8).Stretch()
}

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
				u.Present(ui.AlertDialog("Delete "+r.Name+"?", "Its members lose it. This cannot be undone.").
					Confirm("Delete", func(ggui.UI) {
						m.do("The role was not deleted", func(ctx context.Context, s backend.Session) error { return s.DeleteRole(ctx, g.ID, r.ID) },
							ggui.Do(dismiss))
					}).Destructive())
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
// item, given a way to ask again.
func fetchedPage[T any](m *Model, empty string, fetch func(context.Context, backend.Session) ([]T, error), row func(T, ggui.Action) ggui.Widget) ggui.Widget {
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
				return ui.Caption(empty)
			}
			rows := make([]ggui.Widget, len(st.list))
			for i, item := range st.list {
				rows[i] = row(item, load)
			}
			return widget.Scroll(widget.Column(rows...).Gap(4).Stretch())
		})
	})
}

// itemRow is a row of a list: a face, two lines and a button.
func itemRow(face ggui.Widget, title, line string, button ggui.Widget) ggui.Widget {
	return widget.Padding(widget.Row(
		face,
		widget.Expanded(widget.Column(
			widget.Text(title).NoWrap().Ellipsis(),
			ui.Caption(line).NoWrap().Ellipsis(),
		).Stretch()),
		button,
	).Gap(10).Align(widget.AlignCenter), 4, 0)
}

func invitesPage(m *Model, guild backend.ID) ggui.Widget {
	return fetchedPage(m, "There are no invites.",
		func(ctx context.Context, s backend.Session) ([]backend.Invite, error) { return s.Invites(ctx, guild) },
		func(in backend.Invite, reload ggui.Action) ggui.Widget {
			uses := countOf(in.Uses, "use")
			if in.MaxUses > 0 {
				uses = strconv.Itoa(in.Uses) + " of " + countOf(in.MaxUses, "use")
			}
			parts := []string{uses, "never expires"}
			if !in.Expires.IsZero() {
				parts[1] = "expires " + in.Expires.Local().Format("January 2, 15:04")
			}
			if in.Channel != "" {
				parts = append([]string{"#" + in.Channel}, parts...)
			}
			if in.By.ID.Valid() {
				parts = append(parts, "by "+in.By.Name)
			}
			return itemRow(picture(in.By.AvatarURL, in.By.Name, 32, 16), in.Code, strings.Join(parts, ", "),
				ui.Button("Revoke", func(u ggui.UI) {
					u.Present(ui.AlertDialog("Revoke "+in.Code+"?", "The link stops working for everyone who has it.").
						Confirm("Revoke", func(ggui.UI) {
							m.do("The invite was not revoked", func(ctx context.Context, s backend.Session) error { return s.RevokeInvite(ctx, in.Code) }, reload)
						}).Destructive())
				}).Outline().Size(ui.ButtonSmall).Name("Revoke "+in.Code))
		})
}

func bansPage(m *Model, guild backend.ID) ggui.Widget {
	return fetchedPage(m, "Nobody is banned.",
		func(ctx context.Context, s backend.Session) ([]backend.Ban, error) { return s.Bans(ctx, guild) },
		func(b backend.Ban, reload ggui.Action) ggui.Widget {
			return itemRow(picture(b.User.AvatarURL, b.User.Name, 32, 16), b.User.Name, cmp(b.Reason, "No reason given"),
				ui.Button("Unban", func(ggui.UI) {
					m.do("The ban was not lifted", func(ctx context.Context, s backend.Session) error { return s.Unban(ctx, guild, b.User.ID) }, reload)
				}).Outline().Size(ui.ButtonSmall).Name("Unban "+b.User.Name))
		})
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
		ui.Toast("No roles to give", "There is no role below yours.").Show(u)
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
