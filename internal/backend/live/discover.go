package live

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/diamondburned/arikawa/v3/api"
	"github.com/diamondburned/arikawa/v3/discord"
	"github.com/diamondburned/arikawa/v3/utils/httputil"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// discoverable is a server as Discover answers with it.
type discoverable struct {
	ID          discord.GuildID `json:"id"`
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Icon        string          `json:"icon"`
	Banner      string          `json:"banner"`
	Splash      string          `json:"splash"`
	Discovery   string          `json:"discovery_splash"`
	Features    []string        `json:"features"`
	Online      int             `json:"approximate_presence_count"`
	Members     int             `json:"approximate_member_count"`
}

const cdn = "https://cdn.discordapp.com/"

func (d discoverable) discovered() backend.Discovered {
	id := strconv.FormatUint(uint64(d.ID), 10)
	out := backend.Discovered{
		ID: backend.ID(d.ID), Name: d.Name, Description: d.Description, Online: d.Online, Members: d.Members,
		Verified: slices.Contains(d.Features, "VERIFIED"), Partnered: slices.Contains(d.Features, "PARTNERED"),
	}
	if d.Icon != "" {
		out.IconURL = cdn + "icons/" + id + "/" + d.Icon + ".png?size=128"
	}
	// The picture Discord shows over a server's card.
	switch {
	case d.Discovery != "":
		out.BannerURL = cdn + "discovery-splashes/" + id + "/" + d.Discovery + ".jpg?size=600"
	case d.Splash != "":
		out.BannerURL = cdn + "splashes/" + id + "/" + d.Splash + ".jpg?size=600"
	case d.Banner != "":
		out.BannerURL = cdn + "banners/" + id + "/" + d.Banner + ".png?size=600"
	}
	return out
}

// discoverKinds are the names of the categories Discover sorts servers
// into, which Discord tells apart from what it finds.
func (s *Session) discoverKinds(ctx context.Context) map[int]string {
	s.kindsMu.Lock()
	defer s.kindsMu.Unlock()
	if s.kinds == nil {
		var all []struct {
			ID   int             `json:"id"`
			Name json.RawMessage `json:"name"`
		}
		if s.ask(ctx, &all, "GET", api.Endpoint+"discovery/categories?locale=en-US", nil) != nil {
			return nil
		}
		s.kinds = map[int]string{}
		for _, k := range all {
			// The name is by itself, or with those of other languages.
			var name string
			if json.Unmarshal(k.Name, &name) != nil {
				var names struct {
					Default string `json:"default"`
				}
				_ = json.Unmarshal(k.Name, &names)
				name = names.Default
			}
			s.kinds[k.ID] = name
		}
	}
	return s.kinds
}

func (s *Session) Discover(ctx context.Context, q backend.DiscoverQuery) (backend.DiscoverFound, error) {
	args, path := url.Values{"offset": {strconv.Itoa(q.Offset)}}, api.Endpoint+"discoverable-guilds"
	if q.Search != "" {
		path += "/search"
		args.Set("query", q.Search)
		args.Set("limit", strconv.Itoa(backend.DiscoverPage))
		args.Set("language_code", cmp.Or(q.Language, "en"))
		args.Set("with_counts", strconv.FormatBool(q.Offset == 0))
		if q.Category != backend.DiscoverHome {
			args.Set("category_id", strconv.Itoa(int(q.Category)))
		}
	} else {
		args.Set("limit", strconv.Itoa(backend.DiscoverFeatured))
		if q.Category != backend.DiscoverHome {
			args.Set("categories", strconv.Itoa(int(q.Category)))
		}
	}
	var ans struct {
		Guilds []discoverable `json:"guilds"`
		Total  int            `json:"total"`
		// A search counts under another name.
		Found int `json:"total_count"`
		Kinds []struct {
			ID    string `json:"id"`
			Count int    `json:"count"`
		} `json:"categories"`
	}
	if err := s.state.Client.WithContext(ctx).RequestJSON(&ans, "GET", path+"?"+args.Encode()); err != nil {
		return backend.DiscoverFound{}, err
	}
	out := backend.DiscoverFound{Servers: make([]backend.Discovered, len(ans.Guilds)), Total: max(ans.Total, ans.Found)}
	for i, g := range ans.Guilds {
		out.Servers[i] = g.discovered()
	}
	if len(ans.Kinds) > 0 {
		names := s.discoverKinds(ctx)
		for _, k := range ans.Kinds {
			id, err := strconv.Atoi(k.ID)
			if name := names[id]; err == nil && name != "" {
				out.Kinds = append(out.Kinds, backend.DiscoverKind{Category: backend.DiscoverCategory(id), Name: name, Count: k.Count})
			} else if id == -1 {
				out.Kinds = append(out.Kinds, backend.DiscoverKind{Name: "All", Count: k.Count})
			}
		}
	}
	return out, nil
}

