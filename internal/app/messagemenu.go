package app

import (
	"context"
	"image/color"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/emoji"
)

const (
	// barIcon is the size of a mark on the bar of what can be done with a
	// message, and menuIcon that of one in its menu.
	barIcon  = 20
	menuIcon = 20
	// quickTile is a side of one of the emoji at the head of a message's
	// menu, and quickGap the room between two.
	quickTile = 44
	quickGap  = 4
	// menuEmoji is how many emoji the menu offers under "Add Reaction".
	menuEmoji = 12
)

// barButton and barButtonSize are how a button on that bar looks.
var (
	barButton = buttonLook("bar", func(*theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Hover: rowHover, Label: subtleColor, HoverLabel: strongColor}
	})
	barDanger = buttonLook("bar-danger", func(t *theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Hover: rowHover, Label: t.Destructive, HoverLabel: t.Destructive}
	})
	barButtonSize = ui.NewVariant("bar", func(*theme.Theme) ui.ButtonSize {
		return ui.ButtonSize{Height: 28, Square: true, Radius: 6, IconSize: barIcon}
	})
)

// messageRights is what the account may do with a message where it is.
type messageRights struct {
	own                                bool
	edit, reply, react, thread, remove bool
	pin, clear                         bool
}

// rightsTo is what the account may do with msg.
func (m *Model) rightsTo(msg backend.Message) messageRights {
	r := messageRights{own: msg.Author.ID == m.self && msg.System == "", pin: m.mayPin(msg.ChannelID) && msg.System == "", react: true, reply: msg.System == ""}
	ggui.RunAction(func(u ggui.UI) {
		c := u.Peek(m.Current)
		if c.ID != msg.ChannelID {
			return
		}
		r.clear = c.CanClear
		r.react = !c.NoReactions
		r.reply = r.reply && !c.ReadOnly
		r.thread = msg.System == "" && !msg.Thread.ID.Valid() && !c.ReadOnly && (c.Kind == backend.KindText || c.Kind == backend.KindAnnouncement)
	})
	r.edit = r.own
	r.remove = r.own || r.clear
	return r
}

// quickEmoji are the n emoji the account used most.
func (m *Model) quickEmoji(n int) []backend.Emoji {
	var out []backend.Emoji
	ggui.RunAction(func(u ggui.UI) {
		tone := u.Peek(m.SkinTone)
		for _, e := range frequentEmoji(u.Peek(m.EmojiUses), m.emojiGroups(u.Peek(m.Guild))) {
			if len(out) < n {
				out = append(out, e.toned(tone))
			}
		}
	})
	return out
}

// emojiCode is an emoji as it is written, between colons.
func emojiCode(e backend.Emoji) string {
	if e.ID.Valid() {
		return ":" + e.Name + ":"
	}
	if plain, ok := emoji.Untoned(e.Name); ok {
		return ":" + plain.Codes[0] + ":"
	}
	if r := []rune(e.Name); len(r) == 1 && r[0] >= 0x1f1e6 && r[0] <= 0x1f1ff {
		return ":regional_indicator_" + string('a'+r[0]-0x1f1e6) + ":"
	}
	return ":" + strings.ReplaceAll(emoji.Name(e.Name), " ", "_") + ":"
}

// quickReact reacts to a message with an emoji that was offered, and
// counts it as used.
func (m *Model) quickReact(u ggui.UI, msg backend.Message, e backend.Emoji) {
	m.useEmoji(u, e)
	m.ToggleReaction(u, msg, e)
}

