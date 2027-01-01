package live

import (
	"context"
	"errors"
	"net/url"
	"slices"
	"strconv"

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

func (s *Session) Discover(ctx context.Context, q backend.DiscoverQuery) ([]backend.Discovered, int, error) {
	args := url.Values{"offset": {strconv.Itoa(q.Offset)}, "limit": {strconv.Itoa(backend.DiscoverPage)}}
	path := api.Endpoint + "discoverable-guilds"
	if q.Search != "" {
		path += "/search"
		args.Set("query", q.Search)
		args.Set("with_counts", "true")
	} else if q.Category != backend.DiscoverHome {
		args.Set("categories", strconv.Itoa(int(q.Category)))
	}
	var ans struct {
		Guilds []discoverable `json:"guilds"`
		Total  int            `json:"total"`
		// A search counts under another name.
		Found int `json:"total_count"`
	}
	if err := s.state.Client.WithContext(ctx).RequestJSON(&ans, "GET", path+"?"+args.Encode()); err != nil {
		return nil, 0, err
	}
	out := make([]backend.Discovered, len(ans.Guilds))
	for i, g := range ans.Guilds {
		out[i] = g.discovered()
	}
	return out, max(ans.Total, ans.Found), nil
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
		if t.EmojiID != "" {
			t.Emoji = "" // one of the server's own, which the card does not picture
		}
		out.Traits = append(out.Traits, backend.Trait{Emoji: t.Emoji, Label: t.Label})
	}
	if card.Icon != "" {
		out.IconURL = cdn + "icons/" + guild.String() + "/" + card.Icon + ".png?size=128"
	}
	if card.Banner != "" {
		out.BannerURL = cdn + "discovery-splashes/" + guild.String() + "/" + card.Banner + ".jpg?size=600"
	}
	return out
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
