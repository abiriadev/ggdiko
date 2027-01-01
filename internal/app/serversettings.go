package app

import (
	"context"
	"errors"
	"image/color"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/platform"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/icons"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// serverSettings is the window a server is run from, laid out as
// Discord's: the pages the account has a use for, under the groups
// Discord puts them in.
func (m *Model) serverSettings(u ggui.UI, guild backend.ID) { m.serverSettingsAt(u, guild, "") }

// serverPages are the pages of a server's settings the account may see.
func (m *Model) serverPages(g backend.Guild) []fullPage {
	var pages []fullPage
	put := func(may bool, name, group, mark string, width pageRoom, body func() ggui.Widget) {
		if may {
			pages = append(pages, fullPage{width: width, settingsPage: settingsPage{
				name: name, group: group, mark: mark, body: func(ggui.Action) ggui.Widget { return body() }}})
		}
	}
	server, emoji := g.May.Has(backend.MayManageServer), g.May.Has(backend.MayManageEmoji)
	put(server, "Server Profile", "", "user", pageWide, func() ggui.Widget { return profileSettings(m, g) })
	put(server, "Engagement", "", "wave", pageColumn, func() ggui.Widget { return engagementPage(m, g.ID) })
	put(server, "Boost Perks", "", "boost", pageColumn, func() ggui.Widget { return boostPage(m, g.ID) })
	put(emoji, "Emoji", "Expression", "emoji", pageColumn, func() ggui.Widget { return emojiPage(m, g.ID) })
	put(emoji, "Stickers", "Expression", "sticker", pageColumn, func() ggui.Widget { return stickersPage(m, g.ID) })
	put(emoji, "Soundboard", "Expression", "party", pageColumn, func() ggui.Widget { return soundsPage(m, g.ID) })
	put(server, "Members", "People", "members", pageWide, func() ggui.Widget { return membersPage(m, g) })
	put(g.May.Has(backend.MayManageRoles), "Roles", "People", "badge", pageBare, func() ggui.Widget { return rolesPage(m, g) })
	put(server, "Invites", "People", "invite", pageColumn, func() ggui.Widget { return invitesPage(m, g.ID) })
	put(server, "Access", "People", "mail", pageColumn, func() ggui.Widget { return accessPage(m, g.ID) })
	put(server, "Integrations", "Apps", "puzzle", pageColumn, func() ggui.Widget { return integrationsPage(m, g.ID) })
	if server {
		pages = append(pages, fullPage{settingsPage: settingsPage{name: "App Directory", group: "Apps", mark: "apps"},
			act: func(ggui.Action) ggui.Action {
				return func(ggui.UI) { _ = platform.OpenURL("https://discord.com/discovery/applications") }
			}})
	}
	put(server, "Safety Setup", "Moderation", "shield-user", pageColumn, func() ggui.Widget { return safetyPage(m, g.ID) })
	put(g.May.Has(backend.MaySeeAuditLog), "Audit Log", "Moderation", "clipboard", pageColumn, func() ggui.Widget { return auditPage(m, g.ID) })
	put(g.May.Has(backend.MayBan), "Bans", "Moderation", "ban", pageColumn, func() ggui.Widget { return bansPage(m, g.ID) })
	put(server, "AutoMod", "Moderation", "tools", pageColumn, func() ggui.Widget { return autoModPage(m, g.ID) })
	put(server, "Enable Community", noGroup, "towers", pageColumn, func() ggui.Widget { return communityPage(m, g.ID) })
	put(server, "Server Template", noGroup+noGroup, "tiles", pageColumn, func() ggui.Widget { return templatePage(m, g.ID) })
	if g.Owned {
		pages = append(pages, fullPage{danger: true, settingsPage: settingsPage{name: "Delete Server", group: noGroup + noGroup, mark: "trash"},
			act: func(shut ggui.Action) ggui.Action {
				return func(u ggui.UI) { m.deleteServerDialog(u, g, shut) }
			}})
	}
	return pages
}

// serverSettingsMenu is what a server's menu offers of its settings: each
// of the pages by its name, as in Discord.
func (m *Model) serverSettingsMenu(g backend.Guild) []ui.MenuEntry {
	var out []ui.MenuEntry
	for _, p := range m.serverPages(g) {
		if p.body != nil {
			out = append(out, m.posted(p.name, func(u ggui.UI) { m.serverSettingsAt(u, g.ID, p.name) }))
		}
	}
	if len(out) == 0 {
		return nil
	}
	return []ui.MenuEntry{ui.Submenu("Server Settings", out...)}
}

// serverSettingsAt opens the window at the page of a name, or at the first.
func (m *Model) serverSettingsAt(_ ggui.UI, guild backend.ID, at string) {
	g := m.guildNow(guild)
	pages := m.serverPages(g)
	if !g.ID.Valid() || len(pages) == 0 {
		return
	}
	m.fullWindow(widget.Text(g.Name).Style(line18).Color(theme.MutedFg).NoWrap().Ellipsis(), pages, at)
}

// deleteServerDialog ends a server once its name was typed, as Discord
// asks.
func (m *Model) deleteServerDialog(u ggui.UI, g backend.Guild, shut ggui.Action) {
	m.present(u, sheet{
		title: "Delete '" + g.Name + "'", button: "Delete Server", danger: true,
		note:   "Are you sure you want to delete " + g.Name + "? This action cannot be undone.",
		fields: []backend.Field{{ID: "name", Label: "Enter server name", Kind: backend.FieldText, Required: true}},
		submit: func(ctx context.Context, s backend.Session, a backend.Answers) error {
			if strings.TrimSpace(answered(a, "name")) != g.Name {
				return errors.New("you didn't enter the server name correctly")
			}
			return s.DeleteGuild(ctx, g.ID)
		},
		after: func(u ggui.UI) {
			shut(u)
			m.say(u, toastGood, g.Name+" is deleted")
		},
	})
}

// plainText is what a page says, in the words of 14.
func saidText(spans ...widget.TextSpan) ggui.Widget {
	return widget.RichText(spans...).Size(14).LineHeight(18.0 / 14).Color(theme.Fg)
}

// boldLine heads a part of a page.
func boldLine(text string) *widget.TextWidget {
	return widget.Text(text).Size(16).LineHeight(1.25).Weight(ggui.WeightSemibold).Color(strongColor)
}

// help is an article of Discord's, by its number.
func help(text, article string) widget.TextSpan {
	return web(text, "https://support.discord.com/hc/articles/"+article)
}

// emptyNote is what stands where a list has nothing: that it has not, and
// what to do about it.
func emptyNote(title, note string) ggui.Widget {
	return widget.Column(
		widget.Text(title).Size(20).LineHeight(1.2).Weight(ggui.WeightSemibold).Color(theme.MutedFg),
		widget.Text(note).Size(16).LineHeight(1.25).Color(theme.MutedFg),
	).Gap(8)
}

// refreshing builds a page again whenever it is asked to: after
// something of what it lists changed.
func refreshing(build func(reload ggui.Action) ggui.Widget) ggui.Widget {
	return ggui.Component(func(ggui.Build) ggui.Widget {
		tick := ggui.State(0)
		reload := func(u ggui.UI) { u.Set(tick, u.Peek(tick)+1) }
		return ggui.View(tick, func(int) ggui.Widget { return build(reload) })
	})
}

// guildForm is a page of a server's settings that are saved together.
func guildForm(m *Model, guild backend.ID, build func(now *ggui.StateValue[backend.GuildSettings]) ggui.Widget) ggui.Widget {
	return savedForm(m, "the settings",
		func(ctx context.Context, s backend.Session) (backend.GuildSettings, error) {
			return s.GuildSettings(ctx, guild)
		},
		func(a, b backend.GuildSettings) bool { return a == b },
		func(ctx context.Context, s backend.Session, was, now backend.GuildSettings) error {
			return s.SetGuildSettings(ctx, guild, was, now)
		}, build)
}

// channelSelect chooses one of a server's channels of some kinds, or none
// under the name none has.
func channelSelect(m *Model, guild backend.ID, name, none string, chosen ggui.Binding[backend.ID], kinds ...backend.ChannelKind) ggui.Widget {
	ids, names := []backend.ID{0}, map[backend.ID]string{0: none}
	if m.session != nil {
		for _, c := range m.session.Channels(guild) {
			for _, k := range kinds {
				if c.Kind == k {
					ids = append(ids, c.ID)
					names[c.ID] = c.Name
				}
			}
		}
	}
	return tallSelect(ui.Select(chosen).Options(ids).Name(name).Format(func(id backend.ID) string {
		if id.Valid() {
			if c, ok := names[id]; ok {
				return "#" + c
			}
			return "Unknown channel"
		}
		return names[0]
	}))
}

// grade is one of several steps to choose from, the stricter the higher,
// with what it means and the color it is marked with.
type grade struct {
	label, note string
	mark        color.Color
}

// grades is the chosen of some steps, which opens the list of them all to
// choose another: a row, with Change at its end.
func grades(name string, chosen ggui.Binding[int], all ...grade) ggui.Widget {
	open := ggui.State(false)
	row := func(g grade, ground color.Color, marked bool, end ggui.Widget) ggui.Widget {
		var line ggui.Widget = widget.EmptyBox()
		if marked {
			line = widget.EmptyBox().Width(3).Fill(g.mark)
		}
		return widget.Stack(widget.Box(widget.Row(
			widget.Expanded(widget.Column(
				widget.Text(g.label).Style(line18).Color(strongColor),
				widget.Text(g.note).Size(14).LineHeight(18.0/14).Color(subtleColor),
			).Stretch()), end,
		).Gap(8).Align(widget.AlignCenter)).Pad(12, 12, 12, 14).Radius(8).Fill(ground).Border(1, theme.Border)).
			Over(widget.Box(widget.Row(line).Stretch()).Radius(8).Clip())
	}
	now := ggui.Derived(func(r ggui.Read) int { return max(0, min(r.Get(chosen), len(all)-1)) })
	change := widget.Text("Change").Style(line18).Color(brandInk).NoWrap()
	head := ggui.View(now, func(at int) ggui.Widget {
		return ui.ButtonWith(row(all[at], theme.Card, false, change), func(u ggui.UI) { u.Set(open, !u.Peek(open)) }).
			Variant(bareLook).Start().Pad(0).Radius(8).Name("Change " + name)
	})
	list := ggui.If(open, func() ggui.Widget {
		return ggui.View(now, func(at int) ggui.Widget {
			rows := make([]ggui.Widget, len(all))
			for i, g := range all {
				ground, dot := ggui.Widget(nil), ggui.Widget(widget.Box(widget.EmptyBox()).Size(20, 20).Radius(10).Border(2, subtleColor))
				fill := color.Color(theme.Card)
				if i == at {
					fill = overlayFill
					dot = widget.Box(widget.Center(widget.EmptyBox().Size(10, 10).Radius(5).Fill(strongColor))).Size(20, 20).Radius(10).Border(2, strongColor)
				}
				ground = row(g, fill, i != at && g.mark != nil, dot)
				rows[i] = ui.ButtonWith(ground, func(u ggui.UI) {
					u.Set(chosen, i)
					u.Set(open, false)
				}).Variant(bareLook).Start().Pad(0).Radius(8).Name(name + ": " + g.label)
			}
			return widget.Padding(widget.Column(rows...).Gap(8).Stretch(), 12)
		})
	})
	return widget.Box(widget.Column(head, list).Stretch()).Radius(8).Fill(rowTint)
}

// verifications are who may write in a server, and filters whose pictures
// are looked at.
var (
	verifications = []grade{
		{"None", "Unrestricted", nil},
		{"Low", "Must have a verified email on their Discord account.", rgb(0x3d9e60)},
		{"Medium", "Must also be registered on Discord for longer than 5 minutes.", rgb(0xfdb833)},
		{"High", "Must also be a member of this server for longer than 10 minutes.", rgb(0xd36f34)},
		{"Highest", "Must have a verified phone on their Discord account.", theme.Destructive},
	}
	filters = []grade{
		{"Do not filter", "Messages will not be filtered for sensitive image-based media.", nil},
		{"Filter messages from server members without roles", "Messages from server members without a role will be filtered for sensitive image-based media.", rgb(0xfdb833)},
		{"Filter messages from all members", "All messages will be filtered for sensitive image-based media.", rgb(0x3d9e60)},
	}
)

// filterSetting is whose pictures Discord looks at.
func filterSetting(now *ggui.StateValue[backend.GuildSettings]) ggui.Widget {
	return widget.Column(
		widget.Column(boldLine("Sensitive content filters"),
			saidText(widget.Span("Choose if server members can share image-based media detected by Discord's sensitive content filters. "+
				"This setting will apply to channels that are not age-restricted. "), help("Learn more", "18210995019671"))).Gap(4).Stretch(),
		grades("Sensitive content filters",
			of(now, func(s backend.GuildSettings) int { return s.Filter }, func(s *backend.GuildSettings, v int) { s.Filter = v }), filters...),
	).Gap(12).Stretch()
}

// ruled lays the parts of an older page out, gap points from the faint
// line between them.
func ruled(gap float64, list ...ggui.Widget) ggui.Widget {
	out := make([]ggui.Widget, 0, 2*len(list))
	for i, p := range list {
		if i > 0 {
			out = append(out, thinRule())
		}
		out = append(out, p)
	}
	return widget.Column(out...).Gap(gap).Stretch()
}

// engagementPage is what keeps a server lively: what Discord writes of
// those who come, who is told of what, the idle and the widget.
func engagementPage(m *Model, guild backend.ID) ggui.Widget {
	return guildForm(m, guild, func(now *ggui.StateValue[backend.GuildSettings]) ggui.Widget {
		flag := func(get func(backend.GuildSettings) bool, set func(*backend.GuildSettings, bool)) ggui.Binding[bool] {
			return of(now, get, set)
		}
		idle := []time.Duration{time.Minute, 5 * time.Minute, 15 * time.Minute, 30 * time.Minute, time.Hour}
		channel := widget.Row(
			widget.Expanded(label("System Messages Channel", "This is the channel we send system event messages to.")),
			widget.Box(channelSelect(m, guild, "System Messages Channel", "No System Messages",
				of(now, func(s backend.GuildSettings) backend.ID { return s.SystemChannel }, func(s *backend.GuildSettings, v backend.ID) { s.SystemChannel = v }),
				backend.KindText)).Width(264),
		).Gap(24).Align(widget.AlignStart)
		noIdle := ggui.Map(now, func(s backend.GuildSettings) bool { return !s.IdleChannel.Valid() })
		const inline = "Automatically move members to this channel and mute them when they have been idle for longer than the inactive timeout. This does not affect browsers."
		return widget.Column(pageTitle("Engagement", "Manage settings that help keep your server active."), parts(
			fieldset("System Messages", "Configure system event messages sent to your server.",
				lineSwitch("Send a random welcome message when someone joins this server.",
					flag(func(s backend.GuildSettings) bool { return s.Welcome }, func(s *backend.GuildSettings, v bool) { s.Welcome = v })),
				lineSwitch("Prompt members to reply to welcome messages with a sticker.",
					flag(func(s backend.GuildSettings) bool { return s.WelcomeReplies }, func(s *backend.GuildSettings, v bool) { s.WelcomeReplies = v })),
				lineSwitch("Send a message when someone boosts this server.",
					flag(func(s backend.GuildSettings) bool { return s.BoostNotes }, func(s *backend.GuildSettings, v bool) { s.BoostNotes = v })),
				lineSwitch("Send helpful tips for server setup.",
					flag(func(s backend.GuildSettings) bool { return s.Tips }, func(s *backend.GuildSettings, v bool) { s.Tips = v })),
				channel),
			fieldset("Activity Feed Settings", "Shows a feed of activity from games and connected apps in this server.",
				lineSwitch("Display Activity Feed in this server",
					flag(func(s backend.GuildSettings) bool { return !s.NoFeed }, func(s *backend.GuildSettings, v bool) { s.NoFeed = !v }))),
			widget.Column(
				label("Default Notification Settings",
					"This will determine whether members who have not explicitly set their notification settings receive a notification for every message sent in this server or not."),
				radioList("Default Notification Settings",
					of(now, func(s backend.GuildSettings) bool { return s.MentionsOnly }, func(s *backend.GuildSettings, v bool) { s.MentionsOnly = v }),
					[]bool{false, true}, func(v bool) string {
						if v {
							return "Only @mentions"
						}
						return "All Messages"
					}),
				widget.Text("We highly recommend setting this to only @mentions for a Community Server.").Size(12).LineHeight(16.0/12).Color(subtleColor),
			).Gap(4).Stretch(),
			widget.Column(
				widget.Row(
					widget.Expanded(setting("Inactive Channel", "",
						channelSelect(m, guild, "Inactive Channel", "No Inactive Channel",
							of(now, func(s backend.GuildSettings) backend.ID { return s.IdleChannel }, func(s *backend.GuildSettings, v backend.ID) { s.IdleChannel = v }),
							backend.KindVoice))),
					widget.Expanded(widget.Opacity(setting("Inactive Timeout", "",
						tallSelect(ui.Select(of(now, func(s backend.GuildSettings) time.Duration { return s.IdleAfter }, func(s *backend.GuildSettings, v time.Duration) { s.IdleAfter = v })).
							Options(idle).Format(span).Name("Inactive Timeout").BindDisabled(noIdle))), 1).
						BindOpacity(ggui.Map(noIdle, func(off bool) float64 {
							if off {
								return .5
							}
							return 1
						}))),
				).Gap(16).Align(widget.AlignStart),
				widget.Text(inline).Style(line18).Color(subtleColor),
			).Gap(8).Stretch(),
			fieldset("Server Widget", "Embed an HTML widget on your website to display your online members, voice channels, and invite link.",
				lineSwitch("Enable Server Widget",
					flag(func(s backend.GuildSettings) bool { return s.Widget }, func(s *backend.GuildSettings, v bool) { s.Widget = v })),
				setting("Invite Channel", "",
					channelSelect(m, guild, "Widget Invite Channel", "No Invite",
						of(now, func(s backend.GuildSettings) backend.ID { return s.WidgetChannel }, func(s *backend.GuildSettings, v backend.ID) { s.WidgetChannel = v }),
						backend.KindText, backend.KindVoice, backend.KindAnnouncement))),
		)).Gap(40).Stretch()
	})
}

// boostPage is what the boosts of a server give it.
func boostPage(m *Model, guild backend.ID) ggui.Widget {
	return guildForm(m, guild, func(now *ggui.StateValue[backend.GuildSettings]) ggui.Widget {
		level := func(n int) ggui.Widget {
			return widget.Box(widget.Row(glyph("boost", 14).Color(strongColor),
				widget.Text("LVL "+strconv.Itoa(n)).Size(14).LineHeight(18.0/14).Weight(ggui.WeightMedium).Color(strongColor).NoWrap()).
				Gap(4).Align(widget.AlignCenter)).Pad(0, 6, 0, 4).Radius(8).Fill(rowTint)
		}
		// Where the picture goes, and what it is for. Discord's own client
		// is where one is chosen.
		perk := func(n int, title, note, size string) ggui.Widget {
			have := ggui.Map(now, func(s backend.GuildSettings) bool { return s.BoostLevel >= n })
			empty := widget.Stack(widget.Column(widget.EmptyBox().Height(180).Radius(12).Fill(thin(0x97979f, 0x70))).Stretch()).
				Over(widget.Align(widget.Box(widget.Center(lucide.ImagePlus.Icon().Size(16).Color(theme.Card))).Size(28, 28).Radius(14).Fill(subtleColor)).At(1, 0),
					ggui.EdgeInsets{Top: 16, Right: 16})
			return widget.Row(
				widget.Expanded(widget.Column(
					widget.Row(widget.Flexible(widget.Text(title).Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).Color(strongColor)), level(n)).Gap(6).Align(widget.AlignCenter),
					widget.Text(note).Size(14).LineHeight(18.0/14).Color(subtleColor),
					widget.Text(size).Size(14).LineHeight(18.0/14).Color(subtleColor),
					ggui.View(have, func(have bool) ggui.Widget {
						if have {
							return ui.Caption("Set in Discord's own client.")
						}
						return widget.Row(ui.ButtonWith(widget.Row(glyph("boost", 18), widget.Text("Unlock with Boosting").Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).NoWrap()).
							Gap(6).Align(widget.AlignCenter), func(ggui.UI) { _ = platform.OpenURL("https://discord.com/channels/" + guild.String() + "/boosts") }).
							Variant(whiteButton).Size(ui.ButtonLarge).Name("Unlock " + title))
					}),
				).Gap(8).Stretch()),
				widget.Expanded(empty),
			).Gap(32).Align(widget.AlignStart)
		}
		return widget.Column(pageTitle("Boost Perks", ""), parts(
			switchSetting("Show Boost progress bar",
				"Servers with the Boost progress bar enabled get more Boosts. This progress bar will display in your channel list, "+
					"attached to your server name (or server banner if you have one set).",
				of(now, func(s backend.GuildSettings) bool { return s.BoostBar }, func(s *backend.GuildSettings, v bool) { s.BoostBar = v })),
			perk(2, "Server Banner Background", "This image will display at the top of your channels list.",
				"The recommended minimum size is 960x540 and recommended aspect ratio is 16:9."),
			perk(1, "Server Invite Background", "This image will display when your server invite is viewed in a browser, as well as in invite confirmation screens and Server Onboarding.",
				"The recommended minimum size is 1920x1080 and recommended aspect ratio is 16:9."),
		)).Gap(40).Stretch()
	})
}