// withActions gives a message's row what can be done with it: a bar of
// buttons while the pointer is over it, and the same in a context menu.
// With Shift held the bar has more of the menu's.
func withActions(m *Model, msg backend.Message, row ggui.Widget) ggui.Widget {
	hover, shifted := ggui.State(false), ggui.State(false)
	// The bar stays while its picker is open, wherever the pointer goes.
	picking, listing := ggui.State(false), ggui.State(false)
	m.pickers[msg.ID] = picking
	type barState struct{ shown, more bool }
	bar := ggui.View(ggui.Derived(func(r ggui.Read) barState {
		held := r.Get(picking) || r.Get(listing)
		shown := r.Get(hover) || held || r.Get(m.OnMessage) == msg.ID
		return barState{shown, shown && !held && r.Get(shifted)}
	}), func(s barState) ggui.Widget {
		if !s.shown {
			return ggui.Empty()
		}
		m.port.Post(m.loadCommands) // for the menu
		var buttons []ggui.Widget
		if s.more {
			buttons = shiftedButtons(m, msg, picking, listing)
		} else {
			buttons = barButtons(m, msg, picking, listing)
		}
		return widget.Box(widget.Row(buttons...)).Pad(2).Radius(8).Fill(theme.Card).Border(1, barLine).
			Shadow(ggui.ShadowStyle{Offset: ggui.Pt(0, 1), Blur: 4, Color: color.NRGBA{A: 0x24}})
	})
	hovered := widget.Within(
		widget.Pointer(widget.Stack(keyRing(m, msg, row)).Over(nudged(widget.Align(&overhang{BoxWidget: widget.Box(bar)}).Right().Top(), 0, -25), ggui.EdgeInsets{Right: 14})).
			OnMove(func(ev ggui.PointerEvent) { ggui.RunAction(ggui.SetTo(shifted, ev.Mods.Shift)) }),
	).OnHover(func(over bool) { ggui.RunAction(ggui.SetTo(hover, over)) })

	return ui.ContextMenuFunc(hovered, func() []ui.MenuEntry { return messageEntries(m, msg) })
}

// overhang is something that is as tall as it likes to be where there is
// less room, as the bar is over a message of one line.
type overhang struct {
	*widget.BoxWidget
	tall float64
}

func (o *overhang) Layout(c ggui.Constraints, env ggui.Env) ggui.Size {
	size := o.BoxWidget.Layout(ggui.Loose(ggui.Size{W: c.MaxW, H: max(c.MaxH, 200)}), env)
	o.tall = size.H
	return ggui.Size{W: size.W, H: min(size.H, c.MaxH)}
}

func (o *overhang) Paint(dst *ggui.Canvas, r ggui.Rect) {
	r.Size.H = o.tall
	dst.Paint(o.BoxWidget, r)
}

// barTool is a button on a message's bar.
func barTool(name string, icon ggui.Widget, act ggui.Action) ggui.Widget {
	return ui.Tooltip(ui.ButtonWith(icon, act).Variant(barButton).Size(barButtonSize).Name(name), name)
}

// reactTool is the button on a message's bar that opens the picker, which
// stands beside the bar.
func reactTool(m *Model, msg backend.Message, picking *ggui.StateValue[bool]) ggui.Widget {
	picker := pickerButton(m, glyph("emoji", barIcon), "Add Reaction", picking, tabEmoji, picks{reaction: true, emoji: func(u ggui.UI, e backend.Emoji) {
		m.ToggleReaction(u, msg, e)
	}}).Side(widget.PopupLeft).Align(widget.PopupStart).Gap(7)
	picker.Trigger().Variant(barButton).Size(barButtonSize)
	return ui.Tooltip(picker, "Add Reaction")
}

// moreTool is the button on a message's bar that has the message's menu.
func moreTool(m *Model, msg backend.Message, listing *ggui.StateValue[bool]) ggui.Widget {
	more := ui.MenuWith(lucide.Ellipsis.Icon().Size(barIcon), messageEntries(m, msg)...).Name("More")
	more.Trigger().Variant(barButton).Size(barButtonSize)
	more.Popup().Side(widget.PopupLeft).Align(widget.PopupStart).Gap(8)
	more.Popup().OnClose(func() { ggui.RunAction(ggui.SetTo(listing, false)) })
	return ui.Tooltip(widget.Within(more).OnDown(func(ggui.PointerEvent) {
		ggui.RunAction(ggui.SetTo(listing, true))
	}), "More")
}

