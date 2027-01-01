package app

import (
	"fmt"
	"image/color"
	"math"
	"slices"
	"strings"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// The sizes of the small card of an account that opens beside its name,
// as Discord's is measured.
const (
	popoutWidth    = 300
	popoutBanner   = 105
	popoutHeader   = 140
	popoutFace     = 80
	popoutRing     = 6
	popoutRoleRows = 2
)

// bannerButton is a round button over a profile's banner.
var bannerButton = buttonLook("banner", func(*theme.Theme) ui.ButtonStyle {
	ground, over := color.NRGBA{A: 143}, color.NRGBA{A: 184}
	return ui.ButtonStyle{Fill: ground, Hover: over, Label: rgb(0xffffff), HoverLabel: rgb(0xffffff), Border: color.NRGBA{255, 255, 255, 20}}
})

// profilePopout is the small card of an account, laid out as Discord's:
// its banner with its picture over it and what it says beside that, its
// names, badges and what it shares with this account, what it says of
// itself, its roles, and at the foot a field to write to it. Its picture
// and its name open the whole profile.
//
// It is shown at once with what the session already knows, and filled in
// when Discord's answer is here.
func profilePopout(m *Model, who backend.User, shut ggui.Action) ggui.Widget {
	return m.askFirst(who, ggui.State(false), func(why unheard, yes, never ggui.Action) ggui.Widget {
		ask := widget.Box(askOnCard(who, why, cardGhost, func(w ggui.Widget) ggui.Widget { return widget.AutoFocus(w) }, yes, never)).Height(519)
		return profileLook{}.framed([]ggui.Widget{ask}, ggui.Empty())
	}, func() ggui.Widget { return popoutCard(m, who, shut) })
}

// popoutCard is the card once it is to be seen.
func popoutCard(m *Model, who backend.User, shut ggui.Action) ggui.Widget {
	state, menus, hover := newProfileState(who), newProfileMenus(), ggui.State(false)
	note, draft := ggui.State(""), ggui.State("")
	allRoles := ggui.State(false)
	if s := m.session; s != nil {
		m.port.Post(func(u ggui.UI) { m.loadProfile(s, u.Peek(m.Guild), who, state, note, false) })
	}
	whole := func(u ggui.UI) {
		shut(u)
		m.port.Post(func(u ggui.UI) { m.showProfile(u, who, true) })
	}
	opens := func(w ggui.Widget) ggui.Widget {
		return widget.Pointer(w).Cursor(ggui.CursorShapePointer).OnTap(whole)
	}
	now := ggui.Combine(state, m.isAway(who.ID), func(st profileState, away bool) profileNow { return profileNow{st, away} })
	return ggui.View(now, func(now profileNow) ggui.Widget {
		st, away := now.profileState, now.away
		p := st.profile
		look := m.profileLook(p)
		self := p.User.ID == m.self

		card := smallCard{m: m, st: st, look: look, opens: opens, shut: shut, whole: whole}
		if !self {
			card.note = noteButton(m, hover, p, func(u ggui.UI) { shut(u); m.port.Post(func(u ggui.UI) { m.editNote(u, who) }) })
		}
		parts := []ggui.Widget{card.names()}
		if st.err != "" {
			parts = []ggui.Widget{notWhole(st.err), parts[0]}
		}
		if away {
			parts = append(parts, m.awayNote(who, look, 16))
		}
		if shared := popoutShared(p, look, self, p.MutualFriends == 0); shared != nil {
			parts = append(parts, opens(shared))
		}
		if p.Private {
			parts = append(parts, privateNote(p, look))
		}
		if p.User.Bot && !self {
			parts = append(parts, addApp(p.User.ID, lucide.Plus.Icon()))
		}
		parts = append(parts, card.tells()...)
		if len(p.Roles) > 0 {
			roles := ggui.View(allRoles, func(all bool) ggui.Widget {
				return popoutRoles(p.Roles, all, ggui.SetTo(allRoles, !all))
			})
			if p.User.Bot {
				roles = widget.Column(widget.Text("Roles").Size(12).Weight(ggui.WeightSemibold).Color(strongColor), roles).Gap(8).Stretch()
			}
			parts = append(parts, roles)
		}
		body := widget.Padding(widget.Column(parts...).Gap(12).Stretch(), 4, 16, 8, 16)

		rim := cardRim{face: ggui.Pt(16, 61), right: 12, top: 8, tall: popoutHeader}
		if p.Private {
			rim.top += 8
		}
		if look.themed {
			rim = rim.within(2)
		}
		rows := []ggui.Widget{}
		if p.Private {
			// It lies on the profile's own colors, without the card's veil.
			said := widget.Box(privateWords()).Height(32)
			if !look.themed {
				said = said.Fill(theme.Popover)
			}
			rows = append(rows, look.under(said, look.frame, 0, 600))
		}
		rows = append(rows, card.head(menus, rim), widget.EmptyBox().Height(8), widget.Flexible(widget.Scroll(body)))
		if !self {
			rows = append(rows, widget.Padding(popoutField(m, p, look, draft, shut), 8, 16, 16, 16))
		} else {
			rows = append(rows, widget.EmptyBox().Height(4))
		}
		return widget.Within(look.framed(rows, profileEffect(m, p.Effect, popoutWidth))).OnHover(func(over bool) { ggui.RunAction(ggui.SetTo(hover, over)) })
	})
}

// smallCard is what the small card of an account is made of: the popup of
// anyone's, and this account's own over its bar. opens makes what it is
// given open the whole profile.
type smallCard struct {
	m     *Model
	st    profileState
	look  profileLook
	opens func(ggui.Widget) ggui.Widget
	// shut closes the card before something else is shown.
	shut ggui.Action
	// whole opens the whole profile.
	whole ggui.Action
	// note, if any, follows the name.
	note ggui.Widget
}

// cardRim is where the parts of a card's head lie: its picture, how far its
// buttons are from the right and the top, and how tall it is.
type cardRim struct {
	face             ggui.Point
	right, top, tall float64
}

// within is the same seen from within a frame.
func (r cardRim) within(frame float64) cardRim {
	return cardRim{ggui.Pt(r.face.X-frame, r.face.Y-frame), r.right - frame, r.top - frame, r.tall - frame}
}

// head is the banner, the picture half over it, and beside the picture what
// the account says it is doing.
func (c smallCard) head(menus profileMenus, rim cardRim) ggui.Widget {
	p := c.st.profile
	return widget.Stack(widget.Column(
		profileBanner(p, popoutBanner),
		widget.EmptyBox().Height(rim.tall-popoutBanner),
	).Stretch()).
		// The picture and its ring reach below the header.
		Over(widget.Align(&overhang{BoxWidget: widget.Box(widget.Padding(
			c.opens(profileFace(c.m, c.st, popoutFace, popoutRing, 16)), rim.face.Y-popoutRing, 0, 0, rim.face.X-popoutRing,
		))}).Left().Top()).
		Over(widget.Align(widget.Padding(popoutButtons(c.m, p, menus, c.whole), rim.top, rim.right, 0, 0)).Right().Top()).
		Over(popoutSaying(c.m, c.st, c.look))
}

// names are the account's name, and under it its handle, its pronouns, the
// tag it wears and its badges.
func (c smallCard) names() ggui.Widget {
	p := c.st.profile
	name, below := c.opens(styledName(p.User.Name, c.m.shape.styleOf(p), nameType{size: 20, line: 1.2, weight: ggui.WeightSemibold, lines: 3, light: c.look.light, ink: theme.Fg, moves: true})), 0.0
	if p.User.Bot || p.User.System {
		name, below = widget.Row(widget.Flexible(name), listTag(c.m, p.User)).Gap(4).Align(widget.AlignCenter), 8
	}
	if c.note != nil {
		name = widget.Row(widget.Flexible(name), c.note).Gap(4).Align(widget.AlignCenter)
	}
	handle := p.User.Username
	if p.Discrim != "" {
		handle += "#" + p.Discrim
	}
	under := []ggui.Widget{widget.Padding(widget.Text(handle).Size(14).LineHeight(18.0/14).Color(strongColor).NoWrap().Ellipsis(), 3, 0)}
	if p.Pronouns != "" {
		under = append(under,
			widget.Box(widget.EmptyBox().Size(4, 4).Radius(2).Fill(theme.Fg)).Height(18).Pad(7, 0),
			widget.Text(p.Pronouns).Size(14).NoWrap().Ellipsis())
	}
	if !p.User.Bot && p.User.Tag != "" {
		under = append(under, popoutTag(c.m, p.User))
	}
	if len(p.Badges) > 0 {
		badges := profileBadges(c.m, p, c.look, 20)
		if p.User.Bot { // of an app there is no pill around them
			badges = badgeRow(c.m, p, badgesShown, 20)
		}
		under = append(under, widget.Padding(badges, 1, 0))
	}
	return widget.Column(name, widget.Wrap(under...).Gap(6).RunGap(2).Align(widget.AlignCenter)).Gap(below).Stretch()
}

// tells is what there is of an account under its names: what it says of
// itself, its games, and what it is doing.
func (c smallCard) tells() []ggui.Widget {
	return slices.Concat(c.bio(), c.games(12), c.does())
}

func (c smallCard) bio() []ggui.Widget {
	p := c.st.profile
	if p.Bio == "" {
		return nil
	}
	// Three lines of it, and the way to the rest.
	bio := []ggui.Widget{widget.Box(widget.Styled(messageBody(c.m, backend.Message{Content: p.Bio})).Size(14)).MaxHeight(60).Clip()}
	if longBio(p.Bio) {
		bio = append(bio, widget.Align(c.opens(widget.Text("View Full Bio").Size(12).Color(strongColor).NoWrap())).Left())
	}
	return []ggui.Widget{widget.Column(bio...).Gap(8).Stretch()}
}

func (c smallCard) games(size float64) []ggui.Widget {
	p := c.st.profile
	if len(p.Widgets) == 0 {
		return nil
	}
	return []ggui.Widget{c.opens(gameCollection(c.m, p.Widgets, c.look, size))}
}

func (c smallCard) does() []ggui.Widget {
	p := c.st.profile
	// A screen it shares comes first, and that it talks last.
	talk, sharing := talkCard(c.m, p, c.look, c.shut)
	if sharing {
		return []ggui.Widget{c.opens(underCard(talk, len(p.Activities) > 0, c.look))}
	}
	if len(p.Activities) > 0 {
		return []ggui.Widget{c.opens(popoutActivity(c.m, p.Activities, c.look, talk != nil))}
	}
	if talk != nil {
		return []ggui.Widget{c.opens(talk)}
	}
	doing, what := popoutDoing(c.m, c.st)
	if what == "" {
		return nil
	}
	return []ggui.Widget{widget.Box(widget.Column(
		widget.Text(doing).Size(12).Weight(ggui.WeightMedium).Color(strongColor).NoWrap(),
		widget.Text(what).Size(14).Weight(ggui.WeightSemibold).Color(strongColor).NoWrap().Ellipsis(),
	).Gap(8).Stretch()).Pad(8).Radius(8).Fill(theme.Secondary)}
}

// framed is the small card itself around its rows, under the effect the
// account wears.
func (l profileLook) framed(rows []ggui.Widget, effect ggui.Widget) ggui.Widget {
	if !l.themed {
		inner := widget.Box(widget.Stack(widget.Column(rows...).Stretch()).Over(effect)).Radius(8).Clip().Fill(theme.Card)
		return widget.Box(inner).Width(popoutWidth+2).Radius(9).Border(1, liftLine).Shadow(liftShadow...)
	}
	// The profile's own two colors are around the card as a thin frame, and
	// under a veil within it.
	inner := widget.Box(l.under(widget.Stack(widget.Column(rows...).Stretch()).Over(effect), l.card, popoutBanner, 0)).Radius(6).Clip()
	return l.over(widget.Box(l.under(widget.Padding(inner, 2), l.frame, popoutBanner, 0)).
		Width(popoutWidth + 4).Radius(8).Clip().Shadow(liftShadow...))
}

// popoutButtons are the round buttons over a card's banner: to ask the
// account to be a friend, and the menu of what else can be done with it.
func popoutButtons(m *Model, p backend.Profile, menus profileMenus, whole ggui.Action) ggui.Widget {
	if p.User.ID == m.self {
		return ggui.Empty()
	}
	who := p.User
	// The menus open to the left of their buttons.
	menu := func(glyph ggui.Widget, name string, open *ggui.StateValue[bool], entries ...ui.MenuEntry) ggui.Widget {
		menu := ui.MenuWith(glyph, entries...).Name(name)
		menu.Trigger().Variant(bannerButton).Pad(0).Radius(16)
		menu.Popup().BindOpen(open).Side(widget.PopupLeft).Gap(8)
		return ui.Tooltip(widget.Box(menu).Size(32, 32), name)
	}
	more := lucide.Ellipsis.Icon().Size(16)
	if who.System {
		return menu(more, "More", menus.more, m.channelEntries(m.directWith(who))...)
	}
	return ggui.View(ggui.Map(m.Contacts, func(cs []backend.Contact) backend.Relation { return relationIn(cs, who.ID) }), func(r backend.Relation) ggui.Widget {
		button := func(icon ggui.Widget, name string, to backend.Relation) ggui.Widget {
			return ui.Tooltip(widget.Box(ui.ButtonWith(icon, func(u ggui.UI) { m.SetRelation(u, who.ID, to) }).
				Variant(bannerButton).Pad(0).Radius(16).Name(name)).Size(32, 32), name)
		}
		var out []ggui.Widget
		switch {
		case who.Bot:
		case r == backend.RelationNone:
			out = append(out, button(glyph("invite", 16), "Add Friend", backend.RelationFriend))
		case r == backend.RelationFriend:
			out = append(out, menu(lucide.UserCheck.Icon().Size(16), "Friend", menus.friend, ui.MenuItem("Remove Friend", func(ggui.UI) {
				m.port.Post(func(u ggui.UI) { m.confirmUnfriend(u, who) })
			})))
		case r == backend.RelationIncoming:
			out = append(out, button(lucide.UserCheck.Icon().Size(16), "Accept Friend Request", backend.RelationFriend))
		case r == backend.RelationOutgoing:
			out = append(out, button(lucide.UserX.Icon().Size(16), "Cancel Friend Request", backend.RelationNone))
		}
		out = append(out, menu(more, "More", menus.more, m.profileEntries(p, r, ui.MenuItem("View Full Profile", whole))...))
		return widget.Row(out...).Gap(8)
	})
}

// directWith is the direct message with an account, as far as the list has
// one.
func (m *Model) directWith(who backend.User) (found backend.Channel) {
	ggui.RunAction(func(u ggui.UI) {
		for _, c := range u.Peek(m.Channels) {
			if c.Kind == backend.KindDM && c.Peer.ID == who.ID {
				found = c
			}
		}
	})
	return found
}

// profileSide is the profile beside a direct message: the small card with
// more of it, as tall as there is room, and at its foot the way to the
// whole.
func profileSide(m *Model, who backend.User) ggui.Widget {
	return m.askFirst(who, ggui.State(false), func(why unheard, yes, never ggui.Action) ggui.Widget {
		inner := widget.Box(askOnCard(who, why, sideGhost, func(w ggui.Widget) ggui.Widget { return w }, yes, never)).Radius(8).Clip().Fill(theme.Card).Outline(1, liftLine)
		return theme.Override(func(t *theme.Tokens) { t.Card = t.Muted }, widget.Box(inner).Width(popoutWidth+4))
	}, func() ggui.Widget { return sideCard(m, who) })
}

func sideCard(m *Model, who backend.User) ggui.Widget {
	state, menus, hover := newProfileState(who), newProfileMenus(), ggui.State(false)
	if s := m.session; s != nil {
		m.port.Post(func(u ggui.UI) { m.loadProfile(s, backend.Home, who, state, ggui.State(""), false) })
	}
	whole := func(u ggui.UI) { m.showProfile(u, who, true) }
	opens := func(w ggui.Widget) ggui.Widget {
		if who.System {
			return w // of which there is no more
		}
		return widget.Pointer(w).Cursor(ggui.CursorShapePointer).OnTap(whole)
	}
	now := ggui.Combine(state, m.isAway(who.ID), func(st profileState, away bool) profileNow { return profileNow{st, away} })
	return ggui.View(now, func(now profileNow) ggui.Widget {
		st, p := now.profileState, now.profile
		look := m.profileLook(p)
		card := smallCard{m: m, st: st, look: look, opens: opens, shut: func(ggui.UI) {}, whole: whole}
		if !who.System {
			card.note = noteButton(m, hover, p, func(u ggui.UI) { m.port.Post(func(u ggui.UI) { m.editNote(u, who) }) })
		}
		heads := []ggui.Widget{card.names()}
		if shared := popoutShared(p, look, false, true); shared != nil {
			heads = append(heads, opens(shared))
		}
		parts := []ggui.Widget{widget.Column(heads...).Gap(8).Stretch()}
		if st.err != "" {
			parts = []ggui.Widget{notWhole(st.err), parts[0]}
		}
		if now.away {
			parts = append(parts, m.awayNote(who, look, 16))
		}
		if p.Private {
			parts = append(parts, privateNote(p, look))
		}
		parts = append(parts, card.bio()...)
		came := "Member Since"
		if who.Bot || who.System {
			came = "Created On"
		}
		parts = append(parts, widget.Column(
			widget.Text(came).Size(12).LineHeight(16.0/12).Weight(ggui.WeightSemibold).Color(strongColor),
			widget.Text(who.ID.Time().Local().Format("Jan 2, 2006")).Size(14).LineHeight(18.0/14),
		).Gap(8).Stretch())
		if last := slices.Concat(card.does(), card.games(14)); len(last) > 0 {
			parts = append(parts, widget.Column(last...).Gap(8).Stretch())
		}
		rows := []ggui.Widget{
			widget.Expanded(widget.Scroll(widget.Column(
				card.head(menus, cardRim{face: ggui.Pt(16, 57), right: 8, top: 8, tall: popoutHeader}),
				widget.Padding(widget.Column(parts...).Gap(20).Stretch(), 12, 16, 16, 16),
			).Stretch())),
		}
		if !who.System {
			rows = append(rows, widget.Padding(widget.Box(widget.Row(widget.Expanded(ui.ButtonWith(widget.Text("View Full Profile").Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).NoWrap(), whole).Name("View Full Profile").Secondary().Radius(8))).Stretch()).Height(40), 16))
		}
		hovered := func(w ggui.Widget) ggui.Widget {
			return widget.Within(w).OnHover(func(over bool) { ggui.RunAction(ggui.SetTo(hover, over)) })
		}
		effect := profileEffect(m, p.Effect, popoutWidth)
		if look.themed {
			return hovered(look.framed(rows, effect))
		}
		inner := widget.Box(widget.Padding(widget.Box(widget.Stack(widget.Column(rows...).Stretch()).Over(effect)).Radius(6).Clip(), 2)).Radius(8).Fill(theme.Card).Outline(1, liftLine)
		// It lies on the ground of a field, not on that of a card.
		return theme.Override(func(t *theme.Tokens) { t.Card = t.Muted }, hovered(widget.Box(inner).Width(popoutWidth+4)))
	})
}

