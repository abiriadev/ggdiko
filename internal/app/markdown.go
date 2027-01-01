package app

import (
	"image/color"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/ggstaxx/ggcode/syntax"
	"github.com/ggstaxx/ggcode/treesitter"
	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/emoji"
	"github.com/abiriadev/ggdiko/internal/markup"
)

const (
	// blockShare is how much of the room a quote and a block of code take
	// at most, and codeShare how much of the window the code does.
	blockShare, codeShare = .9, .5
	// cardText is the size of what is said in a card, and cardLineSpace
	// the height of its line.
	cardText      = 14
	cardLineSpace = 18.0 / 14
	// jumboEmojiSize is the size of emoji in a message of nothing else.
	jumboEmojiSize = 48
	// jumboLimit is how many emoji a message of nothing else may hold and
	// still show them large.
	jumboLimit = 27
)

// inlineStyle is what the spans around a piece of text make of it.
type inlineStyle struct {
	bold, italic, underline, strike, spoiler bool
	// hidden is whether it is in a spoiler that is not to be seen yet, and
	// reveal shows that.
	hidden bool
	reveal func()
	// weight is that of text not in bold, where it is not the usual.
	weight ggui.FontWeight
	// link is the address the text goes to, and masked whether it says
	// something else than that.
	link   string
	masked bool
	size   float64
	color  color.Color
}

// bodyBuilder turns one message's content into widgets.
type bodyBuilder struct {
	m   *Model
	msg backend.Message
	// spoilers are those of the message; they are made when the first is
	// met.
	spoilers *spoilers
	// marks are words to pick out in the text, in lower case: those a
	// search looked for.
	marks []string
	// size is that of the text where it is not a message's, and ink its
	// color where it is not the page's.
	size float64
	ink  color.Color
	// boxed is whether the text is that of a box a bot laid out: it is
	// smaller than a message's, but spaced as one.
	boxed bool
	// close is whether the items of a list follow one another as lines do.
	close bool
	// pressed is whether it is in something to press as a whole, where
	// the text is not to be selected.
	pressed bool
	// lead stands before the words in their first line, or over them if
	// they do not begin with a line of text.
	lead ggui.Widget
}

// marked cuts text where the builder's marks are in it; every other
// piece, from the second on, is one of them.
func (b *bodyBuilder) marked(text string) []string {
	out := []string{""}
	low := strings.ToLower(text)
	// The lower case of a letter may be longer than the letter: then the
	// places do not line up, and nothing is picked out.
	if len(b.marks) == 0 || len(low) != len(text) {
		return []string{text}
	}
	for at := 0; at < len(text); {
		hit := ""
		for _, w := range b.marks {
			if strings.HasPrefix(low[at:], w) && len(w) > len(hit) {
				hit = w
			}
		}
		if hit == "" {
			_, size := utf8.DecodeRuneInString(text[at:])
			out[len(out)-1] += text[at : at+size]
			at += size
			continue
		}
		out = append(out, text[at:at+len(hit)], "")
		at += len(hit)
	}
	return out
}

// messageBody is a message's content, formatted, with a note once it was
// edited.
func messageBody(m *Model, msg backend.Message, marks ...string) ggui.Widget {
	return ledBody(m, msg, nil, marks...)
}

// ledBody is a message's text after lead, if there is one.
func ledBody(m *Model, msg backend.Message, lead ggui.Widget, marks ...string) ggui.Widget {
	b := &bodyBuilder{m: m, msg: msg, marks: marks, lead: lead}
	blocks := markup.Parse(msg.Content)
	return b.blocks(blocks, 0, !msg.Edited.IsZero())
}

// editedLine is the note that a message without words was edited, which
// stands under what it has.
func editedLine(m *Model, msg backend.Message) ggui.Widget {
	return widget.Padding(widget.Row(editedMark(m, msg)), 5, 0)
}

// editedMark is that note, which tells when it was under the pointer.
func editedMark(m *Model, msg backend.Message) ggui.Widget {
	return m.dated(widget.Text("(edited)").Size(10).LineHeight(1).Color(stampColor).NoWrap(), msg.Edited)
}

