// Package live is the backend.Session that talks to Discord, through
// arikawa and ningen.
package live

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"github.com/diamondburned/arikawa/v3/utils/json/option"
	"github.com/diamondburned/arikawa/v3/utils/sendpart"
	"io"
	"log/slog"
	"maps"
	"mime/multipart"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/diamondburned/arikawa/v3/api"
	"github.com/diamondburned/arikawa/v3/discord"
	"github.com/diamondburned/arikawa/v3/gateway"
	"github.com/diamondburned/arikawa/v3/utils/httputil"
	"github.com/diamondburned/arikawa/v3/utils/ws"
	"github.com/diamondburned/ningen/v3"
	"github.com/diamondburned/ningen/v3/states/read"
	"github.com/twmb/murmur3"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// Session is a signed-in Discord account.
type Session struct {
	state *ningen.State
	// tags are the server tags read from Discord's answers.
	tags *tagBook
	// unseen is what came and was not read, by channel.
	unseen map[discord.ChannelID]unseen
	// requests are the direct messages that are only asked for.
	requests *requestBook
	// stand is how the account stands with others, as far as the library
	// does not tell.
	stand *standBook
	// kinds are the names of the categories of Discover, once asked for.
	kindsMu sync.Mutex
	kinds   map[int]string
	me      backend.User
	// premium is whether the account has Nitro.
	premium bool

	mu   sync.Mutex
	self backend.Self
	// statusEnd ends a status that lasts for a while, or is nil.
	statusEnd *time.Timer
	// options are the account's choices, once Discord told them.
	options backend.Options
	order   []discord.GuildID // the user's own order of servers, if known
	// folders are the ones the user keeps servers in, if known.
	folders []gateway.GuildFolder
	// latest is the last message seen in a direct message since the
	// session began, which the state does not keep up to date.
	latest map[discord.ChannelID]discord.MessageID
	// opened are the threads opened in this session, which are listed
	// whether or not the account is in them.
	opened map[discord.ChannelID]bool
	// sessionID is the gateway's name for the session, which an
	// interaction is sent with. waiting are the interactions with no
	// answer yet, by nonce, and forms the ones a bot asked to fill in.
	sessionID string
	lastNonce uint64
	waiting   map[string]chan answer
	forms     map[backend.ID]*gateway.InteractionModalCreateEvent
	commands  map[backend.ID]placeCommands // by guild, or direct message
	// asked are the members asked for since the connection was made, and
	// unsent those about to be.
	asked   map[discord.GuildID]map[discord.UserID]bool
	unsent  map[discord.GuildID][]discord.UserID
	subs    map[int]func(backend.Event)
	nextSub int
	calls   calls
	// offered are the tags the account's servers have for their members.
	offered map[discord.GuildID]serverTag
	pins    pinTimes
	// paused is until when something of a server is.
	paused map[discord.GuildID]backend.Pauses
	// boostBars are the servers that show their boosts over the channels.
	boostBars map[discord.GuildID]bool
	// planned are the events of the servers, and listFlags what the
	// account's settings say of the channels it lists.
	planned   map[discord.GuildID][]discord.GuildScheduledEvent
	listFlags map[discord.GuildID]listFlags
	// sizes are how many were in each server, and when the account came
	// to it, as told at sign-in.
	sizes map[discord.GuildID]guildSize
	// saving is held while a part of the newer settings is changed.
	saving sync.Mutex
	// threadSet is what the account chose for the threads it is in.
	threadSet map[discord.ChannelID]threadSetting
	// threadPeople are those in the threads that were open, and askedPeople
	// the thread last asked for.
	threadPeople map[discord.ChannelID][]threadPerson
	askedPeople  discord.ChannelID
	// said is what was said in threads.
	said map[discord.ChannelID]threadSaid
	// games and effects are those looked up, which do not change.
	games   map[backend.ID]backend.Game
	effects map[backend.ID]backend.ProfileEffect
}

var _ backend.Session = (*Session)(nil)

// Connect signs in to Discord with a user token. It is a
// backend.Connector.
func Connect(ctx context.Context, token string) (backend.Session, error) {
	tags, asked, stand := &tagBook{}, &requestBook{}, &standBook{}
	s := &Session{
		state:    newState(token, tags, asked, stand),
		requests: asked,
		stand:    stand,
		tags:     tags,
		subs:     map[int]func(backend.Event){},
		latest:   map[discord.ChannelID]discord.MessageID{},
		opened:   map[discord.ChannelID]bool{},

		waiting:  map[string]chan answer{},
		forms:    map[backend.ID]*gateway.InteractionModalCreateEvent{},
		commands: map[backend.ID]placeCommands{},
	}
	s.keepOverrides()
	s.keepOffered()
	// The handler is synchronous so that events reach subscribers in the
	// order Discord sent them; subscribers only queue work.
	s.state.AddSyncHandler(s.handle)

	// ningen's Open returns once Ready has arrived, or with why not.
	if err := s.state.Open(ctx); err != nil {
		s.state.Close()
		if isAuthFailure(err) {
			return nil, backend.ErrBadToken
		}
		return nil, err
	}
	me, err := s.state.Me()
	if err != nil {
		s.state.Close()
		return nil, err
	}
	s.me = s.user(*me, 0)
	s.premium = me.Nitro != discord.NoUserNitro
	return s, nil
}

// isAuthFailure reports whether err is Discord refusing the token: close
// code 4004 on the gateway, or 401 over HTTP.
func isAuthFailure(err error) bool {
	var closed *ws.CloseEvent
	if errors.As(err, &closed) && closed.Code == 4004 {
		return true
	}
	var status *httputil.HTTPError
	if errors.As(err, &status) && status.Status == 401 {
		return true
	}
	return strings.Contains(err.Error(), "4004")
}

