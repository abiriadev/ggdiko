package app

import (
	"slices"
	"testing"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/backend/fake"
)

func TestInviteCodes(t *testing.T) {
	for _, tc := range []struct {
		content string
		want    []string
	}{
		{"come: https://discord.gg/tea-room and https://discord.com/invite/Lake9", []string{"tea-room", "Lake9"}},
		{"**https://discord.gg/tea** https://discord.gg/tea?event=12", []string{"tea"}},
		{"||https://discord.gg/tea||", nil},
		{"[here](https://discord.gg/tea)", nil},
		{"`https://discord.gg/tea` https://discord.gg/", nil},
		{"https://example.com/invite/tea", nil},
	} {
		if got := inviteCodes(tc.content); !slices.Equal(got, tc.want) {
			t.Errorf("%q invites to %q, want %q", tc.content, got, tc.want)
		}
	}
}

// An invite in a message shows the server it leads to, or that it leads
// nowhere.
func TestInviteCards(t *testing.T) {
	h := ready(t, desktop)
	h.open(fake.DemoRandom)
	h.s.Receive(fake.DemoRandom, backend.Message{Author: fake.DemoFriend, Content: "https://discord.gg/tea-room"})
	h.see("A quiet place by the lake.")
	h.named("Go to Server: " + h.m.guilds[0].Name)
	h.shot("invite", desktop)
	h.s.Receive(fake.DemoRandom, backend.Message{Author: fake.DemoFriend, Content: "https://discord.gg/gone"})
	h.see("You've been invited, but")
	h.see("Ask for a new invite")
	h.shot("invite-gone", desktop)
}
