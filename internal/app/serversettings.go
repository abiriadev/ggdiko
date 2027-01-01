package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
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
func (m *Model) serverPages(g backend.Guild) []settingsPage {
	var pages []settingsPage
	add := func(may bool, name, group string, icon func() *icons.Widget, finds string, body func() ggui.Widget) {
		if may {
			pages = append(pages, settingsPage{name, group, icon, "", finds, "", func(ggui.Action) ggui.Widget { return body() }})
		}
	}
	server, emoji := g.May.Has(backend.MayManageServer), g.May.Has(backend.MayManageEmoji)
	add(server, "Server Profile", "", lucide.IdCard.Icon, "name icon description overview", func() ggui.Widget { return profileSettings(m, g) })
	add(server, "Engagement", "", lucide.HeartHandshake.Icon, "system messages welcome notifications inactive afk widget",
		func() ggui.Widget { return engagementPage(m, g.ID) })
	add(server, "Boost Perks", "", lucide.Gem.Icon, "boost progress bar level", func() ggui.Widget { return boostPage(m, g.ID) })
	add(emoji, "Emoji", "Expression", lucide.FaceSlightlySmiling.Icon, "emoji upload",
		func() ggui.Widget {
			return filled("Emoji", "Custom emoji that anyone can use in this server.", emojiPage(m, g.ID))
		})
	add(emoji, "Stickers", "Expression", lucide.Sticker.Icon, "stickers upload", func() ggui.Widget { return stickersPage(m, g.ID) })
	add(emoji, "Soundboard", "Expression", lucide.Volume2.Icon, "soundboard sounds upload", func() ggui.Widget { return soundsPage(m, g.ID) })
	add(server, "Members", "People", lucide.Users.Icon, "members prune search", func() ggui.Widget { return membersPage(m, g) })
	add(g.May.Has(backend.MayManageRoles), "Roles", "People", lucide.Shield.Icon, "roles permissions colors",
		func() ggui.Widget {
			return filled("Roles", "Use roles to group your server members and assign permissions.", rolesPage(m, g))
		})
	add(server, "Invites", "People", lucide.UserPlus.Icon, "invites links",
		func() ggui.Widget {
			return filled("Invites", "The links by which people come to this server.", invitesPage(m, g.ID))
		})
	add(server, "Access", "People", lucide.Mail.Icon, "access rules screening", func() ggui.Widget { return accessPage(m, g.ID) })
	add(server, "Integrations", "Apps", lucide.Puzzle.Icon, "integrations webhooks bots apps", func() ggui.Widget { return integrationsPage(m, g.ID) })
	add(server, "Safety Setup", "Moderation", lucide.ShieldCheck.Icon, "safety verification level content filter",
		func() ggui.Widget { return safetyPage(m, g.ID) })
	add(g.May.Has(backend.MaySeeAuditLog), "Audit Log", "Moderation", lucide.ScrollText.Icon, "audit log",
		func() ggui.Widget {
			return filled("Audit Log", "What was changed in this server, and by whom.", auditPage(m, g.ID))
		})
	add(g.May.Has(backend.MayBan), "Bans", "Moderation", lucide.Gavel.Icon, "bans",
		func() ggui.Widget {
			return filled("Server Ban List", "Bans by default are by account and IP.", bansPage(m, g.ID))
		})
	add(server, "AutoMod", "Moderation", lucide.Bot.Icon, "automod spam words mentions filter", func() ggui.Widget { return autoModPage(m, g.ID) })
	add(server, "Enable Community", "Community", lucide.Globe.Icon, "community", func() ggui.Widget { return communityPage(m, g.ID) })
	add(server, "Server Template", "Community", lucide.LayoutTemplate.Icon, "template", func() ggui.Widget { return templatePage(m, g.ID) })
	return pages
}

// serverSettingsMenu is what a server's menu offers of its settings: each
// of the pages by its name, as in Discord.
func (m *Model) serverSettingsMenu(g backend.Guild) []ui.MenuEntry {
	var out []ui.MenuEntry
	for _, p := range m.serverPages(g) {
		out = append(out, m.posted(p.name, func(u ggui.UI) { m.serverSettingsAt(u, g.ID, p.name) }))
	}
	if len(out) == 0 {
		return nil
	}
	return []ui.MenuEntry{ui.Submenu("Server Settings", out...)}
}