func (s *Session) handle(ev any) {
	s.noteCall(ev)
	s.noteStream(ev)
	s.noteRoom(ev)
	s.noteThreadPeople(ev)
	s.noteSaid(ev)
	switch ev := ev.(type) {
	case *gateway.ReadyEvent:
		s.mu.Lock()
		s.order, s.sessionID, s.asked = nil, ev.SessionID, nil
		if ev.UserSettings != nil {
			s.order, s.folders = guildOrder(*ev.UserSettings), ev.UserSettings.GuildFolders
			s.options = optionsOf(*ev.UserSettings, ev.RawEventBody)
		}
		s.mu.Unlock()
		s.requests.noteReady(ev.RawEventBody)
		s.noteUnseen(ev.RawEventBody)
		s.stand.noteReady(ev.RawEventBody)
		s.noteThreads(ev.RawEventBody)
		s.noteBoostBars(ev.RawEventBody)
		s.noteListing(ev.RawEventBody)
		if ev.UserSettings != nil {
			s.noteSettings(*ev.UserSettings)
		}
		s.emit(backend.GuildsChanged{})
	case *gateway.UserSettingsUpdateEvent:
		s.noteSettings(ev.UserSettings)
		// It carries only what changed.
		if len(ev.GuildFolders) > 0 {
			s.mu.Lock()
			s.order, s.folders = guildOrder(ev.UserSettings), ev.GuildFolders
			s.mu.Unlock()
			s.emit(backend.GuildsChanged{})
		}
	case *gateway.UserUpdateEvent:
		// The account was changed, here or in another client.
		s.nowMe(ev.User)
	case *guildUpdateEvent:
		s.noteGuild(ev)
	case *guildSettingsEvent:
		s.noteGuildSettings(ev)
	case *gateway.GuildScheduledEventCreateEvent:
		s.notePlanned(ev.GuildScheduledEvent, false)
	case *gateway.GuildScheduledEventUpdateEvent:
		s.notePlanned(ev.GuildScheduledEvent, false)
	case *gateway.GuildScheduledEventDeleteEvent:
		s.notePlanned(ev.GuildScheduledEvent, true)
	case *gateway.UserGuildSettingsUpdateEvent:
		s.emit(backend.GuildsChanged{})
	case *ws.BackgroundErrorEvent:
		if unknown := (ws.UnknownEventError{}); errors.As(ev.Err, &unknown) {
			// Discord sends a user account many events the library has no
			// name for; none of them is missed here.
			slog.Debug("discord gateway", "err", ev.Err)
		} else {
			slog.Warn("discord gateway", "err", ev.Err)
		}
	case *ningen.ConnectedEvent:
		s.emit(backend.ConnChanged{State: backend.Connected})
	case *ningen.DisconnectedEvent:
		// Why the connection went is what tells a fault of this client
		// from one of the network.
		slog.Info("discord gateway closed", "code", ev.Code, "err", ev.Err)
		if ev.IsLoggedOut() {
			s.emit(backend.ConnChanged{State: backend.LoggedOut})
		} else {
			s.emit(backend.ConnChanged{State: backend.Reconnecting})
		}
	case *gateway.MessageCreateEvent:
		if !ev.GuildID.IsValid() {
			s.mu.Lock()
			s.latest[ev.ChannelID] = ev.ID
			s.mu.Unlock()
			s.noteGroup(ev.Message)
		}
		s.tellUnseen(ev.Message)
		msg := s.message(ev.Message)
		if ev.Member != nil {
			msg.Author = s.dressed(wearing(asMember(msg.Author, ev.GuildID, ev.Member.Nick, ev.Member.Avatar), ev.Member.AvatarDecoration), ev.GuildID, ev.Member.RoleIDs)
			msg.Author.NewHere = newHere(*ev.Member, ev.GuildID, time.Now()) && !msg.Author.Bot
		}
		s.emit(backend.MessageCreated{Message: msg, GuildID: idOf(ev.GuildID), Notify: s.notifies(&ev.Message)})
	case *gateway.InteractionSuccessEvent, *gateway.InteractionFailureEvent, *gateway.InteractionModalCreateEvent, *completionsEvent:
		s.noteInteraction(ev)
	case *read.UpdateEvent:
		s.emit(backend.ReadChanged{ChannelID: backend.ID(ev.ChannelID)})
	case *gateway.MessageUpdateEvent:
		// An update carries only what changed. The state has merged it
		// into the message it keeps, if it keeps it.
		if full, err := s.state.Cabinet.Message(ev.ChannelID, ev.ID); err == nil {
			if ev.Author.ID.IsValid() {
				full.Flags = ev.Flags // which the state does not merge
			}
			s.emit(backend.MessageUpdated{Message: s.message(*full)})
		} else if ev.Author.ID.IsValid() {
			s.emit(backend.MessageUpdated{Message: s.message(ev.Message)})
		}
	case *gateway.GuildMembersChunkEvent:
		s.named(ev.GuildID, ev.Members...)
	case *gateway.GuildMemberUpdateEvent:
		who := discord.Member{}
		if m, err := s.state.Cabinet.Member(ev.GuildID, ev.User.ID); err == nil {
			who = *m
		}
		ev.UpdateMember(&who)
		s.named(ev.GuildID, who)
		if backend.ID(ev.User.ID) == s.me.ID {
			s.emit(backend.GuildsChanged{}) // its roles decide what it may do
		}
	case *gateway.GuildMemberListUpdateEvent:
		s.emit(backend.MembersChanged{GuildID: backend.ID(ev.GuildID)})
	case *gateway.PresenceUpdateEvent:
		// A guild's presences reach its member list as list updates;
		// only the direct messages' need saying here.
		if !ev.GuildID.IsValid() {
			s.emit(backend.MembersChanged{GuildID: backend.Home})
			s.emit(backend.GuildsChanged{})
			s.emit(backend.RelationsChanged{}) // what friends are up to
		}
	case *channelOp:
		if ev.kind == "RELATIONSHIP_UPDATE" {
			s.emit(backend.RelationsChanged{})
			s.emit(backend.GuildsChanged{}) // the direct messages are named after them
		}
	case *gateway.RelationshipAddEvent, *gateway.RelationshipRemoveEvent:
		s.emit(backend.RelationsChanged{})
	case *gateway.TypingStartEvent:
		if who, ok := s.typist(ev); ok {
			s.emit(backend.TypingStarted{ChannelID: backend.ID(ev.ChannelID), User: who})
		}
	case *gateway.MessageReactionAddEvent:
		s.emit(backend.Reacted{ChannelID: backend.ID(ev.ChannelID), MessageID: backend.ID(ev.MessageID),
			Emoji: emojiOf(ev.Emoji), Mine: backend.ID(ev.UserID) == s.Me().ID, Added: true,
			Super: ev.Burst, Colors: firstColors(ev.BurstColors)})
	case *gateway.MessageReactionRemoveEvent:
		s.emit(backend.Reacted{ChannelID: backend.ID(ev.ChannelID), MessageID: backend.ID(ev.MessageID),
			Emoji: emojiOf(ev.Emoji), Mine: backend.ID(ev.UserID) == s.Me().ID, Super: ev.Burst})
	case *gateway.MessageReactionRemoveAllEvent:
		s.emit(backend.ReactionsCleared{ChannelID: backend.ID(ev.ChannelID), MessageID: backend.ID(ev.MessageID), All: true})
	case *gateway.MessageReactionRemoveEmojiEvent:
		s.emit(backend.ReactionsCleared{ChannelID: backend.ID(ev.ChannelID), MessageID: backend.ID(ev.MessageID), Emoji: emojiOf(ev.Emoji)})
	case *gateway.MessageDeleteEvent:
		s.emit(backend.MessageDeleted{ChannelID: backend.ID(ev.ChannelID), ID: backend.ID(ev.ID)})
	case *gateway.MessageDeleteBulkEvent:
		for _, id := range ev.IDs {
			s.emit(backend.MessageDeleted{ChannelID: backend.ID(ev.ChannelID), ID: backend.ID(id)})
		}
	case *gateway.ChannelPinsUpdateEvent:
		s.notePin(ev)
	case *threadMemberEvent:
		s.noteThreadMember(ev)
	case *stickersEvent:
		s.noteStickers(ev)
	case *gateway.ThreadCreateEvent:
		s.tellBegun(ev.Channel)
		s.emit(backend.GuildsChanged{})
	case *gateway.ThreadListSyncEvent:
		for _, ch := range ev.Threads {
			s.tellBegun(ch)
		}
		s.emit(backend.GuildsChanged{})
	case *gateway.ThreadUpdateEvent:
		if ev.ThreadMetadata != nil && ev.ThreadMetadata.Archived {
			s.mu.Lock()
			delete(s.opened, ev.ID) // it leaves the list, whoever closed it
			s.mu.Unlock()
		}
		s.emit(backend.GuildsChanged{})
	case *gateway.GuildCreateEvent, *gateway.GuildUpdateEvent, *gateway.GuildDeleteEvent,
		*gateway.ThreadDeleteEvent,
		*gateway.ThreadMemberUpdateEvent, *gateway.ThreadMembersUpdateEvent,
		*gateway.ChannelCreateEvent, *gateway.ChannelUpdateEvent, *gateway.ChannelDeleteEvent,
		*gateway.GuildEmojisUpdateEvent,
		*gateway.GuildRoleCreateEvent, *gateway.GuildRoleUpdateEvent, *gateway.GuildRoleDeleteEvent:
		s.emit(backend.GuildsChanged{})
	}
}

// guildOrder reads the order the user keeps their servers in from the
// settings. Accounts whose settings Discord has moved to its newer format
// send none, and get the order Ready lists the servers in.
func guildOrder(settings gateway.UserSettings) []discord.GuildID {
	var order []discord.GuildID
	for _, f := range settings.GuildFolders {
		order = append(order, f.GuildIDs...)
	}
	if len(order) == 0 {
		order = settings.GuildPositions
	}
	return order
}

// guildRank is where a server stands in that order. One the settings do
// not place is a new one, which Discord shows first.
func guildRank(order []discord.GuildID, id discord.GuildID) int {
	return slices.Index(order, id)
}

