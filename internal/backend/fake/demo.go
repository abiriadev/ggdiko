package fake

import (
	"fmt"
	"strings"
	"time"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// Users of the demo data.
var (
	DemoMe     = backend.User{ID: 100, Name: "June", Username: "juniper", AvatarURL: "demo:sunset", Nameplate: "demo:ocean", PlateColor: [2]uint32{0x0131c2, 0x4278ff}}
	DemoFriend = backend.User{ID: 101, Name: "Marlow", Username: "marlow_k", AvatarURL: "demo:ocean", Color: 0x3ba5d9, Color2: 0xf47fff | 1<<24, RoleIcon: "\U0001F375", RoleIconName: "tea club", Tag: "TEA", TagBadge: "demo:sunset", TagGuild: DemoGuild,
		Decoration: "demo:ring", Nameplate: "demo:sunset", PlateColor: [2]uint32{0x900007, 0xe7040f}}
	demoDoing = backend.Doing{Kind: backend.DoingPlay, Name: "Go", Hint: "Playing Go", More: 1, Emoji: backend.Emoji{Name: "\U0001F375"}}
	DemoBot   = backend.User{ID: 102, Name: "Clyde", Username: "clyde", Bot: true, AvatarURL: "demo:forest"}
)

// IDs of the demo data's guilds and channels, for tests to name.
const (
	DemoGuild      backend.ID = 1000
	DemoGeneral    backend.ID = 1002
	DemoRandom     backend.ID = 1003
	DemoDev        backend.ID = 1005
	DemoNews       backend.ID = 1006
	DemoForum      backend.ID = 1009
	DemoThread     backend.ID = 1010
	DemoPost       backend.ID = 1011
	DemoBots       backend.ID = 1014
	DemoReleases   backend.ID = 1020
	DemoVoice      backend.ID = 1008
	DemoLongGuild  backend.ID = 2000
	DemoLongLounge backend.ID = 2001
	DemoDMFriend   backend.ID = 3001
	DemoDMGroup    backend.ID = 3002
)

// Demo is a session with a little of everything the client shows: two
// guilds, categories, channels of several kinds, a conversation with
// grouped messages and Hangul, and a channel long enough to page through.
// Its messages are stamped back from at, so pictures of it do not change
// with the day they are taken.
func Demo(at time.Time) *Session {
	s := New(DemoMe)
	s.demoAccount(at)
	s.SetOnboardingOf(DemoGuild, backend.Onboarding{
		Prompts: []backend.Prompt{
			{ID: 7001, Title: "What do you drink?", Options: []backend.PromptOption{
				{ID: 7101, Title: "Green tea", Description: "Opens the tea room", Emoji: backend.Emoji{Name: "\U0001F375"}},
				{ID: 7102, Title: "Coffee", Description: "We will not judge", Emoji: backend.Emoji{Name: "\u2615"}},
				{ID: 7103, Title: "Water", Description: "Sensible"},
			}},
			{ID: 7002, Title: "Where do you write Go?", Single: true, Options: []backend.PromptOption{
				{ID: 7201, Title: "Linux"}, {ID: 7202, Title: "macOS"}, {ID: 7203, Title: "Windows"},
			}},
		},
		Chosen: []backend.ID{7101},
	})
	kettle := backend.Discovered{ID: 9101, Name: "Kettle Works", Description: "Everything about tea: leaves, pots and the right temperature. Beginners welcome.",
		BannerURL: "demo:forest", IconURL: "demo:sunset", Online: 12840, Members: 98211, Verified: true}
	gophers := backend.Discovered{ID: 9102, Name: "Gopher Burrow", Description: "A friendly place to learn and write Go together.",
		BannerURL: "demo:ocean", Online: 4310, Members: 51200, Partnered: true}
	tunes := backend.Discovered{ID: 9103, Name: "Slow Tunes", Description: "Records for a rainy afternoon, shared daily.",
		BannerURL: "demo:sunset", IconURL: "demo:ocean", Online: 902, Members: 12044}
	boards := backend.Discovered{ID: 9104, Name: "Board Game Shelf", Description: "Find a table, teach a game, argue about rules.",
		Online: 2210, Members: 30417}
	s.SetDiscover(backend.DiscoverHome, kettle, gophers, tunes, boards)
	s.SetDiscover(backend.DiscoverGaming, boards)
	s.SetDiscover(backend.DiscoverMusic, tunes)
	s.SetDiscover(backend.DiscoverScience, gophers)
	s.SetGuide(DemoGuild, backend.Guide{
		Welcome: "Welcome to the lodge. Put the kettle on and say hello.", WelcomeBy: DemoFriend,
		Actions: []backend.GuideAction{
			{ChannelID: DemoGeneral, Title: "Say hello", Emoji: backend.Emoji{Name: "\U0001F44B"}, Done: true},
			{ChannelID: DemoRandom, Title: "Share something odd", Emoji: backend.Emoji{Name: "\U0001F4AC"}},
		},
		Resources: []backend.GuideResource{
			{ChannelID: DemoNews, Title: "Read the announcements", Description: "What changed, and when"},
		},
	})
	s.AddGuild(backend.Guild{ID: DemoGuild, Name: "Maple Lodge", Members: 1284, Joined: at.AddDate(-2, 0, 0), BannerURL: "demo:forest", Community: true, Guided: true, Asks: true, Onboards: true, Rules: DemoRandom, Discoverable: true, May: backend.MayAll},
		backend.Channel{ID: 1001, Name: "Text Channels", Kind: backend.KindCategory, CanManage: true, CanPermit: true},
		backend.Channel{ID: DemoGeneral, ParentID: 1001, Name: "general", Kind: backend.KindText, CanInvite: true, CanManage: true, CanPermit: true, CanPin: true, CanClear: true, Topic: "Anything goes"},
		backend.Channel{ID: DemoRandom, ParentID: 1001, Name: "random", Kind: backend.KindText, NewPins: true, CanInvite: true, CanManage: true, CanPermit: true, CanPin: true, CanClear: true},
		backend.Channel{ID: DemoBots, ParentID: 1001, Name: "tea-room", Kind: backend.KindText, Slowmode: 10 * time.Second, CanInvite: true, CanManage: true, CanPermit: true, CanPin: true, CanClear: true},
		backend.Channel{ID: 1004, Name: "Development", Kind: backend.KindCategory, CanManage: true, CanPermit: true},
		backend.Channel{ID: DemoDev, ParentID: 1004, Name: "ggui", Kind: backend.KindText, CanInvite: true, CanManage: true, CanPermit: true, CanPin: true, CanClear: true,
			Topic: "__*New questions go in a new thread!*__ The toolkit under this client.\n\nSay what you tried, and **keep answered questions**: they help the next one who asks.\n# Not a heading here, and `code` stays as written"},
		backend.Channel{ID: 1006, ParentID: 1004, Name: "announcements", Kind: backend.KindAnnouncement, CanInvite: true, CanManage: true, CanPermit: true, CanPin: true, CanClear: true},
		backend.Channel{ID: DemoReleases, ParentID: 1004, Name: "releases", Kind: backend.KindAnnouncement, ReadOnly: true},
		backend.Channel{ID: DemoForum, ParentID: 1004, Name: "ideas", Kind: backend.KindForum, CanInvite: true, CanManage: true, CanPermit: true, Topic: "One post for each idea"},
		backend.Channel{ID: 1007, Name: "Voice Channels", Kind: backend.KindCategory, CanManage: true, CanPermit: true},
		backend.Channel{ID: DemoVoice, ParentID: 1007, Name: "General", Kind: backend.KindVoice, CanInvite: true, CanManage: true, CanPermit: true},
	)
	s.AddGuild(backend.Guild{ID: DemoLongGuild, Name: "한글 서버", Members: 1, Joined: at.AddDate(-1, 0, 0)},
		backend.Channel{ID: DemoLongLounge, Name: "라운지", Kind: backend.KindText},
	)

	s.SetTalkers(DemoVoice,
		backend.Talker{User: DemoFriend, Speaking: true, Sharing: true},
		backend.Talker{User: backend.User{ID: 104, Name: "Rowan", Username: "rowan", AvatarURL: "demo:forest"}, Muted: true},
	)
	s.SetRoom(DemoVoice, backend.VoiceRoom{Since: at.Add(-29*time.Minute - 41*time.Second), May: backend.MayAll})

	s.AddDM(backend.Channel{Status: backend.StatusIdle, ID: DemoDMFriend, Name: DemoFriend.Name, Kind: backend.KindDM, Activity: "Playing Go", Doing: demoDoing, Peer: DemoFriend, IconURL: DemoFriend.AvatarURL})
	s.AddDM(backend.Channel{ID: DemoDMGroup, Kind: backend.KindGroupDM, OwnerID: DemoFriend.ID})
	s.SetGroup(DemoDMGroup, DemoFriend, DemoBot)

	t := at.Add(-26 * time.Hour)
	say := func(ch backend.ID, who backend.User, after time.Duration, text string) {
		t = t.Add(after)
		s.Seed(ch, backend.Message{Author: who, Content: text, Time: t})
	}
	say(DemoGeneral, DemoFriend, 0, "hello from marlow_k (Maple Lodge)")
	say(DemoGeneral, DemoMe, time.Minute, "hello back from juniper (Maple Lodge)")
	say(DemoGeneral, DemoMe, 20*time.Second, "this client is written in Go on ggui")
	say(DemoGeneral, DemoBot, 3*time.Hour, "Reminder: be kind to each other.")
	say(DemoGeneral, DemoFriend, 20*time.Hour, "안녕하세요! 한글도 잘 보이나요?")
	say(DemoGeneral, DemoFriend, 15*time.Second, "A longer message to see how a paragraph wraps inside the message list when the window is narrow: the quick brown fox jumps over the lazy dog, twice, and then once more for good measure.")
	say(DemoGeneral, DemoMe, 2*time.Minute, "네, 잘 보여요. https://github.com/ironpark/ggui")
	say(DemoGeneral, DemoFriend, 30*time.Second, "great\nsecond line of the same message")

	say(DemoRandom, DemoFriend, -time.Hour, "nothing to see here")
	say(DemoRandom, DemoBot, time.Minute, "a message nobody has read yet")
	s.Seed(DemoRandom, backend.Message{
		Author: DemoFriend, Time: t.Add(time.Minute), Content: "<@100> are you there?",
		Mentions:   []backend.Mention{{Kind: backend.MentionUser, ID: 100, Name: "June"}},
		MentionsMe: true,
	})
	say(DemoDMGroup, DemoBot, 0, "Welcome to the group.")
	say(DemoDMFriend, DemoFriend, time.Minute, "psst, a direct message")
	say(DemoDMFriend, DemoMe, time.Minute, "got it")
	say(DemoDev, DemoMe, 0, "ggui v0.36 is out")
	say(DemoDev, DemoFriend, time.Minute, "# Release notes\n**Bold**, *italic*, __underline__, ~~strike~~ and `inline code`.\n- a list item with a [masked link](https://example.com)\n- another, with a ||spoiler||\n  - nested\n1. numbered")
	say(DemoDev, DemoFriend, time.Minute, "> a quote\n> over two lines\nand the reply to it")
	say(DemoDev, DemoMe, 2*time.Minute, "```go\nfunc main() {\n\tfmt.Println(\"hello\")\n}\n```")
	s.Seed(DemoDev, backend.Message{
		Author: DemoFriend, Time: t.Add(time.Minute),
		Content:    "hey <@100>, see <#1002> and ask <@&7>. Released <t:1798350000:R> on <t:1798350000:D>.\n-# sent from the demo",
		Mentions:   []backend.Mention{{Kind: backend.MentionUser, ID: 100, Name: "June"}, {Kind: backend.MentionChannel, ID: 1002, Name: "general"}, {Kind: backend.MentionRole, ID: 7, Name: "maintainers"}},
		MentionsMe: true,
		Edited:     t.Add(2 * time.Minute),
	})

	t = at.Add(-200 * time.Minute)
	for i := 1; i <= 180; i++ {
		who := DemoFriend
		if i%3 == 0 {
			who = DemoMe
		}
		say(DemoLongLounge, who, time.Minute, fmt.Sprintf("메시지 %d", i))
	}
	// Files and cards. The pictures are drawn by the client itself (see
	// the demo: addresses in package app), so the demo needs no network.
	news := func(msg backend.Message) {
		t = t.Add(time.Minute)
		msg.Time = t
		s.Seed(DemoNews, msg)
	}
	news(backend.Message{Author: DemoFriend, Content: "a picture and a file", Attachments: []backend.Attachment{
		{Name: "sunset.png", URL: "https://example.com/sunset.png", ContentType: "image/png", Size: 482133,
			Picture: backend.Picture{URL: "demo:sunset", Width: 1600, Height: 900}},
		{Name: "notes.txt", URL: "demo:notes.txt", ContentType: "text/plain", Size: 1834},
	}})
	news(backend.Message{Author: DemoMe, Attachments: []backend.Attachment{
		{Name: "SPOILER_ending.png", URL: "https://example.com/ending.png", ContentType: "image/png", Size: 90211,
			Picture: backend.Picture{URL: "demo:forest", Width: 800, Height: 800}, Spoiler: true},
	}})
	s.Seed(DemoBots, backend.Message{Author: DemoFriend, Time: t.Add(-time.Minute), Poll: backend.Poll{
		Question: "Which tea for the release party?", Ends: at.Add(23 * time.Hour),
		Answers: []backend.PollAnswer{
			{ID: 1, Text: "Green", Emoji: backend.Emoji{Name: "\U0001F375"}, Votes: 3},
			{ID: 2, Text: "Black", Votes: 1},
			{ID: 3, Text: "None, coffee", Emoji: backend.Emoji{Name: "\u2615"}},
		},
	}})
	news(backend.Message{Author: DemoBot, Embeds: []backend.Embed{{
		Author: "ggui", Title: "v0.36.2", URL: "https://github.com/ironpark/ggui/releases",
		Description: "**Fixed**\n- text fields keep their caret on resize\n- `MessageScroller` follows the last row",
		Color:       0x5865f2, Footer: "Released today",
		Fields:    []backend.EmbedField{{Name: "**Downloads**", Value: "[linux](https://example.com/l), [macOS](https://example.com/m)"}},
		Thumbnail: backend.Picture{URL: "demo:ocean", Width: 256, Height: 256},
	}}})
	news(backend.Message{Author: DemoFriend, Content: "https://example.com/article", Embeds: []backend.Embed{{
		Provider: "Example News", Title: "A link with a preview", URL: "https://example.com/article",
		Description: "What a site says about itself when it is linked.",
		Image:       backend.Picture{URL: "demo:ocean", Width: 1200, Height: 630},
	}}})

	s.Seed(DemoNews, backend.Message{Author: DemoFriend, Time: t.Add(time.Minute), Content: "what do you think?", Reactions: []backend.Reaction{
		{Emoji: backend.Emoji{Name: "\U0001F44D"}, Count: 3, Me: true},
		{Emoji: backend.Emoji{Name: "\U0001F389"}, Count: 1},
		{Emoji: backend.Emoji{ID: 4001, Name: "ggui"}, Count: 12, Supers: 2, Colors: [3]string{"#3f6fd8", "#1c2a4a", "#dfe6f5"}},
	}})

	seedBots(s, func(msg backend.Message) {
		msg.Time = at.Add(-time.Hour)
		s.Seed(DemoBots, msg)
	})

	member := func(u backend.User, status backend.Status, activity string, color uint32) backend.MemberRow {
		return backend.MemberRow{Member: backend.Member{User: u, Status: status, Activity: activity, Doing: backend.Doing{Says: activity}, Color: color}}
	}
	s.SetMembers(DemoGuild, backend.MemberList{Online: 3, Total: 4, Rows: []backend.MemberRow{
		{Section: "maintainers", SectionIcon: "\U0001F331", Count: 1},
		member(DemoMe, backend.StatusOnline, "", 0x3498db),
		{Section: "Online", Count: 2},
		member(DemoBot, backend.StatusDND, "Watching the server", 0),
		{Member: backend.Member{User: DemoFriend, Status: backend.StatusIdle, Activity: "Playing Go", Doing: demoDoing, Boosting: time.Date(2025, 11, 18, 0, 0, 0, 0, time.UTC), Owner: true}},
		{Section: "Offline", Count: 1},
		member(backend.User{ID: 103, Name: "nobody", Username: "nobody"}, backend.StatusOffline, "", 0),
	}})

	// A thread the account is in, one it is not in, and a forum's posts.
	s.AddThread(DemoDev, backend.Thread{Channel: backend.Channel{ID: DemoThread, Name: "Release checklist", Joined: true, CanManage: true, CanClose: true}})
	s.AddThread(DemoDev, backend.Thread{Channel: backend.Channel{ID: 1012, Name: "Old plans"}, Archived: true})
	s.SetTags(DemoForum, backend.Tag{ID: 1, Name: "feature", Emoji: backend.Emoji{Name: "\u2728"}}, backend.Tag{ID: 2, Name: "question"})
	s.SetForumLook(DemoForum, backend.ForumLook{Reaction: backend.Emoji{Name: "\U0001f44d"}})
	s.AddThread(DemoForum, backend.Thread{Channel: backend.Channel{ID: DemoPost, Name: "Themes for the client", OwnerID: DemoFriend.ID}, Tags: []string{"feature"}})
	s.AddThread(DemoForum, backend.Thread{Channel: backend.Channel{ID: 1019, Name: "Read this before you post"}, Pinned: true, Archived: true})
	s.AddThread(DemoForum, backend.Thread{Channel: backend.Channel{ID: 1013, Name: "Does it run on a phone?"}, Tags: []string{"question"}})
	t = at.Add(-3 * time.Hour)
	say(DemoThread, DemoFriend, 0, "Things to do before the release")
	say(DemoThread, DemoMe, time.Minute, "I will take the notes")
	say(1012, DemoFriend, 0, "Plans from last year")
	say(1013, DemoBot, time.Minute, "Asking for a friend.")
	say(DemoPost, DemoFriend, time.Minute, "A light theme, and one with more contrast.")
	say(DemoPost, DemoMe, time.Minute, "Yes please")
	say(1019, DemoMe, 0, fmt.Sprintf("# The rules\nSay what you tried. Start from https://discord.com/channels/%d/%d/%d and go on.", DemoGuild, DemoGeneral, backend.IDAt(at.Add(-30*time.Hour))))
	// A message passed on from another channel.
	s.Seed(1013, backend.Message{
		Author: DemoFriend, Time: at.Add(-2 * time.Hour), Content: "this client is written in Go on ggui", Forwarded: true,
		Origin: backend.Origin{GuildID: DemoGuild, ChannelID: DemoGeneral, Time: at.Add(-30 * time.Hour)},
	})

	s.SetStickers(DemoGuild,
		backend.Sticker{ID: 701, Name: "sunset", URL: "demo:sunset"}, backend.Sticker{ID: 702, Name: "forest", URL: "demo:forest"},
		backend.Sticker{ID: 703, Name: "ocean", URL: "demo:ocean"}, backend.Sticker{ID: 704, Name: "dancing teapot", URL: "demo:teapot", Lottie: true})
	s.SetContacts(
		backend.Contact{User: DemoFriend, Relation: backend.RelationFriend, Status: backend.StatusIdle, Activity: "Playing Go", Doing: demoDoing,
			Now: backend.Activity{Kind: backend.DoingPlay, Head: "Playing", Name: "Go", App: 9701, Since: at.Add(-20 * time.Minute)}},
		backend.Contact{User: backend.User{ID: 104, Name: "Rowan", Username: "rowan.w"}, Relation: backend.RelationFriend},
		backend.Contact{User: backend.User{ID: 105, Name: "Hazel", Username: "hazel_b", AvatarURL: "demo:forest"}, Relation: backend.RelationIncoming},
		backend.Contact{User: backend.User{ID: 106, Name: "Spam Bot", Username: "spam"}, Relation: backend.RelationBlocked},
	)
	s.demoAdmin(at)
	s.SetEvents(DemoGuild,
		backend.GuildEvent{ID: 9501, Name: "Release party", Description: "Tea, and the notes of the release read aloud.",
			Start: at.Add(26 * time.Hour), Channel: DemoVoice, Interested: 3, By: DemoFriend},
		backend.GuildEvent{ID: 9502, Name: "Toolkit meetup", Description: "Bring a laptop.", Start: at.Add(5 * 24 * time.Hour),
			End: at.Add(5*24*time.Hour + 2*time.Hour), Where: "The lodge by the lake", Interested: 1, Going: true, By: DemoMe},
	)
	s.SetProfile(backend.Profile{
		User: DemoFriend, Bio: "Writes **toolkits** and drinks tea.\nhttps://example.com", Pronouns: "they/them",
		NameStyle: backend.NameStyle{Font: 8, Effect: 7, Colors: []uint32{0xff3d3d, 0xf76f00, 0xc89900, 0xff4fa3, 0x7b61ff}},
		Connections: []backend.Connection{
			{Kind: "domain", Name: "example.com", Verified: true},
			{Kind: "github", Name: "marlow-k", ID: "1", Verified: true},
			{Kind: "xbox", Name: "MarlowK", ID: "2", Verified: true},
		},
		Joined: at.Add(-90 * 24 * time.Hour), Roles: s.Roles(DemoGuild), Below: true,
		Mutual: []backend.MutualGuild{{ID: DemoGuild, Name: "Maple Lodge", IconURL: "demo:forest", Nick: "Mar"}}, MutualFriends: 1,
		Banner: "demo:forest", Status: backend.StatusIdle, Activity: "Playing Go",
		Theme:  [2]uint32{0x3ba5d9 | 1<<24, 0x8a3ffc | 1<<24},
		Badges: []backend.Badge{{Key: "1", Name: "Early Tea Drinker", IconURL: "demo:sunset"}, {Name: "Leaf Reader", IconURL: "demo:forest"}},
		Doing:  backend.Doing{Kind: backend.DoingPlay, Name: "Go", Hint: "Playing Go", Emoji: backend.Emoji{Name: "\U0001f375"}, Says: "Steeping"},
		Activities: []backend.Activity{
			{Kind: backend.DoingPlay, Head: "Playing", Name: "Go", Details: "Opening: two stars", App: 9701, Since: at.Add(-20 * time.Minute)},
			{Kind: backend.DoingListen, Head: "Listening to Spotify", Name: "Kettle Song", Details: "The Steepers, Rowan", Picture: "demo:ocean",
				Since: at.Add(-2 * time.Minute), Until: at.Add(3 * time.Minute), Link: "https://example.com/kettle"},
		},
		Friends:      []backend.User{{ID: 104, Name: "Rowan", Username: "rowan.w"}},
		FriendsSince: at.Add(-60 * 24 * time.Hour), Effect: 9801,
		Widgets: []backend.Widget{
			{Kind: backend.WidgetFavorite, Games: []backend.WidgetGame{{Game: 9701, Comment: "One more leaf, then bed.", Tags: []string{"expert", "looking_for_tips"}}}},
			{Kind: backend.WidgetPlayed, Games: []backend.WidgetGame{{Game: 9702}, {Game: 9703}, {Game: 9701}, {Game: 9704}, {Game: 9705}}},
		},
	})
	s.SetBadgeCards(DemoFriend.ID, map[string]backend.BadgeCard{
		"1": {Of: "Tea Drinking", Title: "Kettle", Says: "Since 1/8/23", Picture: "demo:sunset"},
	})
	s.SetRecent(DemoFriend.ID,
		backend.Activity{Kind: backend.DoingPlay, Name: "Night Train", App: 9705, Since: at.Add(-7 * time.Hour), Until: at.Add(-5 * time.Hour)},
		backend.Activity{Kind: backend.DoingListen, Name: "Harbor Lights", Details: "The Steepers", Picture: "demo:night", Until: at.Add(-50 * time.Hour)})
	s.SetGames(
		backend.Game{ID: 9701, Name: "Leaf & Kettle", IconURL: "demo:forest", CoverURL: "demo:forest"},
		backend.Game{ID: 9702, Name: "Lighthouse Keeper", IconURL: "demo:ocean", CoverURL: "demo:ocean"},
		backend.Game{ID: 9703, Name: "Dusk Rally", IconURL: "demo:sunset", CoverURL: "demo:sunset"},
		backend.Game{ID: 9704, Name: "Gopher Garden"},
		backend.Game{ID: 9705, Name: "Night Train", IconURL: "demo:night", CoverURL: "demo:night"},
	)
	s.SetEffect(9801, backend.ProfileEffect{Name: "Petals", StillURL: "demo:petals", Layers: []backend.EffectLayer{{URL: "demo:petals", Loop: true}}})
	s.SetServerTags(
		backend.ServerTag{Guild: DemoGuild, Name: "Maple Lodge", IconURL: "demo:forest", Text: "TEA", Badge: "demo:sunset"},
		backend.ServerTag{Guild: DemoLongGuild, Name: "\ud55c\uae00 \uc11c\ubc84", Text: "GOPH", Badge: "demo:ocean"},
	)

	did := func(ago time.Duration, e backend.AuditEntry) backend.AuditEntry {
		e.ID = backend.IDAt(at.Add(-ago))
		return e
	}
	// What stands between asterisks stands out.
	said := func(text string) []backend.AuditWord {
		var out []backend.AuditWord
		for i, part := range strings.Split(text, "*") {
			if part != "" {
				out = append(out, backend.AuditWord{Text: part, Strong: i%2 == 1})
			}
		}
		return out
	}
	s.SetAuditLog(DemoGuild,
		did(10*time.Minute, backend.AuditEntry{By: DemoMe, Action: 11, Text: said("juniper made changes to *#general*"), Changes: []backend.AuditChange{
			{Text: said("Changed the topic to *Anything goes*")}, {Text: said("Disabled slowmode")}}}),
		did(2*time.Hour, backend.AuditEntry{By: DemoFriend, Action: 25, Text: said("marlow_k updated roles for *juniper*"), Changes: []backend.AuditChange{
			{Text: said("*Added* a role"), List: []backend.AuditPart{{Text: said("tea club")}}}}}),
		did(26*time.Hour, backend.AuditEntry{By: DemoMe, Action: 22, Text: said("juniper banned *spam*"), Changes: []backend.AuditChange{{Text: said("With reason *Advertising*")}}}),
		did(27*time.Hour, backend.AuditEntry{By: DemoMe, Action: 30, Text: said("juniper created the role *tea club*"), Changes: []backend.AuditChange{
			{Text: said("With the name *tea club*")}, {Text: append(said("Set the color to *#3498DB* "), backend.AuditWord{Dot: 1<<24 | 0x3498db})}, {Text: said("Mentionable")}}}),
		did(80*time.Hour, backend.AuditEntry{Action: 143, Text: said("AutoMod blocked a message sent by *spam* in *#general*")}),
	)
	s.SetInvites(DemoGuild,
		backend.Invite{Code: "tea-for-two", Channel: "general", ChannelID: DemoGeneral, By: DemoMe, Uses: 3, MaxUses: 10, Expires: at.Add(20 * time.Hour)},
		backend.Invite{Code: "open-door", Channel: "random", ChannelID: DemoRandom, By: DemoFriend, Uses: 41})
	s.SetBans(DemoGuild, backend.Ban{User: backend.User{ID: 106, Name: "Spam Bot", Username: "spam"}, Reason: "Advertising"})

	// Something to read: two messages in a channel, one of them a
	// mention, and a direct message.
	s.Unread(DemoRandom, 2)
	s.Unread(DemoDMGroup, 1)
	return s
}
