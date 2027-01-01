package app

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ironpark/ggui"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/backend/fake"
)

func (h *harness) open(channel backend.ID) {
	h.t.Helper()
	h.p.Do(func(u ggui.UI) { h.m.SelectChannel(u, channel) })
	h.wait("the channel", func() bool { return h.p.Read(h.m.Channel) == channel })
}

func (h *harness) listed(id backend.ID) bool {
	for _, c := range h.p.Read(h.m.Channels) {
		if c.ID == id {
			return true
		}
	}
	return false
}

func TestThreads(t *testing.T) {
	h := ready(t, desktop)
	// A thread is listed after its channel once the account is in it.
	chs := h.p.Read(h.m.Channels)
	for i, c := range chs {
		if c.ID == fake.DemoThread && chs[i-1].ID != fake.DemoDev {
			t.Errorf("the thread comes after %s", chs[i-1].Name)
		}
	}
	h.open(fake.DemoThread)
	h.see("I will take the notes")
	h.shot("thread", desktop)
	// The header has Discord's menus of a thread: one of its
	// notifications and one of the rest, and both leave it.
	h.see("Discoverable")
	h.p.Tap("More")
	h.named("Jump To Top")
	h.named("Copy Link")
	h.shot("thread-more", desktop)
	h.p.Tap("Jump To Top")
	h.p.Tap("Notification Settings")
	h.p.Tap("Leave Thread")
	h.wait("the thread to go", func() bool { return !h.listed(fake.DemoThread) })

	// One of the others is opened from the channel's list.
	h.open(fake.DemoDev)
	h.p.Tap("Threads")
	h.named("Open Old plans")
	h.shot("threads", desktop)
	h.p.Tap("Open Old plans")
	h.wait("the old thread", func() bool { return h.p.Read(h.m.Current).Name == "Old plans" })
	h.p.Tap("More")
	h.p.Tap("Join Thread")
	h.wait("joining", func() bool { return h.p.Read(h.m.Current).Joined })
	// One is found by its name, and one made that begins with a message
	// of its own.
	h.open(fake.DemoDev)
	h.p.Tap("Threads")
	h.p.Tap("Search threads")
	h.p.Text("old")
	h.wait("the others to go", func() bool { _, ok := h.p.Find("Open Release checklist"); return !ok })
	h.named("Open Old plans")
	h.p.Tap("Create Thread")
	h.p.Tap("Thread name")
	h.p.Text("Side notes")
	h.p.Tap("Starter message")
	h.p.Text("to begin with")
	h.shot("thread-new", desktop)
	h.p.Tap("Start Thread")
	h.wait("the new thread", func() bool { return h.p.Read(h.m.Current).Name == "Side notes" })
	h.see("to begin with")
}

func TestStartThread(t *testing.T) {
	h := ready(t, desktop)
	msg := h.p.Read(h.m.Messages)[0]
	h.p.Do(func(u ggui.UI) { h.m.newThreadDialog(u, msg) })
	h.named("Thread name")
	h.p.Tap("Start Thread")
	h.wait("the thread", func() bool { c := h.p.Read(h.m.Current); return c.Kind == backend.KindThread && c.Name == msg.Content })
	h.open(fake.DemoGeneral)
	h.named("Open thread " + msg.Content) // on the message it began with
	h.shot("thread-chip", desktop)
}

