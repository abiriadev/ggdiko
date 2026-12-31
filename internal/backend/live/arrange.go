package live

import (
	"cmp"
	"context"
	"encoding/base64"
	"net/http"
	"slices"

	"github.com/diamondburned/arikawa/v3/api"
	"github.com/diamondburned/arikawa/v3/discord"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// inline is a picture as Discord takes one in JSON, or null for none.
func inline(picture []byte) any {
	if len(picture) == 0 {
		return nil
	}
	return "data:" + http.DetectContentType(picture) + ";base64," + base64.StdEncoding.EncodeToString(picture)
}

func (s *Session) SetGuildIcon(ctx context.Context, guild backend.ID, picture []byte) error {
	return s.ask(ctx, nil, "PATCH", api.EndpointGuilds+guild.String(), map[string]any{"icon": inline(picture)})
}

// shelf is which channels a channel is counted among: Discord numbers the
// categories, those to write in and those to speak in apart.
func shelf(c discord.Channel) int {
	switch c.Type {
	case discord.GuildCategory:
		return 0
	case discord.GuildVoice, discord.GuildStageVoice:
		return 2
	}
	return 1
}

// placed are the changes that bring the channels of a guild in an order.
// The channels the order leaves out, being hidden from the account, keep
// their places between the others.
func placed(all []discord.Channel, order []backend.Place) []map[string]any {
	byID := map[backend.ID]discord.Channel{}
	for _, c := range all {
		byID[backend.ID(c.ID)] = c
	}
	at := func(id discord.ChannelID) int { // no category is before them all
		if c, ok := byID[backend.ID(id)]; ok {
			return c.Position
		}
		return -1
	}
	out := []map[string]any{}
	for i := range 3 {
		var now []discord.Channel
		for _, c := range all {
			if shelf(c) == i && !slices.Contains(threadTypes, c.Type) {
				now = append(now, c)
			}
		}
		slices.SortFunc(now, func(a, b discord.Channel) int {
			return cmp.Or(cmp.Compare(at(a.ParentID), at(b.ParentID)), cmp.Compare(a.Position, b.Position), cmp.Compare(a.ID, b.ID))
		})
		var next []backend.Place
		for _, p := range order {
			if c, ok := byID[p.ID]; ok && shelf(c) == i {
				next = append(next, p)
			}
		}
		moved, seen := false, 0
		var changes []map[string]any
		for position, c := range now {
			if !slices.ContainsFunc(next, func(p backend.Place) bool { return p.ID == backend.ID(c.ID) }) {
				continue
			}
			p := next[seen]
			seen++
			was := byID[p.ID]
			moved = moved || p.ID != backend.ID(c.ID) || p.Parent != idOf(was.ParentID)
			change := map[string]any{"id": p.ID.String(), "position": position}
			if p.Parent != idOf(was.ParentID) {
				change["parent_id"] = nil
				if p.Parent.Valid() {
					change["parent_id"] = p.Parent.String()
				}
				if p.Sync {
					change["lock_permissions"] = true
				}
			} else if was.Position == position {
				continue
			}
			changes = append(changes, change)
		}
		if moved {
			out = append(out, changes...)
		}
	}
	return out
}

func (s *Session) MoveChannels(ctx context.Context, guild backend.ID, order []backend.Place) error {
	all, err := s.state.Cabinet.Channels(discord.GuildID(guild))
	if err != nil {
		return err
	}
	for _, changes := range oneMove(placed(all, order)) {
		if err := s.ask(ctx, nil, "PATCH", api.EndpointGuilds+guild.String()+"/channels", changes); err != nil {
			return err
		}
	}
	return nil
}

// oneMove splits changes into requests Discord takes: only one channel in
// each may go to another category. The last request puts all in order.
func oneMove(changes []map[string]any) [][]map[string]any {
	var out [][]map[string]any
	var rest []map[string]any
	for _, c := range changes {
		if _, moves := c["parent_id"]; moves {
			out = append(out, []map[string]any{c})
		}
		rest = append(rest, map[string]any{"id": c["id"], "position": c["position"]})
	}
	switch {
	case len(changes) == 0:
		return nil
	case len(out) < 2:
		return [][]map[string]any{changes}
	}
	return append(out, rest)
}

func (s *Session) MoveRoles(ctx context.Context, guild backend.ID, order []backend.ID) error {
	roles, err := s.state.Cabinet.Roles(discord.GuildID(guild))
	if err != nil {
		return err
	}
	var changes []map[string]any
	for i, id := range order {
		// Everyone's role is at 0, and stays there.
		position := len(order) - i
		for _, r := range roles {
			if backend.ID(r.ID) == id && r.Position != position {
				changes = append(changes, map[string]any{"id": id.String(), "position": position})
			}
		}
	}
	if len(changes) == 0 {
		return nil
	}
	return s.ask(ctx, nil, "PATCH", api.EndpointGuilds+guild.String()+"/roles", changes)
}

func (s *Session) Nickname(guild backend.ID) string {
	m, err := s.state.Cabinet.Member(discord.GuildID(guild), discord.UserID(s.me.ID))
	if err != nil {
		return ""
	}
	return m.Nick
}

func (s *Session) SetNickname(ctx context.Context, guild, user backend.ID, nick string) error {
	path := memberPath(guild, user)
	if user == s.me.ID {
		path = api.EndpointGuilds + guild.String() + "/members/@me"
	}
	var now discord.Member
	if err := s.ask(ctx, &now, "PATCH", path, map[string]any{"nick": nick}); err != nil {
		return err
	}
	// Discord tells of the change only those who watch the member.
	if !now.User.ID.IsValid() {
		return nil
	}
	if err := s.state.Cabinet.MemberSet(discord.GuildID(guild), &now, true); err != nil {
		return err
	}
	s.named(discord.GuildID(guild), now)
	return nil
}

func emojiPath(guild, emoji backend.ID) string {
	return api.EndpointGuilds + guild.String() + "/emojis/" + emoji.String()
}

func (s *Session) AddEmoji(ctx context.Context, guild backend.ID, name string, picture []byte) error {
	return s.ask(ctx, nil, "POST", api.EndpointGuilds+guild.String()+"/emojis", map[string]any{"name": name, "image": inline(picture)})
}

func (s *Session) RenameEmoji(ctx context.Context, guild, emoji backend.ID, name string) error {
	return s.ask(ctx, nil, "PATCH", emojiPath(guild, emoji), map[string]any{"name": name})
}

func (s *Session) DeleteEmoji(ctx context.Context, guild, emoji backend.ID) error {
	return s.ask(ctx, nil, "DELETE", emojiPath(guild, emoji), nil)
}
