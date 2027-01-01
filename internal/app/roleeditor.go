package app

import (
	"context"
	"image/color"
	"slices"
	"strconv"
	"strings"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// roleTab is a part of what there is to change about a role.
type roleTab int

const (
	roleDisplay roleTab = iota
	rolePermits
	roleMembers
)

// noColor is what a role without a color is shown in.
var noColor = rgb(0x99aab5)

// rolesPage lists the roles, or once one is opened edits it beside the
// others.
func rolesPage(m *Model, g backend.Guild) ggui.Widget {
	at, tab := ggui.State(backend.ID(0)), ggui.State(roleDisplay)
	open := func(u ggui.UI, r backend.ID, t roleTab) {
		if r == g.ID {
			t = rolePermits
		}
		u.Set(tab, t)
		u.Set(at, r)
	}
	create := func(ggui.UI) {
		var made backend.ID
		m.attempt(func(ctx context.Context, s backend.Session) (err error) {
			made, err = s.CreateRole(ctx, g.ID, backend.RoleEdit{Name: "new role"})
			return err
		}, func(u ggui.UI, err error) {
			if err != nil {
				m.complain(u, "The role was not made", err)
				return
			}
			open(u, made, roleDisplay)
		})
	}
	return ggui.View(ggui.Map(at, backend.ID.Valid), func(editing bool) ggui.Widget {
		if !editing {
			return m.pageColumn(roleList(m, g, open, create))
		}
		return roleEditor(m, g, at, tab, open, create)
	})
}

// roleEditor is a role beside the list of them.
func roleEditor(m *Model, g backend.Guild, at *ggui.StateValue[backend.ID], tab *ggui.StateValue[roleTab], open func(ggui.UI, backend.ID, roleTab), create ggui.Action) ggui.Widget {
	leave := m.leaving
	back := ui.ButtonWith(widget.Row(lucide.ArrowLeft.Icon().Size(24).Color(strongColor), widget.Text("Back").Size(16).LineHeight(1.25).Weight(ggui.WeightSemibold).Color(strongColor)).Gap(8).Align(widget.AlignCenter),
		leave.try(m, ggui.SetTo(at, 0))).Variant(bareLook).Pad(0).Name("Back")
	others := ggui.View(m.Changes, func(int) ggui.Widget {
		if m.session == nil {
			return ggui.Empty()
		}
		var rows []ggui.Widget
		for _, r := range append(slices.Clone(m.session.Roles(g.ID)), backend.Role{ID: g.ID, Name: "@everyone"}) {
			on := ggui.Equal(at, r.ID)
			dot := color.Color(noColor)
			if r.Color != 0 {
				dot = rgb(r.Color)
			}
			rows = append(rows, widget.Box(ui.ButtonWith(widget.Row(
				widget.Padding(widget.EmptyBox().Size(12, 12).Radius(6).Fill(dot), 0, 4),
				widget.Expanded(widget.Text(r.Name).Style(line18).Color(strongColor).NoWrap().Ellipsis()),
			).Gap(4).Align(widget.AlignCenter), leave.try(m, func(u ggui.UI) { open(u, r.ID, u.Peek(tab)) })).Start().Pad(8).Radius(8).
				Name("Role "+r.Name).BindSelected(on).BindVariant(ggui.Map(on, func(on bool) *ui.ButtonVariant {
				if on {
					return rowShown
				}
				return fullQuiet
			}))).Height(34))
		}
		return widget.Column(rows...).Gap(4).Stretch()
	})
	side := widget.Box(widget.Column(
		widget.Padding(widget.Row(widget.Expanded(widget.Row(back)),
			ui.Tooltip(ui.ButtonWith(lucide.Plus.Icon().Size(20).Color(strongColor), leave.try(m, create)).Variant(bareLook).Size(tool24).Name("Create Role"), "Create Role"),
		).Align(widget.AlignCenter), fullTop, 14, 24, 24),
		widget.Expanded(widget.Scroll(widget.Padding(others, 0, 24, 40, 34))),
	).Stretch()).Width(231)
	body := ggui.View(at, func(id backend.ID) ggui.Widget {
		if !id.Valid() {
			return ggui.Empty()
		}
		return roleForm(m, g, id, tab, ggui.SetTo(at, 0))
	})
	return widget.Row(side, widget.EmptyBox().Width(1).Fill(rowTint), widget.Expanded(body)).Stretch()
}

// roleForm is what there is to change about a role, in tabs.
func roleForm(m *Model, g backend.Guild, id backend.ID, tab *ggui.StateValue[roleTab], gone ggui.Action) ggui.Widget {
	const wide = 442.0
	return savedForm(m, "the role",
		func(_ context.Context, s backend.Session) (backend.RoleEdit, error) {
			return roleIn(s, g.ID, id).Edit(), nil
		},
		func(a, b backend.RoleEdit) bool { return a == b },
		func(ctx context.Context, s backend.Session, _, now backend.RoleEdit) error {
			now.Name = strings.TrimSpace(now.Name)
			return s.EditRole(ctx, g.ID, id, now)
		},
		func(now *ggui.StateValue[backend.RoleEdit]) ggui.Widget {
			everyone := id == g.ID
			role := roleIn(m.session, g.ID, id)
			name := role.Name
			if everyone {
				name = "@everyone"
			}
			// What one may not do oneself, and roles of a higher rank, are
			// only to look at.
			fixed := !everyone && !role.Below
			people := ggui.State(0)
			refresh := ggui.State(0)
			title := ggui.Map(now, func(e backend.RoleEdit) string {
				if everyone {
					return "Edit Role \u2014 " + name
				}
				return "Edit Role \u2014 " + e.Name
			})
			more := ui.MenuWith(lucide.Ellipsis.Icon().Size(24).Color(strongColor), m.roleEntriesThen(g, role, gone)...).Name("More Options")
			more.Trigger().Variant(bareLook).Size(tool24)
			tabs := make([]ggui.Widget, 0, 4)
			for _, t := range []struct {
				at   roleTab
				name string
			}{{roleDisplay, "Display"}, {rolePermits, "Permissions"}, {roleMembers, "Manage Members"}} {
				on := ggui.Equal(tab, t.at)
				word := ggui.Source[string](ggui.Const(t.name))
				if t.at == roleMembers && !everyone {
					word = ggui.Map(people, func(n int) string { return t.name + " (" + strconv.Itoa(n) + ")" })
				}
				ink := ggui.Map(on, func(on bool) color.Color {
					if on {
						return textBrand
					}
					return subtleColor
				})
				tabs = append(tabs, ui.ButtonWith(widget.Stack(
					widget.Padding(widget.TextOf(word).Size(14).LineHeight(1).Weight(ggui.WeightSemibold).BindColor(ink).NoWrap(), 0, 0, 16, 0),
				).Over(widget.Align(ggui.View(on, func(on bool) ggui.Widget {
					if on {
						return widget.Row(widget.Expanded(widget.EmptyBox().Height(2).Radius(1).Fill(textBrand)))
					}
					return widget.EmptyBox()
				})).At(0, 1), ggui.EdgeInsets{}), ggui.SetTo(tab, t.at)).Variant(bareLook).Pad(0).Radius(0).Name(t.name).BindSelected(on).Disabled(everyone && t.at != rolePermits))
			}
			head := widget.Box(widget.Column(
				widget.Row(widget.Expanded(widget.TextOf(title).Size(16).LineHeight(1.25).Weight(ggui.WeightSemibold).Color(strongColor).NoWrap().Ellipsis()), more).Gap(16).Align(widget.AlignCenter),
				widget.EmptyBox().Height(46),
				widget.Row(tabs...).Gap(56),
				widget.EmptyBox().Height(1).Fill(rowTint),
			).Stretch()).Width(wide+48).Pad(fullTop, 24, 0, 24)
			// How many have the role is told at once, the tab is not.
			var sizes map[backend.ID]int
			m.attempt(func(ctx context.Context, s backend.Session) (err error) {
				sizes, err = s.RoleCounts(ctx, g.ID)
				return err
			}, func(u ggui.UI, err error) {
				if err == nil {
					u.Set(people, sizes[id])
				}
			})
			body := ggui.View(tab, func(t roleTab) ggui.Widget {
				var page ggui.Widget
				over := 15.0
				switch t {
				case roleDisplay:
					over = 31
					page = roleLooks(m, role, now, fixed)
				case rolePermits:
					page = rolePermissions(g, role, now, fixed)
				case roleMembers:
					over = 23
					page = ggui.View(refresh, func(int) ggui.Widget {
						return roleMemberList(m, g, role, fixed, func(u ggui.UI, n int) { u.Set(people, n) }, func(u ggui.UI) { u.Set(refresh, u.Peek(refresh)+1) })
					})
				}
				return widget.Scroll(widget.Row(widget.Box(page).Width(wide+48).Pad(over, 24, 80, 24)))
			})
			return widget.Column(head, widget.Expanded(body)).Stretch()
		})
}

// roleIn is a role of a server as the session has it, its own ID standing
// for the role everyone has.
func roleIn(s backend.Session, guild, id backend.ID) backend.Role {
	if s == nil {
		return backend.Role{}
	}
	if id == guild {
		return s.Everyone(guild)
	}
	for _, r := range s.Roles(guild) {
		if r.ID == id {
			return r
		}
	}
	return backend.Role{}
}

// needed is the name of a field that is not to be left empty.
func needed(title string) ggui.Widget {
	return widget.RichText(widget.Span(title), widget.Span(" *").Color(theme.Destructive).Weight(ggui.WeightRegular)).
		Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).Color(strongColor)
}