func TestForum(t *testing.T) {
	h := ready(t, desktop)
	h.open(fake.DemoForum)
	h.named("Open Themes for the client")
	// What the forum pins is first, though it is an old one.
	h.wait("the pinned post", func() bool {
		pinned, ok := h.p.Find("Open Read this before you post")
		other, _ := h.p.Find("Open Themes for the client")
		return ok && pinned.Rect.Origin.Y < other.Rect.Origin.Y
	})
	h.shot("forum", desktop)
	// The posts are found by a tag, and by what their titles say.
	h.p.Tap("Posts tagged feature")
	h.wait("the tagged posts", func() bool { return h.has("Open Themes for the client") && !h.has("Open Does it run on a phone?") })
	h.p.Tap("Posts tagged feature")
	h.p.Tap("Search posts")
	h.p.Text("phone")
	h.wait("the found post", func() bool { return h.has("Open Does it run on a phone?") && !h.has("Open Themes for the client") })
	h.shot("forum-search", desktop)
	for range "phone" {
		h.p.Key("backspace")
	}
	h.named("Open Themes for the client")
	// A post names its forum, begins with its title, and marks who wrote
	// it. It is opened by its card, which is gone as soon as it is.
	h.p.Tap("Open Themes for the client")
	h.see("Yes please")
	h.see("OP")
	h.shot("post", desktop)
	h.p.Do(func(u ggui.UI) { h.m.OpenThread(u, 1013) })
	h.named("Go to the forwarded message")
	h.shot("forwarded", desktop)
	// The address of a message is shown as the channel it is in.
	h.p.Do(func(u ggui.UI) { h.m.OpenThread(u, 1019) })
	h.see("The rules")
	h.shot("link-chip", desktop)
	h.p.Do(func(u ggui.UI) { h.m.OpenThread(u, 1013) })
	h.named("Go to the forwarded message")
	h.p.Tap("Go to the forwarded message")
	h.wait("the forward's channel", func() bool { return h.p.Read(h.m.Channel) == fake.DemoGeneral })
	h.open(fake.DemoForum)
	h.named("Open Themes for the client")
	if _, ok := h.p.Find("Message"); ok {
		t.Error("a forum has a composer")
	}
	// What is looked for becomes the title of a post, which is written in
	// the field that looks for them. Leaving it does not lose it.
	h.p.Tap("Search posts")
	h.p.Text("Stickers")
	h.see("No matching posts")
	h.p.Tap("New Post")
	h.see("Post Guidelines")
	h.named("Tag feature")
	h.p.Tap("Tag feature")
	h.p.Tap("Post")
	h.p.Text("all of them")
	h.shot("new-post", desktop)
	h.p.Tap("Close the post")
	h.named("Search posts")
	h.p.Tap("New Post")
	h.p.Tap("Send post")
	h.see("all of them")
	if c := h.p.Read(h.m.Current); c.Name != "Stickers" || c.ParentID != fake.DemoForum {
		t.Errorf("shown = %+v", c)
	}
}

func TestThreadPages(t *testing.T) {
	h := ready(t, desktop)
	for range 30 {
		h.s.AddThread(fake.DemoRandom, backend.Thread{Channel: backend.Channel{Name: "active"}, Last: demoNow})
		h.s.AddThread(fake.DemoRandom, backend.Thread{Channel: backend.Channel{Name: "old"}, Last: demoNow, Archived: true})
	}
	list := ggui.State(ThreadList{})
	for _, want := range []int{25, 55, 60} { // the last active page brings the first archived one
		h.p.Do(func(u ggui.UI) { h.m.nextThreads(u, fake.DemoRandom, list) })
		h.wait("a page", func() bool { l := h.p.Read(list); return !l.Loading && len(l.Threads) == want })
	}
	seen := map[backend.ID]bool{}
	for _, th := range h.p.Read(list).Threads {
		seen[th.Channel.ID] = true
	}
	if len(seen) != 60 || !h.p.Read(list).done {
		t.Errorf("%d different threads, done %v", len(seen), h.p.Read(list).done)
	}
}

func TestFollow(t *testing.T) {
	h := ready(t, desktop)
	h.open(fake.DemoReleases)
	// Where the account may not write, the way to follow stands in the
	// composer's place.
	h.see("Follow to get this channel's updates in your own server.")
	if _, ok := h.p.Find("Message"); ok {
		t.Error("a channel that cannot be written in has a composer")
	}
	h.shot("follow-bar", desktop)
	h.p.Tap("Follow")
	h.named("Into #general")
	h.shot("follow", desktop)
	h.p.Tap("Into #general")
	h.p.Tap("Follow the channel")
	h.wait("the channel to be followed", func() bool { return h.s.Followed(fake.DemoReleases) == fake.DemoGeneral })
}

// TestThreadMenu checks what the menu of a thread in the list does, for one
// who manages it.
func TestThreadMenu(t *testing.T) {
	h := ready(t, desktop)
	menu := func() {
		t.Helper()
		h.p.Frame()
		n, ok := h.p.Find("Release checklist")
		if !ok {
			t.Fatal("no thread in the list")
		}
		h.p.ClickButton(n.Rect.Center(), ggui.MouseButtonRight)
		h.p.Frame()
	}
	menu()
	h.shot("thread-row-menu", desktop)
	h.named("Leave Thread")
	h.p.Tap("Lock Thread")
	h.wait("the lock", func() bool {
		return slices.ContainsFunc(h.p.Read(h.m.Channels), func(c backend.Channel) bool { return c.ID == fake.DemoThread && c.Locked })
	})
	menu()
	h.named("Unlock Thread")
	h.p.Tap("Close Thread")
	h.wait("the thread to go", func() bool { return !h.listed(fake.DemoThread) })
}