// barButtons are what a message's bar has: the emoji used most, and what
// is done most.
func barButtons(m *Model, msg backend.Message, picking, listing *ggui.StateValue[bool]) []ggui.Widget {
	may := m.rightsTo(msg)
	var out []ggui.Widget
	if may.react {
		for _, e := range m.quickEmoji(3) {
			out = append(out, ui.Tooltip(ui.ButtonWith(pictureOf(e, barIcon), func(u ggui.UI) { m.quickReact(u, msg, e) }).
				Variant(barButton).Size(barButtonSize).Name("React "+emojiCode(e)), emojiCode(e)+"\nClick to react"))
		}
		out = append(out, widget.Padding(widget.EmptyBox().Size(1, 24).Fill(cardLine), 0, 4), reactTool(m, msg, picking))
	}
	// One's own is edited, anyone else's answered: the rest is in the
	// menu, as under the other button.
	switch {
	case may.edit:
		out = append(out, barTool("Edit", glyph("pencil", barIcon), func(u ggui.UI) { m.StartEdit(u, msg) }))
	case may.reply:
		out = append(out, barTool("Reply", glyph("reply", barIcon), func(u ggui.UI) { m.StartReply(u, msg) }))
	}
	if msg.System == "" {
		out = append(out, barTool("Forward", glyph("forward", barIcon), func(ggui.UI) {
			m.port.Post(func(u ggui.UI) { m.forwardDialog(u, msg) })
		}))
	} else if msg.Thread.ID.Valid() {
		out = append(out, barTool("View Thread", glyph("thread", barIcon), func(u ggui.UI) { m.OpenThread(u, msg.Thread.ID) }))
	}
	return append(out, moreTool(m, msg, listing))
}

// shiftedButtons are what the bar has while Shift is held: more of the
// menu, and what is asked about otherwise is done at once.
func shiftedButtons(m *Model, msg backend.Message, picking, listing *ggui.StateValue[bool]) []ggui.Widget {
	may := m.rightsTo(msg)
	out := []ggui.Widget{
		barTool("Copy Link", lucide.Link.Icon().Size(barIcon), func(u ggui.UI) {
			ggui.CurrentClipboard().Write(messageLink(u.Peek(m.Guild), msg.ChannelID, msg.ID))
		}),
		barTool("Mark Unread", glyph("unread", barIcon), func(u ggui.UI) { m.MarkUnread(u, msg) }),
	}
	if kept := m.keptOf(msg.ID); kept.Message.ID.Valid() && kept.Due.IsZero() {
		out = append(out, barTool("Remove Bookmark", lucide.BookmarkMinus.Icon().Size(barIcon), func(u ggui.UI) { m.UnsaveMessage(u, msg.ChannelID, msg.ID) }))
	} else {
		out = append(out, barTool("Bookmark Message", lucide.Bookmark.Icon().Size(barIcon), func(u ggui.UI) { m.SaveMessage(u, msg, time.Time{}) }))
	}
	if may.pin {
		name, pin := "Pin Message", true
		if msg.Pinned {
			name, pin = "Unpin Message", false
		}
		out = append(out, barTool(name, glyph("pin", barIcon), func(u ggui.UI) { m.PinMessage(u, msg, pin) }))
	}
	if may.thread {
		out = append(out, barTool("Create Thread", glyph("thread", barIcon), func(ggui.UI) {
			m.port.Post(func(u ggui.UI) { m.newThreadDialog(u, msg) })
		}))
	}
	reply := barTool("Reply", glyph("reply", barIcon), func(u ggui.UI) { m.StartReply(u, msg) })
	if may.reply && may.edit {
		out = append(out, reply)
	}
	if may.react {
		out = append(out, reactTool(m, msg, picking))
	}
	if may.edit {
		out = append(out, barTool("Edit", glyph("pencil", barIcon), func(u ggui.UI) { m.StartEdit(u, msg) }))
	} else if may.reply {
		out = append(out, reply)
	}
	if msg.System == "" {
		out = append(out, barTool("Forward", glyph("forward", barIcon), func(ggui.UI) {
			m.port.Post(func(u ggui.UI) { m.forwardDialog(u, msg) })
		}))
	} else if msg.Thread.ID.Valid() {
		out = append(out, barTool("View Thread", glyph("thread", barIcon), func(u ggui.UI) { m.OpenThread(u, msg.Thread.ID) }))
	}
	if may.remove {
		return append(out, ui.Tooltip(ui.ButtonWith(glyph("trash", barIcon), func(u ggui.UI) { m.DeleteMessage(u, msg) }).
			Variant(barDanger).Size(barButtonSize).Name("Delete"), "Delete"))
	}
	return append(out, moreTool(m, msg, listing))
}

