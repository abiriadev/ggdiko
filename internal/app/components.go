package app

import (
	"context"
	"slices"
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
	cardWidth             = 600
	menuWidth, menuHeight = 400, 40
	// cardInner is how wide what is in a card is.
	cardInner = cardWidth - 2*17
	// sectionPicture is the side of the picture beside a section, which is
	// cut to a square.
	sectionPicture = 85
	// componentGap is between the rows under a message.
	componentGap = 6
)

// componentSize is how large a bot's button is.
var componentSize = ui.NewVariant("component", func(*theme.Theme) ui.ButtonSize {
	return ui.ButtonSize{Height: 32, Pad: ggui.Insets(0, 12), Radius: 8}
})

// menuButton is a bot's menu that is filled in apart: it looks as one that
// opens where it is.
var menuButton = ui.NewVariant("component-menu", func(t *theme.Theme) ui.ButtonStyle {
	return ui.ButtonStyle{Fill: t.Input, Hover: t.Input, Label: t.MutedFg, Border: t.InputBorder}
})

// componentRow draws the components of one message. pressed is what the
// bot was last told of and has not answered.
type componentRow struct {
	m       *Model
	msg     backend.Message
	pressed *ggui.StateValue[string]
	failed  *ggui.StateValue[string]
	// boxed is whether what is drawn is in a box.
	boxed bool
	// preview is whether it is all the preview of a link.
	preview bool
}

// componentsView is what a bot added to its message: buttons, menus, or
// the whole of what it says.
func componentsView(m *Model, msg backend.Message) ggui.Widget { return componentsIn(m, msg, false) }

// componentsIn draws them as part of the message, or as the preview of a
// link in it.
func componentsIn(m *Model, msg backend.Message, preview bool) ggui.Widget {
	c := &componentRow{m: m, msg: msg, preview: preview, pressed: ggui.State(""), failed: ggui.State("")}
	parts := c.list(msg.Components)
	parts = append(parts, ggui.View(c.failed, func(text string) ggui.Widget {
		if text == "" {
			return ggui.Empty()
		}
		return widget.Text(text).Size(13).Color(theme.Destructive)
	}))
	return widget.Column(parts...).Gap(componentGap).Stretch()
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
		return widget.Align(widget.Box(widget.Styled(c.menu(item)).Size(16)).Width(menuWidth).Height(menuHeight)).Left()
	case backend.ComponentText:
		b := &bodyBuilder{m: c.m, msg: c.msg, boxed: c.boxed}
		if c.boxed {
			b.size = c.m.shape.FontSize * cardText / 16
		}
		return markupBlocks(b, item.Text)
	case backend.ComponentSection:
		body := widget.Expanded(widget.Column(c.list(item.Items)...).Gap(4).Stretch())
		if len(item.Side) == 0 {
			return widget.Row(body)
		}
		side := item.Side[0]
		if side.Kind == backend.ComponentMedia && len(side.Files) > 0 && side.Files[0].Picture.URL != "" && !side.Files[0].Spoiler {
			f := side.Files[0]
			return widget.Row(body, pictureWith(f.Picture, f.Name, sectionPicture, sectionPicture, f.Video, 8, func(ggui.UI) { _ = platform.OpenURL(f.URL) })).Gap(12).Align(widget.AlignStart)
		}
		return widget.Row(body, c.view(side)).Gap(12).Align(widget.AlignStart)
	case backend.ComponentMedia, backend.ComponentFile:
		files := slices.Clone(item.Files)
		for i := range files {
			if files[i].Name == "" {
				files[i].Name = "file"
			}
		}
		return c.media(files)
	case backend.ComponentSeparator:
		room := 2.0
		if item.Wide {
			room = 8
		}
		var line ggui.Widget = widget.EmptyBox().Height(1)
		if item.Line {
			line = widget.EmptyBox().Height(1).Fill(dayLine)
		}
		return widget.Padding(line, room, 0)
	case backend.ComponentContainer:
		return c.card(item)
	}
	return ui.Caption("(ggdiko cannot show this part of the message)")
}

// media shows files as those of a message, as wide as a card's inside.
func (c *componentRow) media(files []backend.Attachment) ggui.Widget {
	for _, f := range files {
		if f.Picture.URL == "" {
			return attachmentsView(nil, backend.Message{}, files)
		}
	}
	show := func(f backend.Attachment, w, h float64, cut bool) ggui.Widget {
		return coveredView(nil, f, w, h, attachedPicture(nil, backend.Message{}, f, w, h, cut))
	}
	if len(files) == 1 {
		w, h := fitWithin(files[0].Picture.Width, files[0].Picture.Height, cardInner, mediaMaxHeight)
		return widget.Padding(widget.Align(show(files[0], w, h, false)).Left(), 0, 0, 3, 0)
	}
	cells := make([]cell, len(files))
	for i, f := range files {
		cells[i] = func(w, h float64) ggui.Widget { return show(f, w, h, true) }
	}
	return mosaic(cells, cardInner, cardWidth)
}

