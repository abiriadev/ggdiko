package app

import (
	"sync"

	"fmt"
	"github.com/ggstaxx/ggcode"
	"github.com/ggstaxx/ggcode/syntax"
	"github.com/ggstaxx/ggcode/treesitter"
	"image/color"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/platform"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/markup"
)

const (
	emojiSize = 22
	// jumboEmojiSize is the size of emoji in a message of nothing else.
	jumboEmojiSize = 48
	// jumboLimit is how many emoji a message of nothing else may hold and
	// still show them large.
	jumboLimit = 27
)

// inlineStyle is what the spans around a piece of text make of it.
type inlineStyle struct {
	bold, italic, underline, strike, spoiler bool
	link                                     string
	size                                     float64
	color                                    color.Color
}

// bodyBuilder turns one message's content into widgets.
type bodyBuilder struct {
	m   *Model
	msg backend.Message
	// revealed is whether the message's spoilers are shown; it is made
	// for the first paragraph that holds one.
	revealed *ggui.StateValue[bool]
	// marks are words to pick out in the text, in lower case: those a
	// search looked for.
	marks []string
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
	b := &bodyBuilder{m: m, msg: msg, marks: marks}
	blocks := markup.Parse(msg.Content)
	edited := !msg.Edited.IsZero()

	widgets := make([]ggui.Widget, 0, len(blocks)+1)
	for i, block := range blocks {
		last := i == len(blocks)-1
		widgets = append(widgets, b.block(block, 0, edited && last))
	}
	// The note sits at the end of the last paragraph, or on a line of its
	// own after a block that is not text.
	if edited && (len(blocks) == 0 || !isText(blocks[len(blocks)-1])) {
		widgets = append(widgets, widget.RichText(editedSpan()))
	}
	switch len(widgets) {
	case 0:
		return ggui.Empty()
	case 1:
		return widgets[0]
	}
	return widget.Column(widgets...).Gap(4).Stretch()
}

// markupBlocks draws src, formatted, as one widget for each block.
func markupBlocks(b *bodyBuilder, src string) []ggui.Widget {
	blocks := markup.Parse(src)
	widgets := make([]ggui.Widget, len(blocks))
	for i, block := range blocks {
		// Inside a card nothing is drawn large: depth 1.
		widgets[i] = b.block(block, 1, false)
	}
	if len(widgets) == 0 {
		return []ggui.Widget{ggui.Empty()}
	}
	return widgets
}

func isText(b markup.Block) bool {
	return b.Kind == markup.Paragraph || b.Kind == markup.Heading || b.Kind == markup.Subtext
}

func editedSpan() widget.TextSpan {
	return widget.Span(" (edited)").Size(11).Color(theme.MutedFg)
}

// block draws one block. depth is how many quotes it is inside.
func (b *bodyBuilder) block(block markup.Block, depth int, edited bool) ggui.Widget {
	switch block.Kind {
	case markup.Heading:
		size := []float64{24, 20, 16}[block.Level-1]
		return b.text(block.Inlines, inlineStyle{bold: true, size: size}, edited)
	case markup.Subtext:
		return b.text(block.Inlines, inlineStyle{size: 12, color: theme.MutedFg}, edited)
	case markup.Code:
		return codeBlock(block)
	case markup.Quote:
		children := make([]ggui.Widget, len(block.Children))
		for i, child := range block.Children {
			children[i] = b.block(child, depth+1, false)
		}
		// The bar is as tall as the quote: the row stretches it.
		return widget.Row(
			widget.EmptyBox().Width(4).Radius(2).Fill(theme.Border),
			widget.Expanded(widget.Column(children...).Gap(4).Stretch()),
		).Gap(12).Stretch()
	case markup.ListItem:
		mark := "\u2022"
		if block.Ordered {
			mark = strconv.Itoa(block.Number) + "."
		}
		return widget.Padding(widget.Row(
			widget.Text(mark).Color(theme.MutedFg),
			widget.Expanded(b.text(block.Inlines, inlineStyle{}, edited)),
		).Gap(8).Align(widget.AlignStart), 0, 0, 0, 8+16*float64(block.Level))
	}
	style := inlineStyle{}
	if n := jumboCount(block.Inlines); n > 0 && n <= jumboLimit && depth == 0 {
		style.size = jumboEmojiSize
	}
	return b.text(block.Inlines, style, edited)
}

