package app

import (
	"context"
	"image"
	"strings"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

const pageProfiles = "Profiles"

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

// nitroMark marks a choice that only an account with Nitro has.
func nitroMark() ggui.Widget {
	return widget.Box(widget.Row(lucide.Gem.Icon().Size(11).Color(rgb(0xffffff)),
		widget.Text("NITRO").Size(10).Weight(ggui.WeightBold).Color(rgb(0xffffff)).NoWrap()).Gap(3).Align(widget.AlignCenter)).
		Pad(1, 6).Radius(8).Fill(rgb(0xb845c1))
}

// profilesPage is how the account looks to others, to change: everywhere,
// or in one server.
func (m *Model) profilesPage() ggui.Widget {
	return ggui.Component(func(ggui.Build) ggui.Widget {
		where := ggui.State(m.profileFirst)
		m.profileFirst = backend.Home
		m.profileAt = where
		places, names := []backend.ID{backend.Home}, map[backend.ID]string{backend.Home: "Main Profile"}
		if m.session != nil {
			for _, g := range m.session.Guilds() {
				places = append(places, g.ID)
				names[g.ID] = g.Name
			}
		}
		// The page stays where it was scrolled to while it is read again.
		scroll := &widget.ScrollController{}
		choose := ui.Select(where).Options(places).Name("Profile to change").Format(func(id backend.ID) string { return names[id] })
		return ggui.View(where, func(guild backend.ID) ggui.Widget {
			return refreshing(func(reload ggui.Action) ggui.Widget { return profileForm(m, guild, choose, scroll, reload) })
		})
	})
}

// dressed is what the page of profiles reads before it shows.
type dressed struct {
	profile backend.OwnProfile
	bought  []backend.Collectible
}

// profileForm changes one profile of the account: what is written is
// saved together from Discord's bar, and a picture as soon as it is
// chosen.
func profileForm(m *Model, guild backend.ID, choose ggui.Widget, scroll *widget.ScrollController, reload ggui.Action) ggui.Widget {
	return ggui.Component(func(ggui.Build) ggui.Widget {
		got := ggui.State(loaded[dressed]{loading: true}).WithEqual(func(a, b loaded[dressed]) bool { return false })
		ggui.RunAction(func(ggui.UI) {
			var v dressed
			m.attempt(func(ctx context.Context, s backend.Session) (err error) {
				if v.profile, err = s.OwnProfile(ctx, guild); err != nil || guild.Valid() {
					return err
				}
				// What was bought is worn everywhere. A shop that does not
				// answer leaves the rest to change.
				v.bought, _ = s.Collectibles(ctx)
				return nil
			}, func(u ggui.UI, err error) {
				next := loaded[dressed]{got: v}
				if err != nil {
					next.err = err.Error()
				}
				u.Set(got, next)
			})
		})
		return ggui.View(got, func(st loaded[dressed]) ggui.Widget {
			if note, ok := pageNote(st, "the profile"); ok {
				return note
			}
			return profileFields(m, guild, st.got, choose, scroll, reload)
		})
	})
}

func profileFields(m *Model, guild backend.ID, d dressed, choose ggui.Widget, scroll *widget.ScrollController, reload ggui.Action) ggui.Widget {
	was := d.profile
	premium := m.session != nil && m.session.Premium()
	name, pronouns, bio := ggui.State(was.Name), ggui.State(was.Pronouns), ggui.State(was.Bio)
	accent := ggui.State(colorText(was.Accent & 0xffffff))
	if was.Accent == 0 {
		accent = ggui.State("")
	}
	hex := func(c uint32) string {
		if c == 0 {
			return ""
		}
		return colorText(c & 0xffffff)
	}
	first, second := ggui.State(hex(was.Theme[0])), ggui.State(hex(was.Theme[1]))
	// tint reads a color as it is typed: with the bit that tells black
	// from none, 0 for none, and false for what is no color.
	tint := func(text string) (uint32, bool) {
		if strings.TrimSpace(text) == "" {
			return 0, true
		}
		c, ok := colorOf(text)
		return c | 1<<24, ok
	}
	edit := ggui.Derived(func(r ggui.Read) backend.ProfileEdit {
		var e backend.ProfileEdit
		if v := strings.TrimSpace(r.Get(name)); v != was.Name {
			e.Name = &v
		}
		if v := strings.TrimSpace(r.Get(pronouns)); v != was.Pronouns {
			e.Pronouns = &v
		}
		if v := strings.TrimSpace(r.Get(bio)); v != was.Bio {
			e.Bio = &v
		}
		if v, ok := tint(r.Get(accent)); ok && v != was.Accent && !guild.Valid() {
			e.Accent = &v
		}
		a, okA := tint(r.Get(first))
		b, okB := tint(r.Get(second))
		if t := [2]uint32{a, b}; okA && okB && (a == 0) == (b == 0) && t != was.Theme {
			e.Theme = &t
		}
		return e
	}).WithEqual(func(a, b backend.ProfileEdit) bool { return false })
	dirty := ggui.Map(edit, func(e backend.ProfileEdit) bool {
		return e.Name != nil || e.Pronouns != nil || e.Bio != nil || e.Accent != nil || e.Theme != nil
	})
	apply := func(failed string, e backend.ProfileEdit) {
		m.do(failed, func(ctx context.Context, s backend.Session) error { return s.EditProfile(ctx, guild, e) }, func(u ggui.UI) {
			m.forgetProfile(m.self)
			reload(u)
		})
	}
	save := func(u ggui.UI) { apply("The profile was not saved", u.Peek(edit)) }

	// A picture is changed at once.
	pictureRow := func(what string, has bool, prepare func([]byte) ([]byte, error), set func(*backend.ProfileEdit, *[]byte), locked bool) ggui.Widget {
		buttons := []ggui.Widget{ui.Button("Change "+what, func(u ggui.UI) {
			m.choosePicture(u, "Choose a picture", prepare, func(_ ggui.UI, _ string, data []byte) {
				var e backend.ProfileEdit
				set(&e, &data)
				apply("The picture was not changed", e)
			})
		}).Name("Change " + what).Disabled(locked)}
		if has {
			buttons = append(buttons, ui.Button("Remove "+what, func(ggui.UI) {
				var e backend.ProfileEdit
				set(&e, &[]byte{})
				apply("The picture was not removed", e)
			}).Secondary().Name("Remove "+what).Disabled(locked))
		}
		return widget.Row(buttons...).Gap(8)
	}
	titled := func(title string, nitro bool, control ggui.Widget) ggui.Widget {
		head := []ggui.Widget{widget.Text(title).Size(16).Weight(ggui.WeightMedium).Color(strongColor)}
		if nitro {
			head = append(head, nitroMark())
		}
		return widget.Column(widget.Row(head...).Gap(8).Align(widget.AlignCenter), control).Gap(8).Stretch()
	}
	colorField := func(label string, value *ggui.StateValue[string], locked bool) ggui.Widget {
		swatch := ggui.View(value, func(text string) ggui.Widget {
			c, ok := tint(text)
			if !ok || c == 0 {
				return widget.Box(widget.EmptyBox()).Size(32, 32).Radius(6).Border(1, theme.Border)
			}
			return widget.EmptyBox().Size(32, 32).Radius(6).Fill(rgb(c & 0xffffff))
		})
		return widget.Row(swatch, widget.Box(ui.TextField(value).Name(label).Placeholder("#rrggbb").Disabled(locked)).Width(140)).Gap(8).Align(widget.AlignCenter)
	}

	nameLabel, nameHelp := "Display Name", ""
	if guild.Valid() {
		nameLabel, nameHelp = "Server Nickname", "What this server calls you, in place of your display name."
	}
	fields := []ggui.Widget{
		titled(nameLabel, false, noted(nameHelp, ui.TextField(name).Name(nameLabel).Filter(func(s string) string { return cutTo(s, 32) }))),
		titled("Pronouns", false, ui.TextField(pronouns).Name("Pronouns").Placeholder("Add your pronouns").Filter(func(s string) string { return cutTo(s, 40) })),
		titled("Avatar", guild.Valid(), pictureRow("Avatar", was.AvatarURL != "", iconPicture,
			func(e *backend.ProfileEdit, data *[]byte) { e.Avatar = data }, guild.Valid() && !premium)),
	}
	if !guild.Valid() {
		fields = append(fields,
			titled("Avatar Decoration", false, wearRow(m, backend.CollectibleDecoration, "decoration", was.Decoration, d.bought, reload)),
			titled("Nameplate", false, wearRow(m, backend.CollectibleNameplate, "nameplate", was.Nameplate, d.bought, reload)),
			titled("Banner Color", false, colorField("Banner Color", accent, false)),
		)
	}
	fields = append(fields,
		titled("Profile Banner", true, pictureRow("Banner", was.BannerURL != "", bannerPicture,
			func(e *backend.ProfileEdit, data *[]byte) { e.Banner = data }, !premium)),
		titled("Profile Theme", true, widget.Row(
			colorField("Theme primary color", first, !premium), colorField("Theme accent color", second, !premium),
		).Gap(16)),
		titled("About Me", guild.Valid(), widget.Column(
			ui.Caption("You can use markdown and links if you'd like."),
			ui.TextArea(bio).Name("About Me").Lines(5).Disabled(guild.Valid() && !premium),
		).Gap(6).Stretch()),
	)

	// Beside the fields, the profile as others see it.
	preview := ggui.View(ggui.Derived(func(r ggui.Read) [6]string {
		return [6]string{r.Get(name), r.Get(pronouns), r.Get(bio), r.Get(accent), r.Get(first), r.Get(second)}
	}), func(v [6]string) ggui.Widget {
		me := backend.User{}
		ggui.RunAction(func(u ggui.UI) { me = u.Peek(m.Me) })
		p := backend.Profile{User: me, Pronouns: v[1], Bio: v[2], Banner: was.BannerURL}
		if v[0] != "" {
			p.User.Name = v[0]
		}
		if was.AvatarURL != "" {
			p.User.AvatarURL = was.AvatarURL
		}
		if c, ok := tint(v[3]); ok {
			p.Accent = c
		}
		a, okA := tint(v[4])
		b, okB := tint(v[5])
		if okA && okB && a != 0 && b != 0 {
			p.Theme, p.Accent = [2]uint32{a, b}, a
		}
		lines := []ggui.Widget{
			widget.Text(p.User.Name).Size(20).Weight(ggui.WeightSemibold).Color(strongColor).NoWrap().Ellipsis(),
			widget.Text(strings.Join(nonEmpty(me.Username, p.Pronouns), " \u2022 ")).Size(14).NoWrap().Ellipsis(),
		}
		if p.Bio != "" {
			lines = append(lines, widget.Text(p.Bio).Size(14).MaxLines(6))
		}
		look := m.profileLook(p)
		return look.over(widget.Box(widget.Column(
			widget.Stack(widget.Column(profileBanner(p, 105), widget.EmptyBox().Height(44)).Stretch()).
				Over(widget.Align(widget.Box(face(p.User, 80)).Pad(6).Radius(46).Fill(theme.Card)).Left().Bottom(), ggui.EdgeInsets{Left: 10}),
			widget.Padding(widget.Column(lines...).Gap(4).Stretch(), 4, 16, 16, 16),
		).Stretch()).Width(300).Radius(8).Clip().Fill(theme.Card).Gradient(look.down(look.card)).Border(1, theme.Border))
	})

	bar := ggui.If(dirty, func() ggui.Widget {
		return widget.Padding(widget.Center(widget.Box(widget.Row(
			widget.Expanded(widget.Text("Careful \u2014 you have unsaved changes!").Weight(ggui.WeightMedium).Color(strongColor)),
			ui.Button("Reset", reload).Ghost().Name("Reset"),
			ui.Button("Save Changes", save).Variant(saveGreen).Name("Save Changes"),
		).Gap(8).Align(widget.AlignCenter)).Pad(10, 10, 10, 16).Radius(8).Fill(theme.Card).Border(1, theme.Border).MaxWidth(settingsColumn+40)), 0, 24, 16, 24)
	})
	body := widget.Column(
		pageHead("Profiles", "How you look to others: everywhere, or in one server where you would rather be someone else."),
		widget.Box(choose).Width(300),
		widget.Row(
			widget.Expanded(widget.Column(fields...).Gap(24).Stretch()),
			widget.Column(widget.Text("Preview").Size(12).Weight(ggui.WeightSemibold).Color(theme.MutedFg), preview).Gap(8),
		).Gap(32).Align(widget.AlignStart),
	).Gap(24).Stretch()
	column := widget.Box(body).MaxWidth(settingsColumn + 40)
	return widget.Column(
		widget.Expanded(widget.Scroll(widget.Padding(widget.Align(column).At(0.5, 0), 40, 24, 48, 24)).Controller(scroll)),
		bar,
	).Stretch()
}

// nonEmpty are the texts that say something.
func nonEmpty(texts ...string) []string {
	var out []string
	for _, t := range texts {
		if t != "" {
			out = append(out, t)
		}
	}
	return out
}

// wearRow chooses what the account wears of a kind, among what it
// bought.
func wearRow(m *Model, kind backend.CollectibleKind, what string, worn backend.ID, bought []backend.Collectible, reload ggui.Action) ggui.Widget {
	var mine []backend.Collectible
	for _, c := range bought {
		if c.Kind == kind {
			mine = append(mine, c)
		}
	}
	if len(mine) == 0 && !worn.Valid() {
		return ui.Caption("You have no " + what + " yet. They are bought in Discord's shop.")
	}
	wear := func(id backend.ID) ggui.Action {
		return func(ggui.UI) {
			m.do("The "+what+" was not changed", func(ctx context.Context, s backend.Session) error { return s.Wear(ctx, kind, id) }, reload)
		}
	}
	width, height := 64.0, 64.0
	if kind == backend.CollectibleNameplate {
		width, height = 180, 40
	}
	cells := []ggui.Widget{}
	cell := func(c backend.Collectible, name string, inside ggui.Widget) ggui.Widget {
		var edge ggui.Widget = widget.Box(inside).Size(width, height).Radius(8).Clip().Border(1, theme.Border)
		if c.ID == worn {
			edge = widget.Box(inside).Size(width, height).Radius(8).Clip().Border(2, blurple)
		}
		return ui.Tooltip(ui.ButtonWith(edge, wear(c.ID)).Ghost().Pad(2).Radius(10).Name(name).Selected(c.ID == worn), name)
	}
	cells = append(cells, cell(backend.Collectible{}, "No "+what, widget.Center(lucide.Ban.Icon().Size(20).Color(theme.MutedFg))))
	for _, c := range mine {
		cells = append(cells, cell(c, "Wear "+c.Name,
			widget.AsyncImage(c.Picture).Loader(loadImage).Fit(ggui.FitCover).Alt(c.Name)))
	}
	return widget.Wrap(cells...).Gap(8).RunGap(8)
}

// noted is a control over a line about it, if there is one.
func noted(note string, control ggui.Widget) ggui.Widget {
	if note == "" {
		return control
	}
	return widget.Column(control, ui.Caption(note)).Gap(6).Stretch()
}
