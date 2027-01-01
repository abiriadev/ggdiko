package live

import (
	"cmp"
	"context"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/diamondburned/arikawa/v3/api"
	"github.com/diamondburned/arikawa/v3/discord"

	"github.com/abiriadev/ggdiko/internal/backend"
)

type auditAnswer struct {
	Users   []discord.User `json:"users"`
	Entries []auditEntry   `json:"audit_log_entries"`
}

// auditEntry is an entry of the log. arikawa's own type cannot hold every
// kind there is.
type auditEntry struct {
	ID      backend.ID    `json:"id,string"`
	Target  *string       `json:"target_id"`
	User    *string       `json:"user_id"`
	Action  int           `json:"action_type"`
	Changes []auditChange `json:"changes"`
	Reason  string        `json:"reason"`
	Options struct {
		ID       string `json:"id"`
		Type     string `json:"type"` // "0" for a role, "1" for a member
		RoleName string `json:"role_name"`
		Channel  string `json:"channel_id"`
		Count    string `json:"count"`
		Removed  string `json:"members_removed"`
	} `json:"options"`
}

type auditChange struct {
	Key string `json:"key"`
	Old any    `json:"old_value"`
	New any    `json:"new_value"`
}

// auditKind is what the target of an entry is.
type auditKind int

const (
	onNothing auditKind = iota
	onServer
	onChannel
	onMember
	onRole
	onInvite
	onEmoji
	onNamed // something named only by the changes
)

// auditTexts say what each action is, before its target.
var auditTexts = map[int]struct {
	kind auditKind
	text string
}{
	1:  {onServer, "changed the server"},
	10: {onChannel, "created the channel"}, 11: {onChannel, "changed the channel"}, 12: {onChannel, "deleted the channel"},
	13: {onChannel, "set permissions of"}, 14: {onChannel, "changed permissions of"}, 15: {onChannel, "removed permissions of"},
	16: {onNothing, "changed the order of the channels"},
	20: {onMember, "kicked"}, 21: {onNothing, "removed inactive members"}, 22: {onMember, "banned"}, 23: {onMember, "lifted the ban of"},
	24: {onMember, "changed the member"}, 25: {onMember, "changed the roles of"}, 26: {onNothing, "moved members to another voice channel"},
	27: {onNothing, "disconnected members from voice"}, 28: {onMember, "added the bot"},
	30: {onRole, "created the role"}, 31: {onRole, "changed the role"}, 32: {onRole, "deleted the role"}, 33: {onNothing, "changed the order of the roles"},
	40: {onInvite, "created the invite"}, 41: {onInvite, "changed the invite"}, 42: {onInvite, "revoked the invite"},
	50: {onNamed, "created the webhook"}, 51: {onNamed, "changed the webhook"}, 52: {onNamed, "deleted the webhook"},
	60: {onEmoji, "added the emoji"}, 61: {onEmoji, "changed the emoji"}, 62: {onEmoji, "deleted the emoji"},
	72: {onMember, "deleted messages of"}, 73: {onChannel, "deleted many messages in"},
	74: {onMember, "pinned a message of"}, 75: {onMember, "unpinned a message of"},
	80: {onNamed, "added the integration"}, 81: {onNamed, "changed the integration"}, 82: {onNamed, "removed the integration"},
	83: {onChannel, "opened the stage"}, 84: {onChannel, "changed the stage"}, 85: {onChannel, "closed the stage"},
	90: {onNamed, "added the sticker"}, 91: {onNamed, "changed the sticker"}, 92: {onNamed, "deleted the sticker"},
	100: {onNamed, "created the event"}, 101: {onNamed, "changed the event"}, 102: {onNamed, "canceled the event"},
	110: {onNamed, "started the thread"}, 111: {onNamed, "changed the thread"}, 112: {onNamed, "deleted the thread"},
	121: {onNothing, "changed who may use an app's commands"},
	140: {onNamed, "created the AutoMod rule"}, 141: {onNamed, "changed the AutoMod rule"}, 142: {onNamed, "deleted the AutoMod rule"},
	143: {onMember, "had AutoMod block a message of"}, 144: {onMember, "had AutoMod flag a message of"}, 145: {onMember, "had AutoMod time out"},
}

// auditLabels name what changed. Fields not here are of no use to read.
var auditLabels = map[string]string{
	"name": "Name", "nick": "Nickname", "topic": "Topic", "description": "Description", "nsfw": "Age-restricted",
	"rate_limit_per_user": "Slow mode", "bitrate": "Bitrate", "user_limit": "User limit", "color": "Color", "hoist": "Shown apart",
	"mentionable": "Mentionable", "max_uses": "Uses", "max_age": "Lasts", "temporary": "Temporary", "code": "Code",
	"communication_disabled_until": "Timed out until", "mute": "Muted", "deaf": "Deafened", "icon_hash": "Icon", "avatar_hash": "Picture",
	"banner_hash": "Banner", "archived": "Archived", "locked": "Locked", "parent_id": "Category", "channel_id": "Channel",
	"system_channel_id": "System messages channel", "rules_channel_id": "Rules channel", "afk_channel_id": "Inactive channel",
	"verification_level": "Verification level", "owner_id": "Owner", "vanity_url_code": "Custom link",
}