// whiteButton is a button that stands out on any ground.
var whiteButton = ui.NewVariant("white", func(*theme.Theme) ui.ButtonStyle {
	return ui.ButtonStyle{Fill: rgb(0xffffff), Hover: rgb(0xe6e6ea), Label: rgb(0x121214), Border: thin(0x000000, 0x14)}
})

// safetyPage is who may write in a server and whose pictures are checked.
func safetyPage(m *Model, guild backend.ID) ggui.Widget {
	return guildForm(m, guild, func(now *ggui.StateValue[backend.GuildSettings]) ggui.Widget {
		return widget.Column(pageTitle("Safety Setup", ""), ruled(24,
			widget.Column(
				widget.Column(boldLine("Verification Level"),
					saidText(widget.Span("Members of the server must meet the following criteria before they can send messages in text channels or initiate a direct message conversation. "+
						"If a member has an assigned role and server onboarding is not enabled, this does not apply. "),
						widget.Span("We recommend setting a verification level for a Community Server.").Weight(ggui.WeightSemibold))).Gap(4).Stretch(),
				grades("Verification Level",
					of(now, func(s backend.GuildSettings) int { return s.Verification }, func(s *backend.GuildSettings, v int) { s.Verification = v }), verifications...),
			).Gap(12).Stretch(),
			filterSetting(now),
		)).Gap(24).Stretch()
	})
}