// markupBlocks draws src, formatted, as the text of a card.
func markupBlocks(b *bodyBuilder, src string) ggui.Widget {
	// Inside a card nothing is drawn large: depth 1.
	return b.blocks(markup.Parse(src), 1, false)
}

// blockRoom is the room Discord leaves over and under a block.
func blockRoom(block markup.Block, first bool) (over, under float64) {
	switch block.Kind {
	case markup.Heading:
		if first {
			return 8, 8
		}
		return 16, 8
	case markup.Quote, markup.ListItem:
		return 4, 4
	case markup.Code:
		return 6, 0
	}
	return 0, 0
}

// blocks lays blocks out under one another. The room between two is the
// larger of what each asks for, as CSS has it. With edited the note that
// says so ends the last.
func (b *bodyBuilder) blocks(blocks []markup.Block, depth int, edited bool) ggui.Widget {
	rows := make([]ggui.Widget, 0, len(blocks)+1)
	under := 0.0
	if b.lead != nil && (len(blocks) == 0 || blocks[0].Kind != markup.Paragraph) {
		rows = append(rows, b.lead)
		b.lead = nil
	}
	for i, block := range blocks {
		over, next := blockRoom(block, i == 0)
		if b.boxed && i == 0 {
			over = 0
		}
		if b.boxed && i == len(blocks)-1 {
			next = 0
		}
		if b.close && block.Kind == markup.ListItem {
			if next = 0; i > 0 && blocks[i-1].Kind == markup.ListItem {
				over = 0
			}
		}
		row := b.block(block, depth, edited && i == len(blocks)-1)
		if room := max(over, under); room > 0 {
			row = widget.Padding(row, room, 0, 0, 0)
		}
		under = next
		rows = append(rows, row)
	}
	// The note sits at the end of the last paragraph, or on a line of its
	// own after a block that is not text.
	if edited && (len(blocks) == 0 || !isText(blocks[len(blocks)-1])) {
		rows = append(rows, widget.Padding(widget.RichText(b.editedSpan()), under, 0, 0, 0))
		under = 0
	}
	switch {
	case len(rows) == 0:
		return ggui.Empty()
	case len(rows) == 1 && under == 0:
		return rows[0]
	}
	return widget.Padding(widget.Column(rows...).Stretch(), 0, 0, under, 0)
}

func isText(b markup.Block) bool {
	return b.Kind == markup.Paragraph || b.Kind == markup.Heading || b.Kind == markup.Subtext
}

func (b *bodyBuilder) editedSpan() widget.TextSpan {
	if b.m == nil {
		return widget.Span(" (edited)").Size(10).Color(stampColor)
	}
	return widget.WidgetSpan(widget.Padding(editedMark(b.m, b.msg), 0, 0, 0, 3)).Alt(" (edited)")
}

// lineSpace is the height of a line of text for its size, as Discord has
// it: that of what is said, and that of small print, which stands closer
// in a card.
const lineSpace = 1.375

// block draws one block. depth is how many quotes or cards it is inside.
func (b *bodyBuilder) block(block markup.Block, depth int, edited bool) ggui.Widget {
	switch block.Kind {
	case markup.Heading:
		size := []float64{1.5, 1.25, 1}[block.Level-1] * b.m.shape.FontSize
		return b.text(block.Inlines, inlineStyle{weight: ggui.WeightSemibold, size: size, color: strongColor}, edited)
	case markup.Subtext:
		// It is as large in a card, where the rest is no larger.
		size := b.m.shape.FontSize * 0.875
		if b.boxed {
			size = b.m.shape.FontSize * 0.75
		}
		return b.text(block.Inlines, inlineStyle{size: size, color: subtleColor}, edited)
	case markup.Code:
		return narrowed(codeBlock(block), true, func(room float64) float64 {
			if b.m.width == 0 {
				return room * blockShare
			}
			return min(room*blockShare, b.m.width*codeShare)
		})
	case markup.Quote:
		quoted := *b
		quoted.ink = subtleColor
		content := quoted.blocks(block.Children, depth+1, false)
		b.spoilers = quoted.spoilers
		// The bar is as tall as the quote, and that as wide as its words.
		return narrowed(widget.Stack(widget.Padding(widget.Styled(content).Color(subtleColor), 0, 8, 0, 16)).
			Over(widget.Row(widget.EmptyBox().Width(4).Radius(4).Fill(quoteBar)).Stretch()), false, func(room float64) float64 { return room * blockShare })
	case markup.ListItem:
		return b.listItem(block, edited)
	}
	style := inlineStyle{}
	if n := jumboCount(block.Inlines); n > 0 && n <= jumboLimit && depth == 0 {
		style.size = jumboEmojiSize
	}
	return b.text(block.Inlines, style, edited)
}