func (s *Session) emit(ev backend.Event) {
	s.mu.Lock()
	keys := make([]int, 0, len(s.subs))
	for k := range s.subs {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	fns := make([]func(backend.Event), 0, len(keys))
	for _, k := range keys {
		fns = append(fns, s.subs[k])
	}
	s.mu.Unlock()
	for _, fn := range fns {
		fn(ev)
	}
}

func (s *Session) Me() backend.User {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.me
}

func (s *Session) Guilds() []backend.Guild {
	guilds, err := s.state.Cabinet.Guilds()
	if err != nil {
		return nil
	}
	s.mu.Lock()
	order, folders, bars, sizes := s.order, s.folders, maps.Clone(s.boostBars), maps.Clone(s.sizes)
	s.mu.Unlock()
	slices.SortStableFunc(guilds, func(a, b discord.Guild) int {
		return cmp.Or(cmp.Compare(guildRank(order, a.ID), guildRank(order, b.ID)), cmp.Compare(b.ID, a.ID))
	})
	out := make([]backend.Guild, len(guilds))
	for i, g := range guilds {
		out[i] = backend.Guild{ID: backend.ID(g.ID), Name: g.Name, IconURL: sized(g.IconURLWithType(discord.PNGImage), 128),
			BannerURL:    sized(g.BannerURLWithType(discord.PNGImage), 512),
			Community:    slices.Contains(g.Features, "COMMUNITY"),
			Rules:        backend.ID(g.RulesChannelID),
			Discoverable: slices.Contains(g.Features, "DISCOVERABLE")}
		out[i].Folder, out[i].Muted, out[i].May = folderOf(folders, g.ID), s.guildMuted(g.ID), s.standing(g.ID).may
		out[i].MutedUntil = mutedUntil(s.state.MutedState.GuildSettings(g.ID).MuteConfig)
		out[i].Boosts, out[i].BoostLevel, out[i].BoostBar = int(g.NitroBoosters), int(g.NitroBoost), bars[g.ID]
		out[i].Members, out[i].Joined = sizes[g.ID].members, sizes[g.ID].joined
		out[i].Notify, out[i].Owned = s.guildNotify(g), g.OwnerID == s.state.Ready().User.ID
		// A guild is as unread as the channels the client lists.
		all, _ := s.state.Cabinet.Channels(g.ID)
		s.listing(&out[i], g, all)
		chs := append(s.rights(g.ID).seen(all, readTypes), s.threadsListed(all)...)
		for _, c := range chs {
			unread, mentions := s.unreadIn(c)
			out[i].Unread = out[i].Unread || unread && (!out[i].Muted || mentions > 0)
			out[i].Mentions += mentions
		}
	}
	return out
}

// readTypes are the channel types whose messages the client shows, and so
// the ones that count as unread.
var readTypes = []discord.ChannelType{discord.GuildText, discord.GuildAnnouncement}

func (s *Session) LastRead(channel backend.ID) backend.ID {
	if rs := s.state.ReadState.ReadState(discord.ChannelID(channel)); rs != nil {
		return backend.ID(rs.LastMessageID)
	}
	return 0
}

func (s *Session) Latest(channel backend.ID) time.Time {
	c, err := s.state.Cabinet.Channel(discord.ChannelID(channel))
	switch {
	case err != nil:
		return time.Time{}
	case !c.LastMessageID.IsValid():
		// Nothing was written since it was made.
		return c.ID.Time()
	}
	return c.LastMessageID.Time()
}

func (s *Session) MarkRead(channel, message backend.ID) {
	s.state.ReadState.MarkRead(discord.ChannelID(channel), discord.MessageID(message))
}

func (s *Session) LeaveGuild(ctx context.Context, guild backend.ID) error {
	// As Discord's own client asks it.
	return s.state.Client.WithContext(ctx).FastRequest("DELETE", api.EndpointMe+"/guilds/"+guild.String(),
		httputil.WithJSONBody(map[string]any{"lurking": false}))
}

func (s *Session) MarkAllRead(channels []backend.ID) {
	for _, id := range channels {
		c, err := s.state.Cabinet.Channel(discord.ChannelID(id))
		if err != nil || !c.LastMessageID.IsValid() {
			continue
		}
		s.state.ReadState.MarkRead(c.ID, c.LastMessageID)
	}
}

// shownTypes are the channel types the client lists.
var shownTypes = []discord.ChannelType{
	discord.GuildText, discord.GuildCategory, discord.GuildVoice,
	discord.GuildAnnouncement, discord.GuildStageVoice, discord.GuildForum,
}

// visible are those of a guild's channels the account can view, and the
// categories they are in. A category with nothing in it is only for one who
// can fill it.
func visible(all []discord.Channel, may rights) []discord.Channel {
	used := map[discord.ChannelID]bool{}
	var out []discord.Channel
	for _, c := range may.seen(all, shownTypes) {
		if c.Type != discord.GuildCategory {
			used[c.ParentID] = true
			out = append(out, c)
		}
	}
	for _, c := range all {
		if c.Type == discord.GuildCategory && (used[c.ID] || may.has(c, discord.PermissionViewChannel|discord.PermissionManageChannels)) {
			out = append(out, c)
		}
	}
	return out
}

func (s *Session) Channels(guild backend.ID) []backend.Channel {
	if guild == backend.Home {
		return s.directMessages()
	}
	all, err := s.state.Cabinet.Channels(discord.GuildID(guild))
	if err != nil {
		return nil
	}
	rights := s.rights(discord.GuildID(guild))
	chs := visible(all, rights)
	flags, live := s.followed(discord.GuildID(guild))
	out := make([]backend.Channel, len(chs))
	var rules discord.ChannelID
	if g, err := s.state.Cabinet.Guild(discord.GuildID(guild)); err == nil {
		rules = g.RulesChannelID
	}
	for i, c := range chs {
		// What is not known is not held against the account.
		may, known := rights.in(c)
		out[i] = backend.Channel{
			ID: backend.ID(c.ID), GuildID: idOf(c.GuildID), ParentID: idOf(c.ParentID),
			Name: c.Name, Topic: c.Topic, Kind: kindOf(c.Type), Position: c.Position,
			Muted: s.state.MutedState.Channel(c.ID), CanInvite: canInvite(c, may),
			MutedUntil: mutedUntil(s.state.MutedState.ChannelOverrides(c.ID).MuteConfig),
			Notify:     s.channelNotify(c.ID),
			Slowmode:   c.UserRateLimit.Duration(),
			Rules:      rules.IsValid() && c.ID == rules,
			UserLimit:  int(c.VoiceUserLimit),
			CanManage:  may.Has(discord.PermissionManageChannels),
			CanPermit:  may.Has(discord.PermissionManageRoles),
			Private:    private(c),
			NewPins:    s.newPins(c),
			CanPin:     may.Has(permissionPin),
			CanClear:   may.Has(discord.PermissionManageMessages), NoReactions: known && !may.Has(discord.PermissionAddReactions),
			ReadOnly: known && !may.Has(discord.PermissionSendMessages), CanWebhook: may.Has(discord.PermissionManageWebhooks),
			Followed: flags[c.ID]&channelFollows != 0, Top: flags[c.ID]&channelTop != 0, Resource: c.Flags&guideResource != 0, Event: live[c.ID],
		}
		if out[i].Kind.Readable() {
			out[i].Unread, out[i].Mentions = s.unreadIn(c)
		}
	}
	out = SortChannels(out)
	for _, c := range s.threadsListed(all) {
		out = append(out, s.thread(c))
	}
	return backend.PlaceThreads(out)
}

// directMessages lists the direct messages, the one with the latest
// message first.
func (s *Session) directMessages() []backend.Channel {
	out, _ := s.privateChannels()
	return out
}

// privateChannels are the direct messages, and those that are only asked
// for.
func (s *Session) privateChannels() (out, asked []backend.Channel) {
	chs, err := s.state.Cabinet.PrivateChannels()
	if err != nil {
		return nil, nil
	}
	s.mu.Lock()
	at := map[discord.ChannelID]discord.MessageID{}
	for _, c := range chs {
		at[c.ID] = max(s.lastIn(c), discord.MessageID(s.requests.since(c.ID)))
	}
	s.mu.Unlock()
	slices.SortStableFunc(chs, func(a, b discord.Channel) int { return cmp.Compare(at[b.ID], at[a.ID]) })
	out = make([]backend.Channel, 0, len(chs))
	for _, c := range chs {
		c.DMRecipients = slices.SortedFunc(slices.Values(c.DMRecipients), func(a, b discord.User) int { return cmp.Compare(a.ID, b.ID) })
		kind := kindOf(c.Type)
		if kind != backend.KindDM && kind != backend.KindGroupDM {
			continue
		}
		ch := backend.Channel{
			ID: backend.ID(c.ID), Kind: kind,
			Name: s.dmName(c), IconURL: dmIcon(c), NewPins: s.newPins(c), Muted: s.state.MutedState.Channel(c.ID),
			MutedUntil: mutedUntil(s.state.MutedState.ChannelOverrides(c.ID).MuteConfig),
		}
		if kind == backend.KindDM && len(c.DMRecipients) == 1 {
			ch.Peer = s.user(c.DMRecipients[0], 0)
			ch.Status, ch.Activity, ch.Doing = s.presence(c.DMRecipients[0].ID)
		} else {
			ch.Members = len(c.DMRecipients) + 1
			ch.Named, ch.OwnerID = c.Name != "", backend.ID(c.OwnerID)
			for _, who := range c.DMRecipients {
				if status, _, _ := s.presence(who.ID); status.Online() {
					ch.Status = backend.StatusOnline
				}
			}
			for i := range min(len(c.DMRecipients), len(ch.With)) {
				ch.With[i] = s.user(c.DMRecipients[i], 0).Name
			}
			for i := range min(len(c.DMRecipients), len(ch.Faces)) {
				ch.Faces[i] = sized(c.DMRecipients[i].AvatarURLWithType(discord.PNGImage), 64)
			}
		}
		if is, spam := s.requests.of(c.ID); is {
			ch.Spam = spam
			asked = append(asked, ch)
			continue
		}
		ch.Unread, ch.Mentions = s.unread(c)
		out = append(out, ch)
	}
	return out, asked
}

// lastIn is the last message of a channel as far as it is known, or what
// stands for its beginning. It is called with the session locked.
func (s *Session) lastIn(c discord.Channel) discord.MessageID {
	last := max(s.latest[c.ID], discord.MessageID(c.ID))
	if c.LastMessageID.IsValid() {
		last = max(last, c.LastMessageID)
	}
	return last
}

// dmName names a direct message after who it is with, and a group by its
// name or, without one, by its members, in the order Discord has them.
func (s *Session) dmName(c discord.Channel) string {
	if c.Name != "" {
		return c.Name
	}
	names := make([]string, len(c.DMRecipients))
	for i, u := range c.DMRecipients {
		names[i] = u.DisplayOrUsername()
		names[i] = cmp.Or(s.stand.nick(u.ID), names[i])
	}
	if len(names) == 0 {
		return s.Me().Name + "'s Group"
	}
	return strings.Join(names, ", ")
}

func dmIcon(c discord.Channel) string {
	if c.Type == discord.DirectMessage && len(c.DMRecipients) == 1 {
		return sized(c.DMRecipients[0].AvatarURLWithType(discord.PNGImage), 128)
	}
	return sized(c.IconURLWithType(discord.PNGImage), 128)
}

// SortChannels orders a guild's channels as Discord lists them: the ones
// outside every category first, then each category followed by its
// channels; within a group by position, text before voice.
func SortChannels(chs []backend.Channel) []backend.Channel {
	voice := func(c backend.Channel) int {
		if c.Kind == backend.KindVoice || c.Kind == backend.KindStage {
			return 1
		}
		return 0
	}
	byPosition := func(a, b backend.Channel) int {
		return cmp.Or(cmp.Compare(voice(a), voice(b)), cmp.Compare(a.Position, b.Position), cmp.Compare(a.ID, b.ID))
	}
	var categories []backend.Channel
	children := map[backend.ID][]backend.Channel{}
	for _, c := range chs {
		if c.Kind == backend.KindCategory {
			categories = append(categories, c)
		} else {
			children[c.ParentID] = append(children[c.ParentID], c)
		}
	}
	slices.SortFunc(categories, byPosition)
	isCategory := map[backend.ID]bool{}
	for _, c := range categories {
		isCategory[c.ID] = true
	}
	out := make([]backend.Channel, 0, len(chs))
	// Channels with no category, or whose category is not listed.
	var loose []backend.Channel
	for parent, cs := range children {
		if !isCategory[parent] {
			loose = append(loose, cs...)
		}
	}
	slices.SortFunc(loose, byPosition)
	out = append(out, loose...)
	for _, cat := range categories {
		out = append(out, cat)
		cs := children[cat.ID]
		slices.SortFunc(cs, byPosition)
		out = append(out, cs...)
	}
	return out
}

func kindOf(t discord.ChannelType) backend.ChannelKind {
	switch t {
	case discord.GuildText:
		return backend.KindText
	case discord.GuildCategory:
		return backend.KindCategory
	case discord.GuildVoice:
		return backend.KindVoice
	case discord.GuildAnnouncement:
		return backend.KindAnnouncement
	case discord.GuildForum:
		return backend.KindForum
	case discord.GuildStageVoice:
		return backend.KindStage
	case discord.GuildPublicThread, discord.GuildPrivateThread, discord.GuildAnnouncementThread:
		return backend.KindThread
	case discord.DirectMessage:
		return backend.KindDM
	case discord.GroupDM:
		return backend.KindGroupDM
	}
	return backend.KindOther
}

func (s *Session) Messages(ctx context.Context, channel, before backend.ID, limit int) ([]backend.Message, error) {
	client := s.state.Client.WithContext(ctx)
	var (
		msgs []discord.Message
		err  error
	)
	if before.Valid() {
		msgs, err = client.MessagesBefore(discord.ChannelID(channel), discord.MessageID(before), uint(limit))
	} else {
		msgs, err = client.Messages(discord.ChannelID(channel), uint(limit))
	}
	if err != nil {
		return nil, err
	}
	return s.oldestFirst(msgs), nil
}

func (s *Session) MessagesAfter(ctx context.Context, channel, after backend.ID, limit int) ([]backend.Message, error) {
	msgs, err := s.state.Client.WithContext(ctx).MessagesAfter(discord.ChannelID(channel), discord.MessageID(after), uint(limit))
	if err != nil {
		return nil, err
	}
	return s.oldestFirst(msgs), nil
}

// oldestFirst are messages as Discord answers them, newest first, turned.
func (s *Session) oldestFirst(msgs []discord.Message) []backend.Message {
	out := make([]backend.Message, len(msgs))
	for i, msg := range msgs {
		out[len(msgs)-1-i] = s.message(msg)
	}
	return out
}

func (s *Session) Send(ctx context.Context, channel backend.ID, out backend.Outgoing) (backend.Message, error) {
	if out.Poll != nil {
		msg, err := s.sendPoll(ctx, channel, out)
		if err != nil {
			return backend.Message{}, err
		}
		return s.message(*msg), nil
	}
	if out.Sticker.Valid() {
		msg, err := s.sendSticker(ctx, channel, out)
		if err != nil {
			return backend.Message{}, err
		}
		return s.message(*msg), nil
	}
	data := api.SendMessageData{Content: out.Content, Nonce: out.Nonce}
	if out.ReplyTo.Valid() {
		data.Reference = &discord.MessageReference{MessageID: discord.MessageID(out.ReplyTo)}
		if out.Quiet {
			data.AllowedMentions = &api.AllowedMentions{
				Parse:       []api.AllowedMentionType{api.AllowUserMention, api.AllowRoleMention, api.AllowEveryoneMention},
				RepliedUser: option.False,
			}
		}
	}
	var notes []fileNote
	for i, f := range out.Files {
		name := f.Name
		if f.Spoiler {
			name = "SPOILER_" + name
		}
		data.Files = append(data.Files, sendpart.File{Name: name, Reader: bytes.NewReader(f.Data)})
		if f.Description != "" {
			notes = append(notes, fileNote{ID: strconv.Itoa(i), Filename: name, Description: f.Description})
		}
	}
	client := s.state.Client.WithContext(ctx)
	if len(notes) > 0 {
		var msg discord.Message
		err := sendpart.POST(client.Client, notedMessage{data, notes}, &msg, api.EndpointChannels+channel.String()+"/messages")
		if err != nil {
			return backend.Message{}, err
		}
		return s.message(msg), nil
	}
	msg, err := client.SendMessageComplex(discord.ChannelID(channel), data)
	if err != nil {
		return backend.Message{}, err
	}
	return s.message(*msg), nil
}

// fileNote is what is said of a file that is sent, by its place among
// them.
type fileNote struct {
	ID          string `json:"id"`
	Filename    string `json:"filename"`
	Description string `json:"description"`
}

// notedMessage is a message with something said of its files, for which
// arikawa's has no room.
type notedMessage struct {
	api.SendMessageData
	Attachments []fileNote `json:"attachments"`
}

// WriteMultipart writes the files under the names their notes are matched
// by: "files[0]", where arikawa has "file0".
func (m notedMessage) WriteMultipart(body *multipart.Writer) error {
	if err := sendpart.Write(body, m, nil); err != nil {
		return err
	}
	for i, f := range m.Files {
		part, err := body.CreateFormFile("files["+strconv.Itoa(i)+"]", f.Name)
		if err != nil {
			return err
		}
		if _, err := io.Copy(part, f.Reader); err != nil {
			return err
		}
	}
	return nil
}

func (s *Session) Forward(ctx context.Context, to backend.ID, msg backend.Message) error {
	ref := map[string]any{"type": 1, "channel_id": msg.ChannelID.String(), "message_id": msg.ID.String()}
	if c, err := s.state.Cabinet.Channel(discord.ChannelID(msg.ChannelID)); err == nil && c.GuildID.IsValid() {
		ref["guild_id"] = c.GuildID.String()
	}
	body := map[string]any{"content": "", "message_reference": ref, "flags": 0, "tts": false}
	var sent discord.Message
	return s.state.Client.WithContext(ctx).RequestJSON(&sent, "POST", api.EndpointChannels+to.String()+"/messages", httputil.WithJSONBody(body))
}

func (s *Session) Edit(ctx context.Context, channel, message backend.ID, content string) (backend.Message, error) {
	msg, err := s.state.Client.WithContext(ctx).EditText(discord.ChannelID(channel), discord.MessageID(message), content)
	if err != nil {
		return backend.Message{}, err
	}
	return s.message(*msg), nil
}

func (s *Session) SetFiles(ctx context.Context, channel, message backend.ID, files []backend.Attachment) error {
	type file struct {
		ID          string `json:"id"`
		Description string `json:"description"`
		Spoiler     bool   `json:"is_spoiler"`
	}
	keep := make([]file, len(files))
	for i, f := range files {
		keep[i] = file{f.ID.String(), f.Description, f.Spoiler}
	}
	return s.ask(ctx, nil, "PATCH", messagePath(channel, message), map[string]any{"attachments": keep})
}

func (s *Session) HideEmbeds(ctx context.Context, msg backend.Message) error {
	flags := msg.Flags | uint64(discord.SuppressEmbeds)
	return s.ask(ctx, nil, "PATCH", messagePath(msg.ChannelID, msg.ID), map[string]any{"flags": flags})
}

// greetWith is the sticker to greet someone who joined with, if the account
// may: not a bot, nor where the server wants no such answers.
func (s *Session) greetWith(msg discord.Message) backend.Sticker {
	if msg.Type != discord.GuildMemberJoinMessage || msg.Author.Bot {
		return backend.Sticker{}
	}
	g, err := s.state.Cabinet.Guild(msg.GuildID)
	if err != nil || g.SystemChannelFlags&discord.SuppressJoinNotificationReplies != 0 {
		return backend.Sticker{}
	}
	me, err := s.state.Cabinet.Me()
	if err != nil {
		return backend.Sticker{}
	}
	if m, err := s.state.Cabinet.Member(msg.GuildID, me.ID); err == nil && m.IsPending {
		return backend.Sticker{}
	}
	return greetingSticker(me.ID, msg.ID)
}

func (s *Session) Greet(ctx context.Context, notice backend.Message) error {
	return s.ask(ctx, nil, "POST", api.EndpointChannels+notice.ChannelID.String()+"/greet", map[string]any{
		"sticker_ids": []string{notice.Greet.ID.String()},
		"message_reference": map[string]string{
			"guild_id": notice.GuildID.String(), "channel_id": notice.ChannelID.String(), "message_id": notice.ID.String(),
		},
	})
}

func messagePath(channel, message backend.ID) string {
	return api.EndpointChannels + channel.String() + "/messages/" + message.String()
}

// emojiOf is an emoji as Discord names one in a reaction.
func emojiOf(e discord.Emoji) backend.Emoji {
	return backend.Emoji{ID: idOf(e.ID), Name: e.Name, Animated: e.Animated}
}

// firstColors are the first three of the colors of a super reaction.
func firstColors(all []string) (out [3]string) {
	copy(out[:], all)
	return out
}

// idOf converts one of Discord's IDs. A JSON null decodes to a sentinel
// that is not zero; here it is the zero ID, as an absent one is.
func idOf[T ~uint64](id T) backend.ID {
	if discord.Snowflake(id) == discord.NullSnowflake {
		return 0
	}
	return backend.ID(id)
}

func apiEmoji(e backend.Emoji) discord.APIEmoji {
	if e.ID.Valid() {
		return discord.NewAPIEmoji(discord.EmojiID(e.ID), e.Name)
	}
	return discord.APIEmoji(e.Name)
}

func (s *Session) React(ctx context.Context, channel, message backend.ID, emoji backend.Emoji) error {
	return s.state.Client.WithContext(ctx).React(discord.ChannelID(channel), discord.MessageID(message), apiEmoji(emoji))
}

func (s *Session) Unreact(ctx context.Context, channel, message backend.ID, emoji backend.Emoji) error {
	return s.state.Client.WithContext(ctx).Unreact(discord.ChannelID(channel), discord.MessageID(message), apiEmoji(emoji))
}

func (s *Session) Reactors(ctx context.Context, channel, message backend.ID, emoji backend.Emoji, super bool) ([]backend.User, error) {
	client := s.state.Client.WithContext(ctx)
	ask := client.Reactions
	if super {
		ask = client.BurstReactions
	}
	users, err := ask(discord.ChannelID(channel), discord.MessageID(message), apiEmoji(emoji), 100)
	if err != nil {
		return nil, err
	}
	var guild discord.GuildID
	if c, err := s.state.Cabinet.Channel(discord.ChannelID(channel)); err == nil {
		guild = c.GuildID
	}
	out := make([]backend.User, len(users))
	for i, u := range users {
		out[i] = s.user(u, guild)
	}
	return out, nil
}

func (s *Session) UnreactOf(ctx context.Context, channel, message backend.ID, emoji backend.Emoji, user backend.ID) error {
	return s.state.Client.WithContext(ctx).DeleteUserReaction(discord.ChannelID(channel), discord.MessageID(message), discord.UserID(user), apiEmoji(emoji))
}

func (s *Session) ClearReactions(ctx context.Context, channel, message backend.ID, emoji backend.Emoji) error {
	client := s.state.Client.WithContext(ctx)
	if emoji == (backend.Emoji{}) {
		return client.DeleteAllReactions(discord.ChannelID(channel), discord.MessageID(message))
	}
	return client.DeleteReactions(discord.ChannelID(channel), discord.MessageID(message), apiEmoji(emoji))
}

// presence is how an account the session hears of outside any guild, a
// friend or the other end of a direct message, is doing.
func (s *Session) presence(id discord.UserID) (backend.Status, string, backend.Doing) {
	p, err := s.state.PresenceStore.Presence(0, id)
	if err != nil || p == nil {
		return backend.StatusOffline, "", backend.Doing{}
	}
	return presenceStatus(p), activityLine(p.Activities), doingOf(p.Activities)
}

// presenceStatus is how an account is doing, and whether that is from a
// phone alone: Discord asks that no computer has it online, and does not
// mind a browser.
func presenceStatus(p *discord.Presence) backend.Status {
	s := statusOf(p.Status)
	if s == backend.StatusOnline && p.ClientStatus.Mobile == discord.OnlineStatus && p.ClientStatus.Desktop != discord.OnlineStatus {
		return backend.StatusPhone
	}
	return s
}

func statusOf(s discord.Status) backend.Status {
	switch s {
	case discord.OnlineStatus:
		return backend.StatusOnline
	case discord.IdleStatus:
		return backend.StatusIdle
	case discord.DoNotDisturbStatus:
		return backend.StatusDND
	}
	return backend.StatusOffline
}

// activityLine says what an account is doing, from the first of its
// activities that says something.
func activityLine(activities []discord.Activity) string {
	for _, a := range activities {
		switch a.Type {
		case discord.GameActivity:
			return "Playing " + a.Name
		case discord.StreamingActivity:
			return "Streaming " + cmp.Or(a.Details, a.Name)
		case discord.ListeningActivity:
			return "Listening to " + a.Name
		case discord.WatchingActivity:
			return "Watching " + a.Name
		case discord.CompetingActivity:
			return "Competing in " + a.Name
		case discord.CustomActivity:
			if a.State != "" {
				return a.State
			}
		}
	}
	return ""
}

func (s *Session) Emojis(guild backend.ID) []backend.Emoji {
	if guild == backend.Home {
		return nil
	}
	emojis, _ := s.state.Cabinet.Emojis(discord.GuildID(guild))
	out := make([]backend.Emoji, 0, len(emojis))
	for _, e := range emojis {
		out = append(out, backend.Emoji{ID: backend.ID(e.ID), Name: e.Name, Animated: e.Animated})
	}
	return out
}

// Members also subscribes the session to the channel's server: Discord
// sends a user account who is typing there only after that request.
func (s *Session) Members(channel backend.ID) backend.MemberList {
	ch, err := s.state.Cabinet.Channel(discord.ChannelID(channel))
	if err != nil {
		return backend.MemberList{}
	}
	if !ch.GuildID.IsValid() {
		return s.recipients(*ch)
	}
	if slices.Contains(threadTypes, ch.Type) {
		// The server's events come with the list of the channel it is in.
		if over, err := s.state.Cabinet.Channel(ch.ParentID); err == nil {
			s.state.MemberState.RequestMemberList(over.GuildID, over.ID, 0)
		}
		return s.threadMembers(*ch)
	}
	// Ask for the first part of the list, and keep being told of it. The
	// answer comes as an event; until then there may be nothing to show.
	s.state.MemberState.RequestMemberList(ch.GuildID, ch.ID, 0)
	list, err := s.state.MemberState.GetMemberListDirect(ch.GuildID, listID(ch.Overwrites))
	if err != nil {
		return backend.MemberList{}
	}
	out := backend.MemberList{Online: list.OnlineCount(), Total: list.MemberCount()}
	roles, _ := s.state.Cabinet.Roles(ch.GuildID)
	var owner discord.UserID
	if g, err := s.state.Cabinet.Guild(ch.GuildID); err == nil && crowned(roles) {
		owner = g.OwnerID
	}
	// A group among the items carries no count: the list's groups do.
	counts := map[string]int{}
	list.ViewGroups(func(groups []gateway.GuildMemberListGroup) {
		for _, g := range groups {
			counts[g.ID] = int(g.Count)
		}
	})
	list.ViewItems(func(items []gateway.GuildMemberListOpItem) {
		for _, it := range items {
			switch {
			case it.Group != nil:
				name, icon := s.groupName(ch.GuildID, it.Group.ID)
				out.Rows = append(out.Rows, backend.MemberRow{Section: name, SectionIcon: icon, Count: max(counts[it.Group.ID], int(it.Group.Count))})
			case it.Member != nil:
				row := backend.MemberRow{Member: backend.Member{
					// The list names the member's roles itself: the state
					// may not hold the member.
					User: s.dressed(s.member(it.Member.Member, ch.GuildID), ch.GuildID, it.Member.RoleIDs), Status: presenceStatus(&it.Member.Presence), Activity: activityLine(it.Member.Presence.Activities),
					Doing: doingOf(it.Member.Presence.Activities),
				}}
				row.Member.Color = nameColor(roles, it.Member.RoleIDs)
				if since := it.Member.BoostedSince; since.IsValid() {
					row.Member.Boosting = since.Time()
				}
				row.Member.Owner = it.Member.User.ID == owner
				out.Rows = append(out.Rows, row)
			}
		}
	})
	return out
}

// listID is the name Discord files a channel's member list under: channels
// that the same members see share one. It is a hash of who may and may not
// see the channel, in sorted order. ningen has the same but does not sort,
// and so misses the list of a channel whose overwrites come in another.
func listID(overwrites []discord.Overwrite) string {
	var parts []string
	for _, o := range overwrites {
		switch {
		case o.Allow.Has(discord.PermissionViewChannel):
			parts = append(parts, "allow:"+o.ID.String())
		case o.Deny.Has(discord.PermissionViewChannel):
			parts = append(parts, "deny:"+o.ID.String())
		}
	}
	if len(parts) == 0 {
		return "everyone"
	}
	slices.Sort(parts)
	return strconv.FormatUint(uint64(murmur3.StringSum32(strings.Join(parts, ","))), 10)
}

// dressed gives an account what its roles in a guild give it: the color of
// its name and the picture beside it.
func (s *Session) dressed(who backend.User, guild discord.GuildID, held []discord.RoleID) backend.User {
	roles, err := s.state.Cabinet.Roles(guild)
	if err != nil || len(held) == 0 {
		return who
	}
	who.Color, who.Color2, who.Color3 = nameColors(roles, held)
	var best *discord.Role
	for i, r := range roles {
		if (r.Icon == "" && r.UnicodeEmoji == "") || !slices.Contains(held, r.ID) {
			continue
		}
		if best == nil || r.Position > best.Position {
			best = &roles[i]
		}
	}
	if best != nil {
		who.RoleIconName = best.Name
	}
	switch {
	case best == nil:
	case best.Icon != "":
		who.RoleIcon = sized(best.IconURL(), 32)
	default:
		who.RoleIcon = best.UnicodeEmoji
	}
	return who
}

// nameColor is the color a member's name takes: that of the highest of
// their roles that has one, as 0xRRGGBB, or 0.
func nameColor(roles []discord.Role, held []discord.RoleID) uint32 {
	c, _, _ := nameColors(roles, held)
	return c
}

// decorationURL is the address of the frame worn around an avatar.
func decorationURL(d *discord.AvatarDecoration) string {
	if d == nil || d.Asset == "" {
		return ""
	}
	return cdn + "avatar-decoration-presets/" + d.Asset + ".png?size=96&passthrough=false"
}

// nameplateURL is the address of the picture behind a name in lists.
func nameplateURL(c *discord.Collectibles) string {
	if c == nil || c.Nameplate == nil || c.Nameplate.Asset == "" {
		return ""
	}
	return cdn + "assets/collectibles/" + c.Nameplate.Asset + "static.png"
}

// roleColors are a role's further colors, of a gradient, or zeros.
func roleColors(r discord.Role) (second, third uint32) {
	if r.Colors == nil || r.Colors.Secondary == nil {
		return 0, 0
	}
	// Black is told from none by a bit over the color.
	second = uint32(*r.Colors.Secondary)&0xffffff | 1<<24
	if r.Colors.Tertiary != nil {
		third = uint32(*r.Colors.Tertiary)&0xffffff | 1<<24
	}
	return second, third
}

// nameColors is nameColor with the further colors of a gradient.
func nameColors(roles []discord.Role, held []discord.RoleID) (first, second, third uint32) {
	var best *discord.Role
	for i, r := range roles {
		if r.Color == 0 || !slices.Contains(held, r.ID) {
			continue
		}
		if best == nil || r.Position > best.Position {
			best = &roles[i]
		}
	}
	if best == nil {
		return 0, 0, 0
	}
	second, third = roleColors(*best)
	return uint32(best.Color) & 0xffffff, second, third
}

// groupName names a member list's section: a role's name, or one of the
// two Discord has for members with no role shown apart.
func (s *Session) groupName(guild discord.GuildID, id string) (name, icon string) {
	switch id {
	case "online":
		return "Online", ""
	case "offline":
		return "Offline", ""
	}
	if raw, err := discord.ParseSnowflake(id); err == nil {
		if role, err := s.state.Cabinet.Role(guild, discord.RoleID(raw)); err == nil {
			switch {
			case role.Icon != "":
				icon = sized(role.IconURL(), 32)
			default:
				icon = role.UnicodeEmoji
			}
			return role.Name, icon
		}
	}
	return "Members", ""
}

// recipients is the member list of a direct message: the accounts in it.
func (s *Session) recipients(ch discord.Channel) backend.MemberList {
	in := []backend.Member{{User: s.me, Status: statusOf(s.state.Status())}}
	for _, u := range ch.DMRecipients {
		if backend.ID(u.ID) == s.me.ID {
			continue
		}
		m := backend.Member{User: s.user(u, 0)}
		m.Status, m.Activity, m.Doing = s.presence(u.ID)
		in = append(in, m)
	}
	for i := range in {
		in[i].Owner = ch.Type == discord.GroupDM && in[i].User.ID == backend.ID(ch.OwnerID)
	}
	return backend.GroupMembers(in)
}

// typist is who a typing event is about, if it is someone else the
// session can name.
func (s *Session) typist(ev *gateway.TypingStartEvent) (backend.User, bool) {
	if backend.ID(ev.UserID) == s.me.ID || s.unheard(ev.UserID) {
		return backend.User{}, false
	}
	if ev.Member != nil && ev.Member.User.ID.IsValid() {
		return s.member(*ev.Member, ev.GuildID), true
	}
	// A direct message names no member: the channel's recipients do.
	if ch, err := s.state.Cabinet.Channel(ev.ChannelID); err == nil {
		for _, u := range ch.DMRecipients {
			if u.ID == ev.UserID {
				return s.user(u, 0), true
			}
		}
	}
	return backend.User{}, false
}

func (s *Session) Typing(ctx context.Context, channel backend.ID) error {
	return s.state.Client.WithContext(ctx).Typing(discord.ChannelID(channel))
}

func (s *Session) Delete(ctx context.Context, channel, message backend.ID) error {
	return s.state.Client.WithContext(ctx).DeleteMessage(discord.ChannelID(channel), discord.MessageID(message), "")
}

func (s *Session) Pins(ctx context.Context, channel backend.ID) ([]backend.Message, error) {
	msgs, err := s.state.Client.WithContext(ctx).PinnedMessages(discord.ChannelID(channel))
	if err != nil {
		return nil, err
	}
	s.seePins(ctx, discord.ChannelID(channel))
	out := make([]backend.Message, len(msgs))
	for i, msg := range msgs {
		out[i] = s.message(msg)
	}
	return out, nil
}

func (s *Session) Mentions(ctx context.Context, which backend.MentionFilter) ([]backend.Message, error) {
	ask := api.EndpointMe + "/mentions?limit=25&roles=" + strconv.FormatBool(which.Roles) + "&everyone=" + strconv.FormatBool(which.Everyone)
	if which.Guild.Valid() {
		ask += "&guild_id=" + which.Guild.String()
	}
	var msgs []discord.Message
	err := s.state.Client.WithContext(ctx).RequestJSON(&msgs, "GET", ask)
	if err != nil {
		return nil, err
	}
	out := make([]backend.Message, len(msgs))
	for i, msg := range msgs {
		out[i] = s.message(msg)
	}
	return out, nil
}

func (s *Session) ForgetMention(ctx context.Context, message backend.ID) error {
	return s.state.Client.WithContext(ctx).FastRequest("DELETE", api.EndpointMe+"/mentions/"+message.String())
}

func (s *Session) Pin(ctx context.Context, channel, message backend.ID, pinned bool) error {
	client := s.state.Client.WithContext(ctx)
	if pinned {
		return client.PinMessage(discord.ChannelID(channel), discord.MessageID(message), "")
	}
	return client.UnpinMessage(discord.ChannelID(channel), discord.MessageID(message), "")
}

func (s *Session) Subscribe(fn func(backend.Event)) func() {
	s.mu.Lock()
	defer s.mu.Unlock()
	k := s.nextSub
	s.nextSub++
	s.subs[k] = fn
	return func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		delete(s.subs, k)
	}
}

