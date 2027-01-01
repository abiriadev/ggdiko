package app

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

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

// emojiPage lists a server's emoji, the still ones and those that move.
func emojiPage(m *Model, guild backend.ID) ggui.Widget {
	// How many of each kind a server may have, by its level of boosts.
	slots := [...]int{50, 100, 150, 250}
	level := min(max(m.guildNow(guild).BoostLevel, 0), len(slots)-1)
	table := func(title string, list []backend.Emoji) ggui.Widget {
		rows := []ggui.Widget{
			widget.Text(title + " \u2014 " + strconv.Itoa(slots[level]-len(list)) + " slots available").Size(16).LineHeight(1.25).Weight(ggui.WeightSemibold).Color(strongColor),
			widget.Padding(widget.Row(
				widget.Box(widget.Text("Image").Style(line18).Color(theme.MutedFg)).Width(64),
				widget.Expanded(widget.Text("Name").Style(line18).Color(theme.MutedFg)),
			), 16, 0, 8, 0),
		}
		for _, e := range list {
			name := ":" + e.Name + ":"
			rows = append(rows, thinRule(), widget.Box(widget.Row(
				widget.Box(widget.AsyncImage(emojiURL(e.ID, e.Animated)).Loader(loadImage).Size(32, 32).Fit(ggui.FitContain).Alt(name).
					Placeholder(widget.EmptyBox().Size(32, 32)).Fallback(lucide.ImageOff.Icon().Size(20).Color(subtleColor))).Width(64),
				widget.Expanded(widget.Text(name).Size(16).LineHeight(1.25).NoWrap().Ellipsis()),
				ui.Tooltip(ui.ButtonWith(glyph("pencil", 20).Color(subtleColor), func(u ggui.UI) {
					m.emojiNameDialog(u, "Rename "+name, "Save", e.Name, func(ctx context.Context, s backend.Session, next string) error {
						return s.RenameEmoji(ctx, guild, e.ID, next)
					})
				}).Variant(bareLook).Size(tool32).Name("Rename "+e.Name), "Rename"),
				ui.Tooltip(ui.ButtonWith(glyph("trash", 20).Color(theme.Destructive), func(u ggui.UI) {
					m.confirm(u, "Delete Emoji", []widget.TextSpan{widget.Span("Are you sure you want to delete "), widget.Span(name).Weight(ggui.WeightSemibold),
						widget.Span("? This action cannot be undone.")}, "Delete", func(ggui.UI) {
						m.do("The emoji was not deleted", func(ctx context.Context, s backend.Session) error { return s.DeleteEmoji(ctx, guild, e.ID) }, nil)
					})
				}).Variant(bareLook).Size(tool32).Name("Delete "+e.Name), "Delete"),
			).Gap(4).Align(widget.AlignCenter)).Height(56))
		}
		return widget.Column(rows...).Stretch()
	}
	list := ggui.View(m.Changes, func(int) ggui.Widget {
		var still, moving []backend.Emoji
		for _, e := range m.CustomEmojis(guild) {
			if e.Animated {
				moving = append(moving, e)
			} else {
				still = append(still, e)
			}
		}
		var tables []ggui.Widget
		if len(still) > 0 {
			tables = append(tables, table("Emoji", still))
		}
		if len(moving) > 0 {
			tables = append(tables, table("Animated", moving))
		}
		if len(tables) == 0 {
			return widget.Padding(emptyNote("No Emoji", "Get the party started by uploading an emoji"), 20, 0, 0, 0)
		}
		return widget.Column(tables...).Gap(40).Stretch()
	})
	return widget.Column(
		widget.Column(pageTitle("Emoji", ""),
			widget.Text("Add up to "+strconv.Itoa(slots[level])+" custom emoji that anyone can use in this server. Animated GIF emoji may be used by members with Discord Nitro.").
				Size(16).LineHeight(1.25)).Gap(4).Stretch(),
		widget.Row(ui.Button("Upload Emoji", func(u ggui.UI) {
			m.choosePicture(u, "Choose an emoji", emojiPicture, func(u ggui.UI, file string, picture []byte) {
				m.emojiNameDialog(u, "Upload Emoji", "Upload", nameFromFile(file), func(ctx context.Context, s backend.Session, name string) error {
					return s.AddEmoji(ctx, guild, name, picture)
				})
			})
		}).Size(ui.ButtonLarge).Name("Upload Emoji")),
		widget.Column(thinRule(), list).Gap(44).Stretch(),
	).Gap(20).Stretch()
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
			return widget.Column(
				pageTitle("Audit Log", ""),
				widget.Padding(thinRule(), 20, 0),
				widget.Column(rows...).Gap(8).Stretch(),
			).Stretch()
		})
	})
}

// auditRow is something that was done: who did what and when, and once it
// is opened the details, numbered as Discord has them.
func auditRow(m *Model, e backend.AuditEntry) ggui.Widget {
	name := cmp(e.By.Name, "Discord")
	details := e.Changes
	if e.Reason != "" {
		details = append(slices.Clone(details), "Reason: "+e.Reason)
	}
	mark, ink := lucide.RefreshCw, rgb(0xd9a03c)
	switch verb, _, _ := strings.Cut(e.Text, " "); verb {
	case "created", "added", "invited", "set":
		mark, ink = lucide.Plus, rgb(0x5eb479)
	case "deleted", "removed", "kicked", "banned", "pruned", "revoked":
		mark, ink = lucide.X, rgb(0xf0585a)
	}
	open := ggui.State(false)
	row := []ggui.Widget{
		mark.Icon().Size(24).Color(ink),
		picture(e.By.AvatarURL, name, 40, 20),
		widget.Expanded(widget.Column(
			widget.RichText(widget.Span(name).Color(strongColor), widget.Span(" "+e.Text)).Size(16).LineHeight(1.25),
			widget.Text(m.stamp(e.ID.Time())).Size(14).LineHeight(18.0/14).Color(theme.MutedFg),
		).Stretch()),
	}
	if len(details) > 0 {
		row = append(row, ggui.View(open, func(on bool) ggui.Widget {
			if on {
				return lucide.ChevronDown.Icon().Size(24)
			}
			return lucide.ChevronRight.Icon().Size(24)
		}))
	}
	look := ggui.Map(open, func(on bool) *ui.ButtonVariant {
		if on {
			return rowShown
		}
		return bareLook
	})
	head := ui.ButtonWith(widget.Row(row...).Gap(10).Align(widget.AlignCenter), func(u ggui.UI) {
		if len(details) > 0 {
			u.Set(open, !u.Peek(open))
		}
	}).BindVariant(look).Start().Pad(10, 20, 10, 10).Radius(4).Name(name + " " + e.Text)
	body := ggui.If(open, func() ggui.Widget {
		lines := make([]ggui.Widget, len(details))
		for i, text := range details {
			no := strconv.Itoa(i + 1)
			if len(no) < 2 {
				no = "0" + no
			}
			lines[i] = widget.Row(
				widget.Text(no+" \u2014").Size(12).LineHeight(16.0/12).Weight(ggui.WeightBold).Font(ggui.DefaultMonoFont()).Color(ink).NoWrap(),
				widget.Expanded(widget.Text(text).Size(16).LineHeight(1)),
			).Gap(10).Align(widget.AlignCenter)
		}
		return widget.Padding(widget.Column(lines...).Gap(8).Stretch(), 9, 8, 10, 48)
	})
	return widget.Box(widget.Column(head, body).Stretch()).Pad(4).Radius(8).Fill(theme.Card).Border(1, theme.Border)
}