// textSize is the size of the text the builder writes.
func (b *bodyBuilder) textSize() float64 {
	if b.size > 0 {
		return b.size
	}
	return b.m.shape.FontSize
}

// lineSpace is the height of a line of that text for its size.
func (b *bodyBuilder) lineSpace() float64 {
	if b.size > 0 && !b.boxed {
		return cardLineSpace
	}
	return lineSpace
}

// listItem is an item of a list: its mark, which hangs in the room before
// its words, and those. The mark is a disc, a ring or a square by how deep
// the item is.
func (b *bodyBuilder) listItem(block markup.Block, edited bool) ggui.Widget {
	const step = 16
	size := b.textSize()
	line := size * lineSpace
	var ink color.Color = theme.Fg
	if b.ink != nil {
		ink = b.ink
	}
	var mark ggui.Widget
	room := float64(step)
	switch {
	case block.Ordered:
		number := strconv.Itoa(block.Number) + "."
		// A long number needs more room.
		room = max(room, float64(len(number))*size*0.56)
		mark = widget.Align(widget.Padding(widget.Text(number).Size(size).Color(ink).NoWrap(), 0, size/4, 0, 0)).Right()
	default:
		dot := widget.EmptyBox().Size(5, 5)
		switch block.Level {
		case 0:
			dot = dot.Radius(2.5).Fill(ink)
		case 1:
			dot = dot.Radius(2.5).Border(1, ink)
		default:
			dot = dot.Fill(ink)
		}
		mark = widget.Align(widget.Padding(dot, line/2-1.5, 0, 0, 0)).Left().Top()
	}
	return widget.Padding(widget.Stack(widget.Padding(b.text(block.Inlines, inlineStyle{}, edited), 0, 0, 0, room)).
		Over(widget.Align(widget.Box(mark).Width(room).Height(line)).Top().Left()), 0, 0, 0, step*float64(block.Level))
}

// jumboCount is how many emoji a paragraph holds, or 0 if it holds
// anything else but the spaces between them.
func jumboCount(nodes []markup.Inline) int {
	n := 0
	for _, node := range nodes {
		switch node.Kind {
		case markup.Emoji:
			n++
		case markup.Text:
			for _, p := range emoji.Split(node.Text) {
				switch {
				case p.Emoji:
					n++
				case !isBlank(p.Text):
					return 0
				}
			}
		default:
			return 0
		}
	}
	return n
}

// line draws inline nodes as one line, which ends where its room does.
func (b *bodyBuilder) line(nodes []markup.Inline) ggui.Widget {
	// What is covered stays so there: a tap is for the line.
	b.spoilers = &spoilers{all: b.m != nil && b.m.shape.OpenSpoilers}
	shown, at := map[int]bool{}, 0
	spans := b.spans(nil, nodes, inlineStyle{}, shown, &at)
	if !b.msg.Edited.IsZero() {
		spans = append(spans, widget.Span(" (edited)").Size(10).Color(stampColor))
	}
	rich := widget.RichText(spans...).Size(b.size).LineHeight(b.lineSpace()).NoWrap().Ellipsis()
	if b.ink != nil {
		return rich.Color(b.ink)
	}
	return rich
}

