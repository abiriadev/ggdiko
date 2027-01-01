package app

import (
	"bytes"
	"context"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"math/rand/v2"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/platform"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// The most letters a message has, which are more with Nitro, and how few
// are left when their count begins to show.
const (
	messageMost     = 2000
	messageMostPaid = 4000
	lettersLeft     = 200
)

// composeTool is a button of the message field.
var composeTool = buttonLook("compose-tool", func(t *theme.Theme) ui.ButtonStyle {
	return ui.ButtonStyle{Hover: t.SidebarAccent, Label: subtleColor, HoverLabel: strongColor}
})

// halfTall lets what it holds take half of the window's height, where it
// stops growing and scrolls.
type halfTall struct {
	*widget.BoxWidget
	most float64
	// drawn is told when it has been drawn.
	drawn func()
}

func (h *halfTall) Paint(dst *ggui.Canvas, r ggui.Rect) {
	dst.Paint(h.BoxWidget, r)
	h.drawn()
}

// aboveChat is the title bar and the header with its line, which are of
// the window and not of the room a chat has.
const aboveChat = titleHeight + headerHeight + 2

func (h *halfTall) Layout(c ggui.Constraints, env ggui.Env) ggui.Size {
	if most := (c.MaxH + aboveChat) / 2; most != h.most && c.MaxH < ggui.Unbounded {
		h.most = most
		h.MaxHeight(most)
	}
	return h.BoxWidget.Layout(c, env)
}

// readOnlyBar stands where the composer would in a channel the account
// may not write in. Under announcements it is the way to follow them.
func readOnlyBar(m *Model, c backend.Channel) ggui.Widget {
	if c.Kind == backend.KindAnnouncement {
		return widget.Padding(widget.Box(widget.Row(
			widget.Expanded(widget.Text("Follow to get this channel's updates in your own server.").Size(16).LineHeight(1.25).Weight(ggui.WeightSemibold).Color(strongColor).NoWrap().Ellipsis()),
			ui.Button("Follow", func(u ggui.UI) { m.followDialog(u, c) }).Secondary().Name("Follow"),
		).Gap(12).Align(widget.AlignCenter)).Height(58).Pad(0, 12, 0, 16).Radius(8).Fill(panelFill).Border(1, theme.Border), 0, m.shape.room(), m.shape.room(), m.shape.room())
	}
	return widget.Padding(widget.Box(widget.Row(widget.Expanded(
		widget.Text("You do not have permission to send messages in this channel.").Size(16).LineHeight(22.0/16).Color(placeholderColor).NoWrap().Ellipsis(),
	)).Align(widget.AlignCenter)).Height(58).Pad(0, 16).Radius(8).Fill(theme.Muted).Border(1, theme.Border), 0, m.shape.room(), m.shape.room(), m.shape.room())
}

// officialBar stands in place of the composer under what Discord itself
// wrote to the account.
func officialBar(m *Model) ggui.Widget {
	mark := widget.Stack(widget.Box(widget.Center(glyph("shield", 36).Color(theme.MutedFg))).Size(40, 40)).
		Over(widget.Box(widget.Center(glyph("tools", 16).Color(color.White))).Size(40, 38)).
		Over(widget.Align(widget.Box(widget.Center(lucide.Check.Icon().Size(9).Color(color.White))).Size(13, 13).Radius(7).Fill(blurple)).Right().Bottom())
	return widget.Padding(widget.Box(widget.Row(
		mark,
		widget.Padding(widget.EmptyBox(), 0, 8, 0, 0),
		widget.Expanded(widget.Column(
			widget.Text("This chat is reserved for official Discord notifications.").Size(16).LineHeight(1.25).Weight(ggui.WeightSemibold).Color(strongColor).NoWrap().Ellipsis(),
			widget.Text("Discord will never ask you for your password or account token.").Size(12).LineHeight(16.0/12).Color(theme.MutedFg).NoWrap().Ellipsis(),
		).Stretch()),
		widget.Box(ui.Button("Learn More", func(ggui.UI) { _ = platform.OpenURL(helpOfficial) }).Secondary()).Height(32),
	).Gap(4).Align(widget.AlignCenter)).Height(58).Pad(0, 12, 0, 8).Radius(8).Fill(panelFill).Border(1, theme.Border), 0, m.shape.room(), m.shape.room(), m.shape.room())
}

// helpOfficial is what Discord says of the messages of its own.
const helpOfficial = "https://support.discord.com/hc/en-us/articles/360036118732"

func composer(m *Model) ggui.Widget {
	return ggui.Component(func(b ggui.Build) ggui.Widget {
		// Typing in the composer is told to the channel.
		b.Watch(m.Draft, func(u ggui.UI, _ string) ggui.Cleanup {
			m.NoteTyping(u)
			return nil
		})
		return composerView(m)
	})
}

// withPlaceholder gives the fields in child the color Discord has for the
// words that stand in an empty message field.
func withPlaceholder(child ggui.Widget) ggui.Widget {
	return ggui.WithEnv(func(env ggui.Env) ggui.Env {
		style := env.EditorStyle()
		style.Muted = ggui.ResolveColor(placeholderColor, env)
		return env.With(ggui.EditorStyleKey, style)
	}, child)
}

func composerView(m *Model) ggui.Widget {
	// The field is built again for each channel, which names it in its
	// placeholder; its key hands the focus on to the new one.
	//
	// It is a bare editor in a box of our own, not a ui.TextField, which
	// as a multiline field is never less than four lines tall: a composer
	// is one line that grows with what is typed.
	title := ggui.Map(m.Current, func(c backend.Channel) string {
		if c.Post {
			return "Send a message in \"" + c.Name + "\""
		}
		if c.Kind == backend.KindThread {
			return "Message \"" + c.Name + "\""
		}
		return "Message " + c.Title()
	})
	field := ggui.View(title, func(title string) ggui.Widget {
		// It has the keys as soon as its channel opens, to write or paste
		// into.
		input := widget.TextInput(m.Draft).Lines(1).Name("Message").Key("composer").
			Style(ggui.TextStyle{Size: m.shape.FontSize, LineHeight: 1.375}).
			Placeholder(title).
			Atoms(m.shownAtoms).
			ClaimKeys(m.Offers.claims).
			OnKey(func(ev ggui.KeyEvent) bool { return composerKey(m, ev) })
		// The field as it is now, for what moves its caret from outside.
		m.Offers.input = input
		return widget.AutoFocus(input)
	})
	empty := ggui.Derived(func(r ggui.Read) bool { return isBlank(r.Get(m.Draft)) && len(r.Get(m.Pending)) == 0 })
	failed := ggui.NotEqual(m.SendErr, "")
	// The buttons open the one panel, each at its own tab.
	chosen := picks{gif: m.SendGIF, sticker: m.SendSticker, emoji: m.Offers.Insert}
	// Beside a call there is room for the last two alone.
	type about struct{ talk, gifs, stickers bool }
	room := ggui.State(ggui.Size{W: 1000})
	where := ggui.Derived(func(r ggui.Read) about {
		kind, wide := r.Get(m.Current).Kind, r.Get(room).W >= picturesRoom
		// A shortcut opens either without its button, whose place it takes
		// as long as it is open.
		return about{kind == backend.KindVoice || kind == backend.KindStage, wide || r.Get(m.gifsOpen), wide || r.Get(m.stickersOpen)}
	})
	tools := ggui.View(where, func(now about) ggui.Widget {
		var all []ggui.Widget
		if !now.talk {
			all = append(all, composeButton("gift", "Send a gift", func(ggui.UI) { _ = platform.OpenURL("https://discord.com/nitro") }))
		}
		if !now.talk && now.gifs {
			all = append(all,
				toolPicker(m, glyph("gif", 20), "Open GIF picker", m.gifsOpen, tabGIFs, chosen, &m.composer))
		}
		if !now.talk && now.stickers {
			all = append(all,
				toolPicker(m, glyph("sticker", 20), "Open sticker picker", m.stickersOpen, tabStickers, chosen, &m.composer))
		}
		return widget.Row(append(all,
			toolPicker(m, emojiMark(), "Add Emoji", m.emojiOpen, tabEmoji, chosen, &m.composer),
			composeButton("apps", "Apps", func(u ggui.UI) {
				u.Set(m.Draft, "/")
				m.focusDraft(u)
			}),
			sendButton(m, empty))...).Gap(8)
	})
	// The room between the words and the buttons is the first to go.
	line := &halfTall{drawn: m.Offers.note, BoxWidget: widget.Box(widget.Row(
		widget.Padding(attachMenu(m), 12, 20, 12, 0),
		widget.Expanded(reached(&m.composer, widget.Padding(withPlaceholder(m.composer.Attach(field)), 17, 20, 17, 0))),
		widget.Padding(tools, 12, 0),
	).Align(widget.AlignStart)).Pad(0, 11)}
	box := widget.Box(widget.Column(
		replyBar(m), scheduleBar(m), pendingView(m), line, letterCount(m),
	).Stretch()).Radius(8).Clip().Fill(theme.Muted).Border(1, theme.Border)
	return widget.Padding(widget.Column(
		ggui.If(failed, func() ggui.Widget {
			return widget.Padding(widget.TextOf(m.SendErr).Color(theme.Destructive).Size(14), 0, 8, 4, 8)
		}),
		widget.Measured(box, room),
	).Stretch(), 0, m.shape.room(), m.shape.room(), m.shape.room())
}

// picturesRoom is how wide the composer has to be for the buttons of GIFs
// and stickers.
const picturesRoom = 450

// composerKey is what a key does in the message field before the field has
// it: it reports whether the key was taken.
func composerKey(m *Model, ev ggui.KeyEvent) bool {
	// Enter sends; with Shift it breaks the line, as the editor does on
	// its own.
	if ev.Kind != ggui.KeyPress {
		return false
	}
	// The editor keeps modified arrows to itself: the shortcuts made of
	// them are run from here.
	if slices.Contains([]ggui.KeyboardKey{ggui.KeyArrowUp, ggui.KeyArrowDown, ggui.KeyArrowLeft, ggui.KeyArrowRight, ggui.KeyPageUp}, ev.Key) && runShortcut(m, ev) {
		return true
	}
	// So does it any V with Ctrl, which it pastes at.
	if ev.Key == ggui.KeyV && ev.Mods.Alt && runShortcut(m, ev) {
		return true
	}
	taken := false
	run := func(act func(ggui.UI) bool) bool {
		ggui.RunAction(func(u ggui.UI) { taken = act(u) })
		return taken
	}
	// Copied files and pictures are attached, where the editor would paste
	// their names, or what words came with them.
	if ev.Key == ggui.KeyV && ev.Mods.Cmd() && run(func(u ggui.UI) bool { return m.PasteFiles(u) || m.PastePicture(u) }) {
		return true
	}
	enter := ev.Key == ggui.KeyEnter || ev.Key == ggui.KeyNumpadEnter
	// While completions are offered the keys choose among them.
	switch {
	case m.Offers.key(ev), ev.Key == ggui.KeyEscape && run(m.Offers.Dismiss):
		return true
	}
	switch {
	case ev.Key == ggui.KeyEscape && !ev.Mods.Shift:
		// Escape gives up an answer, or goes to the latest message.
		return run(func(u ggui.UI) bool {
			m.byKeys = false
			if m.Composing(u) {
				m.CancelCompose(u)
				return true
			}
			return m.decline(u) || m.CatchUp(u)
		})
	case m.turnPage(ev):
		return true
	case ev.Key == ggui.KeyArrowUp:
		// Up in an empty composer edits the last message sent, or goes back
		// to the messages where the keys have been.
		return run(func(u ggui.UI) bool {
			if m.byKeys && u.Peek(m.Draft) == "" && !m.Composing(u) {
				m.messagesAt.Focus()
				return true
			}
			return u.Peek(m.Draft) == "" && !m.Composing(u) && m.EditLast(u)
		})
	case enter && ev.Mods.Cmd() && run(func(u ggui.UI) bool { return len(u.Peek(m.Rings)) > 0 }):
		ggui.RunAction(m.answer)
		return true
	case enter && !ev.Mods.Shift:
		ggui.RunAction(m.Send)
		return true
	}
	return false
}

// turnPage scrolls the messages for Page Up and Page Down, which are
// theirs wherever in the client the keys go, as in Discord.
func (m *Model) turnPage(ev ggui.KeyEvent) bool {
	if ev.Key != ggui.KeyPageUp && ev.Key != ggui.KeyPageDown || ev.Mods != (ggui.Mods{}) || m.transcript == nil {
		return false
	}
	shown := false
	ggui.RunAction(func(u ggui.UI) { shown = u.Peek(m.Page) == PageChat && u.Peek(m.Current).Kind != backend.KindForum })
	if shown {
		m.transcript.HandleKey(ev)
	}
	return shown
}

// focusDraft gives the message field the keys, with the caret after what
// is written, once the field has the text as it is now.
func (m *Model) focusDraft(u ggui.UI) {
	m.composer.Focus()
	end := len(u.Peek(m.Draft))
	m.port.Post(func(ggui.UI) {
		if m.Offers.input != nil {
			m.Offers.input.Select(end, end)
		}
	})
}

// composeButton is a button of the message field with one of our icons.
func composeButton(icon, name string, act ggui.Action) ggui.Widget {
	return ui.Tooltip(ui.ButtonWith(glyph(icon, 20), act).Variant(composeTool).Size(tool32).Name(name), name)
}

// hoverFaces are the emoji the button of the emoji takes the look of
// under the pointer, another one each time, as Discord's does.
var hoverFaces = []string{
	"\U0001F600", "\U0001F603", "\U0001F604", "\U0001F601", "\U0001F606", "\U0001F605", "\U0001F602", "\U0001F642",
	"\U0001F609", "\U0001F60A", "\U0001F60D", "\U0001F61B", "\U0001F61C", "\U0001F60E", "\U0001F913", "\U0001F60F",
	"\U0001F634", "\U0001F622", "\U0001F62D", "\U0001F624", "\U0001F621", "\U0001F631", "\U0001F626", "\U0001F62E",
}

// emojiMark is the face on the button of the emoji.
func emojiMark() ggui.Widget {
	hover := ggui.State(false)
	return widget.Within(widget.Box(widget.Center(ggui.View(hover, func(over bool) ggui.Widget {
		if over {
			return emojiGlyph(backend.Emoji{Name: hoverFaces[rand.IntN(len(hoverFaces))]}, 18)
		}
		return glyph("emoji", 20)
	}))).Size(32, 32)).OnHover(func(over bool) { ggui.RunAction(ggui.SetTo(hover, over)) })
}

// sendButton sends the draft, for those who chose to have a button for
// it: Enter sends without one, as in Discord. It lights up once there is
// something to send.
func sendButton(m *Model, empty ggui.Source[bool]) ggui.Widget {
	if !m.shape.SendButton {
		return ggui.Empty()
	}
	return ui.ButtonWith(lucide.SendHorizontal.Icon().Size(18), m.Send).
		BindVariant(ggui.Map(empty, func(e bool) *ui.ButtonVariant {
			if e {
				return composeTool
			}
			return ui.ButtonPrimary
		})).Size(tool32).Name("Send").BindDisabled(empty)
}

// letters is how long Discord takes a text to be.
func letters(text string) int { return len(utf16.Encode([]rune(text))) }

// most is how many letters a message of the account's may have.
func (m *Model) most() int {
	if m.session != nil && m.session.Premium() {
		return messageMostPaid
	}
	return messageMost
}

// letterCount says how many more letters the message takes, once they are
// few, and in red how many are too many.
func letterCount(m *Model) ggui.Widget {
	left := ggui.Map(m.Draft, func(draft string) int {
		return min(m.most()-letters(m.written(draft)), lettersLeft)
	})
	return ggui.View(left, func(n int) ggui.Widget {
		if n >= lettersLeft {
			return ggui.Empty()
		}
		tint := color.Color(theme.Fg)
		if n < 0 {
			tint = theme.Destructive
		}
		return widget.Padding(widget.Align(widget.Text(strconv.Itoa(n)).Size(14).LineHeight(18.0/14).Weight(ggui.WeightSemibold).Color(tint)).Right(), 3, 16, 16, 16)
	})
}

// barOver is a bar over the message field, in its box: what is said of
// the next message, and what can be done about it.
func barOver(what ggui.Widget, end ...ggui.Widget) ggui.Widget {
	return widget.Column(
		widget.Box(widget.Row(append([]ggui.Widget{widget.Expanded(what)}, end...)...).Align(widget.AlignCenter)).
			Height(37).Pad(3, 4, 0, 16).Fill(theme.Popover),
		ui.Divider(),
	).Stretch()
}

// barShut is the button at the end of such a bar that does away with it.
func barShut(name string, act ggui.Action) ggui.Widget {
	return ui.ButtonWith(glyph("circle-x", 16), act).Variant(rowTool).Size(tool32).Name(name)
}

// replyBar says whom the draft answers, whether they are to be told, and
// has the button that makes it a plain message again. It goes to the
// message.
func replyBar(m *Model) ggui.Widget {
	return ggui.View(m.Replying, func(to backend.Message) ggui.Widget {
		if !to.ID.Valid() {
			return ggui.Empty()
		}
		what := ui.ButtonWith(widget.Row(widget.Expanded(widget.RichText(
			widget.Span("Replying to "),
			widget.Span(to.Author.Name).Weight(ggui.WeightSemibold),
		).Size(14).LineHeight(18.0/14).NoWrap().Ellipsis())), func(u ggui.UI) { m.JumpTo(u, to.ID) }).
			Variant(bareRow).Pad(8, 0).Name("Replying to " + to.Author.Name)
		end := []ggui.Widget{barShut("Cancel reply", m.CancelCompose)}
		if m.mayPing {
			end = []ggui.Widget{
				ggui.View(m.ReplyPing, func(on bool) ggui.Widget {
					tint, word, tip := color.Color(theme.MutedFg), "OFF", "Click to enable pinging the original author."
					if on {
						tint, word, tip = linkColor, "ON", "Click to disable pinging the original author."
					}
					return ui.Tooltip(ui.ButtonWith(widget.Row(
						lucide.AtSign.Icon().Size(16).Color(tint),
						widget.Text(word).Size(14).LineHeight(18.0/14).Weight(ggui.WeightSemibold).Color(tint),
					).Gap(4).Align(widget.AlignCenter), ggui.SetTo(m.ReplyPing, !on)).Variant(bareRow).Pad(8, 12).Name("Mention "+word), tip)
				}),
				widget.EmptyBox().Size(1, 20).Fill(theme.Border),
				widget.Padding(end[0], 0, 0, 0, 4),
			}
		}
		return barOver(what, end...)
	})
}

// typingBar says over the message field who is typing, and that one must
// wait between messages.
func typingBar(m *Model) ggui.Widget {
	slow := ggui.Map(m.Current, func(c backend.Channel) bool { return c.Slowmode > 0 && !c.ReadOnly })
	return widget.Box(widget.Row(
		ggui.If(ggui.Map(m.Typing, func(names []string) bool { return len(names) > 0 }), func() ggui.Widget { return typingDots() }),
		widget.Expanded(widget.Align(ggui.View(m.Typing, func(names []string) ggui.Widget {
			var spans []widget.TextSpan
			for _, p := range typingParts(names) {
				span := widget.Span(p.text)
				if p.name {
					span = span.Weight(ggui.WeightSemibold)
				}
				spans = append(spans, span)
			}
			return widget.RichText(spans...).Size(14).LineHeight(18.0 / 14).NoWrap().Ellipsis()
		})).Left()),
		ggui.If(slow, func() ggui.Widget {
			return widget.Row(
				widget.SVGFrom(art("slow")).Size(12, 12).Color(subtleColor),
				widget.Text("Slowmode is enabled.").Size(12).LineHeight(16.0/12).Weight(ggui.WeightMedium).Color(subtleColor).NoWrap(),
			).Gap(4).Align(widget.AlignCenter)
		}),
	).Gap(8).Align(widget.AlignCenter)).Height(24).Pad(0, 16)
}

// typingPart is some of the line that says who is typing, and whether it
// is a name.
type typingPart struct {
	text string
	name bool
}

// typingParts say who is typing: "A is typing...", "A and B are
// typing...", or for a crowd that several people are.
func typingParts(names []string) []typingPart {
	word := func(s string) typingPart { return typingPart{text: s} }
	name := func(i int) typingPart { return typingPart{names[i], true} }
	switch len(names) {
	case 0:
		return nil
	case 1:
		return []typingPart{name(0), word(" is typing...")}
	case 2:
		return []typingPart{name(0), word(" and "), name(1), word(" are typing...")}
	case 3:
		return []typingPart{name(0), word(", "), name(1), word(", and "), name(2), word(" are typing...")}
	}
	return []typingPart{word("Several people are typing...")}
}

// typingDots are the three dots beside who is typing.
func typingDots() ggui.Widget {
	dots := make([]ggui.Widget, 3)
	for i := range dots {
		dots[i] = widget.EmptyBox().Size(6, 6).Radius(3).Fill(theme.Fg)
	}
	return widget.Row(dots...).Gap(2).Align(widget.AlignCenter)
}

// The sides of the card of a file to be sent, and of the picture in it.
const (
	uploadSide = 218
	uploadPic  = 200
)

// pendingView lists the files the next message carries, a card each, with
// buttons to cover it, to name it anew and to take it off.
func pendingView(m *Model) ggui.Widget {
	return ggui.View(m.Pending, func(files []backend.Upload) ggui.Widget {
		if len(files) == 0 {
			return ggui.Empty()
		}
		cards := make([]ggui.Widget, len(files))
		for i, f := range files {
			cards[i] = uploadCard(m, i, f)
		}
		return widget.Column(
			widget.Scroll(widget.Padding(widget.Row(cards...).Gap(24), 20, 26, 10, 10)).Horizontal(),
			ui.Divider(),
		).Stretch()
	})
}

func uploadCard(m *Model, i int, f backend.Upload) ggui.Widget {
	act := func(icon, name string, tint color.Color, act ggui.Action) ggui.Widget {
		return ui.Tooltip(ui.ButtonWith(glyph(icon, 20).Color(tint), act).Variant(composeTool).Pad(6).Radius(4).Name(name+" "+f.Name), name)
	}
	cover := act("eye", "Spoiler Attachment", subtleColor, func(u ggui.UI) { m.changeUpload(u, i, func(f *backend.Upload) { f.Spoiler = true }) })
	if f.Spoiler {
		cover = act("eye-off", "Remove Spoiler", strongColor, func(u ggui.UI) { m.changeUpload(u, i, func(f *backend.Upload) { f.Spoiler = false }) })
	}
	tools := widget.Box(widget.Row(
		cover,
		act("pencil", "Modify Attachment", subtleColor, func(u ggui.UI) { m.uploadDialog(u, i) }),
		act("trash", "Remove Attachment", theme.Destructive, func(u ggui.UI) { m.Detach(u, i) }),
	)).Radius(4).Fill(theme.Popover).Border(1, theme.Border)
	face := widget.Box(widget.Center(uploadFace(f, uploadPic, uploadPic-26))).Size(uploadPic, uploadPic-26)
	card := widget.Box(widget.Column(
		face,
		widget.Padding(widget.Text(f.Name).Size(14).LineHeight(18.0/14).NoWrap().Ellipsis(), 8, 0, 0, 0),
	).Stretch()).Size(uploadSide, uploadSide).Pad(8).Radius(8).Fill(theme.Card).Border(1, theme.InputBorder)
	return widget.Stack(card).Over(nudged(widget.Align(tools).At(1, 0), 16, 0))
}

// isPicture reports whether a file is one of the pictures that are shown
// as what they are.
func isPicture(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp":
		return true
	}
	return false
}