func (s *Session) Close() error {
	s.LeaveCall(context.Background())
	s.mu.Lock()
	s.unsent = nil
	if s.statusEnd != nil {
		s.statusEnd.Stop()
	}
	s.subs = map[int]func(backend.Event){}
	s.mu.Unlock()
	return s.state.Close()
}

// systemText is the sentence of a message that is Discord's notice about
// the channel, or "" for a message its author wrote. name is how an
// account reads.
func systemText(author, server string, msg discord.Message, name func(discord.User) string) string {
	other := ""
	if len(msg.Mentions) > 0 {
		other = name(msg.Mentions[0].User)
	}
	switch msg.Type {
	case discord.RecipientAddMessage:
		if other == "" {
			return author + " added someone to the group."
		}
		return author + " added " + other + " to the group."
	case discord.RecipientRemoveMessage:
		if other == "" || (len(msg.Mentions) > 0 && msg.Mentions[0].ID == msg.Author.ID) {
			return author + " left the group."
		}
		return author + " removed " + other + " from the group."
	case discord.CallMessage:
		return author + " started a call."
	case discord.ChannelNameChangeMessage:
		return author + " changed the group name: " + msg.Content
	case discord.ChannelIconChangeMessage:
		return author + " changed the group icon."
	case discord.ChannelPinnedMessage:
		return author + " pinned a message to this channel."
	case discord.GuildMemberJoinMessage:
		return greeting(author, msg.ID.Time())
	case discord.NitroBoostMessage, discord.NitroTier1Message, discord.NitroTier2Message, discord.NitroTier3Message:
		text := author + " just boosted the server"
		if times, err := strconv.Atoi(msg.Content); err == nil && times > 1 {
			text += " " + strconv.Itoa(times) + " times"
		}
		text += "!"
		if level := int(msg.Type - discord.NitroBoostMessage); level > 0 && server != "" {
			text += " " + server + " has achieved Level " + strconv.Itoa(level) + "!"
		}
		return text
	case discord.ChannelFollowAddMessage:
		return author + " added " + msg.Content + " to this channel."
	case discord.ThreadCreatedMessage:
		return author + " started a thread: " + msg.Content
	}
	return ""
}