// chooseFile asks for a file of some kinds with the system's dialog, and
// hands it over with its name.
func (m *Model) chooseFile(title, kinds string, extensions []string, limit int, then func(u ggui.UI, name string, data []byte)) {
	dialogs, s := ggui.CurrentHost().Dialogs(), m.session
	m.port.Post(func(u ggui.UI) {
		type file struct {
			name string
			data []byte
		}
		u.Async(struct{}{}, func(context.Context, struct{}) (file, error) {
			path, err := dialogs.OpenFile(platform.FileDialog{Title: title, Filters: []platform.FileFilter{{Name: kinds, Extensions: extensions}}})
			if errors.Is(err, platform.ErrCanceled) {
				return file{}, nil
			}
			if err != nil {
				return file{}, err
			}
			data, err := os.ReadFile(path)
			if err == nil && len(data) > limit {
				err = errors.New("it is larger than " + strconv.Itoa(limit/1024) + " KB")
			}
			return file{filepath.Base(path), data}, err
		}, func(u ggui.UI, f file, err error) {
			switch {
			case m.session != s:
			case err != nil:
				m.complain(u, "That file cannot be used", err)
			case len(f.data) > 0:
				then(u, f.name, f.data)
			}
		})
	})
}

// nameAndEmoji are the fields of something uploaded under a name with an
// emoji that stands for it.
func nameAndEmoji(name string, emojiNeeded bool) []backend.Field {
	return []backend.Field{
		{ID: "name", Label: "Name", Kind: backend.FieldText, Required: true, MaxLength: 30, Values: []string{name}},
		{ID: "emoji", Label: "Related Emoji", Description: "An emoji that stands for it, like \U0001F375.", Kind: backend.FieldText,
			Required: emojiNeeded, MaxLength: 8},
	}
}

// stickersPage lists a server's stickers.
func stickersPage(m *Model, guild backend.ID) ggui.Widget {
	return refreshing(func(reload ggui.Action) ggui.Widget {
		upload := ui.Button("Upload Sticker", func(ggui.UI) {
			m.chooseFile("Choose a sticker", "Stickers", []string{"png", "apng", "gif"}, 512<<10, func(u ggui.UI, file string, data []byte) {
				m.present(u, sheet{
					title: "Upload a Sticker", button: "Upload", fields: nameAndEmoji(cutTo(strings.TrimSuffix(file, filepath.Ext(file)), 30), true),
					note: "A sticker is a PNG, APNG or GIF of 320 by 320 pixels, up to 512 KB.",
					submit: func(ctx context.Context, s backend.Session, a backend.Answers) error {
						return s.AddSticker(ctx, guild, strings.TrimSpace(answered(a, "name")), strings.TrimSpace(answered(a, "emoji")), file, data)
					},
					after: reload,
				})
			})
		}).Size(ui.ButtonSmall).Name("Upload Sticker")
		list := fetchedPage(m, "No Stickers", "Get the party started by uploading a sticker",
			func(ctx context.Context, s backend.Session) ([]backend.Sticker, error) { return s.Stickers(ctx, guild) },
			func(st backend.Sticker, _ ggui.Action) ggui.Widget {
				var face ggui.Widget = widget.Box(widget.Center(lucide.Sticker.Icon().Size(24).Color(subtleColor))).Size(48, 48)
				if st.URL != "" && !st.Lottie {
					face = widget.AsyncImage(st.URL).Loader(loadImage).Size(48, 48).Fit(ggui.FitContain).Alt(st.Name)
				}
				return itemRow(face, st.Name, "Sticker", widget.Row(
					ui.Button("Rename", func(u ggui.UI) {
						m.present(u, sheet{title: "Rename " + st.Name, button: "Save", fields: nameAndEmoji(st.Name, false)[:1],
							submit: func(ctx context.Context, s backend.Session, a backend.Answers) error {
								return s.EditSticker(ctx, guild, st.ID, strings.TrimSpace(answered(a, "name")))
							}, after: reload})
					}).Outline().Size(ui.ButtonSmall).Name("Rename sticker "+st.Name),
					ui.Button("Delete", func(u ggui.UI) {
						u.Present(ui.AlertDialog("Delete "+st.Name+"?", "Messages that were sent with it keep it.").
							Confirm("Delete", func(ggui.UI) {
								m.do("The sticker was not deleted", func(ctx context.Context, s backend.Session) error { return s.DeleteSticker(ctx, guild, st.ID) }, reload)
							}).Destructive())
					}).Outline().Size(ui.ButtonSmall).Name("Delete sticker "+st.Name),
				).Gap(8))
			})
		return widget.Column(
			pageTitle("Stickers", ""),
			widget.Row(widget.Expanded(saidText(widget.Span("Custom stickers that anyone can use in this server. Boosts unlock more slots."))), upload).
				Gap(16).Align(widget.AlignCenter),
			thinRule(), list).Gap(20).Stretch()
	})
}

