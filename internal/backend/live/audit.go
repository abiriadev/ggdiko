package live

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/diamondburned/arikawa/v3/api"
	"github.com/diamondburned/arikawa/v3/discord"

	"github.com/abiriadev/ggdiko/internal/backend"
)

type auditAnswer struct {
	Users        []discord.User `json:"users"`
	Entries      []auditEntry   `json:"audit_log_entries"`
	Integrations []auditNamed   `json:"integrations"`
	Webhooks     []auditNamed   `json:"webhooks"`
	Events       []auditNamed   `json:"guild_scheduled_events"`
	Rules        []auditNamed   `json:"auto_moderation_rules"`
	Threads      []auditNamed   `json:"threads"`
	Commands     []auditNamed   `json:"application_commands"`
}

// auditNamed is something the log tells the name of beside its entries.
type auditNamed struct {
	ID   string `json:"id"`
	Name string `json:"name"`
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
	Options auditOptions  `json:"options"`
	// last is of the last of those that were taken together.
	last backend.ID
}

type auditOptions struct {
	ID         string `json:"id"`
	Type       string `json:"type"` // "0" for a role, "1" for a member
	RoleName   string `json:"role_name"`
	Channel    string `json:"channel_id"`
	Count      string `json:"count"`
	Removed    string `json:"members_removed"`
	Days       string `json:"delete_member_days"`
	Member     string `json:"member_id"`
	Unique     string `json:"unique_count"`
	Overflow   string `json:"unique_overflow"`
	RuleKind   string `json:"auto_moderation_rule_trigger_type"`
	Status     string `json:"status"`
	App        string `json:"application_id"`
	Recurrence string `json:"event_exception_id"`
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
	onWebhook
	onEmoji
	onIntegration
	onStage
	onSticker
	onEvent
	onMeeting // one time of an event that comes again
	onThread
	onCommand
	onSound
	onAutoRule
	onQuestion
	onOnboarding
	onGuide
	onVoiceStatus
	onApplying
	onProfile
)

// auditKindOf is what an action is done to, by Discord's number.
func auditKindOf(action int) auditKind {
	switch a := action; {
	case a == 1:
		return onServer
	case a >= 10 && a <= 16, a == 73:
		return onChannel
	case a >= 20 && a <= 28, a == 72, a == 74, a == 75, a >= 143 && a <= 146:
		return onMember
	case a >= 30 && a <= 33:
		return onRole
	case a >= 40 && a <= 42:
		return onInvite
	case a >= 50 && a <= 52:
		return onWebhook
	case a >= 60 && a <= 62:
		return onEmoji
	case a >= 80 && a <= 82:
		return onIntegration
	case a >= 83 && a <= 85:
		return onStage
	case a >= 90 && a <= 92:
		return onSticker
	case a >= 100 && a <= 102:
		return onEvent
	case a >= 110 && a <= 112:
		return onThread
	case a == 121:
		return onCommand
	case a >= 130 && a <= 132:
		return onSound
	case a >= 140 && a <= 142:
		return onAutoRule
	case a >= 163 && a <= 165:
		return onQuestion
	case a == 166, a == 167:
		return onOnboarding
	case a == 190, a == 191:
		return onGuide
	case a == 192, a == 193:
		return onVoiceStatus
	case a >= 200 && a <= 202:
		return onMeeting
	case a == 210:
		return onApplying
	case a == 211:
		return onProfile
	}
	return onNothing
}

// auditSingle are the actions that stand on their own, however many of
// them follow one another.
var auditSingle = []int{16, 21, 26, 27, 28, 33, 72, 73, 74, 75, 121}

// gathered puts what was done again and again to one thing in one entry,
// as Discord does, with the changes in the order they were made.
func gathered(list []auditEntry) []auditEntry {
	var out []auditEntry // the first one first
	more := 0
	for _, e := range slices.Backward(list) {
		e.last = e.ID
		if e.Reason != "" {
			e.Changes = slices.Insert(e.Changes, 0, auditChange{Key: "reason", New: e.Reason})
		}
		if n := len(out); n > 0 && more < 50 && !slices.Contains(auditSingle, e.Action) && auditKindOf(e.Action) != onInvite {
			at := &out[n-1]
			if at.Action == e.Action && reflect.DeepEqual(at.Target, e.Target) && reflect.DeepEqual(at.User, e.User) &&
				e.ID.Time().Sub(at.ID.Time()) < 30*time.Minute && at.Options == e.Options {
				at.Changes = append(slices.Clone(at.Changes), e.Changes...)
				at.last = e.ID
				more++
				continue
			}
		}
		more = 0
		out = append(out, e)
	}
	slices.Reverse(out)
	return out
}

