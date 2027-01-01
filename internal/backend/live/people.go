package live

import (
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/diamondburned/arikawa/v3/api"
	"github.com/diamondburned/arikawa/v3/discord"
	"github.com/diamondburned/arikawa/v3/utils/httputil"

	"github.com/abiriadev/ggdiko/internal/backend"
)

func relationOf(t discord.RelationshipType) backend.Relation {
	switch t {
	case discord.FriendRelationship:
		return backend.RelationFriend
	case discord.BlockedRelationship:
		return backend.RelationBlocked
	case discord.IncomingFriendRequest:
		return backend.RelationIncoming
	case discord.SentFriendRequest:
		return backend.RelationOutgoing
	}
	return backend.RelationNone
}

func (s *Session) Contacts() []backend.Contact {
	// Collect first: asking for the rest inside Each would lock twice.
	var ids []discord.UserID
	s.state.RelationshipState.Each(func(id discord.UserID, _ discord.RelationshipType) bool {
		ids = append(ids, id)
		return false
	})
	out := make([]backend.Contact, 0, len(ids))
	for _, id := range ids {
		rel, ok := s.state.RelationshipState.FullRelationship(id)
		kind := relationOf(rel.Type)
		ignored := s.stand.ignores(id)
		if !ok || kind == backend.RelationNone && !ignored || !rel.User.ID.IsValid() {
			continue
		}
		c := backend.Contact{User: s.user(rel.User, 0), Relation: kind, Ignored: ignored}
		c.Called = c.User.Name
		if nick := s.stand.nick(id); nick != "" {
			c.User.Name, c.Nickname = nick, nick
		}
		if kind == backend.RelationFriend {
			c.Status, c.Activity, c.Doing = s.presence(id)
			if p, err := s.state.PresenceStore.Presence(0, id); err == nil && p != nil {
				if now := activitiesOf(p.Activities); len(now) > 0 {
					c.Now = now[0]
				}
			}
		}
		out = append(out, c)
	}
	backend.SortContacts(out)
	return out
}

// from is the header in which the web client says which part of it a
// request comes from. It goes with requests that reach another account.
func from(context string) httputil.RequestOption {
	return httputil.WithHeaders(http.Header{
		"X-Context-Properties": {base64.StdEncoding.EncodeToString([]byte(context))},
	})
}

// befriendRefusals are Discord's words for why a friend request was not
// sent, by the code of its answer. %s is the name asked for.
var befriendRefusals = map[httputil.ErrorCode]string{
	80000: "%s is not accepting friend requests. They\u2019ll have to add you to become friends.",
	30002: "You've maxed out your friend list. Welcome to the elite 1,000 friends club!",
	80007: "You're already friends with that user!",
	20026: "Your account has limited access",
}

func (s *Session) Befriend(ctx context.Context, username, note string) error {
	body := struct {
		Username      string  `json:"username"`
		Discriminator *string `json:"discriminator"`
		Note          string  `json:"note,omitempty"`
	}{Username: username, Note: note}
	err := s.state.Client.WithContext(ctx).FastRequest("POST", api.EndpointMe+"/relationships",
		httputil.WithJSONBody(body), from(`{"location":"Add Friend"}`))
	var failed *httputil.HTTPError
	if errors.As(err, &failed) {
		if text := befriendRefusals[failed.Code]; text != "" {
			return backend.Refused(strings.Replace(text, "%s", username, 1))
		}
	}
	return err
}

func (s *Session) SetRelation(ctx context.Context, user backend.ID, r backend.Relation) error {
	client := s.state.Client.WithContext(ctx)
	path := api.EndpointMe + "/relationships/" + user.String()
	switch r {
	case backend.RelationNone:
		return client.FastRequest("DELETE", path, from(`{"location":"Friends"}`))
	case backend.RelationFriend:
		// The same request asks for a friend and accepts one who asked.
		return client.FastRequest("PUT", path, httputil.WithJSONBody(struct{}{}), from(`{"location":"User Profile"}`))
	case backend.RelationBlocked:
		return client.FastRequest("PUT", path, httputil.WithJSONBody(map[string]any{"type": discord.BlockedRelationship}),
			from(`{"location":"User Profile"}`))
	}
	return errors.New("not a relation to ask for")
}

