// Package markup reads the text of a Discord message: its flavor of
// Markdown, and the tokens it writes mentions, custom emoji and times as.
// It knows nothing of the UI or of Discord's API: it turns a string into
// blocks of inline nodes.
package markup

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// BlockKind says what a Block is.
type BlockKind int

const (
	// Paragraph is running text. Its line breaks are kept, as "\n" in
	// Text nodes.
	Paragraph BlockKind = iota
	// Heading is a line that began with one to three #.
	Heading
	// Subtext is a line that began with -#: small, dim text.
	Subtext
	// Code is a fenced block; its text is in Text, verbatim.
	Code
	// Quote holds the quoted blocks in Children.
	Quote
	// ListItem is one item of a list.
	ListItem
)

// Block is one block of a message.
type Block struct {
	Kind BlockKind
	// Level is a heading's level (1 to 3), or how deep a list item is
	// nested (0 for the outermost).
	Level int
	// Ordered and Number describe a numbered list item.
	Ordered bool
	Number  int
	// Lang is the language named after a code block's opening fence.
	Lang string
	// Text is a code block's content.
	Text     string
	Inlines  []Inline
	Children []Block
}

// InlineKind says what an Inline is.
type InlineKind int

const (
	Text InlineKind = iota
	Bold
	Italic
	Underline
	Strike
	Spoiler
	// CodeSpan is inline code; its text is in Text, verbatim.
	CodeSpan
	// Link has its address in URL and its words in Children.
	Link
	UserMention
	RoleMention
	ChannelMention
	// CommandMention is a slash command, its name in Text.
	CommandMention
	// Everyone is @everyone or @here, which is in Text.
	Everyone
	// Emoji is a custom emoji: its name in Text, its ID in ID.
	Emoji
	// Timestamp is a moment: Unix seconds in ID, the style letter in
	// Format ("" for the default).
	Timestamp
)

// Inline is a run of text or a token inside a block.
type Inline struct {
	Kind     InlineKind
	Text     string
	URL      string
	ID       uint64
	Format   string
	Animated bool
	Children []Inline
}

// Parse reads a message's content.
func Parse(src string) []Block {
	src = strings.ReplaceAll(src, "\r\n", "\n")
	if strings.TrimSpace(src) == "" {
		return nil
	}
	var blocks []Block
	// Code fences come first: nothing inside one is markup, and one may
	// start in the middle of a line.
	for len(src) > 0 {
		open := strings.Index(src, "```")
		if open < 0 {
			blocks = append(blocks, parseLines(src, false)...)
			break
		}
		end := strings.Index(src[open+3:], "```")
		if end < 0 {
			// An unclosed fence is text.
			blocks = append(blocks, parseLines(src, false)...)
			break
		}
		if open > 0 {
			blocks = append(blocks, parseLines(strings.TrimSuffix(src[:open], "\n"), false)...)
		}
		blocks = append(blocks, codeBlock(src[open+3:open+3+end]))
		// The line that a block of code ends is not over: what follows it
		// begins with an empty line, as in Discord.
		src = src[open+3+end+3:]
	}
	return blocks
}

// codeBlock reads what is between two fences: a language on the first
// line, if that line is one word and more follows, then the code.
func codeBlock(body string) Block {
	b := Block{Kind: Code}
	if nl := strings.IndexByte(body, '\n'); nl >= 0 {
		first := body[:nl]
		if first != "" && !strings.ContainsAny(first, " \t") && isLang(first) {
			b.Lang, body = first, body[nl+1:]
		}
	}
	b.Text = strings.Trim(body, "\n")
	return b
}

func isLang(s string) bool {
	for _, r := range s {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune("+-#._", r) {
			return false
		}
	}
	return true
}