// confirmDelete asks before a message is taken away, and shows it again. tip
// adds how not to be asked.
func (m *Model) confirmDelete(u ggui.UI, msg backend.Message, tip bool) {
	var shown ggui.OverlayHandle
	parts := []ggui.Widget{quotedMessage(m, msg)}
	if tip {
		parts = append(parts,
			widget.Padding(widget.Text("Protip:").Size(14).LineHeight(18.0/14).Weight(ggui.WeightSemibold).Color(goodColor), 20, 0, 0, 0),
			widget.RichText(
				widget.Span("You can hold down shift when clicking "), widget.Span("delete message").Weight(ggui.WeightSemibold),
				widget.Span(" to bypass this confirmation entirely."),
			).Size(14).LineHeight(16.0/14).Color(subtleColor))
	}
	shown = modal{
		title: "Delete Message", sure: true,
		under: widget.Text("Are you sure you want to delete this message?").Size(16).LineHeight(1.25).Color(subtleColor),
		body:  widget.Column(parts...).Stretch(),
		buttons: []*ui.ButtonWidget{
			ui.Button("Cancel", func(ggui.UI) { shown.Dismiss() }).Secondary(),
			ui.Button("Delete", func(ggui.UI) {
				shown.Dismiss()
				// What a button in the dialog waits for ends with it.
				m.port.Post(func(u ggui.UI) { m.DeleteMessage(u, msg) })
			}).Destructive(),
		},
	}.show(u)
}

// quotedMessage is a message in a dialog about it: it is there to be read,
// not used.
func quotedMessage(m *Model, msg backend.Message) ggui.Widget {
	return widget.Box(widget.Scroll(widget.Padding(quietMessage(m, msg), 12, 16))).MaxHeight(300).Radius(3).Fill(panelFill).
		Shadow(ggui.ShadowStyle{Offset: ggui.Pt(0, 2), Blur: 10, Color: color.NRGBA{A: 0x33}})
}

// quickRow is the first entry of a message's menu: the emoji used most, in
// tiles side by side. ggui's menus have rows only, so that it is the icon
// of one, larger than icons are, over that row's highlight; which of the
// tiles is under the pointer says what a tap on the row does.
func quickRow(m *Model, msg backend.Message) ui.MenuEntry {
	list := m.quickEmoji(4)
	at := ggui.State(-1)
	tiles := make([]ggui.Widget, len(list))
	for i, e := range list {
		fill := ggui.Map(at, func(now int) color.Color {
			if now == i {
				return veil(0.16)
			}
			return veil(0.12)
		})
		tile := widget.Box(widget.Center(pictureOf(e, 20))).Size(quickTile, quickTile).Radius(8).BindFill(fill)
		tiles[i] = widget.Semantics(widget.Within(tile).OnHover(func(over bool) {
			ggui.RunAction(func(u ggui.UI) {
				if over {
					u.Set(at, i)
				} else if u.Peek(at) == i {
					u.Set(at, -1)
				}
			})
		}), ggui.RoleButton, "React "+emojiCode(e))
	}
	const reach = 8 // of the highlight past what the row holds
	row := widget.Box(widget.Padding(widget.Row(tiles...).Gap(quickGap), reach)).Fill(theme.Popover)
	const width = 4*quickTile + 3*quickGap
	return ui.MenuItem("", func(u ggui.UI) {
		m.quickReact(u, msg, list[max(u.Peek(at), 0)])
	}).Leading(oversized(row, ggui.Sz(width, quickTile), reach, menuIconGap)).Name("Quick reactions")
}

