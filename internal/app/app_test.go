package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"github.com/ironpark/ggui/platform"
	"image"
	"image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ggstaxx/ggfx"
	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/dev/uitest"
	"github.com/ironpark/ggui/fonts/gofont"
	"github.com/ironpark/ggui/ui/chat"
	"github.com/ironpark/keychain"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/backend/fake"
)

func TestMain(m *testing.M) {
	// The pictures of services are Discord's: the tests draw their own.
	connectionArtBase = "demo:"
	// Nothing is asked of Discord, or of any host but this one.
	net := http.DefaultTransport
	imageClient.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		if r.URL.Hostname() != "127.0.0.1" {
			return nil, fmt.Errorf("a test asked for %s", r.URL)
		}
		return net.RoundTrip(r)
	})
	// Times look the same wherever the tests run.
	placeHour24 = false
	uitest.Main(m)
}

// demoNow is the moment the tests' demo data ends at.
var demoNow = time.Date(2026, 12, 27, 15, 30, 0, 0, time.Local)

// memTokens is a TokenStore held in memory.
type memTokens struct {
	mu sync.Mutex
	m  map[string]string
}

func (t *memTokens) Get(_ context.Context, key string) (string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	v, ok := t.m[key]
	if !ok {
		return "", keychain.ErrNotFound
	}
	return v, nil
}

func (t *memTokens) Set(_ context.Context, key, value string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.m == nil {
		t.m = map[string]string{}
	}
	t.m[key] = value
	return nil
}

func (t *memTokens) Delete(_ context.Context, key string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.m, key)
	return nil
}

// harness is a client under test: the probe, its model and the session
// behind it.
type harness struct {
	t      *testing.T
	p      probe
	m      *Model
	s      *fake.Session
	tokens *memTokens
	prefs  string
	// others are more accounts, by token.
	others map[string]*fake.Session
}

// probe is ggui's probe, which waits for what it is to tap: a menu's entry
// is there a frame or more after its button was tapped, and under load
// more.
type probe struct {
	*ggui.Probe
	t *testing.T
}

func (p probe) Tap(name string) {
	p.t.Helper()
	p.WaitFor(func() bool { _, ok := p.Find(name); return ok }, 5*time.Second)
	p.Probe.Tap(name)
}

const goodToken = "good-token"

// start mounts the client over the demo session. With a stored token it
// signs in by itself; without, it stops at the login screen.
func start(t *testing.T, stored string, size ggui.Size) *harness {
	t.Helper()
	return startWith(t, stored, "", size)
}

func (h *harness) connect(ctx context.Context, token string) (backend.Session, error) {
	if s, ok := h.others[token]; ok {
		return fake.Connector(s, token)(ctx, token)
	}
	return fake.Connector(h.s, goodToken)(ctx, token)
}

// startWith is start with the settings kept in a file.
func startWith(t *testing.T, stored, prefs string, size ggui.Size) *harness {
	t.Helper()
	h := &harness{t: t, s: fake.Demo(demoNow), tokens: &memTokens{}, prefs: prefs}
	h.s.SetClock(func() time.Time { return demoNow })
	if stored != "" {
		h.tokens.Set(context.Background(), tokenKey, stored)
	}
	// A probe draws in Go Regular alone; the Go family gives the pictures
	// their bold, italic and monospaced text.
	gofont.Enable()
	gofont.EnableItalic()
	h.p = probe{t: t, Probe: ggui.ProbeBuilder(func() ggui.Widget {
		return ggui.Provide(ggui.ReducedMotionKey, true, Mount(h.connect, h.tokens, h.prefs, func(m *Model) {
			h.m = m
			m.Now = func() time.Time { return demoNow }
			if h.prefs == "" {
				// The tests send with the button, which is a choice to make
				// in the client; where the settings are kept in a file, they
				// are left as they come.
				ggui.RunAction(func(u ggui.UI) {
					s := u.Peek(m.Shape)
					s.SendButton = true
					u.Set(m.Shape, s)
				})
			}
		}))
	}, size)}
	t.Cleanup(h.p.Close)
	h.waitPhase(func(p Phase) bool { return p != PhaseStarting && p != PhaseConnecting })
	return h
}

func (h *harness) waitPhase(ok func(Phase) bool) {
	h.t.Helper()
	h.wait("phase", func() bool { return ok(h.p.Read(h.m.Phase)) })
}

func (h *harness) wait(what string, cond func() bool) {
	h.t.Helper()
	if !h.p.WaitFor(cond, 5*time.Second) {
		h.t.Fatalf("timed out waiting for %s", what)
	}
}

// ready is a client signed in and showing its first channel's messages.
func ready(t *testing.T, size ggui.Size) *harness {
	t.Helper()
	h := start(t, goodToken, size)
	if got := h.p.Read(h.m.Phase); got != PhaseReady {
		t.Fatalf("phase = %v, want ready", got)
	}
	h.wait("messages", func() bool { return len(h.p.Read(h.m.Messages)) > 0 })
	return h
}

// shot gives the window a size and writes a picture of the client to
// GGDIKO_RENDER_DIR, if set. The size stays for what follows, with a picture
// or without, so that a test goes the same way in both.
func (h *harness) shot(name string, size ggui.Size) {
	h.t.Helper()
	dir := os.Getenv("GGDIKO_RENDER_DIR")
	if dir == "" {
		h.p.Frame()
		h.p.Resize(size)
		h.p.Frame()
		return
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		h.t.Fatal(err)
	}
	f, err := os.Create(filepath.Join(dir, name+".png"))
	if err != nil {
		h.t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, h.picture(size)); err != nil {
		h.t.Fatal(err)
	}
}

// picture is what the window shows at a size.
func (h *harness) picture(size ggui.Size) *image.RGBA {
	h.p.Frame()
	// The window clears to the background ggui finds in the tree; a bare
	// probe has none. Asked of ggui rather than of the theme, so that a
	// picture shows what the window does.
	img := ggfx.NewImage(int(size.W), int(size.H))
	defer img.Deallocate()
	img.Fill(h.p.SurfaceEnv().Background())
	h.p.Resize(size)
	h.p.Draw(img)
	out := image.NewRGBA(img.Bounds())
	img.ReadPixels(out.Pix)
	return out
}

var desktop = ggui.Sz(1100, 720)

// roomy has room for what a narrower window leaves out: the profile beside
// a direct message, and the buttons of GIFs and stickers.
var roomy = ggui.Sz(1280, 720)

func TestLoginThenClient(t *testing.T) {
	h := start(t, "", desktop)
	if got := h.p.Read(h.m.Phase); got != PhaseLogin {
		t.Fatalf("phase = %v, want login", got)
	}
	h.shot("login", ggui.Sz(1280, 713))

	h.p.Set(h.m.TokenDraft, "wrong")
	h.p.Tap("Log In")
	h.wait("refusal", func() bool { return h.p.Read(h.m.LoginErr) != "" })
	if got := h.p.Read(h.m.Phase); got != PhaseLogin {
		t.Fatalf("phase after a refused token = %v, want login", got)
	}
	h.shot("login-refused", desktop)

	h.p.Set(h.m.TokenDraft, "  \""+goodToken+"\"\n")
	h.p.Tap("Log In")
	h.waitPhase(func(p Phase) bool { return p == PhaseReady })
	if got, _ := h.tokens.Get(context.Background(), accountKey+fake.DemoMe.ID.String()); got != goodToken {
		t.Fatalf("stored token = %q, want %q", got, goodToken)
	}
	h.wait("messages", func() bool { return len(h.p.Read(h.m.Messages)) > 0 })
	h.shot("client", desktop)
}

// TestLostConnection loses the connection: the client stays for a while,
// then the loading screen covers it, and it is back as it was.
func TestLostConnection(t *testing.T) {
	was, wasSlow := lostAfter, slowAfter
	t.Cleanup(func() { lostAfter, slowAfter = was, wasSlow })
	lostAfter, slowAfter = 100*time.Millisecond, 100*time.Millisecond
	h := ready(t, desktop)
	h.p.Do(func(u ggui.UI) { u.Set(h.m.Draft, "half a thought") })
	h.s.SetConn(backend.Reconnecting)
	h.see("Did you know")
	h.see("Connection problems?")
	h.shot("loading", ggui.Sz(1280, 713))
	h.s.SetConn(backend.Connected)
	h.gone("Did you know")
	if got := h.p.Read(h.m.Draft); got != "half a thought" {
		t.Errorf("the draft is %q", got)
	}
	// A short loss covers nothing.
	lostAfter = time.Hour
	h.s.SetConn(backend.Reconnecting)
	h.p.Settle(200 * time.Millisecond)
	h.gone("Did you know")
}

func TestStoredTokenSignsIn(t *testing.T) {
	h := ready(t, desktop)
	if got := h.p.Read(h.m.Guild); got != fake.DemoGuild {
		t.Fatalf("guild = %v, want the first", got)
	}
	if got := h.p.Read(h.m.Channel); got != fake.DemoGeneral {
		t.Fatalf("channel = %v, want the first text channel", got)
	}
	if n := len(h.p.Read(h.m.Messages)); n != 8 {
		t.Fatalf("messages = %d, want 8", n)
	}
	if !h.p.Read(h.m.History).AtStart {
		t.Fatal("a short channel is not at its start")
	}
}

func TestBadStoredTokenIsForgotten(t *testing.T) {
	h := start(t, "stale", desktop)
	if got := h.p.Read(h.m.Phase); got != PhaseLogin {
		t.Fatalf("phase = %v, want login", got)
	}
	if _, err := h.tokens.Get(context.Background(), tokenKey); err == nil {
		t.Fatal("a refused token is still stored")
	}
}

func TestSelectChannelAndGuild(t *testing.T) {
	h := ready(t, desktop)
	h.p.Tap("random")
	h.wait("random's messages", func() bool {
		msgs := h.p.Read(h.m.Messages)
		return h.p.Read(h.m.Channel) == fake.DemoRandom && len(msgs) == 3
	})

	h.p.Tap("한글 서버")
	h.wait("the other guild", func() bool {
		return h.p.Read(h.m.Channel) == fake.DemoLongLounge && len(h.p.Read(h.m.Messages)) == pageSize
	})
	h.shot("long-channel", desktop)

	// Coming back shows the channel last shown there.
	h.p.Tap("Maple Lodge")
	h.wait("the first guild again", func() bool { return h.p.Read(h.m.Channel) == fake.DemoRandom })

	// A category is listed but not opened.
	h.p.Do(func(u ggui.UI) { h.m.SelectChannel(u, 1007) })
	h.p.Frame()
	if got := h.p.Read(h.m.Channel); got != fake.DemoRandom {
		t.Fatalf("channel after choosing a category = %v", got)
	}
}

func TestSendAndReceive(t *testing.T) {
	h := ready(t, desktop)
	before := len(h.p.Read(h.m.Messages))

	h.p.Set(h.m.Draft, "  hello there  ")
	h.p.Tap("Send")
	h.wait("the sent message", func() bool { return len(h.p.Read(h.m.Messages)) == before+1 })
	msgs := h.p.Read(h.m.Messages)
	if last := msgs[len(msgs)-1]; last.Content != "hello there" || last.Author.ID != fake.DemoMe.ID {
		t.Fatalf("last message = %+v", last)
	}
	if got := h.p.Read(h.m.Draft); got != "" {
		t.Fatalf("draft after sending = %q", got)
	}

	got := h.s.Receive(fake.DemoGeneral, backend.Message{Author: fake.DemoFriend, Content: "and hello to you"})
	h.wait("the received message", func() bool { return len(h.p.Read(h.m.Messages)) == before+2 })

	h.s.Edited(fake.DemoGeneral, got.ID, "edited")
	h.wait("the edit", func() bool {
		msgs := h.p.Read(h.m.Messages)
		return msgs[len(msgs)-1].Content == "edited"
	})
	h.shot("after-send", desktop)

	h.s.Deleted(fake.DemoGeneral, got.ID)
	h.wait("the deletion", func() bool { return len(h.p.Read(h.m.Messages)) == before+1 })

	// A message for a channel that is not shown, and not loaded, changes
	// nothing here.
	h.s.Receive(fake.DemoDev, backend.Message{Author: fake.DemoFriend, Content: "elsewhere"})
	h.p.Frame()
	if n := len(h.p.Read(h.m.Messages)); n != before+1 {
		t.Fatalf("messages = %d after a message elsewhere, want %d", n, before+1)
	}
}