// auditNames finds what the IDs of a log stand for.
type auditNames struct {
	s     *Session
	guild discord.GuildID
	users map[string]backend.User
	// gone are the names the log itself tells of what was deleted since.
	gone map[string]string
}

// deletes is whether an action ends its target, whose fields then all
// change to nothing.
func deletes(action int) bool {
	return slices.Contains([]int{12, 32, 42, 52, 62, 82, 85, 92, 102, 112, 142}, action)
}

// remember notes what an entry calls its target.
func (n auditNames) remember(e auditEntry) {
	name := e.called("name")
	if e.Target == nil || name == "" {
		return
	}
	switch auditTexts[e.Action].kind {
	case onChannel:
		name = title(name, slices.ContainsFunc(e.Changes, func(c auditChange) bool {
			return c.Key == "type" && (c.New == float64(discord.GuildCategory) || c.Old == float64(discord.GuildCategory))
		}))
	case onRole:
	default:
		return
	}
	// The latest entry comes first, and so does the last name.
	if _, ok := n.gone[*e.Target]; !ok {
		n.gone[*e.Target] = name
	}
}

func snowflake(text string) uint64 {
	n, _ := strconv.ParseUint(text, 10, 64)
	return n
}

func (n auditNames) user(id string) string {
	if u, ok := n.users[id]; ok {
		return u.Name
	}
	return "someone"
}

func (n auditNames) channel(id string) (string, bool) {
	c, err := n.s.state.Cabinet.Channel(discord.ChannelID(snowflake(id)))
	if err != nil {
		return cmp.Or(n.gone[id], "a deleted channel"), n.gone[id] != ""
	}
	return title(c.Name, c.Type == discord.GuildCategory), true
}

func title(name string, category bool) string {
	if category {
		return name
	}
	return "#" + name
}

func (n auditNames) role(id string) (string, bool) {
	r, err := n.s.state.Cabinet.Role(n.guild, discord.RoleID(snowflake(id)))
	if err != nil {
		return cmp.Or(n.gone[id], "(since deleted)"), n.gone[id] != ""
	}
	return r.Name, true
}

// called is the name the changes of an entry give its target.
func (e auditEntry) called(key string) string {
	for _, c := range e.Changes {
		if c.Key != key {
			continue
		}
		if name, ok := c.New.(string); ok {
			return name
		}
		name, _ := c.Old.(string)
		return name
	}
	return ""
}

// text says what an entry is about.
func (n auditNames) text(e auditEntry) string {
	what, ok := auditTexts[e.Action]
	if !ok {
		return "did something this client does not know (" + strconv.Itoa(e.Action) + ")"
	}
	target := ""
	if e.Target != nil {
		target = *e.Target
	}
	name := ""
	switch what.kind {
	case onNothing:
	case onServer:
	case onChannel:
		name, ok = n.channel(target)
		if !ok && strings.HasSuffix(what.text, "channel") {
			name = "(since deleted)"
		}
	case onMember:
		name = n.user(target)
	case onRole:
		name, _ = n.role(target)
	case onInvite:
		name = e.called("code")
	case onEmoji:
		if name = e.called("name"); name == "" {
			if em, err := n.s.state.Cabinet.Emoji(n.guild, discord.EmojiID(snowflake(target))); err == nil {
				name = em.Name
			}
		}
	default:
		name = e.called("name")
	}
	out := strings.TrimSpace(what.text + " " + name)
	switch e.Action {
	case 13, 14, 15:
		who := cmp.Or(e.Options.RoleName, "a role")
		if e.Options.Type == "1" {
			who = n.user(e.Options.ID)
		}
		out += " for " + who
	case 72, 74, 75, 143, 144:
		if in, ok := n.channel(e.Options.Channel); ok {
			out += " in " + in
		}
	}
	return out
}