// jumboCount is how many custom emoji a paragraph holds, or 0 if it holds
// anything else but the spaces between them.
func jumboCount(nodes []markup.Inline) int {
	n := 0
	for _, node := range nodes {
		switch {
		case node.Kind == markup.Emoji:
			n++
		case node.Kind == markup.Text && isBlank(node.Text):
		default:
			return 0
		}
	}
	return n
}

// text draws inline nodes as one paragraph.
func (b *bodyBuilder) text(nodes []markup.Inline, style inlineStyle, edited bool) ggui.Widget {
	spoilers := containsSpoiler(nodes)
	if spoilers && b.revealed == nil {
		b.revealed = ggui.State(b.m != nil && b.m.shape.OpenSpoilers)
	}
	build := func(revealed bool) []widget.TextSpan {
		spans := b.spans(nil, nodes, style, revealed)
		if edited {
			spans = append(spans, editedSpan())
		}
		return spans
	}
	spans := build(spoilers && b.m != nil && b.m.shape.OpenSpoilers)
	rich := widget.RichText(spans...).Selectable()
	if style.size > 0 && style.size != jumboEmojiSize {
		rich = rich.Size(style.size)
	}
	if spoilers {
		// The spans are made again when the spoilers are shown.
		rich.BindSpans(ggui.Map(b.revealed, build))
	}
	return rich
}

func containsSpoiler(nodes []markup.Inline) bool {
	for _, n := range nodes {
		if n.Kind == markup.Spoiler || containsSpoiler(n.Children) {
			return true
		}
	}
	return false
}

