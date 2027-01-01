package app

import (
	"context"
	"errors"
	"image/color"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/emoji"
)

// cardLook is a color the card of a server may be dressed in, and the one
// it shines in at its foot.
type cardLook struct {
	name       string
	color, lit uint32
}

// cardLooks are the ones Discord offers. The first is what a server has
// that chose none.
var cardLooks = []cardLook{
	{"Server Icon Color", 0, 0},
	{"Soul, Pink", 0xff1c90, 0xff8fe6},
	{"Volcano, Red", 0xe81d1e, 0xff876a},
	{"Marsh, Orange", 0xe86e1d, 0xffc471},
	{"Thunder, Yellow", 0xe8c02f, 0xffff8a},
	{"Rising, Purple", 0x71368a, 0xc786e0},
	{"Zephyr, Blue", 0x029ffc, 0x97f6ff},
	{"Cascade, Teal", 0x4fe2ca, 0xb3ffff},
	{"Earth, Green", 0x406601, 0x93b858},
	{"Boulder, Black", 0x272727, 0x707070},
}

// cardGround is the ground of a server's card in its color, lit from
// below.
//
// Discord's is an ellipse 1.054 of the width and 1.27 of the height from
// its middle, which is 1.27 down. A gradient here is a circle of the
// shorter side, so it is the one that bends as that ellipse does where the
// two colors meet, halfway up, and has each at the same height.
func cardGround(c uint32, wide, high float64) *widget.BoxWidget {
	dark, lit := color.Color(rgb(c)), color.Color(rgb(c))
	for _, l := range cardLooks {
		if l.color == c {
			dark, lit = rgb(l.color), rgb(l.lit)
		}
	}
	if c == 0 {
		// One without a color of its own is gray, as the theme has it.
		dark, lit = theme.Var("card-ground"), theme.Var("card-lit")
	}
	const low, top = 1.27 * (1 - .2065), 1.27 * (1 - .8516)
	across := .53 * 1.054 * wide / high
	middle := (low+top)/2 + across*across/(.53*1.27)
	return widget.EmptyBox().Gradient(ggui.RadialGradient(
		ggui.GradientStop{Color: lit, Offset: (middle - low) / (middle - top)}, ggui.GradientStop{Color: dark, Offset: 1},
	).Center(.5, middle).Radius(middle - top)).Height(high)
}

// traitEmoji is the emoji of a word of a server, as emoji are drawn: what
// Discord calls one of Unicode by its name is that one.
func traitEmoji(t backend.Trait) backend.Emoji {
	if t.EmojiID.Valid() {
		return backend.Emoji{ID: t.EmojiID, Name: t.Emoji}
	}
	if e, ok := emoji.ByCode(t.Emoji); ok {
		return backend.Emoji{Name: e.Glyph}
	}
	return backend.Emoji{Name: t.Emoji}
}

// traitMark is that emoji drawn, or nothing.
func traitMark(t backend.Trait, size float64) ggui.Widget {
	e := traitEmoji(t)
	switch {
	case e.ID.Valid():
		return emojiGlyph(e, size-2)
	case e.Name == "":
		return nil
	}
	return glyphPicture(e.Name, size)
}

// errServerName is what is wrong with a server's name.
var errServerName = errors.New("a name takes 2 to 100 characters")

