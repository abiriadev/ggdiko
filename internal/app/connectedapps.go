package app

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/platform"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// scopeWords is what an app may do, in Discord's words.
var scopeWords = map[string][]string{
	"activities.invites.write":                 {"Send activity invites"},
	"activities.read":                          {"Access your Active Now activities"},
	"activities.write":                         {"Update your current activity"},
	"applications.builds.read":                 {"Read build information"},
	"applications.builds.upload":               {"Upload and manage builds"},
	"applications.commands":                    {"Create commands", "Send you direct messages"},
	"applications.commands.update":             {"Update commands"},
	"applications.entitlements":                {"Manage entitlements"},
	"applications.store.update":                {"Manage store SKUs, listings, and assets"},
	"bot":                                      {"Add a bot to a server"},
	"connections":                              {"Access your third-party connections"},
	"dm_channels.messages.read":                {"Read your direct messages"},
	"dm_channels.messages.write":               {"Send messages in your DMs"},
	"dm_channels.read":                         {"See information about the DMs and GDMs you are in"},
	"email":                                    {"Access your email address"},
	"gateway.connect":                          {"Start a gateway session on your behalf"},
	"gdm.join":                                 {"Join group DMs for you"},
	"guilds":                                   {"Know what servers you're in"},
	"guilds.channels.read":                     {"Read the channel list for servers you belong to and some channel info (name, type, sort order, etc...)"},
	"guilds.join":                              {"Join servers for you"},
	"guilds.members.read":                      {"Read your member info (nickname, avatar, roles, etc...) for servers you belong to"},
	"identify":                                 {"Access your username, avatar, and banner"},
	"identify.premium":                         {"Access your Nitro status"},
	"messages.read":                            {"Read all messages"},
	"openid":                                   {"Access your profile information"},
	"payment_sources.country_code":             {"See the country associated with your Discord payment method (if you make a purchase)"},
	"presences.read":                           {"See who is online"},
	"presences.write":                          {"Set your online status and current activity"},
	"relationships.read":                       {"See your friends, pending friend requests, and blocked users"},
	"relationships.write":                      {"Manage your friends and blocked users"},
	"role_connections.write":                   {"Update your connection and metadata for this application"},
	"rpc":                                      {"Interface with your Discord client"},
	"rpc.activities.write":                     {"Set your current activity"},
	"rpc.notifications.read":                   {"Listen to notifications over your Discord client"},
	"rpc.screenshare.read":                     {"Read your screenshare state"},
	"rpc.screenshare.write":                    {"Alter your screenshare settings and start screenshare"},
	"rpc.video.read":                           {"Read your video state"},
	"rpc.video.write":                          {"Alter your video settings and start video"},
	"rpc.voice.read":                           {"Read your voice settings and listen for voice events"},
	"rpc.voice.write":                          {"Alter your voice settings and use soundboard"},
	"applications.commands.permissions.update": {"Manage access to its commands in a server"},
}

// permitted is what an app may do. A scope without words is named.
func permitted(scopes []string) []string {
	var out []string
	for _, s := range scopes {
		words := scopeWords[s]
		if words == nil {
			words = []string{s}
		}
		out = append(out, words...)
	}
	return out
}

// reading shows what load reads, and while that is on its way or failed
// what a page shows then. body is given the way to read it anew.
func reading[T any](m *Model, load func(context.Context, backend.Session) (T, error), body func(got T, again ggui.Action) ggui.Widget) ggui.Widget {
	return ggui.Component(func(ggui.Build) ggui.Widget {
		got := ggui.State(loaded[T]{loading: true}).WithEqual(func(a, b loaded[T]) bool { return false })
		read := func(ggui.UI) {
			var next loaded[T]
			m.attempt(func(ctx context.Context, s backend.Session) (err error) {
				next.got, err = load(ctx, s)
				return err
			}, func(u ggui.UI, err error) {
				if err != nil {
					next.err = sentence(err)
				}
				u.Set(got, next)
			})
		}
		ggui.RunAction(read)
		return ggui.View(got, func(l loaded[T]) ggui.Widget {
			switch {
			case l.loading:
				return widget.Padding(widget.Center(ui.Spinner()), 24)
			case l.err != "":
				return widget.Text(l.err).Style(line18).Color(subtleColor)
			}
			return body(l.got, read)
		})
	})
}