// noteButton leads to what the account noted of another, and tells it. It is
// there while the pointer is over the card.
func noteButton(m *Model, hover ggui.Source[bool], p backend.Profile, whole ggui.Action) ggui.Widget {
	label := "Add Note"
	if p.Note != "" {
		label = "Edit Note"
	}
	return ggui.If(hover, func() ggui.Widget {
		return ui.Tooltip(widget.Box(ui.ButtonWith(glyph("note", 16).Color(subtleColor), whole).Ghost().Pad(0).Radius(4).
			Name(label)).Size(24, 24), cmpOr(p.Note, label+" (only visible to you)"))
	})
}

// privateNote says that a profile is shown to friends alone.
func privateNote(p backend.Profile, look profileLook) ggui.Widget {
	return widget.Box(
		widget.Text(p.User.Name+"'s profile is private, so some info is hidden. Add them as a friend to see more.").Size(14).LineHeight(18.0/14),
	).Pad(11).Radius(8).Fill(look.glass()).Border(1, look.edge())
}

// doingKinds are how Discord begins the line of what an account does,
// where it is something other than words of its own.
var doingKinds = []string{"Playing", "Listening to", "Watching", "Streaming", "Competing in"}

// popoutLine is what the account is doing as one line: the profile's own
// word of it, or the member list's until that is here.
func popoutLine(l backend.MemberList, st profileState) string {
	doing := st.profile.Activity
	if mem, ok := memberNow(l, st.profile.User.ID); ok && doing == "" {
		doing = mem.Activity
	}
	return doing
}