// text draws inline nodes as one paragraph.
func (b *bodyBuilder) text(nodes []markup.Inline, style inlineStyle, edited bool) ggui.Widget {
	count := countSpoilers(nodes)
	lead := b.lead
	b.lead = nil
	first := 0
	if count > 0 {
		if b.spoilers == nil {
			b.spoilers = &spoilers{
				all:   b.m != nil && b.m.shape.OpenSpoilers,
				shown: ggui.State(map[int]bool{}).WithEqual(func(a, b map[int]bool) bool { return false }),
			}
		}
		first = b.spoilers.count
		b.spoilers.count += count
	}
	build := func(shown map[int]bool) []widget.TextSpan {
		var spans []widget.TextSpan
		if lead != nil {
			spans = append(spans, widget.WidgetSpan(lead))
		}
		at := first
		spans = b.spans(spans, nodes, style, shown, &at)
		if edited {
			spans = append(spans, b.editedSpan())
		}
		return spans
	}
	spans := build(nil)
	rich := widget.RichText(spans...)
	if !b.pressed {
		rich = rich.Selectable()
	}
	if b.ink != nil {
		rich = rich.Color(b.ink)
	}
	switch {
	case style.size == jumboEmojiSize:
	case style.size > 0:
		rich = rich.Size(style.size).LineHeight(lineSpace)
	case b.size > 0:
		// The text of a card.
		rich = rich.Size(b.size).LineHeight(b.lineSpace())
	}
	if count > 0 {
		// The spans are made again when a spoiler is shown. What is mounted
		// in them, as the chip of a mention is, goes with the message: made
		// in a Derived it would belong to nothing, and stay with all that
		// is around it until the window closes.
		scope := ggui.CurrentScope()
		rich.BindSpans(ggui.Map(b.spoilers.shown, func(shown map[int]bool) (spans []widget.TextSpan) {
			scope.Run(func() { spans = build(shown) })
			return spans
		}))
	}
	return rich
}

// spoilers are the spoilers of a message, numbered from its beginning.
type spoilers struct {
	// all is whether they are all to be seen, and shown the ones that were
	// tapped, or nil where a tap does not uncover them.
	all   bool
	shown *ggui.StateValue[map[int]bool]
	count int
}

// show uncovers the spoiler numbered i.
func (s *spoilers) show(i int) {
	ggui.RunAction(func(u ggui.UI) {
		now := maps.Clone(u.Peek(s.shown))
		now[i] = true
		u.Set(s.shown, now)
	})
}

func countSpoilers(nodes []markup.Inline) int {
	n := 0
	for _, x := range nodes {
		n += countSpoilers(x.Children)
		if x.Kind == markup.Spoiler {
			n++
		}
	}
	return n
}

// open are the spans of nodes with nothing in them hidden.
func (b *bodyBuilder) open(nodes []markup.Inline) []widget.TextSpan {
	b.spoilers = &spoilers{all: true}
	at := 0
	return b.spans(nil, nodes, inlineStyle{}, nil, &at)
}

