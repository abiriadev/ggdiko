package app

import (
	"strings"
	"sync"

	"github.com/ggstaxx/ggcode"
	"github.com/ggstaxx/ggcode/syntax"
	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/markup"
)

// codeInks are the colors of the parts of code in each theme, in the order
// of the choices: light, ash, dark, onyx. They are Discord's.
var codeInks = map[string][4]uint32{
	"code-text":     {0x36373e, 0xffffff, 0xe4e4e6, 0xc9cace},
	"code-keyword":  {0xa9232e, 0xffbdb9, 0xff9691, 0xf67774},
	"code-number":   {0x963b03, 0xfcc0a1, 0xefa275, 0xe18752},
	"code-operator": {0x971d28, 0xffcfcd, 0xffaba6, 0xfc8884},
	"code-title":    {0x404eb1, 0xbccaff, 0x9db0ff, 0x8195fb},
	"code-name":     {0x0158ab, 0xabcfff, 0x82b7f8, 0x5ea0f1},
	"code-string":   {0x006734, 0x96dda9, 0x73c48b, 0x57af74},
	"code-type":     {0x9b277e, 0xffb6ed, 0xff8be2, 0xff59d5},
	"code-comment":  {0x696a73, 0xb3b3b9, 0x999aa1, 0x888991},
	"code-property": {0x00636e, 0x8edae1, 0x63c1ca, 0x36abb6},
	"code-added":    {0x005f30, 0x99e0ad, 0x7ac991, 0x5bb277},
	"code-removed":  {0x9e1f2a, 0xffbdb9, 0xff9691, 0xf67774},
}

// codePart is which of codeInks each part of code is drawn in; the others
// are code-text.
var codePart = map[syntax.Token]string{
	syntax.TokenComment:      "code-comment",
	syntax.TokenKeyword:      "code-keyword",
	syntax.TokenOperator:     "code-operator",
	syntax.TokenString:       "code-string",
	syntax.TokenStringEscape: "code-type",
	syntax.TokenNumber:       "code-number",
	syntax.TokenConstant:     "code-number",
	syntax.TokenType:         "code-type",
	syntax.TokenFunction:     "code-title",
	syntax.TokenMethod:       "code-title",
	syntax.TokenProperty:     "code-property",
	syntax.TokenTag:          "code-type",
	syntax.TokenAttribute:    "code-name",
	syntax.TokenNamespace:    "code-name",
	syntax.TokenDiffAdd:      "code-added",
	syntax.TokenDiffDelete:   "code-removed",
	syntax.TokenHeading:      "code-keyword",
	syntax.TokenLink:         "code-name",
	syntax.TokenCode:         "code-string",
}

// codePalette colors code as Discord does.
type codePalette struct{}

func (codePalette) SyntaxStyle(part syntax.Token) syntax.Style {
	name, ok := codePart[part]
	if !ok {
		name = "code-text"
	}
	return syntax.Style{Color: theme.Var(name), Bold: part == syntax.TokenStrong, Italic: part == syntax.TokenEmphasis}
}

const (
	codeSize      = 14
	codeLineSpace = 18.0 / codeSize
)

// codeBlock draws a fenced block: its code in the monospaced font on a
// surface of its own, scrolling sideways rather than wrapping. Code in a
// language the block names and the client knows is colored by what its
// parts are.
func codeBlock(block markup.Block) ggui.Widget {
	// A tab has no glyph: it is drawn as the four spaces it usually
	// stands for.
	text := strings.ReplaceAll(block.Text, "\t", "    ")
	// A line that is too long goes on in the next, as in Discord.
	return widget.Box(codeText(text, block.Lang, codeLineSpace, true)).Pad(7).Radius(4).
		Fill(codeFill).Border(1, codeLine)
}

// codeText is code in the monospaced font, colored if the client knows the
// language that lang names, its lines space times its size apart. Those
// too long for their room wrap, or go on past it.
func codeText(text, lang string, space float64, wrap bool) ggui.Widget {
	style := func(t *widget.RichTextWidget) ggui.Widget {
		t = t.Font(ggui.DefaultMonoFont()).Size(codeSize).LineHeight(space).Selectable()
		if !wrap {
			t = t.NoWrap()
		}
		return t
	}
	plain := []widget.TextSpan{widget.Span(text).Color(theme.Var("code-text"))}
	known, ok := codeLanguage(lang)
	if !ok || text == "" {
		return style(widget.RichText(plain...))
	}
	key := codeKey{strings.ToLower(lang), text}
	if read, ok := codesRead.get(key); ok {
		return style(widget.RichText(ggcode.TextSpans(text, read, codePalette{})...))
	}
	return ggui.Component(func(b ggui.Build) ggui.Widget {
		// Reading takes 5 to 20 ms however short the code is, 80 for the
		// first of all: it is done off the UI thread, and once. The code is
		// plain until then.
		live := ggcode.NewLive(b.Port(), ggcode.LiveOptions{SyncBytes: -1})
		b.OnCleanup(live.Close)
		live.SetLanguage(known)
		live.SetText(syntax.String(text))
		spans := ggui.Map(live.Revision(), func(uint64) []widget.TextSpan {
			read := live.Current()
			out := ggcode.TextSpans(text, read, codePalette{})
			if out == nil {
				return plain
			}
			codesRead.put(key, read)
			return out
		})
		return style(widget.RichText().BindSpans(spans))
	})
}

// codeKey is code in a language.
type codeKey struct{ lang, text string }

// codesRead are the parts of the code shown last, so a block that comes
// back into view has its colors at once.
var codesRead = codeReads{limit: 200}

// codeReads keeps up to limit codes, and forgets those kept first.
type codeReads struct {
	limit int
	mu    sync.Mutex
	reads map[codeKey]syntax.Highlights
	order []codeKey
}

func (c *codeReads) get(k codeKey) (syntax.Highlights, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	read, ok := c.reads[k]
	return read, ok
}

func (c *codeReads) put(k codeKey, read syntax.Highlights) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.reads == nil {
		c.reads = map[codeKey]syntax.Highlights{}
	}
	if _, ok := c.reads[k]; !ok {
		c.order = append(c.order, k)
	}
	c.reads[k] = read
	if len(c.order) > c.limit {
		delete(c.reads, c.order[0])
		c.order = c.order[1:]
	}
}
