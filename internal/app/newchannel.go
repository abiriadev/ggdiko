package app

import (
	"context"
	"image/color"
	"slices"
	"strings"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// litField is the frame of a field: inner in a box that is height tall and
// takes the width there is, with a thicker line around it in Discord's blurple
// while something in it has the focus.
func litField(height float64, inner ggui.Widget) ggui.Widget {
	at := new(ggui.FocusRef)
	return litFieldOn(at, height, at.Attach(inner))
}

// litFieldOn is litField for one where something else that takes the keys
// stands before the text, which at is attached to. Without at there is no
// text to write in it.
func litFieldOn(at *ggui.FocusRef, height float64, inner ggui.Widget) ggui.Widget {
	writing := ggui.State(false)
	// The frame is under the field, which is not to be made anew, and lose
	// the focus, as its line changes.
	frame := ggui.View(writing, func(on bool) ggui.Widget {
		if on {
			return widget.EmptyBox().Height(height).Radius(8).Fill(inputFill).Border(2, blurple)
		}
		return widget.EmptyBox().Height(height).Radius(8).Fill(inputFill).Border(1, theme.InputBorder)
	})
	return widget.Stack(widget.Column(frame).Stretch()).Over(
		widget.Within(reached(at, widget.Box(widget.Align(inner).At(0, .5)).Height(height))).
			OnFocus(func(in bool) { ggui.RunAction(ggui.SetTo(writing, in)) }),
		ggui.EdgeInsets{})
}

// reached has a press anywhere on what is around a text go to the text, as
// the room around it is the text's own in Discord.
func reached(at *ggui.FocusRef, around ggui.Widget) ggui.Widget {
	if at == nil {
		return around
	}
	return widget.Pointer(around).OnDown(func(ev ggui.PointerEvent) {
		if ev.Button == ggui.MouseButtonLeft {
			at.Focus()
		}
	}).Cursor(ggui.CursorShapeText)
}

// lineField is a field of one line as Discord draws one: ggui's own, in
// the frame of litField.
func lineField(text *ui.TextFieldWidget) ggui.Widget {
	return litField(40, widget.Align(text.Ghost()).At(0, .5))
}

// inField is a field of some parts beside one another, 40 high: an icon
// and what is written.
func inField(gap, pad float64, parts ...ggui.Widget) ggui.Widget {
	at := new(ggui.FocusRef)
	return litFieldOn(at, 40, at.Attach(inLine(gap, pad, parts...)))
}

// inLine puts parts beside one another, in the middle of the height.
func inLine(gap, pad float64, parts ...ggui.Widget) ggui.Widget {
	return widget.Align(widget.Padding(widget.Row(parts...).Gap(gap).Align(widget.AlignCenter), 0, pad)).At(0, .5)
}

// fieldLabel is what is over a field of a dialog.
func fieldLabel(text string) *widget.TextWidget {
	return widget.Text(text).Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).Color(strongColor)
}

// kindOffer is a kind of channel to make one of.
type kindOffer struct {
	kind        backend.ChannelKind
	label, note string
	// community is whether only a server that is a community may have it.
	community bool
}

var kindOffers = []kindOffer{
	{backend.KindText, "Text", "Send messages, images, GIFs, emoji, opinions, and puns", false},
	{backend.KindVoice, "Voice", "Hang out together with voice, video, and screen share", false},
	{backend.KindForum, "Forum", "Create a space for organized discussions", false},
	{backend.KindAnnouncement, "Announcement", "Important updates for people in and out of the server", true},
	{backend.KindStage, "Stage", "Host events, panels, and Q&As for an audience", true},
}

// channelName writes a name as Discord does for channels of a kind: those
// to write in have neither capitals nor spaces.
func channelName(kind backend.ChannelKind, name string) string {
	if kind != backend.KindCategory && !kind.Speaks() {
		name = strings.ReplaceAll(strings.ToLower(name), " ", "-")
	}
	return cutTo(name, 100)
}