// parseLines reads text that holds no code fence, a line at a time. In a
// quote no other begins: its mark is text there.
func parseLines(src string, inQuote bool) []Block {
	var blocks []Block
	var para []string
	// Empty lines stay where they are, before a block and after it: Discord
	// leaves them their room.
	flush := func() {
		if len(para) == 0 {
			return
		}
		text := strings.Join(para, "\n")
		para = nil
		blocks = append(blocks, Block{Kind: Paragraph, Inlines: ParseInline(text)})
	}
	lines := strings.Split(src, "\n")
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		// A quote, a heading and small print may stand in from the edge.
		in := strings.TrimLeft(line, " ")
		switch {
		case !inQuote && strings.HasPrefix(in, ">>> "):
			// Everything from here on is quoted.
			flush()
			rest := strings.Join(append([]string{in[4:]}, lines[i+1:]...), "\n")
			blocks = append(blocks, Block{Kind: Quote, Children: parseLines(rest, true)})
			return blocks
		case !inQuote && strings.HasPrefix(in, "> "):
			flush()
			quoted := []string{in[2:]}
			for i+1 < len(lines) {
				more, ok := strings.CutPrefix(strings.TrimLeft(lines[i+1], " "), "> ")
				if !ok {
					break
				}
				i++
				quoted = append(quoted, more)
			}
			blocks = append(blocks, Block{Kind: Quote, Children: parseLines(strings.Join(quoted, "\n"), true)})
		case headingLevel(in) > 0:
			flush()
			level := headingLevel(in)
			blocks = append(blocks, Block{Kind: Heading, Level: level, Inlines: ParseInline(strings.TrimSpace(in[level+1:]))})
			// A heading takes the empty line after it.
			if i+1 < len(lines) && strings.TrimSpace(lines[i+1]) == "" {
				i++
			}
		case strings.HasPrefix(in, "-# ") && strings.TrimSpace(in[3:]) != "":
			flush()
			blocks = append(blocks, Block{Kind: Subtext, Inlines: ParseInline(strings.TrimSpace(in[3:]))})
		default:
			if item, ok := listItem(line); ok {
				flush()
				// A line that stands in as far as the item's words goes on
				// with it.
				words := []string{item.Text}
				for i+1 < len(lines) {
					more := strings.TrimLeft(lines[i+1], " ")
					if _, next := listItem(lines[i+1]); next || more == "" || len(lines[i+1])-len(more) < 2*(item.Level+1) {
						break
					}
					i++
					words = append(words, more)
				}
				item.Text, item.Inlines = "", ParseInline(strings.Join(words, "\n"))
				blocks = append(blocks, inList(blocks, item))
				continue
			}
			para = append(para, line)
		}
	}
	flush()
	return blocks
}

// inList is item as the list it stands in has it: a level of a list is
// numbered or not as its first item is, and counts from there.
func inList(before []Block, item Block) Block {
	for i := len(before) - 1; i >= 0 && before[i].Kind == ListItem && before[i].Level >= item.Level; i-- {
		if first := before[i]; first.Level == item.Level {
			item.Ordered, item.Number = first.Ordered, 0
			if first.Ordered {
				item.Number = first.Number + 1
			}
			break
		}
	}
	return item
}

// headingLevel is how many # start a heading line: one to three, followed
// by a space and something to say.
func headingLevel(line string) int {
	n := 0
	for n < len(line) && line[n] == '#' {
		n++
	}
	if n < 1 || n > 3 || len(line) <= n+1 || line[n] != ' ' || strings.TrimSpace(line[n+1:]) == "" {
		return 0
	}
	return n
}

// listItem reads a line as a list item: "- x", "* x" or "1. x", indented
// two spaces for each level it is nested. Its words are in Text.
func listItem(line string) (Block, bool) {
	indent := 0
	for indent < len(line) && line[indent] == ' ' {
		indent++
	}
	rest := line[indent:]
	b := Block{Kind: ListItem, Level: indent / 2}
	switch {
	case strings.HasPrefix(rest, "- "), strings.HasPrefix(rest, "* "):
		rest = rest[2:]
	default:
		digits := 0
		for digits < len(rest) && rest[digits] >= '0' && rest[digits] <= '9' {
			digits++
		}
		if digits == 0 || digits > 9 || !strings.HasPrefix(rest[digits:], ". ") {
			return Block{}, false
		}
		b.Ordered = true
		b.Number, _ = strconv.Atoi(rest[:digits])
		rest = rest[digits+2:]
	}
	if strings.TrimSpace(rest) == "" {
		return Block{}, false
	}
	b.Text = rest
	return b, true
}

