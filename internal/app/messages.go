package app

import (
	"regexp"
	"time"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/platform"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/chat"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

const (
	avatarSize = 40
	// messageInset is where a message's text starts: the avatar and the
	// gap after it.
	messageInset = avatarSize + 16
	// groupWindow is how long after a message the same author's next one
	// still joins it under one header.
	groupWindow = 7 * time.Minute
)

// rowShape is what of a message's surroundings decides how its row looks.
type rowShape struct {
	// head is true for a message that shows its author: the first of a
	// run by one author.
	head bool
	// day is true for the first message of a day, which a date rule
	// precedes.
	day bool
}

// shapeOf says how msg is drawn after prev, the message before it, if any.
func shapeOf(prev *backend.Message, msg backend.Message) rowShape {
	if prev == nil {
		return rowShape{head: true, day: true}
	}
	day := !sameDay(prev.Time, msg.Time)
	head := day || prev.Author.ID != msg.Author.ID || msg.Time.Sub(prev.Time) > groupWindow
	return rowShape{head: head, day: day}
}

func sameDay(a, b time.Time) bool {
	ay, am, ad := a.Local().Date()
	by, bm, bd := b.Local().Date()
	return ay == by && am == bm && ad == bd
}

// messageList is the shown channel's messages. It is built again for each
// channel, so each opens at its latest message.
func messageList(m *Model) ggui.Widget {
	return ggui.Remount(m.Channel, func(b ggui.Build, _ backend.ID) ggui.Widget {
		port := b.Port()

		// A row is built once and kept while its message and its shape
		// stay the same, so a new message costs one row, not the list.
		type built struct {
			msg   backend.Message
			shape rowShape
			row   ggui.Widget
		}
		rows := map[backend.ID]built{}
		beginning := beginningRow(m)
		end := widget.EmptyBox().Height(16)
		entries := ggui.Derived(func(r ggui.Read) []chat.MessageEntry {
			msgs := r.Get(m.Messages)
			atStart := r.Get(m.History).AtStart
			out := make([]chat.MessageEntry, 0, len(msgs)+1)
			if atStart {
				out = append(out, chat.MessageEntry{ID: "beginning", Content: beginning})
			}
			live := make(map[backend.ID]built, len(msgs))
			for i, msg := range msgs {
				var prev *backend.Message
				if i > 0 {
					prev = &msgs[i-1]
				}
				shape := shapeOf(prev, msg)
				row, ok := rows[msg.ID]
				if !ok || row.msg != msg || row.shape != shape {
					row = built{msg, shape, messageRow(m, msg, shape)}
				}
				live[msg.ID] = row
				out = append(out, chat.MessageEntry{ID: msg.ID.String(), Content: row.row})
			}
			rows = live
			// Air between the last message and the composer.
			out = append(out, chat.MessageEntry{ID: "end", Content: end})
			return out
		})

		scroller := chat.MessageScroller(entries).Name("Messages").Gap(0).AutoScroll(true).
			// As tall as its room, rather than the 320 it is by default.
			Height(ggui.Unbounded).
			OnVisibility(func(v chat.TranscriptVisibility) {
				// Reaching the first loaded message asks for the ones
				// before it. This runs while painting: the request waits
				// for the frame to end.
				if !v.CanScrollStart && len(v.VisibleMessageIDs) > 0 {
					port.Post(m.LoadOlder)
				}
			})
		return widget.Stack(scroller).Expand().Over(historyStatus(m))
	})
}

// beginningRow is what stands above a channel's first message.
func beginningRow(m *Model) ggui.Widget {
	title := ggui.Map(m.Current, func(c backend.Channel) string {
		if c.Kind == backend.KindDM || c.Kind == backend.KindGroupDM {
			return c.Name
		}
		return "Welcome to #" + c.Name
	})
	note := ggui.Map(m.Current, func(c backend.Channel) string {
		switch c.Kind {
		case backend.KindDM:
			return "This is the start of your conversation with " + c.Name + "."
		case backend.KindGroupDM:
			return "This is the start of the group."
		}
		return "This is the start of the channel."
	})
	return widget.Padding(widget.Column(
		ui.TitleOf(title),
		ui.CaptionOf(note),
	).Gap(4), 24, 16, 8, 16)
}

// historyStatus floats over the top of the list while a page of history
// is on its way, or says why it did not come.
func historyStatus(m *Model) ggui.Widget {
	return ggui.View(m.History, func(h History) ggui.Widget {
		var content ggui.Widget
		switch {
		case h.Err != "":
			content = widget.Row(
				widget.Text(h.Err).Size(13),
				ui.Button("Retry", m.Retry).Outline(),
			).Gap(12)
		case h.Loading:
			content = widget.Row(
				ui.Spinner().Size(14).Name("Loading messages"),
				ui.Caption("Loading messages..."),
			).Gap(8)
		default:
			return ggui.Empty()
		}
		pill := widget.Box(content).Pad(6, 12).Radius(16).Fill(theme.Popover).Border(1, theme.Border)
		return widget.Align(widget.Padding(pill, 8)).Top()
	})
}

// messageRow draws one message: under its author's name and picture when
// it starts a run, under the one before it otherwise.
func messageRow(m *Model, msg backend.Message, shape rowShape) ggui.Widget {
	body := messageText(msg)
	var row ggui.Widget
	if shape.head {
		header := widget.Row(
			widget.Text(msg.Author.Name).Weight(ggui.WeightSemibold).NoWrap(),
			authorTag(msg.Author),
			ui.Caption(m.stamp(msg.Time)).NoWrap(),
		).Gap(8).Align(widget.AlignBaseline)
		row = widget.Padding(widget.Row(
			picture(msg.Author.AvatarURL, msg.Author.Name, avatarSize, avatarSize/2),
			widget.Expanded(widget.Column(header, body).Gap(2).Stretch()),
		).Gap(messageInset-avatarSize).Align(widget.AlignStart), 14, 16, 2, 16)
	} else {
		row = widget.Padding(body, 2, 16, 2, 16+messageInset)
	}
	if !shape.day {
		return row
	}
	rule := chat.Marker(ui.Caption(msg.Time.Local().Format("January 2, 2006"))).Separator()
	return widget.Column(widget.Padding(rule, 12, 16, 0, 16), row).Stretch()
}

// authorTag marks a bot's messages.
func authorTag(u backend.User) ggui.Widget {
	if !u.Bot {
		return ggui.Empty()
	}
	return ui.Badge("BOT")
}

// linkPattern finds the addresses Discord turns into links.
var linkPattern = regexp.MustCompile(`https?://[^\s<>]+`)

// messageText is a message's content with its addresses made links, and a
// note after it once it was edited.
func messageText(msg backend.Message) ggui.Widget {
	var spans []widget.TextSpan
	text := msg.Content
	for len(text) > 0 {
		loc := linkPattern.FindStringIndex(text)
		if loc == nil {
			spans = append(spans, widget.Span(text))
			break
		}
		if loc[0] > 0 {
			spans = append(spans, widget.Span(text[:loc[0]]))
		}
		url := trimLink(text[loc[0]:loc[1]])
		spans = append(spans, widget.Span(url).Color(linkColor).OnTap(func() { _ = platform.OpenURL(url) }))
		text = text[loc[0]+len(url):]
	}
	if !msg.Edited.IsZero() {
		spans = append(spans, widget.Span(" (edited)").Size(11).Color(theme.MutedFg))
	}
	return widget.RichText(spans...).Selectable()
}

// trimLink drops the punctuation that ends a sentence rather than an
// address.
func trimLink(url string) string {
	for len(url) > 0 {
		switch url[len(url)-1] {
		case '.', ',', ';', ':', '!', '?', ')', '\'', '"':
			url = url[:len(url)-1]
			continue
		}
		break
	}
	return url
}

// stamp is how a message's time reads beside its author.
func (m *Model) stamp(t time.Time) string {
	now := m.Now().Local()
	t = t.Local()
	switch {
	case sameDay(t, now):
		return "Today at " + t.Format("3:04 PM")
	case sameDay(t, now.AddDate(0, 0, -1)):
		return "Yesterday at " + t.Format("3:04 PM")
	}
	return t.Format("2006-01-02 3:04 PM")
}

// picture is an account's or a server's image, round or rounded, or its
// initials while there is none.
func picture(url, name string, size, radius float64) ggui.Widget {
	initials := ui.Avatar(name).Size(size)
	if radius < size/2 {
		initials = initials.Square()
	}
	if url == "" {
		return widget.Box(initials).Size(size, size).Radius(radius).Clip()
	}
	img := widget.AsyncImage(url).Loader(loadImage).Size(size, size).Fit(ggui.FitCover).
		Placeholder(initials).Fallback(initials).Alt(name)
	return widget.Box(img).Size(size, size).Radius(radius).Clip()
}
