package live

import (
	"context"
	"encoding/json"
	"mime/multipart"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/diamondburned/arikawa/v3/api"
	"github.com/diamondburned/arikawa/v3/discord"
	"github.com/diamondburned/arikawa/v3/utils/httputil"
	"github.com/diamondburned/arikawa/v3/utils/sendpart"

	"github.com/abiriadev/ggdiko/internal/backend"
)

var threadTypes = []discord.ChannelType{
	discord.GuildPublicThread, discord.GuildPrivateThread, discord.GuildAnnouncementThread,
}

// threadArchive is how many minutes a new thread stays active for where
// its channel does not say: three days, as in the web client.
const threadArchive = 4320

// threadsListed are the threads of a guild shown among its channels: the
// active ones the account is in, and those it has opened.
func (s *Session) threadsListed(all []discord.Channel) []discord.Channel {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []discord.Channel
	for _, c := range all {
		if !slices.Contains(threadTypes, c.Type) {
			continue
		}
		archived := c.ThreadMetadata != nil && c.ThreadMetadata.Archived
		if s.opened[c.ID] || !archived && s.state.ThreadState.ThreadIsJoined(c.ID) {
			out = append(out, c)
		}
	}
	// The one joined last is first, and one that is only looked at before
	// them all.
	slices.SortStableFunc(out, func(a, b discord.Channel) int {
		one, two := s.threadSet[a.ID].Joined, s.threadSet[b.ID].Joined
		if one.IsZero() != two.IsZero() {
			if one.IsZero() {
				return -1
			}
			return 1
		}
		return two.Compare(one)
	})
	return out
}

func (s *Session) thread(c discord.Channel) backend.Channel {
	out := backend.Channel{
		ID: backend.ID(c.ID), GuildID: idOf(c.GuildID), ParentID: idOf(c.ParentID),
		Name: c.Name, Kind: backend.KindThread, Joined: s.state.ThreadState.ThreadIsJoined(c.ID),
		OwnerID: backend.ID(c.OwnerID), NewPins: s.newPins(c),
	}
	if parent, err := s.state.Cabinet.Channel(c.ParentID); err == nil {
		out.Post = parent.Type == discord.GuildForum
		// A thread is as its channel says.
		may := s.rights(parent.GuildID)
		out.CanPin = may.has(*parent, permissionPin)
		out.CanClear = may.has(*parent, discord.PermissionManageMessages)
		if there, known := may.in(*parent); known {
			out.NoReactions = !there.Has(discord.PermissionAddReactions)
		}
		out.CanManage = may.has(*parent, discord.PermissionManageThreads)
	}
	out.Locked = c.ThreadMetadata != nil && c.ThreadMetadata.Locked
	me, err := s.state.Cabinet.Me()
	out.CanClose = out.CanManage || !out.Locked && err == nil && c.OwnerID == me.ID
	set := s.threadSettingOf(c.ID)
	out.Muted, out.MutedUntil = set.muted()
	out.Notify = set.notify()
	out.Unread, out.Mentions = s.unreadIn(c)
	return out
}

func (s *Session) Thread(id backend.ID) (backend.Channel, bool) {
	c, err := s.state.Cabinet.Channel(discord.ChannelID(id))
	if err != nil || !slices.Contains(threadTypes, c.Type) {
		return backend.Channel{}, false
	}
	return s.thread(*c), true
}

func (s *Session) Tags(forum backend.ID) []backend.Tag {
	ch, err := s.state.Cabinet.Channel(discord.ChannelID(forum))
	if err != nil {
		return nil
	}
	out := make([]backend.Tag, len(ch.AvailableTags))
	for i, t := range ch.AvailableTags {
		out[i] = backend.Tag{ID: backend.ID(t.ID), Name: t.Name, Moderated: t.Moderated}
		if t.EmojiID.IsValid() {
			out[i].Emoji = backend.Emoji{ID: backend.ID(t.EmojiID), Name: t.Name}
		} else if t.EmojiName != nil {
			out[i].Emoji = backend.Emoji{Name: *t.EmojiName}
		}
	}
	return out
}

// needsTag is the flag of a forum that takes no post without a tag.
const needsTag discord.ChannelFlags = 1 << 4

// emojiIn is an emoji as a channel names it.
func emojiIn(id discord.EmojiID, name *string) backend.Emoji {
	out := backend.Emoji{}
	if id.IsValid() {
		out.ID = backend.ID(id)
	}
	if name != nil {
		out.Name = *name
	}
	return out
}

func (s *Session) ForumLook(forum backend.ID) backend.ForumLook {
	ch, err := s.state.Cabinet.Channel(discord.ChannelID(forum))
	if err != nil {
		return backend.ForumLook{}
	}
	out := backend.ForumLook{
		ByDate:   ch.DefaultSoftOrder != nil && *ch.DefaultSoftOrder == discord.SoftOrderTypeCreationDate,
		Gallery:  ch.DefaultForumLayout == discord.ForumLayoutTypeGalleryView,
		NeedsTag: ch.Flags&needsTag != 0,
	}
	if r := ch.DefaultReactionEmoji; r != nil {
		out.Reaction = emojiIn(r.EmojiID, r.EmojiName)
	}
	return out
}

