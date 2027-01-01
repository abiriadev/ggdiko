package app

import (
	"context"
	"fmt"
	"image/color"
	"slices"
	"strings"
	"time"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// groupColors are the grounds Discord has for a group without a picture.
// Which one is told by when the group was made.
var groupColors = [...]color.NRGBA{
	{0xe1, 0x72, 0x1f, 0xff}, {0xef, 0xbc, 0x12, 0xff}, {0x19, 0xb4, 0x91, 0xff}, {0x29, 0xc5, 0x66, 0xff},
	{0x2d, 0x8d, 0xd6, 0xff}, {0x90, 0x4f, 0xad, 0xff}, {0xe6, 0x1b, 0x58, 0xff}, {0xe4, 0x42, 0x35, 0xff},
}

// groupFace is the picture of a group: its own, or two of those in it, one
// over the corner of the other, or, with a single other, a sign on a color.
// The color behind it is for the edge between the two.
func groupFace(c backend.Channel, size float64, behind color.Color) ggui.Widget {
	switch {
	case c.IconURL != "":
		return picture(c.IconURL, c.Name, size, size/2)
	case c.Members < 3:
		ground := groupColors[uint64(c.ID)>>22%uint64(len(groupColors))]
		return widget.Box(widget.Center(glyph("members", size*.45).Color(color.White))).Size(size, size).Radius(size / 2).Fill(ground)
	}
	part, ring := size*2/3, size/16
	front := widget.Box(picture(c.Faces[1], c.Name, part, part/2)).Pad(ring).Radius(part/2 + ring).Fill(behind)
	return widget.Box(widget.Stack(widget.EmptyBox().Size(size, size)).
		Over(widget.Align(picture(c.Faces[0], c.Name, part, part/2)).Left().Top()).
		Over(nudged(widget.Align(front).Right().Bottom(), ring, ring))).Size(size, size)
}

// groupWithStatus is the same with the dot of a group somebody of is
// online.
func groupWithStatus(c backend.Channel, size float64, behind color.Color) ggui.Widget {
	face := groupFace(c, size, behind)
	if c.Status != backend.StatusOnline {
		return face
	}
	return withStatus(face, c.Status, behind)
}

// groupTitle heads a group with its picture and its name, which are edited
// by a tap.
func groupTitle(m *Model) ggui.Widget {
	now := ggui.Map(m.Current, func(c backend.Channel) backend.Channel {
		return backend.Channel{ID: c.ID, Name: c.Name, IconURL: c.IconURL, Faces: c.Faces, Members: c.Members, Status: c.Status, Named: c.Named}
	})
	return ggui.View(now, func(c backend.Channel) ggui.Widget {
		hover := ggui.State(false)
		pencil := ggui.View(hover, func(over bool) ggui.Widget {
			if !over {
				return widget.EmptyBox().Size(16, 16)
			}
			return glyph("pencil", 16).Color(strongColor)
		})
		title := ui.ButtonWith(widget.Row(
			groupWithStatus(c, 20, theme.Bg),
			widget.Flexible(widget.Padding(widget.Text(c.Name).Size(16).Weight(ggui.WeightMedium).Color(strongColor).NoWrap().Ellipsis(), 0, 0, 0, 4)),
			pencil,
		).Gap(8).Align(widget.AlignCenter), func(u ggui.UI) { m.editGroupDialog(u, c) }).
			Ghost().Pad(0, 8).Radius(8).Name("Edit Group")
		return nudged(ui.Tooltip(widget.Within(widget.Box(title).Height(32)).
			OnHover(func(over bool) { ggui.RunAction(ggui.SetTo(hover, over)) }), "Edit Group"), -8, 0)
	})
}

// editGroupDialog changes the name and the picture of a group.
func (m *Model) editGroupDialog(u ggui.UI, c backend.Channel) {
	first := ""
	if c.Named {
		first = c.Name
	}
	name, changed := ggui.State(first), ggui.State(false)
	source := ggui.State(c.IconURL)
	var icon []byte
	var shown ggui.OverlayHandle
	choose := func(u ggui.UI) {
		m.choosePicture(u, "Choose a picture", iconPicture, func(u ggui.UI, _ string, data []byte) {
			icon = data
			u.Set(source, dataURL(data))
			u.Set(changed, true)
		})
	}
	face := ggui.View(source, func(url string) ggui.Widget {
		var inside ggui.Widget = widget.Box(widget.Center(glyph("members", 64).Color(theme.MutedFg))).Size(120, 120).Radius(60).Fill(tileGround)
		if url != "" {
			inside = picture(url, c.Name, 120, 60)
		}
		edit := widget.Box(widget.Center(glyph("pencil", 20).Color(subtleColor))).Size(32, 32).Radius(16).Fill(theme.Secondary)
		button := ui.ButtonWith(widget.Stack(inside).
			Over(nudged(widget.Align(widget.Box(edit).Pad(4).Radius(20).Fill(theme.Card)).Right().Top(), 4, -4)), choose).
			Variant(bareRow).Pad(0).Radius(60).Name("Edit Group Icon")
		parts := []ggui.Widget{button}
		if url != "" {
			parts = append(parts, ui.ButtonWith(widget.Text("Remove Icon").Size(14).Weight(ggui.WeightMedium).Color(theme.Destructive), func(u ggui.UI) {
				icon = nil
				u.Set(source, "")
				u.Set(changed, true)
			}).Ghost().Size(ui.ButtonSmall).Name("Remove Icon"))
		}
		return widget.Column(parts...).Gap(8).Align(widget.AlignCenter)
	})
	same := ggui.Combine(name, changed, func(name string, changed bool) bool { return name == first && !changed })
	save := func(u ggui.UI) {
		if u.Peek(same) {
			return
		}
		var e backend.GroupEdit
		if now := u.Peek(name); now != first {
			e.Name = &now
		}
		if u.Peek(changed) {
			e.Icon = &icon
		}
		shown.Dismiss()
		m.do("The group was not changed", func(ctx context.Context, s backend.Session) error {
			return s.EditGroup(ctx, c.ID, e)
		}, nil)
	}
	hint := ""
	if !c.Named {
		hint = c.Name
	}
	shown = modal{
		title: "Edit Group",
		body: widget.Column(face, field(widget.AutoFocus(widget.TextInput(name).Name("Group name").Placeholder(hint).Style(ggui.TextStyle{Size: 16}).
			Filter(func(s string) string { return firstLetters(s, 100) }).OnSubmit(func(string) { ggui.RunAction(save) })), 40)).Gap(24).Stretch(),
		buttons: []*ui.ButtonWidget{
			ui.Button("Cancel", func(ggui.UI) { shown.Dismiss() }).Secondary(),
			ui.Button("Save", save).BindDisabled(same),
		},
	}.show(u)
}

// firstLetters is a text cut after so many letters.
func firstLetters(s string, most int) string {
	if r := []rune(s); len(r) > most {
		return string(r[:most])
	}
	return s
}

// groupInviteDialog has friends come into a group, or makes a link that
// others come in by.
func (m *Model) groupInviteDialog(u ggui.UI, c backend.Channel) {
	s := m.session
	if s == nil {
		return
	}
	in := map[backend.ID]bool{}
	for _, row := range s.Members(c.ID).Rows {
		in[row.Member.User.ID] = true
	}
	friends := slices.DeleteFunc(slices.Clone(u.Peek(m.Contacts)), func(f backend.Contact) bool { return !isFriend(f) || in[f.User.ID] })
	query, picked := ggui.State(""), ggui.State([]backend.ID(nil))
	var shown ggui.OverlayHandle
	add := func(u ggui.UI) {
		ids := u.Peek(picked)
		if len(ids) == 0 {
			return
		}
		shown.Dismiss()
		m.do("They were not added", func(ctx context.Context, s backend.Session) error { return s.AddToGroup(ctx, c.ID, ids) }, nil)
	}
	shown = modal{
		title: "Invite to Group DM", near: true,
		under: widget.TextOf(ggui.Map(picked, func(ids []backend.ID) string {
			return fmt.Sprintf("%d / %d member limit", len(ids)+c.Members, backend.GroupLimit)
		})).Size(16).LineHeight(1.25).Color(subtleColor),
		body: widget.Column(
			widget.Row(
				widget.Expanded(field(widget.AutoFocus(widget.TextInput(query).Name("Search friends").Placeholder("Search").Style(ggui.TextStyle{Size: 16})), 42)),
				widget.Box(ui.Button("Add", add).BindDisabled(ggui.Map(picked, func(ids []backend.ID) bool { return len(ids) == 0 }))).Size(100, 40),
			).Gap(8).Align(widget.AlignStart),
			widget.Text("Add friends or server members to group DMs.").Size(12).LineHeight(16.0/12).Color(subtleColor),
		).Gap(4).Stretch(),
		more: widget.Box(friendPicker(friends, query, picked, backend.GroupLimit-c.Members)).Height(308),
		foot: groupLink(m, c.ID),
	}.show(u)
}

// groupLink is a link into a group, made as it comes to be shown.
func groupLink(m *Model, channel backend.ID) ggui.Widget {
	state := ggui.State(inviteState{loading: true})
	s := m.session
	m.port.Post(func(u ggui.UI) {
		u.Async(channel, func(ctx context.Context, id backend.ID) (string, error) {
			ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
			defer cancel()
			return s.CreateInvite(ctx, id, backend.InviteOptions{MaxAge: 24 * time.Hour})
		}, func(u ggui.UI, link string, err error) {
			if err != nil {
				u.Set(state, inviteState{err: "The link was not made: " + err.Error()})
				return
			}
			u.Set(state, inviteState{link: link})
		})
	})
	line := ggui.View(state, func(st inviteState) ggui.Widget {
		if st.err != "" {
			return widget.Text(st.err).Size(14).Color(theme.Destructive)
		}
		label := "Copy"
		if st.copied {
			label = "Copied"
		}
		return widget.Box(widget.Row(
			widget.Expanded(widget.Text(st.link).Size(16).LineHeight(1.25).NoWrap().Ellipsis().Selectable()),
			widget.Box(ui.Button(label, func(u ggui.UI) {
				ggui.CurrentClipboard().Write(st.link)
				st.copied = true
				u.Set(state, st)
			}).Size(ui.ButtonSmall).Radius(3).Name("Copy link").Disabled(st.link == "")).Size(73, 30),
		).Gap(8).Align(widget.AlignCenter)).Height(40).Pad(0, 4, 0, 10).Radius(8).Fill(inputFill).Border(1, theme.InputBorder)
	})
	return widget.Column(
		fieldLabel("Or, send an invite link"), widget.EmptyBox().Height(8), line, widget.EmptyBox().Height(4),
		widget.Text("Your invite link expires in 24 hours.").Size(12).LineHeight(16.0/12).Color(subtleColor),
	).Stretch()
}

// groupInviteButton opens that from under those in the group, or from its
// beginning.
func groupInviteButton(m *Model, c backend.Channel) *ui.ButtonWidget {
	return ui.ButtonWith(widget.Row(glyph("invite", 20), widget.Text("Invite to Group DM").Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).NoWrap()).
		Gap(4).Align(widget.AlignCenter), func(u ggui.UI) { m.groupInviteDialog(u, c) }).Secondary()
}