// guildCard is what Discord tells of a server to those outside.
type guildCard struct {
	ID          discord.GuildID `json:"id"`
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Icon        string          `json:"icon_hash"`
	Banner      string          `json:"custom_banner_hash"`
	Members     int             `json:"member_count"`
	Online      int             `json:"online_count"`
	Tag         string          `json:"tag"`
	Badge       string          `json:"badge_hash"`
	Features    []string        `json:"features"`
	Traits      []cardTrait     `json:"traits"`
	Color       string          `json:"brand_color_primary"`
	Visibility  int             `json:"visibility"`
}

type cardTrait struct {
	Emoji    string `json:"emoji_name"`
	EmojiID  string `json:"emoji_id"`
	Label    string `json:"label"`
	Position int    `json:"position"`
}

func (card guildCard) discovered(guild backend.ID) backend.Discovered {
	out := backend.Discovered{
		ID: guild, Name: card.Name, Description: card.Description, Online: card.Online, Members: card.Members,
		Verified: slices.Contains(card.Features, "VERIFIED"), Partnered: slices.Contains(card.Features, "PARTNERED"),
		Discoverable: slices.Contains(card.Features, "DISCOVERABLE"),
		Tag:          card.Tag, TagBadge: serverTag{guild: discord.GuildID(guild), text: card.Tag, badge: card.Badge}.badgeURL(),
	}
	slices.SortStableFunc(card.Traits, func(a, b cardTrait) int { return a.Position - b.Position })
	for _, t := range card.Traits {
		if t.Label == "" {
			continue
		}
		own, _ := strconv.ParseUint(t.EmojiID, 10, 64)
		out.Traits = append(out.Traits, backend.Trait{Emoji: t.Emoji, Label: t.Label, EmojiID: backend.ID(own)})
	}
	if c, err := strconv.ParseUint(strings.TrimPrefix(card.Color, "#"), 16, 24); err == nil {
		out.Color = uint32(c)
	}
	out.Private = card.Visibility == privateCard
	if card.Icon != "" {
		out.IconURL = cdn + "icons/" + guild.String() + "/" + card.Icon + ".png?size=128"
	}
	if card.Banner != "" {
		out.BannerURL = cdn + "discovery-splashes/" + guild.String() + "/" + card.Banner + ".jpg?size=600"
	}
	return out
}

// Who sees the card of a server.
const (
	publicCard  = 1
	privateCard = 2
)

// profilePatch is what to send Discord to turn was into now.
func profilePatch(was, now backend.GuildProfile) map[string]any {
	patch := map[string]any{}
	if was.Name != now.Name {
		patch["name"] = now.Name
	}
	if was.Description != now.Description {
		patch["description"] = now.Description
	}
	if was.Color != now.Color {
		patch["brand_color_primary"] = nil
		if now.Color != 0 {
			patch["brand_color_primary"] = fmt.Sprintf("#%06x", now.Color)
		}
	}
	if was.Private != now.Private {
		patch["visibility"] = publicCard
		if now.Private {
			patch["visibility"] = privateCard
		}
	}
	if now.NewIcon {
		patch["icon"] = inline(now.Icon)
	}
	if !slices.Equal(was.Traits, now.Traits) {
		traits := []map[string]any{}
		for i, t := range now.Traits {
			one := map[string]any{"label": t.Label, "position": i}
			if t.Emoji != "" {
				one["emoji_name"] = t.Emoji
			}
			if t.EmojiID.Valid() {
				one["emoji_id"] = t.EmojiID.String()
			}
			traits = append(traits, one)
		}
		patch["traits"] = traits
	}
	return patch
}