// appsPage is the accounts elsewhere and the apps that the account has let
// in.
func (m *Model) appsPage() []ggui.Widget {
	return []ggui.Widget{
		sectionNoted("Connections", "These are accounts from other platforms. Connecting them here can unlock new features on Discord, like the ability to share what "+
			"you're currently listening to, get paid safely and securely, and more.",
			reading(m, func(ctx context.Context, s backend.Session) ([]backend.Connection, error) { return s.Connected(ctx) },
				func(all []backend.Connection, again ggui.Action) ggui.Widget { return connectedList(m, all, again) })),
		sectionNoted("Authorized Apps", "These include third-party services you've given permission to access your Discord account. You can review what each app can do and "+
			"revoke access anytime.",
			reading(m, func(ctx context.Context, s backend.Session) ([]backend.Grant, error) { return s.Grants(ctx) },
				func(all []backend.Grant, again ggui.Action) ggui.Widget { return grantList(m, all, again) })),
	}
}

// connectedList is the accounts elsewhere, each with whether it shows on
// the profile and a way to let go of it.
func connectedList(m *Model, all []backend.Connection, again ggui.Action) ggui.Widget {
	if len(all) == 0 {
		return widget.Padding(widget.Column(
			widget.Text("No Connections").Size(20).LineHeight(1.2).Weight(ggui.WeightSemibold).Color(theme.MutedFg).Align(0.5),
			widget.Text("Connect your accounts to unlock special Discord integrations").Size(16).LineHeight(1.25).Color(theme.MutedFg).Align(0.5),
		).Gap(8).Stretch(), 40, 0)
	}
	rows := make([]ggui.Widget, len(all))
	for i, c := range all {
		service := connectionNames[c.Kind]
		if service == "" {
			service = c.Kind
		}
		shown := ggui.State(c.Shown)
		on := ggui.Bind(func(r ggui.Read) bool { return r.Get(shown) }, func(u ggui.UI, v bool) {
			u.Set(shown, v)
			m.do("That setting was not saved", func(ctx context.Context, s backend.Session) error {
				err := s.ShowConnected(ctx, c, v)
				if err != nil {
					m.port.Post(ggui.SetTo(shown, !v))
				}
				return err
			}, nil)
		})
		rows[i] = appCard(
			widget.Row(
				widget.Box(widget.Center(connectionMark(c, 24))).Size(40, 40).Radius(8).Fill(rgb(0xffffff)),
				widget.Expanded(widget.Column(
					widget.Text(c.Name).Size(16).LineHeight(1.25).Weight(ggui.WeightSemibold).Color(strongColor).NoWrap().Ellipsis(),
					widget.Text(service).Size(14).LineHeight(18.0/14).Color(theme.Fg),
				).Gap(4).Stretch()),
				ui.Tooltip(ui.ButtonWith(lucide.X.Icon().Size(20).Color(subtleColor), func(u ggui.UI) {
					m.confirm(u, "Disconnect "+service+"?", plain("Disconnecting your account might remove you from servers you joined via this account."), "Disconnect", func(ggui.UI) {
						m.do("It was not disconnected", func(ctx context.Context, s backend.Session) error { return s.Disconnect(ctx, c) }, again)
					})
				}).Variant(headerIcon).Size(tool32).Name("Disconnect "+service), "Disconnect"),
			).Gap(12).Align(widget.AlignCenter),
			widget.Padding(toggleRow("Display on profile", "", toggle("Display "+service+" on profile", on, nil)), 16),
		)
	}
	return widget.Column(rows...).Gap(16).Stretch()
}

// appCard is a card with a head of its own ground.
func appCard(head ggui.Widget, body ...ggui.Widget) ggui.Widget {
	parts := append([]ggui.Widget{widget.Box(head).Height(74).Pad(0, 16).Fill(rowTint)}, body...)
	return widget.Box(widget.Column(parts...).Stretch()).Radius(8).Clip().Fill(rowTint)
}

// grantList is the apps the account let in, with a field to find one.
func grantList(m *Model, all []backend.Grant, again ggui.Action) ggui.Widget {
	if len(all) == 0 {
		return widget.Text("No Authorized Apps").Style(line18).Color(subtleColor)
	}
	query := ggui.State("")
	return widget.Column(
		findField(query, "Search installed apps"),
		ggui.View(query, func(q string) ggui.Widget {
			q = strings.ToLower(strings.TrimSpace(q))
			var cards []ggui.Widget
			for _, g := range all {
				if strings.Contains(strings.ToLower(g.Name), q) {
					cards = append(cards, grantCard(m, g, again))
				}
			}
			return widget.Column(cards...).Gap(24).Stretch()
		}),
	).Gap(24).Stretch()
}