// roleLooks is what a role is called and how it shows.
func roleLooks(m *Model, role backend.Role, now *ggui.StateValue[backend.RoleEdit], fixed bool) ggui.Widget {
	type edit = backend.RoleEdit
	tintOf := of(now, func(e edit) uint32 { return e.Color }, func(e *edit, v uint32) { e.Color = v })
	flip := func(title, note string, get func(edit) bool, set func(*edit, bool)) ggui.Widget {
		return widget.Row(widget.Expanded(label(title, note)), toggle(title, of(now, get, set), ggui.Const(fixed))).Gap(24).Align(rowAlign(note))
	}
	return widget.Column(
		widget.Column(needed("Role name"), fieldBox(of(now, func(e edit) string { return e.Name }, func(e *edit, v string) { e.Name = v }), "Role name", "", 100)).Gap(8).Stretch(),
		thinRule(),
		widget.Column(
			widget.Column(needed("Role color"), widget.Text("Members use the color of the highest role they have on the roles list.").Size(14).LineHeight(18.0/14).Color(subtleColor)).Gap(4).Stretch(),
			roleSwatches(tintOf, fixed),
		).Gap(8).Stretch(),
		rolePreview(m, role, now),
		thinRule(),
		flip("Display role members separately from online members", "", func(e edit) bool { return e.Hoist }, func(e *edit, v bool) { e.Hoist = v }),
		thinRule(),
		flip("Allow anyone to @mention this role", "Note: Members with the \"Mention @everyone, @here, and All Roles\" permission will always be able to ping this role.",
			func(e edit) bool { return e.Mentionable }, func(e *edit, v bool) { e.Mentionable = v }),
	).Gap(24).Stretch()
}

