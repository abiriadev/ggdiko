package fake

import (
	"fmt"
	"time"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// Users of the demo data.
var (
	DemoMe     = backend.User{ID: 100, Name: "June", Username: "juniper"}
	DemoFriend = backend.User{ID: 101, Name: "Marlow", Username: "marlow_k"}
	DemoBot    = backend.User{ID: 102, Name: "Clyde", Username: "clyde", Bot: true}
)

// IDs of the demo data's guilds and channels, for tests to name.
const (
	DemoGuild      backend.ID = 1000
	DemoGeneral    backend.ID = 1002
	DemoRandom     backend.ID = 1003
	DemoDev        backend.ID = 1005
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
	s.AddGuild(backend.Guild{ID: DemoGuild, Name: "Maple Lodge"},
		backend.Channel{ID: 1001, Name: "Text Channels", Kind: backend.KindCategory},
		backend.Channel{ID: DemoGeneral, ParentID: 1001, Name: "general", Kind: backend.KindText, Topic: "Anything goes"},
		backend.Channel{ID: DemoRandom, ParentID: 1001, Name: "random", Kind: backend.KindText},
		backend.Channel{ID: 1004, Name: "Development", Kind: backend.KindCategory},
		backend.Channel{ID: DemoDev, ParentID: 1004, Name: "ggui", Kind: backend.KindText, Topic: "The toolkit under this client"},
		backend.Channel{ID: 1006, ParentID: 1004, Name: "announcements", Kind: backend.KindAnnouncement},
		backend.Channel{ID: 1007, Name: "Voice Channels", Kind: backend.KindCategory},
		backend.Channel{ID: 1008, ParentID: 1007, Name: "General", Kind: backend.KindVoice},
	)
	s.AddGuild(backend.Guild{ID: DemoLongGuild, Name: "한글 서버"},
		backend.Channel{ID: DemoLongLounge, Name: "라운지", Kind: backend.KindText},
	)

	s.AddDM(backend.Channel{ID: DemoDMFriend, Name: DemoFriend.Name, Kind: backend.KindDM})
	s.AddDM(backend.Channel{ID: DemoDMGroup, Name: "Marlow, Clyde", Kind: backend.KindGroupDM})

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
	// Something to read: two messages in a channel, one of them a
	// mention, and a direct message.
	s.Unread(DemoRandom, 2)
	s.Unread(DemoDMGroup, 1)
	return s
}