// uploadFace is a small copy of a picture to be sent, no larger than w by
// h, or the sign of a file.
func uploadFace(f backend.Upload, w, h float64) ggui.Widget {
	var face ggui.Widget = glyph("document", 96).Size(72, 96)
	if isPicture(f.Name) {
		if size, _, err := image.DecodeConfig(bytes.NewReader(f.Data)); err == nil && size.Width > 0 && size.Height > 0 {
			scale := min(w/float64(size.Width), h/float64(size.Height), 1)
			w, h = float64(size.Width)*scale, float64(size.Height)*scale
		}
		// The cache knows a picture by its address: these have none but
		// what they are.
		src := fmt.Sprintf("pending:%s:%d:%08x", f.Name, len(f.Data), crc32.ChecksumIEEE(f.Data))
		face = widget.Box(widget.AsyncImage(src).Loader(func(context.Context, string) (image.Image, error) {
			img, _, err := image.Decode(bytes.NewReader(f.Data))
			return img, err
		}).MaxSize(480).Size(w, h).Fit(ggui.FitCover).Alt(cmp(f.Description, f.Name))).Size(w, h).Radius(8).Clip()
	}
	if !f.Spoiler {
		return face
	}
	return widget.Stack(widget.Box(widget.Blur(face, 22)).Radius(8).Clip()).Over(widget.Center(
		widget.Box(widget.Text("SPOILER").Size(15).Weight(ggui.WeightBold).Color(color.White).NoWrap()).Pad(6, 12).Radius(16).Fill(color.NRGBA{A: 0xc0})))
}