// serverSettingsAt opens the window at the page of a name, or at the first.
func (m *Model) serverSettingsAt(u ggui.UI, guild backend.ID, at string) {
	g := m.guildNow(guild)
	pages := m.serverPages(g)
	if !g.ID.Valid() || len(pages) == 0 {
		return
	}
	head := widget.Row(
		picture(backend.MovingFace(g.IconURL), g.Name, 48, 16),
		widget.Expanded(widget.Column(
			widget.Text(g.Name).Size(16).Weight(ggui.WeightMedium).Color(strongColor).NoWrap().Ellipsis(),
			widget.Text("Server Settings").Size(14).Color(channelColor).NoWrap().Ellipsis(),
		).Gap(2).Stretch()),
	).Gap(12).Align(widget.AlignCenter)
	var last func(ggui.Action) ggui.Widget
	if g.Owned {
		last = func(shut ggui.Action) ggui.Widget {
			return ui.ButtonWith(widget.Row(
				lucide.Trash.Icon().Size(20),
				widget.Expanded(widget.Text("Delete Server").Size(16).NoWrap()),
			).Gap(8).Align(widget.AlignCenter), func(u ggui.UI) { m.deleteServerDialog(u, g, shut) }).
				Variant(rowDanger).Start().Radius(8).Pad(8).Name("Delete Server")
		}
	}
	m.settingsWindow(u, head, pages, last)
	if at != "" {
		u.Set(m.settingsAt, at)
	}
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

// pageHead is the name of a page of settings, over what it is for.
func pageHead(title, note string) ggui.Widget {
	parts := []ggui.Widget{widget.Text(title).Size(24).Weight(ggui.WeightMedium).Color(strongColor)}
	if note != "" {
		parts = append(parts, widget.Text(note).Size(14).Color(theme.MutedFg))
	}
	return widget.Column(parts...).Gap(6).Stretch()
}

// filled is a page whose body takes all the room under its name: a list
// that scrolls by itself.
func filled(title, note string, body ggui.Widget) ggui.Widget {
	return widget.Padding(widget.Row(
		widget.Spacer(),
		widget.Box(widget.Column(pageHead(title, note), widget.Expanded(body)).Gap(20).Stretch()).Width(settingsColumn),
		widget.Spacer(),
	).Stretch(), 40, 24, 24, 24)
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

// guildForm is a page of a server's settings that are saved together:
// what build shows of them, and once something differs Discord's bar to
// save it or to take it back.
func guildForm(m *Model, guild backend.ID, build func(now *ggui.StateValue[backend.GuildSettings]) ggui.Widget) ggui.Widget {
	return ggui.Component(func(ggui.Build) ggui.Widget {
		got := ggui.State(loaded[backend.GuildSettings]{loading: true}).WithEqual(func(a, b loaded[backend.GuildSettings]) bool { return false })
		was, now := ggui.State(backend.GuildSettings{}), ggui.State(backend.GuildSettings{})
		ggui.RunAction(func(ggui.UI) {
			var v backend.GuildSettings
			m.attempt(func(ctx context.Context, s backend.Session) (err error) {
				v, err = s.GuildSettings(ctx, guild)
				return err
			}, func(u ggui.UI, err error) {
				next := loaded[backend.GuildSettings]{got: v}
				if err != nil {
					next.err = err.Error()
				}
				u.Set(was, v)
				u.Set(now, v)
				u.Set(got, next)
			})
		})
		dirty := ggui.Combine(was, now, func(a, b backend.GuildSettings) bool { return a != b })
		save := func(u ggui.UI) {
			a, b := u.Peek(was), u.Peek(now)
			m.do("The settings were not saved", func(ctx context.Context, s backend.Session) error { return s.SetGuildSettings(ctx, guild, a, b) },
				func(u ggui.UI) { u.Set(was, b) })
		}
		bar := ggui.If(dirty, func() ggui.Widget {
			return widget.Padding(widget.Center(widget.Box(widget.Row(
				widget.Expanded(widget.Text("Careful \u2014 you have unsaved changes!").Weight(ggui.WeightMedium).Color(strongColor)),
				ui.Button("Reset", func(u ggui.UI) { u.Set(now, u.Peek(was)) }).Ghost().Name("Reset"),
				ui.Button("Save Changes", save).Variant(saveGreen).Name("Save Changes"),
			).Gap(8).Align(widget.AlignCenter)).Pad(10, 10, 10, 16).Radius(8).Fill(theme.Card).Border(1, theme.Border).MaxWidth(settingsColumn)), 0, 24, 16, 24)
		})
		return ggui.View(got, func(st loaded[backend.GuildSettings]) ggui.Widget {
			if note, ok := pageNote(st, "the settings"); ok {
				return note
			}
			return widget.Column(widget.Expanded(build(now)), bar).Stretch()
		})
	})
}

// saveGreen is Discord's button that saves.
var saveGreen = ui.NewVariant("save-green", func(*theme.Theme) ui.ButtonStyle {
	return ui.ButtonStyle{Fill: rgb(0x248046), Hover: rgb(0x1a6334), Label: rgb(0xffffff)}
})

// part is one of a server's settings, to bind a control to.
func part[T any](now *ggui.StateValue[backend.GuildSettings], get func(backend.GuildSettings) T, set func(*backend.GuildSettings, T)) ggui.Binding[T] {
	return ggui.Bind(
		func(r ggui.Read) T { return get(r.Get(now)) },
		func(u ggui.UI, v T) {
			s := u.Peek(now)
			set(&s, v)
			u.Set(now, s)
		},
	)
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
	return ui.Select(chosen).Options(ids).Name(name).Format(func(id backend.ID) string {
		if id.Valid() {
			if c, ok := names[id]; ok {
				return "#" + c
			}
			return "Unknown channel"
		}
		return names[0]
	})
}

// choice is something to choose with what it means under it.
type choice[T comparable] struct {
	value       T
	label, note string
}

// choices is a list to choose one of, each with what it means: Discord's
// radio rows.
func choices[T comparable](name string, chosen ggui.Binding[T], all ...choice[T]) ggui.Widget {
	return ggui.View(ggui.Derived(func(r ggui.Read) T { return r.Get(chosen) }), func(now T) ggui.Widget {
		rows := make([]ggui.Widget, len(all))
		for i, c := range all {
			var dot ggui.Widget = widget.Box(widget.EmptyBox()).Size(20, 20).Radius(10).Border(2, theme.MutedFg)
			if c.value == now {
				dot = widget.Box(widget.Center(widget.EmptyBox().Size(10, 10).Radius(5).Fill(rgb(0xffffff)))).Size(20, 20).Radius(10).Fill(blurple)
			}
			text := []ggui.Widget{widget.Text(c.label).Size(16).Weight(ggui.WeightMedium).Color(strongColor)}
			if c.note != "" {
				text = append(text, widget.Text(c.note).Size(14).Color(theme.MutedFg))
			}
			rows[i] = ui.ButtonWith(widget.Row(dot, widget.Expanded(widget.Column(text...).Gap(2).Stretch())).Gap(12).Align(widget.AlignCenter),
				func(u ggui.UI) { u.Set(chosen, c.value) }).Variant(rowQuiet).Start().Pad(10, 12).Radius(8).Name(name + ": " + c.label).Selected(c.value == now)
		}
		return widget.Box(widget.Column(rows...).Stretch()).Radius(8).Border(1, theme.Border).Pad(4)
	})
}

// profileSettings is the server as others see it: its picture, its name
// and what it says of itself.
func profileSettings(m *Model, g backend.Guild) ggui.Widget {
	return sectioned(
		widget.Column(
			pageHead("Server Profile", "Customize how your server appears in invite links and, if enabled, in Server Discovery and Announcement Channel messages"),
			overviewPage(m, g),
		).Gap(28).Stretch(),
		setting("Description", "How did your server get started? Why should people join?", descriptionField(m, g.ID)),
	)
}

// descriptionField is what a server says of itself, with the button that
// saves it.
func descriptionField(m *Model, guild backend.ID) ggui.Widget {
	return ggui.Component(func(ggui.Build) ggui.Widget {
		got := ggui.State(loaded[backend.GuildSettings]{loading: true}).WithEqual(func(a, b loaded[backend.GuildSettings]) bool { return false })
		text, saved := ggui.State(""), ggui.State("")
		ggui.RunAction(func(ggui.UI) {
			var v backend.GuildSettings
			m.attempt(func(ctx context.Context, s backend.Session) (err error) {
				v, err = s.GuildSettings(ctx, guild)
				return err
			}, func(u ggui.UI, err error) {
				next := loaded[backend.GuildSettings]{got: v}
				if err != nil {
					next.err = err.Error()
				}
				u.Set(text, v.Description)
				u.Set(saved, v.Description)
				u.Set(got, next)
			})
		})
		same := ggui.Combine(text, saved, func(a, b string) bool { return strings.TrimSpace(a) == b })
		return ggui.View(got, func(st loaded[backend.GuildSettings]) ggui.Widget {
			switch {
			case st.loading:
				return ui.Caption("Loading...")
			case st.err != "":
				return ui.Caption("The description could not be read: " + st.err)
			}
			save := func(u ggui.UI) {
				was, now := st.got, st.got
				now.Description = strings.TrimSpace(u.Peek(text))
				was.Description = u.Peek(saved)
				m.do("The description was not saved", func(ctx context.Context, s backend.Session) error { return s.SetGuildSettings(ctx, guild, was, now) },
					func(u ggui.UI) {
						u.Set(saved, now.Description)
						m.say(u, toastGood, "Description saved")
					})
			}
			return widget.Column(
				ui.TextArea(text).Name("Server description").Placeholder("Tell the world a bit about this server.").Lines(4),
				widget.Row(widget.Spacer(), ui.Button("Save", save).Name("Save server description").BindDisabled(same)),
			).Gap(8).Stretch()
		})
	})
}

// engagementPage is what keeps a server lively: what Discord writes of
// those who come, who is told of what, the idle and the widget.
func engagementPage(m *Model, guild backend.ID) ggui.Widget {
	return guildForm(m, guild, func(now *ggui.StateValue[backend.GuildSettings]) ggui.Widget {
		flag := func(get func(backend.GuildSettings) bool, set func(*backend.GuildSettings, bool)) ggui.Binding[bool] {
			return part(now, get, set)
		}
		idle := []time.Duration{time.Minute, 5 * time.Minute, 15 * time.Minute, 30 * time.Minute, time.Hour}
		return sectioned(
			widget.Column(
				pageHead("Engagement", "Manage settings that help keep your server active."),
				label("System Messages", "Configure system event messages sent to your server."),
				switchSetting("Send a random welcome message when someone joins this server.", "",
					flag(func(s backend.GuildSettings) bool { return s.Welcome }, func(s *backend.GuildSettings, v bool) { s.Welcome = v })),
				switchSetting("Prompt members to reply to welcome messages with a sticker.", "",
					flag(func(s backend.GuildSettings) bool { return s.WelcomeReplies }, func(s *backend.GuildSettings, v bool) { s.WelcomeReplies = v })),
				switchSetting("Send a message when someone boosts this server.", "",
					flag(func(s backend.GuildSettings) bool { return s.BoostNotes }, func(s *backend.GuildSettings, v bool) { s.BoostNotes = v })),
				switchSetting("Send helpful tips for server setup.", "",
					flag(func(s backend.GuildSettings) bool { return s.Tips }, func(s *backend.GuildSettings, v bool) { s.Tips = v })),
				setting("System Messages Channel", "This is the channel we send system event messages to.",
					channelSelect(m, guild, "System Messages Channel", "No System Messages",
						part(now, func(s backend.GuildSettings) backend.ID { return s.SystemChannel }, func(s *backend.GuildSettings, v backend.ID) { s.SystemChannel = v }),
						backend.KindText)),
			).Gap(24).Stretch(),
			setting("Default Notification Settings",
				"This will determine whether members who have not explicitly set their notification settings receive a notification for every message sent in this server or not.",
				choices("Default notifications",
					part(now, func(s backend.GuildSettings) bool { return s.MentionsOnly }, func(s *backend.GuildSettings, v bool) { s.MentionsOnly = v }),
					choice[bool]{false, "All Messages", ""}, choice[bool]{true, "Only @mentions", ""})),
			widget.Column(
				setting("Inactive Channel",
					"Automatically move members to this channel and mute them when they have been idle for longer than the inactive timeout. This does not affect browsers.",
					channelSelect(m, guild, "Inactive Channel", "No Inactive Channel",
						part(now, func(s backend.GuildSettings) backend.ID { return s.IdleChannel }, func(s *backend.GuildSettings, v backend.ID) { s.IdleChannel = v }),
						backend.KindVoice)),
				setting("Inactive Timeout", "",
					ui.Select(part(now, func(s backend.GuildSettings) time.Duration { return s.IdleAfter }, func(s *backend.GuildSettings, v time.Duration) { s.IdleAfter = v })).
						Options(idle).Format(span).Name("Inactive Timeout")),
			).Gap(24).Stretch(),
			widget.Column(
				switchSetting("Enable Server Widget", "Embed an HTML widget on your website to display your online members, voice channels, and invite link.",
					flag(func(s backend.GuildSettings) bool { return s.Widget }, func(s *backend.GuildSettings, v bool) { s.Widget = v })),
				setting("Invite Channel", "An invite to this channel is made for the widget, or none.",
					channelSelect(m, guild, "Widget Invite Channel", "No Invite",
						part(now, func(s backend.GuildSettings) backend.ID { return s.WidgetChannel }, func(s *backend.GuildSettings, v backend.ID) { s.WidgetChannel = v }),
						backend.KindText, backend.KindVoice, backend.KindAnnouncement)),
			).Gap(24).Stretch(),
		)
	})
}

// boostPage is what the boosts of a server give it.
func boostPage(m *Model, guild backend.ID) ggui.Widget {
	return guildForm(m, guild, func(now *ggui.StateValue[backend.GuildSettings]) ggui.Widget {
		perk := func(level int, title, note string) ggui.Widget {
			return widget.Row(
				widget.Expanded(label(title, note)),
				widget.Box(widget.Text("LVL "+strconv.Itoa(level)).Size(12).Weight(ggui.WeightBold).Color(strongColor).NoWrap()).Pad(2, 8).Radius(8).Fill(theme.Muted),
			).Gap(16).Align(widget.AlignStart)
		}
		status := ggui.View(ggui.Map(now, func(s backend.GuildSettings) [2]int { return [2]int{s.BoostLevel, s.Boosts} }), func(v [2]int) ggui.Widget {
			return widget.Box(widget.Row(
				lucide.Gem.Icon().Size(28).Color(rgb(0xff73fa)),
				widget.Column(
					widget.Text("Level "+strconv.Itoa(v[0])).Size(18).Weight(ggui.WeightSemibold).Color(strongColor),
					widget.Text(countOf(v[1], "Boost")).Size(14).Color(theme.MutedFg),
				).Gap(2),
			).Gap(14).Align(widget.AlignCenter)).Pad(16).Radius(8).Fill(theme.Card).Border(1, theme.Border)
		})
		return sectioned(
			widget.Column(
				pageHead("Boost Perks", "What the boosts of this server's members unlock for everyone in it."),
				status,
				switchSetting("Show Boost progress bar",
					"This progress bar will display in your channel list, attached to your server name (or server banner if you have one set).",
					part(now, func(s backend.GuildSettings) bool { return s.BoostBar }, func(s *backend.GuildSettings, v bool) { s.BoostBar = v })),
			).Gap(24).Stretch(),
			widget.Column(
				perk(1, "Server Invite Background", "This image will display when your server invite is viewed in a browser."),
				perk(2, "Server Banner Background", "This image will display at the top of your channels list."),
				perk(3, "Custom Invite Link", "Bring others to your server easily with your own customized invite link."),
				ui.Caption("These are set in Discord's own client once the server has the level for them."),
			).Gap(24).Stretch(),
		)
	})
}

// safetyPage is who may write in a server and whose pictures are checked.
func safetyPage(m *Model, guild backend.ID) ggui.Widget {
	return guildForm(m, guild, func(now *ggui.StateValue[backend.GuildSettings]) ggui.Widget {
		return sectioned(
			widget.Column(
				pageHead("Safety Setup", ""),
				setting("Verification Level",
					"Members of the server must meet the following criteria before they can send messages in text channels or initiate a direct message conversation.",
					choices("Verification Level",
						part(now, func(s backend.GuildSettings) int { return s.Verification }, func(s *backend.GuildSettings, v int) { s.Verification = v }),
						choice[int]{0, "None", "Unrestricted"},
						choice[int]{1, "Low", "Must have a verified email on their Discord account."},
						choice[int]{2, "Medium", "Must also be registered on Discord for longer than 5 minutes."},
						choice[int]{3, "High", "Must also be a member of this server for longer than 10 minutes."},
						choice[int]{4, "Highest", "Must have a verified phone on their Discord account."})),
			).Gap(24).Stretch(),
			setting("Sensitive content filters",
				"Choose if server members can share image-based media detected by Discord's sensitive content filters. This setting will apply to channels that are not age-restricted.",
				choices("Sensitive content filter",
					part(now, func(s backend.GuildSettings) int { return s.Filter }, func(s *backend.GuildSettings, v int) { s.Filter = v }),
					choice[int]{0, "Do not filter", "Messages will not be filtered for sensitive image-based media."},
					choice[int]{1, "Filter messages from server members without roles", "Messages from server members without a role will be filtered for sensitive image-based media."},
					choice[int]{2, "Filter messages from all members", "All messages will be filtered for sensitive image-based media."})),
		)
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
		list := fetchedPage(m, "This server has no stickers.",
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
		return filled("Stickers", "Custom stickers that anyone can use in this server. Boosts unlock more slots.",
			widget.Column(widget.Row(widget.Spacer(), upload), widget.Expanded(list)).Gap(8).Stretch())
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
		}).Size(ui.ButtonSmall).Name("Upload Sound")
		list := fetchedPage(m, "No Sounds. Get the party started by uploading a sound.",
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
		return filled("Soundboard", "Upload custom sound reactions that anyone in this server can use.",
			widget.Column(widget.Row(widget.Spacer(), upload), widget.Expanded(list)).Gap(8).Stretch())
	})
}

// membersPage lists a server's members as Discord's table of them does:
// since when, how they came, and the roles they have.
func membersPage(m *Model, g backend.Guild) ggui.Widget {
	query, asked := ggui.State(""), ggui.State("")
	cell := func(w ggui.Widget, width float64) ggui.Widget { return widget.Box(w).Width(width) }
	head := func(text string, width float64) ggui.Widget {
		return cell(widget.Text(text).Size(12).Weight(ggui.WeightSemibold).Color(theme.MutedFg).NoWrap(), width)
	}
	return refreshing(func(reload ggui.Action) ggui.Widget {
		list := ggui.View(asked, func(q string) ggui.Widget {
			now := time.Now()
			return fetchedPage(m, "No members were found.",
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
		search := widget.Box(widget.Row(
			lucide.Search.Icon().Size(16).Color(subtleColor),
			widget.Expanded(widget.TextInput(query).Lines(1).Name("Search members").Placeholder("Search by username").
				Style(ggui.TextStyle{Size: 14}).OnSubmit(func(text string) { ggui.RunAction(func(u ggui.UI) { u.Set(asked, strings.TrimSpace(text)) }) })),
		).Gap(8).Align(widget.AlignCenter)).Height(34).Pad(0, 10).Radius(8).Border(1, theme.Border).Width(250)
		tools := []ggui.Widget{widget.Expanded(widget.Text("Recent Members").Size(16).Weight(ggui.WeightMedium).Color(strongColor)), search}
		if g.May.Has(backend.MayKick) {
			tools = append(tools, ui.Button("Prune", func(u ggui.UI) { m.pruneDialog(u, g, reload) }).Variant(dangerOutline).Size(ui.ButtonSmall).Name("Prune"))
		}
		return filled("Server Members", "", widget.Column(
			widget.Row(tools...).Gap(8).Align(widget.AlignCenter),
			widget.Padding(widget.Row(
				widget.Expanded(head("NAME", 100)), head("MEMBER SINCE", 110), head("JOINED DISCORD", 110), head("JOIN METHOD", 100), head("ROLES", 170),
			).Gap(8), 0, 8),
			ui.Divider(),
			widget.Expanded(list),
		).Gap(8).Stretch())
	})
}

// dangerOutline is a small button for something not to be done lightly.
var dangerOutline = ui.NewVariant("danger-outline", func(t *theme.Theme) ui.ButtonStyle {
	return ui.ButtonStyle{Border: t.Border, Hover: t.Accent, Label: t.Destructive, HoverLabel: t.Destructive}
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
			ui.Field("Last seen", ui.Select(days).Options([]int{1, 7, 30}).Name("Last seen").OnChange(tell).
				Format(func(n int) string { return "more than " + countOf(n, "day") + " ago" })),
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

// accessPage is what members agree to before they write in a server.
func accessPage(m *Model, guild backend.ID) ggui.Widget {
	type rules struct {
		list []string
		on   bool
	}
	return refreshing(func(reload ggui.Action) ggui.Widget {
		return ggui.Component(func(ggui.Build) ggui.Widget {
			got := ggui.State(loaded[rules]{loading: true}).WithEqual(func(a, b loaded[rules]) bool { return false })
			ggui.RunAction(func(ggui.UI) {
				var v rules
				m.attempt(func(ctx context.Context, s backend.Session) (err error) {
					v.list, v.on, err = s.ServerRules(ctx, guild)
					return err
				}, func(u ggui.UI, err error) {
					next := loaded[rules]{got: v}
					if err != nil {
						next.err = err.Error()
					}
					u.Set(got, next)
				})
			})
			return ggui.View(got, func(st loaded[rules]) ggui.Widget {
				if note, ok := pageNote(st, "the rules"); ok {
					return note
				}
				text := ggui.State(strings.Join(st.got.list, "\n"))
				on := ggui.State(st.got.on)
				save := func(u ggui.UI) {
					var list []string
					for _, line := range strings.Split(u.Peek(text), "\n") {
						if line = strings.TrimSpace(line); line != "" {
							list = append(list, line)
						}
					}
					want := u.Peek(on)
					m.do("The rules were not saved", func(ctx context.Context, s backend.Session) error { return s.SetServerRules(ctx, guild, list, want) },
						func(u ggui.UI) {
							m.say(u, toastGood, "Rules saved")
							reload(u)
						})
				}
				return sectioned(
					widget.Column(
						pageHead("Access", "How can people join your server? Keep your server private, or open it up for more people to join."),
						switchSetting("Server Rules", "Members must agree to rules before they can chat or interact in the server.", on),
						setting("Rules", "One rule a line. Discord's examples: Be civil and respectful. No spam or self-promotion.",
							ui.TextArea(text).Name("Server rules").Placeholder("Enter a rule").Lines(6)),
						widget.Row(widget.Spacer(), ui.Button("Save Rules", save).Name("Save Rules")),
						ui.Caption("Rules are for a server that is a community: see Enable Community."),
					).Gap(24).Stretch(),
				)
			})
		})
	})
}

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
// and its apps.
func integrationsPage(m *Model, guild backend.ID) ggui.Widget {
	return refreshing(func(reload ggui.Action) ggui.Widget {
		hookSheet := func(u ggui.UI, w backend.Webhook) {
			title, button := "Create Webhook", "Create"
			if w.ID.Valid() {
				title, button = "Edit "+w.Name, "Save"
			}
			var chosen []string
			if w.Channel.Valid() {
				chosen = []string{w.Channel.String()}
			}
			m.present(u, sheet{
				title: title, button: button,
				fields: []backend.Field{
					{ID: "name", Label: "Name", Kind: backend.FieldText, Required: true, MaxLength: 80, Values: []string{cmpOr(w.Name, "Captain Hook")}},
					{ID: "channel", Label: "Channel", Description: "Where the webhook writes.", Kind: backend.FieldChoice, Required: true,
						Choices: m.channelChoices(guild, backend.KindText, backend.KindAnnouncement), Values: chosen},
				},
				submit: func(ctx context.Context, s backend.Session, a backend.Answers) error {
					name, channel := strings.TrimSpace(answered(a, "name")), firstID(a, "channel")
					if w.ID.Valid() {
						return s.EditWebhook(ctx, w.ID, name, channel)
					}
					return s.CreateWebhook(ctx, channel, name)
				},
				after: reload,
			})
		}
		hooks := fetchedPage(m, "This server has no webhooks.",
			func(ctx context.Context, s backend.Session) ([]backend.Webhook, error) { return s.Webhooks(ctx, guild) },
			func(w backend.Webhook, _ ggui.Action) ggui.Widget {
				line := "#" + m.channelName(w.Channel)
				if w.By.Name != "" {
					line += ", created by " + w.By.Name
				}
				buttons := []ggui.Widget{}
				if w.URL != "" {
					buttons = append(buttons, ui.Button("Copy Webhook URL", func(u ggui.UI) {
						ggui.CurrentClipboard().Write(w.URL)
						m.say(u, toastGood, "Copied. Whoever has the URL can write as the webhook.")
					}).Outline().Size(ui.ButtonSmall).Name("Copy URL of "+w.Name))
				}
				buttons = append(buttons,
					ui.Button("Edit", func(u ggui.UI) { hookSheet(u, w) }).Outline().Size(ui.ButtonSmall).Name("Edit webhook "+w.Name),
					ui.Button("Delete", func(u ggui.UI) {
						u.Present(ui.AlertDialog("Delete "+w.Name+"?", "Programs that write through it no longer can.").
							Confirm("Delete", func(ggui.UI) {
								m.do("The webhook was not deleted", func(ctx context.Context, s backend.Session) error { return s.DeleteWebhook(ctx, w.ID) }, reload)
							}).Destructive())
					}).Outline().Size(ui.ButtonSmall).Name("Delete webhook "+w.Name))
				return itemRow(picture(w.AvatarURL, w.Name, 32, 16), w.Name, line, widget.Row(buttons...).Gap(8))
			})
		apps := fetchedPage(m, "You don't have any apps yet!",
			func(ctx context.Context, s backend.Session) ([]backend.App, error) { return s.Apps(ctx, guild) },
			func(a backend.App, _ ggui.Action) ggui.Widget {
				line := "App"
				if a.By.Name != "" {
					line = "Added by " + a.By.Name
				}
				if !a.Added.IsZero() {
					line += " on " + a.Added.Local().Format("January 2, 2006")
				}
				return itemRow(picture(a.IconURL, a.Name, 32, 16), a.Name, line, ui.Button("Remove", func(u ggui.UI) {
					u.Present(ui.AlertDialog("Remove "+a.Name+"?", "The app and what it added leave the server.").
						Confirm("Remove", func(ggui.UI) {
							m.do("The app was not removed", func(ctx context.Context, s backend.Session) error { return s.RemoveApp(ctx, guild, a.ID) }, reload)
						}).Destructive())
				}).Outline().Size(ui.ButtonSmall).Name("Remove app "+a.Name))
			})
		title := func(text string, button ggui.Widget) ggui.Widget {
			return widget.Row(widget.Expanded(widget.Text(text).Size(16).Weight(ggui.WeightMedium).Color(strongColor)), button).Align(widget.AlignCenter)
		}
		return filled("Integrations", "Customize your server with integrations. Manage webhooks and apps.",
			widget.Column(
				title("Webhooks", ui.Button("New Webhook", func(u ggui.UI) { hookSheet(u, backend.Webhook{}) }).Size(ui.ButtonSmall).Name("New Webhook")),
				widget.Expanded(hooks),
				ui.Divider(),
				title("Bots and Apps", widget.EmptyBox()),
				widget.Expanded(apps),
			).Gap(12).Stretch())
	})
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
	{backend.AutoSpam, "Block Suspected Spam Content", "Monitor messages, Forum posts, and threads for potentially spammy content or activity.", false},
	{backend.AutoFlagged, "Block Commonly Flagged Words", "Flag messages that contain profanity and more.", false},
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
		does := func(r backend.AutoRule) string {
			var parts []string
			if r.Block {
				parts = append(parts, "block message")
			}
			if r.Alert.Valid() {
				parts = append(parts, "send alert")
			}
			if r.Timeout > 0 {
				parts = append(parts, "timeout member")
			}
			return strings.Join(parts, ", ")
		}
		card := func(title, note string, buttons ...ggui.Widget) ggui.Widget {
			return widget.Box(widget.Row(
				widget.Expanded(widget.Column(
					widget.Text(title).Size(16).Weight(ggui.WeightMedium).Color(strongColor).NoWrap().Ellipsis(),
					widget.Text(note).Size(13).Color(theme.MutedFg),
				).Gap(2).Stretch()),
				widget.Row(buttons...).Gap(8).Align(widget.AlignCenter),
			).Gap(12).Align(widget.AlignCenter)).Pad(14, 16).Radius(8).Fill(theme.Card).Border(1, theme.Border)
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
						cards = append(cards, card(r.Name, cmpOr(does(r), "does nothing"),
							toggle("Enable "+r.Name, on, nil),
							ui.Button("Edit", func(u ggui.UI) { m.autoRuleDialog(u, guild, r, reload) }).Outline().Size(ui.ButtonSmall).Name("Edit rule "+r.Name),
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
						cards = append(cards, card(k.title, k.note,
							ui.Button(name, func(u ggui.UI) { m.autoRuleDialog(u, guild, fresh, reload) }).Secondary().Size(ui.ButtonSmall).Name(name+" "+k.title)))
					}
				}
				return widget.Scroll(widget.Column(cards...).Gap(8).Stretch())
			})
		})
		return filled("AutoMod", "Give your mods a break while keeping your server safe! Set up filters to moderate content and automate a custom response when they're found.", list)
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
	point := func(icon *icons.Glyph, title, note string) ggui.Widget {
		return widget.Row(icon.Icon().Size(24).Color(blurple), widget.Expanded(label(title, note))).Gap(14).Align(widget.AlignStart)
	}
	return ggui.View(on, func(is bool) ggui.Widget {
		set := func(want bool, done string) ggui.Action {
			return func(ggui.UI) {
				m.do("The server was not changed", func(ctx context.Context, s backend.Session) error { return s.SetCommunity(ctx, guild, want) },
					func(u ggui.UI) { m.say(u, toastGood, done) })
			}
		}
		var act ggui.Widget = widget.Row(ui.Button("Enable Community", set(true, "This server is now a community")).Name("Enable Community server"))
		head := pageHead("Are you building a Community?",
			"Convert to a Community Server to access additional administrative tools that help you moderate and grow your server.")
		if is {
			head = pageHead("Community Overview", "This server is a Community Server.")
			act = widget.Row(ui.Button("Disable Community", func(u ggui.UI) {
				u.Present(ui.AlertDialog("Disable Community?", "The server loses its guide, its onboarding and what else is for communities only.").
					Confirm("Disable", set(false, "This server is no longer a community")).Destructive())
			}).Variant(dangerOutline).Name("Disable Community"))
		}
		return sectioned(
			widget.Column(head, act,
				ui.Caption("Enabling Community makes a channel for rules and one for Discord's updates if the server has none, asks members for a verified email, and checks the pictures of all members.")).Gap(20).Stretch(),
			widget.Column(
				point(lucide.Megaphone, "Grow your community", "Apply to be in Server Discovery so more people can find your server directly on Discord."),
				point(lucide.Sparkles, "Keep members engaged", "Access tools like Server Insights that can better help you moderate and keep your server engaged."),
				point(lucide.ListChecks, "Stay informed", "Get direct updates about new features built for communities from Discord."),
			).Gap(24).Stretch(),
		)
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
				parts := []ggui.Widget{
					pageHead("Server Template", "A server template is an easy way to share your server setup and help anyone create a server instantly."),
					widget.Text("Templates will copy channels and channel topics, roles and permissions, and default server settings. " +
						"They will not copy messages or any content, members or bots, your server icon, Boosts, or other perks.").Size(14).Color(theme.MutedFg),
					ui.Field("Template Title", ui.TextField(name).Name("Template Title").Placeholder("Who is this template for?").
						Filter(func(s string) string { return cutTo(s, 100) })),
					ui.Field("Template Description", ui.TextArea(about).Name("Template Description").Placeholder("What can people do in this server?").Lines(3)),
					widget.Row(ui.Button(button, save).Name(button).BindDisabled(held)),
				}
				if t.Code != "" {
					work := func(failed string, do func(context.Context, backend.Session) error) ggui.Action {
						return func(ggui.UI) { m.do(failed, do, reload) }
					}
					state := countOf(t.Uses, "use")
					if t.Stale {
						state += ", out of date: the server changed since"
					}
					parts = append(parts, widget.Box(widget.Column(
						label("Template Link", "Share this link with others to create a server like this one. "+state+"."),
						widget.Row(
							widget.Expanded(widget.Box(widget.Text(t.URL()).Size(14).NoWrap().Ellipsis()).Pad(8, 10).Radius(8).Fill(theme.Muted)),
							ui.Button("Copy", func(u ggui.UI) {
								ggui.CurrentClipboard().Write(t.URL())
								m.say(u, toastGood, "Link copied")
							}).Name("Copy template link"),
						).Gap(8).Align(widget.AlignCenter),
						widget.Row(
							ui.Button("Sync Template", work("The template was not synced", func(ctx context.Context, s backend.Session) error { return s.SyncTemplate(ctx, guild) })).
								Outline().Size(ui.ButtonSmall).Name("Sync Template"),
							ui.Button("Delete Template", func(u ggui.UI) {
								u.Present(ui.AlertDialog("Delete the template?", "Its link stops working.").
									Confirm("Delete", work("The template was not deleted", func(ctx context.Context, s backend.Session) error { return s.DeleteTemplate(ctx, guild) })).Destructive())
							}).Variant(dangerOutline).Size(ui.ButtonSmall).Name("Delete Template"),
						).Gap(8),
					).Gap(12).Stretch()).Pad(16).Radius(8).Fill(theme.Card).Border(1, theme.Border))
				}
				return sectioned(widget.Column(parts...).Gap(20).Stretch())
			})
		})
	})
}