// newChannel is a channel, or a category, that is being made.
type newChannel struct {
	guild, parent backend.ID
	kind          *ggui.StateValue[backend.ChannelKind]
	name          *ggui.StateValue[string]
	private       *ggui.StateValue[bool]
	roles         *ggui.StateValue[[]backend.ID]
}

// newChannelDialog makes a channel, in a category or in none.
func (m *Model) newChannelDialog(u ggui.UI, guild, parent backend.ID) {
	m.newChannelOf(u, guild, parent, backend.KindText)
}

// newChannelOf is newChannelDialog with a kind chosen already.
func (m *Model) newChannelOf(u ggui.UI, guild, parent backend.ID, kind backend.ChannelKind) {
	m.nameChannel(u, newChannel{
		guild: guild, parent: parent, kind: ggui.State(kind), name: ggui.State(""), private: ggui.State(false),
		roles: ggui.State([]backend.ID(nil)).WithEqual(slices.Equal[[]backend.ID]),
	})
}

func (m *Model) newCategoryDialog(u ggui.UI, guild backend.ID) {
	m.newChannelOf(u, guild, 0, backend.KindCategory)
}

// nameChannel asks of what kind a new channel is, its name and whether all
// may see it.
func (m *Model) nameChannel(u ggui.UI, n newChannel) {
	if m.session == nil {
		return
	}
	var shown ggui.OverlayHandle
	category := u.Peek(n.kind) == backend.KindCategory
	d := modal{title: "Create Channel"}
	what, private, note := "Channel", "Private Channel", "Only selected members and roles will be able to view this channel."
	var parts []ggui.Widget
	if category {
		d.title, what = "Create Category", "Category"
		private = "Private Category"
		note = "By making a category private, only select members and roles will be able to view this category. Linked channels in this category will automatically match to this setting."
	} else {
		if at := m.session.ChannelName(n.parent); n.parent.Valid() && at != "" {
			d.under = widget.Text("in " + at).Size(16).LineHeight(1.25).Color(subtleColor).NoWrap().Ellipsis()
		}
		rows := []ggui.Widget{}
		for _, o := range kindOffers {
			if !o.community || m.guildNow(n.guild).Community {
				rows = append(rows, kindRow(n.kind, o))
			}
		}
		parts = append(parts, widget.Column(
			fieldLabel("Channel Type"),
			widget.Padding(widget.Column(rows...).Gap(16).Stretch(), 8, 0, 4, 0),
		).Gap(8).Stretch())
	}
	failed, busy := ggui.State(""), ggui.State(false)
	input := widget.TextInput(n.name).Name(what + " Name").Style(ggui.TextStyle{Size: 16}).Filter(func(s string) string {
		kind := backend.KindCategory
		ggui.RunAction(func(u ggui.UI) { kind = u.Peek(n.kind) })
		return channelName(kind, s)
	})
	pick := pickerButton(m, glyph("emoji", 18).Color(subtleColor), "Add Emoji", nil, tabEmoji, picks{emoji: func(u ggui.UI, e backend.Emoji) {
		if !e.ID.Valid() {
			u.Set(n.name, cutTo(u.Peek(n.name)+e.Name, 100))
		}
	}})
	pick.Trigger().Variant(bareLook).Size(tool24)
	line := []ggui.Widget{widget.EmptyBox().Width(12), widget.Expanded(widget.AutoFocus(hinted(hintColor, input))), widget.Padding(pick, 0, 15, 0, 4)}
	input.Placeholder("New Category")
	if !category {
		input.Placeholder("new-channel")
		line = append([]ggui.Widget{widget.EmptyBox().Width(12), ggui.View(n.kind, func(k backend.ChannelKind) ggui.Widget { return inked(k, 16, subtleColor) })}, line...)
		line[2] = widget.EmptyBox().Width(11)
	}
	parts = append(parts,
		widget.Column(fieldLabel(what+" Name"), litField(40, widget.Row(line...).Align(widget.AlignCenter))).Gap(8).Stretch(),
		widget.Row(
			widget.Expanded(widget.Column(
				widget.Row(glyph("lock", 16).Color(strongColor), fieldLabel(private)).Gap(4).Align(widget.AlignCenter),
				widget.Text(note).Size(14).LineHeight(18.0/14).Color(subtleColor),
			).Gap(4).Stretch()),
			toggle(private, n.private, nil),
		).Gap(24).Align(widget.AlignStart),
		said(failed),
	)
	d.body = widget.Column(parts...).Gap(20).Stretch()
	// For one that not all may see it is asked next who does.
	step := ggui.View(n.private, func(private bool) ggui.Widget {
		if private {
			return widget.Text("Next").NoWrap()
		}
		return widget.Text("Create " + what).NoWrap()
	})
	d.buttons = []*ui.ButtonWidget{
		ui.Button("Cancel", func(ggui.UI) { shown.Dismiss() }).Secondary(),
		ui.ButtonWith(step, func(u ggui.UI) {
			if u.Peek(n.private) {
				shown.Dismiss()
				m.port.Post(func(u ggui.UI) { m.askWhoSees(u, n) })
				return
			}
			m.makeChannel(u, n, busy, failed, func() { shown.Dismiss() })
		}).Name("Go on to create it").BindDisabled(ggui.Derived(func(r ggui.Read) bool {
			return r.Get(busy) || strings.Trim(r.Get(n.name), "- ") == ""
		})),
	}
	shown = d.show(u)
}