// spans appends the spans of nodes, drawn in style, to out. shown are the
// spoilers to be seen, and at the number of the next one.
func (b *bodyBuilder) spans(out []widget.TextSpan, nodes []markup.Inline, style inlineStyle, shown map[int]bool, at *int) []widget.TextSpan {
	for _, n := range nodes {
		switch n.Kind {
		case markup.Text:
			for i, piece := range b.marked(n.Text) {
				switch {
				case piece == "":
				case i%2 == 1 && !style.hidden:
					out = append(out, b.styled(piece, style).Background(markFill).Radius(3))
				default:
					out = b.words(out, piece, style)
				}
			}
		case markup.Bold, markup.Italic, markup.Underline, markup.Strike, markup.Spoiler, markup.Link:
			if n.Kind == markup.Link {
				// The address of a message or a channel of Discord's is a way
				// there, said by the channel's name as Discord says it.
				if guild, channel, message, ok := discordLink(n.URL); ok && markup.Plain(n.Children, func(markup.Inline) string { return "" }) == n.URL {
					out = append(out, b.place(guild, channel, message, style))
					continue
				}
			}
			inner := style
			switch n.Kind {
			case markup.Bold:
				inner.bold = true
			case markup.Italic:
				inner.italic = true
			case markup.Underline:
				inner.underline = true
			case markup.Strike:
				inner.strike = true
			case markup.Spoiler:
				inner.spoiler = true
				own := *at
				*at++
				if !b.spoilers.all && !shown[own] && !inner.hidden {
					inner.hidden = true
					if b.spoilers.shown != nil {
						inner.reveal = func() { b.spoilers.show(own) }
					}
				}
			case markup.Link:
				inner.link = n.URL
				inner.masked = markup.Plain(n.Children, func(markup.Inline) string { return "" }) != n.URL
			}
			out = b.spans(out, n.Children, inner, shown, at)
		case markup.CodeSpan:
			size := b.textSize()
			if style.size > 0 {
				size = style.size
			}
			size *= 0.85
			sp := b.styled(n.Text, style).Font(ggui.DefaultMonoFont()).Size(size).Pad(size*0.2+1, 1).Radius(4)
			if !style.hidden {
				sp = sp.Background(codeFill).Border(1, codeLine)
			}
			if b.size > 0 {
				// Its frame reaches a little past the line it is in.
				sp = sp.Style(ggui.TextStyle{LineHeight: (b.size*b.lineSpace() + 1) / size})
			}
			out = append(out, sp)
		case markup.UserMention:
			out = append(out, b.person(n, style))
		case markup.RoleMention:
			out = append(out, b.mention(n, backend.MentionRole, "@", "unknown-role", style))
		case markup.ChannelMention:
			id := backend.ID(n.ID)
			name, known := b.msg.MentionName(backend.MentionChannel, id)
			if !known {
				name = "unknown"
			}
			out = append(out, b.channelChip(channelChip{id: id, name: name, unknown: !known}, style))
		case markup.CommandMention:
			out = append(out, b.command(n.Text, style))
		case markup.Everyone:
			out = append(out, mentionChip(b.styled(n.Text, style), style))
		case markup.Emoji:
			if style.hidden {
				out = append(out, b.styled("\u2003", style))
				continue
			}
			out = append(out, b.emoji(n, style))
		case markup.Timestamp:
			out = append(out, b.moment(time.Unix(int64(n.ID), 0), n.Format, style))
		}
	}
	return out
}

// moment is a time named in a message, in the words of the reader's clock,
// which tells the whole of it under the pointer.
func (b *bodyBuilder) moment(at time.Time, format string, style inlineStyle) widget.TextSpan {
	text := formatTimestamp(at, format, b.m.Now(), b.m.shape.clock())
	if style.hidden {
		return b.styled(text, style).Pad(2, 0).Radius(3)
	}
	size := b.textSize()
	if style.size > 0 {
		size = style.size
	}
	words := widget.Text(text).Size(size).LineHeight(lineSpace).NoWrap()
	if style.bold {
		words = words.Weight(ggui.WeightBold)
	}
	if style.italic {
		words = words.Italic()
	}
	if style.color != nil {
		words = words.Color(style.color)
	}
	return widget.WidgetSpan(b.m.dated(widget.Box(words).Pad(0, 2).Radius(3).Fill(timeFill), at)).Alt(text)
}

// words appends text, drawn in style, with its emoji as pictures.
func (b *bodyBuilder) words(out []widget.TextSpan, text string, style inlineStyle) []widget.TextSpan {
	for _, p := range emoji.Split(text) {
		switch {
		case !p.Emoji:
			// What asks for a picture has none to ask for here.
			out = append(out, b.styled(strings.ReplaceAll(p.Text, "\uFE0F", ""), style))
		case style.hidden:
			out = append(out, b.styled("\u2003", style))
		default:
			out = append(out, widget.WidgetSpan(livelyEmoji(b.m, backend.Emoji{Name: p.Text}, glyphPicture(p.Text, b.emojiSize(style)))).Alt(p.Text))
		}
	}
	return out
}

// emojiSize is the size of an emoji among text of a style: as tall as its
// line, and in a card a little less.
func (b *bodyBuilder) emojiSize(style inlineStyle) float64 {
	switch {
	case style.size == jumboEmojiSize:
		return jumboEmojiSize
	case style.size > 0:
		return style.size * lineSpace
	case b.size > 0:
		return b.size * b.lineSpace()
	}
	return b.m.shape.FontSize * lineSpace
}

// glyphPicture is an emoji of Unicode drawn as a picture of size points a
// side, whatever room the font's glyph would take.
func glyphPicture(glyph string, size float64) ggui.Widget {
	// The sign asks for the picture of one that is a letter too.
	if !strings.ContainsRune(glyph, '\uFE0F') && utf8.RuneCountInString(glyph) == 1 {
		glyph += "\uFE0F"
	}
	// In a stack it has no baseline: it fills its line as a custom emoji
	// does.
	return widget.Stack(widget.Box(widget.Center(widget.Text(glyph).Size(size*0.82).LineHeight(1).NoWrap())).Size(size, size))
}