// soundsPage lists the sounds of a server's soundboard.
func soundsPage(m *Model, guild backend.ID) ggui.Widget {
	return refreshing(func(reload ggui.Action) ggui.Widget {
		upload := ui.Button("Upload Sound", func(ggui.UI) {
			m.chooseFile("Choose a sound", "Sounds", []string{"mp3", "ogg"}, 512<<10, func(u ggui.UI, file string, data []byte) {
				m.present(u, sheet{
					title: "Upload a Sound", button: "Upload", fields: nameAndEmoji(cutTo(strings.TrimSuffix(file, filepath.Ext(file)), 30), false),
					note: "A sound is an MP3 or OGG of up to 5 seconds and 512 KB.",
					submit: func(ctx context.Context, s backend.Session, a backend.Answers) error {
						return s.AddSound(ctx, guild, strings.TrimSpace(answered(a, "name")), strings.TrimSpace(answered(a, "emoji")), file, data)
					},
					after: reload,
				})
			})
		}).Size(ui.ButtonLarge).Name("Upload Sound")
		list := fetchedPage(m, "No Sounds", "Get the party started by uploading a sound",
			func(ctx context.Context, s backend.Session) ([]backend.Sound, error) { return s.Sounds(ctx, guild) },
			func(sd backend.Sound, _ ggui.Action) ggui.Widget {
				var face ggui.Widget = widget.Box(widget.Center(lucide.Volume2.Icon().Size(20).Color(subtleColor))).Size(32, 32)
				if sd.Emoji != "" {
					face = widget.Box(widget.Center(widget.Text(sd.Emoji).Size(22))).Size(32, 32)
				}
				line := "Sound"
				if sd.By.Name != "" {
					line = "Uploaded by " + sd.By.Name
				}
				return itemRow(face, sd.Name, line, ui.Button("Delete", func(u ggui.UI) {
					u.Present(ui.AlertDialog("Delete "+sd.Name+"?", "It is gone from the soundboard for everyone.").
						Confirm("Delete", func(ggui.UI) {
							m.do("The sound was not deleted", func(ctx context.Context, s backend.Session) error { return s.DeleteSound(ctx, guild, sd.ID) }, reload)
						}).Destructive())
				}).Outline().Size(ui.ButtonSmall).Name("Delete sound "+sd.Name))
			})
		return widget.Column(
			widget.Column(pageTitle("Soundboard", ""),
				saidText(widget.Span("Upload custom sound reactions that anyone in this server can use. "+
					"Nitro members will be able to access these sounds in any server on Discord."))).Gap(16).Stretch(),
			widget.Row(upload), list).Gap(20).Stretch()
	})
}

// membersPage lists a server's members as Discord's table of them does:
// since when, how they came, and the roles they have.
func membersPage(m *Model, g backend.Guild) ggui.Widget {
	query, asked := ggui.State(""), ggui.State("")
	cell := func(w ggui.Widget, width float64) ggui.Widget { return widget.Box(w).Width(width) }
	head := func(text string, width float64) ggui.Widget {
		return cell(widget.Text(text).Style(line18).Color(strongColor).NoWrap(), width)
	}
	return refreshing(func(reload ggui.Action) ggui.Widget {
		list := ggui.View(asked, func(q string) ggui.Widget {
			now := time.Now()
			return fetchedPage(m, "", "No members found.",
				func(ctx context.Context, s backend.Session) ([]backend.MemberRecord, error) {
					return s.SearchMembers(ctx, g.ID, q)
				},
				func(r backend.MemberRecord, _ ggui.Action) ggui.Widget {
					var how ggui.Widget = widget.Text("Unknown").Size(14).Color(theme.MutedFg).NoWrap()
					if r.Invite != "" {
						how = widget.Row(widget.Box(widget.Row(lucide.Link.Icon().Size(12).Color(theme.MutedFg),
							widget.Text(r.Invite).Size(13).NoWrap().Ellipsis()).Gap(4).Align(widget.AlignCenter)).Pad(1, 6).Radius(4).Fill(theme.Muted))
					}
					var roles []ggui.Widget
					for i, role := range r.Roles {
						if i == 2 {
							roles = append(roles, widget.Text("+"+strconv.Itoa(len(r.Roles)-2)).Size(12).Color(theme.MutedFg).NoWrap())
							break
						}
						roles = append(roles, widget.Box(widget.Row(roleDot(role.Color), widget.Text(role.Name).Size(12).NoWrap().Ellipsis()).
							Gap(4).Align(widget.AlignCenter)).Pad(1, 6).Radius(4).Fill(theme.Muted).MaxWidth(90))
					}
					return ui.ButtonWith(widget.Row(
						widget.Expanded(widget.Row(
							face(r.User, 32),
							widget.Expanded(widget.Column(
								widget.Text(r.User.Name).Size(14).Weight(ggui.WeightMedium).Color(strongColor).NoWrap().Ellipsis(),
								widget.Text(r.User.Username).Size(12).Color(theme.MutedFg).NoWrap().Ellipsis(),
							).Stretch()),
						).Gap(10).Align(widget.AlignCenter)),
						cell(widget.Text(relativeTime(r.Joined, now)).Size(14).NoWrap().Ellipsis(), 110),
						cell(widget.Text(relativeTime(r.Created, now)).Size(14).NoWrap().Ellipsis(), 110),
						cell(how, 100),
						cell(widget.Row(roles...).Gap(4).Align(widget.AlignCenter), 170),
					).Gap(8).Align(widget.AlignCenter), func(u ggui.UI) { m.ShowProfile(u, r.User) }).
						Variant(rowQuiet).Start().Pad(6, 8).Radius(8).Name("Member " + r.User.Name)
				})
		})
		search := litField(32, widget.Align(widget.Padding(widget.Row(
			lucide.Search.Icon().Size(16).Color(theme.Fg),
			widget.Expanded(widget.TextInput(query).Lines(1).Name("Search members").Placeholder("Search by username or id").
				Style(ggui.TextStyle{Size: 14}).OnSubmit(func(text string) { ggui.RunAction(func(u ggui.UI) { u.Set(asked, strings.TrimSpace(text)) }) })),
		).Gap(8).Align(widget.AlignCenter), 0, 8)).At(0, .5))
		tools := []ggui.Widget{widget.Expanded(widget.Text("Recent Members").Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).Color(strongColor)), widget.Box(search).Width(250)}
		if g.May.Has(backend.MayKick) {
			tools = append(tools, ui.Button("Prune", func(u ggui.UI) { m.pruneDialog(u, g, reload) }).Variant(dangerOutline).Size(ui.ButtonSmall).Name("Prune"))
		}
		line := func() ggui.Widget { return widget.EmptyBox().Height(1).Fill(rowTint) }
		return widget.Column(
			pageTitle("Server Members", ""),
			widget.Box(widget.Column(
				widget.Box(widget.Row(tools...).Gap(8).Align(widget.AlignCenter)).Height(48).Pad(0, 8, 0, 12),
				line(),
				widget.Box(widget.Row(
					widget.Expanded(head("Name", 100)), head("Member Since", 110), head("Joined Discord", 110), head("Join Method", 100), head("Roles", 170),
				).Gap(8).Align(widget.AlignCenter)).Height(53).Pad(0, 20),
				line(),
				widget.Padding(list, 12),
			).Stretch()).Radius(8).Clip().Fill(theme.Bg),
		).Gap(24).Stretch()
	})
}

// dangerOutline is a small button for something not to be done lightly.
var dangerOutline = ui.NewVariant("danger-outline", func(t *theme.Theme) ui.ButtonStyle {
	return ui.ButtonStyle{Fill: rowTint, Border: thin(0x999999, 0x0a), Hover: thin(0x97979f, 0x33), Label: t.Destructive, HoverLabel: t.Destructive}
})

// pruneDialog removes the members without roles who were not seen for a
// time, after saying how many those are.
func (m *Model) pruneDialog(u ggui.UI, g backend.Guild, after ggui.Action) {
	days := ggui.State(7)
	count := ggui.State("Counting...")
	tell := func(n int) {
		u.Set(count, "Counting...")
		var found int
		m.attempt(func(ctx context.Context, s backend.Session) (err error) {
			found, err = s.PruneCount(ctx, g.ID, n)
			return err
		}, func(u ggui.UI, err error) {
			switch {
			case u.Peek(days) != n:
			case err != nil:
				u.Set(count, sentence(err))
			default:
				u.Set(count, "This will kick "+countOf(found, "member")+" who have not been seen in "+countOf(n, "day")+" and have no roles.")
			}
		})
	}
	tell(7)
	m.ask(u, question{
		title: "Prune Members", button: "Prune", danger: true, width: 440,
		held: func(ggui.Read) bool { return false },
		body: widget.Column(
			widget.Column(fieldLabel("Last seen"), tallSelect(ui.Select(days).Options([]int{1, 7, 30}).Name("Last seen").OnChange(tell).
				Format(func(n int) string { return "more than " + countOf(n, "day") + " ago" }))).Gap(8).Stretch(),
			widget.TextOf(count).Size(14).Color(theme.MutedFg),
		).Gap(12).Stretch(),
		submit: func(u ggui.UI) func(context.Context, backend.Session) error {
			n := u.Peek(days)
			return func(ctx context.Context, s backend.Session) error {
				_, err := s.Prune(ctx, g.ID, n)
				return err
			}
		},
		after: after,
	})
}

// serverRules are what members agree to, and whether they have to.
type serverRules struct {
	list []string
	on   bool
}

// ruleExamples are the rules Discord offers to begin with, and mostRules
// how many a server may have.
var ruleExamples = []struct{ title, rule string }{
	{"Be civil and respectful", "Treat everyone with respect. Absolutely no harassment, witch hunting, sexism, racism, or hate speech will be tolerated."},
	{"No spam or self-promotion", "No spam or self-promotion (server invites, advertisements, etc) without permission from a staff member. This includes DMing fellow members."},
	{"No age-restricted or obscene content", "No age-restricted or obscene content. This includes text, images, or links featuring nudity, sex, hard violence, or other graphically disturbing content."},
	{"Help keep things safe", "If you see something against the rules or something that makes you feel unsafe, let staff know. We want this server to be a welcoming space!"},
}

const mostRules = 16

