package app

import (
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/backend/fake"
)

func TestSettingsAreKept(t *testing.T) {
	path := filepath.Join(t.TempDir(), "deep", "settings.json")
	h := startWith(t, goodToken, path, desktop)
	h.p.Do(func(u ggui.UI) {
		u.Set(h.m.ThemeMode, ThemeLight)
		u.Set(h.m.TextScale, 1.25)
		h.m.ToggleFolder(u, 9)
		u.Toggle(h.m.ShowMembers)
	})
	h.wait("the file", func() bool {
		p, err := LoadPrefs(path)
		p.Left = nil // where the account is, which is not chosen
		return err == nil && p.equal(func() Prefs {
			want := DefaultPrefs()
			want.Theme, want.TextScale, want.OpenFolders, want.HideMembers = ThemeLight, 1.25, []int64{9}, true
			return want
		}())
	})
	again := startWith(t, goodToken, path, desktop)
	if got := again.p.Read(again.m.Prefs()); got.TextScale != 1.25 || got.Theme != ThemeLight || !got.HideMembers {
		t.Errorf("the next run has %+v", got)
	}
}

// The window is cleared to the theme's background, with the settings kept
// in a file as they are in the real client.
func TestWindowBackground(t *testing.T) {
	h := startWith(t, goodToken, filepath.Join(t.TempDir(), "settings.json"), desktop)
	for _, mode := range []ThemeChoice{ThemeDark, ThemeLight, ThemeOnyx, ThemeAsh} {
		h.p.Set(h.m.ThemeMode, mode)
		h.p.Frame()
		if got, want := h.p.SurfaceEnv().Background(), Theme(mode, 1).Bg; got != want {
			t.Errorf("%s: the window's background is %v, want %v", mode, got, want)
		}
	}
}

func TestOddSettingsAreFixed(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	for _, text := range []string{`{"theme":"pink","text_scale":90}`, `not json`} {
		os.WriteFile(path, []byte(text), 0o600)
		if p, _ := LoadPrefs(path); !p.equal(DefaultPrefs()) {
			t.Errorf("%s gave %+v", text, p)
		}
	}
}

func TestLook(t *testing.T) {
	h := ready(t, desktop)
	h.open(fake.DemoDev)
	h.see("ggui v0.36 is out")
	h.p.Tap("Settings")
	h.shot("settings", desktop)
	h.p.Do(func(u ggui.UI) { u.Set(h.m.ThemeMode, ThemeLight) })
	h.shot("settings-light", desktop)
	h.p.Key("escape")
	h.shot("light", desktop)
	h.p.Do(func(u ggui.UI) { u.Set(h.m.TextScale, 1.5) })
	h.shot("large", desktop)
	h.p.Tap("Settings")
	h.shot("large-settings", desktop)
}

func TestTextScaleReachesTheText(t *testing.T) {
	scale := ggui.State(1.0)
	var got float64
	p := ggui.NewProbe(provideLook(
		ggui.Map(scale, func(s float64) *theme.Theme { return Theme(ThemeDark, s) }),
		ggui.WithEnv(func(env ggui.Env) ggui.Env { got = env.TextScale(); return env }, widget.Text("x")),
	), ggui.Size{W: 100, H: 50})
	defer p.Close()
	for _, want := range []float64{1.5, 0.8, 1} {
		p.Set(scale, want)
		p.Frame()
		if got != want {
			t.Errorf("scale = %v, want %v", got, want)
		}
	}
}

func TestOwnStatus(t *testing.T) {
	h := ready(t, desktop)
	h.p.Tap("Account")
	h.named("Edit Profile")
	h.shot("account-menu", desktop)
	h.p.Tap("Status")
	h.shot("status-menu", desktop)
	h.p.Tap("Do Not Disturb")
	h.p.Tap("For 1 Hour")
	h.wait("the status", func() bool { return h.p.Read(h.m.Self).Status == backend.StatusDND })
	h.p.Do(func(u ggui.UI) { h.m.SetCustomStatus(u, "Making tea") })
	h.see("Making tea")
	h.shot("custom-status", desktop)
	h.p.Do(h.m.customStatusDialog)
	h.named("Save status")
	h.shot("custom-status-dialog", desktop)
	h.p.Tap("Clear")
	h.wait("the line to go", func() bool { return h.p.Read(h.m.Self).Custom == "" })
}