// auditNames finds what the IDs of a log stand for.
type auditNames struct {
	s     *Session
	guild discord.GuildID
	users map[string]backend.User
	// told are the names the log gives beside its entries, and gone those
	// its entries tell of what was deleted since.
	told, gone map[string]string
}

func ended(action int) bool {
	act, _ := backend.AuditKind(action)
	return act == backend.AuditEnded
}

// remember notes what an entry calls a target that it ended.
func (n auditNames) remember(e auditEntry) {
	if e.Target == nil || !ended(e.Action) {
		return
	}
	name := ""
	for _, key := range []string{"title", "name"} {
		for _, c := range e.Changes {
			if was, ok := c.Old.(string); ok && c.Key == key {
				name = was
			}
		}
	}
	if name == "" {
		return
	}
	if auditKindOf(e.Action) == onChannel {
		kind, _ := e.value("type")
		name = title(name, kind != float64(discord.GuildText) && kind != float64(discord.GuildAnnouncement) && kind != float64(discord.GuildForum))
	}
	n.gone[*e.Target] = name
}

func snowflake(text string) uint64 {
	n, _ := strconv.ParseUint(text, 10, 64)
	return n
}

// user is the name of an account as the log has them, which is not the one
// it is shown by elsewhere.
func (n auditNames) user(id string) string {
	if u, ok := n.users[id]; ok {
		return u.Username
	}
	return "Unknown User"
}

func (n auditNames) channel(id string) (string, bool) {
	c, err := n.s.state.Cabinet.Channel(discord.ChannelID(snowflake(id)))
	if err != nil {
		name := n.gone[id]
		return cmp.Or(name, id), name != ""
	}
	return title(c.Name, c.Type == discord.GuildCategory || c.Type == discord.GuildVoice || c.Type == discord.GuildStageVoice), true
}

func title(name string, plain bool) string {
	if plain {
		return name
	}
	return "#" + name
}

func (n auditNames) role(id string) (string, bool) {
	r, err := n.s.state.Cabinet.Role(n.guild, discord.RoleID(snowflake(id)))
	if err != nil {
		return cmp.Or(n.gone[id], id), n.gone[id] != ""
	}
	return r.Name, true
}

// value is what an entry says of something: what it is now, or what it was.
func (e auditEntry) value(key string) (any, bool) {
	for _, c := range e.Changes {
		if c.Key == key {
			if c.New != nil {
				return c.New, true
			}
			return c.Old, c.Old != nil
		}
	}
	return nil, false
}

// target is the name of what an entry is about.
func (n auditNames) target(e auditEntry) string {
	id := ""
	if e.Target != nil {
		id = *e.Target
	}
	called := "name"
	switch auditKindOf(e.Action) {
	case onServer:
		if g, err := n.s.state.Cabinet.Guild(n.guild); err == nil {
			return g.Name
		}
	case onChannel:
		if name, ok := n.channel(id); ok {
			return name
		}
	case onMember:
		return n.user(id)
	case onRole:
		if name, ok := n.role(id); ok {
			return name
		}
	case onEmoji:
		if em, err := n.s.state.Cabinet.Emoji(n.guild, discord.EmojiID(snowflake(id))); err == nil {
			return em.Name
		}
	case onInvite:
		called = "code"
	case onStage:
		called = "topic"
	case onQuestion:
		called = "title"
	}
	name, _ := e.value(called)
	text, _ := name.(string)
	return cmp.Or(n.told[id], n.gone[id], text, id)
}

