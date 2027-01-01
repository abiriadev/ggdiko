package app

import (
	"context"
	"image/color"
	"math"
	"regexp"
	"slices"
	"strings"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/platform"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/markup"
)

const (
	inviteCardWidth = 302
	inviteBanner    = 72
	inviteIcon      = 64
	// goneInviteWidth is the card of an invite that leads nowhere, and of
	// one while Discord is asked about it.
	goneInviteWidth = 432
	// inviteCards is how many invites of one message have a card.
	inviteCards = 10
)

var inviteLink = regexp.MustCompile(`^https?://(?:(?:www\.|ptb\.|canary\.)?discord(?:app)?\.com/invite|discord\.gg)/([A-Za-z0-9-]+)/?(?:[?#].*)?$`)

// inviteCodes are the invites that content links to, each once.
func inviteCodes(content string) []string {
	var codes []string
	for _, url := range shownLinks(content) {
		if at := inviteLink.FindStringSubmatch(url); at != nil && !slices.Contains(codes, at[1]) {
			codes = append(codes, at[1])
		}
	}
	return codes
}

// shownLinks are the links in content to what Discord itself has a card
// for: invites, events and profiles, each once. One behind a spoiler or behind other
// words has none.
func shownLinks(content string) []string {
	if !strings.Contains(content, "discord.gg/") && !strings.Contains(content, "/invite/") && !strings.Contains(content, "/events/") && !strings.Contains(content, "/users/") {
		return nil
	}
	var links []string
	var inline func([]markup.Inline)
	inline = func(parts []markup.Inline) {
		for _, p := range parts {
			switch p.Kind {
			case markup.Spoiler:
			case markup.Link:
				if len(p.Children) != 1 || p.Children[0].Text != p.URL || slices.Contains(links, p.URL) || len(links) == inviteCards {
					continue
				}
				if inviteLink.MatchString(p.URL) || eventLink.MatchString(p.URL) || linkedProfile(p.URL).Valid() {
					links = append(links, p.URL)
				}
			default:
				inline(p.Children)
			}
		}
	}
	var blocks func([]markup.Block)
	blocks = func(list []markup.Block) {
		for _, b := range list {
			inline(b.Inlines)
			blocks(b.Children)
		}
	}
	blocks(markup.Parse(content))
	return links
}

// invitesKnown is how many of the invites in content Discord has told of:
// a row with their cards is built again when it is more.
func (m *Model) invitesKnown(content string) int {
	n := 0
	for _, code := range inviteCodes(content) {
		if at, ok := m.invited[code]; ok && !at.loading {
			n++
		}
	}
	return n
}

// inviteViews are the cards of the servers and the events a message invites
// to, and of the accounts it links to.
func inviteViews(m *Model, msg backend.Message) []ggui.Widget {
	var out []ggui.Widget
	var codes, events []string
	for _, url := range shownLinks(msg.Content) {
		if who := linkedProfile(url); who.Valid() {
			out = append(out, profileLinkCard(m, who))
			continue
		}
		if guild, event := m.linkedEvent(url); event.Valid() {
			if id := event.String(); !slices.Contains(events, id) {
				events = append(events, id)
				// An invite with an event that is over is an invite still.
				over := ggui.Empty
				if link := inviteLink.FindStringSubmatch(url); link != nil {
					over = func() ggui.Widget { return inviteCard(m, link[1], m.invited[link[1]].got) }
				}
				out = append(out, widget.Align(eventLinkCard(m, guild, event, over)).Left())
			}
			continue
		}
		link := inviteLink.FindStringSubmatch(url)
		if link == nil || slices.Contains(codes, link[1]) {
			continue
		}
		code := link[1]
		codes = append(codes, code)
		at, ok := m.invited[code]
		if !ok {
			at.loading = true
			m.invited[code] = at
			m.attempt(func(ctx context.Context, s backend.Session) (err error) {
				at.got, err = s.Invited(ctx, code)
				return err
			}, func(u ggui.UI, err error) {
				at.loading = false
				if err != nil {
					at.err = sentence(err)
				}
				m.invited[code] = at
				u.Set(m.InvitesSeen, u.Peek(m.InvitesSeen)+1)
			})
		}
		var card ggui.Widget
		switch {
		case at.loading:
			card = askedInvite("Resolving Invite")
		case !at.got.ID.Valid():
			card = goneInvite(msg.Author.ID == m.self, at.err)
		default:
			card = inviteCard(m, code, at.got)
		}
		out = append(out, widget.Align(card).Left())
	}
	return out
}

func smallLine(text string) *widget.TextWidget {
	return widget.Text(text).Size(14).LineHeight(18.0 / 14).Color(subtleColor)
}

// askedInvite has the place of a card while Discord is asked.
func askedInvite(what string) ggui.Widget {
	return widget.Box(widget.Column(
		smallLine(what).Weight(ggui.WeightMedium).Color(theme.MutedFg),
		widget.EmptyBox().Size(48, 48).Radius(12).Fill(cardLine),
	).Gap(12)).Width(goneInviteWidth).Pad(15).Radius(8).Fill(theme.Card).Border(1, cardLine)
}