// noticeOf is what a notice of Discord's is about.
func noticeOf(t discord.MessageType) backend.Notice {
	switch t {
	case discord.GuildMemberJoinMessage, discord.RecipientAddMessage, discord.ChannelFollowAddMessage:
		return backend.NoticeJoin
	case discord.RecipientRemoveMessage:
		return backend.NoticeLeave
	case discord.NitroBoostMessage, discord.NitroTier1Message, discord.NitroTier2Message, discord.NitroTier3Message:
		return backend.NoticeBoost
	case discord.ChannelPinnedMessage:
		return backend.NoticePin
	case discord.CallMessage:
		return backend.NoticeCall
	case discord.ChannelNameChangeMessage, discord.ChannelIconChangeMessage:
		return backend.NoticeEdit
	case discord.ThreadCreatedMessage:
		return backend.NoticeThread
	}
	return backend.NoticeOther
}

// greetings are how Discord says that someone, %s, joined a server.
var greetings = [...]string{
	"%s joined the party.",
	"%s is here.",
	"Welcome, %s. We hope you brought pizza.",
	"A wild %s appeared.",
	"%s just landed.",
	"%s just slid into the server.",
	"%s just showed up!",
	"Welcome %s. Say hi!",
	"%s hopped into the server.",
	"Everyone welcome %s!",
	"Glad you're here, %s.",
	"Good to see you, %s.",
	"Yay you made it, %s!",
}