func (s *Session) CloseDM(ctx context.Context, channel backend.ID) error {
	// The gateway says that the channel is gone.
	return s.state.Client.WithContext(ctx).FastRequest("DELETE", api.EndpointChannels+channel.String()+"?silent=false", from(`{}`))
}

func (s *Session) OpenDM(ctx context.Context, user backend.ID) (backend.ID, error) {
	if ch, err := s.state.Cabinet.CreatePrivateChannel(discord.UserID(user)); err == nil {
		return backend.ID(ch.ID), nil
	}
	var ch discord.Channel
	err := s.state.Client.WithContext(ctx).RequestJSON(&ch, "POST", api.EndpointMe+"/channels",
		httputil.WithJSONBody(map[string]any{"recipients": []string{user.String()}}), from(`{}`))
	if err != nil {
		return 0, err
	}
	if err := s.state.Cabinet.ChannelSet(&ch, false); err != nil {
		return 0, err
	}
	s.emit(backend.GuildsChanged{})
	return backend.ID(ch.ID), nil
}

func (s *Session) OpenGroup(ctx context.Context, users []backend.ID) (backend.ID, error) {
	recipients := make([]string, len(users))
	for i, u := range users {
		recipients[i] = u.String()
	}
	var ch discord.Channel
	err := s.state.Client.WithContext(ctx).RequestJSON(&ch, "POST", api.EndpointMe+"/channels",
		httputil.WithJSONBody(map[string]any{"recipients": recipients}), from(`{}`))
	if err != nil {
		return 0, err
	}
	if err := s.state.Cabinet.ChannelSet(&ch, false); err != nil {
		return 0, err
	}
	s.emit(backend.GuildsChanged{})
	return backend.ID(ch.ID), nil
}

func (s *Session) SetNote(ctx context.Context, user backend.ID, note string) error {
	return s.state.Client.WithContext(ctx).SetNote(discord.UserID(user), note)
}

// profileAnswer is Discord's answer when asked for a profile.
type profileAnswer struct {
	User        discord.User `json:"user"`
	UserProfile struct {
		Bio      string       `json:"bio"`
		Pronouns string       `json:"pronouns"`
		Banner   discord.Hash `json:"banner"`
		Accent   *uint32      `json:"accent_color"`
		// Theme is the two colors of a profile that has a theme.
		Theme  []uint32 `json:"theme_colors"`
		Effect *wornSKU `json:"profile_effect"`
	} `json:"user_profile"`
	Widgets []struct {
		Data json.RawMessage `json:"data"`
	} `json:"widgets"`
	Badges []struct {
		ID          string `json:"id"`
		Description string `json:"description"`
		Icon        string `json:"icon"`
	} `json:"badges"`
	Member *struct {
		Nick   string            `json:"nick"`
		Avatar discord.Hash      `json:"avatar"`
		Roles  []discord.RoleID  `json:"roles"`
		Joined discord.Timestamp `json:"joined_at"`
		// TimedOut is null, or past, for one who is not.
		TimedOut *time.Time `json:"communication_disabled_until"`
		// Decoration is the frame worn in this server alone.
		Decoration *discord.AvatarDecoration `json:"avatar_decoration_data"`
	} `json:"guild_member"`
	MemberProfile struct {
		Bio      string       `json:"bio"`
		Pronouns string       `json:"pronouns"`
		Banner   discord.Hash `json:"banner"`
		Theme    []uint32     `json:"theme_colors"`
		Effect   *wornSKU     `json:"profile_effect"`
	} `json:"guild_member_profile"`
	MutualGuilds []struct {
		ID   discord.GuildID `json:"id"`
		Nick string          `json:"nick"`
	} `json:"mutual_guilds"`
	MutualFriends int            `json:"mutual_friends_count"`
	Friends       []discord.User `json:"mutual_friends"`
	Private       bool           `json:"private"`
	Connections   []struct {
		Type     string `json:"type"`
		ID       string `json:"id"`
		Name     string `json:"name"`
		Verified bool   `json:"verified"`
	} `json:"connected_accounts"`
}