// grantCard is one app: what it is, what it may do, and the way to shut it
// out.
func grantCard(m *Model, g backend.Grant, again ggui.Action) ggui.Widget {
	var entries []ui.MenuEntry
	if g.Bot.Valid() {
		entries = append(entries, ui.MenuItem("Block", func(u ggui.UI) { m.SetRelation(u, g.Bot, backend.RelationBlocked) }).Destructive())
	}
	entries = m.withID(entries, "Copy App ID", g.App)
	head := []ggui.Widget{
		picture(g.Icon, g.Name, 40, 8),
		widget.Expanded(widget.Column(
			widget.Text(g.Name).Size(16).LineHeight(1.25).Weight(ggui.WeightSemibold).Color(strongColor).NoWrap().Ellipsis(),
			widget.Text("Authorized on "+g.At.Local().Format("1/2/2006")).Size(14).LineHeight(18.0/14).Color(theme.Fg),
		).Gap(4).Stretch()),
	}
	if len(entries) > 0 {
		more := ui.MenuWith(lucide.Ellipsis.Icon().Size(16), entries...).Name("More about " + g.Name)
		more.Trigger().Variant(cardTool).Size(tool32).Radius(4)
		head = append(head, more)
	}

	var about ggui.Widget
	if g.About != "" || g.Terms != "" || g.Policy != "" {
		var links []ggui.Widget
		for _, l := range [][2]string{{"Terms of Service", g.Terms}, {"Privacy Policy", g.Policy}} {
			if l[1] == "" {
				continue
			}
			if len(links) > 0 {
				links = append(links, widget.EmptyBox().Size(1, 16).Fill(barLine))
			}
			links = append(links, ui.ButtonWith(widget.Row(
				widget.Text(l[0]).Size(14).LineHeight(18.0/14), lucide.ArrowUpRight.Icon().Size(14),
			).Gap(2).Align(widget.AlignCenter), func(ggui.UI) { _ = platform.OpenURL(l[1]) }).Variant(blueLink).Pad(0).Radius(4).Name(l[0]+" of "+g.Name))
		}
		words := []ggui.Widget{}
		if g.About != "" {
			words = append(words, widget.Text(g.About).Size(16).LineHeight(1.375).Color(theme.Fg))
		}
		if len(links) > 0 {
			words = append(words, widget.Row(links...).Gap(12).Align(widget.AlignCenter))
		}
		about = widget.Column(words...).Gap(8).Stretch()
	}
	may := permitted(g.Scopes)
	allowed := make([]ggui.Widget, len(may))
	for i, text := range may {
		allowed[i] = widget.Row(lucide.SquareCheck.Icon().Size(18).Color(goodColor),
			widget.Expanded(widget.Text(text).Size(14).LineHeight(18.0/14).Color(theme.Fg))).Gap(5).Align(widget.AlignCenter)
	}
	return appCard(widget.Row(head...).Gap(12).Align(widget.AlignCenter), widget.Padding(widget.Column(
		fold("About and Policies", g.Name, "", about),
		fold("Permissions", g.Name, plural(len(may), "Permission", "Permissions")+" enabled", widget.Column(allowed...).Gap(8).Stretch()),
		widget.Padding(widget.Align(ui.ButtonWith(widget.Text("Deauthorize").Size(14).LineHeight(18.0/14).Weight(ggui.WeightMedium), func(u ggui.UI) {
			m.confirm(u, "Deauthorize Application", plain("This action will remove the link between your Discord account and "+g.Name), "Deauthorize", func(ggui.UI) {
				m.do("It was not deauthorized", func(ctx context.Context, s backend.Session) error { return s.Revoke(ctx, g.ID) }, again)
			})
		}).Variant(quietDanger).Size(ui.ButtonSmall).Radius(8).Name("Deauthorize "+g.Name)).Right(), 16, 0, 4, 0),
	).Stretch(), 4, 16, 16, 16))
}

// fold is a part of a card that opens: its name, and under it short while
// it is closed and body once it is open. Nil for a card without the part.
func fold(title, of, short string, body ggui.Widget) ggui.Widget {
	if body == nil {
		return ggui.Empty()
	}
	return ggui.Component(func(ggui.Build) ggui.Widget {
		open := ggui.State(false)
		return widget.Column(ggui.View(open, func(on bool) ggui.Widget {
			arrow := lucide.ChevronRight
			if on {
				arrow = lucide.ChevronDown
			}
			words := []ggui.Widget{widget.Box(widget.Row(
				widget.Expanded(widget.Text(title).Size(14).LineHeight(18.0/14).Weight(ggui.WeightMedium).Color(strongColor)),
				arrow.Icon().Size(24).Color(subtleColor),
			).Align(widget.AlignCenter)).Height(24)}
			if !on && short != "" {
				words = append(words, widget.Padding(widget.Text(short).Size(14).LineHeight(18.0/14).Weight(ggui.WeightRegular).Color(subtleColor), 4, 0, 0, 0))
			}
			head := ui.ButtonWith(widget.Column(words...).Stretch(), ggui.SetTo(open, !on)).Variant(bareRow).Pad(0).Radius(4).Name(title + " of " + of)
			if !on {
				return widget.Padding(head, 16, 0)
			}
			return widget.Padding(widget.Column(head, widget.Padding(body, 2, 0, 0, 0)).Stretch(), 16, 0)
		}), widget.EmptyBox().Height(1).Fill(barLine)).Stretch()
	})
}