// greeting is the one of greetings that Discord shows for a time: every
// client has the same for the same message.
func greeting(author string, at time.Time) string {
	return strings.Replace(greetings[at.UnixMilli()%int64(len(greetings))], "%s", author, 1)
}

// threadOn is the thread begun from a message. Discord sends it with messages
// that are fetched; of one begun since, it has the ID of the message.
func (s *Session) threadOn(msg discord.Message) *discord.Channel {
	if msg.Thread != nil {
		return msg.Thread
	}
	ch, err := s.state.Cabinet.Channel(discord.ChannelID(msg.ID))
	if err != nil || ch.ParentID != msg.ChannelID {
		return nil
	}
	return ch
}

// message converts a Discord message.
func (s *Session) message(msg discord.Message) backend.Message {
	msg.GuildID = s.guildOfMessage(msg)
	forwarded := false
	var origin backend.Origin
	if len(msg.MessageSnapshots) > 0 {
		// A forward says nothing itself: it carries what it passes on.
		was := msg.MessageSnapshots[0].Message
		msg.Content, msg.Embeds, msg.Attachments = was.Content, was.Embeds, was.Attachments
		msg.Components = was.Components
		if len(was.Stickers) > 0 {
			msg.Stickers = was.Stickers
		}
		forwarded = true
		origin.Time = was.Timestamp.Time()
		if ref := msg.Reference; ref != nil {
			origin.GuildID, origin.ChannelID, origin.MessageID = backend.ID(ref.GuildID), backend.ID(ref.ChannelID), backend.ID(ref.MessageID)
		}
	}
	s.wantMembers(msg)
	if first := msg.ReferencedMessage; msg.Type == discord.ThreadStarterMessage && first != nil {
		// A thread's first message stands for the one it was started
		// from. Show that, without the way to the thread it is in.
		shown := *first
		shown.ID, shown.ChannelID, shown.GuildID, shown.Thread = msg.ID, msg.ChannelID, msg.GuildID, nil
		out := s.message(shown)
		out.Starter = true
		return out
	}
	out := backend.Message{
		ID:        backend.ID(msg.ID),
		ChannelID: backend.ID(msg.ChannelID),
		GuildID:   backend.ID(msg.GuildID),
		Author:    s.user(msg.Author, msg.GuildID),
		Content:   msg.Content,
		Time:      msg.Timestamp.Time(),
		Nonce:     msg.Nonce,
		Pinned:    msg.Pinned,
		Forwarded: forwarded,
		Origin:    origin,
	}
	out.Poll = poll(msg.Poll)
	switch th := s.threadOn(msg); {
	case th != nil:
		out.Thread = backend.ThreadRef{ID: backend.ID(th.ID), Name: th.Name, Messages: th.MessageCount}
		if th.LastMessageID.IsValid() {
			out.Thread.Last = th.LastMessageID.Time()
		}
		if th.ThreadMetadata != nil {
			out.Thread.Archived = th.ThreadMetadata.Archived
		}
	case msg.Type == discord.ChannelPinnedMessage && msg.Reference != nil:
		out.About = backend.ID(msg.Reference.MessageID)
	case msg.Type == discord.ThreadCreatedMessage && msg.Reference != nil:
		out.Thread = backend.ThreadRef{ID: backend.ID(msg.Reference.ChannelID), Name: msg.Content}
	}
	if msg.EditedTimestamp.IsValid() {
		out.Edited = msg.EditedTimestamp.Time()
	}
	if out.Time.IsZero() {
		out.Time = out.ID.Time()
	}
	out.Components = componentsOf(msg.Components)
	out.App, out.Flags = idOf(msg.ApplicationID), uint64(msg.Flags)
	if !out.App.Valid() && msg.Author.Bot {
		out.App = out.Author.ID // the same for all but the oldest bots
	}
	out.Private = msg.Flags&discord.EphemeralMessage != 0
	out.Waiting = msg.Flags&discord.MessageLoading != 0 && msg.Content == "" && len(msg.Embeds)+len(msg.Attachments)+len(msg.Components) == 0
	if by := msg.Interaction; by != nil && by.Type == discord.CommandInteractionType {
		out.Used = backend.CommandUse{User: s.user(by.User, msg.GuildID), Command: by.Name}
	}
	named := msg
	named.Content = out.Text() + embedText(msg.Embeds)
	out.Mentions = s.mentions(named)
	out.MentionsMe = s.mentionsMe(&msg)
	server := ""
	if g, err := s.state.Cabinet.Guild(msg.GuildID); err == nil {
		server = g.Name
	}
	out.Notice = noticeOf(msg.Type)
	out.Greet = s.greetWith(msg)
	out.System = systemText(out.Author.Name, server, msg, func(u discord.User) string { return s.user(u, msg.GuildID).Name })
	if msg.Type == discord.ChannelNameChangeMessage && msg.GuildID.IsValid() {
		// In a server it is a thread that was named again, or a forum's post.
		what := "channel name"
		if ch, err := s.state.Cabinet.Channel(msg.ChannelID); err == nil {
			if parent, err := s.state.Cabinet.Channel(ch.ParentID); err == nil && parent.Type == discord.GuildForum {
				what = "post title"
			}
		}
		out.System = out.Author.Name + " changed the " + what + ": " + msg.Content
	}
	for _, a := range msg.Attachments {
		out.Attachments = append(out.Attachments, attachment(a))
	}
	out.Stickers = stickers(msg.Stickers)
	for _, e := range msg.Embeds {
		if msg.Type == discord.PollResultMessage && e.Type == discord.PollResultEmbed {
			out.PollResult = pollResult(e)
			if ref := msg.Reference; ref != nil {
				out.PollResult.Poll = backend.ID(ref.MessageID)
			}
			// The poll's author is the one the notice is about; Discord
			// sends it in their name.
			out.System = out.Author.Name + "'s poll " + out.PollResult.Question + " has closed."
			continue
		}
		out.Embeds = addEmbed(out.Embeds, embed(e))
	}
	for _, r := range msg.Reactions {
		out.Reactions = append(out.Reactions, backend.Reaction{
			Emoji: emojiOf(r.Emoji),
			// Discord counts both kinds together there.
			Count: r.Count - r.CountDetails.Burst, Me: r.Me,
			Supers: r.CountDetails.Burst, MySuper: r.MeBurst, Colors: firstColors(r.BurstColors),
		})
	}
	switch ref := msg.ReferencedMessage; {
	case out.PollResult.Question != "":
		// It points at the poll, and answers nothing.
	case ref != nil:
		guild := msg.GuildID
		out.Reply = backend.Reply{
			ID: backend.ID(ref.ID), Author: s.user(ref.Author, guild),
			Content:  cmp.Or(ref.Content, backend.TextOf(componentsOf(ref.Components))),
			Attached: len(ref.Attachments)+len(ref.Embeds) > 0, Sticker: len(ref.Stickers) > 0,
			Edited: ref.EditedTimestamp.Time(),
			Pinged: slices.ContainsFunc(msg.Mentions, func(m discord.GuildUser) bool { return m.ID == ref.Author.ID }),
		}
		if ref.Poll != nil && out.Reply.Content == "" {
			out.Reply.Content = ref.Poll.Question.Text
		}
		said := *ref
		said.Content, said.GuildID = out.Reply.Content, guild
		out.Reply.Mentions = s.mentions(said)
	case msg.Type == discord.InlinedReplyMessage && msg.Reference != nil:
		// A reply whose original Discord did not send: it is deleted, or
		// could not be loaded.
		out.Reply = backend.Reply{ID: backend.ID(msg.Reference.MessageID), Gone: true}
	}
	return out
}

