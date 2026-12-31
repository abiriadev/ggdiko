package live

import (
	"testing"

	"github.com/diamondburned/arikawa/v3/discord"
)

// What the account may do in a channel is what the state says it is, which
// is slower to ask.
func TestRightsAreTheStates(t *testing.T) {
	_, session := connectMock(t)
	s := session.(*Session)
	all, err := s.state.Cabinet.Channels(1000)
	if err != nil || len(all) == 0 {
		t.Fatalf("%d channels, %v", len(all), err)
	}
	me, err := s.state.Cabinet.Me()
	if err != nil {
		t.Fatal(err)
	}
	rights := s.rights(1000)
	hidden := 0
	for _, c := range all {
		want, err := s.state.Permissions(c.ID, me.ID)
		if err != nil {
			t.Fatal(err)
		}
		if got, ok := rights.in(c); !ok || got != want {
			t.Errorf("%s: %b, %t, want %b", c.Name, got, ok, want)
		}
		if !want.Has(discord.PermissionViewChannel) {
			hidden++
		}
	}
	if hidden == 0 {
		t.Error("no channel is hidden from the account, which is to be told")
	}
}