// The looks of what is to press in a card.
var (
	blueLink = ui.NewVariant("blue-link", func(t *theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Label: linkColor.In(t), HoverLabel: linkColor.In(t)}
	})
	cardTool = ui.NewVariant("card-tool", func(t *theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Fill: t.Bg, Hover: t.Accent, Label: subtleColor.In(t), HoverLabel: strongColor.In(t)}
	})
	quietDanger = ui.NewVariant("quiet-danger", func(t *theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Fill: rowTint, Hover: t.Destructive, Label: t.Destructive, HoverLabel: rgb(0xffffff)}
	})
)

// devicesPage is where the account is signed in.
func (m *Model) devicesPage() []ggui.Widget {
	row := func(d backend.Device, here bool) ggui.Widget {
		mark := "desktop"
		if slices.Contains([]string{"android", "ios"}, strings.ToLower(d.OS)) {
			mark = "mobile"
		}
		place := d.Place
		if !here && !d.Used.IsZero() {
			place = strings.TrimPrefix(place+" \u00b7 "+relativeTime(d.Used, m.Now()), " \u00b7 ")
		}
		return deviceRow(glyph(mark, 24).Color(strongColor), widget.RichText(
			widget.Span(d.OS).Weight(ggui.WeightSemibold).Color(strongColor),
			widget.Span("\u2002\u2022\u2002"+d.Client).Weight(ggui.WeightMedium),
		), place)
	}
	group := func(title string, rows ...ggui.Widget) ggui.Widget {
		return widget.Column(widget.Text(title).Size(16).LineHeight(1.25).Weight(ggui.WeightSemibold).Color(channelColor),
			widget.Column(rows...).Gap(24).Stretch()).Gap(24).Stretch()
	}
	return []ggui.Widget{sectionNoted("Logged-in Devices",
		"These are all the devices that are currently logged-in with your Discord account.",
		reading(m, func(ctx context.Context, s backend.Session) ([]backend.Device, error) { return s.Devices(ctx) },
			func(all []backend.Device, _ ggui.Action) ggui.Widget {
				if len(all) == 0 {
					return ggui.Empty()
				}
				rest := make([]ggui.Widget, 0, len(all))
				for _, d := range all[1:] {
					rest = append(rest, row(d, false))
				}
				rest = append(rest, deviceRow(lucide.MonitorSmartphone.Icon().Size(24).Color(subtleColor),
					widget.RichText(widget.Span("Some older devices may not be shown here").Weight(ggui.WeightSemibold).Color(strongColor)),
					"To log them out, please change your password"))
				return widget.Padding(widget.Column(group("Current Device", row(all[0], true)), group("Other Devices", rest...)).Gap(40).Stretch(), 16, 0, 0, 0)
			}))}
}

func deviceRow(mark ggui.Widget, name *widget.RichTextWidget, note string) ggui.Widget {
	return widget.Row(
		widget.Box(widget.Center(mark)).Size(44, 48).Radius(8).Fill(thin(0x97979f, 0x14)),
		widget.Expanded(widget.Column(
			name.Size(16).LineHeight(1.25).Color(subtleColor),
			widget.Text(note).Size(14).LineHeight(18.0/14).Color(subtleColor),
		).Gap(4).Stretch()),
	).Gap(12).Align(widget.AlignCenter)
}

// devicesRow leads to that page, with how many they are.
func (m *Model) devicesRow() ggui.Widget {
	count := ggui.State(0)
	ggui.RunAction(func(ggui.UI) {
		var n int
		m.attempt(func(ctx context.Context, s backend.Session) error {
			all, err := s.Devices(ctx)
			n = len(all)
			return err
		}, func(u ggui.UI, err error) {
			if err == nil {
				u.Set(count, n)
			}
		})
	})
	said := ggui.Map(count, func(n int) string {
		if n == 0 {
			return ""
		}
		return countOf(n, "device")
	})
	return ui.ButtonWith(widget.Box(widget.Row(
		widget.Expanded(widget.Text(pageDevices).Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).Color(strongColor)),
		widget.TextOf(said).Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).Color(theme.Fg),
		lucide.ChevronRight.Icon().Size(24).Color(subtleColor),
	).Gap(14).Align(widget.AlignCenter)).Height(40), ggui.SetTo(m.settingsAt, pageDevices)).Variant(bareRow).Pad(0).Radius(8).Name(fmt.Sprint("Go to ", pageDevices))
}