// ParseInline reads the inline markup of one block's text.
func ParseInline(src string) []Inline {
	p := inlineParser{src: src}
	p.run()
	p.flush()
	return p.out
}

type inlineParser struct {
	src  string
	pos  int
	text strings.Builder // plain text not yet put out
	out  []Inline
}

func (p *inlineParser) flush() {
	if p.text.Len() > 0 {
		p.out = append(p.out, Inline{Kind: Text, Text: p.text.String()})
		p.text.Reset()
	}
}

func (p *inlineParser) emit(n Inline) {
	p.flush()
	p.out = append(p.out, n)
}

// pairs are the delimiters that wrap a span, longest first so that ** is
// tried before *.
var pairs = []struct {
	delim string
	kind  InlineKind
}{
	{"**", Bold},
	{"__", Underline},
	{"~~", Strike},
	{"||", Spoiler},
	{"*", Italic},
	{"_", Italic},
}

func (p *inlineParser) run() {
	for p.pos < len(p.src) {
		rest := p.src[p.pos:]
		c := rest[0]
		switch {
		case c == '\\' && len(rest) > 1 && isPunct(rest[1]):
			// A backslash takes the meaning from the mark after it.
			p.text.WriteByte(rest[1])
			p.pos += 2
			continue
		case c == '`':
			if n, ok := p.codeSpan(rest); ok {
				p.pos += n
				continue
			}
		case c == '<':
			if n, ok := p.angle(rest); ok {
				p.pos += n
				continue
			}
		case c == '[':
			if n, ok := p.maskedLink(rest); ok {
				p.pos += n
				continue
			}
		case c == '@':
			if word, ok := everyone(rest); ok {
				p.emit(Inline{Kind: Everyone, Text: word})
				p.pos += len(word)
				continue
			}
		case c == 'h':
			if url := bareURL(rest); url != "" && p.atWordStart() {
				p.emit(Inline{Kind: Link, URL: url, Children: []Inline{{Kind: Text, Text: shownURL(url)}}})
				p.pos += len(url)
				continue
			}
		}
		if n, ok := p.pair(rest); ok {
			p.pos += n
			continue
		}
		_, size := utf8.DecodeRuneInString(rest)
		p.text.WriteString(rest[:size])
		p.pos += size
	}
}

func isPunct(c byte) bool {
	return c < utf8.RuneSelf && !(c >= '0' && c <= '9') && !(c >= 'a' && c <= 'z') && !(c >= 'A' && c <= 'Z') && c != ' ' && c != '\n'
}

// atWordStart reports whether the parser stands where a word may begin.
func (p *inlineParser) atWordStart() bool {
	if p.pos == 0 {
		return true
	}
	r, _ := utf8.DecodeLastRuneInString(p.src[:p.pos])
	return !unicode.IsLetter(r) && !unicode.IsDigit(r)
}

// codeSpan reads `code` or “code“.
func (p *inlineParser) codeSpan(rest string) (int, bool) {
	ticks := 1
	if strings.HasPrefix(rest, "``") {
		ticks = 2
	}
	fence := rest[:ticks]
	end := strings.Index(rest[ticks:], fence)
	if end <= 0 {
		return 0, false
	}
	code := rest[ticks : ticks+end]
	if strings.Contains(code, "\n") && ticks == 1 {
		return 0, false
	}
	p.emit(Inline{Kind: CodeSpan, Text: strings.TrimSpace(code)})
	return ticks + end + ticks, true
}

