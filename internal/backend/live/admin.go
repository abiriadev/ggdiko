package live

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/textproto"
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

// guildAnswer is a guild as its settings read it.
type guildAnswer struct {
	Description   string            `json:"description"`
	SystemChannel discord.ChannelID `json:"system_channel_id"`
	SystemFlags   int               `json:"system_channel_flags"`
	Notify        int               `json:"default_message_notifications"`
	IdleChannel   discord.ChannelID `json:"afk_channel_id"`
	IdleAfter     int               `json:"afk_timeout"`
	Verification  int               `json:"verification_level"`
	Filter        int               `json:"explicit_content_filter"`
	BoostBar      bool              `json:"premium_progress_bar_enabled"`
	Boosts        int               `json:"premium_subscription_count"`
	BoostLevel    int               `json:"premium_tier"`
	Features      []string          `json:"features"`
	RulesChannel  discord.ChannelID `json:"rules_channel_id"`
	NewsChannel   discord.ChannelID `json:"public_updates_channel_id"`
	SafetyChannel discord.ChannelID `json:"safety_alerts_channel_id"`
	Language      string            `json:"preferred_locale"`
	TwoFactor     int               `json:"mfa_level"`
}

// What Discord does not write in the system channel, by the bits of its
// flags.
const (
	quietJoins = 1 << iota
	quietBoosts
	quietTips
	quietReplies
)

// How a guild says whether it shows what its members play.
const (
	feedOn  = "ACTIVITY_FEED_ENABLED_BY_USER"
	feedOff = "ACTIVITY_FEED_DISABLED_BY_USER"
)

// What else the features of a guild say of its settings. A community has
// its alerts unless it says otherwise, and any other only if it says so.
const (
	pruneAdmins = "PRUNE_REQUIRES_ADMIN"
	alertsOff   = "RAID_ALERTS_DISABLED"
	alertsOn    = "NON_COMMUNITY_RAID_ALERTS"
)

// turned is the features with one of them there or not.
func turned(features []string, name string, on bool) []string {
	features = slices.DeleteFunc(features, func(f string) bool { return f == name })
	if on {
		features = append(features, name)
	}
	return features
}

func guildPath(guild backend.ID) string { return api.EndpointGuilds + guild.String() }

// idOrNull is an ID for a request, where none is null.
func idOrNull(id backend.ID) any {
	if !id.Valid() {
		return nil
	}
	return id.String()
}

func (s *Session) GuildSettings(ctx context.Context, guild backend.ID) (backend.GuildSettings, error) {
	var g guildAnswer
	if err := s.ask(ctx, &g, "GET", guildPath(guild), nil); err != nil {
		return backend.GuildSettings{}, err
	}
	out := backend.GuildSettings{
		Description: g.Description, SystemChannel: idOf(g.SystemChannel),
		Welcome: g.SystemFlags&quietJoins == 0, WelcomeReplies: g.SystemFlags&quietReplies == 0,
		BoostNotes: g.SystemFlags&quietBoosts == 0, Tips: g.SystemFlags&quietTips == 0,
		MentionsOnly: g.Notify == 1, IdleChannel: idOf(g.IdleChannel), IdleAfter: time.Duration(g.IdleAfter) * time.Second,
		Verification: g.Verification, Filter: g.Filter, BoostBar: g.BoostBar, Boosts: g.Boosts, BoostLevel: g.BoostLevel,
		Community: slices.Contains(g.Features, "COMMUNITY"), NoFeed: slices.Contains(g.Features, feedOff),
		Rules: idOf(g.RulesChannel), Updates: idOf(g.NewsChannel), Safety: idOf(g.SafetyChannel), Language: g.Language,
		TwoFactor: g.TwoFactor == 1, PruneAdmins: slices.Contains(g.Features, pruneAdmins),
	}
	if out.Community {
		out.Alerts = !slices.Contains(g.Features, alertsOff)
	} else {
		out.Alerts = slices.Contains(g.Features, alertsOn)
	}
	if me, err := s.state.Cabinet.Me(); err == nil {
		out.OwnFactor = me.MFA
	}
	// The widget is the server's managers' to read: without it the rest
	// still stands.
	var w struct {
		Enabled bool              `json:"enabled"`
		Channel discord.ChannelID `json:"channel_id"`
	}
	if err := s.ask(ctx, &w, "GET", guildPath(guild)+"/widget", nil); err == nil {
		out.Widget, out.WidgetChannel = w.Enabled, idOf(w.Channel)
	}
	return out, nil
}