// roleTints are the colors offered for a role, a row of lighter ones over
// one of darker.
var roleTints = [2][10]uint32{
	{0x1abc9c, 0x2ecc71, 0x3498db, 0x9b59b6, 0xe91e63, 0xf1c40f, 0xe67e22, 0xe74c3c, 0x95a5a6, 0x607d8b},
	{0x11806a, 0x1f8b4c, 0x206694, 0x71368a, 0xad1457, 0xc27c0e, 0xa84300, 0x992d22, 0x979c9f, 0x546e7a},
}

// roleSwatches chooses the color of a role: none, one of one's own, or one
// of those offered.
func roleSwatches(chosen ggui.Binding[uint32], fixed bool) ggui.Widget {
	picking := ggui.State(false)
	own := func(c uint32) bool {
		return c != 0 && !slices.Contains(roleTints[0][:], c) && !slices.Contains(roleTints[1][:], c)
	}
	now := ggui.Derived(func(r ggui.Read) uint32 { return r.Get(chosen) })
	check := func(size float64) ggui.Widget {
		return widget.Center(lucide.Check.Icon().Size(size).Color(color.White))
	}
	none := ggui.View(now, func(c uint32) ggui.Widget {
		box := widget.EmptyBox().Size(66, 50)
		if c == 0 {
			box = widget.Box(check(32)).Size(66, 50)
		}
		return box.Radius(8).Fill(noColor)
	})
	custom := ggui.View(now, func(c uint32) ggui.Widget {
		var inside ggui.Widget = widget.EmptyBox()
		if own(c) {
			inside = check(32)
		}
		box := widget.Box(widget.Stack(widget.Box(inside).Size(64, 48)).Over(widget.Align(glyph("pencil", 14).Color(strongColor)).At(1, 0), ggui.EdgeInsets{Top: 4, Right: 4})).Size(66, 50).Radius(8).Border(1, theme.Border)
		if own(c) {
			box = box.Fill(rgb(c))
		}
		return box
	})
	card := ggui.If(picking, func() ggui.Widget {
		var c uint32
		ggui.RunAction(func(u ggui.UI) { c = u.Peek(chosen) })
		return colorCard(c, false, func(u ggui.UI, c uint32) { u.Set(chosen, c&0xffffff) })
	})
	rows := make([]ggui.Widget, 2)
	for i, line := range roleTints {
		cells := make([]ggui.Widget, len(line))
		for j, c := range line {
			cells[j] = ui.ButtonWith(ggui.View(now, func(now uint32) ggui.Widget {
				if now == c {
					return widget.Box(check(14)).Size(20, 20).Radius(8).Fill(rgb(c))
				}
				return widget.EmptyBox().Size(20, 20).Radius(8).Fill(rgb(c))
			}), ggui.SetTo(chosen, c)).Variant(bareLook).Pad(0).Radius(8).Name("Color " + colorText(c)).Disabled(fixed)
		}
		rows[i] = widget.Row(cells...).Gap(10)
	}
	return widget.Row(
		ui.Tooltip(ui.ButtonWith(none, ggui.SetTo(chosen, 0)).Variant(bareLook).Pad(0).Radius(8).Name("No color").Disabled(fixed), "Default"),
		widget.Popup(ui.Tooltip(ui.ButtonWith(custom, func(u ggui.UI) { u.Toggle(picking) }).Variant(bareLook).Pad(0).Radius(8).Name("Custom Color").Disabled(fixed), "Custom Color"), card).
			BindOpen(picking).Side(widget.PopupRight).Align(widget.PopupStart).Gap(8),
		widget.Column(rows...).Gap(10),
	).Gap(10)
}

