package app

import (
	"context"
	"errors"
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