// profileSettings is the server as others see it: its picture, its name
// and what it says of itself, beside the card that comes of it.
func profileSettings(m *Model, g backend.Guild) ggui.Widget {
	var card backend.Discovered
	same := func(a, b backend.GuildProfile) bool {
		return !b.NewIcon && a.Name == b.Name && a.Description == b.Description && a.Color == b.Color && a.Private == b.Private &&
			slices.Equal(filledTraits(a.Traits), filledTraits(b.Traits))
	}
	return savedForm(m, "the server's profile",
		func(ctx context.Context, s backend.Session) (backend.GuildProfile, error) {
			var err error
			card, err = s.GuildCard(ctx, g.ID)
			p := backend.GuildProfile{Name: card.Name, Description: card.Description, Color: card.Color, Private: card.Private, Traits: make([]backend.Trait, backend.MaxTraits)}
			copy(p.Traits, card.Traits)
			return p, err
		}, same,
		func(ctx context.Context, s backend.Session, was, now backend.GuildProfile) error {
			now.Name, now.Description = strings.TrimSpace(now.Name), strings.TrimSpace(now.Description)
			if n := utf8.RuneCountInString(now.Name); n < 2 || n > backend.MaxGuildName {
				return errServerName
			}
			was.Traits, now.Traits = filledTraits(was.Traits), filledTraits(now.Traits)
			return s.SetGuildProfile(ctx, g.ID, was, now)
		},
		func(now *ggui.StateValue[backend.GuildProfile]) ggui.Widget {
			form := widget.Column(
				pageTitle("Server Profile", "Customize how your server appears in invite links and, if enabled, in Server Discovery and Announcement Channel messages"),
				parts(
					setting("Name", "", fieldBox(of(now, func(p backend.GuildProfile) string { return p.Name }, func(p *backend.GuildProfile, v string) { p.Name = v }),
						"Server name", "", backend.MaxGuildName)),
					iconSetting(m, g, now),
					setting("Banner", "", cardColors(of(now, func(p backend.GuildProfile) uint32 { return p.Color }, func(p *backend.GuildProfile, v uint32) { p.Color = v }))),
					setting("Traits", "Add up to 5 traits to show off your server's interests and personality.", traitFields(m, now)),
					setting("Description", "How did your server get started? Why should people join?",
						areaBox(of(now, func(p backend.GuildProfile) string { return p.Description }, func(p *backend.GuildProfile, v string) { p.Description = v }),
							"Server description", "Tell the world a bit about this server.", 89, 300)),
					widget.Row(
						widget.Expanded(widget.Row(
							widget.Expanded(label("Private Profile",
								"When enabled, only server members can view profile content. Non-members won't be able to see this content unless they have an invite.")),
							toggle("Private Profile", of(now, func(p backend.GuildProfile) bool { return p.Private }, func(p *backend.GuildProfile, v bool) { p.Private = v }), nil),
						).Gap(24).Align(widget.AlignStart)),
						widget.Expanded(privateCard()),
					).Gap(32).Align(widget.AlignStart),
				),
			).Gap(40).Stretch()
			preview := ggui.View(now, func(p backend.GuildProfile) ggui.Widget { return serverPreview(g, card, p) })
			return widget.Row(widget.Expanded(form), widget.Box(preview).Width(300)).Gap(40).Align(widget.AlignStart)
		})
}

// filledTraits are the words that say something.
func filledTraits(all []backend.Trait) []backend.Trait {
	var out []backend.Trait
	for _, t := range all {
		if t.Label = strings.TrimSpace(t.Label); t.Label != "" {
			out = append(out, t)
		}
	}
	return out
}

// fieldBox is a field of a page of settings, 40 high.
func fieldBox(text ggui.Binding[string], name, hint string, most int) ggui.Widget {
	return litField(40, widget.Padding(widget.Align(widget.TextInput(text).Name(name).Placeholder(hint).
		Filter(func(s string) string { return cutTo(s, most) }).Style(ggui.TextStyle{Size: 16})).At(0, .5), 0, 12))
}

// areaBox is a field of several lines, high points tall.
func areaBox(text ggui.Binding[string], name, hint string, high float64, most int) ggui.Widget {
	return areaBoxAt(10, text, name, hint, high, most)
}

// areaBoxAt has the text side points from the edges.
func areaBoxAt(side float64, text ggui.Binding[string], name, hint string, high float64, most int) ggui.Widget {
	// What it says while it is empty may take more than a line, which the
	// field itself does not write.
	said := ggui.If(ggui.Derived(func(r ggui.Read) bool { return r.Get(text) == "" }), func() ggui.Widget {
		return widget.Padding(widget.Text(hint).Size(16).LineHeight(1.25).Color(hintColor), 12, side)
	})
	return litField(high, widget.Stack(widget.EmptyBox()).Expand().Over(said, ggui.EdgeInsets{}).Over(widget.Padding(widget.TextInput(text).Lines(int((high-24)/20)).Name(name).
		Filter(func(s string) string { return cutTo(s, most) }).Style(ggui.TextStyle{Size: 16, LineHeight: 1.25}), 12, side), ggui.EdgeInsets{}))
}

// iconSetting is the picture of a server, to choose or to take away.
func iconSetting(m *Model, g backend.Guild, now *ggui.StateValue[backend.GuildProfile]) ggui.Widget {
	set := func(u ggui.UI, icon []byte) {
		p := u.Peek(now)
		p.Icon, p.NewIcon = icon, true
		u.Set(now, p)
	}
	has := ggui.Map(now, func(p backend.GuildProfile) bool {
		return p.NewIcon && len(p.Icon) > 0 || !p.NewIcon && g.IconURL != ""
	})
	return setting("Icon", "We recommend an image of at least 512x512.", ggui.View(has, func(has bool) ggui.Widget {
		buttons := []ggui.Widget{ui.Button("Change Server Icon", func(u ggui.UI) {
			m.choosePicture(u, "Choose an icon", iconPicture, func(u ggui.UI, _ string, picture []byte) { set(u, picture) })
		}).Size(ui.ButtonSmall).Name("Change Server Icon")}
		if has {
			buttons = append(buttons, ui.Button("Remove Icon", func(u ggui.UI) { set(u, nil) }).Secondary().Size(ui.ButtonSmall).Name("Remove Icon"))
		}
		return widget.Row(buttons...).Gap(8)
	}))
}