// The message field has the keys as a channel opens, as in Discord, and a
// letter typed while a button has them goes to it. A category's menu folds
// it, and all of them.
func TestFocusAndCategoryMenu(t *testing.T) {
	h := ready(t, desktop)
	h.open(fake.DemoDev)
	h.p.Text("a")
	h.wait("typing into the opened channel", func() bool { return h.p.Read(h.m.Draft) == "a" })
	h.open(fake.DemoRandom)
	h.p.Text("b")
	h.wait("typing into the next channel", func() bool { return strings.HasSuffix(h.p.Read(h.m.Draft), "b") })
	h.p.Set(h.m.Draft, "")

	// A button takes the keys when tapped; a letter then goes to the field.
	h.p.Tap("Member List")
	h.p.Key("h")
	h.wait("the letter in the field", func() bool { return h.p.Read(h.m.Draft) == "h" })
	h.p.Frame()
	h.p.Text("i")
	h.wait("the field to have the keys again", func() bool { return h.p.Read(h.m.Draft) == "hi" })
	// So do a mark typed with Shift and what is pasted.
	h.p.Tap("Member List")
	h.p.Key("shift+1")
	h.wait("the mark in the field", func() bool { return h.p.Read(h.m.Draft) == "hi!" })
	held := clipboardFiles
	clipboardFiles = func() []string { return nil }
	t.Cleanup(func() { clipboardFiles = held })
	clip := &platform.MemoryClipboard{}
	clip.Write(" there")
	h.p.SetClipboard(clip)
	h.p.Tap("Member List")
	h.p.Key("cmd+v")
	h.wait("the pasted words in the field", func() bool { return h.p.Read(h.m.Draft) == "hi! there" })
	h.p.Set(h.m.Draft, "")

	var category backend.Channel
	for _, c := range h.p.Read(h.m.Channels) {
		if c.Kind == backend.KindCategory {
			category = c
			break
		}
	}
	entries := h.m.categoryEntries(category)
	if len(entries) < 6 {
		t.Fatalf("the category's menu has %d entries", len(entries))
	}
	h.p.Do(func(u ggui.UI) { h.m.FoldAll(u) })
	if !h.p.Read(h.m.Folded)[category.ID] {
		t.Fatalf("%s is not folded by folding all", category.Name)
	}
	h.p.Do(func(u ggui.UI) { h.m.ToggleCategory(u, category.ID) })
}

func TestSendFailureKeepsDraft(t *testing.T) {
	h := ready(t, desktop)
	h.s.SendErr = errors.New("no permission")
	h.p.Set(h.m.Draft, "lost?")
	h.p.Tap("Send")
	h.wait("the error", func() bool { return h.p.Read(h.m.SendErr) != "" })
	if got := h.p.Read(h.m.Draft); got != "lost?" {
		t.Fatalf("draft after a failed send = %q", got)
	}
	h.shot("send-failed", desktop)
}

func TestEnterSends(t *testing.T) {
	h := ready(t, desktop)
	before := len(h.p.Read(h.m.Messages))
	h.p.Tap("Message")
	h.p.Text("typed")
	h.p.Key("shift+enter")
	h.p.Text("second line")
	h.p.Key("enter")
	h.wait("the sent message", func() bool { return len(h.p.Read(h.m.Messages)) == before+1 })
	msgs := h.p.Read(h.m.Messages)
	if got := msgs[len(msgs)-1].Content; got != "typed\nsecond line" {
		t.Fatalf("sent %q", got)
	}
}

// A bar over messages of long ago goes back to the latest.
func TestJumpToPresent(t *testing.T) {
	h := ready(t, desktop)
	h.p.Tap("\ud55c\uae00 \uc11c\ubc84")
	h.wait("the long channel", func() bool {
		return h.p.Read(h.m.Channel) == fake.DemoLongLounge && len(h.p.Read(h.m.Messages)) == pageSize
	})
	if _, ok := h.p.Find("Jump To Present"); ok {
		t.Fatal("the bar is there at the latest message")
	}
	h.p.Do(h.m.LoadOlder)
	h.wait("the second page", func() bool { return len(h.p.Read(h.m.Messages)) >= 2*pageSize })
	h.p.Do(h.m.LoadOlder)
	h.wait("the third page", func() bool { return len(h.p.Read(h.m.Messages)) > 2*pageSize+pageSize/2 })
	h.p.Do(func(u ggui.UI) { h.m.JumpTo(u, u.Peek(h.m.Messages)[0].ID) })
	h.named("Jump To Present")
	h.shot("older", desktop)
	h.p.Tap("Jump To Present")
	h.wait("the bar to go", func() bool { _, ok := h.p.Find("Jump To Present"); return !ok })
	// So does Escape, which has the channel read too.
	h.p.Do(func(u ggui.UI) { h.m.JumpTo(u, u.Peek(h.m.Messages)[0].ID) })
	h.named("Jump To Present")
	h.p.Tap("Message")
	h.p.Key("escape")
	h.wait("the bar to go", func() bool { _, ok := h.p.Find("Jump To Present"); return !ok })
}

func TestLoadOlder(t *testing.T) {
	h := ready(t, desktop)
	h.p.Tap("한글 서버")
	h.wait("the long channel", func() bool {
		return h.p.Read(h.m.Channel) == fake.DemoLongLounge && len(h.p.Read(h.m.Messages)) == pageSize
	})
	if h.p.Read(h.m.History).AtStart {
		t.Fatal("at the start after one page of a long channel")
	}
	h.p.Do(h.m.LoadOlder)
	h.wait("the second page", func() bool { return len(h.p.Read(h.m.Messages)) == 2*pageSize })
	msgs := h.p.Read(h.m.Messages)
	for i := 1; i < len(msgs); i++ {
		if msgs[i-1].ID >= msgs[i].ID {
			t.Fatalf("messages out of order at %d", i)
		}
	}
	h.p.Do(h.m.LoadOlder)
	h.wait("the third page", func() bool { return len(h.p.Read(h.m.Messages)) == 3*pageSize })
	h.p.Do(h.m.LoadOlder)
	h.wait("the last page", func() bool { return len(h.p.Read(h.m.Messages)) == 180 })
	if !h.p.Read(h.m.History).AtStart {
		t.Fatal("not at the start with every message loaded")
	}
}

func TestLogout(t *testing.T) {
	h := ready(t, desktop)
	h.p.Tap("Account")
	h.named("Switch Account")
	h.p.Tap("Switch Account")
	h.p.Tap("Sign Out")
	h.waitPhase(func(p Phase) bool { return p == PhaseLogin })
	h.wait("the token to go", func() bool {
		_, err := h.tokens.Get(context.Background(), accountKey+fake.DemoMe.ID.String())
		return err != nil
	})
	if n := len(h.p.Read(h.m.Guilds)); n != 0 {
		t.Fatalf("guilds after signing out = %d", n)
	}
}

// Scrolling up to the first loaded message brings the page before it, and
// only that one: the list keeps its place rather than staying at its start,
// where it would ask for page after page.
func TestScrollingUpLoadsHistory(t *testing.T) {
	h := ready(t, desktop)
	h.p.Tap("한글 서버")
	h.wait("the long channel", func() bool {
		return h.p.Read(h.m.Channel) == fake.DemoLongLounge && len(h.p.Read(h.m.Messages)) == pageSize
	})
	h.p.Frame()
	list, ok := h.p.Find("Messages")
	if !ok {
		t.Fatal("no message list")
	}
	// Wheel up until the list is at its start.
	for i := 0; i < 400 && len(h.p.Read(h.m.Messages)) == pageSize; i++ {
		h.p.Scroll(list.Rect.Center(), ggui.Pt(0, 3))
	}
	h.wait("the second page", func() bool { return len(h.p.Read(h.m.Messages)) == 2*pageSize })
	h.p.Frame()
	h.p.Frame()
	// One page came, not all of them: the list did not stay at its start.
	time.Sleep(50 * time.Millisecond)
	h.p.Frame()
	if n := len(h.p.Read(h.m.Messages)); n != 2*pageSize {
		t.Fatalf("messages = %d after one scroll to the start, want %d", n, 2*pageSize)
	}
	h.shot("history-loaded", desktop)

	// In the shapes that stand in for older messages, the first loaded one
	// stays where it is as those come.
	first := h.p.Read(h.m.Messages)[0].ID
	h.p.Do(func(ggui.UI) {
		h.m.transcript.ScrollToMessage(first.String(), chat.ScrollAlignEnd)
	})
	h.p.Frame()
	at := h.m.transcript.Save()
	if at.MessageID != olderID {
		t.Fatalf("at the top of the view is %q, not the shapes", at.MessageID)
	}
	h.shot("history-shapes", desktop)
	h.wait("the next page", func() bool { return h.p.Read(h.m.Messages)[0].ID < first })
	h.p.Frame()
	h.p.Frame()
	h.shot("history-followed", desktop)
	now := h.m.transcript.Save()
	h.m.transcript.ScrollToMessage(first.String(), chat.ScrollAlignStart)
	h.p.Advance(time.Second)
	if now.MessageID == olderID || now.Following {
		t.Fatalf("after the page came the view is at %+v", now)
	}
}

func TestDirectMessages(t *testing.T) {
	h := ready(t, desktop)
	h.p.Tap("Direct Messages")
	// The conversation with the latest message is first, and shown.
	h.wait("the direct messages", func() bool {
		return h.p.Read(h.m.Guild) == backend.Home && h.p.Read(h.m.Channel) == fake.DemoDMFriend && len(h.p.Read(h.m.Messages)) == 2
	})
	h.shot("direct-messages", desktop)

	h.p.Set(h.m.Draft, "a reply")
	h.p.Tap("Send")
	h.wait("the reply", func() bool { return len(h.p.Read(h.m.Messages)) == 3 })

	// A message in the other conversation moves it to the top.
	h.s.Receive(fake.DemoDMGroup, backend.Message{Author: fake.DemoFriend, Content: "anyone here?"})
	h.wait("the group to move up", func() bool {
		chs := h.p.Read(h.m.Channels)
		return len(chs) == 2 && chs[0].ID == fake.DemoDMGroup
	})
	if got := h.p.Read(h.m.Channel); got != fake.DemoDMFriend {
		t.Fatalf("shown conversation changed to %v", got)
	}

	h.p.Tap("Marlow, Clyde")
	h.wait("the group", func() bool {
		return h.p.Read(h.m.Channel) == fake.DemoDMGroup && len(h.p.Read(h.m.Messages)) == 2
	})

	// Back in a server, then home again: the conversation last shown.
	h.p.Tap("Maple Lodge")
	h.wait("the server", func() bool { return h.p.Read(h.m.Guild) == fake.DemoGuild })
	h.p.Tap("Direct Messages")
	h.wait("home", func() bool { return h.p.Read(h.m.Channel) == fake.DemoDMGroup })
}

func TestFormattedMessages(t *testing.T) {
	h := ready(t, desktop)
	h.p.Tap("ggui")
	h.wait("the channel", func() bool {
		return h.p.Read(h.m.Channel) == fake.DemoDev && len(h.p.Read(h.m.Messages)) == 5
	})
	h.shot("formatted", desktop)

	// A tap on a spoiler shows it.
	spoiler, ok := h.p.Find("Spoiler")
	if !ok {
		t.Fatal("no spoiler to tap")
	}
	h.p.Click(spoiler.Center())
	h.p.Frame()
	if _, still := h.p.Find("Spoiler"); still {
		t.Fatal("the spoiler is still hidden after a tap")
	}
	h.shot("formatted-revealed", desktop)
}