// groupBeginning is how a group begins: its picture, its name and what can
// be done about it.
func groupBeginning(m *Model) ggui.Widget {
	now := ggui.Map(m.Current, func(c backend.Channel) backend.Channel {
		return backend.Channel{ID: c.ID, Name: c.Name, IconURL: c.IconURL, Faces: c.Faces, Members: c.Members, Named: c.Named}
	})
	return ggui.View(now, func(c backend.Channel) ggui.Widget {
		return beginning(groupFace(c, 80, theme.Bg), c.Name, widget.Column(
			widget.RichText(widget.Span("Welcome to the beginning of the "), widget.Span(c.Name).Weight(ggui.WeightSemibold), widget.Span(" group.")).
				Size(16).LineHeight(1.25).Color(subtleColor),
			widget.Row(
				groupInviteButton(m, c).Name("Invite friends to the group"),
				ui.ButtonWith(widget.Row(glyph("pencil", 20), widget.Text("Edit Group").Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).NoWrap()).
					Gap(4).Align(widget.AlignCenter), func(u ggui.UI) { m.editGroupDialog(u, c) }).Secondary().Name("Edit the group"),
			).Gap(8),
		).Gap(16).Stretch())
	})
}

// friendPicker lists the friends a query names, to pick as many of as
// there is room for.
func friendPicker(friends []backend.Contact, query ggui.Source[string], picked *ggui.StateValue[[]backend.ID], room int) ggui.Widget {
	toggle := func(id backend.ID) ggui.Action {
		return func(u ggui.UI) {
			now := slices.Clone(u.Peek(picked))
			if i := slices.Index(now, id); i >= 0 {
				now = slices.Delete(now, i, i+1)
			} else if len(now) < room {
				now = append(now, id)
			}
			u.Set(picked, now)
		}
	}
	return ggui.View(ggui.Map(query, func(q string) string { return strings.ToLower(strings.TrimSpace(q)) }), func(q string) ggui.Widget {
		var rows []ggui.Widget
		for _, c := range friends {
			who := c.User
			if q != "" && !strings.Contains(strings.ToLower(who.Name), q) && !strings.Contains(strings.ToLower(who.Username), q) {
				continue
			}
			on := ggui.Map(picked, func(ids []backend.ID) bool { return slices.Contains(ids, who.ID) })
			rows = append(rows, ui.ButtonWith(widget.Row(
				withStatus(face(who, 32), c.Status, theme.Card),
				widget.Expanded(widget.Column(
					widget.Text(who.Name).Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).Color(theme.Fg).NoWrap().Ellipsis(),
					widget.Text(who.Username).Size(12).LineHeight(16.0/12).Color(theme.MutedFg).NoWrap().Ellipsis(),
				).Gap(0).Stretch()),
				ggui.View(on, checkMark),
			).Gap(8).Align(widget.AlignCenter), toggle(who.ID)).Ghost().Start().Pad(6, 8).Radius(8).
				BindSelected(on).Name("Pick "+who.Name))
		}
		if len(rows) == 0 {
			none := "No friends match that search."
			if len(friends) == 0 {
				none = "No friends to message yet"
			}
			return widget.Padding(widget.Text(none).Size(14).Color(theme.MutedFg).Align(0.5), 24, 0)
		}
		return widget.Scroll(widget.Padding(widget.Column(rows...).Stretch(), 12, 16, 12, 16))
	})
}
