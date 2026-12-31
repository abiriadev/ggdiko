package app

import (
	"context"
	"strconv"
	"strings"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/platform"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

const (
	// cardWidth is how wide a bot's card is, and menuWidth its menus.
	cardWidth = 520
	menuWidth = 340
)

// componentRow draws the components of one message. pressed is what the
// bot was last told of and has not answered.
type componentRow struct {
	m       *Model
	msg     backend.Message
	pressed *ggui.StateValue[string]
	failed  *ggui.StateValue[string]
}

// componentsView is what a bot added to its message: buttons, menus, or
// the whole of what it says.
func componentsView(m *Model, msg backend.Message) ggui.Widget {
	c := &componentRow{m: m, msg: msg, pressed: ggui.State(""), failed: ggui.State("")}
	parts := c.list(msg.Components)
	parts = append(parts, ggui.View(c.failed, func(text string) ggui.Widget {
		if text == "" {
			return ggui.Empty()
		}
		return widget.Text(text).Size(13).Color(theme.Destructive)
	}))
	return widget.Column(parts...).Gap(8).Stretch()
}

func (c *componentRow) list(items []backend.Component) []ggui.Widget {
	out := make([]ggui.Widget, len(items))
	for i, item := range items {
		out[i] = c.view(item)
	}
	return out
}

// tell lets the bot know what was pressed or chosen. One at a time: until
// it answers the message takes no more.
func (c *componentRow) tell(u ggui.UI, item backend.Component, values []string) {
	if u.Peek(c.pressed) != "" {
		return
	}
	u.Set(c.pressed, item.CustomID)
	u.Set(c.failed, "")
	c.m.attempt(func(ctx context.Context, s backend.Session) error { return s.Interact(ctx, c.msg, item, values) },
		func(u ggui.UI, err error) {
			u.Set(c.pressed, "")
			if err != nil {
				u.Set(c.failed, sentence(err))
			}
		})
}

func (c *componentRow) view(item backend.Component) ggui.Widget {
	switch item.Kind {
	case backend.ComponentRow:
		return widget.Wrap(c.list(item.Items)...).Gap(8).RunGap(8)
	case backend.ComponentButton:
		return c.button(item)
	case backend.ComponentSelect:
		return widget.Align(widget.Box(c.menu(item)).Width(menuWidth)).Left()
	case backend.ComponentText:
		b := &bodyBuilder{m: c.m, msg: c.msg}
		return markupBlocks(b, item.Text)
	case backend.ComponentSection:
		body := widget.Expanded(widget.Column(c.list(item.Items)...).Gap(4).Stretch())
		if len(item.Side) == 0 {
			return widget.Row(body)
		}
		side := item.Side[0]
		if side.Kind == backend.ComponentMedia && len(side.Files) > 0 && side.Files[0].Picture.URL != "" && !side.Files[0].Spoiler {
			f := side.Files[0]
			return widget.Row(body, pictureView(f.Picture, f.Name, f.URL, thumbnailSize, thumbnailSize, f.Video)).Gap(12).Align(widget.AlignStart)
		}
		return widget.Row(body, c.view(side)).Gap(12).Align(widget.AlignStart)
	case backend.ComponentMedia, backend.ComponentFile:
		files := make([]ggui.Widget, len(item.Files))
		for i, f := range item.Files {
			if f.Name == "" {
				f.Name = "file"
			}
			files[i] = attachmentView(nil, backend.Message{}, f)
		}
		return widget.Column(files...).Gap(4)
	case backend.ComponentSeparator:
		room := 2.0
		if item.Wide {
			room = 8
		}
		var line ggui.Widget = widget.EmptyBox().Height(1)
		if item.Line {
			line = ui.Divider()
		}
		return widget.Padding(line, room, 0)
	case backend.ComponentContainer:
		return c.card(item)
	}
	return ui.Caption("(ggdiko cannot show this part of the message)")
}

func (c *componentRow) card(item backend.Component) ggui.Widget {
	draw := func() ggui.Widget {
		var content ggui.Widget = widget.Padding(widget.Column(c.list(item.Items)...).Gap(8).Stretch(), 12, 14)
		if item.Color != 0 {
			content = widget.Row(widget.EmptyBox().Width(4).Fill(rgb(item.Color)), widget.Expanded(content)).Stretch()
		}
		return widget.Box(content).MaxWidth(cardWidth).Radius(8).Clip().Fill(theme.Card).Border(1, theme.Border)
	}
	if !item.Spoiler {
		return widget.Align(draw()).Left()
	}
	revealed := ggui.State(false)
	return widget.Align(ggui.View(revealed, func(shown bool) ggui.Widget {
		if shown {
			return draw()
		}
		return ui.Button("Show spoiler", ggui.SetTo(revealed, true)).Secondary()
	})).Left()
}

// webLink reports whether a link of a bot's leads to the web, and not to
// some program on this machine.
func webLink(url string) bool {
	return strings.HasPrefix(url, "https://") || strings.HasPrefix(url, "http://")
}

func (c *componentRow) button(item backend.Component) ggui.Widget {
	label := item.Label
	var face []ggui.Widget
	if item.Emoji.Name != "" || item.Emoji.ID.Valid() {
		face = append(face, emojiGlyph(item.Emoji, 14))
		if label == "" {
			label = emojiName(item.Emoji)
		}
	}
	if item.Label != "" {
		face = append(face, widget.Text(item.Label).Size(14).Weight(ggui.WeightMedium).NoWrap())
	}
	dead := item.Disabled || item.Style == backend.ButtonPremium
	press := func(u ggui.UI) { c.tell(u, item, nil) }
	if item.Style == backend.ButtonLink {
		face = append(face, lucide.ExternalLink.Icon().Size(14))
		dead = dead || !webLink(item.URL)
		press = func(ggui.UI) { _ = platform.OpenURL(item.URL) }
	}
	b := ui.ButtonWith(widget.Row(face...).Gap(6).Align(widget.AlignCenter), press).Name(label)
	switch item.Style {
	case backend.ButtonPrimary:
		b = b.Primary()
	case backend.ButtonSuccess:
		b = b.Variant(successButton)
	case backend.ButtonDanger:
		b = b.Destructive()
	default:
		b = b.Secondary()
	}
	return b.BindDisabled(ggui.Map(c.pressed, func(at string) bool { return dead || at != "" && item.Style != backend.ButtonLink }))
}

func (c *componentRow) menu(item backend.Component) ggui.Widget {
	f := item.Field
	if f.Placeholder == "" {
		f.Placeholder = "Make a selection"
	}
	busy := ggui.Map(c.pressed, func(at string) bool { return item.Disabled || at != "" })
	if f.Kind == backend.FieldChoice && !f.Several() && f.Min == 1 {
		start := ""
		if len(f.Values) > 0 {
			start = f.Values[0]
		}
		chosen := ggui.State(start)
		return ui.Select(chosen).Options(choiceValues(f.Choices)).Format(choiceLabel(f.Choices)).
			Placeholder(f.Placeholder).Name(f.Placeholder).BindDisabled(busy).
			OnChange(func(value string) {
				ggui.RunAction(func(u ggui.UI) { c.tell(u, item, []string{value}) })
			})
	}
	// Any other menu is filled in apart, and sent when it is done.
	label := f.Placeholder
	if n := len(f.Values); n > 0 {
		label = strconv.Itoa(n) + " chosen"
	}
	return ui.ButtonWith(widget.Row(
		widget.Expanded(widget.Text(label).NoWrap().Ellipsis()),
		lucide.ChevronDown.Icon().Size(16).Color(theme.MutedFg),
	).Gap(8).Align(widget.AlignCenter), func(u ggui.UI) {
		ask := f
		ask.Label, ask.Required = "", f.Min > 0
		c.m.present(u, sheet{
			title: f.Placeholder, fields: []backend.Field{ask}, button: "Confirm",
			submit: func(ctx context.Context, s backend.Session, answers backend.Answers) error {
				return s.Interact(ctx, c.msg, item, answers[f.ID])
			},
		})
	}).Outline().Name(f.Placeholder).BindDisabled(busy)
}

// usedLine says above a bot's message who asked for it, and with what, on
// the line that goes up from the bot's picture as from an answer's.
func usedLine(m *Model, msg backend.Message, left float64) ggui.Widget {
	use := msg.Used
	small := func(text string) *widget.TextWidget {
		return widget.Text(text).Size(14).LineHeight(18.0 / 14).NoWrap()
	}
	spine := widget.Padding(widget.SVGFrom(art("reply-spine")).Size(33, 13).Color(replySpine), 9, 4, 0, left+avatarSize/2-1)
	command := widget.Box(widget.Row(
		lucide.Shapes.Icon().Size(10).Color(linkColor),
		widget.Flexible(small(use.Command).Weight(ggui.WeightMedium).Color(linkColor).Ellipsis()),
	).Gap(3).Align(widget.AlignCenter)).Pad(0, 2).Radius(3).Fill(mentionFill)
	who := widget.Row(
		picture(use.User.AvatarURL, use.User.Name, 16, 8),
		widget.Opacity(small(use.User.Name).Weight(ggui.WeightMedium).Color(nameInk(use.User)), 0.64),
	).Gap(4).Align(widget.AlignCenter)
	line := widget.Row(opensProfile(m, use.User, who), small("used"), widget.Flexible(command)).Gap(4).Align(widget.AlignCenter)
	return widget.Row(spine, widget.Expanded(widget.Padding(widget.Box(line).Height(18), 4, 24, 2, 0))).Align(widget.AlignStart)
}

// privateLine is under a message that no one else sees.
func privateLine(m *Model, msg backend.Message) ggui.Widget {
	return widget.Row(
		lucide.Eye.Icon().Size(14).Color(theme.MutedFg),
		ui.Caption("Only you can see this."),
		ui.Button("Dismiss", func(u ggui.UI) {
			// Discord keeps no such message: it is gone once it is not shown.
			m.handle(u, backend.MessageDeleted{ChannelID: msg.ChannelID, ID: msg.ID})
		}).Ghost().Size(ui.ButtonSmall).Name("Dismiss message"),
	).Gap(6).Align(widget.AlignCenter)
}