// rolePreview is a message by one with the role, on the ground of each
// theme.
func rolePreview(m *Model, role backend.Role, now *ggui.StateValue[backend.RoleEdit]) ggui.Widget {
	return ggui.View(ggui.Map(now, func(e backend.RoleEdit) uint32 { return e.Color }), func(c uint32) ggui.Widget {
		var me backend.User
		ggui.RunAction(func(u ggui.UI) { me = u.Peek(m.Me) })
		rows := make([]ggui.Widget, 0, 4)
		for _, on := range []struct{ ground, name, time, text color.Color }{
			{rgb(0x36373e), rgb(0xffffff), rgb(0x9d9ea5), rgb(0xf3f3f4)},
			{rgb(0x202024), rgb(0xfbfbfb), rgb(0x81828a), rgb(0xefeff1)},
			{rgb(0x000000), rgb(0xdcdcdf), rgb(0x73747d), rgb(0xd4d5d8)},
			{rgb(0xfbfbfb), rgb(0x28282d), rgb(0x70717a), rgb(0x2e2e34)},
		} {
			ink := on.name
			if c != 0 {
				ink = rgb(c)
			}
			name := []ggui.Widget{widget.Flexible(widget.Text(me.Name).Size(16).LineHeight(22.0 / 16).Weight(ggui.WeightMedium).Color(ink).NoWrap().Ellipsis())}
			if role.Icon != "" {
				name = append(name, roleIcon(backend.User{RoleIcon: role.Icon}, 20))
			}
			name = append(name, widget.Text(m.Now().Local().Format("3:04 PM")).Size(12).LineHeight(22.0/12).Weight(ggui.WeightMedium).Color(on.time).NoWrap())
			rows = append(rows, widget.Box(widget.Row(
				widget.Padding(picture(me.AvatarURL, me.Name, 40, 20), 2, 0, 0, 0),
				widget.Expanded(widget.Column(widget.Row(name...).Gap(4).Align(widget.AlignCenter),
					widget.Text("rocks are really old").Size(16).LineHeight(22.0/16).Color(on.text).NoWrap().Ellipsis()).Stretch()),
			).Gap(16)).Height(80).Pad(18, 16).Fill(on.ground))
		}
		return widget.Box(widget.Column(rows...).Stretch()).Radius(8).Border(1, theme.Border).Clip()
	})
}

