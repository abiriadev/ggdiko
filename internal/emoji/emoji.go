// Package emoji lists the emoji of Unicode by group, for a picker and
// for completing a name typed after a colon.
package emoji

import (
	_ "embed"
	"regexp"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"
)

//go:generate sh -c "go run gen.go emoji-test.txt discord.json > data.txt"

//go:embed data.txt
var data string

// Emoji is one emoji: its name in Unicode, "thumbs up", and the names
// Discord has for it between colons, "thumbsup" the first of them.
type Emoji struct {
	Glyph string
	Name  string
	Codes []string
	// Tones is whether it comes in tones of skin.
	Tones bool
}

// Toned is the emoji in a tone of skin, from 1, the lightest, to 5. Zero
// is the yellow one, as is any tone of an emoji that has none.
func (e Emoji) Toned(tone int) string {
	if !e.Tones || tone < 1 || tone > 5 {
		return e.Glyph
	}
	_, first := utf8.DecodeRuneInString(e.Glyph)
	// The tone takes the place of the mark that asks for the colored form.
	return e.Glyph[:first] + string(rune(0x1f3fa+tone)) + strings.TrimPrefix(e.Glyph[first:], "\ufe0f")
}

// Group is a group of emoji, in Discord's order: "Food".
type Group struct {
	Name   string
	Emojis []Emoji
}

var groups = sync.OnceValue(func() []Group {
	var out []Group
	for line := range strings.Lines(data) {
		line = strings.TrimSuffix(line, "\n")
		if name, ok := strings.CutPrefix(line, "# "); ok {
			out = append(out, Group{Name: name})
			continue
		}
		parts := strings.Split(line, "\t")
		if len(parts) != 4 || len(out) == 0 {
			continue
		}
		g := &out[len(out)-1]
		g.Emojis = append(g.Emojis, Emoji{Glyph: parts[0], Name: parts[1], Codes: strings.Fields(parts[2]), Tones: parts[3] != ""})
	}
	return out
})

// Groups is every emoji, by group, in Discord's order.
func Groups() []Group { return groups() }

var byCode = sync.OnceValue(func() map[string]Emoji {
	out := map[string]Emoji{}
	for _, g := range Groups() {
		for _, e := range g.Emojis {
			for _, code := range e.Codes {
				out[code] = e
			}
		}
	}
	return out
})

// ByCode is the emoji Discord calls by a name: "thumbsup".
func ByCode(code string) (Emoji, bool) {
	e, ok := byCode()[code]
	return e, ok
}

// Untoned is the emoji of a glyph, in whatever tone of skin it is.
func Untoned(glyph string) (Emoji, bool) {
	e, ok := byGlyph()[plain(glyph)]
	return e, ok
}

var byGlyph = sync.OnceValue(func() map[string]Emoji {
	out := map[string]Emoji{}
	for _, g := range Groups() {
		for _, e := range g.Emojis {
			out[plain(e.Glyph)] = e
		}
	}
	return out
})

// plain is a glyph without tones and without the marks that ask for its
// colored form.
func plain(glyph string) string {
	return strings.Map(func(r rune) rune {
		if r == '\ufe0f' || r > 0x1f3fa && r <= 0x1f3ff {
			return -1
		}
		return r
	}, glyph)
}

// Expand puts the emoji in place of their names between colons in a
// message, as Discord does when it is sent. A name that skip has, one in
// code, and one in a token of Discord's are left.
func Expand(text string, skip func(code string) bool) string {
	if strings.Count(text, ":") < 2 {
		return text
	}
	var out strings.Builder
	for code := false; ; code = !code {
		part, rest, more := strings.Cut(text, "`")
		if code && more {
			out.WriteString(part)
		} else {
			out.WriteString(expand(part, skip))
		}
		if !more {
			return out.String()
		}
		out.WriteByte('`')
		text = rest
	}
}

var named = regexp.MustCompile(`<a?:\w+:\d+>|:[a-z0-9_+-]+:`)

func expand(text string, skip func(string) bool) string {
	return named.ReplaceAllStringFunc(text, func(word string) string {
		if word[0] == '<' {
			return word
		}
		code := word[1 : len(word)-1]
		if e, ok := ByCode(code); ok && (skip == nil || !skip(code)) {
			return e.Glyph
		}
		return word
	})
}

// Search is the emoji whose names match query, best first, at most limit
// of them: the one so called, then those a name of which begins with the
// query, then those with a word that does, then those a name of which
// holds it. An empty query matches nothing.
func Search(query string, limit int) []Emoji {
	query = strings.ToLower(strings.TrimSpace(strings.ReplaceAll(query, "_", " ")))
	if query == "" || limit <= 0 {
		return nil
	}
	var ranked [4][]Emoji
	for _, g := range Groups() {
		for _, e := range g.Emojis {
			best := rank(e.Name, query)
			for _, code := range e.Codes {
				best = min(best, rank(strings.ReplaceAll(code, "_", " "), query))
			}
			if best < len(ranked) {
				ranked[best] = append(ranked[best], e)
			}
		}
	}
	out := slices.Concat(ranked[:]...)
	return out[:min(len(out), limit)]
}

// rank is how well a name matches a query: 0 is the best, and 4 is not at
// all.
func rank(name, query string) int {
	switch at := strings.Index(name, query); {
	case name == query:
		return 0
	case at == 0:
		return 1
	case at > 0 && (name[at-1] == ' ' || name[at-1] == '-'):
		return 2
	case at > 0:
		return 3
	}
	return 4
}