// said fills a line of auditTitles or auditLines in.
func said(line string, count int, fill func(name string) backend.AuditWord) []backend.AuditWord {
	var out []backend.AuditWord
	strong, text := false, ""
	flush := func() {
		if text != "" {
			out = append(out, backend.AuditWord{Text: text, Strong: strong})
			text = ""
		}
	}
	for line != "" {
		i := strings.IndexAny(line, "<>{")
		if i < 0 {
			text += line
			break
		}
		text += line[:i]
		switch line[i] {
		case '<', '>':
			flush()
			strong, line = line[i] == '<', line[i+1:]
			continue
		}
		name, rest, _ := strings.Cut(line[i+1:], "}")
		line = rest
		if forms := strings.Split(name, "|"); len(forms) == 3 {
			form := forms[2]
			if count == 1 {
				form = forms[1]
			}
			text += strings.ReplaceAll(form, "#", strconv.Itoa(count))
			continue
		}
		w := fill(name)
		if w.At.IsZero() && w.Dot == 0 && w.Strong == strong {
			text += w.Text
			continue
		}
		flush()
		w.Strong = w.Strong || strong
		if w.Text != "" || !w.At.IsZero() || w.Dot != 0 {
			out = append(out, w)
		}
	}
	flush()
	return out
}

// title says what an entry is about.
func (n auditNames) title(e auditEntry) []backend.AuditWord {
	line, ok := auditTitles[e.Action]
	count, _ := strconv.Atoi(cmp.Or(e.Options.Removed, e.Options.Count))
	switch e.Action {
	case 10, 110:
		kind, _ := e.value("type")
		of, _ := kind.(float64)
		what := cmp.Or(auditChannels[of], "a text channel")
		if e.Action == 110 {
			what = cmp.Or(auditThreads[of], "a thread")
		}
		line, ok = "{user} created "+what+" {target}", true
	case 26, 27:
		ok = true
		act, where := "moved", "to {channel}"
		if e.Action == 27 {
			act, where = "disconnected", "from voice"
		}
		unique, _ := strconv.Atoi(e.Options.Unique)
		who := "<{n|a user|# users}>"
		times := " (<{n|# action|# actions}>)"
		switch {
		case unique < 1:
			times = ""
		case e.Options.Overflow == "1":
			who = "<" + e.Options.Unique + "+ users>"
		case unique == 1 && e.Options.Member != "":
			who = "{member}"
		case unique == 1:
			who = "<1 user>"
		default:
			who = "<" + e.Options.Unique + " users>"
		}
		line = "{user} " + act + " " + who + " " + where + times
	case 85:
		if e.User == nil {
			line = "Discord ended the stage for {channel} due to inactivity."
		}
	case 144:
		if e.Options.RuleKind == "6" {
			line = "AutoMod flagged {user} for violating content in their user profile"
		}
	case 171:
		if kind, _ := e.value("entity_type"); kind == 1.0 {
			line = "{user} featured a forum post on Home"
		}
	}
	if !ok {
		// Discord's own client says nothing at all.
		line = "{user} did something this client does not know (" + strconv.Itoa(e.Action) + ")"
	}
	return said(line, count, func(name string) backend.AuditWord {
		switch name {
		case "user":
			if e.User != nil {
				return backend.AuditWord{Text: n.user(*e.User)}
			}
			return backend.AuditWord{Text: "Unknown User"}
		case "member":
			return backend.AuditWord{Text: n.user(e.Options.Member), Strong: true}
		case "channel":
			text, _ := n.channel(e.Options.Channel)
			return backend.AuditWord{Text: text, Strong: true}
		case "day":
			return backend.AuditWord{Text: backend.ID(snowflake(e.Options.Recurrence)).Time().Local().Format("01/02/2006"), Strong: true}
		}
		return backend.AuditWord{Text: n.target(e), Strong: true}
	})
}

// number is a value of Discord's that counts, or 0.
func number(v any) float64 { f, _ := v.(float64); return f }