// said is what went wrong, once something did.
func said(failed ggui.Source[string]) ggui.Widget {
	return ggui.View(failed, func(text string) ggui.Widget {
		if text == "" {
			return ggui.Empty()
		}
		return widget.Text(text).Size(14).Color(theme.Destructive)
	})
}

// radioDot is the mark of a choice of which one is made.
func radioDot(on bool) ggui.Widget {
	if on {
		return widget.Box(widget.Center(widget.EmptyBox().Size(8, 8).Radius(4).Fill(color.White))).Size(20, 20).Radius(10).Fill(blurple)
	}
	return widget.Box(widget.EmptyBox()).Size(20, 20).Radius(10).Fill(inputFill).Border(1, theme.MutedFg)
}

// kindRow is a kind of channel to choose.
func kindRow(chosen *ggui.StateValue[backend.ChannelKind], o kindOffer) ggui.Widget {
	dot := ggui.View(ggui.Equal(chosen, o.kind), radioDot)
	return ui.ButtonWith(widget.Row(
		dot,
		widget.Expanded(widget.Column(
			widget.Row(inked(o.kind, 20, strongColor), widget.Text(o.label).Size(16).LineHeight(1.25).Weight(ggui.WeightRegular).Color(theme.Fg).NoWrap()).Gap(4).Align(widget.AlignCenter),
			widget.Text(o.note).Size(14).LineHeight(18.0/14).Weight(ggui.WeightRegular).Color(subtleColor),
		).Gap(4).Stretch()),
	).Gap(12).Align(widget.AlignStart), ggui.SetTo(chosen, o.kind)).Variant(bareLook).Pad(0).Name(o.label).BindSelected(ggui.Equal(chosen, o.kind))
}

