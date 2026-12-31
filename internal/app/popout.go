package app

import (
	"fmt"
	"image/color"
	"math"
	"strings"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/platform"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// The sizes of the small card of an account that opens beside its name,
// as Discord's is measured.
const (
	popoutWidth  = 300
	popoutBanner = 105
	popoutHeader = 140
	popoutFace   = 80
	popoutRing   = 6
	// popoutHeight is the most the card grows to: past it what is between
	// its head and its field scrolls.
	popoutHeight = 693
	// popoutBadges is how many badges are shown before the rest are
	// counted, and popoutRoleRows how many rows of roles before they are.
	popoutBadges   = 6
	popoutRoleRows = 2
)

// bannerButton is a round button over a profile's banner.
var bannerButton = ui.NewVariant("banner", func(*theme.Theme) ui.ButtonStyle {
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
	state := ggui.State(profileState{loading: true, profile: backend.Profile{User: who}}).
		WithEqual(func(a, b profileState) bool { return false })
	note, draft := ggui.State(""), ggui.State("")
	allRoles := ggui.State(false)
	if s := m.session; s != nil {
		m.port.Post(func(u ggui.UI) { m.loadProfile(s, u.Peek(m.Guild), who, state, note, false) })
	}
	whole := func(u ggui.UI) {
		shut(u)
		m.port.Post(func(u ggui.UI) { m.ShowProfile(u, who) })
	}
	opens := func(w ggui.Widget) ggui.Widget {
		return widget.Pointer(w).Cursor(ggui.CursorShapePointer).OnTap(whole)
	}
	return ggui.View(state, func(st profileState) ggui.Widget {
		p := st.profile
		look := m.profileLook(p)
		self := p.User.ID == m.self

		// The head: the banner, the picture half over it, and beside the
		// picture what the account says it is doing.
		head := widget.Stack(widget.Column(
			profileBanner(p, popoutBanner),
			widget.EmptyBox().Height(popoutHeader-popoutBanner),
		).Stretch()).
			Over(widget.Align(widget.Padding(
				opens(profileFace(m, st, popoutFace, popoutRing, 16)), 61-popoutRing, 0, 0, 16-popoutRing,
			)).Left().Top()).
			Over(widget.Align(widget.Padding(popoutButtons(m, p, shut), 8, 12, 0, 0)).Right().Top()).
			Over(popoutSaying(m, st))

		// The names.
		name := widget.Row(
			widget.Flexible(opens(styledName(p.User.Name, p.NameStyle, look.light).Size(20).LineHeight(1.2).Weight(ggui.WeightSemibold).Color(strongColor).MaxLines(3).Ellipsis())),
		).Gap(4).Align(widget.AlignCenter)
		if p.User.Bot {
			name = widget.Row(
				widget.Flexible(opens(styledName(p.User.Name, p.NameStyle, look.light).Size(20).LineHeight(1.2).Weight(ggui.WeightSemibold).Color(strongColor).MaxLines(3).Ellipsis())),
				authorTag(m, p.User),
			).Gap(4).Align(widget.AlignCenter)
		}
		handle := p.User.Username
		if p.Discrim != "" {
			handle += "#" + p.Discrim
		}
		under := []ggui.Widget{widget.Text(handle).Size(14).NoWrap().Ellipsis()}
		if p.Pronouns != "" {
			under = append(under,
				widget.Box(widget.EmptyBox().Size(4, 4).Radius(2).Fill(theme.Fg)).Height(18).Pad(7, 0),
				widget.Text(p.Pronouns).Size(14).NoWrap().Ellipsis())
		}
		if !p.User.Bot && p.User.Tag != "" {
			under = append(under, popoutTag(m, p.User))
		}
		if len(p.Badges) > 0 {
			under = append(under, popoutBadgeRow(p))
		}
		names := widget.Column(name, widget.Wrap(under...).Gap(6).RunGap(2)).Stretch()
		if p.User.Bot {
			names = widget.Column(name, widget.Wrap(under...).Gap(6).RunGap(2)).Gap(8).Stretch()
		}

		parts := []ggui.Widget{names}
		if shared := popoutShared(p, self); shared != nil {
			parts = append(parts, opens(shared))
		}
		if p.Private {
			parts = append(parts, widget.Box(
				widget.Text(p.User.Name+"'s profile is private, so some info is hidden. Add them as a friend to see more.").Size(14).LineHeight(18.0/14),
			).Pad(12).Radius(8).Fill(popoutGlass).Border(1, theme.Border))
		}
		if p.User.Bot && !self {
			app := "https://discord.com/oauth2/authorize?client_id=" + p.User.ID.String()
			parts = append(parts, ui.ButtonWith(widget.Row(
				lucide.Plus.Icon().Size(16), widget.Text("Add App").Size(14).Weight(ggui.WeightMedium).NoWrap(),
			).Gap(4).Align(widget.AlignCenter), func(ggui.UI) { _ = platform.OpenURL(app) }).
				Secondary().Size(ui.ButtonSmall).Radius(8).Name("Add App"))
		}
		if p.Bio != "" {
			// Three lines of it, and the way to the rest.
			bio := []ggui.Widget{widget.Box(widget.Styled(messageBody(m, backend.Message{Content: p.Bio})).Size(14)).MaxHeight(60).Clip()}
			if longBio(p.Bio) {
				bio = append(bio, widget.Align(opens(widget.Text("View Full Bio").Size(12).Color(strongColor).NoWrap())).Left())
			}
			parts = append(parts, widget.Column(bio...).Gap(8).Stretch())
		}
		if len(p.Widgets) > 0 {
			parts = append(parts, opens(gameCollection(m, p.Widgets, look.light)))
		}
		if doing, what := popoutDoing(m, st); what != "" {
			parts = append(parts, widget.Box(widget.Column(
				widget.Text(doing).Size(12).Weight(ggui.WeightMedium).Color(strongColor).NoWrap(),
				widget.Text(what).Size(14).Weight(ggui.WeightSemibold).Color(strongColor).NoWrap().Ellipsis(),
			).Gap(8).Stretch()).Pad(8).Radius(8).Fill(theme.Secondary))
		}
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

		rows := []ggui.Widget{}
		if p.Private {
			rows = append(rows, widget.Box(widget.Center(widget.Row(
				lucide.Lock.Icon().Size(14).Color(theme.Fg), widget.Text("Private Profile").Size(14).Weight(ggui.WeightSemibold).NoWrap(),
			).Gap(4).Align(widget.AlignCenter))).Height(32).Fill(theme.Secondary))
		}
		rows = append(rows, head, widget.EmptyBox().Height(8), widget.Flexible(widget.Scroll(body)))
		if !self {
			rows = append(rows, widget.Padding(popoutField(m, p, draft, shut), 8, 16, 12, 16))
		} else {
			rows = append(rows, widget.EmptyBox().Height(4))
		}
		inner := widget.Box(widget.Column(rows...).Stretch()).Radius(8).Clip().Fill(theme.Card)
		card := widget.Box(inner).Width(popoutWidth).MaxHeight(popoutHeight).Radius(8).Border(1, theme.Border)
		if look.themed {
			// The profile's own two colors are around the card as a thin
			// frame, and under a veil within it.
			inner = widget.Box(widget.Column(rows...).Stretch()).Radius(6).Clip().Gradient(look.down(look.card))
			card = widget.Box(inner).Width(popoutWidth + 4).MaxHeight(popoutHeight + 4).Pad(2).Radius(8).Gradient(look.down(look.frame))
		}
		return look.over(card)
	})
}

// popoutGlass is the ground of a notice within a profile's card.
var popoutGlass = color.NRGBA{255, 255, 255, 24}

// popoutButtons are the round buttons over a card's banner: to ask the
// account to be a friend, and the menu of what else can be done with it.
func popoutButtons(m *Model, p backend.Profile, shut ggui.Action) ggui.Widget {
	if p.User.ID == m.self {
		return ggui.Empty()
	}
	var out []ggui.Widget
	if !p.User.Bot {
		out = append(out, ggui.View(m.Contacts, func(cs []backend.Contact) ggui.Widget {
			if relationIn(cs, p.User.ID) != backend.RelationNone {
				return ggui.Empty()
			}
			return ui.Tooltip(ui.ButtonWith(lucide.UserPlus.Icon().Size(16), func(u ggui.UI) {
				m.SetRelation(u, p.User.ID, backend.RelationFriend)
			}).Variant(bannerButton).Pad(0).Radius(16).Name("Add Friend"), "Add Friend")
		}))
	}
	menu := ui.MenuWith(lucide.Ellipsis.Icon().Size(16), m.userEntries(p.User)...).Name("More")
	menu.Trigger().Variant(bannerButton).Pad(0).Radius(16)
	out = append(out, widget.Box(menu).Size(32, 32))
	for i, w := range out[:len(out)-1] {
		out[i] = widget.Box(w).Size(32, 32)
	}
	return widget.Row(out...).Gap(8)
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

// popoutSaying is the bubble beside a card's picture with the words the
// account has set for itself.
func popoutSaying(m *Model, st profileState) ggui.Widget {
	return ggui.View(m.Members, func(l backend.MemberList) ggui.Widget {
		line := popoutLine(l, st)
		if kind, _ := doingKind(line); line == "" || kind != "" {
			return ggui.Empty()
		}
		ground := theme.Secondary
		dot := func(size float64) ggui.Widget {
			return widget.Box(widget.EmptyBox()).Size(size, size).Radius(size/2).Fill(ground).Border(1, theme.Border)
		}
		bubble := widget.Box(widget.Text(line).Size(14).LineHeight(18.0/14).Color(strongColor).NoWrap().Ellipsis()).
			Pad(8, 12).Radius(16).Fill(ground).Border(1, theme.Border).MaxWidth(179)
		return widget.Stack(widget.EmptyBox().Size(popoutWidth, popoutHeader)).
			Over(widget.Align(widget.Padding(dot(10), 83, 0, 0, 102)).Left().Top()).
			Over(widget.Align(widget.Padding(dot(18), 88, 0, 0, 116)).Left().Top()).
			Over(widget.Align(widget.Padding(bubble, 98, 0, 0, 105)).Left().Top())
	})
}

// profileSaying is the same bubble on the whole profile, where the card
// is 400 wide and the picture 120: as measured, the bubble starts 172
// from the card's left and 132 from its top.
func profileSaying(m *Model, st profileState) ggui.Widget {
	return ggui.View(m.Members, func(l backend.MemberList) ggui.Widget {
		line := popoutLine(l, st)
		if kind, _ := doingKind(line); line == "" || kind != "" {
			return ggui.Empty()
		}
		ground := theme.Secondary
		dot := func(size float64) ggui.Widget {
			return widget.Box(widget.EmptyBox()).Size(size, size).Radius(size/2).Fill(ground).Border(1, theme.Border)
		}
		bubble := widget.Box(widget.Text(line).Size(14).LineHeight(18.0/14).Color(strongColor).NoWrap().Ellipsis()).
			Pad(8, 12).Radius(16).Fill(ground).Border(1, theme.Border).MaxWidth(212)
		return widget.Stack(widget.EmptyBox().Size(profileCard, 180)).
			Over(widget.Align(widget.Padding(dot(10), 116, 0, 0, 168)).Left().Top()).
			Over(widget.Align(widget.Padding(bubble, 132, 0, 0, 172)).Left().Top())
	})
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
	parts = append(parts, widget.Text(u.Tag).Size(12).Color(strongColor).NoWrap())
	chip := widget.Box(widget.Row(parts...).Gap(2).Align(widget.AlignCenter)).Height(24).Pad(0, 8).Radius(8).Fill(pollTile).Border(1, theme.Border)
	if !u.TagGuild.Valid() {
		return chip
	}
	open := ggui.State(false)
	card := ggui.If(open, func() ggui.Widget { return tagCard(m, u.TagGuild, u.Tag, u.TagBadge, ggui.SetTo(open, false)) })
	return widget.Popup(ui.ButtonWith(chip, ggui.SetTo(open, true)).Ghost().Pad(0).Radius(8).Name("Server tag "+u.Tag), card).
		BindOpen(open).Side(widget.PopupRight).Gap(8)
}

// popoutBadgeRow are a card's badges: the first few, and how many more.
func popoutBadgeRow(p backend.Profile) ggui.Widget {
	shown := p.Badges
	if len(shown) > popoutBadges {
		shown = shown[:popoutBadges]
	}
	out := make([]ggui.Widget, 0, len(shown)+1)
	for _, b := range shown {
		out = append(out, ui.Tooltip(widget.AsyncImage(b.IconURL).Loader(loadImage).Size(20, 20).Fit(ggui.FitContain).Alt(b.Name), b.Name))
	}
	if more := len(p.Badges) - len(shown); more > 0 {
		var names []string
		for _, b := range p.Badges[len(shown):] {
			names = append(names, b.Name)
		}
		out = append(out, ui.Tooltip(widget.Box(widget.Center(widget.Text(fmt.Sprintf("+%d", more)).Size(14).Color(strongColor).NoWrap())).Height(20).Pad(0, 2),
			strings.Join(names, ", ")))
	}
	return widget.Box(widget.Row(out...).Gap(2).Align(widget.AlignCenter)).Height(24).Pad(0, 3)
}

// popoutShared is the line of what the account shares with this one: the
// friends and the servers, with the servers' pictures.
func popoutShared(p backend.Profile, self bool) ggui.Widget {
	if self || len(p.Mutual)+p.MutualFriends == 0 {
		return nil
	}
	count := func(n int, one string) string {
		if n == 1 {
			return "1 " + one
		}
		return fmt.Sprintf("%d %ss", n, one)
	}
	words := func(text string) ggui.Widget {
		return widget.Text(text).Size(12).LineHeight(16.0 / 12).Color(subtleColor).NoWrap()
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
			parts = append(parts, widget.EmptyBox().Size(4, 4).Radius(2).Fill(subtleColor))
		} else {
			for _, g := range p.Mutual[:min(n, 3)] {
				faces = append(faces, picture(g.IconURL, g.Name, 16, 5))
			}
			part = append([]ggui.Widget{widget.Row(faces...).Gap(-3)}, part...)
		}
		parts = append(parts, widget.Row(part...).Gap(4).Align(widget.AlignCenter))
	}
	return widget.Align(widget.Box(widget.Row(parts...).Gap(6).Align(widget.AlignCenter)).Pad(4, 0)).Left()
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

// popoutField is the field at a card's foot that writes to the account,
// with the emoji to put in it.
func popoutField(m *Model, p backend.Profile, draft *ggui.StateValue[string], shut ggui.Action) ggui.Widget {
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
	field := widget.TextInput(draft).Lines(1).Name(label).Placeholder(label).Style(ggui.TextStyle{Size: 14}).
		OnKey(func(ev ggui.KeyEvent) bool {
			if ev.Kind != ggui.KeyPress || ev.Key != ggui.KeyEnter || ev.Mods.Shift {
				return false
			}
			var text string
			ggui.RunAction(func(u ggui.UI) { text = u.Peek(draft) })
			send(text)
			return true
		})
	emoji := pickerButton(m, lucide.FaceSlightlySmiling.Icon().Size(20).Color(subtleColor), "Add Emoji", nil, tabEmoji, picks{emoji: func(u ggui.UI, e backend.Emoji) {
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
	return widget.Box(widget.Row(
		widget.Expanded(widget.Padding(field, 11, 0, 11, 15)),
		widget.Padding(emoji, 0, 6, 0, 0),
	).Align(widget.AlignCenter)).Radius(8).Fill(color.NRGBA{A: 31}).Border(1, theme.Border)
}