// shown is a side of a change as it is read.
func (n auditNames) shown(kind auditKind, key string, v any) string {
	list := func(name func(any) string) string {
		all, _ := v.([]any)
		out := make([]string, len(all))
		for i, a := range all {
			out[i] = name(a)
		}
		return strings.Join(out, ", ")
	}
	quoted := func(a any) string { return fmt.Sprintf("'%v'", a) }
	switch key {
	case "owner_id":
		id, _ := v.(string)
		return n.user(id)
	case "channel_id", "parent_id", "afk_channel_id", "system_channel_id", "rules_channel_id", "public_updates_channel_id":
		id, _ := v.(string)
		name, _ := n.channel(id)
		return name
	case "afk_timeout":
		return strconv.Itoa(int(number(v)) / 60)
	case "bitrate":
		return strconv.Itoa(int(number(v)) / 1000)
	case "color":
		return fmt.Sprintf("#%06X", int(number(v)))
	case "max_age":
		d := time.Duration(number(v)) * time.Second
		switch {
		case d == 0:
			return "Never"
		case d < time.Hour:
			return countOf(int(d/time.Minute), "minute")
		case d < 24*time.Hour:
			return countOf(int(d/time.Hour), "hour")
		}
		return countOf(int(d/(24*time.Hour)), "day")
	case "preferred_locale":
		code, _ := v.(string)
		for _, l := range backend.Languages {
			if l[0] == code {
				return l[1]
			}
		}
		return map[string]string{"en-US": "English, US", "en-GB": "English, UK"}[code]
	case "video_quality_mode":
		if v == 2.0 {
			return "720p"
		}
		return "Auto"
	case "scheduled_start_time", "scheduled_end_time":
		text, _ := v.(string)
		if at, err := time.Parse(time.RFC3339, text); err == nil {
			return at.Local().Format("Monday, January 2, 2006 3:04 PM")
		}
	}
	if kind == onAutoRule {
		switch key {
		case "actions":
			return list(func(a any) string {
				act, _ := a.(map[string]any)
				return cmp.Or(map[float64]string{1: "Block message", 2: "Send alert", 3: "Timeout user", 4: "Block member interactions"}[number(act["type"])], "Unknown")
			})
		case "event_type":
			return cmp.Or(map[float64]string{1: "Message Send", 2: "Member join or update"}[number(v)], "Unknown")
		case "trigger_type":
			return cmp.Or(map[float64]string{1: "Block Custom Words", 3: "Block Suspected Spam Content", 4: "Block Commonly Flagged Words", 5: "Block Mention Spam",
				6: "Block Words in Member Profile Names", 8: "App Moderation Rule"}[number(v)], "Unknown")
		case "trigger_metadata":
			if meta, ok := v.(map[string]any); ok {
				if words, ok := meta["keyword_filter"].([]any); ok {
					v = words
					return "keywords to " + list(quoted)
				}
			}
		case "exempt_roles":
			return cmp.Or(list(func(a any) string { name, _ := n.role(fmt.Sprint(a)); return name }), "None")
		case "exempt_channels":
			return cmp.Or(list(func(a any) string { name, _ := n.channel(fmt.Sprint(a)); return name }), "None")
		}
		if _, ok := v.([]any); ok {
			return list(quoted)
		}
	}
	switch v := v.(type) {
	case nil:
		return ""
	case string:
		return v
	case bool:
		return strconv.FormatBool(v)
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	}
	out, _ := json.Marshal(v)
	return string(out)
}

func countOf(n int, what string) string {
	if n == 1 {
		return "1 " + what
	}
	return strconv.Itoa(n) + " " + what + "s"
}

// permissionNames lists the permissions in a set by their names.
func permissionNames(p backend.Permissions, kind auditKind) []string {
	var out []string
	for bit, name := range auditRights {
		one := backend.Permissions(1) << bit
		if name == "" || !p.Has(one) {
			continue
		}
		if kind == onChannel && (one == backend.MayManageChannels || one == backend.MayView) {
			name = strings.TrimSuffix(name, "s")
		}
		out = append(out, name)
	}
	return out
}