// pollResult reads the card of Discord's notice that a poll has closed,
// whose fields hold the result by name.
func pollResult(e discord.Embed) backend.PollResult {
	var out backend.PollResult
	var emoji backend.Emoji
	for _, f := range e.Fields {
		switch f.Name {
		case "poll_question_text":
			out.Question = f.Value
		case "victor_answer_text":
			out.Winner = f.Value
		case "victor_answer_votes":
			out.WinnerVotes, _ = strconv.Atoi(f.Value)
		case "total_votes":
			out.Total, _ = strconv.Atoi(f.Value)
		case "victor_answer_emoji_id":
			id, _ := strconv.ParseUint(f.Value, 10, 64)
			emoji.ID = backend.ID(id)
		case "victor_answer_emoji_name":
			emoji.Name = f.Value
		case "victor_answer_emoji_animated":
			emoji.Animated = f.Value == "true"
		}
	}
	if out.Question == "" {
		out.Question = "A poll"
	}
	if out.Winner != "" || emoji.Name != "" {
		out.WinnerEmoji = emoji
	}
	return out
}

// embedText is what a message's cards say, for the mentions in it.
func embedText(embeds []discord.Embed) string {
	var b strings.Builder
	for _, e := range embeds {
		b.WriteString("\n" + e.Title + "\n" + e.Description)
		for _, f := range e.Fields {
			b.WriteString("\n" + f.Name + "\n" + f.Value)
		}
	}
	return b.String()
}

var mentionPattern = regexp.MustCompile(`<(@!?|@&|#)(\d{1,20})>`)

// mentions names the mention tokens in a message's content from what the
// message carries and the state holds. It never asks Discord: a name it
// does not have is left out.
func (s *Session) mentions(msg discord.Message) []backend.Mention {
	var out []backend.Mention
	seen := map[backend.Mention]bool{}
	for _, m := range mentionPattern.FindAllStringSubmatch(msg.Content, -1) {
		raw, _ := strconv.ParseUint(m[2], 10, 64)
		mn := backend.Mention{ID: backend.ID(raw)}
		switch m[1] {
		case "@&":
			mn.Kind = backend.MentionRole
			if role, err := s.state.Cabinet.Role(msg.GuildID, discord.RoleID(raw)); err == nil {
				mn.Name = role.Name
			}
		case "#":
			mn.Kind = backend.MentionChannel
			if ch, err := s.state.Cabinet.Channel(discord.ChannelID(raw)); err == nil {
				mn.Name = ch.Name
			}
		default:
			mn.Kind = backend.MentionUser
			for _, u := range msg.Mentions {
				if uint64(u.ID) != raw {
					continue
				}
				mn.Name = u.DisplayOrUsername()
				if u.Member != nil && u.Member.Nick != "" {
					mn.Name = u.Member.Nick
				}
			}
			if mn.Name == "" {
				if member, err := s.state.Cabinet.Member(msg.GuildID, discord.UserID(raw)); err == nil {
					mn.Name = cmp.Or(member.Nick, member.User.DisplayOrUsername())
				}
			}
		}
		if key := (backend.Mention{Kind: mn.Kind, ID: mn.ID}); mn.Name != "" && !seen[key] {
			seen[key] = true
			out = append(out, mn)
		}
	}
	return out
}

// pictureOf is the address of an account's picture. One that was deleted
// has a number of zeros, and a picture by its ID as those without one have.
func pictureOf(u discord.User) string {
	if u.Discriminator == "0000" {
		u.Discriminator = "0"
	}
	return sized(u.AvatarURLWithType(discord.PNGImage), 128)
}

// user converts a Discord user, shown as the guild knows them when the
// state already holds their membership there. It never asks Discord.
func (s *Session) user(u discord.User, guild discord.GuildID) backend.User {
	out := backend.User{
		ID:          backend.ID(u.ID),
		Name:        u.DisplayOrUsername(),
		Username:    u.Username,
		AvatarURL:   pictureOf(u),
		Bot:         u.Bot,
		System:      u.DiscordSystem,
		VerifiedBot: u.Bot && u.PublicFlags&discord.VerifiedBot != 0,
	}
	// What the account itself says goes before what was read of it earlier.
	t, ok := tagOf(u.PrimaryGuild)
	if u.PrimaryGuild == nil {
		t, ok = s.tags.of(u.ID)
	}
	if ok {
		out.Tag, out.TagBadge, out.TagGuild = t.text, t.badgeURL(), backend.ID(t.guild)
	}
	out.Decoration = decorationURL(u.AvatarDecoration)
	out = plated(out, u.Collectibles)
	if st := u.DisplayNameStyles; st != nil {
		out.NameFont, out.NameEffect = st.FontID, st.EffectID
		for i := range min(len(st.Colors), len(out.NameColors)) {
			out.NameColors[i] = uint32(st.Colors[i])&0xffffff | 1<<24
		}
	}
	if guild.IsValid() {
		if m, err := s.state.Cabinet.Member(guild, u.ID); err == nil {
			out = s.dressed(wearing(asMember(out, guild, m.Nick, m.Avatar), m.AvatarDecoration), guild, m.RoleIDs)
			out.NewHere = newHere(*m, guild, time.Now())
		}
	}
	return out
}