// settingsPatch is what to send Discord to turn was into now, and nil if
// nothing of the guild itself differs.
func settingsPatch(was, now backend.GuildSettings) map[string]any {
	flags := func(g backend.GuildSettings) int {
		out := 0
		for bit, on := range map[int]bool{quietJoins: g.Welcome, quietReplies: g.WelcomeReplies, quietBoosts: g.BoostNotes, quietTips: g.Tips} {
			if !on {
				out |= bit
			}
		}
		return out
	}
	patch := map[string]any{}
	if was.Description != now.Description {
		patch["description"] = now.Description
	}
	if was.SystemChannel != now.SystemChannel {
		patch["system_channel_id"] = idOrNull(now.SystemChannel)
	}
	if flags(was) != flags(now) {
		patch["system_channel_flags"] = flags(now)
	}
	if was.MentionsOnly != now.MentionsOnly {
		patch["default_message_notifications"] = map[bool]int{false: 0, true: 1}[now.MentionsOnly]
	}
	if was.IdleChannel != now.IdleChannel {
		patch["afk_channel_id"] = idOrNull(now.IdleChannel)
	}
	if was.IdleAfter != now.IdleAfter {
		patch["afk_timeout"] = int(now.IdleAfter / time.Second)
	}
	if was.Verification != now.Verification {
		patch["verification_level"] = now.Verification
	}
	if was.Filter != now.Filter {
		patch["explicit_content_filter"] = now.Filter
	}
	for name, ids := range map[string][2]backend.ID{"rules_channel_id": {was.Rules, now.Rules},
		"public_updates_channel_id": {was.Updates, now.Updates}, "safety_alerts_channel_id": {was.Safety, now.Safety}} {
		if ids[0] != ids[1] {
			patch[name] = idOrNull(ids[1])
		}
	}
	if was.Language != now.Language {
		patch["preferred_locale"] = now.Language
	}
	if was.BoostBar != now.BoostBar {
		patch["premium_progress_bar_enabled"] = now.BoostBar
	}
	if len(patch) == 0 {
		return nil
	}
	return patch
}

// changedFeatures are a guild's features with what now has other than was.
func changedFeatures(features []string, was, now backend.GuildSettings) []string {
	if was.NoFeed != now.NoFeed {
		features = turned(turned(features, feedOn, !now.NoFeed), feedOff, now.NoFeed)
	}
	if was.PruneAdmins != now.PruneAdmins {
		features = turned(features, pruneAdmins, now.PruneAdmins)
	}
	if was.Alerts != now.Alerts {
		if now.Community {
			features = turned(features, alertsOff, !now.Alerts)
		} else {
			features = turned(features, alertsOn, now.Alerts)
		}
	}
	return features
}