// split makes the changes of an entry of those Discord tells in one: the
// permissions in a number, or the tags of a forum in a list.
func split(kind auditKind, c auditChange) []auditChange {
	bits := func(v any) backend.Permissions { s, _ := v.(string); return backend.Permissions(snowflake(s)) }
	names := func(key string, p backend.Permissions) []auditChange {
		if got := permissionNames(p, kind); len(got) > 0 {
			return []auditChange{{Key: key, New: got}}
		}
		return nil
	}
	switch c.Key {
	case "permissions":
		was, now := bits(c.Old), bits(c.New)
		return append(names("allow", now&^was), names("deny", was&^now)...)
	case "allow", "deny":
		was, now := bits(c.Old), bits(c.New)
		return append(names(c.Key, now&^was), names("reset", was&^now)...)
	case "system_channel_flags":
		var out []auditChange
		was, now := int(number(c.Old)), int(number(c.New))
		for i, key := range []string{"join_notifications", "premium_subscriptions", "reminder_notifications", "join_notification_replies"} {
			if bit := 1 << i; (was^now)&bit != 0 {
				out = append(out, auditChange{Key: key, Old: was&bit == 0, New: now&bit == 0})
			}
		}
		return out
	case "available_tags":
		tags := func(v any) map[string]string {
			out := map[string]string{}
			list, _ := v.([]any)
			for _, t := range list {
				if tag, ok := t.(map[string]any); ok {
					out[fmt.Sprint(tag["id"])] = strings.TrimSpace(strings.TrimPrefix(fmt.Sprint(tag["emoji_name"])+" ", "<nil> ") + fmt.Sprint(tag["name"]))
				}
			}
			return out
		}
		was, now := tags(c.Old), tags(c.New)
		var out []auditChange
		for _, id := range slices.Sorted(maps.Keys(now)) {
			if old, ok := was[id]; !ok {
				out = append(out, auditChange{Key: "tag_add", New: now[id]})
			} else if old != now[id] {
				out = append(out, auditChange{Key: "tag_edit", Old: old, New: now[id]})
			}
		}
		for _, id := range slices.Sorted(maps.Keys(was)) {
			if _, ok := now[id]; !ok {
				out = append(out, auditChange{Key: "tag_delete", New: was[id]})
			}
		}
		return out
	}
	return []auditChange{c}
}

// subtarget is who the permissions of a channel, or of a command, are for.
func (n auditNames) subtarget(e auditEntry, c auditChange) string {
	if auditKindOf(e.Action) == onCommand {
		of, ok := c.New.(map[string]any)
		if !ok {
			of, _ = c.Old.(map[string]any)
		}
		id, _ := of["id"].(string)
		switch number(of["type"]) {
		case 1:
			name, _ := n.role(id)
			return name
		case 2:
			return n.user(id)
		}
		if snowflake(id) == uint64(n.guild)-1 {
			return "all channels"
		}
		name, _ := n.channel(id)
		return name
	}
	if e.Options.Type == "1" {
		return n.user(e.Options.ID)
	}
	return e.Options.RoleName
}