// popoutSays is what the account says of itself, with the emoji it chose.
func popoutSays(l backend.MemberList, st profileState) (backend.Emoji, string) {
	if d := st.profile.Doing; d.Says != "" || d.Emoji.Name != "" {
		return d.Emoji, d.Says
	}
	kind, line := doingKind(popoutLine(l, st))
	if kind != "" {
		return backend.Emoji{}, ""
	}
	return backend.Emoji{}, line
}

// sayingBubble is the bubble with an account's words by its picture, up to
// wide. at says how far from the left and the top it stands, and dots where
// those are that lead to it.
func sayingBubble(m *Model, st profileState, look profileLook, size ggui.Size, wide float64, at ggui.Point, dots ...ggui.Rect) ggui.Widget {
	return ggui.View(m.Members, func(l backend.MemberList) ggui.Widget {
		emoji, line := popoutSays(l, st)
		if line == "" && emoji.Name == "" {
			return ggui.Empty()
		}
		var words []ggui.Widget
		if emoji.Name != "" {
			words = append(words, ownEmoji(emoji, 16))
		}
		if line != "" {
			words = append(words, widget.Flexible(widget.Text(line).Size(14).LineHeight(18.0/14).MaxLines(2).Ellipsis()))
		}
		return bubble(look, size, wide, at, dots, widget.Row(words...).Gap(4))
	})
}

