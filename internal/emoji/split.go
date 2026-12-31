package emoji

import (
	"strings"
	"sync"
	"unicode/utf8"
)

// Piece is a part of a text: words, or one emoji.
type Piece struct {
	Text  string
	Emoji bool
}

const (
	pictured = '\uFE0F' // asks for the picture of a sign that is a letter too
	joiner   = '\u200D'
	keycap   = '\u20E3'
)

// tone reports whether r gives a face or a hand its color.
func tone(r rune) bool { return r >= 0x1F3FB && r <= 0x1F3FF }

// flag reports whether r is half of a flag.
func flag(r rune) bool { return r >= 0x1F1E6 && r <= 0x1F1FF }

// bare is an emoji without what changes only how it looks.
func bare(e string) string {
	return strings.Map(func(r rune) rune {
		if r == pictured || tone(r) {
			return -1
		}
		return r
	}, e)
}

// known are all the emoji there are, bare. The marks of rights are left
// out: Discord writes those as letters.
var known = sync.OnceValue(func() map[string]bool {
	out := map[string]bool{}
	for _, g := range Groups() {
		for _, e := range g.Emojis {
			out[bare(e.Glyph)] = true
		}
	}
	for _, sign := range []string{"\u00A9", "\u00AE", "\u2122"} {
		delete(out, sign)
	}
	return out
})

// Split cuts text into its words and its emoji, each emoji by itself.
func Split(text string) []Piece {
	var out []Piece
	plain := 0
	for at := 0; at < len(text); {
		n := lead(text[at:])
		if n == 0 {
			_, size := utf8.DecodeRuneInString(text[at:])
			at += size
			continue
		}
		if at > plain {
			out = append(out, Piece{Text: text[plain:at]})
		}
		out = append(out, Piece{Text: text[at : at+n], Emoji: true})
		at += n
		plain = at
	}
	if plain < len(text) {
		out = append(out, Piece{Text: text[plain:]})
	}
	return out
}

// lead is how long the emoji is that text begins with, or 0.
func lead(text string) int {
	first, size := utf8.DecodeRuneInString(text)
	// Letters are most of any text: they are done with at once.
	if first < 0xA9 && !strings.ContainsRune("0123456789#*", first) || first >= 0xAC00 && first <= 0xD7A3 {
		return 0
	}
	// The longest run that is one emoji: signs joined to one another may
	// be one, or stand each for itself.
	best, last := 0, first
	for at := size; ; {
		if known()[bare(text[:at])] {
			best = at
		}
		r, size := utf8.DecodeRuneInString(text[at:])
		if size == 0 {
			break
		}
		goesOn := r == pictured || r == joiner || r == keycap || tone(r) || last == joiner ||
			flag(first) && flag(r) && at == utf8.RuneLen(first) || r >= 0xE0020 && r <= 0xE007F
		if !goesOn {
			break
		}
		last = r
		at += size
	}
	return best
}

// names are the names of all the emoji, bare.
var names = sync.OnceValue(func() map[string]string {
	out := map[string]string{}
	for _, g := range Groups() {
		for _, e := range g.Emojis {
			if key := bare(e.Glyph); out[key] == "" {
				out[key] = e.Name
			}
		}
	}
	return out
})

// Name is the name of an emoji, "thumbs up", or the emoji itself if it has
// none.
func Name(glyph string) string {
	if name := names()[bare(glyph)]; name != "" {
		return name
	}
	return glyph
}