// changes are the details of an entry, a line each.
func (n auditNames) changes(e auditEntry) []backend.AuditChange {
	kind := auditKindOf(e.Action)
	list := e.Changes
	switch e.Action {
	case 21:
		days, _ := strconv.ParseFloat(cmp.Or(e.Options.Days, "1"), 64)
		list = append(slices.Clone(list), auditChange{Key: "prune_delete_days", New: days})
	case 192:
		if e.Options.Status != "" {
			list = append(slices.Clone(list), auditChange{Key: "status", New: e.Options.Status})
		}
	}
	// Of what is gone only the reason is told.
	only := ended(e.Action) && !slices.Contains([]int{20, 21, 22}, e.Action)
	var out []backend.AuditChange
	no := 0
	for _, whole := range list {
		if only && whole.Key != "reason" {
			continue
		}
		for _, c := range split(kind, whole) {
			no++
			line, ok := auditLines[kind][c.Key]
			if c.Key == "reason" {
				line, ok = auditLine{set: "With reason <{new}>"}, true
			}
			if kind == onCommand && c.Key != "reason" {
				line, ok = auditLine{set: "<Denied> permission for <{for}>", gone: "<Removed override> for <{for}>"}, true
				if of, _ := c.New.(map[string]any); of["permission"] == true {
					line.set = "<Granted> permission for <{for}>"
				}
			}
			if !ok {
				continue
			}
			was, now := n.shown(kind, c.Key, c.Old), n.shown(kind, c.Key, c.New)
			text := line.set
			of, certain := line.by[now]
			if again, ok := line.by["to "+now]; ok && c.Old != nil {
				of = again
			}
			switch {
			case c.New == nil && line.gone != "":
				text = line.gone
			case certain:
				text = of
			case c.Old != nil && line.changed != "":
				text = line.changed
			}
			if text == "" {
				continue
			}
			count := int(number(c.New))
			under := n.parts(kind, c)
			plain := func(name string) {
				under = append(under, backend.AuditPart{Text: []backend.AuditWord{{Text: name}}})
			}
			switch v := c.New.(type) {
			case []string:
				count = len(v)
				for _, name := range v {
					plain(name)
				}
			case []any:
				count = len(v)
				if c.Key == "$add" || c.Key == "$remove" || c.Key == "role_ids" {
					for _, r := range v {
						switch r := r.(type) {
						case map[string]any:
							plain(fmt.Sprint(r["name"]))
						case string:
							name, _ := n.role(r)
							plain(name)
						}
					}
				}
			}
			out = append(out, backend.AuditChange{No: no, List: under, Text: said(text, count, func(name string) backend.AuditWord {
				switch name {
				case "old":
					return backend.AuditWord{Text: was, Strong: true}
				case "for":
					return backend.AuditWord{Text: n.subtarget(e, c), Strong: true}
				case "dot":
					return backend.AuditWord{Dot: 1<<24 | uint32(number(c.New))}
				}
				if c.Key == "communication_disabled_until" {
					if at, err := time.Parse(time.RFC3339, now); err == nil {
						return backend.AuditWord{At: at, Strong: true}
					}
				}
				return backend.AuditWord{Text: now, Strong: true}
			})})
		}
	}
	return out
}

func (s *Session) AuditLog(ctx context.Context, guild, before backend.ID, which backend.AuditFilter) ([]backend.AuditEntry, bool, error) {
	query := url.Values{"limit": {strconv.Itoa(backend.AuditPageSize)}}
	if before.Valid() {
		query.Set("before", before.String())
	}
	if which.By.Valid() {
		query.Set("user_id", which.By.String())
	}
	if which.Action != 0 {
		query.Set("action_type", strconv.Itoa(which.Action))
	}
	var ans auditAnswer
	if err := s.ask(ctx, &ans, "GET", api.EndpointGuilds+guild.String()+"/audit-logs?"+query.Encode(), nil); err != nil {
		return nil, false, err
	}
	names := auditNames{s: s, guild: discord.GuildID(guild), users: map[string]backend.User{}, told: map[string]string{}, gone: map[string]string{}}
	for _, u := range ans.Users {
		names.users[u.ID.String()] = s.user(u, names.guild)
	}
	for _, list := range [][]auditNamed{ans.Integrations, ans.Webhooks, ans.Events, ans.Rules, ans.Threads, ans.Commands} {
		for _, t := range list {
			names.told[t.ID] = t.Name
		}
	}
	for _, e := range ans.Entries {
		names.remember(e)
	}
	list := gathered(ans.Entries)
	out := make([]backend.AuditEntry, len(list))
	for i, e := range list {
		out[i] = backend.AuditEntry{ID: e.ID, Last: e.last, Action: e.Action, Text: names.title(e), Changes: names.changes(e)}
		if e.User != nil {
			out[i].By = names.users[*e.User]
		}
	}
	return out, len(ans.Entries) == backend.AuditPageSize, nil
}