// changeUpload changes the file at index i of the next message.
func (m *Model) changeUpload(u ggui.UI, i int, change func(*backend.Upload)) {
	files := slices.Clone(u.Peek(m.Pending))
	if i < 0 || i >= len(files) {
		return
	}
	change(&files[i])
	u.Set(m.Pending, files)
}

// uploadDialog changes how a file is called, what is said of it to those
// who do not see it, and whether it is covered.
func (m *Model) uploadDialog(u ggui.UI, i int) {
	files := u.Peek(m.Pending)
	if i < 0 || i >= len(files) {
		return
	}
	f := files[i]
	name, about, spoiler := ggui.State(f.Name), ggui.State(f.Description), ggui.State(f.Spoiler)
	face := f
	face.Spoiler = false
	parts := []ggui.Widget{
		widget.Padding(widget.Align(uploadFace(face, 300, 150)).Left(), 0, 0, 0, 16),
		labeled("Filename", field(widget.TextInput(name).Name("Filename").Style(ggui.TextStyle{Size: 16}), 40)),
	}
	if isPicture(f.Name) {
		parts = append(parts, labeled("Description (Alt Text)", altField(about)))
	}
	parts = append(parts, spoilerCheck(spoiler))
	var shown ggui.OverlayHandle
	shown = modal{
		title: "Modify Attachment", body: widget.Column(parts...).Gap(16).Stretch(),
		buttons: []*ui.ButtonWidget{
			ui.Button("Cancel", func(ggui.UI) { shown.Dismiss() }).Secondary(),
			ui.Button("Save", func(u ggui.UI) {
				shown.Dismiss()
				m.changeUpload(u, i, func(f *backend.Upload) {
					if to := strings.TrimSpace(u.Peek(name)); to != "" {
						f.Name = to
					}
					f.Description, f.Spoiler = strings.TrimSpace(u.Peek(about)), u.Peek(spoiler)
				})
			}),
		},
	}.show(u)
}