func TestUnreadMarks(t *testing.T) {
	h := ready(t, desktop)
	channel := func(id backend.ID) backend.Channel {
		for _, c := range h.p.Read(h.m.Channels) {
			if c.ID == id {
				return c
			}
		}
		t.Fatalf("channel %v is not listed", id)
		return backend.Channel{}
	}
	guild := func(id backend.ID) backend.Guild {
		for _, g := range h.p.Read(h.m.Guilds) {
			if g.ID == id {
				return g
			}
		}
		t.Fatalf("guild %v is not listed", id)
		return backend.Guild{}
	}

	// The demo opens with two unread messages in #random, one a mention,
	// and an unread direct message.
	if c := channel(fake.DemoRandom); !c.Unread || c.Mentions != 1 {
		t.Fatalf("#random = unread %v, %d mentions; want unread with one", c.Unread, c.Mentions)
	}
	if g := guild(fake.DemoGuild); !g.Unread || g.Mentions != 1 {
		t.Fatalf("the server = unread %v, %d mentions; want unread with one", g.Unread, g.Mentions)
	}
	// A friend request counts with the unread direct messages.
	if n := h.p.Read(h.m.HomeUnread); n != 2 {
		t.Fatalf("unread direct messages and requests = %d, want 2", n)
	}
	h.shot("unread", desktop)

	// Showing a channel reads it.
	h.p.Tap("random")
	h.wait("#random to be read", func() bool {
		return !channel(fake.DemoRandom).Unread && !guild(fake.DemoGuild).Unread
	})
	if got := h.s.ReadUpTo(fake.DemoRandom); got == 0 {
		t.Fatal("the session was not told the channel is read")
	}
	// What was unread begins under a line that says so.
	h.see("NEW")
	h.shot("new-line", desktop)

	// A message elsewhere marks its channel and server; one in the shown
	// channel is read as it arrives.
	h.s.Receive(fake.DemoGeneral, backend.Message{Author: fake.DemoFriend, Content: "over here"})
	h.wait("#general to be unread", func() bool { return channel(fake.DemoGeneral).Unread })
	if c := channel(fake.DemoGeneral); c.Mentions != 0 {
		t.Fatalf("#general has %d mentions, want none", c.Mentions)
	}
	h.s.Receive(fake.DemoRandom, backend.Message{Author: fake.DemoFriend, Content: "and here", MentionsMe: true})
	h.wait("the new message", func() bool {
		msgs := h.p.Read(h.m.Messages)
		return len(msgs) > 0 && msgs[len(msgs)-1].Content == "and here"
	})
	h.wait("#random to stay read", func() bool { return !channel(fake.DemoRandom).Unread })

	// A direct message counts on the home button until it is opened.
	h.s.Receive(fake.DemoDMFriend, backend.Message{Author: fake.DemoFriend, Content: "psst"})
	h.wait("two unread direct messages", func() bool { return h.p.Read(h.m.HomeUnread) == 3 })
	h.p.Tap("Direct Messages")
	h.wait("the newest conversation to be read", func() bool { return h.p.Read(h.m.HomeUnread) == 2 })
	h.shot("unread-home", desktop)
}

func TestReply(t *testing.T) {
	h := ready(t, desktop)
	msgs := h.p.Read(h.m.Messages)
	target := msgs[0] // from Marlow
	h.p.Do(func(u ggui.UI) { h.m.StartReply(u, target) })
	h.p.Frame()
	if _, ok := h.p.Find("Cancel reply"); !ok {
		t.Fatal("the composer does not say it is a reply")
	}
	h.shot("replying", desktop)

	h.p.Set(h.m.Draft, "an answer")
	h.p.Tap("Send")
	h.wait("the answer", func() bool {
		msgs := h.p.Read(h.m.Messages)
		last := msgs[len(msgs)-1]
		return last.Content == "an answer" && last.Reply.ID == target.ID && last.Reply.Content == target.Content
	})
	if h.p.Read(h.m.Replying).ID.Valid() {
		t.Fatal("still replying after the answer was sent")
	}
	h.shot("replied", desktop)

	// Cancelled, the next message answers nothing.
	h.p.Do(func(u ggui.UI) { h.m.StartReply(u, target) })
	h.p.Frame()
	h.p.Tap("Cancel reply")
	h.p.Set(h.m.Draft, "a plain one")
	h.p.Tap("Send")
	h.wait("the plain message", func() bool {
		msgs := h.p.Read(h.m.Messages)
		last := msgs[len(msgs)-1]
		return last.Content == "a plain one" && !last.Reply.ID.Valid()
	})

	// A failed answer keeps both the draft and what it answers.
	h.s.SendErr = errors.New("no network")
	h.p.Do(func(u ggui.UI) { h.m.StartReply(u, target) })
	h.p.Set(h.m.Draft, "lost?")
	h.p.Tap("Send")
	h.wait("the failure", func() bool { return h.p.Read(h.m.SendErr) != "" })
	if h.p.Read(h.m.Draft) != "lost?" || h.p.Read(h.m.Replying).ID != target.ID {
		t.Fatalf("after a failed answer: draft %q, replying to %v", h.p.Read(h.m.Draft), h.p.Read(h.m.Replying).ID)
	}
}

func TestEditAndDelete(t *testing.T) {
	h := ready(t, desktop)
	var mine, theirs backend.Message
	for _, msg := range h.p.Read(h.m.Messages) {
		if msg.Author.ID == fake.DemoMe.ID {
			mine = msg
		} else {
			theirs = msg
		}
	}
	find := func(id backend.ID) (backend.Message, bool) {
		for _, msg := range h.p.Read(h.m.Messages) {
			if msg.ID == id {
				return msg, true
			}
		}
		return backend.Message{}, false
	}

	// Another author's message cannot be edited.
	h.p.Do(func(u ggui.UI) { h.m.StartEdit(u, theirs) })
	if h.p.Read(h.m.Editing).ID.Valid() {
		t.Fatal("editing a message of another author")
	}

	// An edit is written in the message's place, and leaves the draft.
	h.p.Set(h.m.Draft, "half typed")
	h.p.Do(func(u ggui.UI) { h.m.StartEdit(u, mine) })
	h.p.Frame()
	if got := h.p.Read(h.m.EditDraft); got != mine.Content || h.p.Read(h.m.Draft) != "half typed" {
		t.Fatalf("the edit has %q, want the message", got)
	}
	h.named("Edit message")
	h.shot("editing", desktop)
	h.p.Set(h.m.EditDraft, "rewritten")
	h.p.Key("Enter")
	h.wait("the edit", func() bool {
		msg, _ := find(mine.ID)
		return msg.Content == "rewritten" && !msg.Edited.IsZero()
	})
	if got := h.p.Read(h.m.Draft); got != "half typed" || h.p.Read(h.m.Editing).ID.Valid() {
		t.Fatalf("after the edit: draft %q, editing %v", got, h.p.Read(h.m.Editing).ID)
	}

	// A cancelled edit changes nothing.
	h.p.Do(func(u ggui.UI) { h.m.StartEdit(u, mine) })
	h.p.Frame()
	h.p.Set(h.m.EditDraft, "never mind")
	h.p.Key("Escape")
	h.gone("Edit message")
	if got := h.p.Read(h.m.Draft); got != "half typed" {
		t.Fatalf("draft after a cancelled edit = %q", got)
	}
	if msg, _ := find(mine.ID); msg.Content != "rewritten" {
		t.Fatalf("a cancelled edit changed the message to %q", msg.Content)
	}

	// Up in an empty composer edits the last message sent.
	h.p.Set(h.m.Draft, "")
	h.p.Do(func(u ggui.UI) { h.m.EditLast(u) })
	if h.p.Read(h.m.Editing).ID != mine.ID {
		t.Fatalf("EditLast edits %v, want %v", h.p.Read(h.m.Editing).ID, mine.ID)
	}
	// With nothing left in it, it is asked whether it is to go.
	h.p.Set(h.m.EditDraft, "")
	h.p.Do(h.m.SaveEdit)
	h.see("Are you sure you want to delete this message?")
	h.shot("delete-message", desktop)
	h.p.Tap("Delete")
	h.wait("the message to go", func() bool { _, ok := find(mine.ID); return !ok })
}

func TestMessageActionsOnHover(t *testing.T) {
	h := ready(t, desktop)
	if _, ok := h.p.Find("Reply"); ok {
		t.Fatal("the actions show with no pointer over a message")
	}
	// The pointer over the last message, which sits just above the
	// composer.
	field, ok := h.p.Find("Message")
	if !ok {
		t.Fatal("no composer")
	}
	h.p.Move(ggui.Pt(field.Center().X, field.Rect.Origin.Y-60))
	h.p.Frame()
	h.shot("hover", desktop)
	for _, name := range []string{"Reply"} {
		if _, ok := h.p.Find(name); !ok {
			t.Fatalf("no %s button over a hovered message", name)
		}
	}
	h.p.Tap("Reply")
	h.p.Frame()
	if !h.p.Read(h.m.Replying).ID.Valid() {
		t.Fatal("the Reply button did not start a reply")
	}
}

func TestAttachmentsAndEmbeds(t *testing.T) {
	h := ready(t, desktop)
	h.p.Tap("announcements")
	h.wait("the channel", func() bool {
		return h.p.Read(h.m.Channel) == fake.DemoNews && len(h.p.Read(h.m.Messages)) == 5
	})
	// A window tall enough to show every message; the pictures load on
	// workers.
	tall := ggui.Sz(1100, 1100)
	h.p.Resize(tall)
	h.p.WaitFor(func() bool { h.p.Frame(); return false }, 300*time.Millisecond)
	h.shot("attachments", tall)

	if _, ok := h.p.Find("Show spoiler"); !ok {
		t.Fatal("the spoiler attachment is not covered")
	}
	h.p.Tap("Show spoiler")
	h.p.Frame()
	if _, ok := h.p.Find("Show spoiler"); ok {
		t.Fatal("the spoiler attachment is still covered after a tap")
	}
}