// pair reads a span wrapped in one of the pairs.
func (p *inlineParser) pair(rest string) (int, bool) {
	for _, pr := range pairs {
		if !strings.HasPrefix(rest, pr.delim) {
			continue
		}
		if pr.delim == "_" && !p.atWordStart() {
			// snake_case is not emphasis.
			continue
		}
		body := rest[len(pr.delim):]
		end := closing(body, pr.delim)
		if end <= 0 {
			continue
		}
		inner := body[:end]
		if pr.delim == "*" && (inner[0] == ' ' || inner[len(inner)-1] == ' ') {
			continue
		}
		if pr.delim == "_" {
			after := body[end+1:]
			if r, _ := utf8.DecodeRuneInString(after); after != "" && (unicode.IsLetter(r) || unicode.IsDigit(r)) {
				continue
			}
		}
		p.emit(Inline{Kind: pr.kind, Children: ParseInline(inner)})
		return len(pr.delim) + end + len(pr.delim), true
	}
	return 0, false
}

// closing finds the delimiter that ends a span begun before body: the
// first one that is not escaped, not inside a code span, and not part of a
// longer run of the same mark where that would leave an inner span open.
func closing(body, delim string) int {
	for i := 0; i < len(body); {
		switch {
		case body[i] == '\\' && i+1 < len(body):
			i += 2
			continue
		case body[i] == '`':
			if end := strings.IndexByte(body[i+1:], '`'); end >= 0 {
				i += end + 2
				continue
			}
		case strings.HasPrefix(body[i:], delim):
			if len(delim) == 1 && strings.HasPrefix(body[i:], delim+delim) {
				// "*a **b** c*": the doubled mark opens or closes an
				// inner span; step over that span whole.
				if end := strings.Index(body[i+2:], delim+delim); end >= 0 {
					i += end + 4
					continue
				}
			}
			if len(delim) == 2 && strings.HasPrefix(body[i:], delim+delim[:1]) && !strings.HasPrefix(body[i:], delim+delim) {
				// "***both***": of three marks, the first closes the
				// inner span and the last two this one.
				return i + 1
			}
			return i
		}
		_, size := utf8.DecodeRuneInString(body[i:])
		i += size
	}
	return -1
}

// angle reads the tokens Discord writes in angle brackets: mentions,
// custom emoji, times and addresses that are not to be previewed.
func (p *inlineParser) angle(rest string) (int, bool) {
	end := strings.IndexByte(rest, '>')
	if end < 2 {
		return 0, false
	}
	body := rest[1:end]
	n := end + 1
	switch {
	case strings.HasPrefix(body, "@&"):
		if id, ok := snowflake(body[2:]); ok {
			p.emit(Inline{Kind: RoleMention, ID: id})
			return n, true
		}
	case strings.HasPrefix(body, "@"):
		if id, ok := snowflake(strings.TrimPrefix(body[1:], "!")); ok {
			p.emit(Inline{Kind: UserMention, ID: id})
			return n, true
		}
	case strings.HasPrefix(body, "#"):
		if id, ok := snowflake(body[1:]); ok {
			p.emit(Inline{Kind: ChannelMention, ID: id})
			return n, true
		}
	case strings.HasPrefix(body, "/"):
		name, id, _ := strings.Cut(body[1:], ":")
		if _, ok := snowflake(id); ok && name != "" {
			p.emit(Inline{Kind: CommandMention, Text: name})
			return n, true
		}
	case strings.HasPrefix(body, ":"), strings.HasPrefix(body, "a:"):
		animated := body[0] == 'a'
		parts := strings.Split(strings.TrimPrefix(body, "a"), ":")
		if len(parts) == 3 && parts[1] != "" {
			if id, ok := snowflake(parts[2]); ok {
				p.emit(Inline{Kind: Emoji, Text: parts[1], ID: id, Animated: animated})
				return n, true
			}
		}
	case strings.HasPrefix(body, "t:"):
		parts := strings.Split(body[2:], ":")
		if len(parts) <= 2 {
			if secs, err := strconv.ParseInt(parts[0], 10, 64); err == nil && secs >= 0 {
				node := Inline{Kind: Timestamp, ID: uint64(secs)}
				if len(parts) == 2 {
					node.Format = parts[1]
				}
				p.emit(node)
				return n, true
			}
		}
	case strings.HasPrefix(body, "http://"), strings.HasPrefix(body, "https://"):
		if !strings.ContainsAny(body, " \n") {
			p.emit(Inline{Kind: Link, URL: body, Children: []Inline{{Kind: Text, Text: shownURL(body)}}})
			return n, true
		}
	}
	return 0, false
}