// rolePermissions is what those with the role may do everywhere.
func rolePermissions(g backend.Guild, role backend.Role, now *ggui.StateValue[backend.RoleEdit], fixed bool) ggui.Widget {
	clear := ui.Button("Clear permissions", func(u ggui.UI) {
		e := u.Peek(now)
		// Those the account may not give, it may not take either.
		e.Permissions &^= g.May
		u.Set(now, e)
	}).Variant(linkWords).Pad(0).Name("Clear permissions").BindDisabled(ggui.Map(now, func(e backend.RoleEdit) bool { return fixed || e.Permissions&g.May == 0 }))
	return permissionList(backend.AllPermissions, clear, func(p backend.Permission) ggui.Widget {
		// Nobody can hand out what they may not do themselves.
		return toggle(p.Name, of(now, func(e backend.RoleEdit) bool { return e.Permissions.Has(p.Bit) }, func(e *backend.RoleEdit, on bool) {
			e.Permissions = e.Permissions.With(p.Bit, on)
		}), ggui.Const(fixed || !g.May.Has(p.Bit)))
	})
}

// roleMemberList is those who have a role, to add to and to take from.
func roleMemberList(m *Model, g backend.Guild, role backend.Role, fixed bool, count func(ggui.UI, int), reload ggui.Action) ggui.Widget {
	query := ggui.State("")
	all := ggui.State(loaded[[]backend.MemberRecord]{loading: true}).WithEqual(func(a, b loaded[[]backend.MemberRecord]) bool { return false })
	var got []backend.MemberRecord
	m.attempt(func(ctx context.Context, s backend.Session) (err error) {
		got, err = s.SearchMembers(ctx, g.ID, "")
		return err
	}, func(u ggui.UI, err error) {
		next := loaded[[]backend.MemberRecord]{got: got}
		if err != nil {
			next.err = err.Error()
		} else {
			n := 0
			for _, r := range got {
				if hasRole(r, role.ID) {
					n++
				}
			}
			count(u, n)
		}
		u.Set(all, next)
	})
	// Discord replaces a member's roles as a whole.
	give := func(r backend.MemberRecord, on bool) func(context.Context, backend.Session) error {
		var ids []backend.ID
		for _, old := range r.Roles {
			if old.ID != role.ID {
				ids = append(ids, old.ID)
			}
		}
		if on {
			ids = append(ids, role.ID)
		}
		return func(ctx context.Context, s backend.Session) error { return s.SetRoles(ctx, g.ID, r.User.ID, ids) }
	}
	add := func(u ggui.UI) {
		records := map[backend.ID]backend.MemberRecord{}
		for _, r := range u.Peek(all).got {
			records[r.User.ID] = r
		}
		m.pickPeople(u, peoplePick{
			title: "Add members", button: "Add", guild: g.ID,
			under: widget.RichText(widget.Span("Select up to 30 members to add to role "), widget.Span(role.Name).Weight(ggui.WeightSemibold)).Size(16).LineHeight(1.25).Color(subtleColor),
			has:   func(_ ggui.UI, id backend.ID) bool { r, ok := records[id]; return ok && hasRole(r, role.ID) },
			add: func(_ ggui.UI, picked []backend.MemberRecord) {
				m.do("The members were not added", func(ctx context.Context, s backend.Session) error {
					for _, r := range picked[:min(len(picked), 30)] {
						if err := give(r, true)(ctx, s); err != nil {
							return err
						}
					}
					return nil
				}, reload)
			},
		})
	}
	may := !fixed && !role.Managed
	search := []ggui.Widget{widget.Expanded(findField(query, "Search Members"))}
	if may {
		search = append(search, ui.Button("Add Members", add).Size(ui.ButtonSmall).Name("Add Members"))
	}
	type shown struct {
		q  string
		st loaded[[]backend.MemberRecord]
	}
	list := ggui.View(ggui.Combine(query, all, func(q string, st loaded[[]backend.MemberRecord]) shown {
		return shown{strings.ToLower(strings.TrimSpace(q)), st}
	}).
		WithEqual(func(a, b shown) bool { return false }), func(now shown) ggui.Widget {
		if note, ok := pageNote(now.st, "the members"); ok {
			return note
		}
		var rows []ggui.Widget
		for _, r := range now.st.got {
			if !hasRole(r, role.ID) || !strings.Contains(strings.ToLower(r.User.Name+" "+r.User.Username), now.q) {
				continue
			}
			line := []ggui.Widget{
				picture(r.User.AvatarURL, r.User.Name, 24, 12), widget.EmptyBox().Width(8),
				widget.Expanded(widget.Row(
					widget.Flexible(widget.Text(r.User.Name).Size(14).LineHeight(18.0/14).Weight(ggui.WeightSemibold).Color(strongColor).NoWrap().Ellipsis()),
					widget.Flexible(widget.Text(r.User.Username).Size(14).LineHeight(18.0/14).Color(subtleColor).NoWrap().Ellipsis()),
				).Gap(4)),
			}
			if may {
				line = append(line, ui.ButtonWith(glyph("circle-x", 16).Color(subtleColor), func(ggui.UI) {
					m.do("The role was not taken", give(r, false), reload)
				}).Variant(bareLook).Size(tool16).Name("Remove "+r.User.Name))
			}
			rows = append(rows, widget.Box(widget.Row(line...).Align(widget.AlignCenter)).Height(40).Pad(0, 8))
		}
		if len(rows) == 0 {
			says := []widget.TextSpan{widget.Span("No members were found. ")}
			if may {
				says = append(says, widget.Span("Add members to this role.").Color(linkColor).OnTap(func() { m.port.Post(add) }))
			}
			return widget.Box(widget.Row(glyph("members", 24).Color(theme.MutedFg),
				widget.Expanded(widget.RichText(says...).Size(14).LineHeight(18.0/14).Weight(ggui.WeightSemibold).Color(theme.MutedFg))).Gap(8).Align(widget.AlignCenter)).Height(40).Pad(0, 8)
		}
		return widget.Column(rows...).Stretch()
	})
	return widget.Column(widget.Row(search...).Gap(16).Align(widget.AlignCenter), list).Gap(24).Stretch()
}

func hasRole(r backend.MemberRecord, role backend.ID) bool {
	return slices.ContainsFunc(r.Roles, func(o backend.Role) bool { return o.ID == role })
}