// bubble is the bubble itself, with words in it, as it comes out of a
// picture over a card's head.
func bubble(look profileLook, size ggui.Size, wide float64, at ggui.Point, dots []ggui.Rect, words ggui.Widget) ggui.Widget {
	out := widget.Stack(widget.EmptyBox().Size(size.W, size.H))
	put := func(w ggui.Widget, x, y float64) {
		out = out.Over(widget.Align(widget.Padding(w, y, 0, 0, x)).Left().Top())
	}
	for _, d := range dots {
		put(widget.EmptyBox().Size(d.Size.W, d.Size.H).Radius(d.Size.W/2).Fill(look.raised()).Border(1, theme.Border), d.Origin.X, d.Origin.Y)
	}
	put(widget.Box(widget.Hug(words)).Pad(8, 12).Radius(16).Fill(look.raised()).Border(1, theme.Border).MaxWidth(wide), at.X, at.Y)
	return out
}

// popoutDots are the two dots between the picture of a small card and its
// bubble.
var popoutDots = [2]ggui.Rect{ggui.Rct(ggui.Pt(102, 83), ggui.Sz(10, 10)), ggui.Rct(ggui.Pt(115, 90), ggui.Sz(18, 18))}

// popoutSaying is the bubble beside a card's picture with the words the
// account has set for itself.
func popoutSaying(m *Model, st profileState, look profileLook) ggui.Widget {
	return sayingBubble(m, st, look, ggui.Sz(popoutWidth, popoutHeader), 179, ggui.Pt(105, 98), popoutDots[:]...)
}