func snowflake(s string) (uint64, bool) {
	if s == "" || len(s) > 20 {
		return 0, false
	}
	id, err := strconv.ParseUint(s, 10, 64)
	return id, err == nil
}

// maskedLink reads [words](address).
func (p *inlineParser) maskedLink(rest string) (int, bool) {
	close := strings.Index(rest, "](")
	if close < 2 {
		return 0, false
	}
	end := strings.IndexByte(rest[close:], ')')
	if end < 0 {
		return 0, false
	}
	label, url := rest[1:close], rest[close+2:close+end]
	url = strings.TrimSuffix(strings.TrimPrefix(url, "<"), ">")
	if strings.Contains(label, "\n") || (!strings.HasPrefix(url, "http://") && !strings.HasPrefix(url, "https://")) || strings.ContainsAny(url, " \n") {
		return 0, false
	}
	p.emit(Inline{Kind: Link, URL: url, Children: ParseInline(label)})
	return close + end + 1, true
}

func everyone(rest string) (string, bool) {
	for _, word := range []string{"@everyone", "@here"} {
		if strings.HasPrefix(rest, word) {
			return word, true
		}
	}
	return "", false
}

// bareURL is the address rest begins with, if it begins with one, less
// the punctuation that ends a sentence rather than an address.
func bareURL(rest string) string {
	if !strings.HasPrefix(rest, "http://") && !strings.HasPrefix(rest, "https://") {
		return ""
	}
	end := strings.IndexAny(rest, " \n\t<>")
	if end < 0 {
		end = len(rest)
	}
	url := rest[:end]
	for len(url) > 0 {
		last := url[len(url)-1]
		if strings.IndexByte(".,;:!?'\"*_~|", last) >= 0 {
			url = url[:len(url)-1]
			continue
		}
		// A closing bracket belongs to the address only if it opens
		// inside it: "(see https://x.y/a)" against ".../wiki/Go_(x)".
		if last == ')' && strings.Count(url, "(") < strings.Count(url, ")") {
			url = url[:len(url)-1]
			continue
		}
		break
	}
	if len(url) <= len("https://") {
		return ""
	}
	return url
}

// shownURL is how an address is written out: that of a site alone ends in
// a slash, as Discord shows it.
func shownURL(url string) string {
	if strings.Count(url, "/") == 2 && !strings.ContainsAny(url, "?#") {
		return url + "/"
	}
	return url
}

// Plain is the text of nodes with the markup taken away: what a
// notification or a reply's preview shows. name gives a mention's words.
// A spoiler stays hidden.
func Plain(nodes []Inline, name func(Inline) string) string {
	var b strings.Builder
	var walk func([]Inline)
	walk = func(nodes []Inline) {
		for _, n := range nodes {
			switch n.Kind {
			case Text, CodeSpan, Everyone:
				b.WriteString(n.Text)
			case CommandMention:
				b.WriteString("/" + n.Text)
			case UserMention, RoleMention, ChannelMention, Timestamp:
				if name != nil {
					b.WriteString(name(n))
				}
			case Emoji:
				b.WriteString(":" + n.Text + ":")
			case Spoiler:
				b.WriteString("(spoiler)")
			default:
				walk(n.Children)
			}
		}
	}
	walk(nodes)
	return b.String()
}