// styled is a span of text drawn in style.
func (b *bodyBuilder) styled(text string, style inlineStyle) widget.TextSpan {
	sp := widget.Span(text)
	switch {
	case style.bold:
		sp = sp.Weight(ggui.WeightBold)
	case style.weight != 0:
		sp = sp.Weight(style.weight)
	}
	if style.italic {
		sp = sp.Italic()
	}
	if style.underline {
		sp = sp.Underline()
	}
	if style.strike {
		sp = sp.Strike()
	}
	if style.size > 0 {
		sp = sp.Size(style.size)
	}
	if style.color != nil {
		sp = sp.Color(style.color)
	}
	// In a card that is pressed as a whole a link is like the rest.
	if style.link != "" && (!b.pressed || b.ink == nil) {
		url := style.link
		sp = sp.Color(linkColor).OnTap(func() {
			if b.m != nil && style.masked {
				b.m.port.Post(func(u ggui.UI) { b.m.follow(u, url) })
				return
			}
			openURL(url)
		})
		if b.m != nil && b.m.shape.UnderlineLinks {
			sp = sp.Underline()
		}
	}
	if style.hidden {
		// Hidden: the text is drawn in the color of its own background,
		// and a tap shows it.
		sp = sp.Color(spoilerColor).Background(spoilerColor).Radius(4)
		if style.reveal != nil {
			sp = sp.Name("Spoiler").OnTap(style.reveal)
		}
	} else if style.spoiler {
		sp = sp.Background(veil(0.12)).Radius(4)
	}
	return sp
}

// mention is the name a mention token stands for, as a chip.
func (b *bodyBuilder) mention(n markup.Inline, kind backend.MentionKind, sigil, unknown string, style inlineStyle) widget.TextSpan {
	name, ok := b.msg.MentionName(kind, backend.ID(n.ID))
	if !ok {
		name = unknown
	}
	return mentionChip(b.styled(sigil+name, style), style)
}

// command is the mention of a command, which a tap writes in the composer.
func (b *bodyBuilder) command(name string, style inlineStyle) widget.TextSpan {
	if style.hidden || b.m == nil {
		return mentionChip(b.styled("/"+name, style), style)
	}
	m, size := b.m, b.textSize()
	if style.size > 0 {
		size = style.size
	}
	return widget.WidgetSpan(widget.Pointer(mentionBox(func(ink color.Color) ggui.Widget {
		return widget.Text("/" + name).Size(size).LineHeight(lineSpace).Weight(ggui.WeightMedium).Color(ink).NoWrap()
	})).Cursor(ggui.CursorShapePointer).OnTap(func(u ggui.UI) {
		u.Set(m.Draft, "/"+name+" ")
		m.loadCommands(u)
		m.composer.Focus()
	})).Alt("/" + name)
}

// person is the mention of an account: its chip, which opens the small
// card of the account as its name over a message does.
func (b *bodyBuilder) person(n markup.Inline, style inlineStyle) widget.TextSpan {
	name, ok := b.msg.MentionName(backend.MentionUser, backend.ID(n.ID))
	if !ok && b.size > 0 && !b.boxed {
		// Discord does not say who is meant in a card, and does not ask.
		return mentionChip(b.styled("<@"+backend.ID(n.ID).String()+">", style), style)
	}
	if !ok || style.hidden || b.m == nil {
		return b.mention(n, backend.MentionUser, "@", "unknown-user", style)
	}
	size := b.textSize()
	if style.size > 0 {
		size = style.size
	}
	chip := mentionBox(func(ink color.Color) ggui.Widget {
		return widget.Text("@" + name).Size(size).LineHeight(lineSpace).Weight(ggui.WeightMedium).Color(ink).NoWrap()
	})
	who := backend.User{ID: backend.ID(n.ID), Name: name}
	return widget.WidgetSpan(profilePopup(b.m, who, widget.PopupRight, func(open ggui.Action) ggui.Widget {
		return widget.Pointer(chip).Cursor(ggui.CursorShapePointer).OnTap(open)
	})).Alt("@" + name)
}

