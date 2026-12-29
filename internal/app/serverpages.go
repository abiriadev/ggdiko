package app

import (
	"context"
	"errors"
	"strings"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// iconRow shows a server's icon with what can be done about it.
func iconRow(m *Model, guild backend.ID) ggui.Widget {
	shown := ggui.Map(m.Guilds, func(gs []backend.Guild) backend.Guild {
		for _, g := range gs {
			if g.ID == guild {
				return backend.Guild{ID: g.ID, Name: g.Name, IconURL: g.IconURL}
			}
		}
		return backend.Guild{}
	})
	set := func(picture []byte, done string) {
		m.do("The icon was not changed", func(ctx context.Context, s backend.Session) error { return s.SetGuildIcon(ctx, guild, picture) },
			func(u ggui.UI) { ui.Toast(done, "").Success().Show(u) })
	}
	return ggui.View(shown, func(g backend.Guild) ggui.Widget {
		buttons := []ggui.Widget{ui.Button("Change Icon", func(u ggui.UI) {
			m.choosePicture(u, "Choose an icon", iconPicture, func(_ ggui.UI, _ string, picture []byte) { set(picture, "Icon changed") })
		}).Outline()}
		if g.IconURL != "" {
			buttons = append(buttons, ui.Button("Remove Icon", func(u ggui.UI) {
				u.Present(ui.AlertDialog("Remove the icon?", "The server shows its initials instead.").
					Confirm("Remove", func(ggui.UI) { set(nil, "Icon removed") }).Destructive())
			}).Ghost())
		}
		return widget.Row(
			picture(backend.MovingFace(g.IconURL), g.Name, 72, 16),
			widget.Column(widget.Row(buttons...).Gap(8), ui.Caption("Of a picture that is not square, the middle is used.")).Gap(6),
		).Gap(16).Align(widget.AlignCenter)
	})
}

var errEmojiName = errors.New("a name takes 2 to 32 letters, digits or underscores")

// nameFromFile makes a name for an emoji of what a file is called.
func nameFromFile(text string) string {
	text = strings.Map(func(r rune) rune {
		if emojiRune(r) {
			return r
		}
		return '_'
	}, text)
	return cutTo(strings.Trim(text, "_"), 32)
}

func emojiRune(r rune) bool {
	return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_'
}

// emojiNameDialog asks for an emoji's name.
func (m *Model) emojiNameDialog(u ggui.UI, title, button, now string, save func(context.Context, backend.Session, string) error) {
	m.present(u, sheet{
		title: title, button: button,
		fields: []backend.Field{{ID: "name", Label: "Name", Description: "It is written between colons, like :tea:.",
			Kind: backend.FieldText, Required: true, MaxLength: 32, Values: []string{now}}},
		submit: func(ctx context.Context, s backend.Session, a backend.Answers) error {
			name := strings.Trim(answered(a, "name"), ":")
			if len(name) < 2 || strings.ContainsFunc(name, func(r rune) bool { return !emojiRune(r) }) {
				return errEmojiName
			}
			return save(ctx, s, name)
		},
	})
}

// emojiPage lists a server's emoji.
func emojiPage(m *Model, guild backend.ID) ggui.Widget {
	list := ggui.View(m.Changes, func(int) ggui.Widget {
		all := m.CustomEmojis(guild)
		if len(all) == 0 {
			return ui.Caption("There are no emoji.")
		}
		rows := make([]ggui.Widget, len(all))
		for i, e := range all {
			name := ":" + e.Name + ":"
			rows[i] = widget.Padding(widget.Row(
				widget.AsyncImage(emojiURL(e.ID, e.Animated)).Loader(loadImage).Size(32, 32).Fit(ggui.FitContain).Alt(name).
					Placeholder(widget.EmptyBox().Size(32, 32)).Fallback(lucide.ImageOff.Icon().Size(20).Color(theme.MutedFg)),
				widget.Expanded(widget.Text(name).NoWrap().Ellipsis()),
				ui.Button("Rename", func(u ggui.UI) {
					m.emojiNameDialog(u, "Rename "+name, "Save", e.Name, func(ctx context.Context, s backend.Session, next string) error {
						return s.RenameEmoji(ctx, guild, e.ID, next)
					})
				}).Outline().Size(ui.ButtonSmall).Name("Rename "+e.Name),
				ui.Button("Delete", func(u ggui.UI) {
					u.Present(ui.AlertDialog("Delete "+name+"?", "Messages that use it show its name instead.").
						Confirm("Delete", func(ggui.UI) {
							m.do("The emoji was not deleted", func(ctx context.Context, s backend.Session) error { return s.DeleteEmoji(ctx, guild, e.ID) }, nil)
						}).Destructive())
				}).Outline().Size(ui.ButtonSmall).Name("Delete "+e.Name),
			).Gap(10).Align(widget.AlignCenter), 4, 14, 4, 0)
		}
		return widget.Scroll(widget.Column(rows...).Stretch())
	})
	return widget.Column(
		widget.Row(widget.Expanded(ui.Caption("Large pictures are made smaller. A GIF can take up to 256 KB.")),
			ui.Button("Upload Emoji", func(u ggui.UI) {
				m.choosePicture(u, "Choose an emoji", emojiPicture, func(u ggui.UI, file string, picture []byte) {
					m.emojiNameDialog(u, "Upload Emoji", "Upload", nameFromFile(file), func(ctx context.Context, s backend.Session, name string) error {
						return s.AddEmoji(ctx, guild, name, picture)
					})
				})
			}).Size(ui.ButtonSmall),
		).Align(widget.AlignCenter),
		widget.Expanded(list),
	).Gap(8).Stretch()
}

// auditLog is what the audit log's page has to show.
type auditLog struct {
	loading bool
	err     string
	list    []backend.AuditEntry
	more    bool // there may be earlier ones
}

// auditPage lists what was done to a server, the latest first.
func auditPage(m *Model, guild backend.ID) ggui.Widget {
	return ggui.Component(func(ggui.Build) ggui.Widget {
		state := ggui.State(auditLog{loading: true}).WithEqual(func(a, b auditLog) bool { return false })
		have := auditLog{}
		load := func() {
			var before backend.ID
			if n := len(have.list); n > 0 {
				before = have.list[n-1].ID
			}
			var got []backend.AuditEntry
			m.attempt(func(ctx context.Context, s backend.Session) (err error) {
				got, err = s.AuditLog(ctx, guild, before)
				return err
			}, func(u ggui.UI, err error) {
				have.err = ""
				if err != nil {
					have.err = sentence(err)
				} else {
					have.list, have.more = append(have.list, got...), len(got) == backend.AuditPageSize
				}
				u.Set(state, have)
			})
		}
		load()
		again := func(u ggui.UI) {
			next := have
			next.loading, next.err = true, ""
			u.Set(state, next)
			load()
		}
		return ggui.View(state, func(st auditLog) ggui.Widget {
			rows := make([]ggui.Widget, 0, len(st.list)+1)
			for _, e := range st.list {
				rows = append(rows, auditRow(m, e))
			}
			switch {
			case st.loading:
				rows = append(rows, widget.Row(ui.Spinner().Size(14).Name("Loading list"), ui.Caption("Loading...")).Gap(8))
			case st.err != "":
				rows = append(rows, widget.Text(st.err).Color(theme.Destructive), widget.Row(ui.Button("Retry", again).Outline()))
			case st.more:
				rows = append(rows, widget.Row(ui.Button("Show Earlier", again).Outline().Size(ui.ButtonSmall)))
			case len(rows) == 0:
				rows = append(rows, ui.Caption("Nothing was done yet."))
			}
			return widget.Scroll(widget.Padding(widget.Column(rows...).Gap(14).Stretch(), 0, 14, 0, 0))
		})
	})
}

func auditRow(m *Model, e backend.AuditEntry) ggui.Widget {
	name := cmp(e.By.Name, "Discord")
	lines := []ggui.Widget{
		widget.Text(name + " " + e.Text),
		ui.Caption(m.stamp(e.ID.Time())),
	}
	for _, c := range e.Changes {
		lines = append(lines, widget.Text(c).Size(13).Color(theme.MutedFg))
	}
	if e.Reason != "" {
		lines = append(lines, widget.Text("Reason: "+e.Reason).Size(13).Color(theme.MutedFg))
	}
	return widget.Row(picture(e.By.AvatarURL, name, 32, 16), widget.Expanded(widget.Column(lines...).Gap(2).Stretch())).Gap(10).Align(widget.AlignStart)
}
