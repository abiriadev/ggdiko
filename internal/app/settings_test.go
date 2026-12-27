package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/backend/fake"
)

func TestSettingsAreKept(t *testing.T) {
	path := filepath.Join(t.TempDir(), "deep", "settings.json")
	h := startWith(t, goodToken, path, desktop)
	if _, err := os.Stat(path); err == nil {
		t.Error("the settings were written before anything was chosen")
	}
	h.p.Do(func(u ggui.UI) {
		u.Set(h.m.ThemeMode, theme.ModeLight)
		u.Set(h.m.TextScale, 1.25)
		h.m.ToggleFolder(u, 9)
		u.Toggle(h.m.ShowMembers)
	})
	h.wait("the file", func() bool {
		p, err := LoadPrefs(path)
		return err == nil && p.equal(Prefs{Theme: theme.ModeLight, TextScale: 1.25, OpenFolders: []int64{9}, HideMembers: true})
	})
	again := startWith(t, goodToken, path, desktop)
	if got := again.p.Read(again.m.Prefs()); got.TextScale != 1.25 || got.Theme != theme.ModeLight || !got.HideMembers {
		t.Errorf("the next run has %+v", got)
	}
}

// The window is cleared to the theme's background, with the settings kept
// in a file as they are in the real client.
func TestWindowBackground(t *testing.T) {
	h := startWith(t, goodToken, filepath.Join(t.TempDir(), "settings.json"), desktop)
	for _, mode := range []theme.Mode{theme.ModeDark, theme.ModeLight, theme.ModeDark} {
		h.p.Set(h.m.ThemeMode, mode)
		h.p.Frame()
		if got, want := h.p.SurfaceEnv().Background(), Theme(mode == theme.ModeDark, 1).Bg; got != want {
			t.Errorf("%s: the window's background is %v, want %v", mode, got, want)
		}
	}
}

func TestOddSettingsAreFixed(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	for _, text := range []string{`{"theme":"pink","text_scale":90}`, `not json`} {
		os.WriteFile(path, []byte(text), 0o600)
		if p, _ := LoadPrefs(path); !p.equal(Prefs{}.fixed()) {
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
	h.p.Do(func(u ggui.UI) { u.Set(h.m.ThemeMode, theme.ModeLight) })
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
		ggui.Map(scale, func(s float64) *theme.Theme { return Theme(true, s) }),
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
	h.shot("account-menu", desktop)
	h.p.Tap("Do Not Disturb")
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
