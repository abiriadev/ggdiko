package app

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ironpark/ggui"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/backend/fake"
)

func TestParseSearch(t *testing.T) {
	known := []backend.User{{ID: 5, Name: "Ann Lee", Username: "ann"}}
	channels := []backend.Channel{{ID: 9, Name: "general"}}
	day := func(d int) time.Time { return time.Date(2026, time.December, d, 0, 0, 0, 0, time.Local) }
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
		"before:2026-12-30 after:2026-12-24": {Before: backend.IDAt(day(30)), After: backend.IDAt(day(25))},
		"during:2026-12-30 x":                {Content: "x", After: backend.IDAt(day(30)), Before: backend.IDAt(day(31))},
		"authorType:bot authorType:user pinned:true has:forward": {
			AuthorType: "bot", Pinned: "true", Has: "snapshot", More: backend.SearchMore{AuthorTypes: "user"},
		},
		"https://example.com/a from:": {Content: "https://example.com/a from:"},
	} {
		got, err := parseSearch(text, 1, known, channels)
		if err != nil || got != want {
			t.Errorf("parseSearch(%q) = %+v, %v; want %+v", text, got, err, want)
		}
	}
	for _, bad := range []string{"from:nobody", "in:nowhere", "has:nothing", "before:noon", "authorType:cat", "pinned:maybe"} {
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
	h.p.Tap("Page 2")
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
	h.see("Sent by any of the selected users")
	h.shot("search-dialog", desktop)
	h.p.Scroll(ggui.Pt(desktop.W/2, desktop.H/2), ggui.Pt(0, -50))
	h.p.Tap("Add date")
	h.p.Scroll(ggui.Pt(desktop.W/2, desktop.H/2), ggui.Pt(0, -50))
	h.named("How date 1 counts")
	h.shot("search-dialog-date", desktop)
	h.p.Tap("Clear Filters")
	h.p.Tap("Apply Filters")
	// Clearing the field closes the results.
	h.p.Do(func(u ggui.UI) { u.Set(h.m.SearchDraft, "x") })
	h.p.Tap("Clear search")
	h.wait("the pane to close", func() bool { return !h.p.Read(h.m.ShowSearch) && h.p.Read(h.m.SearchDraft) == "" })
}

// A search is left open in its server while another is shown, and Escape
// clears the field before it closes what was found.
func TestSearchStaysInItsServer(t *testing.T) {
	h := ready(t, desktop)
	home := h.p.Read(h.m.Guild)
	h.p.Tap("Search")
	h.p.Text("hello")
	h.p.Key("enter")
	h.wait("the search", func() bool { s := h.p.Read(h.m.Search); return s.Asked && !s.Loading })
	open := func() bool { return h.p.Read(h.m.ShowSearch) }
	h.p.Do(func(u ggui.UI) { h.m.SelectGuild(u, backend.Home) })
	if open() || h.p.Read(h.m.SearchDraft) != "" {
		t.Error("the search of a server is open in the direct messages")
	}
	h.p.Do(func(u ggui.UI) { h.m.SelectGuild(u, home) })
	if !open() || h.p.Read(h.m.SearchDraft) != "hello" || !h.p.Read(h.m.Search).Asked {
		t.Error("the search is gone as one comes back")
	}
	h.p.Tap("Search")
	h.p.Key("escape")
	if !open() || h.p.Read(h.m.SearchDraft) != "" {
		t.Error("the first Escape does not clear the field alone")
	}
	h.p.Key("escape")
	if open() {
		t.Error("the second Escape leaves the pane open")
	}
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
		{"authorType:", false, "Author Type=3"},
		{"x before:", false, "=0"},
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

// The arrows choose among what the field offers, and what was searched for
// is offered again.
func TestSearchKeys(t *testing.T) {
	h := ready(t, desktop)
	h.p.Tap("Search")
	h.p.Text("has:")
	h.see("Message Contains")
	h.shot("search-has", desktop)
	h.p.Key("down")
	h.p.Key("down")
	h.p.Key("enter")
	h.wait("the search for links", func() bool { s := h.p.Read(h.m.Search); return s.Asked && !s.Loading && s.Query.Has == "link" })
	h.shot("search-results", desktop)
	h.search("no such words")
	h.shot("search-none", desktop)
	h.p.Tap("Clear search")
	h.p.Tap("Search")
	h.see("History")
	h.see("no such words")
	h.shot("search-history", desktop)
	h.p.Tap("Clear the history")
	h.wait("the history to go", func() bool { _, ok := h.p.FindText("no such words"); return !ok })
	// What a row stands for is typed on.
	h.p.Tap("From a specific user")
	h.p.Text("mar")
	if got := h.p.Read(h.m.SearchDraft); got != "from:mar" && got != "from: mar" {
		t.Errorf("the field holds %q after a filter and its value", got)
	}
	h.p.Do(func(u ggui.UI) { u.Set(h.m.SearchDraft, "") })
	h.p.Text("before:")
	h.shot("search-day", desktop)
	h.named("The day")

	// Another place has a search of its own, which nobody has opened yet.
	h.p.Do(func(u ggui.UI) { h.m.SelectGuild(u, backend.Home) })
	h.wait("the conversation", func() bool { return h.p.Read(h.m.Current).Kind == backend.KindDM })
	h.p.Settle(time.Second)
	if h.p.Read(h.m.SearchHints) {
		t.Error("the filters are open over the next conversation")
	}
	h.p.Text("hey")
	if h.p.Read(h.m.Draft) != "hey" || h.p.Read(h.m.SearchDraft) != "" {
		t.Errorf("the typing went to the search: %q", h.p.Read(h.m.SearchDraft))
	}
}

func TestShownPages(t *testing.T) {
	for _, c := range []struct {
		at, pages int
		want      []int
	}{
		{1, 5, []int{1, 2, 3, 4, 5}},
		{1, 8, []int{1, 2, 3, 4, 5, 0, 8}},
		{5, 9, []int{1, 0, 4, 5, 6, 0, 9}},
		{9, 9, []int{1, 0, 5, 6, 7, 8, 9}},
	} {
		if got := shownPages(c.at, c.pages); !slices.Equal(got, c.want) {
			t.Errorf("page %d of %d has %v, want %v", c.at, c.pages, got, c.want)
		}
	}
}

func TestSearchChips(t *testing.T) {
	text := `tea from:marlow_k in:"tea room" has:li`
	got := searchChips(text)
	if len(got) != 2 || text[got[0].Start:got[0].End] != "from:marlow_k" || text[got[1].Start:got[1].End] != `in:"tea room"` {
		t.Fatalf("chips = %+v", got)
	}
	if got[1].Text != " in: tea room " {
		t.Errorf("the chip says %q", got[1].Text)
	}
	if n := filterCount(backend.SearchQuery{Author: 1, Has: "link", More: backend.SearchMore{Has: "image,file"}}); n != 4 {
		t.Errorf("%d filters, want 4", n)
	}
	// Ctrl+F looks in the shown channel first.
	h := ready(t, desktop)
	h.p.Key("cmd+f")
	h.wait("the filter", func() bool { return h.p.Read(h.m.SearchDraft) == "in:general " })
	h.p.Text("tea")
	if got := h.p.Read(h.m.SearchDraft); got != "in:general tea" {
		t.Errorf("the field holds %q", got)
	}
	h.shot("search-here", desktop)
}