var discordLinkPattern = regexp.MustCompile(`^https://(?:ptb\.|canary\.)?discord(?:app)?\.com/channels/(\d{1,20})/(\d{1,20})(?:/(\d{1,20}))?/?$`)

// discordLink reads the address of a channel of a server, or of a message
// in one.
func discordLink(url string) (guild, channel, message backend.ID, ok bool) {
	m := discordLinkPattern.FindStringSubmatch(url)
	if m == nil {
		return 0, 0, 0, false
	}
	id := func(s string) backend.ID {
		n, _ := strconv.ParseUint(s, 10, 64)
		return backend.ID(n)
	}
	return id(m[1]), id(m[2]), id(m[3]), true
}

// place is the chip that stands for the address of a channel or of a
// message in one, and goes there.
func (b *bodyBuilder) place(guild, channel, message backend.ID, style inlineStyle) widget.TextSpan {
	return b.channelChip(channelChip{guild: guild, id: channel, message: message, name: b.m.channelName(channel)}, style)
}

// channelChip is what the chip of a channel names. message is a message in
// it, or 0 for the channel itself, and unknown a channel that is not to be
// seen.
type channelChip struct {
	guild, id, message backend.ID
	name               string
	unknown            bool
}

// channelChip is the chip of a channel: the mark of its kind and its name,
// and for a message in it an arrow and the mark of a message. A tap goes
// there.
func (b *bodyBuilder) channelChip(c channelChip, style inlineStyle) widget.TextSpan {
	name := "#" + c.name
	if style.hidden || b.m == nil {
		return mentionChip(b.styled(name, style), style)
	}
	m, size := b.m, b.textSize()
	if style.size > 0 {
		size = style.size
	}
	kind := ggui.Map(m.Channels, func(list []backend.Channel) backend.ChannelKind {
		if i := slices.IndexFunc(list, func(ch backend.Channel) bool { return ch.ID == c.id }); i >= 0 {
			return list[i].Kind
		}
		return backend.KindText
	})
	look := func(ink color.Color) ggui.Widget {
		words := widget.Text(c.name).Size(size).LineHeight(lineSpace).Weight(ggui.WeightMedium).Color(ink).NoWrap()
		if c.unknown {
			words = words.Italic()
		}
		parts := []ggui.Widget{
			widget.Padding(ggui.View(kind, func(k backend.ChannelKind) ggui.Widget {
				return widget.Styled(channelMark(k, size)).Color(ink)
			}), 0, size/4, 0, 0),
			words,
		}
		if c.message.Valid() {
			parts = append(parts,
				widget.Padding(lucide.ChevronRight.Icon().Size(size*0.75).Color(ink), 0, 1, 0, 3),
				widget.Padding(lucide.MessageCircle.Icon().Size(size).Color(ink), 0, size/4, 0, 0),
			)
		}
		return widget.Row(parts...).Align(widget.AlignCenter)
	}
	if c.unknown {
		return widget.WidgetSpan(widget.Box(look(mentionColor)).Pad(0, 2).Radius(3).Fill(mentionFill)).Alt(name)
	}
	return widget.WidgetSpan(widget.Pointer(mentionBox(look)).Cursor(ggui.CursorShapePointer).OnTap(func(u ggui.UI) {
		m.port.Post(func(u ggui.UI) { m.goTo(u, c.guild, c.id, c.message) })
	})).Alt(name)
}

// goTo shows a channel, and a message in it if one is named. guild is the
// channel's server, or 0 for the shown one.
func (m *Model) goTo(u ggui.UI, guild, channel, message backend.ID) {
	if guild.Valid() && u.Peek(m.Guild) != guild {
		m.SelectGuild(u, guild)
		m.port.Post(func(u ggui.UI) { m.OpenMessage(u, backend.Message{ID: message, ChannelID: channel}) })
		return
	}
	m.OpenMessage(u, backend.Message{ID: message, ChannelID: channel})
}