// The pages of the settings, and what the choices of Appearance do.
func TestAppearance(t *testing.T) {
	h := ready(t, desktop)
	h.open(fake.DemoDev)
	h.see("ggui v0.36 is out")
	h.p.Tap("Settings")
	h.shot("settings-account", desktop)
	for _, page := range []string{pageAccessibility, pageNotifications, pageTime, pageAppearance} {
		h.p.Tap(page)
		h.named(page)
		h.shot("settings-"+strings.ToLower(strings.ReplaceAll(page, " & ", "-")), desktop)
	}
	h.p.Tap("Onyx theme")
	if got := h.p.Read(h.m.ThemeMode); got != ThemeOnyx {
		t.Errorf("the theme is %q after choosing Onyx", got)
	}
	h.shot("settings-onyx", desktop)
	h.p.Key("escape")
	for _, c := range []ThemeChoice{ThemeLight, ThemeAsh, ThemeDark, ThemeOnyx} {
		h.p.Set(h.m.ThemeMode, c)
		h.shot("theme-"+string(c), desktop)
	}
	h.p.Set(h.m.ThemeMode, ThemeDark)

	shape := func(change func(*Shape)) {
		t.Helper()
		h.p.Do(func(u ggui.UI) {
			s := u.Peek(h.m.Shape)
			change(&s)
			u.Set(h.m.Shape, s)
		})
		h.see("ggui v0.36 is out")
	}
	if _, ok := h.p.FindText("11:37 AM"); !ok {
		t.Error("no time on a clock of 12 hours")
	}
	shape(func(s *Shape) { s.Hour24 = true })
	if _, ok := h.p.FindText("11:37"); !ok {
		t.Error("no time on a clock of 24 hours")
	}
	shape(func(s *Shape) { s.Density = DensityCompact; s.FontSize = 14; s.GroupGap = 4 })
	h.shot("shape-dense", desktop)
	shape(func(s *Shape) { s.Density = DensitySpacious; s.FontSize = 18; s.GroupGap = 24 })
	h.shot("shape-spacious", desktop)
	shape(func(s *Shape) { *s = defaultShape; s.layOut(true) })
	if gap := h.p.Read(h.m.Shape).GroupGap; gap != 0 {
		t.Errorf("runs of compact messages stand %v apart", gap)
	}
	h.shot("shape-compact", desktop)
	shape(func(s *Shape) { s.CompactAvatars = true })
	h.shot("shape-compact-avatars", desktop)
	shape(func(s *Shape) { s.layOut(false) })
	if got := h.p.Read(h.m.Shape).GroupGap; got != defaultShape.GroupGap {
		t.Errorf("runs of messages stand %v apart again", got)
	}
}

// Enter sends; the button that does is a choice.
func TestSendButtonIsChosen(t *testing.T) {
	h := startWith(t, goodToken, filepath.Join(t.TempDir(), "settings.json"), desktop)
	h.p.Tap("Maple Lodge")
	h.wait("messages", func() bool { return len(h.p.Read(h.m.Messages)) > 0 })
	h.p.Frame()
	if _, ok := h.p.Find("Send"); ok {
		t.Error("a button to send, though none was chosen")
	}
	h.p.Do(func(u ggui.UI) {
		s := u.Peek(h.m.Shape)
		s.SendButton = true
		u.Set(h.m.Shape, s)
		// It can be pressed once there is something to send.
		u.Set(h.m.Draft, "hello")
	})
	h.named("Send")
}

// The field over the pages of the settings finds a page by what is on it.
func TestSettingsAreFound(t *testing.T) {
	h := ready(t, desktop)
	h.p.Tap("Settings")
	h.named(pageTime)
	h.p.Tap("Search settings")
	h.p.Text("density")
	h.named(pageAccessibility)
	h.wait("the other pages to go", func() bool {
		_, ok := h.p.Find(pageTime)
		return !ok
	})
	h.p.Tap(pageAccessibility)
	h.named("Text size in chat")
}

