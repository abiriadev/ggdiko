package live

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"sync"

	"github.com/diamondburned/arikawa/v3/discord"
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

// badgeURL is the address of a tag's little picture.
func (t serverTag) badgeURL() string {
	if t.badge == "" || !t.guild.IsValid() {
		return ""
	}
	return "https://cdn.discordapp.com/guild-tag-badges/" + t.guild.String() + "/" + t.badge + ".png?size=16"
}