// askWhoSees asks which roles see a channel that is not for all.
func (m *Model) askWhoSees(u ggui.UI, n newChannel) {
	if m.session == nil {
		return
	}
	var shown ggui.OverlayHandle
	failed, busy, query := ggui.State(""), ggui.State(false), ggui.State("")
	roles := m.session.Roles(n.guild)
	kind := u.Peek(n.kind)
	mark := inked(kind, 18, subtleColor)
	if kind == backend.KindCategory {
		mark = glyph("lock", 18).Color(subtleColor)
	}
	rows := ggui.View(query, func(q string) ggui.Widget {
		out := []ggui.Widget{widget.Box(widget.Align(widget.Text("Roles").Size(14).LineHeight(18.0/14).Weight(ggui.WeightSemibold)).At(0, 0)).Height(24)}
		for _, r := range roles {
			if strings.Contains(strings.ToLower(r.Name), strings.ToLower(strings.TrimSpace(q))) {
				out = append(out, pickRow(n.roles, r.ID, r.Name, widget.Row(roleMark(r), widget.Expanded(roleName(r))).Gap(10).Align(widget.AlignCenter)))
			}
		}
		if len(roles) == 0 {
			out = append(out, widget.Padding(widget.Text("You haven't created any roles yet").Size(14).Weight(ggui.WeightMedium).Color(theme.MutedFg), 8, 14))
		}
		return widget.Column(out...).Stretch()
	})
	done := ggui.Map(n.roles, func(ids []backend.ID) string {
		switch {
		case len(ids) == 0:
			return "Skip"
		case kind == backend.KindCategory:
			return "Create Category"
		}
		return "Create Channel"
	})
	shown = modal{
		title: "Add members or roles",
		under: widget.Row(mark, widget.Flexible(widget.Text(strings.TrimSpace(u.Peek(n.name))).Size(16).LineHeight(1.25).Color(subtleColor).NoWrap().Ellipsis())).Gap(4).Align(widget.AlignCenter),
		body: widget.Column(
			litField(36, widget.Padding(widget.Align(widget.AutoFocus(hinted(hintColor, widget.TextInput(query).Name("Search roles").
				Placeholder("e.g. Moderators").Style(ggui.TextStyle{Size: 16})))).At(0, .5), 0, 10)),
			widget.Box(widget.Scroll(widget.Padding(rows, 0, 10, 0, 0))).Height(300),
			said(failed),
		).Gap(12).Stretch(),
		line: true,
		buttons: []*ui.ButtonWidget{
			ui.Button("Back", func(ggui.UI) {
				shown.Dismiss()
				m.port.Post(func(u ggui.UI) { m.nameChannel(u, n) })
			}).Secondary(),
			ui.ButtonWith(ggui.View(done, func(s string) ggui.Widget { return widget.Text(s).NoWrap() }), func(u ggui.UI) {
				m.makeChannel(u, n, busy, failed, func() { shown.Dismiss() })
			}).Name("Create it").BindDisabled(busy),
		},
	}.show(u)
}

// pickRow is a role or a member to pick, by name and with what shows it.
func pickRow(picked *ggui.StateValue[[]backend.ID], id backend.ID, name string, face ggui.Widget) ggui.Widget {
	on := ggui.Map(picked, func(ids []backend.ID) bool { return slices.Contains(ids, id) })
	box := ggui.View(on, func(on bool) ggui.Widget {
		if on {
			return widget.Box(widget.Center(lucide.Check.Icon().Size(14).Color(color.White))).Size(18, 18).Radius(6).Fill(blurple)
		}
		return widget.EmptyBox().Size(18, 18).Radius(6).Fill(inputFill).Border(1, theme.MutedFg)
	})
	return ui.ButtonWith(widget.Box(widget.Row(box, widget.Expanded(face)).Gap(10).Align(widget.AlignCenter)).Height(24), func(u ggui.UI) {
		ids := slices.Clone(u.Peek(picked))
		if i := slices.Index(ids, id); i >= 0 {
			ids = slices.Delete(ids, i, i+1)
		} else {
			ids = append(ids, id)
		}
		u.Set(picked, ids)
	}).Ghost().Start().Pad(8, 14).Radius(4).Name(name).BindSelected(on)
}

// makeChannel makes the channel and shows it, if it is one to be shown.
func (m *Model) makeChannel(u ggui.UI, n newChannel, busy *ggui.StateValue[bool], failed *ggui.StateValue[string], done func()) {
	edit := backend.ChannelEdit{
		Name: strings.TrimSpace(u.Peek(n.name)), Kind: u.Peek(n.kind), Parent: n.parent, Private: u.Peek(n.private),
	}
	if edit.Private {
		edit.For = u.Peek(n.roles)
	}
	m.sendChannel(u, n.guild, busy, failed, done, func(ctx context.Context, s backend.Session) (backend.ID, error) {
		return s.CreateChannel(ctx, n.guild, edit)
	}, edit.Kind)
}