// labeled is a field of such a dialog under its name.
func labeled(text string, w ggui.Widget) ggui.Widget {
	return widget.Column(widget.Text(text).Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).Color(strongColor), w).Gap(8).Stretch()
}

// altField takes what is said of a picture to those who do not see it.
func altField(about *ggui.StateValue[string]) ggui.Widget {
	return field(widget.TextInput(about).Lines(3).Name("Description (Alt Text)").Placeholder("Add a description").Style(ggui.TextStyle{Size: 16}), 89)
}

// spoilerCheck is whether a file is covered.
func spoilerCheck(spoiler *ggui.StateValue[bool]) ggui.Widget {
	return widget.Padding(ui.ButtonWith(widget.Row(
		ggui.View(spoiler, checkMark),
		widget.Text("Mark as spoiler").Size(16).LineHeight(1.25).Color(strongColor),
	).Gap(12).Align(widget.AlignCenter), func(u ggui.UI) { u.Toggle(spoiler) }).Variant(bareRow).Pad(0).Start().Name("Mark as spoiler").BindSelected(spoiler), 8, 0, 0, 0)
}

func isBlank(s string) bool {
	for _, r := range s {
		if r != ' ' && r != '\n' && r != '\t' && r != '\r' {
			return false
		}
	}
	return true
}