func TestDiscordLink(t *testing.T) {
	for url, want := range map[string][3]backend.ID{
		"https://discord.com/channels/1/2/3":           {1, 2, 3},
		"https://discord.com/channels/1/2":             {1, 2, 0},
		"https://canary.discord.com/channels/10/20/30": {10, 20, 30},
		"https://discordapp.com/channels/1/2/":         {1, 2, 0},
	} {
		g, c, m, ok := discordLink(url)
		if got := [3]backend.ID{g, c, m}; !ok || got != want {
			t.Errorf("%s = %v, %v; want %v", url, got, ok, want)
		}
	}
	for _, url := range []string{"https://discord.com/channels/@me/2", "https://example.com/channels/1/2", "https://discord.com/channels/1/2/3/4", "https://discord.com/invite/abc"} {
		if _, _, _, ok := discordLink(url); ok {
			t.Errorf("%s was read as a place", url)
		}
	}
}

// The choices Discord keeps for the account are made in the settings, told
// to the session, and shape what is shown.
func TestAccountOptions(t *testing.T) {
	h := ready(t, desktop)
	h.s.Receive(fake.DemoGeneral, backend.Message{Author: fake.DemoFriend, Content: "a secret: ||the butler||",
		Reactions: []backend.Reaction{{Emoji: backend.Emoji{Name: "\U0001F44D"}, Count: 2}}})
	h.named("Spoiler")
	reaction := func() bool {
		_, ok := h.p.Find("\U0001F44D 2")
		return ok
	}
	h.p.Frame()
	if !reaction() {
		t.Fatal("no reaction under the message")
	}

	h.p.Tap("Settings")
	for _, page := range []string{pageMessaging, pageSystem, pageActivity, pageDeveloper, pageAccessibility, pageAppearance} {
		h.p.Tap(page)
		h.named(page)
		h.shot("options-"+strings.ToLower(strings.ReplaceAll(strings.ReplaceAll(page, " & ", "-"), " ", "-")), desktop)
	}
	h.p.Scroll(ggui.Pt(desktop.W*2/3, desktop.H/2), ggui.Pt(0, -10))
	h.p.Tap("When uploaded directly to Discord")
	h.wait("the session to be told", func() bool { return !h.s.Options().Uploaded })
	h.p.Do(func(u ggui.UI) {
		h.m.SetOptions(u, func(o *backend.Options) { o.Reactions = false })
		s := u.Peek(h.m.Shape)
		s.OpenSpoilers = true
		u.Set(h.m.Shape, s)
	})
	h.p.Key("escape")
	h.wait("the reaction to go", func() bool { return !reaction() })
	if reaction() {
		t.Error("a reaction, though they are not to show")
	}
	if _, ok := h.p.Find("Spoiler"); ok {
		t.Error("a spoiler is still covered")
	}

	// Without developer mode a menu does not offer the ID.
	h.p.Do(func(u ggui.UI) { h.m.SetOptions(u, func(o *backend.Options) { o.Developer = false }) })
	h.wait("developer mode to go", func() bool { return !h.s.Options().Developer && !h.m.shape.opts.Developer })
	var entries []ui.MenuEntry
	h.p.Do(func(u ggui.UI) { entries = h.m.channelEntries(u.Peek(h.m.Current)) })
	if last := entries[len(entries)-1]; last == ui.MenuSeparator() {
		t.Error("the menu ends in a line")
	}
	h.p.Do(func(u ggui.UI) { h.m.SetOptions(u, func(o *backend.Options) { o.Developer = true }) })
	h.wait("developer mode", func() bool { return h.s.Options().Developer && h.m.shape.opts.Developer })
	var more []ui.MenuEntry
	h.p.Do(func(u ggui.UI) { more = h.m.channelEntries(u.Peek(h.m.Current)) })
	if len(more) != len(entries)+2 {
		t.Errorf("developer mode adds %d entries, want 2", len(more)-len(entries))
	}
}

