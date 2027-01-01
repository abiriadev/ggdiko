package backend

import "time"

// Thread is a thread as a list of them shows it: for a forum, a post.
type Thread struct {
	Channel Channel
	// Messages counts its messages, roughly.
	Messages int
	Archived bool
	// Pinned is true for the post a forum keeps on top.
	Pinned bool
	// Last is when something was last said in it.
	Last time.Time
	// First is the message it begins with, or with a zero ID unknown.
	First Message
	// Latest is what was last said in it, where the client has seen it,
	// and Owner who began it, where it is known.
	Latest Message
	Owner  User
	// Tags name the forum's tags it carries.
	Tags []string
	// People are some of those in it, and Members counts them all.
	People  []User
	Members int
}

// Tag is a label a forum offers for its posts.
type Tag struct {
	ID   ID
	Name string
	// Emoji is the picture before the name, if it has one.
	Emoji Emoji
	// Moderated is true for a tag only moderators may give.
	Moderated bool
}

// ForumLook is how a forum asks for its posts to be shown.
type ForumLook struct {
	// ByDate lists them as they were made rather than as they were last
	// answered, and Gallery as pictures beside each other.
	ByDate, Gallery bool
	// Reaction is what a post is to be answered with first, if anything.
	Reaction Emoji
	// NeedsTag is true where no post is made without a tag.
	NeedsTag bool
}

// ThreadAsk is which page of a channel's threads is asked for.
type ThreadAsk struct {
	// Archived asks for the closed ones in place of the others.
	Archived bool
	Offset   int
	// Name is what their names must hold, and Tags those of which they
	// must carry one, or all with AllTags.
	Name    string
	Tags    []ID
	AllTags bool
	// ByDate has the latest made first, not the latest answered.
	ByDate bool
}

// ThreadPageSize is how many threads one page holds.
const ThreadPageSize = 25

// ThreadPage is one page of a channel's threads, the latest active first.
type ThreadPage struct {
	Threads []Thread
	More    bool
}

// ThreadRef names the thread that was started from a message.
type ThreadRef struct {
	ID       ID // zero for none
	Name     string
	Messages int
	Last     time.Time // when something was last said in it, if known
	Archived bool
}

// ThreadNews is what the card of a thread tells of it.
type ThreadNews struct {
	Count    int
	Archived bool
	// Last is the last that was said, with no ID where that is not known,
	// and Time when.
	Last Message
	Time time.Time
}

// NewThread is a thread to start.
type NewThread struct {
	Name string
	// From is the message it is started from. Without one it is a post in
	// a forum, which begins with Content and carries Tags.
	From    ID
	Content string
	Tags    []ID
	// Files are attached to the message a post begins with.
	Files []Upload
}

// PlaceThreads moves the threads among sorted channels to just after the
// channels they belong to. One whose channel is not listed is left out.
func PlaceThreads(chs []Channel) []Channel {
	under := map[ID][]Channel{}
	for _, c := range chs {
		if c.Kind == KindThread {
			under[c.ParentID] = append(under[c.ParentID], c)
		}
	}
	if len(under) == 0 {
		return chs
	}
	out := make([]Channel, 0, len(chs))
	for _, c := range chs {
		if c.Kind != KindThread {
			out = append(append(out, c), under[c.ID]...)
		}
	}
	return out
}
