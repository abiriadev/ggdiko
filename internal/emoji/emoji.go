// Package emoji lists the emoji of Unicode by group, for a picker and
// for completing a name typed after a colon.
package emoji

import (
	_ "embed"
	"strings"
	"sync"
)

//go:generate sh -c "go run gen.go < emoji-test.txt > data.txt"

//go:embed data.txt
var data string

// Emoji is one emoji and its name in Unicode: "thumbs up".
type Emoji struct {
	Glyph string
	Name  string
}

// Group is a group of emoji as Unicode sorts them: "Food & Drink".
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
		glyph, name, ok := strings.Cut(line, "\t")
		if !ok || len(out) == 0 {
			continue
		}
		g := &out[len(out)-1]
		g.Emojis = append(g.Emojis, Emoji{Glyph: glyph, Name: name})
	}
	return out
})

// Groups is every emoji, by group, in Unicode's order.
func Groups() []Group { return groups() }

// Search is the emoji whose names match query, best first, at most limit
// of them: a name that begins with the query, then a word of a name that
// does, then a name that holds it. An empty query matches nothing.
func Search(query string, limit int) []Emoji {
	query = strings.ToLower(strings.TrimSpace(strings.ReplaceAll(query, "_", " ")))
	if query == "" || limit <= 0 {
		return nil
	}
	var ranked [3][]Emoji
	for _, g := range Groups() {
		for _, e := range g.Emojis {
			switch at := strings.Index(e.Name, query); {
			case at == 0:
				ranked[0] = append(ranked[0], e)
			case at > 0 && (e.Name[at-1] == ' ' || e.Name[at-1] == '-'):
				ranked[1] = append(ranked[1], e)
			case at > 0:
				ranked[2] = append(ranked[2], e)
			}
		}
	}
	var out []Emoji
	for _, tier := range ranked {
		for _, e := range tier {
			if len(out) == limit {
				return out
			}
			out = append(out, e)
		}
	}
	return out
}