// value is one side of a change, to be read.
func (n auditNames) value(key string, v any) string {
	switch v := v.(type) {
	case nil:
		return "none"
	case bool:
		if v {
			return "yes"
		}
		return "no"
	case float64:
		switch key {
		case "color":
			if v == 0 {
				return "none"
			}
			hex := strconv.FormatInt(int64(v), 16)
			return "#" + strings.Repeat("0", max(0, 6-len(hex))) + hex
		case "rate_limit_per_user":
			if v == 0 {
				return "off"
			}
			return (time.Duration(v) * time.Second).String()
		case "max_age":
			if v == 0 {
				return "for ever"
			}
			return (time.Duration(v) * time.Second).String()
		case "max_uses":
			if v == 0 {
				return "no limit"
			}
		}
		return strconv.FormatFloat(v, 'f', -1, 64)
	case string:
		switch key {
		case "communication_disabled_until":
			if at, err := time.Parse(time.RFC3339, v); err == nil {
				return at.Local().Format("January 2, 15:04")
			}
		case "owner_id":
			return n.user(v)
		case "parent_id", "channel_id", "system_channel_id", "rules_channel_id", "afk_channel_id":
			name, _ := n.channel(v)
			return name
		}
		if v == "" {
			return "none"
		}
		return v
	}
	return "?"
}

// permissionNames lists the permissions in a set that are among those known.
func permissionNames(p backend.Permissions, among []backend.Permission) string {
	var out []string
	for _, known := range among {
		if p.Has(known.Bit) {
			out = append(out, known.Name)
		}
	}
	return strings.Join(out, ", ")
}

// lines are the changes of an entry, a line each.
func (n auditNames) lines(e auditEntry) []string {
	var out []string
	if deletes(e.Action) {
		return nil
	}
	for _, c := range e.Changes {
		switch c.Key {
		case "$add", "$remove":
			var names []string
			list, _ := c.New.([]any)
			for _, r := range list {
				if role, ok := r.(map[string]any); ok {
					name, _ := role["name"].(string)
					names = append(names, name)
				}
			}
			out = append(out, map[string]string{"$add": "Given: ", "$remove": "Taken: "}[c.Key]+strings.Join(names, ", "))
			continue
		case "permissions", "allow", "deny":
			text := func(v any) backend.Permissions { s, _ := v.(string); return backend.Permissions(snowflake(s)) }
			was, now := text(c.Old), text(c.New)
			label := map[string]string{"permissions": "Permissions", "allow": "Allowed", "deny": "Denied"}[c.Key]
			// What a channel says is in the words of its settings.
			among := backend.AllPermissions
			if c.Key != "permissions" && e.Target != nil {
				if ch, err := n.s.state.Cabinet.Channel(discord.ChannelID(snowflake(*e.Target))); err == nil {
					among = backend.PermissionsIn(kindOf(ch.Type))
				}
			}
			if more := permissionNames(now&^was, among); more != "" {
				out = append(out, label+", added: "+more)
			}
			if less := permissionNames(was&^now, among); less != "" {
				out = append(out, label+", removed: "+less)
			}
			continue
		}
		label, ok := auditLabels[c.Key]
		if !ok {
			continue
		}
		switch {
		case strings.HasSuffix(c.Key, "_hash"):
			out = append(out, label+" changed")
		case c.Old == nil:
			// What a new thing is called is said already, and what it is
			// not needs no line.
			if c.Key == "name" || c.Key == "code" || c.New == false || c.New == float64(0) || c.New == "" || c.New == nil {
				continue
			}
			out = append(out, label+": "+n.value(c.Key, c.New))
		case c.New == nil && (c.Key == "name" || c.Key == "code" || c.Old == false || c.Old == float64(0) || c.Old == ""):
		default:
			out = append(out, label+": "+n.value(c.Key, c.Old)+" -> "+n.value(c.Key, c.New))
		}
	}
	if count := cmp.Or(e.Options.Count, e.Options.Removed); count != "" {
		out = append(out, "Count: "+count)
	}
	return out
}

func (s *Session) AuditLog(ctx context.Context, guild, before backend.ID) ([]backend.AuditEntry, error) {
	query := url.Values{"limit": {strconv.Itoa(backend.AuditPageSize)}}
	if before.Valid() {
		query.Set("before", before.String())
	}
	var ans auditAnswer
	if err := s.ask(ctx, &ans, "GET", api.EndpointGuilds+guild.String()+"/audit-logs?"+query.Encode(), nil); err != nil {
		return nil, err
	}
	names := auditNames{s: s, guild: discord.GuildID(guild), users: map[string]backend.User{}, gone: map[string]string{}}
	for _, u := range ans.Users {
		names.users[u.ID.String()] = s.user(u, names.guild)
	}
	for _, e := range ans.Entries {
		names.remember(e)
	}
	out := make([]backend.AuditEntry, len(ans.Entries))
	for i, e := range ans.Entries {
		out[i] = backend.AuditEntry{ID: e.ID, Text: names.text(e), Changes: names.lines(e), Reason: e.Reason}
		if e.User != nil {
			out[i].By = names.users[*e.User]
		}
	}
	return out, nil
}