func (c *componentRow) card(item backend.Component) ggui.Widget {
	in := *c
	in.boxed = true
	c = &in
	draw := func() ggui.Widget {
		var content ggui.Widget = widget.Padding(widget.Column(c.list(item.Items)...).Gap(8).Stretch(), 16)
		if item.Color != 0 {
			bar := widget.Row(widget.EmptyBox().Width(4).Fill(rgb(item.Color))).Stretch()
			content = widget.Stack(content).Over(bar)
		}
		box := widget.Box(content).MaxWidth(cardWidth).Radius(8).Clip().Fill(theme.Card).Border(1, cardLine)
		if c.preview {
			return withEmbedCross(c.m, c.msg, box)
		}
		return box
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
		face = append(face, pictureOf(item.Emoji, 19))
		if label == "" {
			label = emojiName(item.Emoji)
		}
	}
	if item.Label != "" {
		face = append(face, widget.Text(item.Label).Size(14).LineHeight(18.0/14).Weight(ggui.WeightMedium).NoWrap())
	}
	// In a forward they are only to look at.
	dead := item.Disabled || item.Style == backend.ButtonPremium || c.msg.Forwarded && item.Style != backend.ButtonLink
	press := func(u ggui.UI) { c.tell(u, item, nil) }
	if item.Style == backend.ButtonLink {
		face = append(face, widget.Padding(lucide.ExternalLink.Icon().Size(16), 0, 0, 0, 4))
		dead = dead || !webLink(item.URL)
		press = func(ggui.UI) { _ = platform.OpenURL(item.URL) }
	}
	b := ui.ButtonWith(widget.Row(face...).Gap(4).Align(widget.AlignCenter), press).Name(label).Size(componentSize)
	switch item.Style {
	case backend.ButtonPrimary:
		b = b.Primary()
	case backend.ButtonSuccess:
		b = b.Variant(successButton)
	case backend.ButtonDanger:
		b = b.Destructive()
	default:
		b = b.Variant(cardButton)
	}
	return b.BindDisabled(ggui.Map(c.pressed, func(at string) bool { return dead || at != "" && item.Style != backend.ButtonLink }))
}

func (c *componentRow) menu(item backend.Component) ggui.Widget {
	f := item.Field
	if f.Placeholder == "" {
		f.Placeholder = "Make a selection"
	}
	busy := ggui.Map(c.pressed, func(at string) bool { return item.Disabled || c.msg.Forwarded || at != "" })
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
		widget.Expanded(widget.Text(label).Size(16).Weight(ggui.WeightRegular).NoWrap().Ellipsis()),
		lucide.ChevronDown.Icon().Size(18).Color(theme.MutedFg),
	).Gap(8).Align(widget.AlignCenter), func(u ggui.UI) {
		ask := f
		ask.Label, ask.Required = "", f.Min > 0
		c.m.present(u, sheet{
			title: f.Placeholder, fields: []backend.Field{ask}, button: "Confirm",
			submit: func(ctx context.Context, s backend.Session, answers backend.Answers) error {
				return s.Interact(ctx, c.msg, item, answers[f.ID])
			},
		})
	}).Variant(menuButton).Name(f.Placeholder).BindDisabled(busy)
}

// usedLine says above a bot's message who asked for it, and with what, on
// the line that goes up from the bot's picture as from an answer's.
func usedLine(m *Model, msg backend.Message, left float64) ggui.Widget {
	use := msg.Used
	small := func(text string) *widget.TextWidget {
		return widget.Text(text).Size(14).LineHeight(18.0 / 14).NoWrap()
	}
	spine := replySpineAt(m, left)
	command := widget.Box(widget.Row(
		lucide.LayoutGrid.Icon().Size(10).Color(linkColor),
		widget.Flexible(small(use.Command).Weight(ggui.WeightMedium).Color(linkColor).Ellipsis()),
	).Gap(3).Align(widget.AlignCenter)).Pad(0, 2).Radius(3).Fill(mentionFill)
	who := widget.Row(
		picture(use.User.AvatarURL, use.User.Name, 16, 8),
		widget.Opacity(small(use.User.Name).Weight(ggui.WeightMedium).Color(nameInk(use.User)), 0.64),
	).Gap(4).Align(widget.AlignCenter)
	line := widget.Row(opensProfile(m, use.User, who), widget.Opacity(serverTag(m, use.User), 0.64), small("used"), widget.Flexible(command)).Gap(4).Align(widget.AlignCenter)
	return widget.Row(spine, widget.Expanded(widget.Padding(widget.Box(line).Height(18), 2, 24, m.replyRoom(), 0))).Align(widget.AlignStart)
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
