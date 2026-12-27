package app

import (
	"errors"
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
		"":                            {},
		"hello  there":                {Content: "hello there"},
		`"exact words" x`:             {Content: `"exact words" x`},
		"from:ann hi":                 {Author: 5, Content: "hi"},
		`from:"Ann Lee"`:              {Author: 5},
		"in:#General has:IMAGE":       {Channel: 9, Has: "image"},
		"mentions:me from:77":         {Mentions: 1, Author: 77},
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
	if len(first.Msgs) != backend.SearchPageSize || first.Total != 180 || !first.More() {
		t.Fatalf("%d of %d", len(first.Msgs), first.Total)
	}
	h.p.Do(h.m.SearchMore)
	h.wait("the next page", func() bool { return len(h.p.Read(h.m.Search).Msgs) == 2*backend.SearchPageSize })
	if got := h.p.Read(h.m.Search).Msgs; got[25].ID >= got[24].ID {
		t.Error("the pages overlap")
	}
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