// profileSaying is the same bubble on the whole profile, where the card
// is 400 wide and the picture 120: as measured, the bubble starts 172
// from the card's left and 132 from its top.
func profileSaying(m *Model, st profileState, look profileLook) ggui.Widget {
	return sayingBubble(m, st, look, ggui.Sz(profileCard, 180), 212, ggui.Pt(172, 132),
		ggui.Rct(ggui.Pt(169, 117), ggui.Sz(10, 10)), ggui.Rct(ggui.Pt(182, 124), ggui.Sz(18, 18)))
}

// doingKind splits a line of what an account does into Discord's word for
// the kind of thing and the thing, or returns no kind for words of the
// account's own.
func doingKind(line string) (kind, what string) {
	for _, k := range doingKinds {
		if rest, ok := strings.CutPrefix(line, k+" "); ok {
			return k, rest
		}
	}
	return "", line
}

// popoutDoing is what the account does, for the card of it in the body.
func popoutDoing(m *Model, st profileState) (kind, what string) {
	ggui.RunAction(func(u ggui.UI) { kind, what = doingKind(popoutLine(u.Peek(m.Members), st)) })
	if kind == "" {
		return "", ""
	}
	return kind, what
}

// popoutTag is the server tag an account wears, as its card has it.
func popoutTag(m *Model, u backend.User) ggui.Widget {
	parts := []ggui.Widget{}
	if u.TagBadge != "" {
		parts = append(parts, widget.AsyncImage(u.TagBadge).Loader(loadImage).Size(14, 14).Fit(ggui.FitContain).
			Placeholder(widget.EmptyBox().Size(14, 14)).Alt("tag badge"))
	}
	parts = append(parts, widget.Text(u.Tag).Size(12).Color(theme.Fg).NoWrap())
	chip := widget.Box(widget.Row(parts...).Gap(2).Align(widget.AlignCenter)).Height(24).Pad(0, 8).Radius(8).Fill(pollTile).Border(1, theme.Border)
	if !u.TagGuild.Valid() {
		return chip
	}
	open := ggui.State(false)
	card := ggui.If(open, func() ggui.Widget { return tagCard(m, u.TagGuild, u.Tag, u.TagBadge, ggui.SetTo(open, false)) })
	return widget.Popup(ui.ButtonWith(chip, ggui.SetTo(open, true)).Ghost().Pad(0).Radius(8).Name("Server tag "+u.Tag), card).
		BindOpen(open).Side(widget.PopupRight).Gap(8)
}