func TestEmoticons(t *testing.T) {
	for text, want := range map[string]string{
		"hi :)":          "hi \U0001F642",
		"<3":             "\u2764\uFE0F",
		"see http://a:)": "see http://a:)",
		"`:)` and :D":    "`:)` and \U0001F604",
		"```\n:)\n```":   "```\n:)\n```",
		"a `b :) c` :(":  "a `b :) c` \U0001F626",
	} {
		if got := emoticons(text); got != want {
			t.Errorf("emoticons(%q) = %q, want %q", text, got, want)
		}
	}
}

// The devices of a call are chosen in the settings, and the session told.
func TestSoundIsChosen(t *testing.T) {
	h := ready(t, desktop)
	h.p.Tap("Settings")
	h.p.Tap(pageVoice)
	h.named("Microphone")
	h.wait("the devices", func() bool { _, ok := h.p.FindText("Default (Built-in Microphone)"); return ok })
	h.shot("settings-voice", desktop)
	h.p.Do(func(u ggui.UI) {
		u.Set(soundField(h.m, func(p SoundPrefs) string { return p.Speaker }, func(p *SoundPrefs, v string) { p.Speaker = v }), "out-2")
		u.Set(soundField(h.m, func(p SoundPrefs) float64 { return p.Volume }, func(p *SoundPrefs, v float64) { p.Volume = v }), 1.5)
	})
	if got := h.s.Sound(); got.Speaker != "out-2" || got.Volume != 1.5 || got.Mic != "" {
		t.Errorf("the session was told %+v", got)
	}
	h.p.Tap("Echo Cancellation")
	h.wait("the echo to be kept", func() bool { return h.s.Sound().KeepEcho })
}

func TestSettingsSections(t *testing.T) {
	h := ready(t, desktop)
	h.p.Tap("Settings")
	h.p.Tap(pageAppearance)
	// The list names the sections of the page, and goes to them.
	h.named("Section Messages")
	place := func(text string) float64 {
		f, ok := h.p.FindText(text)
		if !ok {
			return -1
		}
		return f.Rect.Origin.Y
	}
	before := place("Show images, videos, and lolcats...")
	h.p.Tap("Section Messages")
	h.wait("the section", func() bool { at := place("Show images, videos, and lolcats..."); return at > 0 && at < before-100 })
	h.shot("settings-section", desktop)
	// A page leads to the one with more of the same.
	h.p.Tap("Section Theme")
	h.wait("the top", func() bool { return place("Show images, videos, and lolcats...") == before })
	h.p.Tap("Go to Accessibility")
	h.see("Text size in chat")

	// Everyone may ask to be friends only if the others may.
	h.p.Tap(pageMessaging)
	h.p.Tap("Section Friend Requests")
	h.p.Tap("Server members")
	h.wait("the choice", func() bool { o := h.s.Options(); return !o.AskMembers && !o.AskAnyone && o.AskFriendsOf })
	h.p.Tap("Everyone")
	h.wait("everyone", func() bool { o := h.s.Options(); return o.AskMembers && o.AskAnyone && o.AskFriendsOf })

	// Those who are blocked are let go here.
	h.p.Tap("Section Ignore & Block")
	h.shot("settings-blocked", desktop)
	h.p.Tap("Unblock Spam Bot")
	h.wait("the account to go", func() bool { return !h.has("Unblock Spam Bot") })
}

func TestTimeFormat(t *testing.T) {
	for locale, want := range map[string]bool{
		"": false, "C.UTF-8": false, "en_US.UTF-8": false, "ko_KR.UTF-8": false, "de_DE.UTF-8": true, "de_DE@euro": true, "fr_CA": true,
	} {
		if got := usesHour24(locale); got != want {
			t.Errorf("%q: 24 hours = %v, want %v", locale, got, want)
		}
	}
	h := ready(t, desktop)
	h.p.Tap("Settings")
	h.p.Tap(pageTime)
	if s := h.p.Read(h.m.Shape); s.Hour24 || s.Hour12 {
		t.Error("the clock is not left to the place at first")
	}
	h.p.Tap("24-hour")
	h.wait("a clock of 24 hours", func() bool { return h.p.Read(h.m.Shape).clock() == "15:04" })
	h.p.Tap("12-hour")
	h.wait("a clock of 12 hours", func() bool { s := h.p.Read(h.m.Shape); return s.Hour12 && s.clock() == "3:04 PM" })
	h.shot("settings-time", desktop)
	h.p.Tap("Auto")
	h.wait("the place's clock", func() bool { s := h.p.Read(h.m.Shape); return !s.Hour24 && !s.Hour12 })
	h.p.Tap(pageAccessibility)
	h.p.Settle(time.Second)
	h.p.Tap("Section Color & Contrast")
	h.p.Settle(time.Second)
	h.shot("settings-contrast", desktop)
	h.p.Tap("Go to " + pageAppearance)
	h.wait("the page about looks", func() bool { return h.p.Read(h.m.settingsAt) == pageAppearance })
}