func (s *Session) Threads(ctx context.Context, channel backend.ID, ask backend.ThreadAsk) (backend.ThreadPage, error) {
	parent, err := s.state.Cabinet.Channel(discord.ChannelID(channel))
	if err != nil {
		return backend.ThreadPage{}, err
	}
	query := url.Values{
		"archived": {strconv.FormatBool(ask.Archived)}, "sort_by": {"last_message_time"}, "sort_order": {"desc"},
		"limit": {strconv.Itoa(backend.ThreadPageSize)}, "tag_setting": {"match_some"}, "offset": {strconv.Itoa(ask.Offset)},
	}
	if ask.ByDate {
		query.Set("sort_by", "creation_time")
	}
	if ask.Name != "" {
		query.Set("name", ask.Name)
	}
	if len(ask.Tags) > 0 {
		ids := make([]string, len(ask.Tags))
		for i, id := range ask.Tags {
			ids[i] = id.String()
		}
		query.Set("tag", strings.Join(ids, ","))
		if ask.AllTags {
			query.Set("tag_setting", "match_all")
		}
	}
	var raw json.RawMessage
	if err := s.askIndex(ctx, api.EndpointChannels+channel.String()+"/threads/search", query, &raw); err != nil {
		return backend.ThreadPage{}, err
	}
	var ans api.SearchThreadsResponse
	if err := json.Unmarshal(raw, &ans); err != nil {
		return backend.ThreadPage{}, err
	}
	// Some of those in each thread, which the library's channel leaves out.
	var previews struct {
		Threads []struct {
			ID      discord.ChannelID `json:"id"`
			Members []discord.UserID  `json:"member_ids_preview"`
			Count   int               `json:"member_count"`
		} `json:"threads"`
		Latest []discord.Message `json:"most_recent_messages"`
	}
	_ = json.Unmarshal(raw, &previews)
	page := backend.ThreadPage{More: ans.HasMore, Threads: make([]backend.Thread, 0, len(ans.Threads))}
	for _, c := range ans.Threads {
		c.GuildID = parent.GuildID
		s.state.Cabinet.ChannelSet(&c, false)
		t := backend.Thread{Channel: s.thread(c), Messages: c.MessageCount, Last: c.ID.Time()}
		if c.LastMessageID.IsValid() {
			t.Last = c.LastMessageID.Time()
		}
		t.Archived = c.ThreadMetadata != nil && c.ThreadMetadata.Archived
		for _, p := range previews.Threads {
			if p.ID != c.ID {
				continue
			}
			t.Members = p.Count
			for _, id := range p.Members {
				// Only those the client has met have a face to show.
				if m, err := s.state.Cabinet.Member(parent.GuildID, id); err == nil {
					t.People = append(t.People, s.user(m.User, parent.GuildID))
				}
			}
		}
		if m, err := s.state.Cabinet.Member(parent.GuildID, c.OwnerID); err == nil {
			t.Owner = s.user(m.User, parent.GuildID)
		}
		if seen, err := s.state.Cabinet.Messages(c.ID); err == nil && len(seen) > 0 && seen[0].ID == c.LastMessageID {
			t.Latest = s.message(seen[0])
		}
		for _, msg := range previews.Latest {
			// One that stands for what the thread was begun from is not said in it.
			if msg.ChannelID == c.ID && !t.Latest.ID.Valid() && msg.Type != discord.ThreadStarterMessage && discord.Snowflake(msg.ID) != discord.Snowflake(c.ID) {
				msg.GuildID = parent.GuildID
				t.Latest = s.message(msg)
			}
		}
		t.Pinned = c.Flags&discord.PinnedThread != 0
		for _, id := range c.AppliedTags {
			for _, tag := range parent.AvailableTags {
				if tag.ID == id {
					t.Tags = append(t.Tags, tag.Name)
				}
			}
		}
		// A post's first message has the ID of the post.
		for _, msg := range ans.FirstMessages {
			if discord.Snowflake(msg.ID) == discord.Snowflake(c.ID) {
				msg.GuildID = parent.GuildID
				t.First = s.message(msg)
			}
		}
		page.Threads = append(page.Threads, t)
	}
	return page, nil
}

// tellBegun says that the message a thread was begun from has its card now,
// if the message is known.
func (s *Session) tellBegun(thread discord.Channel) {
	if from, err := s.state.Cabinet.Message(thread.ParentID, discord.MessageID(thread.ID)); err == nil {
		s.emit(backend.MessageUpdated{Message: s.message(*from)})
	}
}

func (s *Session) ShowThread(id backend.ID) bool {
	c, err := s.state.Cabinet.Channel(discord.ChannelID(id))
	if err != nil || !slices.Contains(threadTypes, c.Type) {
		return false
	}
	s.mu.Lock()
	s.opened[c.ID] = true
	s.mu.Unlock()
	return true
}