// parts is what became of each thing in a list that is changed as a whole:
// the answers to a question, and what the guide of a server has.
func (n auditNames) parts(kind auditKind, c auditChange) []backend.AuditPart {
	var out []backend.AuditPart
	add := func(act backend.AuditAct, signed, deeper bool, line string, words ...string) {
		out = append(out, backend.AuditPart{Act: act, Signed: signed, Deeper: deeper, Text: said(line, 0, func(name string) backend.AuditWord {
			i, _ := strconv.Atoi(name)
			return backend.AuditWord{Text: words[i], Strong: true}
		})})
	}
	objects := func(v any) []map[string]any {
		var got []map[string]any
		list, _ := v.([]any)
		for _, o := range list {
			if o, ok := o.(map[string]any); ok {
				got = append(got, o)
			}
		}
		return got
	}
	text := func(o map[string]any, key string) string { t, _ := o[key].(string); return t }
	// missing are those of one list the other has not, by a key of theirs.
	missing := func(of, in []map[string]any, key string) []map[string]any {
		return slices.DeleteFunc(slices.Clone(of), func(o map[string]any) bool {
			return slices.ContainsFunc(in, func(other map[string]any) bool { return text(other, key) == text(o, key) })
		})
	}
	was, now := objects(c.Old), objects(c.New)
	switch {
	case kind == onQuestion && c.Key == "options":
		// Only what the client knows by name is told of.
		names := func(o map[string]any, key, mark string, look func(string) (string, bool)) []string {
			var got []string
			ids, _ := o[key].([]any)
			for _, id := range ids {
				if name, ok := look(fmt.Sprint(id)); ok {
					got = append(got, mark+strings.TrimPrefix(name, "#"))
				}
			}
			return got
		}
		roles := func(o map[string]any) []string { return names(o, "role_ids", "@", n.role) }
		channels := func(o map[string]any) []string { return names(o, "channel_ids", "#", n.channel) }
		told := func(line string, names []string) {
			if len(names) > 0 {
				add(backend.AuditChanged, false, true, line, strings.Join(names, ", "))
			}
		}
		for _, o := range missing(now, was, "id") {
			add(backend.AuditMade, true, false, "Created answer <{0}>", text(o, "title"))
			told("with roles <{0}>", roles(o))
			told("with channels <{0}>", channels(o))
		}
		for _, o := range missing(was, now, "id") {
			add(backend.AuditEnded, true, false, "Deleted answer <{0}>", text(o, "title"))
		}
		less := func(of, in []string) []string {
			return slices.DeleteFunc(slices.Clone(of), func(name string) bool { return slices.Contains(in, name) })
		}
		for _, o := range now {
			i := slices.IndexFunc(was, func(old map[string]any) bool { return text(old, "id") == text(o, "id") })
			if i < 0 {
				continue
			}
			old, at := was[i], len(out)
			told("added roles <{0}>", less(roles(o), roles(old)))
			told("removed roles <{0}>", less(roles(old), roles(o)))
			told("added channels <{0}>", less(channels(o), channels(old)))
			told("removed channels <{0}>", less(channels(old), channels(o)))
			for _, key := range []string{"title", "description"} {
				if text(old, key) != text(o, key) {
					add(backend.AuditChanged, false, true, "Changed <{0}> from <{1}> to <{2}>", key, text(old, key), text(o, key))
				}
			}
			if len(out) > at {
				more := slices.Clone(out[at:])
				out = out[:at]
				add(backend.AuditChanged, true, false, "Updated answer <{0}>", text(o, "title"))
				out = append(out, more...)
			}
		}
	case kind == onGuide && c.Key == "welcome_message":
		old, _ := c.Old.(map[string]any)
		now, _ := c.New.(map[string]any)
		by := func(o map[string]any) (string, string) {
			if ids, _ := o["author_ids"].([]any); len(ids) > 0 {
				if u, ok := n.users[fmt.Sprint(ids[0])]; ok {
					return fmt.Sprint(ids[0]), u.Username
				}
			}
			return "", "None"
		}
		before, one := by(old)
		after, other := by(now)
		if before != after {
			add(backend.AuditChanged, false, false, "Change welcome message author from <{0}> to <{1}>", one, other)
		}
		if said, ok := old["message"].(string); !ok || said != text(now, "message") {
			if !ok {
				said = "None"
			}
			add(backend.AuditChanged, false, false, "Change welcome message from <{0}> to <{1}>", said, text(now, "message"))
		}
	case kind == onGuide && (c.Key == "new_member_actions" || c.Key == "resource_channels"):
		what := "To Do"
		if c.Key == "resource_channels" {
			what = "resource"
		}
		for _, o := range missing(now, was, "channel_id") {
			add(backend.AuditMade, true, false, "Added "+what+" <{0}>", text(o, "title"))
		}
		for _, o := range missing(was, now, "channel_id") {
			add(backend.AuditEnded, true, false, "Removed "+what+" <{0}>", text(o, "title"))
		}
	}
	return out
}