func (s *Session) SetGuildProfile(ctx context.Context, guild backend.ID, was, now backend.GuildProfile) error {
	patch := profilePatch(was, now)
	if len(patch) == 0 {
		return nil
	}
	return s.ask(ctx, nil, "PATCH", guildPath(guild)+"/profile", patch)
}

func (s *Session) GuildCard(ctx context.Context, guild backend.ID) (backend.Discovered, error) {
	var card guildCard
	if err := s.ask(ctx, &card, "GET", guildPath(guild)+"/profile", nil); err != nil {
		return backend.Discovered{}, err
	}
	return card.discovered(guild), nil
}

func (s *Session) Invited(ctx context.Context, code string) (backend.Discovered, error) {
	var in struct {
		Guild   discoverable `json:"guild"`
		Profile guildCard    `json:"profile"`
		Members int          `json:"approximate_member_count"`
		Online  int          `json:"approximate_presence_count"`
	}
	err := s.ask(ctx, &in, "GET", api.EndpointInvites+url.PathEscape(code)+"?with_counts=true&with_expiration=true", nil)
	if err != nil {
		var status *httputil.HTTPError
		if errors.As(err, &status) && status.Status == 404 {
			err = nil
		}
		return backend.Discovered{}, err
	}
	out := in.Guild.discovered()
	if in.Profile.ID.IsValid() {
		out = in.Profile.discovered(backend.ID(in.Profile.ID))
	}
	out.Discoverable = slices.Contains(in.Guild.Features, "DISCOVERABLE")
	out.Members, out.Online = max(out.Members, in.Members), max(out.Online, in.Online)
	return out, nil
}

func (s *Session) StickerSource(ctx context.Context, id backend.ID) (backend.StickerHome, error) {
	var of struct {
		Pack discord.Snowflake `json:"pack_id"`
	}
	known := func(err error) error {
		var status *httputil.HTTPError
		if errors.As(err, &status) && status.Status == 404 {
			return nil // of a server that is not open to all
		}
		return err
	}
	if err := s.ask(ctx, &of, "GET", api.Endpoint+"stickers/"+id.String(), nil); err != nil {
		return backend.StickerHome{}, known(err)
	}
	if of.Pack.IsValid() {
		var pack struct {
			Name string `json:"name"`
		}
		err := s.ask(ctx, &pack, "GET", api.Endpoint+"sticker-packs/"+of.Pack.String(), nil)
		return backend.StickerHome{Pack: pack.Name}, err
	}
	var in struct {
		discoverable
		Stickers []discord.Sticker `json:"stickers"`
	}
	if err := s.ask(ctx, &in, "GET", api.Endpoint+"stickers/"+id.String()+"/guild", nil); err != nil {
		return backend.StickerHome{}, known(err)
	}
	out := backend.StickerHome{Place: in.discovered()}
	out.Place.Discoverable = true
	for _, st := range in.Stickers {
		if st.Available {
			out.Others = append(out.Others, sticker(st.ID, st.Name, st.FormatType))
		}
	}
	return out, nil
}

func (s *Session) EmojiSource(ctx context.Context, emoji backend.ID) (backend.Discovered, []backend.Emoji, error) {
	var in struct {
		Guild *struct {
			discoverable
			Emojis []discord.Emoji `json:"emojis"`
		} `json:"guild"`
	}
	if err := s.ask(ctx, &in, "GET", api.Endpoint+"emojis/"+emoji.String()+"/source", nil); err != nil {
		var status *httputil.HTTPError
		if errors.As(err, &status) && status.Status == 404 {
			err = nil // an unknown server: one that is not open to all
		}
		return backend.Discovered{}, nil, err
	}
	if in.Guild == nil {
		return backend.Discovered{}, nil, nil
	}
	out := in.Guild.discovered()
	out.Discoverable = true
	var others []backend.Emoji
	for _, e := range in.Guild.Emojis {
		if e.Available {
			others = append(others, backend.Emoji{ID: backend.ID(e.ID), Name: e.Name, Animated: e.Animated})
		}
	}
	return out, others, nil
}