// accessPage is what members agree to before they write in a server.
func accessPage(m *Model, guild backend.ID) ggui.Widget {
	clean := func(r serverRules) serverRules {
		var out []string
		for _, line := range r.list {
			if line = strings.TrimSpace(line); line != "" {
				out = append(out, line)
			}
		}
		return serverRules{out, r.on && len(out) > 0}
	}
	return savedForm(m, "the rules",
		func(ctx context.Context, s backend.Session) (r serverRules, err error) {
			r.list, r.on, err = s.ServerRules(ctx, guild)
			return r, err
		},
		func(a, b serverRules) bool {
			a, b = clean(a), clean(b)
			return a.on == b.on && slices.Equal(a.list, b.list)
		},
		func(ctx context.Context, s backend.Session, _, now serverRules) error {
			now = clean(now)
			return s.SetServerRules(ctx, guild, now.list, now.on)
		},
		func(now *ggui.StateValue[serverRules]) ggui.Widget {
			on := of(now, func(r serverRules) bool { return r.on }, func(r *serverRules, v bool) { r.on = v })
			return widget.Column(pageTitle("Access", ""), ruled(32,
				toggleRow("Server Rules", "Members must agree to rules before they can chat or interact in the server.", toggle("Server Rules", on, nil)),
			), ruleEditor(now, on)).Gap(32).Stretch()
		})
}

// ruleEditor is the rules of a server, each in a field, with a way to add
// one and those Discord offers.
func ruleEditor(now *ggui.StateValue[serverRules], on ggui.Binding[bool]) ggui.Widget {
	set := func(u ggui.UI, do func(list []string) []string) {
		r := u.Peek(now)
		r.list = do(slices.Clone(r.list))
		u.Set(now, r)
	}
	add := func(rule string) ggui.Action {
		return func(u ggui.UI) {
			set(u, func(list []string) []string {
				if len(list) >= mostRules {
					return list
				}
				for i, have := range list {
					if strings.TrimSpace(have) == "" && rule != "" {
						list[i] = rule
						return list
					}
				}
				if len(list) == 0 && rule == "" {
					list = append(list, "") // the one shown is there by now
				}
				return append(list, rule)
			})
		}
	}
	quiet := func(text string) ggui.Widget { return widget.Text(text).Style(line18).Color(theme.MutedFg) }
	count := ggui.Map(now, func(r serverRules) int { return max(1, len(r.list)) })
	fields := ggui.View(count, func(n int) ggui.Widget {
		rows := make([]ggui.Widget, n)
		for i := range rows {
			text := ggui.Bind(func(r ggui.Read) string {
				if list := r.Get(now).list; i < len(list) {
					return list[i]
				}
				return ""
			}, func(u ggui.UI, v string) {
				set(u, func(list []string) []string {
					for len(list) <= i {
						list = append(list, "")
					}
					list[i] = v
					return list
				})
			})
			name := "Rule " + strconv.Itoa(i+1)
			parts := []ggui.Widget{widget.Expanded(widget.TextInput(text).Name(name).Placeholder("Enter a rule").
				Filter(func(s string) string { return cutTo(s, 300) }).Style(ggui.TextStyle{Size: 16, LineHeight: 1.375}))}
			if n > 1 {
				parts = append(parts, ui.ButtonWith(lucide.X.Icon().Size(16).Color(subtleColor), func(u ggui.UI) {
					set(u, func(list []string) []string {
						if i < len(list) {
							list = slices.Delete(list, i, i+1)
						}
						return list
					})
				}).Variant(bareLook).Size(tool24).Name("Remove rule "+strconv.Itoa(i+1)))
			}
			rows[i] = widget.Box(widget.Row(parts...).Gap(8).Align(widget.AlignCenter)).Pad(17, 16, 17, 27).Radius(8).Fill(inputFill).Border(1, thin(0x999999, 0x0a))
		}
		return widget.Column(rows...).Gap(12).Stretch()
	})
	pills := make([]ggui.Widget, len(ruleExamples))
	for i, e := range ruleExamples {
		pills[i] = ui.ButtonWith(widget.Text(e.title).Style(line18).NoWrap(), add(e.rule)).Variant(pillLook).Pad(8, 12).Radius(18).Name("Add rule: " + e.title)
	}
	inside := widget.Box(widget.Column(
		quiet("Rules"),
		widget.Padding(fields, 12, 0),
		ui.ButtonWith(widget.Box(widget.Row(lucide.Plus.Icon().Size(20), widget.Text("Add a rule").Size(16).LineHeight(1.25).Weight(ggui.WeightSemibold)).
			Gap(6).Align(widget.AlignCenter)).Pad(14, 24), add("")).Variant(addLook).Pad(0).Radius(8).Name("Add a rule"),
		widget.Padding(quiet("Example rules"), 24, 0, 8, 0),
		widget.Wrap(pills...).Gap(8).RunGap(8),
	).Stretch()).Pad(16).Radius(8).Fill(theme.Bg)
	return widget.Opacity(inside, 1).BindOpacity(ggui.Map(on, func(on bool) float64 {
		if on {
			return 1
		}
		return .5
	}))
}

// The looks of a rule to take over and of the way to add one.
var (
	pillLook = ui.NewVariant("rule-pill", func(t *theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Fill: t.Sidebar, Hover: rowTint, Label: subtleColor, HoverLabel: strongColor, Border: rowTint}
	})
	addLook = ui.NewVariant("rule-add", func(*theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Hover: rowTint, Label: strongColor, HoverLabel: strongColor, Border: rowTint}
	})
)

// channelChoices are a server's channels of some kinds, to choose from in
// a sheet.
func (m *Model) channelChoices(guild backend.ID, kinds ...backend.ChannelKind) []backend.Choice {
	var out []backend.Choice
	if m.session == nil {
		return nil
	}
	for _, c := range m.session.Channels(guild) {
		for _, k := range kinds {
			if c.Kind == k {
				out = append(out, backend.Choice{Label: "#" + c.Name, Value: c.ID.String()})
			}
		}
	}
	return out
}

// integrationsPage is what writes to a server from outside: its webhooks
// and its apps. The webhooks have a page of their own in it.
func integrationsPage(m *Model, guild backend.ID) ggui.Widget {
	return integrationsOf(m, guild, 0)
}

// integrationsOf is that page for a server, or for one channel, which has
// webhooks alone.
func integrationsOf(m *Model, guild, channel backend.ID) ggui.Widget {
	hooks := ggui.State(false)
	return ggui.View(hooks, func(on bool) ggui.Widget {
		if on {
			return webhooksPage(m, guild, channel, ggui.SetTo(hooks, false))
		}
		return refreshing(func(reload ggui.Action) ggui.Widget {
			card := func(w ggui.Widget) ggui.Widget { return widget.Box(w).Pad(20, 16).Radius(8).Fill(theme.Card) }
			count := ggui.State("")
			m.attempt(func(ctx context.Context, s backend.Session) error {
				all, err := webhooksIn(ctx, s, guild, channel)
				if err == nil {
					m.port.Post(ggui.SetTo(count, countOf(len(all), "webhook")))
				}
				return err
			}, func(ggui.UI, error) {})
			lead := ggui.View(count, func(text string) ggui.Widget {
				var button ggui.Widget = lucide.ChevronRight.Icon().Size(24).Color(subtleColor)
				if text == "0 webhooks" {
					button = ui.Button("Create Webhook", func(u ggui.UI) {
						m.newWebhook(u, guild, channel, ggui.SetTo(hooks, true))
					}).Size(ui.ButtonSmall).Name("Create Webhook")
				} else {
					button = ui.ButtonWith(button, ggui.SetTo(hooks, true)).Variant(bareLook).Size(tool32).Name("View Webhooks")
				}
				return card(widget.Row(
					widget.Box(widget.Center(lucide.Webhook.Icon().Size(24).Color(subtleColor))).Size(48, 48),
					widget.Expanded(widget.Column(
						widget.Text("Webhooks").Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).Color(strongColor),
						widget.Text(text).Size(12).LineHeight(16.0/12),
					).Gap(4).Stretch()), button,
				).Gap(16).Align(widget.AlignCenter))
			})
			parts := []ggui.Widget{
				pageTitle("Integrations", ""),
				saidText(widget.Span("Customize your server with integrations. Manage webhooks, followed channels, and apps, as well as Twitch and YouTube settings for creators. "),
					help("Learn more about managing integrations.", "360045093012")),
				widget.Padding(thinRule(), 12, 0),
				lead,
			}
			if channel.Valid() {
				return widget.Column(parts...).Gap(20).Stretch()
			}
			apps := fetchedPage(m, "", "You don't have any apps yet!",
				func(ctx context.Context, s backend.Session) ([]backend.App, error) { return s.Apps(ctx, guild) },
				func(a backend.App, _ ggui.Action) ggui.Widget {
					line := "App"
					if a.By.Name != "" {
						line = "Added by " + a.By.Name
					}
					if !a.Added.IsZero() {
						line += " on " + a.Added.Local().Format("January 2, 2006")
					}
					return itemRow(picture(a.IconURL, a.Name, 48, 24), a.Name, line, ui.Button("Remove", func(u ggui.UI) {
						m.confirm(u, "Remove "+a.Name+"?", []widget.TextSpan{widget.Span("The app and what it added leave the server.")}, "Remove", func(ggui.UI) {
							m.do("The app was not removed", func(ctx context.Context, s backend.Session) error { return s.RemoveApp(ctx, guild, a.ID) }, reload)
						})
					}).Variant(dangerOutline).Size(ui.ButtonSmall).Name("Remove app "+a.Name))
				})
			parts = append(parts, widget.Padding(thinRule(), 12, 0), widget.Column(boldLine("Bots and Apps"), card(apps)).Gap(16).Stretch())
			return widget.Column(parts...).Gap(20).Stretch()
		})
	})
}