// popoutShared is the line of what the account shares with this one: the
// friends and the servers, with the servers' pictures.
func popoutShared(p backend.Profile, look profileLook, self, large bool) ggui.Widget {
	if self || len(p.Mutual)+p.MutualFriends == 0 {
		return nil
	}
	count := func(n int, one string) string {
		if n == 1 {
			return "1 " + one
		}
		return fmt.Sprintf("%d %ss", n, one)
	}
	size, ink := 12.0, subtleColor
	if large {
		size = 14
	}
	if look.themed {
		ink = channelColor
	}
	words := func(text string) ggui.Widget {
		return widget.Text(text).Size(size).LineHeight((size + 4) / size).Color(ink).NoWrap()
	}
	// The pictures are of the friends, or without one of the servers.
	var parts, faces []ggui.Widget
	if p.MutualFriends > 0 {
		for _, f := range p.Friends[:min(len(p.Friends), 3)] {
			faces = append(faces, picture(f.AvatarURL, f.Name, 16, 8))
		}
		part := []ggui.Widget{words(count(p.MutualFriends, "Mutual Friend"))}
		if len(faces) > 0 {
			part = append([]ggui.Widget{widget.Row(faces...).Gap(-3)}, part...)
		}
		parts = append(parts, widget.Row(part...).Gap(4).Align(widget.AlignCenter))
	}
	if n := len(p.Mutual); n > 0 {
		part := []ggui.Widget{words(count(n, "Mutual Server"))}
		if len(parts) > 0 {
			parts = append(parts, widget.EmptyBox().Size(4, 4).Radius(2).Fill(ink))
		} else {
			for _, g := range p.Mutual[:min(n, 3)] {
				faces = append(faces, serverFace(g.IconURL, g.Name, 16, 5))
			}
			part = append([]ggui.Widget{widget.Row(faces...).Gap(-3)}, part...)
		}
		parts = append(parts, widget.Row(part...).Gap(4).Align(widget.AlignCenter))
	}
	return widget.Align(widget.Box(widget.Row(parts...).Gap(6).Align(widget.AlignCenter)).Pad(4, 0, 5, 0)).Left()
}

