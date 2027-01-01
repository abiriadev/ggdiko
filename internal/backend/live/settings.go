package live

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"log/slog"
	"slices"
	"time"

	"github.com/diamondburned/arikawa/v3/api"
	"github.com/diamondburned/arikawa/v3/discord"
	"github.com/diamondburned/arikawa/v3/gateway"
	"github.com/diamondburned/arikawa/v3/utils/handler"
	"github.com/diamondburned/arikawa/v3/utils/httputil"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// folderOf is the folder the user keeps a server in, if any. Discord also
// lists the servers in no folder as folders, of one and with no ID.
func folderOf(folders []gateway.GuildFolder, id discord.GuildID) backend.Folder {
	for _, f := range folders {
		if f.ID != 0 && slices.Contains(f.GuildIDs, id) {
			return backend.Folder{ID: int64(f.ID), Name: f.Name, Color: uint32(max(f.Color, 0)) & 0xffffff}
		}
	}
	return backend.Folder{}
}

func (s *Session) guildMuted(id discord.GuildID) bool { return s.state.MutedState.Guild(id, false) }

// keepOverrides makes up for how Discord says that a channel is no longer
// muted: it leaves the channel out of the server's list, where ningen,
// which adds what it is told to what it knows, would hold it muted still.
// The channels that went missing are put back as not muted before ningen
// sees the list.
func (s *Session) keepOverrides() {
	known := map[discord.GuildID][]discord.ChannelID{}
	note := func(g gateway.UserGuildSetting) {
		var ids []discord.ChannelID
		for _, o := range g.ChannelOverrides {
			ids = append(ids, o.ChannelID)
		}
		known[g.GuildID] = ids
	}
	s.state.PreHandler = handler.New()
	// Synchronous handlers run one event at a time: known needs no lock.
	s.state.PreHandler.AddSyncHandler(func(ev *gateway.ReadyEvent) {
		clear(known)
		for _, g := range ev.UserGuildSettings {
			note(g)
		}
	})
	s.state.PreHandler.AddSyncHandler(func(ev *gateway.UserGuildSettingsUpdateEvent) {
		old := known[ev.GuildID]
		note(ev.UserGuildSetting)
		for _, id := range old {
			if !slices.Contains(known[ev.GuildID], id) {
				ev.ChannelOverrides = append(ev.ChannelOverrides, gateway.UserChannelOverride{ChannelID: id, Notifications: gateway.GuildDefaults})
			}
		}
	})
}

func (s *Session) SetMuted(ctx context.Context, guild, channel backend.ID, m backend.Mute) error {
	setting := map[string]any{"muted": m.On}
	if m.On {
		// A window of -1 is Discord's for good.
		config := map[string]any{"selected_time_window": -1, "end_time": nil}
		if m.For > 0 {
			config["selected_time_window"] = int(m.For / time.Second)
			config["end_time"] = time.Now().Add(m.For).UTC().Format(time.RFC3339)
		}
		setting["mute_config"] = config
	}
	if s.isThread(channel) {
		return s.setThread(ctx, channel, setting)
	}
	if channel.Valid() {
		setting = map[string]any{"channel_overrides": map[string]any{channel.String(): setting}}
	}
	where := "@me"
	if guild != backend.Home {
		where = guild.String()
	}
	return s.state.Client.WithContext(ctx).FastRequest("PATCH", api.EndpointMe+"/guilds/"+where+"/settings", httputil.WithJSONBody(setting))
}

// notifyOf reads Discord's setting.
func notifyOf(n gateway.UserNotification) backend.Notify {
	switch n {
	case gateway.AllNotifications:
		return backend.NotifyAll
	case gateway.OnlyMentions:
		return backend.NotifyMentions
	case gateway.NoNotifications:
		return backend.NotifyNothing
	}
	return backend.NotifyDefault
}

// channelNotify is what the account chose for a channel, if anything.
func (s *Session) channelNotify(id discord.ChannelID) backend.Notify {
	// ningen gives one that has nothing of its own the level of its server.
	guild := discord.GuildID(0)
	if c, err := s.state.Cabinet.Channel(id); err == nil {
		guild = c.GuildID
	}
	for _, o := range s.state.MutedState.GuildSettings(guild).ChannelOverrides {
		if o.ChannelID == id {
			return notifyOf(o.Notifications)
		}
	}
	return backend.NotifyDefault
}

