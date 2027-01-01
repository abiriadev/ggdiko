package app

import (
	"context"
	"image/color"
	"regexp"
	"strconv"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

var (
	eventLink  = regexp.MustCompile(`^https?://(?:www\.|ptb\.|canary\.)?discord(?:app)?\.com/events/(\d+)/(\d+)/?(?:[?#].*)?$`)
	eventAsked = regexp.MustCompile(`[?&]event=(\d+)`)
)

// linkedEvent is the event a link leads to, if it leads to one of a server
// the account is in. An invite may name one of its server's: that is known
// once Discord has told of the invite.
func (m *Model) linkedEvent(url string) (guild, event backend.ID) {
	number := func(s string) backend.ID {
		n, _ := strconv.ParseUint(s, 10, 64)
		return backend.ID(n)
	}
	if at := eventLink.FindStringSubmatch(url); at != nil {
		guild, event = number(at[1]), number(at[2])
	} else if at := inviteLink.FindStringSubmatch(url); at != nil {
		if of := eventAsked.FindStringSubmatch(url); of != nil {
			guild, event = m.invited[at[1]].got.ID, number(of[1])
		}
	}
	if !event.Valid() || !m.guildNow(guild).ID.Valid() {
		return 0, 0
	}
	return guild, event
}

// plannedIn is what a server has planned, which is asked for when it is
// first needed.
func (m *Model) plannedIn(guild backend.ID) *ggui.StateValue[fetched[backend.GuildEvent]] {
	if at, ok := m.plans[guild]; ok {
		return at
	}
	at := ggui.State(fetched[backend.GuildEvent]{loading: true}).WithEqual(func(a, b fetched[backend.GuildEvent]) bool { return false })
	m.plans[guild] = at
	m.askPlanned(guild)
	return at
}

func (m *Model) askPlanned(guild backend.ID) {
	at := m.plans[guild]
	if at == nil {
		return
	}
	var got []backend.GuildEvent
	m.attempt(func(ctx context.Context, s backend.Session) (err error) {
		got, err = s.Events(ctx, guild)
		return err
	}, func(u ggui.UI, err error) {
		next := fetched[backend.GuildEvent]{list: got}
		if err != nil {
			next.err = sentence(err)
			next.list = u.Peek(at).list
		}
		u.Set(at, next)
	})
}

// eventLinkCard is the event a link in a message leads to, and what over
// draws for one that is over or called off.
func eventLinkCard(m *Model, guild, event backend.ID, over func() ggui.Widget) ggui.Widget {
	return ggui.View(m.plannedIn(guild), func(st fetched[backend.GuildEvent]) ggui.Widget {
		if st.loading {
			return askedInvite("Resolving Event")
		}
		for _, e := range st.list {
			if e.ID == event {
				return m.linkedEventCard(guild, e)
			}
		}
		return over()
	})
}

func (m *Model) linkedEventCard(guild backend.ID, e backend.GuildEvent) ggui.Widget {
	g := m.guildNow(guild)
	sign, tone := color.Color(brandColor), m.eventTone(e)
	if e.Live {
		sign = goodColor
	}
	head := []ggui.Widget{
		glyph("events", 20).Color(sign),
		widget.Padding(widget.Text(m.eventWhen(e)).Size(14).LineHeight(18.0/14).Weight(ggui.WeightSemibold).Color(tone).NoWrap(), 0, 0, 0, 8),
		widget.Spacer(),
	}
	if e.By.ID.Valid() {
		head = append(head, widget.Padding(ui.Tooltip(opensProfile(m, e.By, picture(e.By.AvatarURL, e.By.Name, 20, 10)), "Created by "+e.By.Name), 0, 12, 0, 0))
	}
	head = append(head, widget.Box(widget.Row(
		glyph("members", 12).Color(strongColor), widget.Text(strconv.Itoa(e.Interested)).Size(14).LineHeight(18.0/14).NoWrap(),
	).Gap(4).Align(widget.AlignCenter)).Pad(1, 8).Radius(12).Fill(theme.Sidebar))
	parts := []ggui.Widget{
		widget.Padding(widget.Row(head...).Align(widget.AlignCenter), 0, 0, 12, 0),
		widget.Text(e.Name).Size(20).LineHeight(24.0 / 20).Weight(ggui.WeightMedium).Color(strongColor),
	}
	if e.Description != "" {
		b := &bodyBuilder{m: m, msg: backend.Message{ChannelID: e.Channel, GuildID: guild}, size: cardText, pressed: true}
		parts = append(parts, widget.Padding(markupBlocks(b, e.Description), 8, 0, 0, 0))
	}
	place, at := ggui.Widget(glyph("place", 16).Color(strongColor)), e.Where
	if e.Channel.Valid() {
		place, at = glyph("voice", 16).Color(strongColor), cmpOr(m.channelName(e.Channel), "Unknown channel")
	}
	look, sure := cardButton, ggui.Widget(glyph("bell", 20))
	if e.Going {
		look, sure = successButton, lucide.Check.Icon().Size(20)
	}
	going := ui.ButtonWith(widget.Row(sure, widget.Text("Interested").Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).NoWrap()).Gap(4).Align(widget.AlignCenter), func(ggui.UI) {
		m.do("That was not saved", func(ctx context.Context, s backend.Session) error {
			return s.SetInterested(ctx, guild, e.ID, !e.Going)
		}, func(ggui.UI) { m.askPlanned(guild) })
	}).Variant(look).Size(eventButton).Name("Interested in " + e.Name).Selected(e.Going)
	parts = append(parts, widget.Padding(widget.Row(
		serverFace(g.IconURL, g.Name, 50, 15),
		widget.Expanded(widget.Column(
			widget.Text(g.Name).Size(14).LineHeight(18.0/14).Weight(ggui.WeightMedium).Color(strongColor).NoWrap().Ellipsis(),
			widget.Row(place, widget.Flexible(widget.Text(at).Size(12).LineHeight(16.0/12).NoWrap().Ellipsis())).Align(widget.AlignCenter),
		).Gap(4).Stretch()),
		going,
	).Gap(16).Align(widget.AlignCenter), 12, 0, 0, 0))
	var card ggui.Widget = widget.Padding(widget.Column(parts...).Stretch(), 16)
	if e.ImageURL != "" {
		card = widget.Column(widget.AsyncImage(e.ImageURL).Loader(loadImage).Size(goneInviteWidth, 173).Fit(ggui.FitCover).Alt("Event cover"), card).Stretch()
	}
	return ui.ButtonWith(widget.Box(card).MaxWidth(goneInviteWidth).Radius(8).Clip().Fill(theme.Card).Border(1, cardLine), func(u ggui.UI) { m.eventDialog(u, guild, e.ID, func() {}) }).
		Variant(bareRow).Pad(0).Radius(8).Start().Name("Event: " + e.Name)
}

var eventButton = ui.NewVariant("event-button", func(*theme.Theme) ui.ButtonSize {
	return ui.ButtonSize{Height: 40, Pad: ggui.Insets(0, 16), Radius: 8}
})