// does puts on a profile what is heard of the account's presence: in the
// guild, or among the friends.
func (s *Session) does(p *backend.Profile, guild discord.GuildID, user discord.UserID) {
	for _, in := range []discord.GuildID{0, guild} {
		if now, err := s.state.PresenceStore.Presence(in, user); err == nil && now != nil {
			p.Status, p.Activity = presenceStatus(now), activityLine(now.Activities)
			p.Doing, p.Activities = doingOf(now.Activities), activitiesOf(now.Activities)
		}
	}
}

func (s *Session) Glimpse(guild, user backend.ID) backend.Profile {
	var out backend.Profile
	id := discord.UserID(user)
	s.does(&out, discord.GuildID(guild), id)
	if user == s.me.ID {
		out.Status = s.Self().Status
	}
	if !guild.Valid() {
		return out
	}
	g := discord.GuildID(guild)
	if p, err := s.state.PresenceStore.Presence(g, id); err == nil && p != nil && user != s.me.ID {
		out.Status, out.Activity = presenceStatus(p), activityLine(p.Activities)
	}
	// From what is kept alone: asking would be the wait this spares.
	mem, err := s.state.Cabinet.Member(g, id)
	if err != nil || mem == nil {
		return out
	}
	out.User, out.Nick = s.user(mem.User, g), mem.Nick
	out.Joined = mem.Joined.Time()
	out.Roles = s.heldRoles(g, mem.RoleIDs)
	out.Below = s.aboveMember(g, id, mem.RoleIDs)
	return out
}