func (s *Session) CloseThread(ctx context.Context, id backend.ID) error {
	if err := s.ask(ctx, nil, "PATCH", api.EndpointChannels+id.String(), map[string]any{"archived": true}); err != nil {
		return err
	}
	// It leaves the list also where it was opened by hand.
	s.mu.Lock()
	delete(s.opened, discord.ChannelID(id))
	s.mu.Unlock()
	return nil
}

func (s *Session) LockThread(ctx context.Context, id backend.ID, lock bool) error {
	return s.ask(ctx, nil, "PATCH", api.EndpointChannels+id.String(), map[string]any{"locked": lock, "archived": false})
}

func (s *Session) StartThread(ctx context.Context, channel backend.ID, n backend.NewThread) (backend.ID, error) {
	parent, err := s.state.Cabinet.Channel(discord.ChannelID(channel))
	if err != nil {
		return 0, err
	}
	archive := parent.DefaultAutoArchiveDuration
	if archive == 0 {
		archive = threadArchive
	}
	client := s.state.Client.WithContext(ctx)
	var made *discord.Channel
	switch {
	case n.From.Valid():
		made, err = client.StartThreadWithMessage(parent.ID, discord.MessageID(n.From), api.StartThreadData{Name: n.Name, AutoArchiveDuration: archive})
	case parent.Type != discord.GuildForum && len(n.Tags) == 0:
		// A thread of its own in a channel, which begins with a message
		// sent into it.
		made = &discord.Channel{}
		err = client.RequestJSON(made, "POST", api.EndpointChannels+channel.String()+"/threads", httputil.WithJSONBody(map[string]any{
			"name": n.Name, "auto_archive_duration": archive, "type": discord.GuildPublicThread,
		}))
		if err == nil && n.Content != "" {
			_, err = s.Send(ctx, backend.ID(made.ID), backend.Outgoing{Content: n.Content})
		}
	default:
		tags := make([]string, len(n.Tags))
		for i, id := range n.Tags {
			tags[i] = id.String()
		}
		made = &discord.Channel{}
		post := newPost{files: n.Files, Name: n.Name, Archive: int(archive), Tags: tags}
		post.Message.Content = n.Content
		for i, f := range n.Files {
			post.Message.Attachments = append(post.Message.Attachments, fileNote{ID: strconv.Itoa(i), Filename: f.Name, Description: f.Description})
		}
		err = sendpart.Do(client.Client, "POST", post, made, api.EndpointChannels+channel.String()+"/threads?use_nested_fields=true")
	}
	if err != nil {
		return 0, err
	}
	made.GuildID = parent.GuildID
	if err := s.state.Cabinet.ChannelSet(made, false); err != nil {
		return 0, err
	}
	s.ShowThread(backend.ID(made.ID))
	s.emit(backend.GuildsChanged{})
	return backend.ID(made.ID), nil
}

// newPost is a forum's new post, with the files of the message it begins
// with.
type newPost struct {
	Name    string   `json:"name"`
	Archive int      `json:"auto_archive_duration"`
	Tags    []string `json:"applied_tags"`
	Message struct {
		Content     string     `json:"content"`
		Attachments []fileNote `json:"attachments,omitempty"`
	} `json:"message"`
	files []backend.Upload
}

// NeedsMultipart is whether there are files.
func (p newPost) NeedsMultipart() bool { return len(p.files) > 0 }

// WriteMultipart writes the post and then its files.
func (p newPost) WriteMultipart(body *multipart.Writer) error {
	if err := sendpart.Write(body, p, nil); err != nil {
		return err
	}
	for i, f := range p.files {
		part, err := body.CreateFormFile("files["+strconv.Itoa(i)+"]", f.Name)
		if err != nil {
			return err
		}
		if _, err := part.Write(f.Data); err != nil {
			return err
		}
	}
	return nil
}

func (s *Session) JoinThread(ctx context.Context, id backend.ID, join bool) error {
	client := s.state.Client.WithContext(ctx)
	if join {
		return client.JoinThread(discord.ChannelID(id))
	}
	if err := client.LeaveThread(discord.ChannelID(id)); err != nil {
		return err
	}
	s.mu.Lock()
	delete(s.opened, discord.ChannelID(id))
	s.mu.Unlock()
	s.emit(backend.GuildsChanged{})
	return nil
}

// askIndex asks one of the endpoints that search an index. While Discord
// has yet to build the index it answers with a code and when to ask again,
// which would read as nothing found.
func (s *Session) askIndex(ctx context.Context, path string, query url.Values, out any) error {
	client := s.state.Client.WithContext(ctx)
	for try := 1; ; try++ {
		var raw rawAnswer
		if err := client.RequestJSON(&raw, "GET", path+"?"+query.Encode()); err != nil {
			return err
		}
		wait, err := raw.notReady()
		if wait == 0 {
			return raw.decode(out)
		}
		if try == searchTries {
			return err
		}
		select {
		case <-time.After(wait):
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}