// sendChannel makes a channel and shows it once it is there.
func (m *Model) sendChannel(u ggui.UI, guild backend.ID, busy *ggui.StateValue[bool], failed *ggui.StateValue[string], done func(),
	send func(context.Context, backend.Session) (backend.ID, error), kind backend.ChannelKind) {
	u.Set(busy, true)
	u.Set(failed, "")
	var made backend.ID
	m.attempt(func(ctx context.Context, s backend.Session) (err error) {
		made, err = send(ctx, s)
		return err
	}, func(u ggui.UI, err error) {
		u.Set(busy, false)
		if err != nil {
			u.Set(failed, sentence(err))
			return
		}
		done()
		if u.Peek(m.Guild) != guild || m.session == nil {
			return
		}
		u.Set(m.Channels, m.session.Channels(guild))
		// A category has nothing to show, and to show one to talk in is
		// not to join it.
		if kind != backend.KindCategory {
			m.SelectChannel(u, made)
		}
	})
}

// copyChannelDialog makes a channel with the settings of another.
func (m *Model) copyChannelDialog(u ggui.UI, c backend.Channel) {
	if m.session == nil {
		return
	}
	var shown ggui.OverlayHandle
	name, failed, busy := ggui.State(""), ggui.State(""), ggui.State(false)
	d := modal{title: "Duplicate Channel"}
	if at := m.session.ChannelName(c.ParentID); c.ParentID.Valid() && at != "" {
		d.under = widget.Text("in " + at).Size(16).LineHeight(1.25).Color(subtleColor).NoWrap().Ellipsis()
	}
	small := func(text string) widget.TextSpan { return widget.Span(text).Color(subtleColor) }
	d.body = widget.Column(
		widget.Column(
			fieldLabel("Channel Name"),
			litField(40, widget.Row(
				widget.EmptyBox().Width(12), markOf(c, 16, subtleColor), widget.EmptyBox().Width(11),
				widget.Expanded(widget.AutoFocus(hinted(hintColor, widget.TextInput(name).Name("Channel Name").Placeholder(c.Name).Style(ggui.TextStyle{Size: 16}).
					Filter(func(s string) string { return channelName(c.Kind, s) })))),
				widget.EmptyBox().Width(12),
			).Align(widget.AlignCenter)),
		).Gap(8).Stretch(),
		widget.RichText(small("A new channel will be created with the same permissions, user limit and bitrate as "),
			small("#"+c.Name).Weight(ggui.WeightSemibold), small(".")).Size(12).LineHeight(16.0/12),
		said(failed),
	).Gap(4).Stretch()
	d.buttons = []*ui.ButtonWidget{
		ui.Button("Cancel", func(ggui.UI) { shown.Dismiss() }).Secondary(),
		ui.Button("Create Channel", func(u ggui.UI) {
			now := m.session.ChannelSettings(c.ID)
			rules := m.session.Overwrites(c.ID)
			now.Name, now.Kind = strings.TrimSpace(u.Peek(name)), c.Kind
			m.sendChannel(u, c.GuildID, busy, failed, func() { shown.Dismiss() }, func(ctx context.Context, s backend.Session) (backend.ID, error) {
				id, err := s.CreateChannel(ctx, c.GuildID, now)
				if err != nil {
					return 0, err
				}
				for _, o := range rules {
					if o.Allow == 0 && o.Deny == 0 {
						continue
					}
					if err := s.SetOverwrite(ctx, id, o); err != nil {
						return id, err
					}
				}
				return id, nil
			}, c.Kind)
		}).BindDisabled(ggui.Derived(func(r ggui.Read) bool { return r.Get(busy) || strings.Trim(r.Get(name), "- ") == "" })),
	}
	shown = d.show(u)
}