// goneInvite is the card of an invite that leads nowhere, or that could not
// be asked about, for the reason why.
func goneInvite(own bool, why string) ggui.Widget {
	title, advice := "You've been invited, but", "Ask for a new invite"
	if own {
		title, advice = "You sent an invite, but", "Try sending a new invite"
	}
	name := "Invalid Invite"
	if why != "" {
		name, advice = "Unknown Invite", why
	}
	red := theme.Destructive
	icon := widget.Box(widget.Center(lucide.Mail.Icon().Size(26).Color(red))).Size(48, 48).Radius(12).
		Fill(thin(0xd22d39, 0x1f)).Border(1, thin(0xd22d39, 0x1f))
	return widget.Box(widget.Column(
		smallLine(title).Weight(ggui.WeightMedium).Color(theme.MutedFg),
		widget.Row(icon, widget.Expanded(widget.Column(
			widget.Text(name).Size(16).LineHeight(20.0/16).Weight(ggui.WeightMedium).Color(red),
			widget.Text(advice).Size(14).LineHeight(16.0/14).Color(subtleColor).NoWrap().Ellipsis(),
		).Gap(4))).Gap(16).Align(widget.AlignCenter),
	).Gap(12).Stretch()).Width(goneInviteWidth).Pad(15).Radius(8).Fill(theme.Card).Border(1, cardLine)
}

// inviteCard is the server an invite leads to.
func inviteCard(m *Model, code string, d backend.Discovered) ggui.Widget {
	d.Traits = nil
	return serverCard(m, d, inviteCardWidth, inviteBanner, func(ggui.UI) { _ = platform.OpenURL("https://discord.gg/" + code) }, nil)
}

// serverCard is a server as Discord shows it in small: its banner with its
// icon over the edge, how many are in it, what it says of itself, and the
// way there: join, unless the account is in it. then is done after that.
func serverCard(m *Model, d backend.Discovered, width, bannerHeight float64, join, then ggui.Action) ggui.Widget {
	name := []ggui.Widget{widget.Flexible(widget.Text(d.Name).Size(16).LineHeight(20.0 / 16).Weight(ggui.WeightSemibold).Color(strongColor).NoWrap().Ellipsis())}
	if d.Discoverable {
		name = append(name, ui.Tooltip(widget.Stack(glyph("seal", 18).Color(strongColor)).
			Over(widget.Center(lucide.Globe.Icon().Size(10).Color(theme.Card))), "Discoverable Server"))
	}
	if d.Tag != "" {
		tapped := m
		if then != nil {
			tapped = nil // it is this card that its tag opens
		}
		name = append(name, tagChip(tapped, d.Tag, d.TagBadge, d.ID))
	}
	count := func(c color.Color, text string) ggui.Widget {
		return widget.Row(widget.EmptyBox().Size(8, 8).Radius(4).Fill(c), smallLine(text).NoWrap()).Gap(4).Align(widget.AlignCenter)
	}
	parts := []ggui.Widget{
		widget.Column(
			widget.Row(name...).Gap(4).Align(widget.AlignCenter),
			widget.Row(count(onlineInk, grouped(d.Online)+" Online"), count(memberInk, grouped(d.Members)+" Members")).Gap(8),
			smallLine("Est. "+d.ID.Time().Local().Format("Jan 2006")),
		),
	}
	if d.Description != "" {
		parts = append(parts, widget.Padding(smallLine(d.Description).MaxLines(3), 8, 0, 0, 0))
	}
	if len(d.Traits) > 0 {
		parts = append(parts, widget.Padding(traitChips(d.Traits), 16, 0, 0, 0))
	}
	label, press := "Join", join
	if m.guildNow(d.ID).ID.Valid() {
		label, press = "Go to Server", func(u ggui.UI) {
			if then != nil {
				then(u)
			}
			m.port.Post(func(u ggui.UI) { m.SelectGuild(u, d.ID) })
		}
	}
	gap := 10.0
	if then != nil {
		gap = 16
	}
	parts = append(parts, widget.Padding(ui.ButtonWith(widget.Center(widget.Text(label).Size(14).Weight(ggui.WeightMedium)), press).
		Name(label+": "+d.Name).Size(componentSize).Variant(successButton), gap, 0, 0, 0))
	var banner ggui.Widget = widget.Fill(widget.EmptyBox().Gradient(ggui.LinearGradient(math.Pi/2, ggui.Stops(blurple, rgb(0x3c45a5))...)))
	if d.BannerURL != "" {
		banner = widget.AsyncImage(d.BannerURL).Loader(loadImage).Size(width, bannerHeight).Fit(ggui.FitCover).Alt("Server banner")
	}
	icon := widget.Box(serverFace(d.IconURL, d.Name, inviteIcon, 16)).Pad(3).Radius(19).Fill(theme.Card)
	const over = 34
	return widget.Box(widget.Stack(
		widget.Column(
			widget.Box(banner).Height(bannerHeight),
			widget.Padding(widget.Column(parts...).Stretch(), inviteIcon+6-over+8, 16, 16, 16),
		).Stretch(),
	).Over(widget.Align(icon).Left().Top(), ggui.EdgeInsets{Left: 16, Top: bannerHeight - over})).
		Width(width).Radius(16).Clip().Fill(theme.Card).Border(1, cardLine)
}
