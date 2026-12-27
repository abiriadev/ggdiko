package live

import (
	"context"
	"slices"
	"time"

	"github.com/diamondburned/arikawa/v3/api"
	"github.com/diamondburned/arikawa/v3/discord"
	"github.com/diamondburned/arikawa/v3/gateway"
	"github.com/diamondburned/arikawa/v3/utils/httputil"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// folderOf is the folder the user keeps a server in, if any. Discord also
// lists the servers in no folder as folders, of one and with no ID.
func folderOf(folders []gateway.GuildFolder, id discord.GuildID) backend.Folder {
	for _, f := range folders {
		if f.ID != 0 && slices.Contains(f.GuildIDs, id) {
			return backend.Folder{ID: int64(f.ID), Name: f.Name, Color: uint32(max(f.Color, 0)) & 0xffffff}
		}
	}
	return backend.Folder{}
}

func (s *Session) guildMuted(id discord.GuildID) bool { return s.state.MutedState.Guild(id, false) }

func (s *Session) SetMuted(ctx context.Context, guild, channel backend.ID, m backend.Mute) error {
	setting := map[string]any{"muted": m.On}
	if m.On {
		// A window of -1 is Discord's for good.
		config := map[string]any{"selected_time_window": -1, "end_time": nil}
		if m.For > 0 {
			config["selected_time_window"] = int(m.For / time.Second)
			config["end_time"] = time.Now().Add(m.For).UTC().Format(time.RFC3339)
		}
		setting["mute_config"] = config
	}
	if channel.Valid() {
		setting = map[string]any{"channel_overrides": map[string]any{channel.String(): setting}}
	}
	where := "@me"
	if guild != backend.Home {
		where = guild.String()
	}
	return s.state.Client.WithContext(ctx).FastRequest("PATCH", api.EndpointMe+"/guilds/"+where+"/settings", httputil.WithJSONBody(setting))
}
