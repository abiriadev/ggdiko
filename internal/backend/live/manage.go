package live

import (
	"cmp"
	"context"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"time"

	"github.com/diamondburned/arikawa/v3/api"
	"github.com/diamondburned/arikawa/v3/discord"
	"github.com/diamondburned/arikawa/v3/utils/httputil"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// ask makes a request with a JSON body, if any, and reads the answer into
// out, if any.
func (s *Session) ask(ctx context.Context, out any, method, path string, body any, opts ...httputil.RequestOption) error {
	client := s.state.Client.WithContext(ctx)
	if body != nil {
		opts = append(opts, httputil.WithJSONBody(body))
	}
	if out == nil {
		return client.FastRequest(method, path, opts...)
	}
	return client.RequestJSON(out, method, path, opts...)
}

// because gives the reason for a request, for the server's audit log.
func because(reason string) httputil.RequestOption {
	header := http.Header{}
	if reason != "" {
		header.Set("X-Audit-Log-Reason", url.PathEscape(reason))
	}
	return httputil.WithHeaders(header)
}

// standing is where the account stands in a guild.
type standing struct {
	owner bool
	may   backend.Permissions
	top   discord.Role // its highest role
}

func (s *Session) standing(guild discord.GuildID) standing {
	g, err := s.state.Cabinet.Guild(guild)
	if err != nil {
		return standing{}
	}
	me, err := s.state.Cabinet.Me()
	if err != nil {
		return standing{}
	}
	if g.OwnerID == me.ID {
		return standing{owner: true, may: backend.MayAll}
	}
	member, err := s.state.Cabinet.Member(guild, me.ID)
	if err != nil {
		return standing{}
	}
	roles, _ := s.state.Cabinet.Roles(guild)
	out := standing{top: topRole(roles, member.RoleIDs)}
	out.may = backend.Permissions(discord.CalcOverrides(*g, discord.Channel{}, *member, roles))
	if out.may.Has(backend.MayAdminister) {
		out.may = backend.MayAll
	}
	return out
}

// rank orders roles, the lowest first. Of two in the same place the older
// one is higher.
func rank(a, b discord.Role) int {
	return cmp.Or(cmp.Compare(a.Position, b.Position), cmp.Compare(b.ID, a.ID))
}

// topRole is the highest of the roles held, or none.
func topRole(roles []discord.Role, held []discord.RoleID) discord.Role {
	var top discord.Role
	for _, r := range roles {
		if slices.Contains(held, r.ID) && (!top.ID.IsValid() || rank(r, top) > 0) {
			top = r
		}
	}
	return top
}

// above reports whether the account ranks above a role, where no role
// ranks lowest.
func (st standing) above(r discord.Role) bool {
	return st.owner || st.top.ID.IsValid() && (!r.ID.IsValid() || rank(st.top, r) > 0)
}

// aboveMember is whether the account ranks above a member of a guild.
func (s *Session) aboveMember(guild discord.GuildID, user discord.UserID, held []discord.RoleID) bool {
	g, err := s.state.Cabinet.Guild(guild)
	if err != nil || g.OwnerID == user {
		return false
	}
	roles, _ := s.state.Cabinet.Roles(guild)
	return s.standing(guild).above(topRole(roles, held))
}

func (st standing) role(r discord.Role) backend.Role {
	out := backend.Role{
		ID: backend.ID(r.ID), Name: r.Name, Color: uint32(max(r.Color, 0)) & 0xffffff,
		Permissions: backend.Permissions(r.Permissions), Hoist: r.Hoist, Mentionable: r.Mentionable, Managed: r.Managed,
		Below: st.above(r),
	}
	out.Color2, out.Color3 = roleColors(r)
	switch {
	case r.Icon != "":
		out.Icon = sized(r.IconURL(), 32)
	default:
		out.Icon = r.UnicodeEmoji
	}
	return out
}

func (s *Session) Everyone(guild backend.ID) backend.Role {
	r, err := s.state.Cabinet.Role(discord.GuildID(guild), discord.RoleID(guild))
	if err != nil {
		return backend.Role{}
	}
	return s.standing(discord.GuildID(guild)).role(*r)
}

func (s *Session) RoleCounts(ctx context.Context, guild backend.ID) (map[backend.ID]int, error) {
	var got map[discord.RoleID]int
	if err := s.ask(ctx, &got, "GET", guildPath(guild)+"/roles/member-counts", nil); err != nil {
		return nil, err
	}
	out := make(map[backend.ID]int, len(got))
	for id, n := range got {
		out[backend.ID(id)] = n
	}
	return out, nil
}

func (s *Session) RenameGuild(ctx context.Context, guild backend.ID, name string) error {
	return s.ask(ctx, nil, "PATCH", api.EndpointGuilds+guild.String(), map[string]any{"name": name})
}

// typeOf is Discord's type of a kind of channel that can be made.
func typeOf(k backend.ChannelKind) discord.ChannelType {
	switch k {
	case backend.KindCategory:
		return discord.GuildCategory
	case backend.KindVoice:
		return discord.GuildVoice
	case backend.KindAnnouncement:
		return discord.GuildAnnouncement
	case backend.KindForum:
		return discord.GuildForum
	case backend.KindStage:
		return discord.GuildStageVoice
	}
	return discord.GuildText
}

func (s *Session) ChannelSettings(channel backend.ID) backend.ChannelEdit {
	c, err := s.state.Cabinet.Channel(discord.ChannelID(channel))
	if err != nil {
		return backend.ChannelEdit{}
	}
	return backend.ChannelEdit{
		Name: c.Name, Kind: kindOf(c.Type), Parent: idOf(c.ParentID), Topic: c.Topic,
		Slow: time.Duration(c.UserRateLimit) * time.Second, Adult: c.NSFW,
		HideAfter: hideAfter(*c), Spoiler: c.Flags&spoilerChannel != 0,
		Bitrate: int(c.VoiceBitrate), Limit: int(c.VoiceUserLimit),
	}
}

// spoilerChannel is the flag of a channel that is covered until one wants
// to see it.
const spoilerChannel discord.ChannelFlags = 1 << 21

func (s *Session) ReadChannel(ctx context.Context, channel backend.ID) (backend.ChannelEdit, error) {
	out := s.ChannelSettings(channel)
	var more struct {
		Region  string `json:"rtc_region"`
		Quality int    `json:"video_quality_mode"`
		Hide    int    `json:"default_auto_archive_duration"`
	}
	if out.Kind == backend.KindCategory {
		return out, nil
	}
	if err := s.ask(ctx, &more, "GET", api.EndpointChannels+channel.String(), nil); err != nil {
		return out, err
	}
	out.Region, out.HD = more.Region, more.Quality == 2
	if out.HideAfter == 0 && !out.Kind.Speaks() {
		// Discord's own, for a channel that says nothing of it.
		out.HideAfter = 3 * 24 * time.Hour
		if more.Hide > 0 {
			out.HideAfter = time.Duration(more.Hide) * time.Minute
		}
	}
	return out, nil
}

// hideAfter is how long a thread stays in the list without a message.
func hideAfter(c discord.Channel) time.Duration {
	if c.ThreadMetadata == nil {
		return 0
	}
	return c.ThreadMetadata.AutoArchiveDuration.Duration()
}

// channelFields is an edit as Discord takes it.
func channelFields(e backend.ChannelEdit) map[string]any {
	out := map[string]any{
		"name": e.Name, "topic": e.Topic, "rate_limit_per_user": int(e.Slow / time.Second), "nsfw": e.Adult, "parent_id": nil,
		"bitrate": e.Bitrate, "user_limit": e.Limit, "rtc_region": nil, "video_quality_mode": 1,
	}
	if e.Region != "" {
		out["rtc_region"] = e.Region
	}
	if e.HD {
		out["video_quality_mode"] = 2
	}
	if e.Parent.Valid() {
		out["parent_id"] = e.Parent.String()
	}
	if e.HideAfter > 0 {
		key := "default_auto_archive_duration"
		if e.Kind == backend.KindThread {
			key = "auto_archive_duration"
		}
		out[key] = int(e.HideAfter / time.Minute)
	}
	return out
}

// changed are the fields of next that differ from those of old. Only
// those are sent, so that what someone else changed meanwhile, and what
// the client does not know of, stays.
func changed(old, next map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range next {
		if !reflect.DeepEqual(old[k], v) {
			out[k] = v
		}
	}
	return out
}

func (s *Session) CreateChannel(ctx context.Context, guild backend.ID, e backend.ChannelEdit) (backend.ID, error) {
	// What a new channel has by itself is left unsaid.
	body := changed(channelFields(backend.ChannelEdit{}), channelFields(e))
	body["type"] = typeOf(e.Kind)
	if e.Private {
		hidden := backend.MayView
		if e.Kind == backend.KindVoice || e.Kind == backend.KindStage {
			hidden |= backend.MayConnect
		}
		who := []map[string]any{overwriteFields(backend.Overwrite{ID: guild, Deny: hidden})}
		// The account itself stays in, whatever its roles.
		who = append(who, overwriteFields(backend.Overwrite{ID: s.me.ID, Member: true, Allow: hidden}))
		for _, role := range e.For {
			who = append(who, overwriteFields(backend.Overwrite{ID: role, Allow: hidden}))
		}
		body["permission_overwrites"] = who
	}
	var made discord.Channel
	if err := s.ask(ctx, &made, "POST", api.EndpointGuilds+guild.String()+"/channels", body); err != nil {
		return 0, err
	}
	// The gateway tells of it too, maybe later: it can be shown at once.
	made.GuildID = discord.GuildID(guild)
	if err := s.state.Cabinet.ChannelSet(&made, false); err == nil {
		s.emit(backend.GuildsChanged{})
	}
	return backend.ID(made.ID), nil
}

func (s *Session) EditChannel(ctx context.Context, channel backend.ID, was, now backend.ChannelEdit) error {
	body := changed(channelFields(was), channelFields(now))
	if was.Spoiler != now.Spoiler {
		// The flags go together, those the client does not know with them.
		c, err := s.state.Cabinet.Channel(discord.ChannelID(channel))
		if err != nil {
			return err
		}
		body["flags"] = c.Flags ^ spoilerChannel
	}
	if len(body) == 0 {
		return nil
	}
	return s.ask(ctx, nil, "PATCH", api.EndpointChannels+channel.String(), body)
}

func (s *Session) DeleteChannel(ctx context.Context, channel backend.ID) error {
	return s.ask(ctx, nil, "DELETE", api.EndpointChannels+channel.String(), nil)
}

func (s *Session) Overwrites(channel backend.ID) []backend.Overwrite {
	c, err := s.state.Cabinet.Channel(discord.ChannelID(channel))
	if err != nil {
		return nil
	}
	var everyone, roles, members []backend.Overwrite
	for _, o := range c.Overwrites {
		out := backend.Overwrite{ID: backend.ID(o.ID), Allow: backend.Permissions(o.Allow), Deny: backend.Permissions(o.Deny)}
		switch {
		case o.Type == discord.OverwriteMember:
			out.Member, out.Name = true, o.ID.String()
			if m, err := s.state.Cabinet.Member(c.GuildID, discord.UserID(o.ID)); err == nil {
				out.Name = s.user(m.User, c.GuildID).Name
			}
			members = append(members, out)
		case discord.GuildID(o.ID) == c.GuildID:
			everyone = append(everyone, out)
		default:
			if r, err := s.state.Cabinet.Role(c.GuildID, discord.RoleID(o.ID)); err == nil {
				out.Name = r.Name
				roles = append(roles, out)
			}
		}
	}
	if everyone == nil {
		everyone = []backend.Overwrite{{ID: backend.ID(c.GuildID)}}
	}
	everyone[0].Name = "everyone"
	return slices.Concat(everyone, roles, members)
}

func overwriteFields(o backend.Overwrite) map[string]any {
	kind := discord.OverwriteRole
	if o.Member {
		kind = discord.OverwriteMember
	}
	return map[string]any{
		"id": o.ID.String(), "type": kind,
		"allow": backend.ID(o.Allow).String(), "deny": backend.ID(o.Deny).String(),
	}
}

func (s *Session) SetOverwrite(ctx context.Context, channel backend.ID, o backend.Overwrite) error {
	path := api.EndpointChannels + channel.String() + "/permissions/" + o.ID.String()
	if o.Allow == 0 && o.Deny == 0 {
		return s.ask(ctx, nil, "DELETE", path, nil)
	}
	return s.ask(ctx, nil, "PUT", path, overwriteFields(o))
}

func roleFields(e backend.RoleEdit) map[string]any {
	return map[string]any{
		"name": e.Name, "color": e.Color, "permissions": backend.ID(e.Permissions).String(),
		"hoist": e.Hoist, "mentionable": e.Mentionable,
	}
}

func (s *Session) CreateRole(ctx context.Context, guild backend.ID, e backend.RoleEdit) (backend.ID, error) {
	var made discord.Role
	if err := s.ask(ctx, &made, "POST", api.EndpointGuilds+guild.String()+"/roles", roleFields(e)); err != nil {
		return 0, err
	}
	// The gateway tells of it too, maybe later: it can be shown at once.
	if err := s.state.Cabinet.RoleSet(discord.GuildID(guild), &made, false); err == nil {
		s.emit(backend.GuildsChanged{})
	}
	return backend.ID(made.ID), nil
}

func (s *Session) EditRole(ctx context.Context, guild, role backend.ID, e backend.RoleEdit) error {
	body := roleFields(e)
	if r, err := s.state.Cabinet.Role(discord.GuildID(guild), discord.RoleID(role)); err == nil {
		old := standing{}.role(*r)
		body = changed(roleFields(old.Edit()), body)
	}
	if len(body) == 0 {
		return nil
	}
	return s.ask(ctx, nil, "PATCH", api.EndpointGuilds+guild.String()+"/roles/"+role.String(), body)
}

func (s *Session) DeleteRole(ctx context.Context, guild, role backend.ID) error {
	return s.ask(ctx, nil, "DELETE", api.EndpointGuilds+guild.String()+"/roles/"+role.String(), nil)
}

func (s *Session) Invites(ctx context.Context, guild backend.ID) ([]backend.Invite, error) {
	var got []discord.Invite
	if err := s.ask(ctx, &got, "GET", api.EndpointGuilds+guild.String()+"/invites", nil); err != nil {
		return nil, err
	}
	out := make([]backend.Invite, len(got))
	for i, in := range got {
		out[i] = backend.Invite{Code: in.Code, Channel: in.Channel.Name, ChannelID: backend.ID(in.Channel.ID), Uses: in.Uses, MaxUses: in.MaxUses}
		if in.Inviter != nil {
			out[i].By = s.user(*in.Inviter, discord.GuildID(guild))
		}
		if in.MaxAge > 0 {
			out[i].Expires = in.CreatedAt.Time().Add(time.Duration(in.MaxAge) * time.Second)
		}
	}
	return out, nil
}

func (s *Session) RevokeInvite(ctx context.Context, code string) error {
	return s.ask(ctx, nil, "DELETE", api.EndpointInvites+url.PathEscape(code), nil)
}

func memberPath(guild, user backend.ID) string {
	return api.EndpointGuilds + guild.String() + "/members/" + user.String()
}

func banPath(guild, user backend.ID) string {
	return api.EndpointGuilds + guild.String() + "/bans/" + user.String()
}

func (s *Session) SetRoles(ctx context.Context, guild, user backend.ID, roles []backend.ID) error {
	return s.ask(ctx, nil, "PATCH", memberPath(guild, user), map[string]any{"roles": append([]string{}, ids(roles)...)})
}

func (s *Session) TimeOut(ctx context.Context, guild, user backend.ID, d time.Duration) error {
	var until any
	if d > 0 {
		until = time.Now().Add(d).UTC().Format(time.RFC3339)
	}
	return s.ask(ctx, nil, "PATCH", memberPath(guild, user), map[string]any{"communication_disabled_until": until})
}

func (s *Session) Kick(ctx context.Context, guild, user backend.ID, reason string) error {
	return s.ask(ctx, nil, "DELETE", memberPath(guild, user), nil, because(reason))
}

func (s *Session) Ban(ctx context.Context, guild, user backend.ID, reason string, wrote time.Duration) error {
	return s.ask(ctx, nil, "PUT", banPath(guild, user), map[string]any{"delete_message_seconds": int(wrote / time.Second)}, because(reason))
}

func (s *Session) Unban(ctx context.Context, guild, user backend.ID) error {
	return s.ask(ctx, nil, "DELETE", banPath(guild, user), nil)
}

func (s *Session) Bans(ctx context.Context, guild backend.ID) ([]backend.Ban, error) {
	var got []discord.Ban
	if err := s.ask(ctx, &got, "GET", api.EndpointGuilds+guild.String()+"/bans?limit=1000", nil); err != nil {
		return nil, err
	}
	out := make([]backend.Ban, len(got))
	for i, b := range got {
		out[i] = backend.Ban{User: s.user(b.User, 0), Reason: b.Reason}
	}
	return out, nil
}

func (s *Session) MoveChannel(ctx context.Context, guild, channel, parent, after backend.ID) error {
	places := backend.PlaceChannel(s.Channels(guild), channel, parent, after)
	if len(places) == 0 {
		return nil
	}
	// As the web client tells it: each channel whose place changes, and
	// for the moved one its category.
	body := make([]map[string]any, len(places))
	for i, p := range places {
		body[i] = map[string]any{"id": p.ID.String(), "position": p.Position}
		if p.ID == channel {
			body[i]["parent_id"] = nil
			if p.Parent.Valid() {
				body[i]["parent_id"] = p.Parent.String()
			}
		}
	}
	return s.ask(ctx, nil, "PATCH", api.EndpointGuilds+guild.String()+"/channels", body)
}