// guildNotify is what the account is told of in a server: what it chose,
// or what the server has for those who did not.
func (s *Session) guildNotify(g discord.Guild) backend.Notify {
	if n := notifyOf(s.state.MutedState.GuildSettings(g.ID).Notifications); n != backend.NotifyDefault {
		return n
	}
	if g.Notification == discord.OnlyMentions {
		return backend.NotifyMentions
	}
	return backend.NotifyAll
}

func (s *Session) SetNotify(ctx context.Context, guild, channel backend.ID, n backend.Notify) error {
	if s.isThread(channel) {
		flags := map[backend.Notify]discord.ThreadMemberFlags{
			backend.NotifyAll: threadAll, backend.NotifyMentions: threadMentions, backend.NotifyNothing: threadNothing,
		}[n]
		return s.setThread(ctx, channel, map[string]any{"flags": flags})
	}
	level := map[backend.Notify]gateway.UserNotification{
		backend.NotifyDefault: gateway.GuildDefaults, backend.NotifyAll: gateway.AllNotifications,
		backend.NotifyMentions: gateway.OnlyMentions, backend.NotifyNothing: gateway.NoNotifications,
	}[n]
	setting := map[string]any{"message_notifications": int(level)}
	if channel.Valid() {
		setting = map[string]any{"channel_overrides": map[string]any{channel.String(): setting}}
	}
	where := "@me"
	if guild != backend.Home {
		where = guild.String()
	}
	return s.state.Client.WithContext(ctx).FastRequest("PATCH", api.EndpointMe+"/guilds/"+where+"/settings", httputil.WithJSONBody(setting))
}

// MarkUnread tells Discord that the channel was read only up to before
// the message, as its own client does for "Mark Unread".
func (s *Session) MarkUnread(ctx context.Context, channel, message backend.ID) error {
	before := discord.MessageID(message - 1)
	err := s.state.Client.WithContext(ctx).FastRequest("POST",
		api.EndpointChannels+channel.String()+"/messages/"+before.String()+"/ack",
		httputil.WithJSONBody(map[string]any{"manual": true, "mention_count": 0}))
	if err != nil {
		return err
	}
	if rs := s.state.ReadState.ReadState(discord.ChannelID(channel)); rs != nil {
		rs.LastMessageID = before
	}
	s.emit(backend.ReadChanged{ChannelID: channel})
	return nil
}

func (s *Session) Self() backend.Self {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.self
}

// noteSelf takes up what an event says of the account's own status.
func (s *Session) noteSelf(change func(*backend.Self)) {
	s.mu.Lock()
	old := s.self
	change(&s.self)
	changed := s.self != old
	s.mu.Unlock()
	if changed {
		s.emit(backend.SelfChanged{})
	}
}

// ownStatus reads a status of the account's own, which unlike another's
// can be told to be invisible.
func ownStatus(status discord.Status) backend.Status {
	if status == discord.InvisibleStatus {
		return backend.StatusInvisible
	}
	return statusOf(status)
}

// noteSettings takes the status out of settings, which in an update hold
// only what changed.
func (s *Session) noteSettings(settings gateway.UserSettings) {
	s.noteSelf(func(self *backend.Self) {
		if settings.Status != "" {
			self.Status = ownStatus(settings.Status)
		}
		if settings.CustomStatus != nil {
			self.Custom = settings.CustomStatus.Text
		}
	})
}

// askedBy reads who may send friend requests out of the event Discord
// starts with. An account that never chose has no word of it there, which
// means everyone, and which the settings read into a struct do not tell
// from nobody.
func askedBy(ready []byte) gateway.FriendSourceFlags {
	var said struct {
		Settings struct {
			From *gateway.FriendSourceFlags `json:"friend_source_flags"`
		} `json:"user_settings"`
	}
	if json.Unmarshal(ready, &said) != nil || said.Settings.From == nil {
		return gateway.FriendSourceFlags{All: true}
	}
	return *said.Settings.From
}