// webhooksIn are the webhooks of a server, or those of one channel.
func webhooksIn(ctx context.Context, s backend.Session, guild, channel backend.ID) ([]backend.Webhook, error) {
	all, err := s.Webhooks(ctx, guild)
	if channel.Valid() {
		all = slices.DeleteFunc(all, func(w backend.Webhook) bool { return w.Channel != channel })
	}
	return all, err
}

// newWebhook makes a webhook in a channel, or in the first one there is to
// write in.
func (m *Model) newWebhook(_ ggui.UI, guild, channel backend.ID, then ggui.Action) {
	if m.session == nil {
		return
	}
	for _, c := range m.session.Channels(guild) {
		if !channel.Valid() && (c.Kind == backend.KindText || c.Kind == backend.KindAnnouncement) {
			channel = c.ID
		}
	}
	m.do("The webhook was not made", func(ctx context.Context, s backend.Session) error {
		return s.CreateWebhook(ctx, channel, "Captain Hook")
	}, then)
}

// webhooksPage lists the webhooks, each a card that opens to change it.
func webhooksPage(m *Model, guild, channel backend.ID, back ggui.Action) ggui.Widget {
	open := ggui.State(backend.ID(0))
	crumb := func(text string, ink color.Color) *widget.TextWidget {
		return widget.Text(text).Size(20).LineHeight(1.2).Weight(ggui.WeightSemibold).Color(ink).NoWrap()
	}
	return refreshing(func(reload ggui.Action) ggui.Widget {
		cards := savedForm(m, "the webhooks",
			func(ctx context.Context, s backend.Session) ([]backend.Webhook, error) {
				return webhooksIn(ctx, s, guild, channel)
			},
			slices.Equal[[]backend.Webhook],
			func(ctx context.Context, s backend.Session, was, now []backend.Webhook) error {
				for i, w := range now {
					if w == was[i] {
						continue
					}
					if strings.TrimSpace(w.Name) == "" {
						return errors.New("a webhook needs a name")
					}
					if err := s.EditWebhook(ctx, w.ID, strings.TrimSpace(w.Name), w.Channel); err != nil {
						return err
					}
				}
				return nil
			},
			func(now *ggui.StateValue[[]backend.Webhook]) ggui.Widget {
				ids := ggui.Map(now, func(all []backend.Webhook) string {
					var b strings.Builder
					for _, w := range all {
						b.WriteString(w.ID.String() + " ")
					}
					return b.String()
				})
				return ggui.View(ids, func(string) ggui.Widget {
					var rows []ggui.Widget
					ggui.RunAction(func(u ggui.UI) {
						for i, w := range u.Peek(now) {
							rows = append(rows, webhookCard(m, guild, now, i, w, open, reload))
						}
					})
					if len(rows) == 0 {
						return widget.Text("You have no webhooks!").Size(14).Color(theme.MutedFg)
					}
					return widget.Column(rows...).Gap(16).Stretch()
				})
			})
		return widget.Column(
			widget.Row(
				ui.ButtonWith(crumb("Integrations", theme.Fg), back).Variant(bareLook).Pad(0).Name("Back to Integrations"),
				lucide.ChevronRight.Icon().Size(18).Color(theme.MutedFg),
				crumb("Webhooks", strongColor),
			).Align(widget.AlignCenter),
			saidText(widget.Span("Webhooks are a simple way to post messages from other apps and websites into Discord using internet magic. "),
				help("Learn more", "228383668"), widget.Span(", or try "), web("building one yourself.", "https://docs.discord.com/developers/resources/webhook")),
			widget.Padding(thinRule(), 12, 0),
			widget.Padding(widget.Row(ui.Button("New Webhook", func(u ggui.UI) { m.newWebhook(u, guild, channel, reload) }).Size(ui.ButtonSmall).Name("New Webhook")), 0, 0, 4, 0),
			cards,
		).Gap(20).Stretch()
	})
}

// webhookCard is one of the webhooks: its name and who made it, and once it
// is opened what there is to change.
func webhookCard(m *Model, guild backend.ID, now *ggui.StateValue[[]backend.Webhook], i int, w backend.Webhook, open *ggui.StateValue[backend.ID], reload ggui.Action) ggui.Widget {
	edit := func(u ggui.UI, do func(*backend.Webhook)) {
		all := slices.Clone(u.Peek(now))
		do(&all[i])
		u.Set(now, all)
	}
	at := func(r ggui.Read) backend.Webhook {
		if all := r.Get(now); i < len(all) {
			return all[i]
		}
		return w
	}
	name := ggui.Bind(func(r ggui.Read) string { return at(r).Name }, func(u ggui.UI, v string) { edit(u, func(w *backend.Webhook) { w.Name = v }) })
	to := ggui.Bind(func(r ggui.Read) backend.ID { return at(r).Channel }, func(u ggui.UI, v backend.ID) { edit(u, func(w *backend.Webhook) { w.Channel = v }) })
	on := ggui.Equal(open, w.ID)
	line := "Created on " + w.ID.Time().Local().Format("Jan 2, 2006")
	if w.By.Name != "" {
		line += " by " + w.By.Name
	}
	head := ui.ButtonWith(widget.Row(
		picture(w.AvatarURL, w.Name, 48, 24),
		widget.Expanded(widget.Column(
			widget.TextOf(name).Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).Color(strongColor).NoWrap().Ellipsis(),
			widget.Row(glyph("clock", 16).Color(subtleColor), widget.Text(line).Size(12).LineHeight(16.0/12).NoWrap().Ellipsis()).Gap(4).Align(widget.AlignCenter),
		).Gap(4).Stretch()),
		ggui.View(on, func(on bool) ggui.Widget {
			if on {
				return lucide.ChevronDown.Icon().Size(24).Color(subtleColor)
			}
			return lucide.ChevronRight.Icon().Size(24).Color(subtleColor)
		}),
	).Gap(16).Align(widget.AlignCenter), func(u ggui.UI) {
		if u.Peek(open) == w.ID {
			u.Set(open, 0)
			return
		}
		u.Set(open, w.ID)
	}).Variant(bareLook).Start().Pad(20, 16).Name("Edit webhook " + w.Name)
	body := ggui.If(on, func() ggui.Widget {
		buttons := []ggui.Widget{}
		if w.URL != "" {
			buttons = append(buttons, ui.Button("Copy Webhook URL", func(u ggui.UI) {
				ggui.CurrentClipboard().Write(w.URL)
				m.say(u, toastGood, "Copied. Whoever has the URL can write as the webhook.")
			}).Secondary().Size(ui.ButtonSmall).Name("Copy URL of "+w.Name))
		}
		buttons = append(buttons, ui.Button("Delete Webhook", func(u ggui.UI) {
			m.confirm(u, "Delete "+w.Name, []widget.TextSpan{widget.Span("Are you sure you want to delete the "),
				widget.Span(w.Name).Weight(ggui.WeightSemibold).Color(strongColor), widget.Span(" webhook? This action cannot be undone.")}, "Delete",
				func(ggui.UI) {
					m.do("The webhook was not deleted", func(ctx context.Context, s backend.Session) error { return s.DeleteWebhook(ctx, w.ID) }, reload)
				})
		}).Variant(dangerOutline).Size(ui.ButtonSmall).Name("Delete webhook "+w.Name))
		return widget.Padding(widget.Column(
			thinRule(),
			widget.Row(
				picture(w.AvatarURL, w.Name, 100, 12),
				widget.Expanded(widget.Column(
					widget.Row(
						widget.Expanded(setting("Name", "", fieldBox(name, "Webhook name", "", 80))),
						widget.Expanded(setting("Channel", "", channelSelect(m, guild, "Channel", "", to, backend.KindText, backend.KindAnnouncement))),
					).Gap(20),
					thinRule(),
					widget.Row(buttons...).Gap(16),
				).Gap(24).Stretch()),
			).Gap(32).Align(widget.AlignStart),
		).Gap(24).Stretch(), 0, 16, 24, 16)
	})
	return widget.Box(widget.Column(head, body).Stretch()).Radius(8).Fill(theme.Card)
}

// cmpOr is a, or b if a is empty.
func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// autoKinds are the rules AutoMod offers, in Discord's order and words.
var autoKinds = []struct {
	kind        backend.AutoKind
	title, note string
	// several is whether a server may have more than one such rule.
	several bool
}{
	{backend.AutoMentions, "Block Mention Spam", "Block messages with an excessive # of role and user mentions", false},
	{backend.AutoSpam, "Block Suspected Spam Content", "Monitor messages, Forum posts, and threads for potentially spammy content or activity. (Support for English only)", false},
	{backend.AutoFlagged, "Block Commonly Flagged Words", "Flag messages that contain profanity and more. (Support for English only)", false},
	{backend.AutoWords, "Block Custom Words", "Create your own filter to block specific language from your server.", true},
}

// listed splits what was typed into the words of a rule: by commas or
// lines.
func listed(text string) []string {
	var out []string
	for _, w := range strings.FieldsFunc(text, func(r rune) bool { return r == ',' || r == '\n' }) {
		if w = strings.TrimSpace(w); w != "" {
			out = append(out, w)
		}
	}
	return out
}

