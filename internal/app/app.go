package app

import (
	"log/slog"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/ui/theme"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// Mount is the whole client as one widget: it makes the model, starts it
// and shows Root under the client's theme. The user's choices are kept in
// the file prefs, or with "" only while the client runs. setup, if not
// nil, sees the model before it starts.
func Mount(connect backend.Connector, tokens TokenStore, prefs string, setup func(*Model)) ggui.Widget {
	return ggui.Component(func(b ggui.Build) ggui.Widget {
		m := NewModel(b.Port(), connect, tokens)
		b.OnCleanup(m.Close)
		saved := DefaultPrefs()
		if prefs != "" {
			m.fromFriends = true
			var err error
			if saved, err = LoadPrefs(prefs); err != nil {
				slog.Warn("reading the settings", "err", err)
			}
		}
		ggui.RunAction(func(u ggui.UI) { m.UsePrefs(u, saved) })
		if setup != nil {
			setup(m)
		}
		host := ggui.CurrentHost()
		m.notes = host
		host.OnNotification(func(r ggui.NotificationResponse) {
			ggui.RunAction(func(u ggui.UI) { m.openNote(u, r.ID) })
		})
		ggui.RunAction(m.Start)
		look := ggui.Combine3(m.ThemeMode, ggui.SystemDark(), m.TextScale, func(choice ThemeChoice, system bool, scale float64) *theme.Theme {
			choice = choice.Resolve(system)
			windowScrim.light.Store(choice == ThemeLight)
			return Theme(choice, scale)
		})
		return provideLook(look, ggui.Component(func(b ggui.Build) ggui.Widget {
			// Watched here, under the theme: ggui takes the window's
			// background from the theme only where no component above it
			// watches anything, and leaves the window white otherwise.
			if prefs != "" {
				shown := ggui.Combine3(m.Guild, m.Channel, m.Page, func(g, c backend.ID, p Page) [3]uint64 {
					return [3]uint64{uint64(g), uint64(c), uint64(p)}
				})
				b.Watch(shown, func(u ggui.UI, _ [3]uint64) ggui.Cleanup {
					m.keepPlace(u)
					return nil
				})
				b.Watch(m.Draft, func(ggui.UI, string) ggui.Cleanup {
					m.keepDraft()
					return nil
				})
				b.Watch(m.Prefs(), func(_ ggui.UI, now Prefs) ggui.Cleanup {
					if !now.equal(saved) {
						saved = now
						if err := SavePrefs(prefs, now); err != nil {
							slog.Warn("saving the settings", "err", err)
						}
					}
					return nil
				})
			}
			if w := ggui.CurrentWindow(); w != nil {
				b.Watch(w.Focused(), func(u ggui.UI, on bool) ggui.Cleanup {
					m.focus(u, on)
					return nil
				})
				b.Watch(m.windowTitle(), func(_ ggui.UI, title string) ggui.Cleanup {
					w.SetTitle(title)
					return nil
				})
				b.Watch(m.pending(), func(_ ggui.UI, n int) ggui.Cleanup {
					w.App().SetBadge(badgeLabel(n))
					return nil
				})
			}
			return Root(m)
		}))
	})
}