// optionsOf reads the account's choices out of the settings Discord sends
// whole, as it does at the start.
func optionsOf(u gateway.UserSettings, ready []byte) backend.Options {
	from := askedBy(ready)
	return backend.Options{
		Known:    true,
		Uploaded: u.InlineAttachmentMedia, Linked: u.InlineEmbedMedia, Embeds: u.RenderEmbeds, Reactions: u.RenderReactions,
		GIFs: u.GIFAutoPlay, Emoji: u.AnimateEmoji, Stickers: backend.Animate(min(max(u.AnimateStickers, 0), 2)),
		Emoticons: u.ConvertEmoticons, Compact: u.MessageDisplayCompact, TTS: u.EnableTTSCommand, Developer: u.DeveloperMode,
		ServerDMs: !u.DefaultGuildsRestricted, Activity: u.ShowCurrentGame,
		AskAnyone: from.All, AskFriendsOf: from.All || from.MutualFriends, AskMembers: from.All || from.MutualGuilds,
	}
}

// optionsChange is what to tell Discord for the account's choices to
// become now: only what differs from old.
func optionsChange(old, now backend.Options) map[string]any {
	change := map[string]any{}
	set := func(name string, a, b bool) {
		if a != b {
			change[name] = b
		}
	}
	set("inline_attachment_media", old.Uploaded, now.Uploaded)
	set("inline_embed_media", old.Linked, now.Linked)
	set("render_embeds", old.Embeds, now.Embeds)
	set("render_reactions", old.Reactions, now.Reactions)
	set("gif_auto_play", old.GIFs, now.GIFs)
	set("animate_emoji", old.Emoji, now.Emoji)
	set("convert_emoticons", old.Emoticons, now.Emoticons)
	set("message_display_compact", old.Compact, now.Compact)
	set("enable_tts_command", old.TTS, now.TTS)
	set("developer_mode", old.Developer, now.Developer)
	set("default_guilds_restricted", !old.ServerDMs, !now.ServerDMs)
	set("show_current_game", old.Activity, now.Activity)
	if old.AskAnyone != now.AskAnyone || old.AskFriendsOf != now.AskFriendsOf || old.AskMembers != now.AskMembers {
		change["friend_source_flags"] = map[string]bool{
			"all": now.AskAnyone, "mutual_friends": now.AskFriendsOf, "mutual_guilds": now.AskMembers,
		}
	}
	if old.Stickers != now.Stickers {
		change["animate_stickers"] = int(now.Stickers)
	}
	return change
}

func (s *Session) Options() backend.Options {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.options.Known {
		return backend.DefaultOptions()
	}
	return s.options
}

func (s *Session) SetOptions(ctx context.Context, o backend.Options) error {
	old := s.Options()
	o.Known = old.Known
	change := optionsChange(old, o)
	if len(change) == 0 {
		return nil
	}
	if err := s.changeSettings(ctx, change); err != nil {
		return err
	}
	o.Known = true
	s.mu.Lock()
	s.options = o
	s.mu.Unlock()
	s.emit(backend.OptionsChanged{})
	return nil
}

var statusNames = map[backend.Status]discord.Status{
	backend.StatusOnline: discord.OnlineStatus, backend.StatusIdle: discord.IdleStatus,
	backend.StatusDND: discord.DoNotDisturbStatus, backend.StatusInvisible: discord.InvisibleStatus,
}

// The part of the settings about the status, and its fields.
const (
	protoStatusPart    = 11
	protoStatus        = 1
	protoStatusExpires = 4
	protoStatusCreated = 5
)

// statusPart is what the settings say of the status with another one in
// it, set now and over at ends, or never if that is zero.
func statusPart(part []byte, status string, now, ends time.Time) ([]byte, error) {
	part, err := withField(part, protoStatus, dataField(protoStatus, dataField(1, []byte(status))))
	if err != nil {
		return nil, err
	}
	var until []byte
	if !ends.IsZero() {
		until = binary.LittleEndian.AppendUint64(binary.AppendUvarint(nil, protoStatusExpires<<3|1), uint64(ends.UnixMilli()))
	}
	if part, err = withField(part, protoStatusExpires, until); err != nil {
		return nil, err
	}
	return withField(part, protoStatusCreated, dataField(protoStatusCreated, numberField(1, uint64(now.UnixMilli()))))
}