// longBio is whether what an account says of itself is more than a card
// shows of it.
func longBio(bio string) bool {
	lines := 0
	for _, line := range strings.Split(strings.TrimSpace(bio), "\n") {
		// About forty letters go on a line of the card.
		lines += 1 + int(inkWidth(line, 14)/(popoutWidth-32))
	}
	return lines > 3
}

// inkWidth is about how wide text is at a size, for laying out what
// cannot be measured before it is drawn: a letter of the East is as wide
// as it is high, and one of the West about half of that.
func inkWidth(text string, size float64) float64 {
	w := 0.0
	for _, r := range text {
		switch {
		case r == ' ':
			w += 0.28
		case r >= 0x1100:
			w += 1
		case r == 'm' || r == 'w' || r == 'M' || r == 'W' || (r >= 'A' && r <= 'Z'):
			w += 0.66
		case r == 'i' || r == 'l' || r == '.' || r == ',' || r == '[' || r == ']' || r == 'j' || r == 't' || r == 'f' || r == 'r':
			w += 0.36
		default:
			w += 0.56
		}
	}
	return w * size
}

// rolePill is a role as a profile shows it: its dot, its name, and its
// picture if it has one.
func rolePill(r backend.Role, width float64) ggui.Widget {
	dot := widget.Box(pillMark(r)).Pad(0, 4)
	name := widget.Text(r.Name).Size(12).Color(strongColor).NoWrap().Ellipsis()
	// A pill is as wide as its name, up to the width given: without one
	// it does not stretch over the line it is on.
	parts := []ggui.Widget{dot, name}
	if width > 0 {
		parts[1] = widget.Flexible(name)
	}
	if r.Icon != "" {
		parts = append(parts, widget.Padding(roleGlyph(r.Icon), 0, 0, 0, 4))
	}
	pill := widget.Box(widget.Row(parts...).Align(widget.AlignCenter)).Height(24).Pad(0, 8, 0, 2).Radius(8).Border(1, pillBorder)
	if width > 0 {
		pill = pill.MaxWidth(width)
	}
	return pill
}

// pillBorder is the line around a role's pill: faint, on a dark ground
// and on a light one.
var pillBorder = theme.Fg.Alpha(0.12)

// pillMark is the dot of a role's pill, 12 across: of its color, or of
// its colors from side to side, or Discord's gray for a role with none.
func pillMark(r backend.Role) ggui.Widget {
	dot := widget.EmptyBox().Size(12, 12).Radius(6)
	switch {
	case r.Color2 != 0:
		stops := gradientStops(r.Color, r.Color2, r.Color3)
		colors := make([]color.Color, len(stops))
		for i, c := range stops {
			colors[i] = c
		}
		return dot.Gradient(ggui.LinearGradient(0, ggui.Stops(colors...)...))
	case r.Color != 0:
		return dot.Fill(rgb(r.Color))
	}
	return dot.Fill(rgb(0xc4c9ce))
}

// roleGlyph is a role's picture at the size a pill has it.
func roleGlyph(icon string) ggui.Widget {
	if strings.HasPrefix(icon, "https://") {
		return widget.AsyncImage(icon).Loader(loadImage).Size(12, 12).Fit(ggui.FitContain).
			Placeholder(widget.EmptyBox().Size(12, 12)).Alt("role icon")
	}
	return widget.Text(icon).Size(11).NoWrap()
}

// pillWidth is about how wide a role's pill is.
func pillWidth(r backend.Role) float64 {
	w := 2 + 20 + inkWidth(r.Name, 12) + 8 + 2
	if r.Icon != "" {
		w += 16
	}
	return math.Ceil(w)
}

