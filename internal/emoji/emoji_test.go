package emoji

import "testing"

func TestGroups(t *testing.T) {
	groups := Groups()
	if len(groups) != 9 || groups[0].Name != "Smileys & Emotion" || groups[8].Name != "Flags" {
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
	// A name that begins with the query comes before one that holds it.
	if got := Search("heart", 3); len(got) != 3 || got[0].Name != "heart with arrow" {
		t.Errorf("heart: %+v", got)
	}
	if got := Search("party_pop", 1); len(got) != 1 || got[0].Glyph != "\U0001F389" {
		t.Errorf("party_pop: %+v", got)
	}
	if got := Search("", 5); got != nil {
		t.Errorf("empty query: %+v", got)
	}
}
