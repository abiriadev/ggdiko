package backend

import (
	"fmt"
	"strings"
	"testing"
)

func TestPlaceChannel(t *testing.T) {
	// Under category 10: text 1, 2, voice 3, 4. Under none: text 5.
	// Category 20 is empty.
	channels := []Channel{
		{ID: 5, Kind: KindText, Position: 0},
		{ID: 10, Kind: KindCategory},
		{ID: 1, ParentID: 10, Kind: KindText, Position: 0},
		{ID: 9, ParentID: 1, Kind: KindThread},
		{ID: 2, ParentID: 10, Kind: KindText, Position: 1},
		{ID: 3, ParentID: 10, Kind: KindVoice, Position: 0},
		{ID: 4, ParentID: 10, Kind: KindVoice, Position: 1},
		{ID: 20, Kind: KindCategory},
	}
	for _, c := range []struct {
		name                 string
		moved, parent, after ID
		want                 string
	}{
		{"down within its category", 1, 10, 2, "2@10:0 1@10:1"},
		{"to the top of its category", 2, 10, 0, "2@10:0 1@10:1"},
		{"where it is", 1, 10, 0, ""},
		{"into an empty category", 1, 20, 0, "1@20:0"},
		{"out of any category, last", 2, 0, 5, "2@0:1"},
		{"out of any category, first", 2, 0, 0, "2@0:0 5@0:1"},
		{"written after a spoken one: the end of the written", 5, 10, 4, "5@10:2"},
		{"spoken after a written one: the start of the spoken", 4, 10, 1, "4@10:0 3@10:1"},
		{"a category does not move so", 10, 0, 5, ""},
		{"after one that is not there", 1, 20, 2, ""},
	} {
		var parts []string
		for _, p := range PlaceChannel(channels, c.moved, c.parent, c.after) {
			parts = append(parts, fmt.Sprintf("%d@%d:%d", uint64(p.ID), uint64(p.Parent), p.Position))
		}
		if got := strings.Join(parts, " "); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}