func (s *Session) SetGuildSettings(ctx context.Context, guild backend.ID, was, now backend.GuildSettings) error {
	patch := settingsPatch(was, now)
	if was.NoFeed != now.NoFeed || was.Alerts != now.Alerts || was.PruneAdmins != now.PruneAdmins {
		// The features are sent all together: what is left out is lost.
		var g guildAnswer
		if err := s.ask(ctx, &g, "GET", guildPath(guild), nil); err != nil {
			return err
		}
		if patch == nil {
			patch = map[string]any{}
		}
		patch["features"] = changedFeatures(g.Features, was, now)
	}
	if patch != nil {
		if err := s.ask(ctx, nil, "PATCH", guildPath(guild), patch); err != nil {
			return err
		}
		s.mu.Lock()
		if s.boostBars == nil {
			s.boostBars = map[discord.GuildID]bool{}
		}
		s.boostBars[discord.GuildID(guild)] = now.BoostBar
		s.mu.Unlock()
		s.emit(backend.GuildsChanged{})
	}
	if was.TwoFactor != now.TwoFactor {
		if err := s.ask(ctx, nil, "POST", guildPath(guild)+"/mfa", map[string]any{"level": map[bool]int{true: 1}[now.TwoFactor]}); err != nil {
			return err
		}
	}
	if was.Widget != now.Widget || was.WidgetChannel != now.WidgetChannel {
		return s.ask(ctx, nil, "PATCH", guildPath(guild)+"/widget",
			map[string]any{"enabled": now.Widget, "channel_id": idOrNull(now.WidgetChannel)})
	}
	return nil
}

func (s *Session) EnableCommunity(ctx context.Context, guild backend.ID, c backend.CommunityStart) error {
	var g guildAnswer
	if err := s.ask(ctx, &g, "GET", guildPath(guild), nil); err != nil {
		return err
	}
	// "1" asks Discord to make the channel.
	channel := func(id backend.ID, make bool) any {
		if make {
			return "1"
		}
		return idOrNull(id)
	}
	if err := s.ask(ctx, nil, "PATCH", guildPath(guild), map[string]any{
		"features":         append(slices.DeleteFunc(g.Features, func(f string) bool { return f == "COMMUNITY" }), "COMMUNITY"),
		"rules_channel_id": channel(c.Rules, c.NewRules), "public_updates_channel_id": channel(c.Updates, c.NewUpdates),
		// A community checks who writes and what is shown, and tells its
		// members only of their mentions.
		"verification_level": max(g.Verification, 1), "explicit_content_filter": 2, "default_message_notifications": 1,
	}); err != nil {
		return err
	}
	if everyone := s.Everyone(guild); everyone.ID.Valid() && everyone.Permissions&backend.RiskyPermissions != 0 {
		e := everyone.Edit()
		e.Permissions &^= backend.RiskyPermissions
		return s.EditRole(ctx, guild, everyone.ID, e)
	}
	return nil
}

func (s *Session) DisableCommunity(ctx context.Context, guild backend.ID) error {
	var g guildAnswer
	if err := s.ask(ctx, &g, "GET", guildPath(guild), nil); err != nil {
		return err
	}
	features := slices.DeleteFunc(slices.Clone(g.Features), func(f string) bool { return f == "COMMUNITY" })
	return s.ask(ctx, nil, "PATCH", guildPath(guild),
		map[string]any{"features": features, "rules_channel_id": nil, "public_updates_channel_id": nil})
}

func (s *Session) DeleteGuild(ctx context.Context, guild backend.ID) error {
	return s.ask(ctx, nil, "POST", guildPath(guild)+"/delete", map[string]any{})
}

// rulesLabel is what Discord's own client calls the rules of a server.
const rulesLabel = "Read and agree to the server rules"

type rulesAnswer struct {
	Fields []rulesField `json:"form_fields"`
}

type rulesField struct {
	Type     string   `json:"field_type"`
	Label    string   `json:"label"`
	Values   []string `json:"values"`
	Required bool     `json:"required"`
}

func (s *Session) ServerRules(ctx context.Context, guild backend.ID) ([]string, bool, error) {
	var g guildAnswer
	if err := s.ask(ctx, &g, "GET", guildPath(guild), nil); err != nil {
		return nil, false, err
	}
	var a rulesAnswer
	// A server that never had rules has no form: that is no failure.
	if err := s.ask(ctx, &a, "GET", guildPath(guild)+"/member-verification?with_guild=false", nil); err != nil && !missing(err) {
		return nil, false, err
	}
	var rules []string
	for _, f := range a.Fields {
		if f.Type == "TERMS" {
			rules = append(rules, f.Values...)
		}
	}
	return rules, slices.Contains(g.Features, "MEMBER_VERIFICATION_GATE_ENABLED"), nil
}