func TestByteSize(t *testing.T) {
	for n, want := range map[int64]string{0: "0 bytes", 1023: "1023 bytes", 1834: "1.79 KB", 5 << 20: "5.00 MB", 3 << 30: "3.00 GB"} {
		if got := byteSize(n); got != want {
			t.Errorf("byteSize(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestFitWithin(t *testing.T) {
	for _, tc := range []struct {
		w, h         int
		wantW, wantH float64
	}{
		{1600, 800, 550, 275},
		{800, 800, 350, 350},
		{100, 50, 100, 50},
		{0, 0, 550, 350},
	} {
		if w, h := fitWithin(tc.w, tc.h, mediaMaxWidth, mediaMaxHeight); w != tc.wantW || h != tc.wantH {
			t.Errorf("fitWithin(%d, %d) = %v, %v; want %v, %v", tc.w, tc.h, w, h, tc.wantW, tc.wantH)
		}
	}
}

func TestReactions(t *testing.T) {
	h := ready(t, desktop)
	h.p.Tap("announcements")
	last := func() backend.Message {
		msgs := h.p.Read(h.m.Messages)
		if len(msgs) == 0 {
			return backend.Message{}
		}
		return msgs[len(msgs)-1]
	}
	h.wait("the channel", func() bool { return len(last().Reactions) == 3 })
	h.p.Frame()
	thumb, party := backend.Emoji{Name: "\U0001F44D"}, backend.Emoji{Name: "\U0001F389"}
	count := func(e backend.Emoji) (int, bool) {
		for _, r := range last().Reactions {
			if r.Emoji == e {
				return r.Count, r.Me
			}
		}
		return 0, false
	}

	// A count of one digit has room for a wide one.
	if f, _ := h.p.Find(party.Name + " 1"); f.Rect.Size.W != 52 {
		t.Errorf("a reaction is %v wide, want 52", f.Rect.Size.W)
	}

	// A tap on a chip the account is in takes its reaction back.
	h.p.Tap(thumb.Name + " 3")
	h.wait("the reaction to go", func() bool { n, me := count(thumb); return n == 2 && !me })
	// A tap on another joins it.
	h.p.Tap(party.Name + " 1")
	h.wait("the reaction to count", func() bool { n, me := count(party); return n == 2 && me })
	h.shot("reactions", desktop)
	// Who reacted is told under the pointer, and all of them in a dialog.
	chip, _ := h.p.Find(party.Name + " 2")
	h.p.Move(chip.Center())
	h.see(":tada: reacted by June and Marlow")
	h.shot("reaction-card", desktop)
	h.p.Move(ggui.Pt(5, 5))
	h.gone(":tada: reacted by June and Marlow")
	h.p.Do(func(u ggui.UI) { h.m.reactionsDialog(u, last(), party, false) })
	h.see("juniper")
	h.shot("reactions-dialog", desktop)
	h.p.Key("escape")

	// Someone else's reactions arrive as events.
	eyes := backend.Emoji{Name: "\U0001F440"}
	h.s.Reacted(fake.DemoNews, last().ID, eyes, true)
	h.wait("a new chip", func() bool { n, me := count(eyes); return n == 1 && !me })
	h.p.Frame()
	if _, ok := h.p.Find(eyes.Name + " 1"); !ok {
		t.Fatal("no chip for the new reaction")
	}

	// A failure is reported.
	h.s.SendErr = errors.New("no network")
	h.p.Do(func(u ggui.UI) { h.m.ToggleReaction(u, last(), eyes) })
	h.wait("the failure", func() bool { return h.p.Read(h.m.SendErr) != "" })
}

func TestTypingIndicator(t *testing.T) {
	h := ready(t, desktop)
	now := demoNow
	h.p.Do(func(ggui.UI) { h.m.Now = func() time.Time { return now } })
	typing := func() string { return typingLine(h.p.Read(h.m.Typing)) }

	h.s.Typed(fake.DemoGeneral, fake.DemoFriend)
	h.wait("Marlow typing", func() bool { return typing() == "Marlow is typing..." })
	h.shot("typing", desktop)
	h.p.Do(func(ggui.UI) { now = now.Add(time.Second) })
	h.s.Typed(fake.DemoGeneral, fake.DemoBot)
	h.wait("two typing", func() bool { return typing() == "Marlow and Clyde are typing..." })

	// Typing elsewhere is not shown here, but is there.
	h.s.Typed(fake.DemoRandom, fake.DemoFriend)
	h.p.Tap("random")
	h.wait("typing in #random", func() bool {
		return h.p.Read(h.m.Channel) == fake.DemoRandom && typing() == "Marlow is typing..."
	})
	h.p.Tap("general")
	h.wait("back in #general", func() bool { return typing() == "Marlow and Clyde are typing..." })

	// A message ends its author's typing; time ends the rest.
	h.s.Receive(fake.DemoGeneral, backend.Message{Author: fake.DemoFriend, Content: "done"})
	h.wait("one typing", func() bool { return typing() == "Clyde is typing..." })
	h.p.Do(func(u ggui.UI) {
		now = now.Add(typingLasts)
		h.m.publishTyping(u)
	})
	if got := typing(); got != "" {
		t.Fatalf("typing after it lapsed = %q", got)
	}

	// The account's own typing is told once in a while, and again after
	// a message is sent.
	h.p.Set(h.m.Draft, "h")
	h.p.Set(h.m.Draft, "he")
	h.wait("the first notice", func() bool { return h.s.TypingCount() == 1 })
	h.p.Do(func(ggui.UI) { now = now.Add(typingEvery) })
	h.p.Set(h.m.Draft, "hel")
	h.wait("the second notice", func() bool { return h.s.TypingCount() == 2 })
	h.p.Tap("Send")
	h.wait("the message", func() bool { return h.p.Read(h.m.Draft) == "" })
	h.p.Set(h.m.Draft, "again")
	h.wait("a notice for the next message", func() bool { return h.s.TypingCount() == 3 })
}

func typingLine(names []string) string {
	var line strings.Builder
	for _, p := range typingParts(names) {
		line.WriteString(p.text)
	}
	return line.String()
}

func TestTypingLine(t *testing.T) {
	for want, names := range map[string][]string{
		"":                             nil,
		"a is typing...":               {"a"},
		"a and b are typing...":        {"a", "b"},
		"a, b, and c are typing...":    {"a", "b", "c"},
		"Several people are typing...": {"a", "b", "c", "d"},
	} {
		if got := typingLine(names); got != want {
			t.Errorf("typingLine(%v) = %q, want %q", names, got, want)
		}
	}
}

func TestMembersPane(t *testing.T) {
	h := ready(t, desktop)
	h.wait("the members", func() bool { return len(h.p.Read(h.m.Members).Rows) == 7 })
	h.p.Frame()
	if _, ok := h.p.FindText("maintainers \u2014 1"); !ok {
		t.Error("no heading for the role")
	}
	h.shot("members", desktop)

	// The list follows the session.
	h.s.SetMembers(fake.DemoGuild, backend.MemberList{Online: 1, Total: 1, Rows: []backend.MemberRow{
		{Section: "Online", Count: 1},
		{Member: backend.Member{User: fake.DemoMe, Status: backend.StatusOnline}},
	}})
	h.wait("the new list", func() bool { return len(h.p.Read(h.m.Members).Rows) == 2 })

	// Another guild has its own, here none.
	h.p.Do(func(u ggui.UI) { h.m.SelectGuild(u, fake.DemoLongGuild) })
	h.wait("the other guild", func() bool { return len(h.p.Read(h.m.Members).Rows) == 0 })

	// The button closes the pane.
	h.p.Tap("Member List")
	h.p.Frame()
	if h.p.Read(h.m.ShowMembers) {
		t.Fatal("the pane is still open")
	}
	if _, ok := h.p.FindText("No members to show yet."); ok {
		t.Fatal("the closed pane is still drawn")
	}
}

func TestSuggest(t *testing.T) {
	users := []backend.User{
		{ID: 1, Name: "Anna", Username: "anna_k"},
		{ID: 2, Name: "Joanna", Username: "jo"},
		{ID: 3, Name: "Bob", Username: "annabel"},
		{ID: 1, Name: "Anna", Username: "anna_k"}, // listed twice
	}
	channels := []backend.Channel{
		{ID: 10, Name: "general", Kind: backend.KindText},
		{ID: 11, Name: "Text Channels", Kind: backend.KindCategory},
		{ID: 12, Name: "gen-voice", Kind: backend.KindVoice},
		// Of threads, those the account is in.
		{ID: 13, Name: "plans", Kind: backend.KindThread, ParentID: 10, Joined: true},
		{ID: 14, Name: "plans of others", Kind: backend.KindThread, ParentID: 10},
	}
	custom := []backend.Emoji{{ID: 77, Name: "partyparrot"}, {ID: 78, Name: "blob_dance", Animated: true}}
	texts := func(draft string) string {
		var out []string
		for _, s := range suggest(draft, users, channels, custom) {
			out = append(out, s.Text+"="+s.Token)
		}
		return strings.Join(out, " ")
	}
	// Discord calls these people with bunny ears partying.
	dancers := ""
	for _, who := range []string{"", "\u200d\u2640\ufe0f", "\u200d\u2642\ufe0f"} {
		dancers += " \U0001F46F" + who + "=\U0001F46F" + who
	}
	for draft, want := range map[string]string{
		"hello":      "",
		"hello @":    "@Anna=<@1> @Joanna=<@2> @Bob=<@3>",
		"hello @ann": "@Anna=<@1> @Bob=<@3> @Joanna=<@2>", // a prefix before a part
		"@JO":        "@Joanna=<@2>",
		"@zzz":       "",
		"@anna ":     "", // the word is over
		"see #gen":   "#general=<#10> #gen-voice=<#12>",
		"see #pl":    "#plans=<#13>",
		"mail a@b":   "",
		"line\n@bob": "@Bob=<@3>",
		// Emoji: the server's own first, then Unicode's, once two
		// letters are typed.
		"gg :p":        "",
		"at 10:30":     "",
		"gg :party":    ":partyparrot:=<:partyparrot:77> \U0001F973=\U0001F973 \U0001F389=\U0001F389" + dancers,
		":blob":        ":blob_dance:=<a:blob_dance:78>",
		":thumbs_d":    "\U0001F44E=\U0001F44E",
		":no such one": "",
	} {
		if got := texts(draft); got != want {
			t.Errorf("suggest(%q) = %q, want %q", draft, got, want)
		}
	}
}

func TestExpandMentions(t *testing.T) {
	accepted := map[string]string{"@ann": "<@1>", "@anna": "<@2>", "#general": "<#10>", "@Two Words": "<@3>"}
	for in, want := range map[string]string{
		"hi @anna and @ann!":       "hi <@2> and <@1>!",
		"@annex is not a mention":  "@annex is not a mention",
		"in #general, @Two Words.": "in <#10>, <@3>.",
		"nothing here":             "nothing here",
		"한글 @ann 끝":                "한글 <@1> 끝",
	} {
		if got := expandMentions(in, accepted); got != want {
			t.Errorf("expandMentions(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestMentionAutocomplete(t *testing.T) {
	h := ready(t, desktop)
	h.wait("the members", func() bool { return len(h.p.Read(h.m.Members).Rows) > 0 })
	h.p.Set(h.m.Draft, "ping @ma")
	h.p.Frame()
	list := h.p.Read(h.m.Offers.List)
	// The account is first, then the role the account may mention.
	if len(list) != 2 || list[0].Text != "@Marlow" || list[1].Text != "@maintainers" {
		t.Fatalf("suggestions = %+v", list)
	}
	h.shot("autocomplete", desktop)
	h.p.Tap("Complete @Marlow")
	if got := h.p.Read(h.m.Draft); got != "ping @Marlow " {
		t.Fatalf("draft after accepting = %q", got)
	}
	if len(h.p.Read(h.m.Offers.List)) != 0 {
		t.Fatal("suggestions still offered after one was accepted")
	}

	// A channel, chosen with the keys' actions.
	h.p.Set(h.m.Draft, "ping @Marlow in #")
	h.p.Do(func(u ggui.UI) {
		h.m.Offers.Move(u, 1)
		h.m.Offers.Accept(u, u.Peek(h.m.Offers.At))
	})
	if got := h.p.Read(h.m.Draft); got != "ping @Marlow in #random " {
		t.Fatalf("draft after a channel = %q", got)
	}

	// Discord is sent the tokens.
	h.p.Tap("Send")
	h.wait("the message", func() bool {
		msgs := h.p.Read(h.m.Messages)
		return msgs[len(msgs)-1].Content == "ping <@"+fake.DemoFriend.ID.String()+"> in <#"+fake.DemoRandom.String()+">"
	})

	// Dismissed, they stay away until the draft changes.
	h.p.Set(h.m.Draft, "@")
	h.p.Do(func(u ggui.UI) { h.m.Offers.Dismiss(u) })
	if len(h.p.Read(h.m.Offers.List)) != 0 {
		t.Fatal("suggestions offered after being dismissed")
	}
	h.p.Set(h.m.Draft, "@m")
	if len(h.p.Read(h.m.Offers.List)) == 0 {
		t.Fatal("no suggestions after the draft changed")
	}

	// Those a role or everyone tells are after the accounts.
	h.p.Set(h.m.Draft, "hey @")
	h.p.Frame()
	h.shot("autocomplete-many", desktop)
	h.named("Complete @everyone")
	h.p.Set(h.m.Draft, ":s")
	h.p.Set(h.m.Draft, ":sm")
	h.shot("autocomplete-emoji", desktop)
	h.p.Set(h.m.Draft, "#")
	h.shot("autocomplete-channels", desktop)
}

func TestSuggestMany(t *testing.T) {
	roles := []backend.Role{{ID: 7, Name: "maintainers"}, {ID: 8, Name: "tea club", Mentionable: true}}
	texts := func(draft string, all bool) (out []string) {
		for _, s := range suggestMany(draft, roles, all) {
			out = append(out, s.Text)
		}
		return out
	}
	if got := texts("hi @", false); !slices.Equal(got, []string{"@tea club"}) {
		t.Errorf("may not tell all: %q", got)
	}
	if got := texts("@", true); !slices.Equal(got, []string{"@everyone", "@here", "@maintainers", "@tea club"}) {
		t.Errorf("may tell all: %q", got)
	}
	if got := texts("@her", true); !slices.Equal(got, []string{"@here"}) {
		t.Errorf("@her: %q", got)
	}
	if got := texts("#", true); got != nil {
		t.Errorf("a channel: %q", got)
	}
}

// The notice of a pin has the message and the pins a tap away.
func TestPinNotice(t *testing.T) {
	h := ready(t, desktop)
	first := h.p.Read(h.m.Messages)[0].ID
	h.s.Receive(fake.DemoGeneral, backend.Message{Author: fake.DemoFriend, Notice: backend.NoticePin, About: first, System: "Marlow pinned a message to this channel."})
	h.p.Settle(time.Second)
	h.shot("pin-notice", desktop)
	h.p.Tap("See all pinned messages")
	h.wait("the pins", func() bool { return h.p.Read(h.m.pinsOpen) })
	h.p.Key("escape")
	h.p.Tap("Go to the pinned message")
	h.wait("the jump", func() bool { return h.p.Read(h.m.Jumped).ID == first })
}

func TestSystemMessages(t *testing.T) {
	h := ready(t, desktop)
	channel := h.p.Read(h.m.Channel)
	before := len(h.p.Read(h.m.Messages))
	h.s.Receive(channel, backend.Message{Author: fake.DemoFriend, System: "Marlow pinned a message to this channel."})
	h.s.Receive(channel, backend.Message{Author: fake.DemoFriend, Content: "after the notice"})
	h.wait("the notice and the message", func() bool { return len(h.p.Read(h.m.Messages)) == before+2 })
	h.p.Frame()
	// A notice ends a run: the message after it has its author again.
	msgs := h.p.Read(h.m.Messages)
	notice, ok := h.p.FindText("Marlow pinned a message to this channel.  ")
	if !ok {
		t.Fatal("the notice is not shown")
	}
	// Its time ends the line, as a text of its own that has a tooltip.
	timed := false
	for _, n := range h.p.Semantics().All() {
		timed = timed || n.Name == h.m.stamp(msgs[len(msgs)-2].Time) && notice.Rect.Contains(n.Rect.Center())
	}
	if !timed {
		t.Error("the notice is not shown with its time")
	}
	if shape := shapeOf(&msgs[len(msgs)-2], msgs[len(msgs)-1]); !shape.head {
		t.Error("the message after a notice continues a run")
	}
	h.shot("system-message", desktop)
}

func TestPickerRows(t *testing.T) {
	custom := []emojiGroup{{name: thisServer, emojis: []backend.Emoji{{ID: 77, Name: "partyparrot"}}}}
	rows := pickerRows("", custom)
	if rows[0].Heading != "This Server" || len(rows[1].Emojis) != 1 || rows[2].Heading != "People" {
		t.Fatalf("first rows = %+v", rows[:3])
	}
	if len(rows[3].Emojis) != pickerColumns {
		t.Errorf("a full row holds %d emoji, want %d", len(rows[3].Emojis), pickerColumns)
	}
	keys := map[string]bool{}
	for _, r := range rows {
		if keys[r.Key] {
			t.Fatalf("key %q is used twice", r.Key)
		}
		keys[r.Key] = true
	}
	// A search has no headings, and the server's emoji come first.
	found := pickerRows(":party", custom)
	if len(found) != 1 || found[0].Heading != "" || found[0].Emojis[0].Label != ":partyparrot:" || len(found[0].Emojis) < 2 {
		t.Errorf("search = %+v", found)
	}
	if got := pickerRows("no such emoji", nil); len(got) != 0 {
		t.Errorf("search for nothing = %+v", got)
	}
}

func TestEmojiPickerInComposer(t *testing.T) {
	h := ready(t, desktop)
	if _, ok := h.p.Find("Search emoji"); ok {
		t.Fatal("the picker is open before it is asked for")
	}
	h.p.Tap("Add Emoji")
	h.wait("the picker", func() bool { _, ok := h.p.Find("grinning face"); return ok })
	h.shot("emoji-picker", desktop)

	// What is typed goes to the search at once.
	h.p.Text("rocket")
	h.wait("the search", func() bool { _, ok := h.p.Find("rocket"); return ok })
	if _, ok := h.p.Find("grinning face"); ok {
		t.Error("the search still lists every emoji")
	}
	h.shot("emoji-search", desktop)
	h.p.Set(h.m.Draft, "to the moon")
	h.p.Tap("rocket")
	h.p.Frame()
	if got := h.p.Read(h.m.Draft); got != "to the moon \U0001F680 " {
		t.Fatalf("draft after picking = %q", got)
	}
	if _, ok := h.p.Find("Search emoji"); ok {
		t.Error("the picker stays open after a pick")
	}
}

func TestCustomEmojiIsSentAsItsToken(t *testing.T) {
	h := ready(t, desktop)
	h.s.SetEmojis(h.p.Read(h.m.Guild), backend.Emoji{ID: 77, Name: "partyparrot"})
	h.p.Set(h.m.Draft, "gg :partyp")
	list := h.p.Read(h.m.Offers.List)
	if len(list) == 0 || list[0].Text != ":partyparrot:" {
		t.Fatalf("suggestions = %+v", list)
	}
	h.p.Do(func(u ggui.UI) { h.m.Offers.Accept(u, 0) })
	if got := h.p.Read(h.m.Draft); got != "gg :partyparrot: " {
		t.Fatalf("draft = %q", got)
	}
	h.p.Tap("Send")
	h.wait("the message", func() bool {
		msgs := h.p.Read(h.m.Messages)
		return msgs[len(msgs)-1].Content == "gg <:partyparrot:77>"
	})
}

func TestReactFromThePicker(t *testing.T) {
	h := ready(t, desktop)
	field, ok := h.p.Find("Message")
	if !ok {
		t.Fatal("no composer")
	}
	h.p.Move(ggui.Pt(field.Center().X, field.Rect.Origin.Y-60))
	h.p.Frame()
	h.p.Tap("Add Reaction")
	h.wait("the picker", func() bool { _, ok := h.p.Find("grinning face"); return ok })
	// The pointer leaves the message for the picker: the bar stays.
	h.p.Move(ggui.Pt(5, 5))
	h.p.Frame()
	if _, ok := h.p.Find("Search emoji"); !ok {
		t.Fatal("the picker closed when the pointer left the message")
	}
	h.shot("reaction-picker", desktop)
	h.p.Tap("grinning face")
	h.wait("the reaction", func() bool {
		for _, msg := range h.p.Read(h.m.Messages) {
			for _, r := range msg.Reactions {
				if r.Emoji.Name == "\U0001F600" && r.Me {
					return true
				}
			}
		}
		return false
	})
}

func TestAttachAndSendFiles(t *testing.T) {
	h := ready(t, desktop)
	dir := t.TempDir()
	path := filepath.Join(dir, "notes.txt")
	if err := os.WriteFile(path, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	h.p.SetDialogs(&platform.StubFilePicker{Paths: []string{path}})
	h.p.Set(h.m.ShowMembers, false) // for the two cards to have room
	h.p.Tap("More message options")
	h.see("Create Thread")
	h.shot("attach-menu", desktop)
	h.p.Tap("Upload a File")
	h.wait("the file", func() bool { return len(h.p.Read(h.m.Pending)) == 1 })
	// A picture pasted into the composer joins it.
	h.p.Do(func(u ggui.UI) { h.m.PasteImage(u, []byte("png")) })
	h.p.Frame()
	if _, ok := h.p.Find("Remove Attachment image.png"); !ok {
		t.Fatal("the pasted picture is not listed")
	}
	h.shot("pending-files", desktop)

	// One is taken off again; the other goes with no text at all.
	h.p.Tap("Remove Attachment image.png")
	h.p.Frame()
	if got := h.p.Read(h.m.Pending); len(got) != 1 || got[0].Name != "notes.txt" {
		t.Fatalf("pending = %+v", got)
	}
	before := len(h.p.Read(h.m.Messages))
	h.p.Tap("Send")
	h.wait("the message", func() bool { return len(h.p.Read(h.m.Messages)) == before+1 })
	msgs := h.p.Read(h.m.Messages)
	if last := msgs[len(msgs)-1]; len(last.Attachments) != 1 || last.Attachments[0].Name != "notes.txt" || last.Attachments[0].Size != 5 {
		t.Fatalf("sent = %+v", last)
	}
	if len(h.p.Read(h.m.Pending)) != 0 {
		t.Error("the file is still pending after it was sent")
	}
}

func TestAttachRefusesWhatDiscordWould(t *testing.T) {
	h := ready(t, desktop)
	h.p.Do(func(u ggui.UI) {
		h.m.Attach(u, backend.Upload{Name: "huge.bin", Data: make([]byte, backend.MaxUploadSize+1)})
	})
	if len(h.p.Read(h.m.Pending)) != 0 || !strings.Contains(h.p.Read(h.m.SendErr), "huge.bin") {
		t.Fatalf("pending = %d, note = %q", len(h.p.Read(h.m.Pending)), h.p.Read(h.m.SendErr))
	}
	h.p.Do(func(u ggui.UI) {
		for range backend.MaxUploads + 1 {
			h.m.Attach(u, backend.Upload{Name: "a.txt", Data: []byte("a")})
		}
	})
	if got := len(h.p.Read(h.m.Pending)); got != backend.MaxUploads {
		t.Fatalf("pending = %d, want %d", got, backend.MaxUploads)
	}
}

func TestFailedSendKeepsFiles(t *testing.T) {
	h := ready(t, desktop)
	h.s.SendErr = errors.New("no network")
	h.p.Do(func(u ggui.UI) { h.m.Attach(u, backend.Upload{Name: "a.txt", Data: []byte("a")}) })
	h.p.Tap("Send")
	h.wait("the failure", func() bool { return h.p.Read(h.m.SendErr) != "" })
	if got := h.p.Read(h.m.Pending); len(got) != 1 {
		t.Fatalf("pending after a failed send = %+v", got)
	}
}

func TestPinnedMessages(t *testing.T) {
	h := ready(t, desktop)
	h.p.Tap("Pinned Messages")
	h.see("Protip:")
	h.shot("pins-empty", desktop)
	// Its picture is drawn for the theme.
	h.p.Do(func(u ggui.UI) { u.Set(h.m.ThemeMode, ThemeLight) })
	h.see("Protip:")
	h.shot("pins-empty-light", desktop)
	h.p.Do(func(u ggui.UI) { u.Set(h.m.ThemeMode, ThemeDark) })
	h.p.Tap("Pinned Messages") // closes it

	channel := h.p.Read(h.m.Channel)
	msgs := h.p.Read(h.m.Messages)
	first := msgs[0]
	if err := h.s.Pin(context.Background(), channel, first.ID, true); err != nil {
		t.Fatal(err)
	}
	h.wait("the pin to arrive", func() bool { return h.p.Read(h.m.Messages)[0].Pinned })
	h.p.Tap("Pinned Messages")
	h.wait("the panel to load", func() bool {
		_, loading := h.p.Find("Loading pins")
		_, empty := h.p.FindText("This channel has no pinned messages.")
		return !loading && !empty
	})
	h.shot("pins", desktop)
}

func TestPinInADirectMessage(t *testing.T) {
	h := ready(t, desktop)
	h.p.Tap("Direct Messages")
	h.wait("the direct messages", func() bool { return h.p.Read(h.m.Channel) == fake.DemoDMFriend && len(h.p.Read(h.m.Messages)) > 0 })
	msg := h.p.Read(h.m.Messages)[0]
	if kind := h.m.kindOf(msg.ChannelID); kind != backend.KindDM {
		t.Fatalf("kind = %v", kind)
	}
	h.p.Do(func(u ggui.UI) { h.m.PinMessage(u, msg, true) })
	h.wait("the pin", func() bool { return h.p.Read(h.m.Messages)[0].Pinned })
	h.p.Do(func(u ggui.UI) { h.m.PinMessage(u, h.p.Read(h.m.Messages)[0], false) })
	h.wait("the unpin", func() bool { return !h.p.Read(h.m.Messages)[0].Pinned })
}

func TestJumpToAnOldMessage(t *testing.T) {
	h := ready(t, desktop)
	h.p.Tap("한글 서버")
	h.wait("the long channel", func() bool {
		return h.p.Read(h.m.Channel) == fake.DemoLongLounge && len(h.p.Read(h.m.Messages)) == pageSize
	})
	// Two pages before the first one loaded.
	all, err := h.s.Messages(context.Background(), fake.DemoLongLounge, 0, 1000)
	if err != nil {
		t.Fatal(err)
	}
	old := all[20]
	h.p.Do(func(u ggui.UI) { h.m.JumpTo(u, old.ID) })
	h.wait("the jump", func() bool { return h.p.Read(h.m.Jumped).ID == old.ID })
	msgs := h.p.Read(h.m.Messages)
	if len(msgs) != len(all) {
		t.Fatalf("%d messages loaded, want all %d: the list may have no gap", len(msgs), len(all))
	}
	if h.p.Read(h.m.Marked) != old.ID {
		t.Error("the message jumped to is not marked")
	}
	h.shot("jumped", desktop)
	h.wait("the mark to go", func() bool { return h.p.Read(h.m.Marked) == 0 })

	// One that was deleted is said to be gone, not looked for.
	h.s.Deleted(fake.DemoLongLounge, old.ID)
	h.wait("the deletion", func() bool { return len(h.p.Read(h.m.Messages)) == len(all)-1 })
	h.p.Do(func(u ggui.UI) { h.m.JumpTo(u, old.ID) })
	if note := h.p.Read(h.m.SendErr); !strings.Contains(note, "no longer there") {
		t.Errorf("note = %q", note)
	}
}

func TestJumpEndsWithTheChannel(t *testing.T) {
	h := ready(t, desktop)
	h.p.Tap("한글 서버")
	h.wait("the long channel", func() bool {
		return h.p.Read(h.m.Channel) == fake.DemoLongLounge && len(h.p.Read(h.m.Messages)) == pageSize
	})
	all, _ := h.s.Messages(context.Background(), fake.DemoLongLounge, 0, 1000)
	h.p.Do(func(u ggui.UI) {
		h.m.JumpTo(u, all[0].ID)
		h.m.SelectGuild(u, fake.DemoGuild)
	})
	h.wait("the page to arrive", func() bool { return !h.m.log(fake.DemoLongLounge).hist.Loading })
	if h.p.Read(h.m.Jumped).ID.Valid() || h.m.log(fake.DemoLongLounge).want.Valid() {
		t.Error("the jump went on after the channel was left")
	}
}

func TestJumpFromAPin(t *testing.T) {
	h := ready(t, desktop)
	first := h.p.Read(h.m.Messages)[0]
	if err := h.s.Pin(context.Background(), h.p.Read(h.m.Channel), first.ID, true); err != nil {
		t.Fatal(err)
	}
	h.p.Tap("Pinned Messages")
	h.wait("the pin", func() bool { _, ok := h.p.Find("Jump to message"); return ok })
	// Under the pointer it has what takes the pin off, which asks first.
	h.p.Tap("Unpin Message")
	h.see("You sure you want to remove this pinned message?")
	h.p.Settle(300 * time.Millisecond)
	h.shot("unpin", desktop)
	h.p.Tap("Cancel")
	if !h.has("Jump to message") {
		h.p.Tap("Pinned Messages")
		h.wait("the pin", func() bool { return h.has("Jump to message") })
	}
	h.p.Tap("Jump to message")
	h.wait("the jump", func() bool { return h.p.Read(h.m.Jumped).ID == first.ID })
	h.p.Frame()
	if _, open := h.p.Find("Jump to message"); open {
		t.Error("the panel stays open after a jump")
	}
}

// From what was answered long ago there is a way back to the answer.
func TestJumpBackToReply(t *testing.T) {
	h := ready(t, desktop)
	h.p.Tap("\ud55c\uae00 \uc11c\ubc84")
	h.wait("the long channel", func() bool {
		return h.p.Read(h.m.Channel) == fake.DemoLongLounge && len(h.p.Read(h.m.Messages)) == pageSize
	})
	all, err := h.s.Messages(context.Background(), fake.DemoLongLounge, 0, 1000)
	if err != nil {
		t.Fatal(err)
	}
	old, answer := all[20].ID, all[len(all)-1].ID
	h.p.Do(func(u ggui.UI) { h.m.jumpFrom(u, old, answer) })
	h.see("You Are Viewing a Reply.")
	h.p.Settle(time.Second)
	h.shot("viewing-reply", desktop)
	h.p.Tap("Jump To Original Message")
	h.wait("the jump back", func() bool { return h.p.Read(h.m.Jumped).ID == answer })
	h.gone("Jump To Original Message")
	h.gone("Jump To Present")
}

func TestReplyPreviewJumps(t *testing.T) {
	h := ready(t, desktop)
	h.p.Tap("한글 서버")
	h.wait("the long channel", func() bool {
		return h.p.Read(h.m.Channel) == fake.DemoLongLounge && len(h.p.Read(h.m.Messages)) == pageSize
	})
	old := h.p.Read(h.m.Messages)[5]
	h.p.Do(func(u ggui.UI) { h.m.StartReply(u, old) })
	h.p.Set(h.m.Draft, "an answer")
	h.p.Tap("Send")
	h.wait("the answer", func() bool { return len(h.p.Read(h.m.Messages)) == pageSize+1 })
	h.p.Settle(time.Second)
	h.shot("reply-preview", desktop)
	// The preview is the first line of the last row, over its author and
	// its text.
	field, ok := h.p.Find("Message")
	if !ok {
		t.Fatal("no composer")
	}
	for y := 60.0; y <= 120 && !h.p.Read(h.m.Jumped).ID.Valid(); y += 6 {
		h.p.Click(ggui.Pt(450, field.Rect.Origin.Y-y))
		h.p.Frame()
	}
	if got := h.p.Read(h.m.Jumped).ID; got != old.ID {
		t.Fatalf("jumped to %v, want %v", got, old.ID)
	}
	h.shot("reply-jumped", desktop)
}

func TestNewMessagesBar(t *testing.T) {
	h := ready(t, desktop)
	h.p.Tap("ggui")
	h.wait("another channel", func() bool { return h.p.Read(h.m.Channel) == fake.DemoDev })
	// More arrives in a channel than is in view at once.
	for i := range 30 {
		h.s.Receive(fake.DemoGeneral, backend.Message{Author: fake.DemoFriend, Content: fmt.Sprintf("news %d", i)})
	}
	h.p.Tap("general")
	h.named("Mark As Read")
	h.see("NEW")
	h.shot("new-bar", desktop)
	h.p.Tap("Mark As Read")
	h.wait("the bar to go", func() bool { return !h.has("Mark As Read") })
	// The line over what was new stays, until Escape.
	h.see("NEW")
	h.p.Do(func(u ggui.UI) { h.m.focusDraft(u) })
	h.p.Key("escape")
	h.gone("NEW")
}

func TestMessageMenu(t *testing.T) {
	h := ready(t, desktop)
	h.see("this client is written in Go on ggui")
	// The third message, with a reaction to take off again.
	h.p.Do(func(u ggui.UI) { h.m.ToggleReaction(u, u.Peek(h.m.Messages)[2], backend.Emoji{Name: "\U0001F389"}) })
	h.wait("the reaction", func() bool { return len(h.p.Read(h.m.Messages)[2].Reactions) == 1 })
	said, _ := h.p.FindText("this client is written in Go on ggui")
	at := ggui.Pt(said.Rect.Origin.X+20, said.Rect.Origin.Y+6)
	h.p.ClickButton(at, ggui.MouseButtonRight)
	h.see("Mark Unread")
	h.see("Add Reaction")
	h.shot("message-menu", desktop)
	// With all there is it is longer than the window, and scrolls.
	h.p.Scroll(ggui.Pt(at.X+40, 400), ggui.Pt(0, -400))
	h.see("Remove All Reactions")
	h.shot("message-menu-end", desktop)
	h.p.Tap("Remove All Reactions")
	h.wait("the reactions to go", func() bool { return len(h.p.Read(h.m.Messages)[2].Reactions) == 0 })
	h.gone("Remove All Reactions")
	said, _ = h.p.FindText("this client is written in Go on ggui") // back where it was
	at = ggui.Pt(said.Rect.Origin.X+20, said.Rect.Origin.Y+6)
	h.p.ClickButton(at, ggui.MouseButtonRight)
	h.see("Copy Message ID")
	h.p.Tap("Copy Message Link")
	h.wait("the link", func() bool {
		return strings.HasPrefix(ggui.CurrentClipboard().Read(), "https://discord.com/channels/"+fake.DemoGuild.String()+"/"+fake.DemoGeneral.String()+"/")
	})
	// Marked unread, the channel stays so while it is shown.
	h.p.ClickButton(at, ggui.MouseButtonRight)
	h.p.Tap("Mark Unread")
	h.wait("the unread mark", func() bool { return h.p.Read(h.m.Current).Unread && h.p.Read(h.m.Fresh).Valid() })
	h.shot("marked-unread", desktop)
}

func TestMessageBarWithShift(t *testing.T) {
	h := ready(t, desktop)
	mine := h.s.Receive(fake.DemoGeneral, backend.Message{Author: fake.DemoMe, Content: "one of my own"})
	h.see("one of my own")
	at, _ := h.p.FindText("one of my own")
	h.p.Move(at.Rect.Center())
	h.named("Edit")
	if h.has("Copy Link") {
		t.Fatal("the bar has more than it should without Shift")
	}
	h.shot("message-bar", desktop)
	h.p.MoveWith(at.Rect.Center(), ggui.Mods{Shift: true})
	h.named("Copy Link")
	h.shot("message-bar-shift", desktop)
	// What is asked about otherwise is done at once.
	del, _ := h.p.Find("Delete")
	h.p.ClickWith(del.Center(), ggui.Mods{Shift: true})
	h.wait("the message to go", func() bool {
		return !slices.ContainsFunc(h.p.Read(h.m.Messages), func(m backend.Message) bool { return m.ID == mine.ID })
	})
}

func TestMessageMenuQuickReaction(t *testing.T) {
	h := ready(t, desktop)
	said, _ := h.p.FindText("this client is written in Go on ggui")
	at := ggui.Pt(said.Rect.Origin.X+20, said.Rect.Origin.Y+6)
	h.p.ClickButton(at, ggui.MouseButtonRight)
	h.see("Add Reaction")
	tile, ok := h.p.FindSemantics(ggui.RoleButton, "React :eyes:")
	if !ok {
		t.Fatal("no tile for the second emoji used most")
	}
	h.p.Move(tile.Rect.Center())
	h.p.Frame()
	h.shot("message-menu-quick", desktop)
	h.p.Click(tile.Rect.Center())
	h.wait("the reaction", func() bool {
		for _, msg := range h.p.Read(h.m.Messages) {
			for _, r := range msg.Reactions {
				if r.Emoji.Name == "\U0001F440" && r.Me {
					return true
				}
			}
		}
		return false
	})
	h.gone("Copy Text")
}

func TestInbox(t *testing.T) {
	h := ready(t, desktop)
	h.s.Receive(fake.DemoRandom, backend.Message{Author: fake.DemoFriend, Content: "have you seen this"})
	h.wait("the unread mark", func() bool {
		for _, c := range h.p.Read(h.m.Channels) {
			if c.ID == fake.DemoRandom {
				return c.Unread
			}
		}
		return false
	})
	// What is unread, wherever it is.
	h.p.Tap("Inbox")
	h.see("have you seen this")
	h.shot("inbox", desktop)
	h.p.Tap("Mark #random as read")
	h.wait("the channel to leave the list", func() bool { _, ok := h.p.FindText("have you seen this"); return !ok })
	// And where the account was mentioned.
	h.p.Tap("Mentions")
	h.named("Jump to message")
	h.shot("inbox-mentions", desktop)
	h.p.Tap("Jump to message")
	h.wait("the jump", func() bool { return h.p.Read(h.m.Jumped).ID.Valid() })
}

func TestInboxMentions(t *testing.T) {
	h := ready(t, desktop)
	h.p.Tap("Inbox")
	h.p.Tap("Mentions")
	h.named("Jump to message")
	listed := func() []backend.Message {
		got, _ := h.s.Mentions(context.Background(), backend.MentionFilter{Everyone: true, Roles: true})
		return got
	}
	all := listed()
	for _, msg := range all {
		h.p.Tap("Mark mention " + msg.ID.String() + " as read")
		h.gone("Mark mention " + msg.ID.String() + " as read")
	}
	h.see("You made it through everything!")
	h.shot("inbox-empty", desktop)
	h.wait("the mentions to be forgotten", func() bool { return len(listed()) == 0 })
	h.p.Tap("Bookmarks")
	h.see("Collect your favorite memories")
	// The friend requests are a tap away.
	h.p.Tap("View Friend Requests, 1")
	h.wait("the requests", func() bool { return h.p.Read(h.m.Page) == PageFriends && h.p.Read(h.m.FriendsTab) != 0 })
}

func TestForward(t *testing.T) {
	h := ready(t, desktop)
	msgs := h.p.Read(h.m.Messages)
	msg := msgs[len(msgs)-1]
	h.p.Do(func(u ggui.UI) { h.m.forwardDialog(u, msg) })
	h.see("Select where you want to share this message.")
	h.p.Tap("Search places")
	h.p.Text("ran")
	h.p.Tap("Send to random")
	if q := h.p.Read(h.m.Channel); q == fake.DemoRandom {
		t.Fatal("picking a place went there")
	}
	h.shot("forward", desktop)
	h.p.Tap("Send")
	h.see("Message forwarded!")
	h.wait("the message to be passed on", func() bool {
		got, _ := h.s.Messages(context.Background(), fake.DemoRandom, 0, 50)
		return len(got) > 0 && got[len(got)-1].Forwarded && got[len(got)-1].Content == msg.Content
	})
}

func TestSavedMessages(t *testing.T) {
	h := ready(t, desktop)
	msgs := h.p.Read(h.m.Messages)
	msg, other := msgs[len(msgs)-1], msgs[len(msgs)-2]
	h.p.Do(func(u ggui.UI) {
		h.m.SaveMessage(u, msg, time.Time{})
		h.m.SaveMessage(u, other, h.m.Now().Add(4*time.Hour))
	})
	h.wait("the messages to be kept", func() bool { return len(h.p.Read(h.m.Saved)) == 2 })
	// The menu of a kept message lets it go.
	labels := func(m backend.Message) (out string) {
		h.p.Do(func(ggui.UI) {
			mark, remind := savedLabels(h.m.keptOf(m.ID))
			out = mark + ", " + remind
		})
		return out
	}
	if got := labels(msg); got != "Remove Bookmark, Create Reminder" {
		t.Errorf("a bookmark's entries: %v", got)
	}
	if got := labels(other); got != "Bookmark Message, Remove Reminder" {
		t.Errorf("a reminder's entries: %v", got)
	}
	h.p.Tap("Inbox")
	h.p.Tap("Bookmarks")
	h.named("Remove Bookmark " + msg.ID.String())
	h.shot("inbox-bookmarks", desktop)
	h.p.Tap("Reminders")
	h.see("Due in 4 hours")
	h.shot("inbox-reminders", desktop)
	h.p.Tap("Remove Reminder " + other.ID.String())
	h.see("Stay organized, never forget a follow-up")
}

func TestRemindTimes(t *testing.T) {
	// A Wednesday afternoon.
	now := time.Date(2026, 12, 30, 15, 0, 0, 0, time.UTC)
	got := remindTimes(now)
	if at := got[3].at; at != time.Date(2026, 12, 31, 9, 0, 0, 0, time.UTC) {
		t.Errorf("tomorrow is %v", at)
	}
	if at := got[4].at; at != time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC) {
		t.Errorf("monday is %v", at)
	}
}

func TestPolls(t *testing.T) {
	h := ready(t, desktop)
	// Tall enough for the whole of the poll and what is after it.
	tall := ggui.Sz(1100, 1000)
	h.p.Resize(tall)
	h.open(fake.DemoBots)
	h.see("Which tea for the release party?")
	h.see("Select one answer")
	h.shot("poll", tall)
	// A vote shows how the votes fell, and can be taken back.
	h.p.Tap("Answer Black")
	h.p.Tap("Vote")
	h.see("40%")
	h.named("Remove Vote")
	h.shot("poll-voted", tall)
	h.p.Tap("Remove Vote")
	h.see("Select one answer")

	// A poll of one's own.
	h.p.Tap("More message options")
	h.p.Tap("Create Poll")
	h.see("0 / 300")
	h.p.Tap("Question")
	h.p.Text("Scones?")
	h.p.Tap("Answer 1")
	h.p.Text("Yes")
	h.p.Tap("Add another answer")
	h.p.Tap("Answer 2")
	h.p.Text("With jam")
	h.shot("poll-new", tall)
	h.p.Tap("Post poll")
	h.wait("the poll to be posted", func() bool {
		msgs := h.p.Read(h.m.Messages)
		p := msgs[len(msgs)-1].Poll
		return p.Question == "Scones?" && len(p.Answers) == 2 && p.Answers[1].Text == "With jam"
	})
}

func TestScheduleMessage(t *testing.T) {
	h := ready(t, desktop)
	h.p.Tap("More message options")
	h.p.Tap("Schedule Message")
	h.p.Tap("Custom...")
	h.named("Date")
	h.shot("schedule", desktop)
	h.p.Tap("Set Schedule")
	h.named("Change schedule")
	at := h.p.Read(h.m.SendAt)
	if !at.After(h.m.Now()) || at.Minute()%30 != 0 {
		t.Fatalf("set for %v", at)
	}
	before := len(h.p.Read(h.m.Messages))
	h.p.Do(func(u ggui.UI) {
		u.Set(h.m.Draft, "see you later")
		h.m.Send(u)
	})
	h.wait("the message to be scheduled", func() bool {
		got, _ := h.s.Scheduled(context.Background())
		return len(got) == 1 && got[0].Content == "see you later" && got[0].At.Equal(at)
	})
	if now := len(h.p.Read(h.m.Messages)); now != before || !h.p.Read(h.m.SendAt).IsZero() {
		t.Errorf("%d messages, was %d; still set: %v", now, before, h.p.Read(h.m.SendAt))
	}
	h.shot("schedule-set", desktop)
	h.p.Tap("Inbox")
	h.p.Tap("Scheduled")
	h.see("see you later")
	h.shot("inbox-scheduled", desktop)
}

func TestServerGuide(t *testing.T) {
	h := ready(t, desktop)
	h.p.Tap("Server Guide")
	h.see("Get Started")
	h.see("Welcome to the lodge. Put the kettle on and say hello.")
	h.see("Read the announcements")
	h.shot("guide", desktop)
	if p := h.p.Read(h.m.Page); p != PageGuide {
		t.Fatalf("page %v", p)
	}
	// A thing to do leads to its channel.
	h.p.Tap("Share something odd")
	h.wait("the channel to open", func() bool {
		return h.p.Read(h.m.Channel) == fake.DemoRandom && h.p.Read(h.m.Page) == PageChat
	})
}

func TestChannelsAndRoles(t *testing.T) {
	h := ready(t, desktop)
	h.p.Tap("Channels & Roles")
	h.see("Customization Questions")
	h.see("What do you drink?")
	h.shot("roles", desktop)
	chosen := func() []backend.ID {
		o, _ := h.s.Onboarding(context.Background(), fake.DemoGuild)
		return o.Chosen
	}
	// Answers are told as they are picked; where one only fits, the
	// other gives way.
	h.p.Tap("Option Coffee")
	h.wait("coffee to be chosen", func() bool { return slices.Equal(chosen(), []backend.ID{7101, 7102}) })
	h.p.Tap("Option macOS")
	h.wait("macOS to be chosen", func() bool { return slices.Contains(chosen(), 7202) })
	h.p.Tap("Option Linux")
	h.wait("Linux in place of macOS", func() bool { return slices.Equal(chosen(), []backend.ID{7101, 7102, 7201}) })
	h.p.Tap("Option Coffee")
	h.wait("coffee given up", func() bool { return slices.Equal(chosen(), []backend.ID{7101, 7201}) })

	h.p.Tap("Browse Channels")
	h.named("Follow general")
	h.shot("roles-browse", desktop)
	h.p.Tap("Search Channels")
	h.p.Text("rand")
	h.wait("the others to go", func() bool { return !h.has("Follow general") })
	f, _ := h.p.Find("Follow random")
	h.p.Move(f.Center())
	h.named("View random")
	h.p.Tap("View random")
	h.wait("the channel to open", func() bool { return h.p.Read(h.m.Channel) == fake.DemoRandom })
}

func TestCreateServer(t *testing.T) {
	h := ready(t, desktop)
	before := len(h.p.Read(h.m.Guilds))
	h.p.Tap("Add a Server")
	h.see("Join a Server")
	h.shot("server-join", desktop)
	h.p.Text("not an invite")
	h.p.Key("enter")
	h.see("The invite is invalid or has expired.")
	h.p.Tap("Create a server")
	h.see("Start from a template")
	h.shot("server-new", desktop)
	h.p.Tap("Study Group")
	h.named("For me and my friends")
	h.shot("server-whom", desktop)
	h.p.Tap("For me and my friends")
	h.named("Server Name")
	h.shot("server-name", desktop)
	// Back asks again what to start from.
	h.p.Tap("Back")
	h.named("Skip this question")
	h.p.Tap("Back")
	h.p.Tap("Create My Own")
	h.p.Tap("Skip this question")
	h.p.Tap("Server Name")
	h.p.Key("ctrl+a")
	h.p.Text("Kettle Club")
	h.p.Tap("Create server")
	// The new server is shown, on its first channel.
	h.wait("the new server to be shown", func() bool {
		guilds := h.p.Read(h.m.Guilds)
		if len(guilds) != before+1 {
			return false
		}
		made := guilds[len(guilds)-1]
		return made.Name == "Kettle Club" && h.p.Read(h.m.Guild) == made.ID && h.p.Read(h.m.Current).Name == "general"
	})
	h.wait("the dialog to close", func() bool { return !h.has("Create server") })
}

func TestDiscover(t *testing.T) {
	h := ready(t, desktop)
	was := h.p.Read(h.m.Guild)
	h.p.Tap("Discover")
	h.see("FIND YOUR COMMUNITY ON DISCORD")
	h.see("Featured Servers")
	h.named("Server Kettle Works")
	h.see("12,840 Online")
	h.shot("discover", ggui.Sz(1280, 1400))
	h.shot("discover-narrow", desktop)
	// A kind of servers.
	h.p.Tap("Discover Music")
	h.wait("the music servers", func() bool { return h.has("Server Slow Tunes") && !h.has("Server Kettle Works") })
	// A search looks through all of them.
	h.p.Tap("Search servers")
	h.p.Settle(100 * time.Millisecond)
	h.p.Text("go")
	h.shot("discover-typed", desktop)
	h.p.Key("enter")
	h.wait("what was found", func() bool { return h.has("Server Gopher Burrow") && !h.has("Server Slow Tunes") })
	h.see("Search results for \"go\"")
	h.shot("discover-search", desktop)
	h.shot("discover-search-wide", ggui.Sz(1600, 1000))
	h.named("Show Science & Tech") // beside what was found, where there is room
	h.p.Tap("Show Science & Tech")
	h.named("Server Gopher Burrow")
	// Its card tells more of it.
	h.p.Tap("Server Gopher Burrow")
	h.see("51,200 Members")
	h.named("Join: Gopher Burrow")
	h.shot("discover-card", ggui.Sz(1600, 1000))
	h.p.Key("escape")
	h.p.Tap("Back to Discover")
	h.named("Server Kettle Works")
	// The server shown before comes back when it is picked again.
	h.p.Tap("Maple Lodge")
	h.wait("the server to come back", func() bool {
		return h.p.Read(h.m.Page) == PageChat && h.p.Read(h.m.Guild) == was && h.p.Read(h.m.Channel).Valid()
	})
}

// What was chosen from a list is one thing in the composer: a mention is a
// chip, a server's emoji its picture, and a Backspace takes either whole.
func TestComposerAtoms(t *testing.T) {
	// The emoji's picture, where Discord would serve it.
	var picture bytes.Buffer
	if err := png.Encode(&picture, demoPicture("sunset")); err != nil {
		t.Fatal(err)
	}
	was := imageClient.Transport
	t.Cleanup(func() { imageClient.Transport = was })
	imageClient.Transport = roundTrip(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(picture.Bytes()))}, nil
	})
	h := ready(t, desktop)
	h.wait("the members", func() bool { return len(h.p.Read(h.m.Members).Rows) > 0 })
	h.s.SetEmojis(h.p.Read(h.m.Guild), backend.Emoji{ID: 77, Name: "partyparrot"})
	h.p.Set(h.m.Draft, "tea with @ma")
	h.p.Do(func(u ggui.UI) { h.m.Offers.Accept(u, 0) })
	h.p.Do(func(u ggui.UI) { u.Set(h.m.Draft, u.Peek(h.m.Draft)+"in #ra") })
	h.p.Do(func(u ggui.UI) { h.m.Offers.Accept(u, 0) })
	h.p.Do(func(u ggui.UI) { h.m.Offers.Insert(u, backend.Emoji{ID: 77, Name: "partyparrot"}) })
	h.p.Do(func(u ggui.UI) { u.Set(h.m.Draft, u.Peek(h.m.Draft)+"ok") })
	const want = "tea with @Marlow in #random :partyparrot: ok"
	if got := h.p.Read(h.m.Draft); got != want {
		t.Fatalf("draft = %q", got)
	}
	h.p.Settle(2 * time.Second)
	h.shot("composer-atoms", desktop)
	// From the end: over "ok" and the space, then the emoji at once.
	h.p.Key("Backspace", "Backspace", "Backspace", "Backspace")
	if got := h.p.Read(h.m.Draft); got != "tea with @Marlow in #random " {
		t.Fatalf("draft after the emoji went = %q", got)
	}
	h.p.Key("Backspace", "Backspace")
	if got := h.p.Read(h.m.Draft); got != "tea with @Marlow in " {
		t.Fatalf("draft after the channel went = %q", got)
	}
	h.p.Tap("Send")
	h.wait("the message", func() bool {
		msgs := h.p.Read(h.m.Messages)
		return msgs[len(msgs)-1].Content == "tea with <@"+fake.DemoFriend.ID.String()+"> in"
	})

	// Edited, the message has Discord's tokens, which show the same way.
	h.p.Do(func(u ggui.UI) { h.m.EditLast(u) })
	h.p.Frame()
	draft := h.p.Read(h.m.EditDraft)
	if atoms := h.m.draftAtoms(draft); len(atoms) != 1 || atoms[0].Text != "@Marlow" || draft[atoms[0].Start:atoms[0].End] != "<@"+fake.DemoFriend.ID.String()+">" {
		t.Fatalf("atoms of %q: %+v", draft, atoms)
	}
	h.shot("composer-atoms-edit", desktop)
	h.p.Key("End", "Backspace", "Backspace", "Backspace", "Backspace")
	if got := h.p.Read(h.m.EditDraft); got != "tea with " {
		t.Fatalf("draft after the mention went = %q", got)
	}
}

// roundTrip answers the requests of an http.Client.
type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// An answer points at what it answers as Discord's does, and a poll that
// closed is told with its card.
// The line of an answer to a message with a spoiler keeps that covered, and
// goes to the message wherever it is tapped.
func TestReplyToSpoiler(t *testing.T) {
	h := ready(t, desktop)
	h.s.Receive(fake.DemoGeneral, backend.Message{Author: fake.DemoFriend, Content: "the answer", Reply: backend.Reply{ID: h.last().ID, Author: fake.DemoFriend, Content: "it is ||in the pot|| and **hot**"}})
	h.see("the answer")
	h.p.Settle(time.Second)
	h.shot("reply-spoiler", desktop)
}

func TestReplyLineAndClosedPoll(t *testing.T) {
	h := ready(t, desktop)
	channel := h.p.Read(h.m.Channel)
	before := len(h.p.Read(h.m.Messages))
	say := func(m backend.Message) {
		if !m.Author.ID.Valid() {
			m.Author = fake.DemoFriend
		}
		h.s.Receive(channel, m)
	}
	say(backend.Message{System: "June's poll Which tea? has closed.", Author: h.p.Read(h.m.Me),
		PollResult: backend.PollResult{Poll: 1, Question: "Which tea?"}})
	say(backend.Message{System: "June's poll Which pot? has closed.", Author: h.p.Read(h.m.Me),
		MentionsMe: true,
		PollResult: backend.PollResult{Poll: 1, Question: "Which pot?", Winner: "The iron one", WinnerEmoji: backend.Emoji{Name: "\U0001FAD6"}, WinnerVotes: 2, Total: 3}})
	say(backend.Message{Content: "to a sticker", Reply: backend.Reply{ID: 1, Author: h.p.Read(h.m.Me), Sticker: true, Pinged: true}})
	say(backend.Message{Content: "to a picture", Reply: backend.Reply{ID: 1, Author: h.p.Read(h.m.Me), Attached: true}})
	say(backend.Message{Content: "to words", Reply: backend.Reply{ID: 1, Author: h.p.Read(h.m.Me), Content: "**shall** we have tea?", Attached: true}})
	say(backend.Message{Content: "to nothing", Reply: backend.Reply{ID: 1, Gone: true}})
	h.wait("the messages", func() bool { return len(h.p.Read(h.m.Messages)) == before+6 })
	h.p.Frame()
	h.shot("reply-and-poll", desktop)
	for _, text := range []string{"There was no winner", "The iron one", "Winning answer \u2022 67%", "Click to see sticker", "@June", "Click to see attachment", "shall we have tea?"} {
		h.see(text)
	}
	h.named("View Poll")
}

// Code in a language its block names is colored; other code is plain.
func TestCodeIsColored(t *testing.T) {
	if _, ok := codeLanguage("go"); !ok {
		t.Fatal("Go is not a language the client colors")
	}
	// The short names Discord's own client knows them by.
	for _, name := range []string{"js", "ts", "py", "sh", "rs", "cpp", "yml", "JSON", "c"} {
		if _, ok := codeLanguage(name); !ok {
			t.Errorf("%s is not a language the client colors", name)
		}
	}
	if _, ok := codeLanguage("nonsense"); ok {
		t.Error("nonsense is a language")
	}
	if _, ok := codeLanguage(""); ok {
		t.Error("a block that names no language is colored")
	}
	h := ready(t, desktop)
	channel := h.p.Read(h.m.Channel)
	start := time.Now()
	h.s.Receive(channel, backend.Message{Author: fake.DemoFriend, Content: "```go\n// greet says hello\nfunc greet(name string) string {\n\treturn \"hello, \" + name\n}\n```\n```rust\nfn main() { let x: u32 = 42; println!(\"{x}\"); }\n```\n```py\ndef area(r):\n    return 3.14 * r ** 2  # roughly\n```"})
	h.wait("the message", func() bool {
		msgs := h.p.Read(h.m.Messages)
		return len(msgs) > 0 && strings.Contains(msgs[len(msgs)-1].Content, "greet")
	})
	h.wait("the colors", func() bool {
		_, ok := codesRead.get(codeKey{"py", "def area(r):\n    return 3.14 * r ** 2  # roughly"})
		return ok
	})
	t.Logf("three blocks colored in %v", time.Since(start).Round(time.Millisecond))
	h.shot("code-colored", desktop)
	h.p.Do(func(u ggui.UI) { u.Set(h.m.ThemeMode, ThemeLight) })
	h.shot("code-colored-light", desktop)
}

// TestServerLooks renders the channels with their banner and threads, the
// members with their statuses, and the notice of a thread that started.
func TestServerLooks(t *testing.T) {
	h := ready(t, desktop)
	h.s.AddThread(fake.DemoDev, backend.Thread{Channel: backend.Channel{ID: 1031, Name: "Second thoughts", Joined: true}})
	h.s.SetMembers(fake.DemoGuild, backend.MemberList{Online: 4, Total: 5, Rows: []backend.MemberRow{
		{Section: "Online", Count: 4},
		{Member: backend.Member{User: fake.DemoMe, Status: backend.StatusOnline}},
		{Member: backend.Member{User: fake.DemoFriend, Status: backend.StatusIdle, Activity: "Brewing"}},
		{Member: backend.Member{User: backend.User{ID: 7001, Name: "Quill"}, Status: backend.StatusDND}},
		{Section: "Offline", Count: 1},
		{Member: backend.Member{User: backend.User{ID: 7002, Name: "Fern"}, Status: backend.StatusOffline}},
	}})
	h.s.Receive(fake.DemoGeneral, backend.Message{Author: fake.DemoFriend, System: "Marlow started a thread: Release checklist",
		Thread: backend.ThreadRef{ID: fake.DemoThread, Name: "Release checklist"}})
	h.wait("the members", func() bool { return len(h.p.Read(h.m.Members).Rows) == 6 })
	h.see("Second thoughts")
	h.named("Open thread Release checklist")
	h.named("See all threads")
	// The plate of a member stays under the pointer.
	row, ok := h.p.Find("Profile of Marlow")
	if !ok {
		t.Fatal("no row of the member")
	}
	h.p.Move(row.Center())
	h.p.Frame()
	h.shot("server-looks", desktop)

	h.p.Tap("See all threads")
	h.wait("the threads", func() bool { return h.p.Read(h.m.ThreadsOpen) })
	h.p.Key("Escape")
	h.p.Tap("Open thread Release checklist")
	h.wait("the thread", func() bool { return h.p.Read(h.m.Channel) == fake.DemoThread })
}

// TestTopic is the topic in the header: a line of it, drawn with its
// marks, that opens the whole in a dialog.
func TestTopic(t *testing.T) {
	h := ready(t, desktop)
	h.open(fake.DemoDev)
	h.see("Discoverable")
	h.named("Open Channel Topic")
	h.shot("topic-line", desktop)
	h.p.Tap("Open Channel Topic")
	h.wait("the dialog", func() bool { return h.sees(ggui.RoleDialog, "Channel Topic") })
	h.shot("topic-dialog", desktop)
	h.p.Tap("Close")
	h.wait("the dialog to close", func() bool { return !h.sees(ggui.RoleDialog, "Channel Topic") })

	// A channel without a topic has no line to press.
	h.open(fake.DemoRandom)
	h.wait("no topic", func() bool { _, ok := h.p.Find("Open Channel Topic"); return !ok })
}
