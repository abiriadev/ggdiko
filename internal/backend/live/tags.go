package live

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"strings"
	"sync"

	"github.com/diamondburned/arikawa/v3/api"
	"github.com/diamondburned/arikawa/v3/discord"
	"github.com/diamondburned/arikawa/v3/gateway"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// A server tag is the few letters of a server an account wears beside
// its name. Discord sends it with the account, as "primary_guild", which
// the library's user leaves out: the tags are read from the answers that
// carry messages as they pass, and kept by account.

// serverTag is one account's tag.
type serverTag struct {
	text, badge string
	guild       discord.GuildID
}

// tagBook is the tags read so far.
type tagBook struct {
	mu   sync.Mutex
	tags map[discord.UserID]serverTag
}

func (b *tagBook) of(id discord.UserID) (serverTag, bool) {
	if b == nil {
		return serverTag{}, false
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	t, ok := b.tags[id]
	return t, ok
}

// tagged reports whether the answer to a request may carry accounts with
// their tags: the ones with messages do.
func tagged(path string) bool {
	return strings.HasSuffix(path, "/messages") || strings.HasSuffix(path, "/messages/search") ||
		strings.HasSuffix(path, "/threads/search") || strings.HasSuffix(path, "/pins") || strings.HasSuffix(path, "/mentions")
}

// maxTagged is the most of an answer that is read for tags.
const maxTagged = 16 << 20

// read reads the tags in an answer's body and gives back a body with the
// same bytes.
func (b *tagBook) read(body io.ReadCloser) io.ReadCloser {
	data, err := io.ReadAll(io.LimitReader(body, maxTagged))
	rest := io.MultiReader(bytes.NewReader(data), body)
	if err == nil && bytes.Contains(data, []byte(`"primary_guild"`)) {
		var v any
		if json.Unmarshal(data, &v) == nil {
			b.mu.Lock()
			b.walk(v)
			b.mu.Unlock()
		}
	}
	return struct {
		io.Reader
		io.Closer
	}{rest, body}
}

// walk looks through a decoded answer for accounts.
func (b *tagBook) walk(v any) {
	switch v := v.(type) {
	case []any:
		for _, e := range v {
			b.walk(e)
		}
	case map[string]any:
		if id, ok := v["id"].(string); ok {
			if _, has := v["primary_guild"]; has {
				b.note(id, v["primary_guild"])
			}
		}
		for _, e := range v {
			b.walk(e)
		}
	}
}

func (b *tagBook) note(id string, primary any) {
	sf, err := discord.ParseSnowflake(id)
	if err != nil {
		return
	}
	user := discord.UserID(sf)
	p, _ := primary.(map[string]any)
	text, _ := p["tag"].(string)
	if on, _ := p["identity_enabled"].(bool); !on || text == "" {
		// The tag was taken off.
		delete(b.tags, user)
		return
	}
	tag := serverTag{text: text}
	tag.badge, _ = p["badge"].(string)
	if g, ok := p["identity_guild_id"].(string); ok {
		if sf, err := discord.ParseSnowflake(g); err == nil {
			tag.guild = discord.GuildID(sf)
		}
	}
	if b.tags == nil {
		b.tags = map[discord.UserID]serverTag{}
	}
	b.tags[user] = tag
}

// wears sets the tag of an account to what Discord says it is now.
func (b *tagBook) wears(id discord.UserID, g *discord.PrimaryGuild) {
	if b == nil {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	t, ok := tagOf(g)
	if !ok {
		delete(b.tags, id)
		return
	}
	if b.tags == nil {
		b.tags = map[discord.UserID]serverTag{}
	}
	b.tags[id] = t
}

// tagOf is the tag an account says it wears, if it wears one.
func tagOf(g *discord.PrimaryGuild) (serverTag, bool) {
	if g == nil || g.Tag == "" || !g.GuildID.IsValid() || g.Enabled != nil && !*g.Enabled {
		return serverTag{}, false
	}
	return serverTag{guild: g.GuildID, text: g.Tag, badge: string(g.Badge)}, true
}

// keepOffered reads which tags the account's servers offer their members.
// The library's guild has no place for them, so they are read from the raw
// answer to signing in, which ningen has the library keep.
func (s *Session) keepOffered() {
	s.state.PreHandler.AddSyncHandler(func(ev *gateway.ReadyEvent) {
		offered := offeredTags(ev.RawEventBody)
		s.mu.Lock()
		s.offered = offered
		s.mu.Unlock()
	})
}

// offeredTags are the tags of the servers in the answer to signing in.
func offeredTags(ready []byte) map[discord.GuildID]serverTag {
	var a struct {
		Guilds []struct {
			ID      discord.GuildID `json:"id"`
			Profile *struct {
				Tag   string `json:"tag"`
				Badge string `json:"badge"`
			} `json:"profile"`
		} `json:"guilds"`
	}
	if err := json.Unmarshal(ready, &a); err != nil {
		slog.Debug("the tags of the servers", "err", err)
		return nil
	}
	out := map[discord.GuildID]serverTag{}
	for _, g := range a.Guilds {
		if g.Profile != nil && g.Profile.Tag != "" {
			out[g.ID] = serverTag{guild: g.ID, text: g.Profile.Tag, badge: g.Profile.Badge}
		}
	}
	return out
}

func (s *Session) ServerTags() []backend.ServerTag {
	s.mu.Lock()
	offered := s.offered
	s.mu.Unlock()
	var out []backend.ServerTag
	for _, g := range s.Guilds() {
		t, ok := offered[discord.GuildID(g.ID)]
		if ok {
			out = append(out, backend.ServerTag{Guild: g.ID, Name: g.Name, IconURL: g.IconURL, Text: t.text, Badge: t.badgeURL()})
		}
	}
	return out
}

func (s *Session) WearTag(ctx context.Context, guild backend.ID) error {
	return s.changeMe(ctx, "PUT", api.EndpointUsers+"@me/clan", map[string]any{
		"identity_guild_id": idOrNull(guild), "identity_enabled": guild.Valid(),
	})
}

// badgeURL is the address of a tag's little picture.
func (t serverTag) badgeURL() string {
	if t.badge == "" || !t.guild.IsValid() {
		return ""
	}
	return "https://cdn.discordapp.com/guild-tag-badges/" + t.guild.String() + "/" + t.badge + ".png?size=16"
}