// menuIconGap is the room between the icon and the name of an entry.
const menuIconGap = 8

// messageEntries are what a message's menu offers, in the order of
// Discord's.
func messageEntries(m *Model, msg backend.Message) []ui.MenuEntry {
	may := m.rightsTo(msg)
	icon := func(name string) ggui.Widget { return glyph(name, menuIcon) }
	later := func(do func(ggui.UI)) ggui.Action { return func(ggui.UI) { m.port.Post(do) } }
	var out []ui.MenuEntry
	if may.react {
		out = append(out, quickRow(m, msg))
		var reactions []ui.MenuEntry
		for _, e := range m.quickEmoji(menuEmoji) {
			reactions = append(reactions, ui.MenuItem(emojiCode(e), func(u ggui.UI) { m.quickReact(u, msg, e) }).Leading(pictureOf(e, menuIcon)))
		}
		if open := m.pickers[msg.ID]; open != nil {
			reactions = append(reactions, ui.MenuSeparator(), ui.MenuItem("View More", later(ggui.SetTo(open, true))).Leading(icon("emoji")))
		}
		out = append(out, ui.Submenu("Add Reaction", reactions...).Leading(icon("emoji")))
	}
	if len(msg.Reactions) > 0 {
		out = append(out, ui.MenuItem("View Reactions", later(func(u ggui.UI) { m.reactionsDialog(u, msg, backend.Emoji{}, false) })).Leading(icon("reactions-view")))
	}
	out = append(out, ui.MenuSeparator())
	if may.edit {
		out = append(out, ui.MenuItem("Edit Message", func(u ggui.UI) { m.StartEdit(u, msg) }).Leading(icon("pencil")))
	}
	if may.reply {
		out = append(out, ui.MenuItem("Reply", func(u ggui.UI) { m.StartReply(u, msg) }).Leading(icon("reply")))
	}
	if msg.System == "" {
		out = append(out, ui.MenuItem("Forward", later(func(u ggui.UI) { m.forwardDialog(u, msg) })).Leading(icon("forward")))
	}
	if may.thread {
		out = append(out, ui.MenuItem("Create Thread", later(func(u ggui.UI) { m.newThreadDialog(u, msg) })).Leading(icon("thread")))
	}
	out = append(out, ui.MenuSeparator())
	said := msg.Content
	if msg.System != "" {
		said = msg.System
	}
	if said != "" {
		out = append(out, ui.MenuItem("Copy Text", func(ggui.UI) { ggui.CurrentClipboard().Write(said) }).Leading(icon("copy")))
	}
	if may.pin {
		label, pin := "Pin Message", true
		if msg.Pinned {
			label, pin = "Unpin Message", false
		}
		out = append(out, ui.MenuItem(label, func(u ggui.UI) {
			if ggui.CurrentMods().Shift {
				m.PinMessage(u, msg, pin)
				return
			}
			m.port.Post(func(u ggui.UI) { m.askPin(u, msg, pin) })
		}).Leading(icon("pin")))
	}
	out = append(out, m.savedEntries(msg)...)
	out = append(out, m.appsEntry(msg),
		ui.MenuItem("Mark Unread", func(u ggui.UI) { m.MarkUnread(u, msg) }).Leading(icon("unread")),
		ui.MenuItem("Copy Message Link", func(u ggui.UI) {
			ggui.CurrentClipboard().Write(messageLink(u.Peek(m.Guild), msg.ChannelID, msg.ID))
		}).Leading(lucide.Link.Icon().Size(menuIcon)),
	)
	if said != "" && canSpeak() {
		out = append(out, ui.MenuItem("Speak Message", func(ggui.UI) {
			speak(msg.Author.Name + " said " + plainText(m, msg, said))
		}).Leading(icon("speak")))
	}
	out = append(out, ui.MenuSeparator())
	if may.clear && len(msg.Reactions) > 0 {
		clear := func(e backend.Emoji) ggui.Action {
			return func(ggui.UI) {
				m.do("The reactions were not removed", func(ctx context.Context, s backend.Session) error {
					return s.ClearReactions(ctx, msg.ChannelID, msg.ID, e)
				}, nil)
			}
		}
		var each []ui.MenuEntry
		for _, r := range msg.Reactions {
			each = append(each, ui.MenuItem(emojiCode(r.Emoji), clear(r.Emoji)).Leading(pictureOf(r.Emoji, menuIcon)))
		}
		out = append(out, ui.Submenu("Remove Reactions", each...).Leading(icon("reactions-less")),
			ui.MenuItem("Remove All Reactions", clear(backend.Emoji{})).Leading(icon("reactions-none")).Destructive())
	}
	if may.remove {
		out = append(out, ui.MenuItem("Delete Message", func(u ggui.UI) {
			if ggui.CurrentMods().Shift {
				m.DeleteMessage(u, msg)
				return
			}
			m.port.Post(func(u ggui.UI) { m.confirmDelete(u, msg, true) })
		}).Leading(icon("trash")).Destructive())
	}
	out = append(append(out, ui.MenuSeparator()), m.keepEntry(m.pointed)...)
	return m.withID(tidyEntries(out), "Copy Message ID", msg.ID)
}