// autoRuleDialog makes a rule of AutoMod, or changes one.
func (m *Model) autoRuleDialog(u ggui.UI, guild backend.ID, r backend.AutoRule, after ggui.Action) {
	yes := func(on bool) []string { return []string{strconv.FormatBool(on)} }
	title := "Set Up Rule"
	if r.ID.Valid() {
		title = "Edit " + r.Name
	}
	fields := []backend.Field{{ID: "name", Label: "Rule Name", Kind: backend.FieldText, Required: true, MaxLength: 100, Values: []string{r.Name}}}
	switch r.Kind {
	case backend.AutoWords:
		fields = append(fields,
			backend.Field{ID: "words", Label: "Words", Description: "Separate words or phrases with a comma. A * at an end matches any letters there.",
				Kind: backend.FieldText, Lines: true, Required: true, Values: []string{strings.Join(r.Words, ", ")}},
			backend.Field{ID: "allow", Label: "Allow words or phrases", Kind: backend.FieldText, Lines: true, Values: []string{strings.Join(r.Allow, ", ")}})
	case backend.AutoFlagged:
		fields = append(fields,
			backend.Field{ID: "profanity", Label: "Profanity", Kind: backend.FieldBool, Values: yes(r.Profanity)},
			backend.Field{ID: "sexual", Label: "Sexual Content", Kind: backend.FieldBool, Values: yes(r.Sexual)},
			backend.Field{ID: "slurs", Label: "Insults and Slurs", Kind: backend.FieldBool, Values: yes(r.Slurs)},
			backend.Field{ID: "allow", Label: "Allow words or phrases", Kind: backend.FieldText, Lines: true, Values: []string{strings.Join(r.Allow, ", ")}})
	case backend.AutoMentions:
		fields = append(fields, backend.Field{ID: "mentions", Label: "Unique mentions per message", Description: "From 1 to 50.",
			Kind: backend.FieldInteger, Required: true, Values: []string{strconv.Itoa(max(r.Mentions, 1))}})
	}
	var alert []string
	if r.Alert.Valid() {
		alert = []string{r.Alert.String()}
	}
	fields = append(fields,
		backend.Field{ID: "block", Label: "Block message", Kind: backend.FieldBool, Values: yes(r.Block)},
		backend.Field{ID: "alert", Label: "Send alert to", Description: "A channel that is told of what the rule found, or none.", Kind: backend.FieldChoice,
			Choices: m.channelChoices(guild, backend.KindText), Values: alert})
	if r.Kind == backend.AutoWords || r.Kind == backend.AutoMentions {
		fields = append(fields, backend.Field{ID: "timeout", Label: "Timeout member", Kind: backend.FieldChoice,
			Choices: spans([]time.Duration{time.Minute, 5 * time.Minute, 10 * time.Minute, time.Hour, 24 * time.Hour}, "No timeout"),
			Values:  []string{r.Timeout.String()}})
	}
	m.present(u, sheet{
		title: title, button: "Save", fields: fields,
		submit: func(ctx context.Context, s backend.Session, a backend.Answers) error {
			next := r
			next.Name = strings.TrimSpace(answered(a, "name"))
			next.Words, next.Allow = listed(answered(a, "words")), listed(answered(a, "allow"))
			next.Profanity, next.Sexual, next.Slurs = answered(a, "profanity") == "true", answered(a, "sexual") == "true", answered(a, "slurs") == "true"
			next.Mentions, _ = strconv.Atoi(answered(a, "mentions"))
			next.Block, next.Alert, next.Timeout = answered(a, "block") == "true", firstID(a, "alert"), firstSpan(a, "timeout")
			switch {
			case r.Kind == backend.AutoMentions && (next.Mentions < 1 || next.Mentions > 50):
				return errors.New("a message may have from 1 to 50 mentions")
			case r.Kind == backend.AutoFlagged && !next.Profanity && !next.Sexual && !next.Slurs:
				return errors.New("choose what the rule flags")
			case !next.Block && !next.Alert.Valid() && next.Timeout == 0:
				return errors.New("choose what the rule does")
			}
			return s.SaveAutoRule(ctx, guild, next)
		},
		after: after,
	})
}

// autoModPage lists the rules AutoMod offers with those the server has.
func autoModPage(m *Model, guild backend.ID) ggui.Widget {
	return refreshing(func(reload ggui.Action) ggui.Widget {
		chips := func(block, alert, timeout bool) ggui.Widget {
			var out []ggui.Widget
			chip := func(on bool, icon ggui.Widget, text string) {
				if on {
					out = append(out, widget.Box(widget.Row(icon, widget.Text(text).Size(12).LineHeight(16.0/12).Weight(ggui.WeightMedium).Color(subtleColor).NoWrap()).
						Gap(5).Align(widget.AlignCenter)).Height(24).Pad(0, 8, 0, 7).Radius(12).Fill(thin(0x9595a2, 0x29)))
				}
			}
			chip(block, glyph("circle-x", 14).Color(theme.MutedFg), "block message")
			chip(alert, glyph("hash", 14).Color(theme.MutedFg), "send alert")
			chip(timeout, glyph("clock", 14).Color(theme.MutedFg), "timeout member")
			return widget.Wrap(out...).Gap(4).RunGap(4)
		}
		card := func(kind backend.AutoKind, title, note string, does ggui.Widget, buttons ...ggui.Widget) ggui.Widget {
			mark := map[backend.AutoKind]*icons.Glyph{backend.AutoMentions: lucide.AtSign, backend.AutoSpam: lucide.FaceSlightlyFrowning,
				backend.AutoFlagged: lucide.Menu, backend.AutoWords: lucide.ListPlus}[kind]
			text := []ggui.Widget{boldLine(title).NoWrap().Ellipsis()}
			if note != "" {
				text = append(text, widget.Text(note).Size(14).LineHeight(20.0/14))
			}
			return widget.Box(widget.Row(
				widget.Box(widget.Center(mark.Icon().Size(24))).Size(40, 40).Radius(20).Fill(rowTint),
				widget.Expanded(widget.Column(append(text, widget.Padding(does, 4, 0, 0, 0))...).Stretch()),
				widget.Row(buttons...).Gap(8).Align(widget.AlignCenter),
			).Gap(16).Align(widget.AlignCenter)).Pad(12, 16).Radius(8).Fill(theme.Card).Border(1, theme.Border)
		}
		list := ggui.Component(func(ggui.Build) ggui.Widget {
			got := ggui.State(loaded[[]backend.AutoRule]{loading: true}).WithEqual(func(a, b loaded[[]backend.AutoRule]) bool { return false })
			ggui.RunAction(func(ggui.UI) {
				var v []backend.AutoRule
				m.attempt(func(ctx context.Context, s backend.Session) (err error) {
					v, err = s.AutoRules(ctx, guild)
					return err
				}, func(u ggui.UI, err error) {
					next := loaded[[]backend.AutoRule]{got: v}
					if err != nil {
						next.err = err.Error()
					}
					u.Set(got, next)
				})
			})
			return ggui.View(got, func(st loaded[[]backend.AutoRule]) ggui.Widget {
				if note, ok := pageNote(st, "the rules"); ok {
					return note
				}
				var cards []ggui.Widget
				for _, k := range autoKinds {
					have := 0
					for _, r := range st.got {
						if r.Kind != k.kind {
							continue
						}
						have++
						enabled := ggui.State(r.Enabled)
						on := ggui.Bind(func(read ggui.Read) bool { return read.Get(enabled) }, func(u ggui.UI, v bool) {
							u.Set(enabled, v)
							next := r
							next.Enabled = v
							m.do("The rule was not changed", func(ctx context.Context, s backend.Session) error { return s.SaveAutoRule(ctx, guild, next) }, reload)
						})
						cards = append(cards, card(r.Kind, r.Name, "", chips(r.Block, r.Alert.Valid(), r.Timeout > 0),
							toggle("Enable "+r.Name, on, nil),
							ui.Button("Edit", func(u ggui.UI) { m.autoRuleDialog(u, guild, r, reload) }).Secondary().Size(ui.ButtonSmall).Name("Edit rule "+r.Name),
							ui.Tooltip(ui.ButtonWith(lucide.Trash.Icon().Size(16), func(u ggui.UI) {
								u.Present(ui.AlertDialog("Delete "+r.Name+"?", "AutoMod no longer looks for what the rule did.").
									Confirm("Delete", func(ggui.UI) {
										m.do("The rule was not deleted", func(ctx context.Context, s backend.Session) error { return s.DeleteAutoRule(ctx, guild, r.ID) }, reload)
									}).Destructive())
							}).Ghost().Size(ui.ButtonIconSmall).Name("Delete rule "+r.Name), "Delete Rule")))
					}
					if have == 0 || k.several {
						name := "Set Up"
						if k.several {
							name = "Create"
						}
						fresh := backend.AutoRule{Name: k.title, Kind: k.kind, Enabled: true, Block: true, Mentions: 20, Profanity: true, Sexual: true, Slurs: true}
						times := k.kind == backend.AutoMentions || k.kind == backend.AutoWords
						cards = append(cards, card(k.kind, k.title, k.note, chips(true, true, times),
							ui.Button(name, func(u ggui.UI) { m.autoRuleDialog(u, guild, fresh, reload) }).Size(ui.ButtonSmall).Name(name+" "+k.title)))
					}
				}
				return widget.Column(cards...).Gap(8).Stretch()
			})
		})
		return widget.Column(
			widget.Column(pageTitle("AutoMod", ""),
				saidText(widget.Span("Give your mods a break while keeping your server safe! Set up filters to moderate content and automate a custom response when they're found, and AutoMod will make it happen.")),
				widget.RichText(help("Learn More", "4421269296535")).Style(line18)).Gap(8).Stretch(),
			widget.Padding(widget.Text("Content").Size(20).LineHeight(1.2).Color(strongColor), 16, 0, 12, 0),
			list,
			widget.Padding(guildForm(m, guild, filterSetting), 40, 0, 0, 0),
		).Stretch()
	})
}