// cardColors is the grid of the grounds a card may have.
func cardColors(chosen ggui.Binding[uint32]) ggui.Widget {
	const across, gap = 3, 8.0
	var rows []ggui.Widget
	for i := 0; i < len(cardLooks); i += across {
		cells := make([]ggui.Widget, across)
		for j := range cells {
			if i+j >= len(cardLooks) {
				cells[j] = widget.Expanded(widget.EmptyBox())
				continue
			}
			look := cardLooks[i+j]
			on := ggui.Map(chosen, func(c uint32) bool { return c == look.color })
			ring := ggui.If(on, func() ggui.Widget { return widget.EmptyBox().Radius(11).Border(1, brandInk) })
			cells[j] = widget.Expanded(ui.ButtonWith(widget.Row(widget.Expanded(widget.Stack(widget.Column(
				cardGround(look.color, 133, 64).Radius(8).Border(1, rowTint),
			).Stretch()).Over(ring, ggui.EdgeInsets{Top: -3, Right: -3, Bottom: -3, Left: -3}))), ggui.SetTo(chosen, look.color)).Variant(bareLook).Pad(0).Radius(8).Name(look.name).BindSelected(on))
		}
		rows = append(rows, widget.Row(cells...).Gap(gap))
	}
	return widget.Column(rows...).Gap(gap).Stretch()
}

// traitFields are the words a server says of itself, each with its emoji.
func traitFields(m *Model, now *ggui.StateValue[backend.GuildProfile]) ggui.Widget {
	edit := func(u ggui.UI, i int, do func(*backend.Trait)) {
		p := u.Peek(now)
		p.Traits = slices.Clone(p.Traits)
		do(&p.Traits[i])
		u.Set(now, p)
	}
	field := func(i int) ggui.Widget {
		at := func(p backend.GuildProfile) backend.Trait { return p.Traits[i] }
		n := strconv.Itoa(i + 1)
		mark := ggui.View(ggui.Map(now, func(p backend.GuildProfile) backend.Trait {
			t := at(p)
			t.Label = ""
			return t
		}), func(t backend.Trait) ggui.Widget {
			if face := traitMark(t, 18); face != nil {
				return face
			}
			return glyph("emoji", 18).Color(subtleColor)
		})
		pick := pickerButton(m, mark, "Add emoji for trait "+n, nil, tabEmoji, picks{emoji: func(u ggui.UI, e backend.Emoji) {
			edit(u, i, func(t *backend.Trait) {
				t.Emoji, t.EmojiID = e.Name, e.ID
				if plain, ok := emoji.Untoned(e.Name); ok && !e.ID.Valid() {
					t.Emoji = plain.Codes[0]
				}
			})
		}})
		pick.Trigger().Variant(bareLook).Size(tool24)
		text := ggui.Bind(func(r ggui.Read) string { return at(r.Get(now)).Label }, func(u ggui.UI, v string) {
			edit(u, i, func(t *backend.Trait) { t.Label = v })
		})
		some := ggui.Map(now, func(p backend.GuildProfile) bool { return at(p) != backend.Trait{} })
		words := new(ggui.FocusRef)
		return litFieldOn(words, 40, inLine(7, 7,
			pick,
			widget.Expanded(words.Attach(widget.TextInput(text).Name("Trait "+n).Filter(func(s string) string { return cutTo(s, 24) }).Style(ggui.TextStyle{Size: 16}))),
			ggui.If(some, func() ggui.Widget {
				return ui.ButtonWith(glyph("circle-x", 18).Color(subtleColor), func(u ggui.UI) {
					edit(u, i, func(t *backend.Trait) { *t = backend.Trait{} })
				}).Variant(bareLook).Size(tool24).Name("Clear trait " + n)
			}),
		))
	}
	var rows []ggui.Widget
	for i := 0; i < backend.MaxTraits; i += 2 {
		second := ggui.Widget(widget.EmptyBox())
		if i+1 < backend.MaxTraits {
			second = field(i + 1)
		}
		rows = append(rows, widget.Row(widget.Expanded(field(i)), widget.Expanded(second)).Gap(8))
	}
	return widget.Column(rows...).Gap(8).Stretch()
}