// attachMenu is the composer's "+": what can be added to the channel
// besides text, as in Discord's menu.
//
// The times it offers are those of the hour the pointer came to it in.
func attachMenu(m *Model) ggui.Widget {
	hour := ggui.State(m.Now().Truncate(time.Hour))
	// Only a text channel has threads to make.
	threads := ggui.Map(m.Current, func(c backend.Channel) bool { return c.Kind == backend.KindText || c.Kind == backend.KindAnnouncement })
	type now struct {
		hour    time.Time
		threads bool
	}
	at := ggui.Derived(func(r ggui.Read) now { return now{r.Get(hour), r.Get(threads)} })
	return widget.Within(ggui.View(at, func(n now) ggui.Widget { return attachMenuNow(m, n.threads) })).OnHover(func(over bool) {
		if over {
			ggui.RunAction(ggui.SetTo(hour, m.Now().Truncate(time.Hour)))
		}
	})
}

func attachMenuNow(m *Model, threads bool) ggui.Widget {
	mark := func(name string) ggui.Widget { return glyph(name, 20) }
	entries := []ui.MenuEntry{ui.MenuItem("Upload a File", func(ggui.UI) { m.port.Post(m.ChooseFiles) }).Leading(mark("upload"))}
	if threads {
		entries = append(entries, ui.MenuItem("Create Thread", func(ggui.UI) {
			m.port.Post(func(u ggui.UI) { m.newThreadDialog(u, backend.Message{ChannelID: u.Peek(m.Current).ID}) })
		}).Leading(mark("thread-new")))
	}
	entries = append(entries,
		ui.MenuItem("Create Poll", func(ggui.UI) { m.port.Post(m.pollDialog) }).Leading(mark("poll")),
		ui.MenuItem("Use Apps", func(u ggui.UI) {
			u.Set(m.Draft, "/")
			m.port.Post(m.focusDraft)
		}).Leading(mark("apps")),
		ui.Submenu("Schedule Message", m.scheduleEntries()...).Leading(mark("calendar-new")),
	)
	menu := ui.MenuWith(lucide.Plus.Icon().Size(20), entries...).Name("More message options")
	menu.Trigger().Variant(composeTool).Size(tool32)
	menu.Popup().Side(widget.PopupTop).Gap(8)
	return menu
}