// confirmDeleteChannel deletes a channel or a category once that is
// confirmed. after, if set, runs once it is gone.
func (m *Model) confirmDeleteChannel(u ggui.UI, c backend.Channel, after ggui.Action) {
	what, name := "Channel", "#"+c.Name
	if c.Kind == backend.KindCategory {
		what, name = "Category", c.Name
	}
	if c.Kind == backend.KindThread {
		what, name = "Thread", c.Name
	}
	if c.Kind.Speaks() {
		name = c.Name
	}
	var shown ggui.OverlayHandle
	shown = modal{
		title: "Delete " + what, width: 400, sure: true,
		under: widget.RichText(
			widget.Span("Are you sure you want to delete "), widget.Span(name).Weight(ggui.WeightSemibold), widget.Span("? This cannot be undone."),
		).Size(16).LineHeight(1.25).Color(subtleColor),
		buttons: []*ui.ButtonWidget{
			ui.Button("Cancel", func(ggui.UI) { shown.Dismiss() }).Secondary(),
			ui.Button("Delete "+what, func(ggui.UI) {
				shown.Dismiss()
				m.do("It was not deleted", func(ctx context.Context, s backend.Session) error { return s.DeleteChannel(ctx, c.ID) }, after)
			}).Destructive().Name("Delete it"),
		},
	}.show(u)
}

// ownerEntries are what the menu of a channel offers those who may change
// it, but for what edits it.
func (m *Model) ownerEntries(c backend.Channel, voice bool) []ui.MenuEntry {
	kind, label := backend.KindText, "Create Text Channel"
	if c.Kind.Speaks() {
		kind, label = backend.KindVoice, "Create Voice Channel"
	}
	out := []ui.MenuEntry{
		m.posted("Duplicate Channel", func(u ggui.UI) { m.copyChannelDialog(u, c) }),
		m.posted(label, func(u ggui.UI) { m.newChannelOf(u, c.GuildID, c.ParentID, kind) }),
	}
	if voice && kind != backend.KindVoice {
		out = append(out, m.posted("Create Voice Channel", func(u ggui.UI) { m.newChannelOf(u, c.GuildID, c.ParentID, backend.KindVoice) }))
	}
	return append(out, m.posted("Delete Channel", func(u ggui.UI) { m.confirmDeleteChannel(u, c, nil) }).Destructive())
}

// moveEntries is the entry that moves a channel into another category, or a
// channel or category first or last among its like, where the order can be
// changed at all.
func (m *Model) moveEntries(c backend.Channel) []ui.MenuEntry {
	if m.session == nil || m.fixedOrder(c) != nil {
		return nil
	}
	channels := m.session.Channels(c.GuildID)
	to := func(parent backend.ID, last bool) ggui.Action {
		return func(u ggui.UI) { m.reorder(u, c.ID, parent, sentTo(channels, c.ID, parent, last)) }
	}
	places, others := []ui.MenuEntry{ui.MenuItem("Uncategorized", to(0, true)).Disabled(!c.ParentID.Valid()), ui.MenuSeparator()}, false
	var like []backend.ID // those it is in order with
	for _, o := range channels {
		if o.Kind == backend.KindCategory {
			places = append(places, ui.MenuItem(o.Name, to(o.ID, true)).Disabled(c.ParentID == o.ID || !o.CanManage))
			others = true
		}
		if o.Kind != backend.KindThread && o.ParentID == c.ParentID && alike(o.Kind, c.Kind) {
			like = append(like, o.ID)
		}
	}
	var out []ui.MenuEntry
	if others && c.Kind != backend.KindCategory {
		out = append(out, ui.Submenu("Category", places...))
	}
	if len(like) > 1 {
		if len(out) > 0 {
			out = append(out, ui.MenuSeparator())
		}
		where := "Category"
		if !c.ParentID.Valid() {
			where = "List"
		}
		out = append(out,
			ui.MenuItem("First in "+where, to(c.ParentID, false)).Disabled(like[0] == c.ID),
			ui.MenuItem("Last in "+where, to(c.ParentID, true)).Disabled(like[len(like)-1] == c.ID))
	}
	if len(out) == 0 {
		return nil
	}
	return []ui.MenuEntry{ui.MenuSeparator(), ui.Submenu("Move to...", out...)}
}
