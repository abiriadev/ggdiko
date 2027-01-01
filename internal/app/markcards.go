package app

import (
	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// markCard is what a tap on a badge beside an author's name tells: its
// picture, a title over a line or more, and a button.
func markCard(width float64, pic ggui.Widget, title, text string, button ggui.Widget) ggui.Widget {
	return widget.Box(widget.Column(
		widget.Row(
			widget.Box(pic).Width(40),
			widget.Expanded(widget.Column(
				widget.Text(title).Size(16).LineHeight(1.25).Weight(ggui.WeightSemibold).Color(strongColor).NoWrap().Ellipsis(),
				widget.Text(text).Style(line18).Weight(ggui.WeightRegular).Color(theme.Fg),
			).Gap(4).Stretch()),
		).Gap(16).Align(widget.AlignStart),
		button,
	).Gap(16).Stretch()).Width(width).Pad(16).Radius(8).Fill(theme.Popover).Shadow(liftShadow...)
}

// badge is a mark beside an author's name that opens a card at its right.
func badge(mark ggui.Widget, name, tip string, card func(shut ggui.Action) ggui.Widget) ggui.Widget {
	open := ggui.State(false)
	pressable := ui.Tooltip(ui.ButtonWith(mark, ggui.SetTo(open, true)).Variant(bareRow).Pad(0).Name(name), tip)
	return widget.Popup(pressable, ggui.View(open, func(on bool) ggui.Widget {
		if !on {
			return ggui.Empty()
		}
		return card(ggui.SetTo(open, false))
	})).BindOpen(open).Side(widget.PopupRight).Align(widget.PopupCenter).Gap(8)
}

// newHere marks an author who joined the server within the week. Its card
// offers to greet them by name.
func newHere(m *Model, who backend.User) ggui.Widget {
	sprout := func(size float64) ggui.Widget {
		return widget.SVGFrom(art("sprout")).Size(size, size).Color(goodColor)
	}
	const greeting = "I'm new here, say hi!"
	return badge(sprout(20), "New member", greeting, func(shut ggui.Action) ggui.Widget {
		return markCard(310, sprout(40), greeting, "System icon for new server members.",
			ui.Button("Mention "+cmp(who.Username, who.Name), func(u ggui.UI) {
				shut(u)
				m.port.Post(func(u ggui.UI) { m.mention(u, who) })
			}).Size(ui.ButtonSmall))
	})
}

// livelyRoleIcon is the picture of a role beside an author's name. Its card
// says what it is.
func livelyRoleIcon(m *Model, who backend.User) ggui.Widget {
	if who.RoleIconName == "" {
		return roleIcon(who, 20)
	}
	return badge(roleIcon(who, 20), "Role icon, "+who.RoleIconName, who.RoleIconName, func(shut ggui.Action) ggui.Widget {
		return markCard(288, roleIcon(who, 40), who.RoleIconName,
			"Custom Role Icon for "+who.RoleIconName+". This feature is a part of Server Boosting.",
			ui.ButtonWith(widget.Row(glyph("boost", 16), widget.Text("Learn more").Style(line18).NoWrap()).Gap(4).Align(widget.AlignCenter), func(u ggui.UI) {
				shut(u)
				m.port.Post(m.OpenBoosts)
			}).Secondary().Size(ui.ButtonSmall).Name("Learn more"))
	})
}