// soon are the times a message can be scheduled for without a dialog, as
// Discord offers them.
func soon(now time.Time) []time.Time {
	at := func(days, hour int) time.Time {
		return time.Date(now.Year(), now.Month(), now.Day()+days, hour, 0, 0, 0, now.Location())
	}
	out := []time.Time{at(1, 9)}
	switch {
	case now.Hour() < 9:
		out = append(out, at(0, 9))
	case now.Hour() < 13:
		out = append(out, at(0, 13))
	default:
		out = append(out, at(1, 13))
	}
	if monday := (int(time.Monday-now.Weekday()) + 7) % 7; monday != 1 {
		if monday == 0 {
			monday = 7
		}
		out = append(out, at(monday, 9))
	}
	return out
}

func (m *Model) scheduleEntries() []ui.MenuEntry {
	now := m.Now()
	var out []ui.MenuEntry
	for _, at := range soon(now) {
		day := at.Format("Monday")
		switch at.YearDay() - now.YearDay() {
		case 0:
			day = "Today"
		case 1, -364, -365:
			day = "Tomorrow"
		}
		out = append(out, ui.MenuItem(day+" at "+at.Format("3:04pm"), ggui.SetTo(m.SendAt, at)))
	}
	return append(out, ui.MenuSeparator(), ui.MenuItem("Custom...", func(ggui.UI) { m.port.Post(m.scheduleDialog) }))
}