func (s *Session) Profile(ctx context.Context, guild, user backend.ID) (backend.Profile, error) {
	client := s.state.Client.WithContext(ctx)
	query := url.Values{
		"type":                      {"popout"},
		"with_mutual_guilds":        {"true"},
		"with_mutual_friends":       {"true"},
		"with_mutual_friends_count": {"true"},
	}
	if guild.Valid() {
		query.Set("guild_id", guild.String())
	}
	// The note is asked for beside the profile, as Discord's client does:
	// one after the other they took twice the time.
	noted := make(chan string, 1)
	go func() {
		var note string
		if user != s.me.ID {
			// Discord answers "not found" when there is no note.
			note, _ = client.Note(discord.UserID(user))
		}
		noted <- note
	}()
	var ans profileAnswer
	if err := client.RequestJSON(&ans, "GET", api.EndpointUsers+user.String()+"/profile?"+query.Encode()); err != nil {
		return backend.Profile{}, err
	}
	out := backend.Profile{
		User:          s.user(ans.User, 0),
		Bio:           cmp.Or(ans.MemberProfile.Bio, ans.UserProfile.Bio),
		Pronouns:      cmp.Or(ans.MemberProfile.Pronouns, ans.UserProfile.Pronouns),
		MutualFriends: max(ans.MutualFriends, len(ans.Friends)),
	}
	out.Main = out.User.Name
	if hash := cmp.Or(ans.UserProfile.Banner, ans.User.Banner); hash != "" {
		out.Banner = "https://cdn.discordapp.com/banners/" + ans.User.ID.String() + "/" + string(hash) + ".png?size=480"
	}
	switch {
	case len(ans.UserProfile.Theme) > 0:
		out.Accent = ans.UserProfile.Theme[0]&0xffffff | 1<<24
	case ans.UserProfile.Accent != nil:
		out.Accent = *ans.UserProfile.Accent&0xffffff | 1<<24
	}
	out.Theme = themeOf(ans.UserProfile.Theme)
	// What a server has of its own goes before what the account has
	// everywhere.
	if hash := ans.MemberProfile.Banner; hash != "" && guild.Valid() {
		out.Banner = cdn + "guilds/" + guild.String() + "/users/" + ans.User.ID.String() + "/banners/" + string(hash) + ".png?size=480"
	}
	if t := themeOf(ans.MemberProfile.Theme); t != [2]uint32{} {
		out.Theme, out.Accent = t, t[0]
	}
	for _, e := range []*wornSKU{ans.UserProfile.Effect, ans.MemberProfile.Effect} {
		if e != nil {
			out.Effect = backend.ID(e.SKU)
		}
	}
	for _, w := range ans.Widgets {
		if w, ok := widgetOf(w.Data); ok {
			out.Widgets = append(out.Widgets, w)
		}
	}
	if rel, ok := s.state.RelationshipState.FullRelationship(ans.User.ID); ok && rel.Type == discord.FriendRelationship {
		out.FriendsSince = rel.Since.Time()
	}
	for _, b := range ans.Badges {
		out.Badges = append(out.Badges, backend.Badge{Key: strconv.Itoa(badgeNumber(b.ID)), Name: b.Description, IconURL: cdn + "badge-icons/" + b.Icon + ".png"})
	}
	for _, f := range ans.Friends {
		out.Friends = append(out.Friends, s.user(f, 0))
	}
	s.does(&out, discord.GuildID(guild), ans.User.ID)
	if user == s.me.ID {
		// Its own presence is not told to it: it knows what it shows.
		out.Status = s.Self().Status
	}
	if ans.Member != nil {
		out.User, out.Nick = asMember(out.User, discord.GuildID(guild), ans.Member.Nick, ans.Member.Avatar), ans.Member.Nick
		out.Joined = ans.Member.Joined.Time()
		out.Roles = s.heldRoles(discord.GuildID(guild), ans.Member.Roles)
		out.Below = s.aboveMember(discord.GuildID(guild), ans.User.ID, ans.Member.Roles)
		if t := ans.Member.TimedOut; t != nil && t.After(time.Now()) {
			out.TimedOut = *t
		}
		if d := decorationURL(ans.Member.Decoration); d != "" {
			out.User.Decoration = d
		}
	}
	for _, c := range ans.Connections {
		out.Connections = append(out.Connections, backend.Connection{Kind: c.Type, Name: c.Name, ID: c.ID, Verified: c.Verified})
	}
	out.NameStyle = nameStyle(ans.User.DisplayNameStyles)

	for _, g := range ans.MutualGuilds {
		if known, err := s.state.Cabinet.Guild(g.ID); err == nil {
			out.Mutual = append(out.Mutual, backend.MutualGuild{
				ID: backend.ID(g.ID), Name: known.Name, IconURL: sized(known.IconURLWithType(discord.PNGImage), 128), Nick: g.Nick,
			})
		}
	}
	// They stand as on the rail.
	s.mu.Lock()
	order := s.order
	s.mu.Unlock()
	slices.SortStableFunc(out.Mutual, func(a, b backend.MutualGuild) int {
		return cmp.Or(cmp.Compare(guildRank(order, discord.GuildID(a.ID)), guildRank(order, discord.GuildID(b.ID))), cmp.Compare(b.ID, a.ID))
	})
	out.Private = ans.Private
	if d := ans.User.Discriminator; ans.User.Bot && d != "" && d != "0" && d != "0000" {
		out.Discrim = d
	}
	select {
	case out.Note = <-noted:
	case <-ctx.Done():
	}
	return out, nil
}

// heldRoles names roles of a guild's, the highest first.
func (s *Session) heldRoles(guild discord.GuildID, held []discord.RoleID) []backend.Role {
	roles, _ := s.state.Cabinet.Roles(guild)
	roles = slices.DeleteFunc(slices.Clone(roles), func(r discord.Role) bool { return !slices.Contains(held, r.ID) })
	slices.SortFunc(roles, func(a, b discord.Role) int { return rank(b, a) })
	st := s.standing(guild)
	out := make([]backend.Role, len(roles))
	for i, r := range roles {
		out[i] = st.role(r)
	}
	return out
}