// Dark sidebar is offered in Light alone, and leaves the chat as it is.
func TestDarkSidebar(t *testing.T) {
	h := ready(t, roomy)
	h.settings("Appearance")
	h.see("Default Themes")
	h.gone("Dark sidebar")
	h.p.Do(func(u ggui.UI) { u.Set(h.m.ThemeMode, ThemeLight) })
	h.see("Dark sidebar")
	h.shot("dark-sidebar-row", roomy)
	h.p.Tap("Dark sidebar")
	h.p.Key("escape")
	if p := h.p.Read(h.m.Prefs()); !p.DarkSide || p.Theme != ThemeLight {
		t.Errorf("kept as %+v", p)
	}
	img := h.picture(roomy)
	// The channels are Ash, the chat is as it was.
	if got, want := color.NRGBAModel.Convert(img.At(150, 600)), color.NRGBAModel.Convert(looks[ThemeAsh].sidebar); got != want {
		t.Errorf("the ground of the channels is %v, want %v", got, want)
	}
	if got, want := color.NRGBAModel.Convert(img.At(700, 50)), color.NRGBAModel.Convert(looks[ThemeLight].chat); got != want {
		t.Errorf("the ground of the chat is %v, want %v", got, want)
	}
	h.shot("dark-sidebar", roomy)
}

// The settings are no wider than Discord's, keep clear of the strip over the
// client in a large window, and fill a small one.
func TestSettingsRoom(t *testing.T) {
	h := ready(t, roomy)
	h.settings("Appearance")
	at := func(w, high float64) ggui.Point {
		h.shot("settings-room", ggui.Sz(w, high))
		found, ok := h.p.FindText("Edit Profiles")
		if !ok {
			t.Fatal("no settings")
		}
		return found.Rect.Origin
	}
	usual := at(1280, 1000)
	if d := at(1920, 1080).Sub(usual); d != ggui.Pt(220, 32) {
		t.Errorf("in a large window they begin %v further", d)
	}
	if d := at(1000, 800).Sub(usual); d != ggui.Pt(-41, -9) {
		t.Errorf("in a small window they begin %v further", d)
	}
}

// The times beside the names keep to the size of what is said.
func TestTimesGrow(t *testing.T) {
	h := ready(t, roomy)
	tall := func() float64 {
		h.shot("times", roomy)
		found, ok := h.p.FindText("12:34 PM")
		if !ok {
			t.Fatal("no time")
		}
		return found.Rect.Size.W
	}
	usual := tall()
	h.p.Do(func(u ggui.UI) {
		s := u.Peek(h.m.Shape)
		s.FontSize = 20
		u.Set(h.m.Shape, s)
	})
	if got := tall() / usual; got < 1.2 || got > 1.3 {
		t.Errorf("a time is %v of what it was", got)
	}
}

// Without the styles of names, one on a profile is drawn as any other.
func TestPlainNameStyles(t *testing.T) {
	h := ready(t, longWindow)
	h.settings("Accessibility")
	h.p.Tap("Display Name Styles")
	h.shot("accessibility", longWindow)
	if !h.p.Read(h.m.Prefs()).PlainStyles {
		t.Error("not kept")
	}
	styled := backend.Profile{NameStyle: backend.NameStyle{Font: 3}}
	if got := h.p.Read(h.m.Shape).styleOf(styled); !got.Equal(backend.NameStyle{}) {
		t.Errorf("the name is drawn as %+v", got)
	}
	if got := defaultShape.styleOf(styled); !got.Equal(styled.NameStyle) {
		t.Errorf("with them it is drawn as %+v", got)
	}
}
