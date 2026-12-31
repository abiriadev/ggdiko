package live

import (
	"context"
	"net/url"

	"github.com/diamondburned/arikawa/v3/api"
	"github.com/diamondburned/arikawa/v3/discord"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// tinted is a color of a profile as the backend has it: with the bit
// that tells black from none.
func tinted(c uint32) uint32 { return c&0xffffff | 1<<24 }

// themeOf are the two colors of a profile's theme, or zeros.
func themeOf(colors []uint32) [2]uint32 {
	if len(colors) < 2 {
		return [2]uint32{}
	}
	return [2]uint32{tinted(colors[0]), tinted(colors[1])}
}

func (s *Session) OwnProfile(ctx context.Context, guild backend.ID) (backend.OwnProfile, error) {
	query := url.Values{"with_mutual_guilds": {"false"}, "with_mutual_friends": {"false"}}
	if guild.Valid() {
		query.Set("guild_id", guild.String())
	}
	type profile struct {
		Bio      string       `json:"bio"`
		Pronouns string       `json:"pronouns"`
		Banner   discord.Hash `json:"banner"`
		Accent   *uint32      `json:"accent_color"`
		Theme    []uint32     `json:"theme_colors"`
		Effect   *wornSKU     `json:"profile_effect"`
	}
	var a struct {
		User        discord.User `json:"user"`
		UserProfile profile      `json:"user_profile"`
		Member      *struct {
			Nick   string       `json:"nick"`
			Avatar discord.Hash `json:"avatar"`
			worn
		} `json:"guild_member"`
		MemberProfile profile `json:"guild_member_profile"`
	}
	if err := s.ask(ctx, &a, "GET", api.EndpointUsers+s.me.ID.String()+"/profile?"+query.Encode(), nil); err != nil {
		return backend.OwnProfile{}, err
	}
	me := a.User.ID.String()
	if guild.Valid() {
		p := a.MemberProfile
		out := backend.OwnProfile{Pronouns: p.Pronouns, Bio: p.Bio, Theme: themeOf(p.Theme), Effect: p.Effect.id()}
		if a.Member != nil {
			a.Member.put(&out)
			out.Name = a.Member.Nick
			if a.Member.Avatar != "" {
				out.AvatarURL = asMember(backend.User{ID: s.me.ID}, discord.GuildID(guild), "", a.Member.Avatar).AvatarURL
			}
		}
		if p.Banner != "" {
			out.BannerURL = cdn + "guilds/" + guild.String() + "/users/" + me + "/banners/" + string(p.Banner) + ".png?size=480"
		}
		return out, nil
	}
	p := a.UserProfile
	out := backend.OwnProfile{
		Name: a.User.DisplayName, Pronouns: p.Pronouns, Bio: p.Bio, Theme: themeOf(p.Theme),
		AvatarURL: s.user(a.User, 0).AvatarURL, Effect: p.Effect.id(),
	}
	if hash := p.Banner; hash != "" {
		out.BannerURL = cdn + "banners/" + me + "/" + string(hash) + ".png?size=480"
	}
	if p.Accent != nil {
		out.Accent = tinted(*p.Accent)
	}
	worn{a.User.AvatarDecoration, a.User.Collectibles, a.User.DisplayNameStyles}.put(&out)
	return out, nil
}

// worn is what an account wears, everywhere or as a member of a server.
type worn struct {
	Decoration   *discord.AvatarDecoration  `json:"avatar_decoration_data"`
	Collectibles *discord.Collectibles      `json:"collectibles"`
	Style        *discord.DisplayNameStyles `json:"display_name_styles"`
}

func (w worn) put(out *backend.OwnProfile) {
	if w.Decoration != nil {
		out.Decoration = backend.ID(w.Decoration.SKUID)
	}
	if w.Collectibles != nil && w.Collectibles.Nameplate != nil {
		out.Nameplate = backend.ID(w.Collectibles.Nameplate.SKUID)
	}
	out.Style = nameStyle(w.Style)
}

// nameStyle is a style of a name as the backend has it.
func nameStyle(st *discord.DisplayNameStyles) backend.NameStyle {
	if st == nil {
		return backend.NameStyle{}
	}
	out := backend.NameStyle{Font: st.FontID, Effect: st.EffectID}
	for _, c := range st.Colors {
		out.Colors = append(out.Colors, uint32(c)&0xffffff)
	}
	return out
}

// profilePatches are what to send to change a profile: about the account
// or the member, and about its profile. Either is nil if nothing of it
// changes.
func profilePatches(guild backend.ID, e backend.ProfileEdit) (who, profile map[string]any) {
	who, profile = map[string]any{}, map[string]any{}
	picture := func(data []byte) any {
		if len(data) == 0 {
			return nil
		}
		return inline(data)
	}
	if e.Name != nil {
		key := "global_name"
		if guild.Valid() {
			key = "nick"
		}
		who[key] = *e.Name
	}
	if e.Avatar != nil {
		who["avatar"] = picture(*e.Avatar)
	}
	if e.Decoration != nil {
		who["avatar_decoration_sku_id"] = idOrNull(*e.Decoration)
	}
	if e.Nameplate != nil {
		if !guild.Valid() {
			who["nameplate_sku_id"] = idOrNull(*e.Nameplate)
		} else if e.Nameplate.Valid() {
			who["collectibles"] = map[string]any{"nameplate": map[string]any{"sku_id": e.Nameplate.String()}}
		} else {
			who["collectibles"] = map[string]any{"nameplate": nil}
		}
	}
	if st := e.Style; st != nil {
		who["display_name_font_id"], who["display_name_effect_id"], who["display_name_colors"] = st.Font, st.Effect, append([]uint32{}, st.Colors...)
		if st.Equal(backend.NameStyle{}) {
			who["display_name_font_id"], who["display_name_effect_id"], who["display_name_colors"] = nil, nil, nil
		}
	}
	if e.Pronouns != nil {
		profile["pronouns"] = *e.Pronouns
	}
	if e.Bio != nil {
		profile["bio"] = *e.Bio
	}
	if e.Banner != nil {
		profile["banner"] = picture(*e.Banner)
	}
	if e.Accent != nil && !guild.Valid() {
		profile["accent_color"] = nil
		if *e.Accent != 0 {
			profile["accent_color"] = *e.Accent & 0xffffff
		}
	}
	if e.Theme != nil {
		profile["theme_colors"] = nil
		if t := *e.Theme; t != [2]uint32{} {
			profile["theme_colors"] = []uint32{t[0] & 0xffffff, t[1] & 0xffffff}
		}
	}
	if len(who) == 0 {
		who = nil
	}
	if len(profile) == 0 {
		profile = nil
	}
	return who, profile
}

func (s *Session) EditProfile(ctx context.Context, guild backend.ID, e backend.ProfileEdit) error {
	who, profile := profilePatches(guild, e)
	whoPath, profilePath := api.EndpointUsers+"@me", api.EndpointUsers+"@me/profile"
	if guild.Valid() {
		whoPath, profilePath = guildPath(guild)+"/members/@me", guildPath(guild)+"/profile/@me"
	}
	if who != nil {
		if guild.Valid() {
			if err := s.ask(ctx, nil, "PATCH", whoPath, who); err != nil {
				return err
			}
		} else if err := s.patchMe(ctx, who); err != nil {
			return err
		}
	}
	if profile != nil {
		return s.ask(ctx, nil, "PATCH", profilePath, profile)
	}
	return nil
}

// purchase is something bought in the shop: a product with the things it
// holds, or a group of its variants.
type purchase struct {
	Name  string            `json:"name"`
	At    discord.Timestamp `json:"purchased_at"`
	Items []struct {
		Type  int               `json:"type"`
		SKU   discord.Snowflake `json:"sku_id"`
		Asset string            `json:"asset"`
		Label string            `json:"label"`
		// Palette names the colors of a nameplate.
		Palette string `json:"palette"`
	} `json:"items"`
	Variants []purchase `json:"variants"`
}

// collectibles are the things to wear of what was bought.
func collectibles(list []purchase) []backend.Collectible {
	var out []backend.Collectible
	for _, p := range list {
		for _, it := range p.Items {
			c := backend.Collectible{ID: backend.ID(it.SKU), Kind: backend.CollectibleKind(it.Type), Name: p.Name, At: p.At.Time()}
			switch c.Kind {
			case backend.CollectibleDecoration:
				c.Picture = decorationURL(&discord.AvatarDecoration{Asset: it.Asset})
			case backend.CollectibleNameplate:
				c.Picture = nameplateURL(&discord.Collectibles{Nameplate: &discord.Nameplate{Asset: it.Asset}})
				c.Color = plateColors[it.Palette]
			default:
				continue // an effect of the profile, which this client does not draw
			}
			out = append(out, c)
		}
		out = append(out, collectibles(p.Variants)...)
	}
	return out
}

func (s *Session) Collectibles(ctx context.Context) ([]backend.Collectible, error) {
	var list []purchase
	if err := s.ask(ctx, &list, "GET", api.EndpointUsers+"@me/collectibles-purchases?variants_return_style=2", nil); err != nil {
		return nil, err
	}
	return collectibles(list), nil
}

// patchMe changes the account itself, and keeps what Discord answers it
// is now.
func (s *Session) patchMe(ctx context.Context, body map[string]any) error {
	return s.changeMe(ctx, "PATCH", api.EndpointUsers+"@me", body)
}

// changeMe asks for a change that Discord answers with the account as it
// then is.
func (s *Session) changeMe(ctx context.Context, method, path string, body map[string]any) error {
	var now discord.User
	if err := s.ask(ctx, &now, method, path, body); err != nil {
		return err
	}
	s.nowMe(now)
	return nil
}

// nowMe keeps what Discord says the account is now.
func (s *Session) nowMe(now discord.User) {
	if !now.ID.IsValid() {
		return
	}
	s.tags.wears(now.ID, now.PrimaryGuild)
	me := s.user(now, 0)
	s.mu.Lock()
	s.me = me
	s.mu.Unlock()
	s.emit(backend.SelfChanged{})
}