// communityPage makes a server a community, or ends that.
func communityPage(m *Model, guild backend.ID) ggui.Widget {
	on := ggui.Map(m.Guilds, func(gs []backend.Guild) bool {
		for _, g := range gs {
			if g.ID == guild {
				return g.Community
			}
		}
		return false
	})
	point := func(icon *icons.Glyph, ink color.Color, title string, note ...widget.TextSpan) ggui.Widget {
		return widget.Expanded(widget.Box(widget.Column(
			widget.Row(widget.Box(widget.Center(icon.Icon().Size(24).Color(ink))).Size(40, 40).Radius(20).Fill(theme.Sidebar)),
			widget.Padding(boldLine(title), 16, 0, 8, 0),
			saidText(note...),
		).Stretch()).Pad(16).MinHeight(190).Radius(8).Fill(theme.Bg))
	}
	middle := func(text string, size, line float64, weight ggui.FontWeight, ink color.Color) ggui.Widget {
		return widget.Row(widget.Expanded(widget.Text(text).Size(size).LineHeight(line / size).Weight(weight).Color(ink).Align(.5)))
	}
	return ggui.View(on, func(is bool) ggui.Widget {
		set := func(want bool, done string) ggui.Action {
			return func(ggui.UI) {
				m.do("The server was not changed", func(ctx context.Context, s backend.Session) error { return s.SetCommunity(ctx, guild, want) },
					func(u ggui.UI) { m.say(u, toastGood, done) })
			}
		}
		if is {
			return widget.Column(pageTitle("Community Overview", ""),
				saidText(widget.Span("This server is a Community Server.")),
				thinRule(),
				widget.Row(
					widget.Expanded(label("Disable Community", "The server loses its guide, its onboarding and what else is for communities only.")),
					ui.Button("Disable Community", func(u ggui.UI) {
						m.confirm(u, "Disable Community?", []widget.TextSpan{widget.Span("The server loses its guide, its onboarding and what else is for communities only.")},
							"Disable", set(false, "This server is no longer a community"))
					}).Variant(dangerOutline).Size(ui.ButtonLarge).Name("Disable Community"),
				).Gap(24).Align(widget.AlignCenter),
			).Gap(20).Stretch()
		}
		return widget.Column(
			widget.Column(
				widget.Box(widget.Center(glyph("towers", 120).Color(blurple))).Height(236),
				widget.Padding(middle("Are you building a Community?", 24, 32, ggui.WeightSemibold, strongColor), 20, 0, 8, 0),
				middle("Convert to a Community Server to access additional administrative tools that help you moderate and grow your server.", 16, 20, ggui.WeightRegular, theme.Fg),
				widget.Padding(widget.Center(ui.Button("Enable Community", set(true, "This server is now a community")).Size(ui.ButtonLarge).Name("Enable Community server")), 16, 0, 0, 0),
			).Stretch(),
			thinRule(),
			widget.Column(
				middle("Community Servers are larger spaces where people with shared interests can come together.", 14, 18, ggui.WeightRegular, theme.Fg),
				middle("Enabling Community does not make your server visible on Server Discovery.", 14, 18, ggui.WeightRegular, theme.Fg),
			).Gap(8).Stretch(),
			widget.Row(
				point(lucide.TrendingUp, rgb(0x3d9e60), "Grow your community", widget.Span("Apply to be in "), widget.Span("Server Discovery").Weight(ggui.WeightSemibold).Color(strongColor),
					widget.Span(" so more people can find your server directly on Discord.")),
				point(lucide.ChartLine, blurple, "Keep members engaged", widget.Span("Access tools like "), widget.Span("Server Insights").Weight(ggui.WeightSemibold).Color(strongColor),
					widget.Span(" that can better help you moderate and keep your server engaged.")),
				point(lucide.Info, rgb(0xf0585a), "Stay informed", widget.Span("Get direct updates about new features built for communities from Discord.")),
			).Gap(16).Align(widget.AlignStart),
		).Gap(32).Stretch()
	})
}

// templatePage is the template of a server, by whose link others make
// servers like it.
func templatePage(m *Model, guild backend.ID) ggui.Widget {
	return refreshing(func(reload ggui.Action) ggui.Widget {
		return ggui.Component(func(ggui.Build) ggui.Widget {
			got := ggui.State(loaded[backend.TemplateLink]{loading: true}).WithEqual(func(a, b loaded[backend.TemplateLink]) bool { return false })
			ggui.RunAction(func(ggui.UI) {
				var v backend.TemplateLink
				m.attempt(func(ctx context.Context, s backend.Session) (err error) {
					v, err = s.Template(ctx, guild)
					return err
				}, func(u ggui.UI, err error) {
					next := loaded[backend.TemplateLink]{got: v}
					if err != nil {
						next.err = err.Error()
					}
					u.Set(got, next)
				})
			})
			return ggui.View(got, func(st loaded[backend.TemplateLink]) ggui.Widget {
				if note, ok := pageNote(st, "the template"); ok {
					return note
				}
				t := st.got
				name, about := ggui.State(t.Name), ggui.State(t.Description)
				held := ggui.Map(name, func(n string) bool { return strings.TrimSpace(n) == "" })
				save := func(u ggui.UI) {
					n, d := strings.TrimSpace(u.Peek(name)), strings.TrimSpace(u.Peek(about))
					m.do("The template was not saved", func(ctx context.Context, s backend.Session) error { return s.SaveTemplate(ctx, guild, n, d) }, reload)
				}
				button := "Generate Template"
				if t.Code != "" {
					button = "Save Template"
				}
				row := func(copied bool, text string) ggui.Widget {
					mark, ink := "circle-check", color.Color(rgb(0x3d9e60))
					if !copied {
						mark, ink = "circle-x", rgb(0xd83a42)
					}
					return widget.Row(glyph(mark, 20).Color(ink), widget.Expanded(saidText(widget.Span(text)))).Gap(16).Align(widget.AlignCenter)
				}
				table := func(copied bool, title string, rows ...string) ggui.Widget {
					out := []ggui.Widget{widget.Text(title).Style(line18).Color(strongColor)}
					for _, text := range rows {
						out = append(out, row(copied, text))
					}
					return widget.Expanded(widget.Column(out...).Gap(16).Stretch())
				}
				required := widget.RichText(widget.Span("Template Title").Weight(ggui.WeightMedium).Color(strongColor), widget.Span(" *").Color(theme.Destructive)).Size(16).LineHeight(1.25)
				parts := []ggui.Widget{
					widget.Column(pageTitle("Server Template", ""),
						saidText(widget.Span("A server template is an easy way to share your server setup and help anyone create a server instantly.")),
						widget.Padding(saidText(widget.Span("When someone uses your server template link, they create a new server pre-filled with the same channels, roles, permissions, and settings as yours.")), 14, 0, 0, 0),
					).Stretch(),
					widget.Box(widget.Row(
						table(true, "Templates will copy:", "Channels and channel topics", "Roles and permissions", "Default server settings"),
						table(false, "Templates will not copy:", "Messages or any content", "Members or bots", "Your server icon, Boosts, or other perks"),
					)).Pad(16).Radius(8).Fill(theme.Bg),
					thinRule(),
					widget.Column(required, fieldBox(name, "Template Title", "Who is this server for? E.g. School Club, Artists' Community", 100)).Gap(8).Stretch(),
					setting("Template Description", "", areaBox(about, "Template Description", "What can people do in this server?", 89, 120)),
				}
				if t.Code == "" {
					parts = append(parts, widget.Row(ui.Button(button, save).Size(ui.ButtonLarge).Name(button).BindDisabled(held)))
				}
				if t.Code != "" {
					work := func(failed string, do func(context.Context, backend.Session) error) ggui.Action {
						return func(ggui.UI) { m.do(failed, do, reload) }
					}
					link := inField(8, 4,
						widget.Expanded(widget.Padding(widget.Text(t.URL()).Size(16).LineHeight(1.25).NoWrap().Ellipsis(), 0, 0, 0, 8)),
						widget.Box(ui.Button("Copy", func(u ggui.UI) {
							ggui.CurrentClipboard().Write(t.URL())
							m.say(u, toastGood, "Link copied")
						}).Size(ui.ButtonSmall).Name("Copy template link")).Width(73))
					buttons := []ggui.Widget{widget.Spacer(), ui.Button("Delete Template", func(u ggui.UI) {
						m.confirm(u, "Delete Template", []widget.TextSpan{widget.Span("Are you sure you want to delete this template? Its link stops working.")}, "Delete Template",
							work("The template was not deleted", func(ctx context.Context, s backend.Session) error { return s.DeleteTemplate(ctx, guild) }))
					}).Variant(dangerOutline).Size(ui.ButtonLarge).Name("Delete this template")}
					if t.Stale {
						buttons = append(buttons, ui.Button("Sync Template", work("The template was not synced", func(ctx context.Context, s backend.Session) error { return s.SyncTemplate(ctx, guild) })).
							Secondary().Size(ui.ButtonLarge).Name("Sync Template"))
					}
					changed := ggui.Combine(name, about, func(n, d string) bool {
						return strings.TrimSpace(n) != "" && (strings.TrimSpace(n) != t.Name || strings.TrimSpace(d) != t.Description)
					})
					buttons = append(buttons, ggui.If(changed, func() ggui.Widget { return ui.Button(button, save).Size(ui.ButtonLarge).Name(button) }),
						ui.Button("Preview Template", func(ggui.UI) { _ = platform.OpenURL(t.URL()) }).Secondary().Size(ui.ButtonLarge).Name("Preview Template"))
					parts = append(parts, setting("Template Link", "", link), widget.Padding(widget.Row(buttons...).Gap(16), 20, 0, 0, 0))
				}
				return widget.Column(parts...).Gap(20).Stretch()
			})
		})
	})
}