// mentionBox is the chip of a mention that can be tapped, which fills with
// Discord's color under the pointer. look draws what is in it with an ink.
func mentionBox(look func(ink color.Color) ggui.Widget) ggui.Widget {
	hover := ggui.State(false)
	return widget.Within(ggui.View(hover, func(over bool) ggui.Widget {
		fill, ink := color.Color(mentionFill), color.Color(mentionColor)
		if over {
			fill, ink = blurple, color.White
		}
		return widget.Box(look(ink)).Pad(0, 2).Radius(3).Fill(fill)
	})).OnHover(func(over bool) { ggui.RunAction(ggui.SetTo(hover, over)) })
}

func mentionChip(sp widget.TextSpan, style inlineStyle) widget.TextSpan {
	if style.hidden {
		return sp
	}
	return sp.Color(mentionColor).Background(mentionFill).Radius(3).Pad(2, 0).Weight(ggui.WeightMedium)
}

// emoji is a custom emoji, set in the line as a picture. Copied, it reads
// as its name.
func (b *bodyBuilder) emoji(n markup.Inline, style inlineStyle) widget.TextSpan {
	size := b.emojiSize(style)
	name := ":" + n.Text + ":"
	img := widget.AsyncImage(emojiURL(backend.ID(n.ID), n.Animated)).Loader(loadImage).
		Size(size, size).Fit(ggui.FitContain).Alt(name).
		Placeholder(widget.EmptyBox().Size(size, size)).
		Fallback(widget.Text(name).LineHeight(lineSpace).NoWrap())
	return widget.WidgetSpan(livelyEmoji(b.m, backend.Emoji{ID: backend.ID(n.ID), Name: n.Text, Animated: n.Animated}, img)).Alt(name)
}

// emojiURL is where Discord's CDN serves a custom emoji.
func emojiURL(id backend.ID, animated bool) string {
	format := ".png"
	if animated && moves().Emoji {
		format = ".gif"
	}
	return "https://cdn.discordapp.com/emojis/" + id.String() + format + "?size=96"
}

// codeLanguages are the languages code is colored in.
var codeLanguages = sync.OnceValue(treesitter.Registry)

// codeLanguage is the language a code block names after its fence, if it
// is one the client colors.
func codeLanguage(name string) (syntax.Language, bool) {
	name = strings.ToLower(strings.TrimSpace(name))
	if name == "" {
		return nil, false
	}
	return codeLanguages().Resolve(syntax.DocumentSpec{Language: name})
}

// formatTimestamp writes a <t:...> token's moment in the style its letter
// asks for, as Discord does.
//
// clock is the layout of a time of day: "3:04 PM" or "15:04".
func formatTimestamp(t time.Time, format string, now time.Time, clock string) string {
	t = t.Local()
	switch format {
	case "t":
		return t.Format(clock)
	case "T":
		return t.Format(strings.Replace(clock, "04", "04:05", 1))
	case "d":
		return t.Format("1/2/06")
	case "D":
		return t.Format("January 2, 2006")
	case "F":
		return t.Format("Monday, January 2, 2006 at " + clock)
	case "R":
		return relativeTime(t, now)
	}
	return t.Format("January 2, 2006 at " + clock)
}

// relativeTime says how far t is from now in Discord's words: "5 minutes
// ago", "in a day".
func relativeTime(t, now time.Time) string {
	d := t.Sub(now)
	past := d < 0
	if past {
		d = -d
	}
	in := func(unit time.Duration) int { return int((d + unit/2) / unit) }
	const day = 24 * time.Hour
	var far string
	switch {
	case d < 45*time.Second:
		far = "a few seconds"
	case d < 90*time.Second:
		far = "a minute"
	case in(time.Minute) < 45:
		far = countOf(in(time.Minute), "minute")
	case d < 90*time.Minute:
		far = "an hour"
	case in(time.Hour) < 22:
		far = countOf(in(time.Hour), "hour")
	case d < 36*time.Hour:
		far = "a day"
	case in(day) < 26:
		far = countOf(in(day), "day")
	case in(day) < 46:
		far = "a month"
	case in(day) < 320:
		far = countOf(in(day*365/12), "month")
	case in(day) < 548:
		far = "a year"
	default:
		far = countOf(in(day*365), "year")
	}
	if past {
		return far + " ago"
	}
	return "in " + far
}
