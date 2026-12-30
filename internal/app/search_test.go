package app

import (
	"errors"
	"strconv"
	"strings"
	"testing"

	"github.com/ironpark/ggui"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/backend/fake"
)

func TestParseSearch(t *testing.T) {
	known := []backend.User{{ID: 5, Name: "Ann Lee", Username: "ann"}}
	channels := []backend.Channel{{ID: 9, Name: "general"}}
	for text, want := range map[string]backend.SearchQuery{
		"":                      {},
		"hello  there":          {Content: "hello there"},
		`"exact words" x`:       {Content: `"exact words" x`},
		"from:ann hi":           {Author: 5, Content: "hi"},
		`from:"Ann Lee"`:        {Author: 5},
		"in:#General has:IMAGE": {Channel: 9, Has: "image"},
		"mentions:me from:77":   {Mentions: 1, Author: 77},
		"from:ann from:77 has:image has:link in:general": {
			Author: 5, Channel: 9, Has: "image", More: backend.SearchMore{Authors: "77", Has: "link"},
		},
		"https://example.com/a from:": {Content: "https://example.com/a from:"},
	} {
		got, err := parseSearch(text, 1, known, channels)
		if err != nil || got != want {
			t.Errorf("parseSearch(%q) = %+v, %v; want %+v", text, got, err, want)
		}
	}
	for _, bad := range []string{"from:nobody", "in:nowhere", "has:nothing"} {
		if _, err := parseSearch(bad, 1, known, channels); err == nil {
			t.Errorf("parseSearch(%q) did not fail", bad)
		}
	}
}

func (h *harness) search(text string) {
	h.t.Helper()
	h.p.Do(func(u ggui.UI) {
		u.Set(h.m.SearchDraft, text)
		h.m.SubmitSearch(u)
	})
	h.wait("the search", func() bool { s := h.p.Read(h.m.Search); return s.Asked && !s.Loading })
}

func TestSearchOpensWhatItFinds(t *testing.T) {
	h := ready(t, desktop)
	h.p.Tap("Search")
	h.search("a message nobody")
	if got := h.p.Read(h.m.Search); got.Total != 1 {
		t.Fatalf("found %+v", got)
	}
	h.shot("search", desktop)
	h.p.Tap("Jump to message") // it is in another channel
	h.wait("the jump", func() bool {
		return h.p.Read(h.m.Channel) == fake.DemoRandom && h.p.Read(h.m.Jumped).ID.Valid()
	})
	// Another server has other messages.
	h.p.Tap("한글 서버")
	if h.p.Read(h.m.Search).Asked {
		t.Error("the results outlived their server")
	}
}

func TestSearchPages(t *testing.T) {
	h := ready(t, desktop)
	h.p.Tap("한글 서버")
	h.p.Tap("Search")
	h.search("메시지")
	first := h.p.Read(h.m.Search)
	if len(first.Msgs) != backend.SearchPageSize || first.Total != 180 || first.Pages() != 8 {
		t.Fatalf("%d of %d", len(first.Msgs), first.Total)
	}
	h.see("180 Results")
	h.shot("search-pages", desktop)
	h.p.Do(func(u ggui.UI) { h.m.SearchPage(u, 2) })
	h.wait("the next page", func() bool { s := h.p.Read(h.m.Search); return s.Page() == 2 && !s.Loading })
	if got := h.p.Read(h.m.Search).Msgs; len(got) != backend.SearchPageSize || got[0].ID >= first.Msgs[24].ID {
		t.Error("the pages overlap")
	}
	// The oldest first, from the first page again.
	h.p.Tap("Sort")
	h.shot("search-sort", desktop)
	h.p.Tap("Oldest")
	h.wait("the other order", func() bool {
		s := h.p.Read(h.m.Search)
		return !s.Loading && s.Page() == 1 && len(s.Msgs) > 1 && s.Msgs[0].ID < s.Msgs[1].ID
	})
}

func TestSearchSaysWhatWentWrong(t *testing.T) {
	h := ready(t, desktop)
	h.p.Tap("Search")
	h.search("from:nobody-here")
	if got := h.p.Read(h.m.Search).Err; !strings.Contains(got, "nobody-here") {
		t.Errorf("Err = %q", got)
	}
	h.s.SendErr = errors.New("refused")
	h.search("x")
	if got := h.p.Read(h.m.Search).Err; !strings.Contains(got, "refused") {
		t.Errorf("Err = %q", got)
	}
}

func TestSearchField(t *testing.T) {
	h := ready(t, desktop)
	// The field offers the filters there are.
	h.p.Tap("Search")
	h.see("From a specific user")
	h.see("More filters")
	h.shot("search-filters", desktop)
	// And for a word, the search for it and whom and what it may name.
	h.p.Text("mar")
	h.named("Search for mar")
	h.see("From User")
	h.shot("search-hints", desktop)
	h.p.Tap("from: marlow_k")
	h.wait("the search", func() bool {
		s := h.p.Read(h.m.Search)
		return s.Asked && !s.Loading && s.Query.Author == fake.DemoFriend.ID && h.p.Read(h.m.ShowSearch)
	})
	h.shot("search-from", desktop)
	// The filters all in one place.
	h.p.Tap("Filters")
	h.see("Sent by the selected user")
	h.shot("search-dialog", desktop)
	h.p.Tap("Clear Filters")
	h.p.Tap("Apply Filters")
	// Clearing the field closes the results.
	h.p.Do(func(u ggui.UI) { u.Set(h.m.SearchDraft, "x") })
	h.p.Tap("Clear search")
	h.wait("the pane to close", func() bool { return !h.p.Read(h.m.ShowSearch) && h.p.Read(h.m.SearchDraft) == "" })
}

func TestSearchHints(t *testing.T) {
	known := []backend.User{{ID: 2, Name: "Ann Lee", Username: "ann"}, {ID: 3, Name: "Bo", Username: "bo"}}
	channels := []backend.Channel{{ID: 10, Name: "general"}, {ID: 11, Name: "annex"}}
	titles := func(text string, home bool) string {
		var out []string
		for _, g := range searchHints(text, home, known, channels) {
			out = append(out, g.title+"="+strconv.Itoa(len(g.rows)))
		}
		return strings.Join(out, " ")
	}
	for _, c := range []struct {
		text string
		home bool
		want string
	}{
		{"", false, "Filters=5"},
		{"", true, "Filters=4"},
		{"hello ", false, "Filters=5"},
		{"ann", false, "=2 From User=1 In Channel=1 Mentions User=1"},
		{"ann", true, "=2 From User=1 Mentions User=1"},
		{"x from:", false, "From User=2"},
		{"in:gen", false, "In Channel=1"},
		{"has:i", false, "Message Contains=1"},
		{"zzz", false, "=2"},
	} {
		if got := titles(c.text, c.home); got != c.want {
			t.Errorf("searchHints(%q, %v) = %q; want %q", c.text, c.home, got, c.want)
		}
	}
	if got := searchHints("x from:a", false, known, channels)[0].rows[0].text; got != "x from:ann " {
		t.Errorf("taken, the field holds %q", got)
	}
}