// editBox takes the place of a message of the account's while it is
// rewritten, as in Discord: a field with what it says, and under it the
// ways to be done.
func editBox(m *Model) ggui.Widget {
	input := widget.TextInput(m.EditDraft).Lines(1).Name("Edit message").Key("edit").
		Style(ggui.TextStyle{Size: m.shape.FontSize, LineHeight: 1.375}).
		Atoms(m.shownAtoms).
		ClaimKeys(m.EditOffers.claims).
		OnKey(func(ev ggui.KeyEvent) bool {
			if ev.Kind != ggui.KeyPress {
				return false
			}
			switch {
			case m.EditOffers.key(ev):
				return true
			case ev.Key == ggui.KeyEscape:
				ggui.RunAction(m.CancelEdit)
				return true
			case (ev.Key == ggui.KeyEnter || ev.Key == ggui.KeyNumpadEnter) && !ev.Mods.Shift:
				ggui.RunAction(m.SaveEdit)
				return true
			}
			return false
		})
	m.EditOffers.input = input
	m.port.Post(func(u ggui.UI) {
		end := len(u.Peek(m.EditDraft))
		input.Select(end, end)
	})
	words := new(ggui.FocusRef)
	emoji := toolPicker(m, emojiMark(), "Add Emoji to the edit", nil, tabEmoji, picks{emoji: m.EditOffers.Insert}, words)
	link := func(word string, act ggui.Action) widget.TextSpan {
		return widget.Span(word).Color(linkColor).Name(word + " the edit").OnTap(func() { ggui.RunAction(act) })
	}
	line := &halfTall{drawn: m.EditOffers.note, BoxWidget: widget.Box(widget.Row(
		widget.Expanded(reached(words, widget.Padding(withPlaceholder(words.Attach(widget.AutoFocus(input))), 17, 0))),
		widget.Padding(emoji, 12, 0),
	).Gap(16).Align(widget.AlignStart)).Pad(0, 12, 0, 15)}
	return widget.Column(
		widget.Padding(m.EditOffers.over(widget.Box(line).Radius(8).Fill(theme.Muted).Border(1, theme.Border)), 8, 0, 0, 0),
		widget.Padding(widget.RichText(
			widget.Span("escape to "), link("cancel", m.CancelEdit),
			widget.Span(" \u2022 enter to "), link("save", m.SaveEdit),
		).Size(12).LineHeight(16.0/12), 5, 0, 7, 0),
	).Stretch()
}

// toolPicker is a button of the message field's that opens the panel of
// GIFs, stickers and emoji.
func toolPicker(m *Model, face ggui.Widget, name string, open *ggui.StateValue[bool], first pickerTab, p picks, words *ggui.FocusRef) ggui.Widget {
	if open == nil {
		open = ggui.State(false)
	}
	button := pickerButton(m, face, name, open, first, p)
	button.Trigger().Variant(composeTool).Size(tool32)
	// However the panel closes, the words are gone on with: once ggui has
	// given the focus back to the button.
	was := false
	return ggui.Component(func(b ggui.Build) ggui.Widget {
		b.Effect(func(r ggui.Read) ggui.Cleanup {
			now := r.Get(open)
			if was && !now {
				m.port.Post(func(ggui.UI) { m.port.Post(func(ggui.UI) { words.Focus() }) })
			}
			was = now
			return nil
		})
		return button
	})
}
