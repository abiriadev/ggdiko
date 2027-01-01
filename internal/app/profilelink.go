package app

import (
	"regexp"
	"strconv"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

const (
	linkCardWidth  = 300
	linkCardHeight = 297
	linkCardBanner = 105
)

var profileURL = regexp.MustCompile(`^https?://(?:www\.|ptb\.|canary\.)?discord(?:app)?\.com/users/(\d+)/?$`)

// profileLink is the address of an account's profile.
func profileLink(who backend.ID) string { return "https://discord.com/users/" + who.String() }

// linkedProfile is the account whose profile is at url, or zero.
func linkedProfile(url string) backend.ID {
	at := profileURL.FindStringSubmatch(url)
	if at == nil {
		return 0
	}
	id, _ := strconv.ParseUint(at[1], 10, 64) // zero, when it is too long
	return backend.ID(id)
}

// profileLinkCard is the card under the address of an account's profile: who
// it is, what is shared with it, and the way to the whole. Of an account
// that Discord does not tell of there is none.
func profileLinkCard(m *Model, id backend.ID) ggui.Widget {
	return ggui.Component(func(ggui.Build) ggui.Widget {
		who := backend.User{ID: id}
		state, menus, note := newProfileState(who), newProfileMenus(), ggui.State("")
		if s := m.session; s != nil {
			m.loadProfile(s, backend.Home, who, state, note, false)
		}
		return ggui.View(state, func(st profileState) ggui.Widget {
			if st.err != "" {
				return ggui.Empty()
			}
			p := st.profile
			whole := func(ggui.UI) { m.port.Post(func(u ggui.UI) { m.showProfile(u, p.User, false) }) }
			under := []ggui.Widget{
				widget.Text(p.User.Name).Size(20).LineHeight(1.2).Weight(ggui.WeightSemibold).Color(strongColor).NoWrap().Ellipsis(),
				widget.Padding(widget.Text(p.User.Username).Size(14).LineHeight(18.0/14).Color(theme.Fg).NoWrap().Ellipsis(), 3, 0, 0, 0),
			}
			if shared := popoutShared(p, profileLook{}, id == m.self, true); shared != nil {
				under = append(under, widget.Padding(shared, 11, 0, 0, 0))
			}
			card := widget.Stack(widget.Column(
				profileBanner(p, linkCardBanner),
				widget.Expanded(widget.Padding(widget.Column(under...).Stretch(), 149-linkCardBanner, 15, 0, 15)),
				widget.Padding(widget.Row(widget.Expanded(ui.Button("View Profile", whole).Size(ui.ButtonSmall).Radius(8))), 0, 15, 15, 15),
			).Stretch()).
				Over(widget.Align(profileFace(m, st, popoutFace, popoutRing, 16)).Left().Top(), ggui.EdgeInsets{Left: 15 - popoutRing, Top: 61 - popoutRing}).
				Over(widget.Align(popoutButtons(m, p, menus, whole)).Right().Top(), ggui.EdgeInsets{Top: 11, Right: 11})
			return widget.Align(widget.Box(card).Size(linkCardWidth, linkCardHeight).Radius(12).Clip().Fill(theme.Card).Border(1, cardLine)).Left()
		})
	})
}
