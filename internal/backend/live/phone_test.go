package live

import (
	"testing"

	"github.com/diamondburned/arikawa/v3/discord"

	"github.com/abiriadev/ggdiko/internal/backend"
)

func TestOnThePhone(t *testing.T) {
	const on, idle = discord.OnlineStatus, discord.IdleStatus
	for _, tt := range []struct {
		name   string
		status discord.Status
		from   discord.ClientStatus
		want   backend.Status
	}{
		{"a phone alone", on, discord.ClientStatus{Mobile: on}, backend.StatusPhone},
		{"a phone and a browser", on, discord.ClientStatus{Mobile: on, Web: on}, backend.StatusPhone},
		{"a phone and an idle computer", on, discord.ClientStatus{Mobile: on, Desktop: idle}, backend.StatusPhone},
		{"a phone and a computer", on, discord.ClientStatus{Mobile: on, Desktop: on}, backend.StatusOnline},
		{"a browser", on, discord.ClientStatus{Web: on}, backend.StatusOnline},
		{"an idle phone", idle, discord.ClientStatus{Mobile: idle}, backend.StatusIdle},
	} {
		if got := presenceStatus(&discord.Presence{Status: tt.status, ClientStatus: tt.from}); got != tt.want {
			t.Errorf("%s: %v, want %v", tt.name, got, tt.want)
		}
	}
}