// popoutRoles are a card's roles: all of them, or as many as go on two
// rows with a count of the rest that shows them.
func popoutRoles(roles []backend.Role, all bool, toggle ggui.Action) ggui.Widget {
	const width, gap, more = float64(popoutWidth - 32), 4.0, 36.0
	counter := func(label, name string) ggui.Widget {
		return ui.ButtonWith(widget.Box(widget.Center(widget.Text(label).Size(12).Color(subtleColor).NoWrap())).Height(24).Pad(0, 8, 0, 6).Radius(8).Border(1, pillBorder),
			toggle).Ghost().Pad(0).Radius(8).Name(name)
	}
	if all {
		pills := make([]ggui.Widget, 0, len(roles)+1)
		for _, r := range roles {
			pills = append(pills, rolePill(r, width))
		}
		if hidden(roles, width, gap, more) > 0 {
			pills = append(pills, counter("Show less", "Show fewer roles"))
		}
		return widget.Wrap(pills...).Gap(gap).RunGap(gap)
	}
	// The rows are laid by hand: what does not go on the last one with
	// the count beside it is counted.
	rest := hidden(roles, width, gap, more)
	shown := roles[:len(roles)-rest]
	var lines []ggui.Widget
	var row []ggui.Widget
	used := 0.0
	flush := func() {
		if len(row) > 0 {
			lines, row, used = append(lines, widget.Row(row...).Gap(gap)), nil, 0
		}
	}
	for i, r := range shown {
		w := min(pillWidth(r), width)
		if len(row) > 0 && used+gap+w > width && len(lines) < popoutRoleRows-1 {
			flush()
		}
		if len(row) > 0 {
			used += gap
		}
		used += w
		// The last of a row gives way, where the guess of its width was
		// short.
		if last := i == len(shown)-1 || used+gap+min(pillWidth(shown[i+1]), width) > width && len(lines) < popoutRoleRows-1; last {
			row = append(row, widget.Flexible(rolePill(r, width)))
		} else {
			row = append(row, rolePill(r, width))
		}
	}
	if rest > 0 {
		row = append(row, counter(fmt.Sprintf("+%d", rest), fmt.Sprintf("Show %d more roles", rest)))
	}
	flush()
	return widget.Column(lines...).Gap(gap)
}

// hidden is how many roles two rows leave out.
func hidden(roles []backend.Role, width, gap, more float64) int {
	rows, used, shown := 0, 0.0, 0
	for i, r := range roles {
		w := min(pillWidth(r), width)
		room := width
		if rows == popoutRoleRows-1 && i < len(roles)-1 {
			room -= more + gap
		}
		if used > 0 && used+gap+w > room {
			if rows == popoutRoleRows-1 {
				break
			}
			rows, used = rows+1, 0
		}
		if used > 0 {
			used += gap
		}
		used += w
		shown++
	}
	return len(roles) - shown
}

// emojiInto is the button that opens the picker, which writes the emoji that
// is picked after what is in draft.
func emojiInto(m *Model, face ggui.Widget, draft *ggui.StateValue[string]) ggui.Widget {
	return pickerButton(m, face, "Add Emoji", nil, tabEmoji, picks{emoji: func(u ggui.UI, e backend.Emoji) {
		text := u.Peek(draft)
		if text != "" && !strings.HasSuffix(text, " ") {
			text += " "
		}
		if e.ID.Valid() {
			u.Set(draft, text+":"+e.Name+": ")
			return
		}
		u.Set(draft, text+e.Name+" ")
	}})
}

// popoutField is the field at a card's foot that writes to the account,
// with the emoji to put in it.
func popoutField(m *Model, p backend.Profile, look profileLook, draft *ggui.StateValue[string], shut ggui.Action) ggui.Widget {
	label := "Message @" + p.User.Name
	send := func(text string) {
		if text = strings.TrimSpace(text); text == "" {
			return
		}
		m.port.Post(func(u ggui.UI) {
			shut(u)
			m.sendTo(p.User.ID, text)
		})
	}
	field := widget.TextInput(draft).Lines(1).Name(label).Placeholder(label).Style(ggui.TextStyle{Size: 14, LineHeight: 22.0 / 14}).
		OnKey(func(ev ggui.KeyEvent) bool {
			if ev.Kind != ggui.KeyPress || ev.Key != ggui.KeyEnter || ev.Mods.Shift {
				return false
			}
			var text string
			ggui.RunAction(func(u ggui.UI) { text = u.Peek(draft) })
			send(text)
			return true
		})
	quiet := subtleColor
	if look.themed {
		quiet = channelColor
	}
	emoji := emojiInto(m, glyph("emoji", 20).Color(quiet), draft)
	at := new(ggui.FocusRef)
	box := widget.Box(widget.Row(
		widget.Expanded(reached(at, widget.Padding(at.Attach(widget.AutoFocus(field)), 11, 0, 11, 15))),
		widget.Padding(widget.Box(emoji).Size(32, 32), 0, 12, 0, 0),
	).Align(widget.AlignCenter)).Radius(8)
	if look.themed {
		fill := color.Color(color.NRGBA{A: 0x05})
		if !look.light {
			fill = color.NRGBA{0xff, 0xff, 0xff, 0x1f}
		}
		return box.Height(44).Fill(fill)
	}
	return box.Height(46).Fill(inputFill).Border(1, theme.InputBorder)
}