func (s *Session) SetStatus(ctx context.Context, status backend.Status, lasts time.Duration) error {
	name, ok := statusNames[status]
	if !ok {
		return errors.New("not a status to choose")
	}
	now, ends := time.Now(), time.Time{}
	if lasts > 0 {
		ends = now.Add(lasts)
	}
	err := s.changeProto(ctx, protoPreloaded, map[int]func([]byte) ([]byte, error){
		protoStatusPart: func(part []byte) ([]byte, error) { return statusPart(part, string(name), now, ends) },
	})
	if err != nil {
		return err
	}
	// It is for the clients to end it, which Discord's do as well.
	s.mu.Lock()
	if s.statusEnd != nil {
		s.statusEnd.Stop()
		s.statusEnd = nil
	}
	if lasts > 0 {
		s.statusEnd = time.AfterFunc(lasts, func() {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			if err := s.SetStatus(ctx, backend.StatusOnline, 0); err != nil {
				slog.Warn("the status did not end", "err", err)
			}
		})
	}
	s.mu.Unlock()
	s.noteSelf(func(self *backend.Self) { self.Status = status })
	return s.tellPresence(ctx)
}

func (s *Session) SetCustomStatus(ctx context.Context, text string) error {
	var custom any
	if text != "" {
		custom = map[string]any{"text": text}
	}
	if err := s.changeSettings(ctx, map[string]any{"custom_status": custom}); err != nil {
		return err
	}
	s.noteSelf(func(self *backend.Self) { self.Custom = text })
	return s.tellPresence(ctx)
}

// changeSettings keeps a change in the account's settings, for its other
// clients and the sessions to come.
func (s *Session) changeSettings(ctx context.Context, change map[string]any) error {
	return s.state.Client.WithContext(ctx).FastRequest("PATCH", api.EndpointMe+"/settings", httputil.WithJSONBody(change))
}

// tellPresence says over the gateway how this session shows the account.
// The settings alone change nothing about a session that is running.
func (s *Session) tellPresence(ctx context.Context) error {
	self := s.Self()
	cmd := gateway.UpdatePresenceCommand{Status: statusNames[self.Status], Activities: []discord.Activity{}}
	if self.Custom != "" {
		cmd.Activities = append(cmd.Activities, discord.Activity{Name: "Custom Status", Type: discord.CustomActivity, State: self.Custom})
	}
	return s.state.SendGateway(ctx, &cmd)
}

func (s *Session) Arrange(ctx context.Context, entries []backend.RailEntry) error {
	// Discord keeps a server on its own as a folder of one with no ID.
	folders := make([]gateway.GuildFolder, 0, len(entries))
	wire := make([]map[string]any, 0, len(entries))
	for _, e := range entries {
		f := gateway.GuildFolder{ID: gateway.GuildFolderID(e.Folder.ID), Name: e.Folder.Name, Color: discord.Color(e.Folder.Color)}
		ids := make([]string, len(e.Guilds))
		for i, id := range e.Guilds {
			f.GuildIDs = append(f.GuildIDs, discord.GuildID(id))
			ids[i] = id.String()
		}
		folders = append(folders, f)
		w := map[string]any{"id": nil, "name": nil, "color": nil, "guild_ids": ids}
		if e.Folder.ID != 0 {
			w["id"] = e.Folder.ID
			if e.Folder.Name != "" {
				w["name"] = e.Folder.Name
			}
			if e.Folder.Color != 0 {
				w["color"] = e.Folder.Color
			}
		}
		wire = append(wire, w)
	}
	var order []discord.GuildID
	for _, f := range folders {
		order = append(order, f.GuildIDs...)
	}
	// Shown at once, and put back if Discord refuses.
	s.mu.Lock()
	oldOrder, oldFolders := s.order, s.folders
	s.order, s.folders = order, folders
	s.mu.Unlock()
	s.emit(backend.GuildsChanged{})
	if err := s.changeSettings(ctx, map[string]any{"guild_folders": wire}); err != nil {
		s.mu.Lock()
		s.order, s.folders = oldOrder, oldFolders
		s.mu.Unlock()
		s.emit(backend.GuildsChanged{})
		return err
	}
	return nil
}