// tidyEntries leaves out the lines of a menu that part nothing.
func tidyEntries(entries []ui.MenuEntry) []ui.MenuEntry {
	line := ui.MenuSeparator()
	out := entries[:0]
	for _, e := range entries {
		if e == line && (len(out) == 0 || out[len(out)-1] == line) {
			continue
		}
		out = append(out, e)
	}
	for len(out) > 0 && out[len(out)-1] == line {
		out = out[:len(out)-1]
	}
	return out
}

// appsEntry has the commands of apps that are run on a message.
func (m *Model) appsEntry(msg backend.Message) ui.MenuEntry {
	var known commandList
	ggui.RunAction(func(u ggui.UI) { known = u.Peek(m.Commands) })
	var entries []ui.MenuEntry
	switch {
	case known.channel != msg.ChannelID || !known.known:
		entries = append(entries, ui.MenuItem("Loading Commands", nil).Disabled(true))
	case len(known.onMessage) == 0:
		entries = append(entries, ui.MenuItem("No Commands Available", nil).Disabled(true))
	}
	if known.channel == msg.ChannelID {
		for _, c := range known.onMessage {
			entries = append(entries, ui.MenuItem(c.Name, func(ggui.UI) {
				m.do("The app did not answer", func(ctx context.Context, s backend.Session) error { return s.RunOnMessage(ctx, msg, c) }, nil)
			}).Leading(picture(c.AppIconURL, c.App, menuIcon, menuIcon/2)))
		}
	}
	return ui.Submenu("Apps", entries...).Leading(glyph("apps", menuIcon))
}

// speakers are the programs that read a text out, by system, each given
// the text as its last argument.
var speakers = map[string][][]string{
	"darwin":  {{"say", "--"}},
	"linux":   {{"spd-say", "--"}, {"espeak-ng", "--"}, {"espeak", "--"}},
	"windows": nil,
}

func speaker() []string {
	for _, c := range speakers[runtime.GOOS] {
		if path, err := exec.LookPath(c[0]); err == nil {
			return append([]string{path}, c[1:]...)
		}
	}
	return nil
}

// canSpeak is whether there is a program to read a message out. It is a
// variable for the tests, as speak is.
var canSpeak = func() bool { return speaker() != nil }

// speak reads a text out.
var speak = func(text string) {
	c := speaker()
	if c == nil {
		return
	}
	cmd := exec.Command(c[0], append(slices.Clone(c[1:]), text)...)
	if cmd.Start() == nil {
		go func() { _ = cmd.Wait() }()
	}
}

// plainText is what a message says without its markup, for one who hears
// it.
func plainText(m *Model, msg backend.Message, said string) string {
	lines := strings.Split(said, "\n")
	for i, line := range lines {
		lines[i] = plainLine(m, line, func(kind backend.MentionKind, id backend.ID) (string, bool) { return msg.MentionName(kind, id) })
	}
	return strings.Join(lines, "\n")
}