func TestThreadSettings(t *testing.T) {
	h := ready(t, desktop)
	now := func() backend.Channel { h.p.Frame(); return h.p.Read(h.m.Current) }
	h.open(fake.DemoThread)
	h.wait("the thread", func() bool { return now().ID == fake.DemoThread })

	// The bell has the levels and what mutes, for a while or for good.
	h.p.Tap("Notification Settings")
	h.shot("thread-bell", desktop)
	h.p.Tap("Only @mentions")
	h.wait("mentions alone", func() bool { return now().Notify == backend.NotifyMentions })
	h.p.Key("Escape")
	h.p.Tap("More")
	h.p.Tap("Mute Thread")
	h.p.Tap("For 1 Hour")
	h.wait("the thread muted", func() bool {
		left := time.Until(now().MutedUntil)
		return now().Muted && left > 59*time.Minute && left <= time.Hour
	})
	h.p.Tap("More")
	h.named("Unmute Thread")
	h.shot("thread-muted", desktop)
	h.p.Tap("Unmute Thread")
	h.wait("the thread heard", func() bool { return !now().Muted })

	// Its settings are a name, how often one may write and how long it
	// stays in the list.
	h.p.Tap("More")
	h.p.Tap("Edit Thread")
	h.named("Hide After Inactivity")
	h.shot("thread-edit", desktop)
	h.p.Tap("Thread Name")
	h.p.Text(" two")
	h.p.Tap("Save")
	h.wait("the new name", func() bool { return strings.HasSuffix(now().Name, " two") })

	// One who is not in it is told of nothing and has nothing to mute.
	h.p.Tap("More")
	h.p.Tap("Leave Thread")
	h.open(fake.DemoDev)
	h.p.Tap("Threads")
	h.p.Tap("Open Old plans")
	h.wait("the old thread", func() bool { return now().Name == "Old plans" })
	if got := h.m.threadTold(now()); got != backend.NotifyNothing {
		t.Errorf("told of %v", got)
	}
	h.p.Tap("Notification Settings")
	h.shot("thread-bell-out", desktop)
	h.p.Tap("All Messages")
	h.wait("in it, and told of all", func() bool { return now().Joined && now().Notify == backend.NotifyAll })
}

// A forum's posts are listed as it asks for them until the reader chooses
// another way, and the ways are Discord's.
func TestForumViews(t *testing.T) {
	h := ready(t, desktop)
	h.s.SetForumLook(fake.DemoForum, backend.ForumLook{ByDate: true})
	h.open(fake.DemoForum)
	h.named("Open Themes for the client")
	first := func(a, b string) func() bool {
		return func() bool {
			one, ok := h.p.Find("Open " + a)
			two, there := h.p.Find("Open " + b)
			return ok && there && (one.Rect.Origin.Y < two.Rect.Origin.Y || one.Rect.Origin.X < two.Rect.Origin.X)
		}
	}
	h.wait("the latest made first", first("Does it run on a phone?", "Themes for the client"))
	h.p.Tap("Sort & View")
	h.p.Tap("Gallery")
	h.wait("the gallery", func() bool {
		post, ok := h.p.Find("Open Read this before you post")
		return ok && post.Rect.Size.H > 250
	})
	h.p.Key("escape")
	h.shot("forum-gallery", desktop)
	h.p.Tap("Sort & View")
	h.see("Match All")
	h.p.Tap("Reset to default")
	h.wait("the list", func() bool {
		post, ok := h.p.Find("Open Read this before you post")
		return ok && post.Rect.Size.H < 250
	})
	// Two tags are of no post at once.
	h.p.Tap("Posts tagged feature")
	h.p.Tap("Posts tagged question")
	h.named("Open Themes for the client")
	h.named("Open Does it run on a phone?")
	h.p.Tap("Sort & View")
	h.p.Tap("Match All")
	h.see("There are no posts with these tags yet!")
	h.p.Key("escape")
	h.shot("forum-none", desktop)
	h.p.Tap("See all tags")
	h.see("Select Tags")
	h.shot("forum-tags", desktop)
	h.p.Tap("Clear all")
	h.named("Open Themes for the client")
}