// sized asks Discord's CDN for a picture size pixels a side.
func sized(url string, size int) string {
	if url == "" {
		return ""
	}
	sep := "?"
	if strings.Contains(url, "?") {
		sep = "&"
	}
	return url + sep + "size=" + strconv.Itoa(size)
}

// inFormat asks Discord's media proxy for a picture in another format.
func inFormat(url, format string) string { return asked(url, "format="+format) }

// allFrames asks the proxy for every frame of a picture in WebP, of which
// it serves the first alone unless asked. One that is still comes as it is.
func allFrames(url string) string { return asked(url, "animated=true") }

// asked is url with one more thing asked of it.
func asked(url, what string) string {
	sep := "?"
	if strings.Contains(url, "?") {
		sep = "&"
	}
	return url + sep + what
}

// picture is one at proxy, on Discord's media proxy, or else at its own
// url. Of a GIF the proxy also has the first frame, much the smaller file.
// A WebP is asked for whole: nothing here says whether it moves.
func picture(proxy, url string, width, height uint) backend.Picture {
	out := backend.Picture{URL: cmp.Or(proxy, url), Width: int(width), Height: int(height)}
	switch {
	case proxy == "":
	case extension(proxy) == ".gif":
		out.URL, out.Moving = inFormat(proxy, "webp"), proxy
	case extension(proxy) == ".webp":
		out.URL = allFrames(proxy)
	}
	return out
}

// extension is that of the file at url, in lower case.
func extension(url string) string {
	file, _, _ := strings.Cut(url, "?")
	return strings.ToLower(path.Ext(file))
}

// movingGIFV is the picture of a "gifv" embed, which Discord describes by
// a video and the thumbnail at proxy and url: its first frame, and where
// it moves.
func movingGIFV(proxy, url string, width, height uint) backend.Picture {
	out := picture(proxy, url, width, height)
	if out.Moving != "" {
		return out
	}
	// The thumbnail of Tenor's is a still, which the end of its ID says:
	// "e" for that, "d" for the GIF of a middling size.
	if rest, ok := strings.CutPrefix(url, "https://media.tenor.com/"); ok {
		id, name, _ := strings.Cut(rest, "/")
		if id, ok := strings.CutSuffix(id, "AAAAe"); ok {
			out.Moving = "https://media.tenor.com/" + id + "AAAAd/" + strings.TrimSuffix(name, path.Ext(name)) + ".gif"
		}
	}
	// Others are moving pictures in WebP, a fifth of what the proxy makes
	// of them as a GIF.
	if proxy != "" && extension(proxy) == ".webp" {
		out.URL, out.Moving = proxy, allFrames(proxy)
	}
	return out
}

func attachment(a discord.Attachment) backend.Attachment {
	out := backend.Attachment{
		ID: idOf(a.ID), Name: a.Filename, Description: a.Description, URL: a.URL, ContentType: a.ContentType, Size: int64(a.Size),
		Spoiler: strings.HasPrefix(a.Filename, "SPOILER_") || a.Flags&discord.AttachmentIsSpoiler != 0,
		Length:  time.Duration(a.DurationSecs * float64(time.Second)), Waveform: string(a.Waveform),
	}
	kind, _, _ := strings.Cut(a.ContentType, "/")
	if kind == "" {
		// An old attachment has no type; its name has to do.
		switch strings.ToLower(path.Ext(a.Filename)) {
		case ".png", ".jpg", ".jpeg", ".gif", ".webp":
			kind = "image"
		case ".mp4", ".webm", ".mov":
			kind = "video"
		}
	}
	if (kind == "image" || kind == "video") && a.Width > 0 && a.Height > 0 {
		out.Picture = picture(a.Proxy, "", a.Width, a.Height)
		out.Video = kind == "video"
		if out.Video {
			// The proxy serves a video's first frame on request.
			out.Picture.URL = inFormat(a.Proxy, "webp")
		}
	}
	return out
}

// addEmbed puts e after the others, or its picture beside theirs: a link to
// several pictures comes as an embed for each, all with one address, and
// Discord shows them as one.
func addEmbed(list []backend.Embed, e backend.Embed) []backend.Embed {
	alone := backend.Embed{URL: e.URL, Image: e.Image, Color: e.Color}
	if n := len(list); n > 0 && e.URL != "" && e.Image.URL != "" && e.Equal(alone) {
		if to := &list[n-1]; to.URL == e.URL && to.Image.URL != "" && !to.Video {
			to.More = append(to.More, e.Image)
			return list
		}
	}
	return append(list, e)
}

func embed(e discord.Embed) backend.Embed {
	out := backend.Embed{
		Title: e.Title, URL: e.URL, Description: e.Description, Components: componentsOf(e.Components),
		Video: e.Video != nil || e.Type == discord.GIFVEmbed,
	}
	if e.Video != nil {
		out.VideoWidth, out.VideoHeight = int(e.Video.Width), int(e.Video.Height)
		// A video without a place on the proxy is a page that plays it.
		if out.VideoURL = e.Video.Proxy; out.VideoURL == "" && e.Type == discord.GIFVEmbed {
			out.VideoURL = e.Video.URL
		}
	}
	if e.Type == discord.GIFVEmbed {
		// A GIF is its picture: who keeps it is of no interest.
		e.Title, out.Title, e.Provider, e.Color = "", "", nil, 0
	}
	// White is no color of a card's: Discord draws the line it has for
	// none.
	if e.Color > 0 && e.Color != 0xffffff {
		out.Color = uint32(e.Color) & 0xffffff
	}
	if e.Provider != nil {
		out.Provider, out.ProviderURL = e.Provider.Name, e.Provider.URL
	}
	if e.Author != nil {
		out.Author, out.AuthorURL = e.Author.Name, e.Author.URL
		out.AuthorIcon = cmp.Or(e.Author.ProxyIcon, e.Author.Icon)
	}
	if e.Footer != nil {
		out.Footer = e.Footer.Text
		out.FooterIcon = cmp.Or(e.Footer.ProxyIcon, e.Footer.Icon)
	}
	if e.Timestamp.IsValid() {
		out.Time = e.Timestamp.Time()
	}
	if e.Image != nil {
		out.Image = picture(e.Image.Proxy, e.Image.URL, e.Image.Width, e.Image.Height)
	}
	if e.Thumbnail != nil {
		out.Thumbnail = picture(e.Thumbnail.Proxy, e.Thumbnail.URL, e.Thumbnail.Width, e.Thumbnail.Height)
		if e.Type == discord.GIFVEmbed {
			out.Thumbnail = movingGIFV(e.Thumbnail.Proxy, e.Thumbnail.URL, e.Thumbnail.Width, e.Thumbnail.Height)
			out.GIF = backend.GIF{URL: e.URL, Preview: out.Thumbnail}
		}
	}
	// The preview of a bare picture or video carries it as a thumbnail;
	// here it is the card's picture.
	bare := e.Type == discord.ImageEmbed || e.Type == discord.GIFVEmbed || (e.Type == discord.VideoEmbed && e.Title == "")
	// An article's is its large picture too, and so is a video's, which
	// tells all there is to tell: Discord leaves out the words with it.
	large := e.Type == discord.ArticleEmbed || e.Type == discord.VideoEmbed
	if (bare || large) && out.Image.URL == "" {
		out.Image, out.Thumbnail = out.Thumbnail, backend.Picture{}
	}
	if e.Type == discord.VideoEmbed && e.Title != "" {
		out.Description = ""
	}
	// A link straight to a video comes without a picture of it, which the
	// proxy makes on request.
	if out.Image.URL == "" && e.Video != nil && e.Video.Proxy != "" {
		out.Image = backend.Picture{URL: inFormat(e.Video.Proxy, "webp"), Width: out.VideoWidth, Height: out.VideoHeight}
	}
	// Discord's own notices about the account come as fields for its client
	// to lay out.
	if strings.HasPrefix(string(e.Type), "safety_") {
		out.Title, out.Notice.Kind = "", backend.SystemNotice
		if e.Type == "safety_policy_notice" {
			out.Notice.Kind = backend.PolicyNotice
		}
		for _, f := range e.Fields {
			switch f.Name {
			case "header":
				out.Title = f.Value
			case "body":
				out.Description = f.Value
			case "learn_more_link":
				out.URL = f.Value
			case "icon_type":
				out.Notice.Mark = f.Value
			case "theme":
				out.Notice.Danger = f.Value == "danger"
			case "ctas":
				out.Notice.Details = strings.Contains(f.Value, "policy_violation_detail")
				out.Notice.Link = strings.Contains(f.Value, "learn_more_link")
			case "timestamp", "incident_time":
				if at, err := strconv.ParseFloat(f.Value, 64); err == nil {
					out.Time = time.Unix(int64(at), 0)
				}
			}
		}
		if out.Title == "" {
			out.Title = e.Title
		}
		return out
	}
	for _, f := range e.Fields {
		out.Fields = append(out.Fields, backend.EmbedField{Name: f.Name, Value: f.Value, Inline: f.Inline})
	}
	return out
}

// crowned reports whether a server's owner is marked in the list of its
// members: not where a role that may do everything has a heading there, as
// the owner is then among those.
func crowned(roles []discord.Role) bool {
	return !slices.ContainsFunc(roles, func(r discord.Role) bool {
		return r.Hoist && r.Permissions.Has(discord.PermissionAdministrator)
	})
}
