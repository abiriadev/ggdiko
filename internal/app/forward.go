package app

import (
	"context"
	"image/color"
	"slices"
	"strings"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// The limits of Discord's Forward To: how many places take a message at
// once, and how many are listed.
const (
	forwardMost   = 5
	forwardListed = 40
)

// forwardPlaces are where a message can be passed on to that a query
// names: the direct messages, then the channels one can write in, the
// shown server's first.
func forwardPlaces(all placeBook, query string, here backend.ID) []switchPlace {
	query = strings.ToLower(strings.TrimSpace(query))
	var out []switchPlace
	add := func(of func(switchPlace) bool) {
		for _, p := range all.places {
			if len(out) == forwardListed {
				return
			}
			if of(p) && !p.channel.ReadOnly && (query == "" || strings.Contains(strings.ToLower(p.channel.Name), query)) {
				out = append(out, p)
			}
		}
	}
	writes := func(p switchPlace) bool {
		k := p.channel.Kind
		return k == backend.KindText || k == backend.KindAnnouncement || k == backend.KindThread
	}
	add(func(p switchPlace) bool { return p.guild.ID == backend.Home })
	if here != backend.Home {
		add(func(p switchPlace) bool { return p.guild.ID == here && writes(p) })
	}
	add(func(p switchPlace) bool { return p.guild.ID != backend.Home && p.guild.ID != here && writes(p) })
	return out
}

// forwardDialog passes a message on, as Discord's Forward To does: where
// to is picked from a list, and a message of one's own may go with it.
func (m *Model) forwardDialog(u ggui.UI, msg backend.Message) {
	if m.session == nil {
		return
	}
	here := u.Peek(m.Guild)
	query, note := ggui.State(""), ggui.State("")
	picked := ggui.State([]backend.ID(nil))
	var dialog ggui.OverlayHandle
	toggle := func(id backend.ID) ggui.Action {
		return func(u ggui.UI) {
			now := slices.Clone(u.Peek(picked))
			if i := slices.Index(now, id); i >= 0 {
				now = slices.Delete(now, i, i+1)
			} else if len(now) < forwardMost {
				now = append(now, id)
			}
			u.Set(picked, now)
		}
	}
	send := func(u ggui.UI) {
		to, with := u.Peek(picked), strings.TrimSpace(u.Peek(note))
		if len(to) == 0 {
			return
		}
		dialog.Dismiss()
		m.do("The message was not forwarded", func(ctx context.Context, s backend.Session) error {
			for _, id := range to {
				if err := s.Forward(ctx, id, msg); err != nil {
					return err
				}
				if with != "" {
					if _, err := s.Send(ctx, id, backend.Outgoing{Content: with}); err != nil {
						return err
					}
				}
			}
			return nil
		}, nil)
	}
	known := m.readPlaces(nil)
	list := ggui.View(ggui.Derived(func(r ggui.Read) *[]switchPlace {
		all, q := r.Get(known), r.Get(query)
		if all == nil {
			return nil
		}
		out := forwardPlaces(*all, q, here)
		return &out
	}), func(found *[]switchPlace) ggui.Widget {
		if found == nil {
			return ggui.Empty() // not read yet
		}
		places := *found
		if len(places) == 0 {
			return widget.Padding(ui.Caption("No results found."), 8, 0)
		}
		rows := make([]ggui.Widget, len(places))
		for i, p := range places {
			on := ggui.Map(picked, func(ids []backend.ID) bool { return slices.Contains(ids, p.channel.ID) })
			box := ggui.View(on, func(on bool) ggui.Widget {
				if on {
					return widget.Box(widget.Center(lucide.Check.Icon().Size(14).Color(color.White))).Size(20, 20).Radius(4).Fill(blurple)
				}
				return widget.Box(widget.EmptyBox()).Size(20, 20).Radius(4).Border(1, theme.MutedFg)
			})
			var face ggui.Widget
			under := p.guild.Name
			if p.guild.ID == backend.Home {
				face, under = picture(p.channel.IconURL, p.channel.Name, 32, 16), ""
			} else {
				face = widget.Box(widget.Center(channelIcon(p.channel.Kind).Size(18).Color(theme.MutedFg))).Size(32, 32).Radius(16).Fill(theme.Muted)
			}
			names := []ggui.Widget{widget.Text(p.channel.Name).Size(16).Weight(ggui.WeightMedium).NoWrap().Ellipsis()}
			if under != "" {
				names = append(names, widget.Text(under).Size(12).Color(theme.MutedFg).NoWrap().Ellipsis())
			}
			rows[i] = ui.ButtonWith(widget.Row(
				face,
				widget.Expanded(widget.Column(names...).Gap(0).Stretch()),
				box,
			).Gap(12).Align(widget.AlignCenter), toggle(p.channel.ID)).Ghost().Start().Pad(6, 8).Radius(8).
				BindSelected(on).Name("Forward to " + p.channel.Name)
		}
		return widget.Scroll(widget.Column(rows...).Gap(2).Stretch())
	})
	// What is passed on, as its first words.
	said := previewText(m, msg.Content)
	if said == "" {
		said = "(an attachment)"
	}
	quote := widget.Row(
		widget.EmptyBox().Size(4, 24).Radius(2).Fill(theme.Border),
		widget.Expanded(widget.Text(said).Size(14).Color(theme.MutedFg).NoWrap().Ellipsis()),
	).Gap(10).Align(widget.AlignCenter)
	none := ggui.IsEmpty(picked)
	dialog = u.Present(ui.Dialog("Forward To", widget.Column(
		widget.Text("Select where you want to share this message.").Size(14).Color(theme.MutedFg),
		widget.Box(widget.Row(
			lucide.Search.Icon().Size(16).Color(theme.MutedFg),
			widget.Expanded(widget.TextInput(query).Name("Search places").Placeholder("Search").Style(ggui.TextStyle{Size: 16})),
		).Gap(8).Align(widget.AlignCenter)).Height(40).Pad(0, 12).Radius(8).Fill(theme.Bg).Border(1, theme.Border),
		widget.Box(list).Height(260),
		ui.Divider(),
		quote,
	).Gap(10).Stretch()).Name("Forward To").Width(480).
		Footer(widget.Row(
			widget.Expanded(widget.Box(widget.TextInput(note).Name("Optional message").Placeholder("Add an optional message...").
				Style(ggui.TextStyle{Size: 14})).Height(40).Pad(10, 12).Radius(8).Fill(theme.Bg).Border(1, theme.Border)),
			ui.Button("Send", send).Trailing(lucide.SendHorizontal.Icon().Size(16)).BindDisabled(none).Name("Send forward"),
		).Gap(8).Align(widget.AlignCenter)))
}