// spans appends the spans of nodes, drawn in style, to out.
func (b *bodyBuilder) spans(out []widget.TextSpan, nodes []markup.Inline, style inlineStyle, revealed bool) []widget.TextSpan {
	for _, n := range nodes {
		switch n.Kind {
		case markup.Text:
			for i, piece := range b.marked(n.Text) {
				switch {
				case piece == "":
				case i%2 == 1 && (!style.spoiler || revealed):
					out = append(out, b.styled(piece, style, revealed).Background(markFill).Radius(3))
				default:
					out = append(out, b.styled(piece, style, revealed))
				}
			}
		case markup.Bold, markup.Italic, markup.Underline, markup.Strike, markup.Spoiler, markup.Link:
			if n.Kind == markup.Link {
				// The address of a message or a channel of Discord's is a way
				// there, said by the channel's name as Discord says it.
				if guild, channel, message, ok := discordLink(n.URL); ok && markup.Plain(n.Children, func(markup.Inline) string { return "" }) == n.URL {
					out = append(out, b.place(guild, channel, message, style, revealed))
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
			case markup.Link:
				inner.link = n.URL
			}
			out = b.spans(out, n.Children, inner, revealed)
		case markup.CodeSpan:
			sp := b.styled(n.Text, style, revealed).Font(ggui.DefaultMonoFont()).Pad(4, 0).Radius(4)
			if !style.spoiler || revealed {
				sp = sp.Background(codeFill)
			}
			out = append(out, sp)
		case markup.UserMention:
			out = append(out, b.person(n, style, revealed))
		case markup.RoleMention:
			out = append(out, b.mention(n, backend.MentionRole, "@", "unknown-role", style, revealed))
		case markup.ChannelMention:
			sp := b.mention(n, backend.MentionChannel, "#", "unknown", style, revealed)
			if _, known := b.msg.MentionName(backend.MentionChannel, backend.ID(n.ID)); known {
				sp = b.goes(sp, 0, backend.ID(n.ID), 0)
			}
			out = append(out, sp)
		case markup.CommandMention:
			out = append(out, mentionChip(b.styled("/"+n.Text, style, revealed), style, revealed))
		case markup.Everyone:
			out = append(out, mentionChip(b.styled(n.Text, style, revealed), style, revealed))
		case markup.Emoji:
			out = append(out, b.emoji(n, style))
		case markup.Timestamp:
			sp := b.styled(formatTimestamp(time.Unix(int64(n.ID), 0), n.Format, b.m.Now(), b.m.shape.clock()), style, revealed)
			if !style.spoiler || revealed {
				sp = sp.Background(theme.Secondary)
			}
			out = append(out, sp.Radius(4))
		}
	}
	return out
}

// styled is a span of text drawn in style.
func (b *bodyBuilder) styled(text string, style inlineStyle, revealed bool) widget.TextSpan {
	sp := widget.Span(text)
	if style.bold {
		sp = sp.Weight(ggui.WeightBold)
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
	if style.link != "" {
		url := style.link
		sp = sp.Color(linkColor).OnTap(func() { _ = platform.OpenURL(url) })
		if b.m != nil && b.m.shape.UnderlineLinks {
			sp = sp.Underline()
		}
	}
	if style.spoiler && !revealed {
		// Hidden: the text is drawn in the color of its own background,
		// and a tap shows every spoiler of the message.
		reveal := b.revealed
		sp = sp.Color(spoilerColor).Background(spoilerColor).Radius(4).Name("Spoiler").
			OnTap(func() { ggui.RunAction(ggui.SetTo(reveal, true)) })
	} else if style.spoiler {
		sp = sp.Background(theme.Secondary).Radius(4)
	}
	return sp
}

// mention is the name a mention token stands for, as a chip.
func (b *bodyBuilder) mention(n markup.Inline, kind backend.MentionKind, sigil, unknown string, style inlineStyle, revealed bool) widget.TextSpan {
	name, ok := b.msg.MentionName(kind, backend.ID(n.ID))
	if !ok {
		name = unknown
	}
	return mentionChip(b.styled(sigil+name, style, revealed), style, revealed)
}

// person is the mention of an account: its chip, which opens the small
// card of the account as its name over a message does.
func (b *bodyBuilder) person(n markup.Inline, style inlineStyle, revealed bool) widget.TextSpan {
	name, ok := b.msg.MentionName(backend.MentionUser, backend.ID(n.ID))
	if !ok || (style.spoiler && !revealed) || b.m == nil {
		return b.mention(n, backend.MentionUser, "@", "unknown-user", style, revealed)
	}
	size := b.m.shape.FontSize
	if style.size > 0 {
		size = style.size
	}
	chip := widget.Box(widget.Text("@"+name).Size(size).Weight(ggui.WeightMedium).Color(mentionColor).NoWrap()).
		Pad(0, 2).Radius(4).Fill(mentionFill)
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
func (b *bodyBuilder) place(guild, channel, message backend.ID, style inlineStyle, revealed bool) widget.TextSpan {
	name := "#" + b.m.channelName(channel)
	if !message.Valid() || (style.spoiler && !revealed) {
		return b.goes(mentionChip(b.styled(name, style, revealed), style, revealed), guild, channel, message)
	}
	// A message's is the channel, an arrow, and the mark of a message.
	m, size := b.m, b.m.shape.FontSize
	chip := widget.Box(widget.Row(
		widget.Text(name).Size(size).Weight(ggui.WeightMedium).Color(mentionColor).NoWrap(),
		lucide.ChevronRight.Icon().Size(size-4).Color(mentionColor),
		lucide.MessageCircle.Icon().Size(size-2).Color(mentionColor),
	).Gap(2).Align(widget.AlignCenter)).Pad(0, 2).Radius(4).Fill(mentionFill)
	return widget.WidgetSpan(widget.Pointer(chip).Cursor(ggui.CursorShapePointer).OnTap(func(u ggui.UI) {
		m.port.Post(func(u ggui.UI) { m.goTo(u, guild, channel, message) })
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

// goes makes a tap on a span show a channel, and a message in it if one
// is named. guild is the channel's server, or 0 for the shown one.
func (b *bodyBuilder) goes(sp widget.TextSpan, guild, channel, message backend.ID) widget.TextSpan {
	m := b.m
	return sp.OnTap(func() {
		m.port.Post(func(u ggui.UI) { m.goTo(u, guild, channel, message) })
	})
}

func mentionChip(sp widget.TextSpan, style inlineStyle, revealed bool) widget.TextSpan {
	if style.spoiler && !revealed {
		return sp
	}
	return sp.Color(mentionColor).Background(mentionFill).Radius(4).Pad(2, 0).Weight(ggui.WeightMedium)
}

// emoji is a custom emoji, set in the line as a picture. Copied, it reads
// as its name.
func (b *bodyBuilder) emoji(n markup.Inline, style inlineStyle) widget.TextSpan {
	size := float64(emojiSize)
	if style.size == jumboEmojiSize {
		size = jumboEmojiSize
	}
	name := ":" + n.Text + ":"
	img := widget.AsyncImage(emojiURL(backend.ID(n.ID), n.Animated)).Loader(loadImage).
		Size(size, size).Fit(ggui.FitContain).Alt(name).
		Placeholder(widget.EmptyBox().Size(size, size)).
		Fallback(widget.Text(name).Color(theme.MutedFg).NoWrap())
	return widget.WidgetSpan(img).Alt(name)
}

// emojiURL is where Discord's CDN serves a custom emoji.
func emojiURL(id backend.ID, animated bool) string {
	format := ".png"
	if animated && moves().Emoji {
		format = ".gif"
	}
	return "https://cdn.discordapp.com/emojis/" + id.String() + format + "?size=96"
}

// codeBlock draws a fenced block: its code in the monospaced font on a
// surface of its own, scrolling sideways rather than wrapping. Code in a
// language the block names and the client knows is colored by what its
// parts are.
func codeBlock(block markup.Block) ggui.Widget {
	// A tab has no glyph: it is drawn as the four spaces it usually
	// stands for.
	text := strings.ReplaceAll(block.Text, "\t", "    ")
	framed := func(code ggui.Widget) ggui.Widget {
		return widget.Box(widget.Scroll(code).Horizontal()).Pad(8, 12).Radius(6).
			Fill(codeFill).Border(1, theme.Border)
	}
	lang, ok := codeLanguage(block.Lang)
	if !ok || text == "" {
		return framed(widget.Text(text).Font(ggui.DefaultMonoFont()).Size(13).NoWrap().Selectable())
	}
	return ggui.Component(func(b ggui.Build) ggui.Widget {
		// A short block is read at once, a long one off the window's
		// thread; either way it is plain until it is read.
		live := ggcode.NewLive(b.Port(), ggcode.LiveOptions{SyncBudget: 20 * time.Millisecond})
		b.OnCleanup(live.Close)
		live.SetLanguage(lang)
		live.SetText(syntax.String(text))
		spans := ggui.Derived(func(r ggui.Read) []widget.TextSpan {
			_ = r.Get(live.Revision())
			if out := ggcode.TextSpans(text, live.Current(), ggcode.ThemePalette(theme.Of(r.Env()))); out != nil {
				return out
			}
			return []widget.TextSpan{widget.Span(text)}
		})
		return framed(widget.RichText().BindSpans(spans).Font(ggui.DefaultMonoFont()).Size(13).NoWrap().Selectable())
	})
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
		return t.Format("2006-01-02")
	case "D":
		return t.Format("January 2, 2006")
	case "F":
		return t.Format("Monday, January 2, 2006 at " + clock)
	case "R":
		return relativeTime(t, now)
	}
	return t.Format("January 2, 2006 at " + clock)
}

// relativeTime says how far t is from now: "5 minutes ago", "in 2 days".
func relativeTime(t, now time.Time) string {
	d := t.Sub(now)
	past := d < 0
	if past {
		d = -d
	}
	var n int
	var unit string
	switch {
	case d < time.Minute:
		n, unit = int(d/time.Second), "second"
	case d < time.Hour:
		n, unit = int(d/time.Minute), "minute"
	case d < 24*time.Hour:
		n, unit = int(d/time.Hour), "hour"
	case d < 30*24*time.Hour:
		n, unit = int(d/(24*time.Hour)), "day"
	case d < 365*24*time.Hour:
		n, unit = int(d/(30*24*time.Hour)), "month"
	default:
		n, unit = int(d/(365*24*time.Hour)), "year"
	}
	if n != 1 {
		unit += "s"
	}
	if past {
		return fmt.Sprintf("%d %s ago", n, unit)
	}
	return fmt.Sprintf("in %d %s", n, unit)
}
