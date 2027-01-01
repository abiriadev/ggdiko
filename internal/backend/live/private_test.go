package live

import (
	"testing"

	"github.com/diamondburned/arikawa/v3/discord"
)

func TestPrivate(t *testing.T) {
	const guild = 7
	over := func(id discord.Snowflake, deny discord.Permissions) []discord.Overwrite {
		return []discord.Overwrite{{ID: id, Type: discord.OverwriteRole, Deny: deny}}
	}
	for _, tt := range []struct {
		name string
		c    discord.Channel
		want bool
	}{
		{"open", discord.Channel{GuildID: guild}, false},
		{"out of sight", discord.Channel{GuildID: guild, Overwrites: over(guild, discord.PermissionViewChannel)}, true},
		{"a role's", discord.Channel{GuildID: guild, Overwrites: over(8, discord.PermissionViewChannel)}, false},
		{"no joining", discord.Channel{GuildID: guild, Type: discord.GuildVoice, Overwrites: over(guild, discord.PermissionConnect)}, true},
		{"text has no joining", discord.Channel{GuildID: guild, Overwrites: over(guild, discord.PermissionConnect)}, false},
	} {
		if got := private(tt.c); got != tt.want {
			t.Errorf("%s: %v", tt.name, got)
		}
	}
}
