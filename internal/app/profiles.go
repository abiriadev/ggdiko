package app

import (
	"context"
	"encoding/base64"
	"errors"
	"image"
	"image/color"
	"math"
	"net/http"
	"slices"
	"strings"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// The sizes of the profile's editor, as Discord's is measured.
const (
	// editorTab is how far the tab that brings its styles back stands out
	// at its side.
	editorTab   = 18
	stylesWidth = 242
	tileBar     = 208.0
	tileSquare  = 100.0
)

// tileGround is the ground of a tile of the styles, and tileOver that of a
// button over a picture.
var (
	tileGround = color.NRGBA{0x97, 0x97, 0x9f, 0x1f}
	tileOver   = color.NRGBA{A: 0x8f}
)

// bannerPicture makes of a picture what a profile's banner takes: its
// middle, 17 wide to 6 tall.
func bannerPicture(data []byte) ([]byte, error) {
	img, kind, err := readPicture(data)
	if err != nil {
		return nil, err
	}
	b := img.Bounds()
	if kind == "gif" || b.Dx()*6 == b.Dy()*17 && b.Dx() <= 680 {
		return data, nil
	}
	part := b
	if w := b.Dy() * 17 / 6; w < b.Dx() {
		part = image.Rect(b.Min.X+(b.Dx()-w)/2, b.Min.Y, b.Min.X+(b.Dx()-w)/2+w, b.Max.Y)
	} else if h := b.Dx() * 6 / 17; h < b.Dy() {
		part = image.Rect(b.Min.X, b.Min.Y+(b.Dy()-h)/2, b.Max.X, b.Min.Y+(b.Dy()-h)/2+h)
	}
	return scaled(img, part, 680, 240)
}

// dataURL is a picture as an address that holds it, and dataOf the picture
// back.
func dataURL(data []byte) string {
	return "data:" + http.DetectContentType(data) + ";base64," + base64.StdEncoding.EncodeToString(data)
}

func dataOf(url string) ([]byte, error) {
	_, text, ok := strings.Cut(url, ";base64,")
	if !ok || !strings.HasPrefix(url, "data:") {
		return nil, errors.New("not a picture in an address")
	}
	return base64.StdEncoding.DecodeString(text)
}

// nitroMark marks a choice that only an account with Nitro has.
func nitroMark() ggui.Widget {
	return ui.Tooltip(lucide.Gem.Icon().Size(14).Color(rgb(0xb845c1)), "Nitro")
}

// attire is how an account looks, but for what it writes of itself: what
// the styles of the editor change. Avatar and Banner are addresses.
type attire struct {
	avatar, banner        string
	accent                uint32
	theme                 [2]uint32
	decoration, nameplate backend.ID
	style                 backend.NameStyle
	tag                   backend.ID
}

func (a attire) equal(b attire) bool {
	return a.avatar == b.avatar && a.banner == b.banner && a.accent == b.accent && a.theme == b.theme &&
		a.decoration == b.decoration && a.nameplate == b.nameplate && a.style.Equal(b.style) && a.tag == b.tag
}

// dressed is what the editor of a profile reads before it shows.
type dressed struct {
	profile backend.OwnProfile
	seen    backend.Profile // as others see it, for what is not changed here
	bought  []backend.Collectible
	tags    []backend.ServerTag
	tag     backend.ID
}

// named is what was bought by its ID, or a zero one.
func (d dressed) named(id backend.ID) backend.Collectible {
	for _, c := range d.bought {
		if id.Valid() && c.ID == id {
			return c
		}
	}
	return backend.Collectible{}
}

// openProfiles opens the editor of the account's profile, a window of its
// own as in Discord: its styles down the side, and the profile as others
// see it to write into.
func (m *Model) openProfiles(u ggui.UI) { m.openServerProfile(u, backend.Home) }

// openServerProfile opens the editor at the account's profile in a server.
func (m *Model) openServerProfile(_ ggui.UI, guild backend.ID) {
	var shown ggui.OverlayHandle
	// From the client's own port, as the settings are opened: what the
	// button is drawn from may change meanwhile.
	m.port.Post(func(u ggui.UI) {
		where := ggui.State(guild)
		m.profileAt = where
		editor := ggui.View(where, func(guild backend.ID) ggui.Widget {
			return refreshing(func(reload ggui.Action) ggui.Widget {
				return profileEditor(m, guild, reload, func(ggui.UI) { shown.Dismiss() })
			})
		})
		shown = u.Present(ggui.NewOverlay(ggui.OverlaySpec{
			Layer: ggui.LayerModal, Modal: true, TrapFocus: true, DismissOnEsc: true,
			Scrim: windowScrim,
			Build: func(func()) ggui.Widget {
				return editor
			},
		}))
	})
}

// profileEditor reads a profile of the account, and shows it to change.
func profileEditor(m *Model, guild backend.ID, reload, shut ggui.Action) ggui.Widget {
	return ggui.Component(func(ggui.Build) ggui.Widget {
		got := ggui.State(loaded[dressed]{loading: true}).WithEqual(func(a, b loaded[dressed]) bool { return false })
		var me backend.User
		ggui.RunAction(func(u ggui.UI) { me = u.Peek(m.Me) })
		var v dressed
		m.attempt(func(ctx context.Context, s backend.Session) (err error) {
			if v.profile, err = s.OwnProfile(ctx, guild); err != nil {
				return err
			}
			// A shop or a profile that does not answer leaves the rest to
			// change.
			v.seen, _ = s.Profile(ctx, guild, me.ID)
			v.bought, _ = s.Collectibles(ctx)
			v.tags, v.tag = s.ServerTags(), s.Me().TagGuild
			return nil
		}, func(u ggui.UI, err error) {
			next := loaded[dressed]{got: v}
			if err != nil {
				next.err = err.Error()
			}
			u.Set(got, next)
		})
		return ggui.View(got, func(st loaded[dressed]) ggui.Widget {
			if note, ok := pageNote(st, "the profile"); ok {
				return (&profileFrame{styles: true}).window(editorBox(widget.Stack(widget.Row(widget.Expanded(widget.Column(widget.Expanded(note)).Stretch())).Stretch()).Over(editorShut(shut))))
			}
			return profileFields(m, guild, st.got, reload, shut)
		})
	})
}

func editorBox(inside ggui.Widget) *widget.BoxWidget {
	return widget.Box(inside).Fill(theme.Bg).Border(1, theme.Border)
}

func editorShut(shut ggui.Action) ggui.Widget {
	return widget.Align(widget.Padding(ui.ButtonWith(lucide.X.Icon().Size(16), shut).Secondary().Size(ui.ButtonIcon).Name("Close profile editor"), 8)).Right().Top()
}

// tint reads a color as it is typed: with the bit that tells black from
// none, 0 for none, and false for what is no color.
func tint(text string) (uint32, bool) {
	if strings.TrimSpace(text) == "" {
		return 0, true
	}
	c, ok := colorOf(text)
	return c | 1<<24, ok
}

func profileFields(m *Model, guild backend.ID, d dressed, reload, shut ggui.Action) ggui.Widget {
	p := d.profile
	premium := m.session != nil && m.session.Premium()
	name, pronouns, bio := ggui.State(p.Name), ggui.State(p.Pronouns), ggui.State(p.Bio)
	was := attire{
		avatar: p.AvatarURL, banner: p.BannerURL, accent: p.Accent, theme: p.Theme,
		decoration: p.Decoration, nameplate: p.Nameplate, style: p.Style, tag: d.tag,
	}
	now := ggui.State(was).WithEqual(attire.equal)
	change := func(u ggui.UI, set func(*attire)) {
		a := u.Peek(now)
		set(&a)
		u.Set(now, a)
	}

	// What is changed waits for Save, which sends it together.
	type pending struct {
		edit  backend.ProfileEdit
		dirty bool
	}
	trying := ggui.State(false)
	edit := ggui.Derived(func(r ggui.Read) pending {
		var out pending
		if r.Get(trying) {
			return out // what is only tried is not saved
		}
		words := func(to **string, value, was string) {
			if v := strings.TrimSpace(value); v != was {
				*to, out.dirty = &v, true
			}
		}
		words(&out.edit.Name, r.Get(name), p.Name)
		words(&out.edit.Pronouns, r.Get(pronouns), p.Pronouns)
		words(&out.edit.Bio, r.Get(bio), p.Bio)
		a := r.Get(now)
		picture := func(to **[]byte, url, was string) {
			if url == was {
				return
			}
			data, err := dataOf(url)
			if err != nil {
				data = []byte{}
			}
			*to = &data
		}
		picture(&out.edit.Avatar, a.avatar, was.avatar)
		picture(&out.edit.Banner, a.banner, was.banner)
		if a.accent != was.accent {
			out.edit.Accent = &a.accent
		}
		if a.theme != was.theme {
			out.edit.Theme = &a.theme
		}
		if a.decoration != was.decoration {
			out.edit.Decoration = &a.decoration
		}
		if a.nameplate != was.nameplate {
			out.edit.Nameplate = &a.nameplate
		}
		if !a.style.Equal(was.style) {
			out.edit.Style = &a.style
		}
		out.dirty = out.dirty || !a.equal(was)
		return out
	}).WithEqual(func(a, b pending) bool { return false })
	dirty := ggui.Map(edit, func(e pending) bool { return e.dirty })
	save := func(u ggui.UI) {
		e, tag := u.Peek(edit).edit, u.Peek(now).tag
		m.do("The profile was not saved", func(ctx context.Context, s backend.Session) error {
			if tag != was.tag {
				if err := s.WearTag(ctx, tag); err != nil {
					return err
				}
			}
			if e == (backend.ProfileEdit{}) {
				return nil
			}
			return s.EditProfile(ctx, guild, e)
		}, func(u ggui.UI) {
			m.forgetProfile(m.self)
			reload(u)
		})
	}
	// With something unsaved, Discord does not let the profile go: its bar
	// turns red instead.
	warned := ggui.State(false)
	leave := func(do ggui.Action) ggui.Action {
		return func(u ggui.UI) {
			if u.Peek(dirty) {
				u.Set(warned, true)
				return
			}
			do(u)
		}
	}

	ed := &profileEdits{m: m, guild: guild, d: d, premium: premium, now: now, was: was, change: change,
		name: name, pronouns: pronouns, bio: bio, trying: trying}
	bar := ggui.If(dirty, func() ggui.Widget {
		return widget.Align(widget.Padding(ggui.View(warned, func(red bool) ggui.Widget {
			var ground color.Color = theme.Card
			if red {
				ground = theme.Destructive
			}
			return widget.Box(widget.Row(
				widget.Expanded(widget.Text("Don't forget to save your changes!").Size(16).Weight(ggui.WeightMedium).Color(strongColor).MaxLines(2)),
				ui.Button("Reset", reload).Secondary().Name("Reset"),
				ui.ButtonWith(widget.Text("Save"), save).Variant(rowSave).Name("Save Changes"),
			).Gap(8).Align(widget.AlignCenter)).Width(500).Pad(8, 8, 8, 12).Radius(12).Fill(ground).Border(1, theme.Border)
		}), 0, 16, 20, 16)).At(0.5, 1)
	})
	// Its styles are put away, and brought back by a tab that stands out at
	// the side of the window. A narrow window has no side: there is a button
	// within instead.
	open, frame := ggui.State(true), &profileFrame{styles: true}
	styled := func(shown bool) ggui.Action {
		return func(u ggui.UI) {
			frame.showStyles(shown)
			u.Set(open, shown)
		}
	}
	content := widget.Stack(ed.profile(frame)).Over(bar).Over(ggui.If(trying, ed.tryBar)).Over(editorShut(leave(shut)))
	styles := ggui.If(open, func() ggui.Widget {
		side := ggui.View(trying, func(on bool) ggui.Widget {
			if on {
				return ed.tryStyles()
			}
			return ed.styles(leave, styled(false))
		})
		return widget.Row(side, ui.Divider().Vertical()).Stretch()
	})
	tab := ggui.View(now, func(a attire) ggui.Widget {
		look := m.profileLook(ed.worn(a))
		glyph := widget.Box(widget.Row(lucide.Paintbrush.Icon().Size(16)).Align(widget.AlignCenter)).Size(32, 36).Pad(0, 8)
		button := ui.Tooltip(ui.ButtonWith(glyph, styled(true)).Variant(rowQuiet).Pad(0).Radius(0).Name("Show Styles"), "Show Styles")
		return look.over(widget.Box(look.under(button, look.ground, 0, groundTall)).
			Corners(ggui.Corners{TopLeft: 12, BottomLeft: 12}).Clip().Fill(theme.Bg).Border(1, theme.Border))
	})
	within := ui.ButtonWith(lucide.ChevronsRight.Icon().Size(16), styled(true)).Secondary().Size(ui.ButtonIcon).Name("Show Styles")
	put := ggui.Map(open, func(v bool) bool { return !v })
	return widget.Stack(frame.window(editorBox(widget.Row(styles, widget.Expanded(content)).Stretch()))).
		Under(ggui.If(put, func() ggui.Widget { return widget.Responsive(929, frame.beside(tab, 40, editorTab), ggui.Empty()) })).
		Over(ggui.If(put, func() ggui.Widget { return widget.Responsive(929, ggui.Empty(), frame.beside(within, 8, -8)) }))
}

// rowSave is the button that saves a profile, in Discord's own color
// whatever the profile's are.
var rowSave = ui.NewVariant("profile-save", func(*theme.Theme) ui.ButtonStyle {
	return ui.ButtonStyle{Fill: blurple, Hover: rgb(0x4752c4), Label: rgb(0xffffff)}
})

// profileEdits is an open editor: what is changed, and what it is changed
// from.
type profileEdits struct {
	m       *Model
	guild   backend.ID
	d       dressed
	premium bool
	was     attire
	now     *ggui.StateValue[attire]
	change  func(ggui.UI, func(*attire))

	name, pronouns, bio *ggui.StateValue[string]

	// trying is whether the account sees what it could look like with
	// Nitro, and kept what it goes back to after that.
	trying *ggui.StateValue[bool]
	kept   attire
}

// me is the account as a changed attire has it look.
func (ed *profileEdits) me(a attire) backend.User {
	var u backend.User
	ggui.RunAction(func(ui ggui.UI) { u = ui.Peek(ed.m.Me) })
	if a.avatar != ed.was.avatar || a.avatar != "" {
		u.AvatarURL = a.avatar
	}
	// What cannot be found by its ID is what the account wears already.
	wear := func(look *string, id, was backend.ID) {
		if c := ed.d.named(id); c.ID.Valid() || id != was {
			*look = c.Picture
		}
	}
	wear(&u.Decoration, a.decoration, ed.was.decoration)
	wear(&u.Nameplate, a.nameplate, ed.was.nameplate)
	if c := ed.d.named(a.nameplate); c.ID.Valid() {
		u.PlateColor = c.Color
	}
	u.NameFont = a.style.Font
	return u
}

// styles is the side of the editor: which profile is changed, and what it
// wears.
func (ed *profileEdits) styles(leave func(ggui.Action) ggui.Action, hide ggui.Action) ggui.Widget {
	group := styleGroup
	of := func(draw func(a attire) ggui.Widget) ggui.Widget { return ggui.View(ed.now, draw) }
	pair := func(a, b ggui.Widget) ggui.Widget { return widget.Row(a, b).Gap(8) }
	server := ed.guild.Valid()
	groups := []ggui.Widget{
		group("Nameplate", false, of(ed.plateTile)),
		group("Avatar & Decoration", false, pair(of(ed.avatarTile), of(ed.decorationTile))),
	}
	if ed.premium {
		groups = append(groups, group("Display Name Style", true, of(ed.styleTile)),
			group("Theme & Banner", true, pair(ed.themeTile(tileSquare), of(ed.bannerTile))))
	} else if !server {
		// Without Nitro the banner is a color.
		groups = append(groups, group("Banner Color", false, ed.swatch("Change Banner Color", tileBar, 42,
			func(a attire) uint32 { return a.accent }, func(a *attire, c uint32) { a.accent = c })))
	}
	header := widget.Box(widget.Row(
		widget.Expanded(widget.Align(ed.chooser(leave)).At(0, 0.5)),
		ui.Tooltip(ui.ButtonWith(lucide.ChevronsLeft.Icon().Size(16), hide).Ghost().Size(ui.ButtonIcon).Name("Hide Styles"), "Hide Styles"),
	).Align(widget.AlignCenter)).Height(48).Pad(4, 8)
	parts := []ggui.Widget{widget.Padding(widget.Column(groups...).Gap(24), 16)}
	if !ed.premium {
		parts = append(parts, ed.lockedStyles())
	}
	return widget.Box(widget.Column(
		header, ui.Divider(),
		widget.Expanded(widget.Scroll(widget.Column(parts...).Stretch())),
	).Stretch()).Width(stylesWidth - 1).Fill(theme.Card)
}

// chooser chooses which profile is changed: the one everywhere, or a
// server's.
func (ed *profileEdits) chooser(leave func(ggui.Action) ggui.Action) ggui.Widget {
	m := ed.m
	title := "Main Profile"
	guilds := []backend.Guild{{Name: title}}
	if m.session != nil {
		guilds = append(guilds, m.guilds...)
	}
	for _, g := range guilds {
		if g.ID == ed.guild {
			title = g.Name
		}
	}
	open := ggui.State(false)
	list := ggui.If(open, func() ggui.Widget {
		rows := make([]ggui.Widget, len(guilds))
		for i, g := range guilds {
			var icon ggui.Widget = serverFace(g.IconURL, g.Name, 20, 4)
			if !g.ID.Valid() {
				icon = lucide.CircleUser.Icon().Size(20)
			}
			parts := []ggui.Widget{icon, widget.Expanded(widget.Text(g.Name).Size(16).Weight(ggui.WeightRegular).Color(strongColor).NoWrap().Ellipsis())}
			if g.ID == ed.guild {
				parts = append(parts, lucide.Check.Icon().Size(20).Color(strongColor))
			}
			rows[i] = ui.ButtonWith(widget.Box(widget.Row(parts...).Gap(6).Align(widget.AlignCenter)).Height(40), func(u ggui.UI) {
				u.Set(open, false)
				leave(ggui.SetTo(m.profileAt, g.ID))(u)
			}).Variant(rowQuiet).Start().Pad(0, 4, 0, 6).Radius(4).Name("Edit profile: " + g.Name)
		}
		return popupList(rows, 264, 214)
	})
	return widget.Popup(ui.ButtonWith(widget.Box(widget.Row(
		widget.Flexible(widget.Text(title).Size(16).Weight(ggui.WeightMedium).Color(strongColor).NoWrap().Ellipsis()),
		lucide.ChevronDown.Icon().Size(16),
	).Gap(4).Align(widget.AlignCenter)).Height(32), func(u ggui.UI) { u.Set(open, !u.Peek(open)) }).Ghost().Pad(0, 4, 0, 8).Radius(8).Name("Profile to change"), list).
		BindOpen(open).Side(widget.PopupBottom).Align(widget.PopupStart).Gap(8)
}

// popupList is a list to choose from in a card that opens beside what it
// is for.
func popupList(rows []ggui.Widget, width, height float64) ggui.Widget {
	return widget.Box(widget.Scroll(widget.Padding(widget.Column(rows...).Stretch(), 4))).Width(width).
		MaxHeight(height).Radius(8).Clip().Fill(theme.Popover).Border(1, theme.Border)
}

// tile is a thing the profile wears, to tap for another. inside is it, or
// with empty what stands where there is none, under a plus; off, if any,
// takes it off, from a small button that is there while the pointer is.
func tile(width, height float64, name string, inside ggui.Widget, empty bool, tap, off ggui.Action, locked bool) ggui.Widget {
	shown := widget.Stack(widget.Box(widget.Center(inside)).Size(width, height).Radius(8).Clip().Fill(tileGround).Border(1, theme.Border))
	if empty {
		shown = shown.Over(widget.Center(widget.Box(widget.Center(lucide.Plus.Icon().Size(16).Color(rgb(0)))).Size(24, 24).Radius(12).Fill(rgb(0xdcdcdf))))
	}
	var all ggui.Widget = ui.ButtonWith(shown, tap).Ghost().Pad(0).Radius(8).Name("Change " + name).Disabled(locked)
	if off == nil || locked {
		return all
	}
	over := ggui.State(false)
	return widget.Within(widget.Stack(all).Over(ggui.If(over, func() ggui.Widget {
		return widget.Align(widget.Padding(
			ui.Tooltip(ui.ButtonWith(lucide.Trash.Icon().Size(16).Color(rgb(0xffffff)), off).Variant(tileButton).Size(ui.ButtonIcon).Name("Remove "+name), "Remove"), 4,
		)).Right().Top()
	}))).OnHover(func(on bool) { ggui.RunAction(ggui.SetTo(over, on)) })
}

var tileButton = ui.NewVariant("tile-button", func(*theme.Theme) ui.ButtonStyle {
	return ui.ButtonStyle{Fill: tileOver, Hover: color.NRGBA{A: 0xc0}, Label: rgb(0xffffff)}
})

func (ed *profileEdits) plateTile(a attire) ggui.Widget {
	me := ed.me(a)
	tap := func(ggui.UI) { ed.wearDialog(backend.CollectibleNameplate) }
	if me.Nameplate == "" {
		return tile(tileBar, 42, "Nameplate", plateRow(backend.User{}, tileBar, false), true, tap, nil, false)
	}
	return tile(tileBar, 42, "Nameplate", plateRow(me, tileBar, false), false, tap, func(u ggui.UI) {
		ed.change(u, func(a *attire) { a.nameplate = 0 })
	}, false)
}

// plateRow is a row of a list of members as a nameplate shows in it: of
// the account, or of no one in particular.
func plateRow(u backend.User, width float64, named bool) ggui.Widget {
	var who, words ggui.Widget = widget.EmptyBox().Size(32, 32).Radius(16).Fill(theme.Fg.Alpha(0.3)),
		widget.EmptyBox().Size(111, 14).Radius(8).Fill(theme.Fg.Alpha(0.3))
	if named {
		who, words = face(u, 32), nameLabel(u, 16, ggui.WeightMedium, true, true, nil)
	}
	return nameplated(widget.Box(widget.Row(who, widget.Flexible(words)).Gap(12).Align(widget.AlignCenter)).Size(width, 42).Pad(0, 8), u, words, listPlate(42, 52))
}

func (ed *profileEdits) avatarTile(a attire) ggui.Widget {
	locked := ed.guild.Valid() && !ed.premium
	var off ggui.Action
	if a.avatar != "" {
		off = func(u ggui.UI) { ed.change(u, func(a *attire) { a.avatar = "" }) }
	}
	return tile(tileSquare, tileSquare, "Avatar", picture(a.avatar, ed.me(a).Name, 72, 36), false, func(u ggui.UI) {
		ed.m.choosePicture(u, "Choose a picture", iconPicture, func(u ggui.UI, _ string, data []byte) {
			ed.change(u, func(a *attire) { a.avatar = dataURL(data) })
		})
	}, off, locked)
}

func (ed *profileEdits) decorationTile(a attire) ggui.Widget {
	me := ed.me(a)
	tap := func(ggui.UI) { ed.wearDialog(backend.CollectibleDecoration) }
	blank := widget.EmptyBox().Size(60, 60).Radius(30).Fill(theme.Fg.Alpha(0.15))
	if me.Decoration == "" {
		return tile(tileSquare, tileSquare, "Avatar Decoration", blank, true, tap, nil, false)
	}
	return tile(tileSquare, tileSquare, "Avatar Decoration", adorned(blank, me, 60), false, tap, func(u ggui.UI) {
		ed.change(u, func(a *attire) { a.decoration = 0 })
	}, false)
}

func (ed *profileEdits) bannerTile(a attire) ggui.Widget { return ed.bannerOf(a, tileSquare) }

func (ed *profileEdits) wideBanner(a attire) ggui.Widget { return ed.bannerOf(a, tileBar) }

func (ed *profileEdits) bannerOf(a attire, wide float64) ggui.Widget {
	var off ggui.Action
	var inside ggui.Widget = widget.EmptyBox()
	if a.banner != "" {
		inside = widget.Stack(widget.AsyncImage(a.banner).Loader(loadImage).Size(wide, tileSquare).Fit(ggui.FitCover).Alt("Profile banner")).
			Over(widget.EmptyBox().Fill(color.NRGBA{A: 0x66}))
		off = func(u ggui.UI) { ed.change(u, func(a *attire) { a.banner = "" }) }
	}
	return tile(wide, tileSquare, "Banner", inside, a.banner == "", ed.chooseBanner, off, !ed.premium)
}

func (ed *profileEdits) chooseBanner(u ggui.UI) {
	ed.m.choosePicture(u, "Choose a picture", bannerPicture, func(u ggui.UI, _ string, data []byte) {
		ed.change(u, func(a *attire) { a.banner = dataURL(data) })
	})
}

func (ed *profileEdits) styleTile(a attire) ggui.Widget {
	name := styledName(cutTo(ed.me(a).Name, 16), a.style, nameType{size: 24, weight: ggui.WeightSemibold, lines: 1})
	var off ggui.Action
	if !a.style.Equal(backend.NameStyle{}) {
		off = func(u ggui.UI) { ed.change(u, func(a *attire) { a.style = backend.NameStyle{} }) }
	}
	return tile(tileBar, 42, "Display Name Style", widget.Padding(name, 0, 8), false, ed.styleDialog, off, !ed.premium)
}

// themeTile is the two colors of the profile, one over the other, each to
// tap for another.
func (ed *profileEdits) themeTile(wide float64) ggui.Widget {
	ground := ggui.View(ed.now, func(a attire) ggui.Widget {
		box := widget.EmptyBox().Size(wide, tileSquare).Radius(8)
		if a.theme[0] == 0 {
			return box.Fill(tileGround).Border(1, theme.Border)
		}
		return box.Gradient(ggui.LinearGradient(math.Pi/2, ggui.Stops(rgb(a.theme[0]&0xffffff), rgb(a.theme[1]&0xffffff))...))
	})
	swatch := func(i int, name string) ggui.Widget {
		return ed.swatch(name, 24, 24, func(a attire) uint32 { return a.theme[i] }, func(a *attire, c uint32) {
			a.theme[i] = c
			// The one goes with the other: none, or both.
			if other := &a.theme[1-i]; c == 0 || *other == 0 {
				*other = c
			}
		})
	}
	return widget.Stack(ground).
		Over(widget.Align(widget.Padding(swatch(0, "Change Primary Color"), 4, 0)).At(0.5, 0)).
		Over(widget.Align(widget.Padding(swatch(1, "Change Accent Color"), 4, 0)).At(0.5, 1))
}

// swatch is a color of the profile, to tap for another.
func (ed *profileEdits) swatch(name string, width, height float64, get func(attire) uint32, set func(*attire, uint32)) ggui.Widget {
	open := ggui.State(false)
	shown := ggui.View(ggui.Map(ed.now, get), func(c uint32) ggui.Widget {
		if wide := height != 24; wide {
			// The banner as it is, which with no color has its picture's.
			p := ed.worn(ed.was)
			p.Accent = c
			return widget.Box(profileBanner(p, height)).Size(width, height).Radius(8).Clip()
		}
		box := widget.EmptyBox().Size(width, height).Radius(8).Border(2, rgb(0xffffff))
		if c != 0 {
			box = box.Fill(rgb(c & 0xffffff))
		}
		return box
	})
	locked := !ed.premium && height == 24
	card := ggui.If(open, func() ggui.Widget {
		var c uint32
		ggui.RunAction(func(u ggui.UI) { c = get(u.Peek(ed.now)) })
		return colorCard(c, true, func(u ggui.UI, c uint32) { ed.change(u, func(a *attire) { set(a, c) }) })
	})
	return widget.Popup(ui.ButtonWith(shown, func(u ggui.UI) { u.Set(open, !u.Peek(open)) }).Ghost().Pad(0).Radius(8).Name(name).Disabled(locked), card).
		BindOpen(open).Side(widget.PopupBottom).Gap(8)
}

// profile is the profile as others will see it, to write into.
func (ed *profileEdits) profile(frame *profileFrame) ggui.Widget {
	m := ed.m
	tab := ggui.State(0)
	return ggui.View(ed.now, func(a attire) ggui.Widget {
		p := ed.worn(a)
		look := m.profileLook(p)
		st := profileState{profile: p}
		overlay := func(name string, act ggui.Action) ggui.Widget {
			return ui.Tooltip(ui.ButtonWith(lucide.Pencil.Icon().Size(16).Color(rgb(0xffffff)), act).Variant(tileButton).Size(ui.ButtonIcon).Name(name), name)
		}
		head := widget.Stack(widget.Column(profileBanner(p, profileBannerHeight), widget.EmptyBox().Height(76)).Stretch()).
			Over(widget.Align(widget.Padding(ggui.View(m.Self, func(self backend.Self) ggui.Widget {
				mine := st
				mine.profile.Status = self.Status
				return profileFace(m, mine, profileFace120, profileRing, 20)
			}), 80-profileRing, 0, 0, 32-profileRing)).Left().Top()).
			Over(widget.Align(profileSaying(m, st, look)).Left().Top())
		if ed.premium {
			head = head.Over(widget.Align(widget.Padding(overlay("Edit banner", ed.chooseBanner), 8)).Right().Top())
		}
		card := widget.Box(look.under(widget.Stack(widget.Column(head, widget.Expanded(widget.Scroll(widget.Padding(ed.card(p), 4, 24, 88, 32)))).Stretch()).
			Over(profileEffect(m, p.Effect, profileCard)), look.card, profileBannerHeight, 0)).
			Corners(ggui.Corners{TopLeft: 16, TopRight: 16}).Clip().Fill(theme.Card).Border(1, theme.Border)

		tabs := []string{"Board", "Activity"}
		panes := []func() ggui.Widget{
			func() ggui.Widget {
				if len(p.Widgets) == 0 {
					return widget.Text("Your board has no games on it yet.").Size(14).Color(theme.MutedFg)
				}
				return widget.Column(widget.Text("Your Widgets").Size(16).Weight(ggui.WeightMedium).Color(strongColor),
					profileBoard(m, p.Widgets, look.light)).Gap(16).Stretch()
			},
			func() ggui.Widget {
				if p.Activity == "" {
					return widget.Text("You are not doing anything others can see right now.").Size(14).Color(theme.MutedFg)
				}
				return widget.Text(p.Activity).Size(14)
			},
		}
		heads := make([]ggui.Widget, len(tabs))
		for i, name := range tabs {
			heads[i] = ggui.View(ggui.Equal(tab, i), func(on bool) ggui.Widget {
				variant, line := tabQuiet, color.Color(color.Transparent)
				if on {
					variant, line = tabShown, theme.Fg
				}
				return widget.Hug(widget.Column(
					ui.ButtonWith(widget.Text(name).Size(14).Weight(ggui.WeightMedium).NoWrap(), ggui.SetTo(tab, i)).Variant(variant).Pad(4, 0).Name(name).Selected(on),
					widget.EmptyBox().Height(2).Fill(line),
				).Gap(10).Stretch())
			})
		}
		side := widget.Column(
			widget.Padding(widget.Column(widget.Row(heads...).Gap(24), ui.Divider()).Stretch(), 0, 16, 0, 0),
			widget.Expanded(widget.Scroll(widget.Padding(ggui.View(tab, func(i int) ggui.Widget { return panes[i]() }), 18, 16, 88, 0))),
		).Stretch()
		body := widget.Responsive(700,
			frame.columns(card, side),
			widget.Padding(widget.Row(widget.Spacer(), widget.Box(card).Width(profileCard), widget.Spacer()).Stretch(), 48, 32, 0, 48),
		)
		var ground ggui.Widget = body
		if look.themed && p.Banner != "" {
			ground = widget.Stack(ground).Under(look.backdrop(p.Banner))
		}
		return look.over(widget.Styled(widget.Box(look.under(ground, look.ground, 0, groundTall)).Fill(theme.Bg)).Color(theme.Fg))
	})
}

// worn is the account's profile with what is chosen for it.
func (ed *profileEdits) worn(a attire) backend.Profile {
	seen := ed.d.seen
	p := seen
	p.User, p.Banner, p.Accent, p.Theme = ed.me(a), a.banner, a.accent, a.theme
	if ed.guild.Valid() {
		// What the server has none of is as it is everywhere.
		p.Banner = cmpOr(a.banner, seen.Banner)
		if a.theme[0] == 0 {
			p.Theme = seen.Theme
		}
	}
	return p
}

// card is what is written on the card: fields where the words will stand.
func (ed *profileEdits) card(p backend.Profile) ggui.Widget {
	cut := func(n int) func(string) string { return func(s string) string { return cutTo(s, n) } }
	nameLabel, empty := "Display Name", "Display Name"
	if ed.guild.Valid() {
		nameLabel, empty = "Server Nickname", ed.me(ed.was).Name
	}
	locked := ed.guild.Valid() && !ed.premium
	big := ggui.TextStyle{Size: 24, Weight: ggui.WeightSemibold, Font: nameFont(p.User.NameFont)}
	small := ggui.TextStyle{Size: 14}
	// The pronouns take the room of their words, and the tag follows.
	beside := widget.Stack(ggui.View(ed.pronouns, func(v string) ggui.Widget {
		return widget.Box(widget.Text(cmpOr(v, "Add pronouns") + "  ").Size(14).Color(color.Transparent).NoWrap().Ellipsis()).MaxWidth(180)
	})).Over(widget.Align(widget.TextInput(ed.pronouns).Lines(1).Name("Pronouns").Placeholder("Add pronouns").Style(small).Filter(cut(40))).At(0, 0.5))
	handle := []ggui.Widget{
		widget.Text(p.User.Username).Size(14).NoWrap(),
		widget.Padding(widget.EmptyBox().Size(4, 4).Radius(2).Fill(theme.Fg), 0, 1), beside,
	}
	if len(ed.d.tags) > 0 && !ed.guild.Valid() {
		handle = append(handle, ed.tagPill())
	}
	handle = append(handle, profileBadges(ed.m, p, ed.m.profileLook(p), 20))
	var about ggui.Widget = widget.TextInput(ed.bio).Lines(1).Name("About Me").Placeholder("Add your bio").Style(small).Filter(cut(190))
	if locked {
		about = widget.Text(cmpOr(p.Bio, "With Nitro you can have another bio in each server.")).Size(14).Color(theme.MutedFg)
	}
	parts := []ggui.Widget{
		widget.Column(
			widget.Box(widget.TextInput(ed.name).Lines(1).Name(nameLabel).Placeholder(empty).Style(big).Filter(cut(32))).Height(36),
			widget.Wrap(handle...).Gap(6).RunGap(4).Align(widget.AlignCenter),
		).Gap(0).Stretch(),
		profileSection("Bio", about),
	}
	if !p.User.ID.Valid() {
		return widget.Column(parts...).Gap(24).Stretch()
	}
	parts = append(parts, profileSection("Member Since", widget.Text(p.User.ID.Time().Local().Format("Jan 2, 2006")).Size(14)))
	return widget.Column(parts...).Gap(24).Stretch()
}

// tagPill chooses which of the tags of its servers the account wears
// beside its name.
func (ed *profileEdits) tagPill() ggui.Widget {
	open := ggui.State(false)
	of := func(guild backend.ID) backend.ServerTag {
		for _, t := range ed.d.tags {
			if t.Guild == guild {
				return t
			}
		}
		return backend.ServerTag{}
	}
	pill := ggui.View(ggui.Map(ed.now, func(a attire) backend.ID { return a.tag }), func(guild backend.ID) ggui.Widget {
		t := of(guild)
		parts := []ggui.Widget{widget.Text("Server Tag").Size(12).Italic().Color(theme.MutedFg).NoWrap()}
		if t.Guild.Valid() {
			parts = []ggui.Widget{tagBadge(t.Badge, 14), widget.Text(t.Text).Size(12).NoWrap()}
		}
		parts = append(parts, lucide.ChevronDown.Icon().Size(16))
		return widget.Box(widget.Row(parts...).Gap(2).Align(widget.AlignCenter)).Height(24).Pad(0, 6).Radius(8).
			Fill(color.NRGBA{0x97, 0x97, 0x9f, 0x33}).Border(1, theme.Border)
	})
	card := ggui.If(open, func() ggui.Widget {
		query := ggui.State("")
		var worn backend.ID
		ggui.RunAction(func(u ggui.UI) { worn = u.Peek(ed.now).tag })
		row := func(name string, guild backend.ID, inside ...ggui.Widget) ggui.Widget {
			return ui.ButtonWith(widget.Box(widget.Row(inside...).Gap(8).Align(widget.AlignCenter)).Height(40), func(u ggui.UI) {
				ed.change(u, func(a *attire) { a.tag = guild })
				u.Set(open, false)
			}).Variant(rowQuiet).Start().Pad(0, 4, 0, 8).Radius(4).Name(name).Selected(guild == worn)
		}
		list := ggui.View(query, func(q string) ggui.Widget {
			q = strings.ToLower(strings.TrimSpace(q))
			var rows []ggui.Widget
			if q == "" {
				rows = append(rows, row("No Server Tag", backend.Home, widget.Text("No Server Tag").Size(16).Weight(ggui.WeightRegular).Italic().Color(theme.MutedFg)))
			}
			for _, t := range ed.d.tags {
				if !strings.Contains(strings.ToLower(t.Name), q) && !strings.Contains(strings.ToLower(t.Text), q) {
					continue
				}
				rows = append(rows, row("Wear the tag of "+t.Name, t.Guild,
					serverFace(t.IconURL, t.Name, 20, 5),
					widget.Expanded(widget.Text(t.Name).Size(16).Weight(ggui.WeightRegular).Color(strongColor).NoWrap().Ellipsis()),
					widget.Box(widget.Row(tagBadge(t.Badge, 14), widget.Text(t.Text).Size(12).Weight(ggui.WeightSemibold).Color(strongColor).NoWrap()).Gap(2).Align(widget.AlignCenter)).
						Height(16).Pad(0, 4).Radius(4).Fill(color.NRGBA{0x97, 0x97, 0x9f, 0x3d})))
			}
			if len(rows) == 0 {
				rows = append(rows, widget.Padding(widget.Text("No server with a tag is called that.").Size(14).Color(theme.MutedFg), 8))
			}
			return widget.Scroll(widget.Column(rows...).Stretch())
		})
		return ed.plain(widget.Box(widget.Column(
			widget.Box(ui.TextField(query).Name("Search server tags").Placeholder("Search")).Height(40),
			widget.Padding(widget.Box(list).Height(200), 4, 0),
		).Stretch()).Width(340).Pad(8).Radius(8).Fill(theme.Popover).Border(1, theme.Border))
	})
	return widget.Popup(ui.ButtonWith(pill, func(u ggui.UI) { u.Set(open, !u.Peek(open)) }).Ghost().Pad(0).Radius(8).Name("Server Tag"), card).
		BindOpen(open).Side(widget.PopupBottom).Align(widget.PopupStart).Gap(4)
}

// plain is a widget in the client's own look, inside a profile that has
// another.
func (ed *profileEdits) plain(w ggui.Widget) ggui.Widget {
	return ggui.View(ggui.Combine(ed.m.ThemeMode, ed.m.TextScale, func(mode ThemeChoice, scale float64) *theme.Theme { return Theme(mode, scale) }),
		func(t *theme.Theme) ggui.Widget { return theme.With(t, widget.Styled(w).Color(theme.Fg)) })
}

// tagBadge is the small picture of a server tag.
func tagBadge(url string, size float64) ggui.Widget {
	if url == "" {
		return ggui.Empty()
	}
	return widget.AsyncImage(url).Loader(loadImage).Size(size, size).Fit(ggui.FitContain).Placeholder(widget.EmptyBox().Size(size, size)).Alt("tag badge")
}

// ofKind are the things bought that are of a kind.
func ofKind(bought []backend.Collectible, kind backend.CollectibleKind) []backend.Collectible {
	return slices.DeleteFunc(slices.Clone(bought), func(c backend.Collectible) bool { return c.Kind != kind })
}