// missing reports whether Discord answered that there is no such thing.
func missing(err error) bool {
	var he *httputil.HTTPError
	return errors.As(err, &he) && he.Status == http.StatusNotFound
}

func (s *Session) SetServerRules(ctx context.Context, guild backend.ID, rules []string, on bool) error {
	fields := []rulesField{}
	if len(rules) > 0 {
		fields = append(fields, rulesField{Type: "TERMS", Label: rulesLabel, Values: rules, Required: true})
	}
	return s.ask(ctx, nil, "PATCH", guildPath(guild)+"/member-verification",
		map[string]any{"form_fields": fields, "enabled": on && len(rules) > 0})
}

func (s *Session) AddSticker(ctx context.Context, guild backend.ID, name, emoji, filename string, picture []byte) error {
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	for _, field := range [][2]string{{"name", name}, {"tags", emoji}, {"description", ""}} {
		if err := form.WriteField(field[0], field[1]); err != nil {
			return err
		}
	}
	// Discord takes the picture by what the part says it is.
	part := textproto.MIMEHeader{}
	part.Set("Content-Disposition", `form-data; name="file"; filename="`+strings.NewReplacer(`\`, "", `"`, "").Replace(filename)+`"`)
	part.Set("Content-Type", http.DetectContentType(picture))
	file, err := form.CreatePart(part)
	if err != nil {
		return err
	}
	if _, err := file.Write(picture); err != nil {
		return err
	}
	if err := form.Close(); err != nil {
		return err
	}
	return s.ask(ctx, nil, "POST", guildPath(guild)+"/stickers", nil,
		httputil.WithBody(io.NopCloser(&body)), httputil.WithContentType(form.FormDataContentType()))
}

func (s *Session) EditSticker(ctx context.Context, guild, sticker backend.ID, name string) error {
	return s.ask(ctx, nil, "PATCH", guildPath(guild)+"/stickers/"+sticker.String(), map[string]any{"name": name})
}

func (s *Session) DeleteSticker(ctx context.Context, guild, sticker backend.ID) error {
	return s.ask(ctx, nil, "DELETE", guildPath(guild)+"/stickers/"+sticker.String(), nil)
}

func (s *Session) Sounds(ctx context.Context, guild backend.ID) ([]backend.Sound, error) {
	var a struct {
		Items []struct {
			ID    discord.Snowflake `json:"sound_id"`
			Name  string            `json:"name"`
			Emoji string            `json:"emoji_name"`
			User  discord.User      `json:"user"`
		} `json:"items"`
	}
	if err := s.ask(ctx, &a, "GET", guildPath(guild)+"/soundboard-sounds", nil); err != nil {
		return nil, err
	}
	out := make([]backend.Sound, len(a.Items))
	for i, it := range a.Items {
		out[i] = backend.Sound{ID: backend.ID(it.ID), Name: it.Name, Emoji: it.Emoji, By: s.user(it.User, discord.GuildID(guild)),
			URL: cdn + "soundboard-sounds/" + it.ID.String()}
	}
	return out, nil
}

func (s *Session) AddSound(ctx context.Context, guild backend.ID, name, emoji, filename string, sound []byte) error {
	kind := "audio/mpeg"
	if strings.HasSuffix(strings.ToLower(filename), ".ogg") {
		kind = "audio/ogg"
	}
	body := map[string]any{"name": name, "volume": 1, "sound": "data:" + kind + ";base64," + base64.StdEncoding.EncodeToString(sound)}
	if emoji != "" {
		body["emoji_name"] = emoji
	}
	return s.ask(ctx, nil, "POST", guildPath(guild)+"/soundboard-sounds", body)
}

func (s *Session) DeleteSound(ctx context.Context, guild, sound backend.ID) error {
	return s.ask(ctx, nil, "DELETE", guildPath(guild)+"/soundboard-sounds/"+sound.String(), nil)
}

func (s *Session) SearchMembers(ctx context.Context, guild backend.ID, query string) ([]backend.MemberRecord, error) {
	body := map[string]any{"limit": 100, "and_query": map[string]any{}, "or_query": map[string]any{}}
	if query != "" {
		body["or_query"] = map[string]any{"usernames": map[string]any{"or_query": []string{query}}}
	}
	var a struct {
		Members []struct {
			Member discord.Member `json:"member"`
			Invite string         `json:"source_invite_code"`
		} `json:"members"`
		// Discord reads a server's members into its index the first time
		// they are asked for, and says how long that takes.
		RetryAfter float64 `json:"retry_after"`
	}
	for try := 0; ; try++ {
		a.RetryAfter = 0
		if err := s.ask(ctx, &a, "POST", guildPath(guild)+"/members-search", body); err != nil {
			return nil, err
		}
		if a.RetryAfter == 0 || try == 3 {
			break
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(time.Duration(min(a.RetryAfter, 5) * float64(time.Second))):
		}
	}
	out := make([]backend.MemberRecord, len(a.Members))
	for i, m := range a.Members {
		out[i] = backend.MemberRecord{
			User: s.member(m.Member, discord.GuildID(guild)), Joined: m.Member.Joined.Time(), Created: m.Member.User.ID.Time(),
			Invite: m.Invite, Roles: s.heldRoles(discord.GuildID(guild), m.Member.RoleIDs),
		}
	}
	return out, nil
}

func (s *Session) PruneCount(ctx context.Context, guild backend.ID, days int) (int, error) {
	var a struct {
		Pruned int `json:"pruned"`
	}
	err := s.ask(ctx, &a, "GET", guildPath(guild)+"/prune?days="+strconv.Itoa(days), nil)
	return a.Pruned, err
}

func (s *Session) Prune(ctx context.Context, guild backend.ID, days int) (int, error) {
	var a struct {
		Pruned int `json:"pruned"`
	}
	err := s.ask(ctx, &a, "POST", guildPath(guild)+"/prune", map[string]any{"days": days, "compute_prune_count": true})
	return a.Pruned, err
}

func (s *Session) Webhooks(ctx context.Context, guild backend.ID) ([]backend.Webhook, error) {
	var list []struct {
		ID      discord.Snowflake `json:"id"`
		Type    int               `json:"type"`
		Name    string            `json:"name"`
		Avatar  string            `json:"avatar"`
		Channel discord.ChannelID `json:"channel_id"`
		Token   string            `json:"token"`
		User    discord.User      `json:"user"`
	}
	if err := s.ask(ctx, &list, "GET", guildPath(guild)+"/webhooks", nil); err != nil {
		return nil, err
	}
	var out []backend.Webhook
	for _, w := range list {
		if w.Type != 1 { // a followed channel, or an app's
			continue
		}
		hook := backend.Webhook{ID: backend.ID(w.ID), Name: w.Name, Channel: idOf(w.Channel), By: s.user(w.User, discord.GuildID(guild))}
		if w.Avatar != "" {
			hook.AvatarURL = cdn + "avatars/" + w.ID.String() + "/" + w.Avatar + ".png?size=64"
		}
		if w.Token != "" {
			hook.URL = "https://discord.com/api/webhooks/" + w.ID.String() + "/" + w.Token
		}
		out = append(out, hook)
	}
	return out, nil
}

func (s *Session) CreateWebhook(ctx context.Context, channel backend.ID, name string) error {
	return s.ask(ctx, nil, "POST", api.EndpointChannels+channel.String()+"/webhooks", map[string]any{"name": name})
}

func (s *Session) EditWebhook(ctx context.Context, webhook backend.ID, name string, channel backend.ID) error {
	return s.ask(ctx, nil, "PATCH", api.Endpoint+"webhooks/"+webhook.String(), map[string]any{"name": name, "channel_id": channel.String()})
}

func (s *Session) DeleteWebhook(ctx context.Context, webhook backend.ID) error {
	return s.ask(ctx, nil, "DELETE", api.Endpoint+"webhooks/"+webhook.String(), nil)
}

func (s *Session) Apps(ctx context.Context, guild backend.ID) ([]backend.App, error) {
	var list []struct {
		ID          discord.Snowflake `json:"id"`
		Name        string            `json:"name"`
		Type        string            `json:"type"`
		User        discord.User      `json:"user"`
		Application *struct {
			ID   discord.Snowflake `json:"id"`
			Name string            `json:"name"`
			Icon string            `json:"icon"`
		} `json:"application"`
	}
	if err := s.ask(ctx, &list, "GET", guildPath(guild)+"/integrations?include_applications=true", nil); err != nil {
		return nil, err
	}
	var out []backend.App
	for _, in := range list {
		if in.Type != "discord" || in.Application == nil {
			continue
		}
		app := backend.App{ID: backend.ID(in.ID), Name: in.Application.Name, By: s.user(in.User, discord.GuildID(guild)), Added: in.ID.Time()}
		if in.Application.Icon != "" {
			app.IconURL = cdn + "app-icons/" + in.Application.ID.String() + "/" + in.Application.Icon + ".png?size=64"
		}
		out = append(out, app)
	}
	return out, nil
}

func (s *Session) RemoveApp(ctx context.Context, guild, app backend.ID) error {
	return s.ask(ctx, nil, "DELETE", guildPath(guild)+"/integrations/"+app.String(), nil)
}

// autoRule is a rule of AutoMod as Discord has it.
type autoRule struct {
	ID      discord.Snowflake `json:"id,omitempty"`
	Name    string            `json:"name"`
	Enabled bool              `json:"enabled"`
	Event   int               `json:"event_type"`
	Trigger int               `json:"trigger_type"`
	Meta    autoMeta          `json:"trigger_metadata"`
	Actions []autoAction      `json:"actions"`
	// Whom the rule passes over.
	ExemptRoles    []string `json:"exempt_roles"`
	ExemptChannels []string `json:"exempt_channels"`
}

type autoMeta struct {
	Words    []string `json:"keyword_filter,omitempty"`
	Patterns []string `json:"regex_patterns,omitempty"`
	Allow    []string `json:"allow_list,omitempty"`
	Presets  []int    `json:"presets,omitempty"`
	Mentions int      `json:"mention_total_limit,omitempty"`
	Raids    *bool    `json:"mention_raid_protection_enabled,omitempty"`
}

type autoAction struct {
	Type int `json:"type"`
	Meta struct {
		Channel discord.ChannelID `json:"channel_id,omitempty"`
		Seconds int               `json:"duration_seconds,omitempty"`
		Message string            `json:"custom_message,omitempty"`
	} `json:"metadata"`
}

// What a rule does, and what a rule of flagged words flags, by Discord's
// numbers.
const (
	autoBlock, autoAlert, autoTimeout   = 1, 2, 3
	autoSilence                         = 4 // all that a member would do
	autoProfanity, autoSexual, autoSlur = 1, 2, 3
)

func idsOfText(list []string) []backend.ID {
	var out []backend.ID
	for _, text := range list {
		if id, err := discord.ParseSnowflake(text); err == nil {
			out = append(out, backend.ID(id))
		}
	}
	return out
}

func textOfIDs(list []backend.ID) []string {
	out := make([]string, len(list))
	for i, id := range list {
		out[i] = id.String()
	}
	return out
}

func (r autoRule) rule() backend.AutoRule {
	out := backend.AutoRule{
		ID: backend.ID(r.ID), Name: r.Name, Kind: backend.AutoKind(r.Trigger), Enabled: r.Enabled,
		Words: r.Meta.Words, Patterns: r.Meta.Patterns, Allow: r.Meta.Allow, Mentions: r.Meta.Mentions,
		Raids:     r.Meta.Raids != nil && *r.Meta.Raids,
		PassRoles: idsOfText(r.ExemptRoles), PassChannels: idsOfText(r.ExemptChannels),
		Profanity: slices.Contains(r.Meta.Presets, autoProfanity), Sexual: slices.Contains(r.Meta.Presets, autoSexual),
		Slurs: slices.Contains(r.Meta.Presets, autoSlur),
	}
	for _, a := range r.Actions {
		switch a.Type {
		case autoBlock:
			out.Block, out.Message = true, a.Meta.Message
		case autoSilence:
			out.Block = true
		case autoAlert:
			out.Alert = idOf(a.Meta.Channel)
		case autoTimeout:
			out.Timeout = time.Duration(a.Meta.Seconds) * time.Second
		}
	}
	return out
}

// autoRuleOf is a rule as Discord takes it.
func autoRuleOf(r backend.AutoRule) autoRule {
	out := autoRule{
		Name: r.Name, Enabled: r.Enabled, Event: 1, Trigger: int(r.Kind),
		ExemptRoles: textOfIDs(r.PassRoles), ExemptChannels: textOfIDs(r.PassChannels),
	}
	switch r.Kind {
	case backend.AutoWords, backend.AutoNames:
		out.Meta.Words, out.Meta.Patterns, out.Meta.Allow = r.Words, r.Patterns, r.Allow
	case backend.AutoFlagged:
		out.Meta.Allow = r.Allow
		for preset, on := range map[int]bool{autoProfanity: r.Profanity, autoSexual: r.Sexual, autoSlur: r.Slurs} {
			if on {
				out.Meta.Presets = append(out.Meta.Presets, preset)
			}
		}
		slices.Sort(out.Meta.Presets)
	case backend.AutoMentions:
		out.Meta.Mentions, out.Meta.Raids = r.Mentions, &r.Raids
	}
	switch {
	case r.Kind == backend.AutoNames:
		out.Event = 2 // as a member joins or changes
		out.Actions = append(out.Actions, autoAction{Type: autoSilence})
	case r.Block:
		a := autoAction{Type: autoBlock}
		a.Meta.Message = r.Message
		out.Actions = append(out.Actions, a)
	}
	if r.Alert.Valid() {
		a := autoAction{Type: autoAlert}
		a.Meta.Channel = discord.ChannelID(r.Alert)
		out.Actions = append(out.Actions, a)
	}
	// Only rules of words and of mentions can silence.
	if r.Timeout > 0 && (r.Kind == backend.AutoWords || r.Kind == backend.AutoMentions) {
		a := autoAction{Type: autoTimeout}
		a.Meta.Seconds = int(r.Timeout / time.Second)
		out.Actions = append(out.Actions, a)
	}
	return out
}

func (s *Session) AutoRules(ctx context.Context, guild backend.ID) ([]backend.AutoRule, error) {
	var list []autoRule
	if err := s.ask(ctx, &list, "GET", guildPath(guild)+"/auto-moderation/rules", nil); err != nil {
		return nil, err
	}
	out := make([]backend.AutoRule, len(list))
	for i, r := range list {
		out[i] = r.rule()
	}
	return out, nil
}

func (s *Session) SaveAutoRule(ctx context.Context, guild backend.ID, r backend.AutoRule) error {
	path := guildPath(guild) + "/auto-moderation/rules"
	body := autoRuleOf(r)
	if !r.ID.Valid() {
		return s.ask(ctx, nil, "POST", path, body)
	}
	patch := map[string]any{"name": body.Name, "enabled": body.Enabled, "trigger_metadata": body.Meta, "actions": body.Actions,
		"exempt_roles": body.ExemptRoles, "exempt_channels": body.ExemptChannels}
	return s.ask(ctx, nil, "PATCH", path+"/"+r.ID.String(), patch)
}

func (s *Session) DeleteAutoRule(ctx context.Context, guild, rule backend.ID) error {
	return s.ask(ctx, nil, "DELETE", guildPath(guild)+"/auto-moderation/rules/"+rule.String(), nil)
}

type templateAnswer struct {
	Code        string `json:"code"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Uses        int    `json:"usage_count"`
	Dirty       *bool  `json:"is_dirty"`
}

func (s *Session) Template(ctx context.Context, guild backend.ID) (backend.TemplateLink, error) {
	var list []templateAnswer
	if err := s.ask(ctx, &list, "GET", guildPath(guild)+"/templates", nil); err != nil || len(list) == 0 {
		return backend.TemplateLink{}, err
	}
	t := list[0]
	return backend.TemplateLink{Code: t.Code, Name: t.Name, Description: t.Description, Uses: t.Uses, Stale: t.Dirty != nil && *t.Dirty}, nil
}

func (s *Session) SaveTemplate(ctx context.Context, guild backend.ID, name, description string) error {
	now, err := s.Template(ctx, guild)
	if err != nil {
		return err
	}
	body := map[string]any{"name": name, "description": description}
	if now.Code == "" {
		return s.ask(ctx, nil, "POST", guildPath(guild)+"/templates", body)
	}
	return s.ask(ctx, nil, "PATCH", guildPath(guild)+"/templates/"+url.PathEscape(now.Code), body)
}

func (s *Session) SyncTemplate(ctx context.Context, guild backend.ID) error {
	return s.withTemplate(ctx, guild, "PUT")
}

func (s *Session) DeleteTemplate(ctx context.Context, guild backend.ID) error {
	return s.withTemplate(ctx, guild, "DELETE")
}

func (s *Session) withTemplate(ctx context.Context, guild backend.ID, method string) error {
	now, err := s.Template(ctx, guild)
	if err != nil || now.Code == "" {
		return err
	}
	return s.ask(ctx, nil, method, guildPath(guild)+"/templates/"+url.PathEscape(now.Code), nil)
}

// guildSize is how many are in a server, and when the account came to it.
type guildSize struct {
	members int
	joined  time.Time
}

// noteBoostBars reads which servers show their boosts over their channels,
// which arikawa leaves out, and how many are in them. Discord sends a user the lasting part of a
// server apart from the rest.
func (s *Session) noteBoostBars(ready []byte) {
	type part struct {
		Bar bool `json:"premium_progress_bar_enabled"`
	}
	var in struct {
		Guilds []struct {
			ID discord.GuildID `json:"id"`
			part
			Properties part      `json:"properties"`
			Members    int       `json:"member_count"`
			Joined     time.Time `json:"joined_at"`
		} `json:"guilds"`
	}
	if err := json.Unmarshal(ready, &in); err != nil {
		slog.Warn("boosts at sign-in", "err", err)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.boostBars, s.sizes = map[discord.GuildID]bool{}, map[discord.GuildID]guildSize{}
	for _, g := range in.Guilds {
		s.boostBars[g.ID] = g.Bar || g.Properties.Bar
		s.sizes[g.ID] = guildSize{g.Members, g.Joined}
	}
}

func (s *Session) Pauses(ctx context.Context, guild backend.ID) (backend.Pauses, error) {
	var g struct {
		Paused struct {
			Invites  time.Time `json:"invites_disabled_until"`
			Messages time.Time `json:"dms_disabled_until"`
		} `json:"incidents_data"`
	}
	err := s.ask(ctx, &g, "GET", guildPath(guild), nil)
	return backend.Pauses(g.Paused), err
}

func (s *Session) SetPauses(ctx context.Context, guild backend.ID, p backend.Pauses) error {
	until := func(t time.Time) any {
		if t.IsZero() {
			return nil
		}
		return t.UTC().Format(time.RFC3339)
	}
	return s.ask(ctx, nil, "PUT", guildPath(guild)+"/incident-actions",
		map[string]any{"invites_disabled_until": until(p.Invites), "dms_disabled_until": until(p.Messages)})
}

func (s *Session) ReportRaid(ctx context.Context, guild backend.ID) error {
	return s.ask(ctx, nil, "POST", guildPath(guild)+"/auto-moderation/report-raid", nil)
}
