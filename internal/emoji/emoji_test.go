package emoji

import "testing"

func TestGroups(t *testing.T) {
	groups := Groups()
	if len(groups) != 8 || groups[0].Name != "People" || groups[7].Name != "Flags" {
		t.Fatalf("groups = %d, first %q", len(groups), groups[0].Name)
	}
	total := 0
	for _, g := range groups {
		if len(g.Emojis) == 0 {
			t.Errorf("group %q is empty", g.Name)
		}
		total += len(g.Emojis)
	}
	if total < 1500 {
		t.Errorf("%d emoji, want the whole keyboard", total)
	}
	if first := groups[0].Emojis[0]; first.Glyph != "\U0001F600" || first.Name != "grinning face" {
		t.Errorf("first emoji = %+v", first)
	}
}

func TestSearch(t *testing.T) {
	got := Search("thumbs", 5)
	if len(got) != 2 || got[0].Name != "thumbs up" || got[1].Name != "thumbs down" {
		t.Errorf("thumbs: %+v", got)
	}
	// The one so called is first, before those that begin with the query.
	if got := Search("heart", 3); len(got) != 3 || got[0].Name != "red heart" {
		t.Errorf("heart: %+v", got)
	}
	if got := Search("party_pop", 1); len(got) != 1 || got[0].Glyph != "\U0001F389" {
		t.Errorf("party_pop: %+v", got)
	}
	if got := Search("", 5); got != nil {
		t.Errorf("empty query: %+v", got)
	}
}

func TestToned(t *testing.T) {
	for code, want := range map[string]string{
		"thumbsup":    "\U0001F44D\U0001F3FD",
		"v":           "\u270C\U0001F3FD", // written with a mark it loses
		"man_farmer":  "\U0001F468\U0001F3FD\u200D\U0001F33E",
		"smile":       "\U0001F604",
		"family_mwgb": "\U0001F468\u200D\U0001F469\u200D\U0001F467\u200D\U0001F466",
	} {
		e, ok := ByCode(code)
		if !ok {
			t.Errorf("no %s", code)
		} else if got := e.Toned(3); got != want {
			t.Errorf("%s in the middle tone = %+q, want %+q", code, got, want)
		}
	}
	if e, _ := ByCode("+1"); e.Toned(0) != "\U0001F44D" {
		t.Errorf("without a tone: %+q", e.Toned(0))
	}
}

func TestExpand(t *testing.T) {
	skip := func(code string) bool { return code == "tea" }
	for in, want := range map[string]string{
		"nice :+1:":                  "nice \U0001F44D",
		":rocket::rocket:":           "\U0001F680\U0001F680",
		"at 10:30:15":                "at 10:30:15",
		":tea: and :no_such_thing:":  ":tea: and :no_such_thing:",
		"<:rocket:77> <a:rocket:78>": "<:rocket:77> <a:rocket:78>",
		"`:rocket:` :rocket:":        "`:rocket:` \U0001F680",
		"a ` alone :rocket:":         "a ` alone \U0001F680",
	} {
		if got := Expand(in, skip); got != want {
			t.Errorf("Expand(%q) = %q, want %q", in, got, want)
		}
	}
	if e, ok := Untoned("\U0001F44D\U0001F3FD"); !ok || e.Codes[0] != "thumbsup" {
		t.Errorf("untoned: %+v", e)
	}
}