// cardHigh is how tall the ground of a card is.
const cardHigh = 120

// cardFrame is a card of a server: its ground with its icon over the edge,
// and under that what the card says.
func cardFrame(ground, icon ggui.Widget, says ...ggui.Widget) ggui.Widget {
	return widget.Box(widget.Stack(widget.Column(
		ground,
		widget.Padding(widget.Column(says...).Stretch(), 44, 16, 16, 16),
	).Stretch()).Over(widget.Align(widget.Box(icon).Pad(3).Radius(19).Fill(overlayFill)).Left().Top(),
		ggui.EdgeInsets{Left: 16, Top: cardHigh - 34})).Radius(16).Clip().Fill(overlayFill).Border(1, theme.Border)
}

// privateCard is what those outside see of a server that hides its card.
func privateCard() ggui.Widget {
	mark := widget.Box(widget.Center(widget.Text("?").Size(24).Color(strongColor))).Size(64, 64).Radius(16).Fill(rgb(0x121214))
	return cardFrame(cardGround(0, 300, cardHigh), mark,
		widget.Text("Private Server").Size(20).LineHeight(1.2).Weight(ggui.WeightMedium).Color(strongColor),
		widget.Padding(smallLine("The server has limited who can see this profile."), 8, 0, 0, 0))
}

// serverPreview is the card of a server as it would be.
func serverPreview(g backend.Guild, was backend.Discovered, p backend.GuildProfile) ggui.Widget {
	var ground ggui.Widget = cardGround(p.Color, 300, cardHigh)
	if was.BannerURL != "" {
		ground = widget.AsyncImage(was.BannerURL).Loader(loadImage).Size(300, cardHigh).Fit(ggui.FitCover).Alt("Server banner")
	}
	url := g.IconURL
	if p.NewIcon {
		url = ""
	}
	icon := picture(url, g.Name, 64, 16)
	if url == "" {
		icon = widget.Box(widget.Center(widget.Text(initials(cmp(strings.TrimSpace(p.Name), g.Name))).Size(14).
			Weight(ggui.WeightMedium).Color(strongColor).NoWrap())).Size(64, 64).Radius(16).Fill(theme.Sidebar).Clip()
	}
	if len(p.Icon) > 0 {
		if src, err := widget.DecodeImage(p.Icon); err == nil {
			icon = widget.Box(widget.Image(src).Size(64, 64).Fit(ggui.FitCover)).Radius(16).Clip()
		}
	}
	count := func(c color.Color, text string) ggui.Widget {
		return widget.Row(widget.EmptyBox().Size(8, 8).Radius(4).Fill(c), smallLine(text).NoWrap()).Gap(4).Align(widget.AlignCenter)
	}
	var name ggui.Widget = widget.Text(p.Name).Size(16).LineHeight(1.25).Weight(ggui.WeightSemibold).Color(strongColor).NoWrap().Ellipsis()
	if g.Community {
		name = widget.Row(widget.Flexible(name), communityBadge(g, 18, strongColor, overlayFill)).Gap(5).Align(widget.AlignCenter)
	}
	says := []ggui.Widget{
		name,
		widget.Row(count(onlineInk, grouped(was.Online)+" Online"), count(memberInk, countOf(was.Members, "Member"))).Gap(8),
		smallLine("Est. " + g.ID.Time().Local().Format("Jan 2006")),
	}
	if text := strings.TrimSpace(p.Description); text != "" {
		says = append(says, widget.Padding(smallLine(text), 8, 0, 0, 0))
	}
	if traits := filledTraits(p.Traits); len(traits) > 0 {
		says = append(says, widget.Padding(traitChips(traits), 8, 0, 0, 0))
	}
	return cardFrame(ground, icon, says...)
}

// traitChips are the words of a server as its card has them.
func traitChips(traits []backend.Trait) ggui.Widget {
	chips := make([]ggui.Widget, len(traits))
	for i, t := range traits {
		var chip ggui.Widget = widget.Text(t.Label).Size(14).LineHeight(18.0 / 14).NoWrap().Ellipsis()
		if mark := traitMark(t, 16); mark != nil {
			chip = widget.Hug(widget.Row(mark, widget.Flexible(chip)).Gap(4).Align(widget.AlignCenter))
		}
		chips[i] = widget.Box(chip).Pad(4, 8).Radius(16).Border(1, cardLine)
	}
	return widget.Wrap(chips...).Gap(4).RunGap(4)
}
