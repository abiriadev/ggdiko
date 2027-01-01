package app

import (
	"context"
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

// loadPrivacy asks Discord what the account lets others know of it: it may
// have been changed in another client.
func (m *Model) loadPrivacy(u ggui.UI) {
	if m.privacyOf != m.session {
		m.privacyOf, m.privacyBusy = m.session, false
		u.Set(m.Privacy, backend.Privacy{})
	}
	var got backend.Privacy
	m.attempt(func(ctx context.Context, s backend.Session) (err error) {
		got, err = s.Privacy(ctx)
		return err
	}, func(u ggui.UI, err error) {
		switch {
		case err != nil:
			m.complain(u, "Your privacy settings were not read", err)
		case !m.privacyBusy && u.Peek(m.Privacy).Equal(m.privacySaved):
			m.privacySaved = got
			u.Set(m.Privacy, got)
		}
	})
}

// SetPrivacy changes what the account lets others know of it. It shows at
// once, and goes back if Discord refuses.
func (m *Model) SetPrivacy(u ggui.UI, change func(*backend.Privacy)) {
	now := u.Peek(m.Privacy)
	if !now.Known {
		return
	}
	now.Hidden = slices.Clone(now.Hidden)
	change(&now)
	u.Set(m.Privacy, now)
	m.savePrivacy(u)
}

// savePrivacy sends what is not saved yet. One change waits for another:
// Discord takes a whole part of the settings at a time.
func (m *Model) savePrivacy(u ggui.UI) {
	old, now := m.privacySaved, u.Peek(m.Privacy)
	if m.privacyBusy || old.Equal(now) {
		return
	}
	m.privacyBusy = true
	m.attempt(func(ctx context.Context, s backend.Session) error { return s.SetPrivacy(ctx, old, now) }, func(u ggui.UI, err error) {
		m.privacyBusy = false
		if err != nil {
			m.complain(u, "That setting was not saved", err)
			u.Set(m.Privacy, old)
			return
		}
		m.privacySaved = now
		m.savePrivacy(u)
	})
}

// privacyField is one of those settings.
func privacyField[T any](m *Model, field func(*backend.Privacy) *T) ggui.Binding[T] {
	return ggui.Bind(
		func(r ggui.Read) T {
			p := r.Get(m.Privacy)
			return *field(&p)
		},
		func(u ggui.UI, v T) { m.SetPrivacy(u, func(p *backend.Privacy) { *field(p) = v }) },
	)
}

// privacySwitch is a switch for one of them, which waits until it is known.
func (m *Model) privacySwitch(title string, note []widget.TextSpan, on ggui.Binding[bool]) ggui.Widget {
	unknown := ggui.Map(m.Privacy, func(p backend.Privacy) bool { return !p.Known })
	text := widget.Padding(labelOf(title, noteOf(note...)), 0, 60, 0, 0)
	return widget.Box(widget.Row(widget.Expanded(text), toggle(title, on, unknown)).Gap(16).Align(widget.AlignStart)).MinHeight(32)
}

// plain is a note with nothing in it to press, and learnMore one that leads
// to a page of Discord's help.
func plain(text string) []widget.TextSpan { return []widget.TextSpan{widget.Span(text)} }

func learnMore(text, article string) []widget.TextSpan {
	return []widget.TextSpan{widget.Span(text + " "), widget.Span("Learn more").Color(linkColor).OnTap(func() {
		_ = platform.OpenURL(helpURL + "/hc/en-us/articles/" + article)
	})}
}

// noteOf is such a note.
func noteOf(note ...widget.TextSpan) ggui.Widget {
	return widget.RichText(note...).Size(14).LineHeight(18.0 / 14).Color(subtleColor)
}

// sure is the question before Discord no longer uses what it knows.
func (m *Model) sure(u ggui.UI, title, text string, act ggui.Action) {
	var shown ggui.OverlayHandle
	shown = modal{
		title: title, near: true, body: widget.Text(text).Size(16).LineHeight(1.25).Color(subtleColor),
		buttons: []*ui.ButtonWidget{
			ui.Button("Yes, I'm sure", func(ggui.UI) {
				shown.Dismiss()
				m.port.Post(act)
			}).Secondary(),
			ui.Button("No, take me back!", func(ggui.UI) { shown.Dismiss() }),
		},
	}.show(u)
}

// dataPage is what Discord does with what it knows of the account, and who
// sees its profile.
func (m *Model) dataPage() []ggui.Widget {
	// What is turned off for good is asked about first.
	asked := func(field func(*backend.Privacy) *bool, title, text string) ggui.Binding[bool] {
		now := privacyField(m, field)
		return ggui.Bind(func(r ggui.Read) bool { return r.Get(now) }, func(u ggui.UI, v bool) {
			if v {
				u.Set(now, v)
				return
			}
			m.sure(u, title, text, func(u ggui.UI) { u.Set(now, false) })
		})
	}
	return []ggui.Widget{
		section("How Discord Uses My Data",
			label("Use data to make Discord work", "Discord needs to store and process some data in order to provide you the basic Discord service, such as your messages, what servers "+
				"you\u2019re in and your Direct Messages. By using Discord, you allow Discord to provide this basic service. You can stop this by Disabling or Deleting your account."),
			m.privacySwitch("Use data to improve Discord",
				learnMore("Allow Discord to use and process my information to understand and improve Discord\u2019s services.", "360004109911"),
				asked(func(p *backend.Privacy) *bool { return &p.Improve }, "Turn off use data to improve Discord?",
					"If you turn this off, we\u2019ll stop processing new data for analytics. You will lose access to new experimental features and usage-based improvements "+
						"to features like voice chat. If you'd like to further assert your right to object to our processing of your data, email privacy@discord.com.")),
			m.privacySwitch("Use data to personalize my Discord experience",
				learnMore("Allows Discord to use information, such as who you talk to and what games you play, to personalize Discord for you.", "21865322754327"),
				asked(func(p *backend.Privacy) *bool { return &p.Personal }, "Turn off personalization?",
					"By turning this off you lose access to things like personalized recommendations and suggestions. You won\u2019t be able to recover them in the future!")),
			m.privacySwitch("Use my Discord activity to personalize Sponsored Content",
				plain("Allows Discord to personalize Sponsored Content, like Quests, using your Discord activity, such as the games you play. "+
					"If you opt out you may still see Quests, but they won\u2019t be personalized."),
				privacyField(m, func(p *backend.Privacy) *bool { return &p.Ads })),
			m.privacySwitch("Use third-party data to personalize Sponsored Content",
				learnMore("Allows Discord to personalize Sponsored Content, like Quests, using data Discord receives from advertisers and third-party data providers. "+
					"If you opt out, you may still see Quests, but they won\u2019t be personalized using data from third parties.", "22225542459415"),
				privacyField(m, func(p *backend.Privacy) *bool { return &p.PartnerAds })),
			m.privacySwitch("Use my voice in others\u2019 Clips",
				plain("Other peoples\u2019 Clips can include your voice. Your voice can also be used on their device to help Auto Clips determine the best moments to save."),
				privacyField(m, func(p *backend.Privacy) *bool { return &p.Clips })),
		),
		sectionNamed("Profile Privacy",
			noteOf(learnMore("Control who can see your profile info \u2014 like your bio and connected accounts.", "38859942749463")...),
			widget.Column(
				label("Share my full profile with", ""),
				radioNotes("Share my full profile with", ggui.Bind(
					func(r ggui.Read) backend.Audience { return r.Get(m.Privacy).Profile },
					func(u ggui.UI, to backend.Audience) {
						m.SetPrivacy(u, func(p *backend.Privacy) { p.Profile = to })
						if to == backend.AudienceFriends {
							m.shareNothing(u, true)
						}
					}),
					choice[backend.Audience]{backend.AudienceServers, "Friends & All Servers", "Your full profile is visible to friends and any server you join."},
					choice[backend.Audience]{backend.AudienceSmall, "Friends & Small Servers Only",
						"Your full profile is visible to friends and any server you join with 200 or fewer members. Everyone else sees a limited version."},
					choice[backend.Audience]{backend.AudienceFriends, "Friends Only", "Your full profile is visible to friends. Everyone else sees a limited version."}),
			).Gap(16).Stretch(),
			m.privacySwitch("Share when I update my profile", plain("Allow friends to receive a push notification when you update your profile."),
				privacyField(m, func(p *backend.Privacy) *bool { return &p.PushProfile })),
			ggui.View(ggui.Derived(m.sharedWith), func(with string) ggui.Widget {
				return m.related(pageActivity, "activity", "Control how your game and app activity is shared\u2014what's visible and who sees it."+with)
			}),
		),
	}
}

// sharing are the servers that see what the account plays.
func (m *Model) sharing(r ggui.Read) []backend.Guild {
	return seeing(r.Get(m.Guilds), r.Get(m.Privacy).Hidden)
}

func seeing(all []backend.Guild, hidden []backend.ID) []backend.Guild {
	return slices.DeleteFunc(slices.Clone(all), func(g backend.Guild) bool { return slices.Contains(hidden, g.ID) })
}

// sharedWith says which those are.
func (m *Model) sharedWith(r ggui.Read) string {
	shown := m.sharing(r)
	if !r.Get(m.Privacy).Known || len(shown) == 0 {
		return ""
	}
	out := " You're sharing activity with " + shown[0].Name
	if more := len(shown) - 1; more > 0 {
		out += " and " + countOf(more, "other server")
	}
	return out + "."
}

// shareNothing asks whether the servers the account is in are to see no
// more of what it plays, once new ones, or those who see its profile, do
// not.
func (m *Model) shareNothing(u ggui.UI, profile bool) {
	p := u.Peek(m.Privacy)
	shown := seeing(u.Peek(m.Guilds), p.Hidden)
	if len(shown) == 0 || !p.Known {
		return
	}
	bold := func(text string) widget.TextSpan { return widget.Span(text).Weight(ggui.WeightSemibold) }
	title, button := "Turn Off Activity In Your Servers?", "Turn Off"
	text := []widget.TextSpan{widget.Span("You changed your default sharing settings to "), bold("friends only"), widget.Span(". Update your servers to match?")}
	if profile {
		title, button = "Stop sharing activity too?", "Stop sharing"
		text = []widget.TextSpan{widget.Span("Your profile visibility is set to "), bold("friends only"), widget.Span(". Update your activity sharing settings to "),
			bold("friends only"), widget.Span(" too? This will turn off activity in these servers")}
	}
	names := shown[0].Name
	if len(shown) > 1 {
		names += " and others"
	}
	var faces []ggui.Widget
	for _, g := range shown[:min(2, len(shown))] {
		faces = append(faces, serverFace(g.IconURL, g.Name, 24, 8))
	}
	if more := len(shown) - 2; more > 0 {
		faces = append(faces, widget.Box(widget.Center(widget.Text("+"+grouped(more)).Size(12).Weight(ggui.WeightMedium).Color(strongColor).NoWrap())).
			Height(24).MinWidth(24).Pad(0, 4).Radius(8).Fill(theme.Bg))
	}
	var open ggui.OverlayHandle
	open = modal{
		title: title, near: true,
		body: widget.Column(
			widget.RichText(text...).Size(16).LineHeight(1.25).Color(subtleColor),
			widget.Box(widget.Row(
				widget.Expanded(widget.Column(
					widget.Text(plural(len(shown), "Server", "Servers")).Size(16).LineHeight(1.25).Weight(ggui.WeightSemibold).Color(strongColor),
					widget.RichText(widget.Span("Sharing").Color(goodColor), widget.Span(" \u00b7 "+names)).Size(14).LineHeight(18.0/14).Color(subtleColor),
				).Stretch()),
				widget.Row(faces...),
			).Gap(12).Align(widget.AlignCenter)).Pad(16).Radius(12).Fill(rowTint),
		).Gap(24).Stretch(),
		buttons: []*ui.ButtonWidget{
			ui.Button("Not Now", func(ggui.UI) { open.Dismiss() }).Secondary(),
			ui.Button(button, func(ggui.UI) {
				open.Dismiss()
				m.port.Post(func(u ggui.UI) {
					m.SetPrivacy(u, func(p *backend.Privacy) {
						p.Activity = backend.AudienceFriends
						p.Hidden = hideAll(p.Hidden, u.Peek(m.Guilds))
					})
				})
			}),
		},
	}.show(u)
}

// hideAll adds servers to those that do not see what the account plays.
func hideAll(hidden []backend.ID, all []backend.Guild) []backend.ID {
	for _, g := range all {
		if !slices.Contains(hidden, g.ID) {
			hidden = append(hidden, g.ID)
		}
	}
	return hidden
}

// activityPage is who sees what the account plays and does, and may join
// it.
func (m *Model) activityPage() []ggui.Widget {
	return []ggui.Widget{
		section("What Activity I Share",
			switchSetting("Share my activity",
				"Share activity information from games and connected apps I use, including when and how I engage.",
				optionField(m, func(o *backend.Options) *bool { return &o.Activity })),
			m.privacySwitch("Share when I come online", plain("Allow friends to receive a push notification when you come online."),
				privacyField(m, func(p *backend.Privacy) *bool { return &p.PushOnline })),
			m.privacySwitch("Share when I update my custom status", plain("Allow friends to receive a push notification when you update your custom status."),
				privacyField(m, func(p *backend.Privacy) *bool { return &p.PushStatus })),
			m.privacySwitch("Share when I start streaming",
				plain("Allow members that you interact with the most to get a notification when you start streaming in small servers."),
				privacyField(m, func(p *backend.Privacy) *bool { return &p.PushStream })),
		),
		section("Where I Share Activity",
			setting("Automatically share my activity when joining a server", "Your activity is always shared with your friends.",
				radioList("Automatically share my activity when joining a server", ggui.Bind(
					func(r ggui.Read) backend.Audience { return r.Get(m.Privacy).Activity },
					func(u ggui.UI, to backend.Audience) {
						m.SetPrivacy(u, func(p *backend.Privacy) { p.Activity = to })
						if to == backend.AudienceFriends {
							m.shareNothing(u, false)
						}
					}),
					[]backend.Audience{backend.AudienceServers, backend.AudienceSmall, backend.AudienceFriends}, func(a backend.Audience) string {
						switch a {
						case backend.AudienceSmall:
							return "Share in servers with 200 or fewer members"
						case backend.AudienceFriends:
							return "Do not share in any servers"
						}
						return "Share in all servers"
					})),
			activityServers(m),
			m.related(pageData, "shield", "Control who can see your profile info \u2014 like your bio and connected accounts."),
		),
		sectionNoted("Activity Joining", "Some games allow users to join the game you're playing when viewing your activity.",
			m.privacySwitch("Allow friends to join my game", plain("Allows friends to join without sending a request."),
				privacyField(m, func(p *backend.Privacy) *bool { return &p.JoinFriends })),
			m.privacySwitch("Allow voice channel participants to join my game",
				plain("Allow anyone in a shared voice channel to join my game without sending a request. This feature only works in non-Community enabled servers."),
				privacyField(m, func(p *backend.Privacy) *bool { return &p.JoinVoice })),
		),
	}
}

// serverOrder is how the servers are listed that may see what the account
// plays.
type serverOrder int

const (
	serversAsListed serverOrder = iota
	serversNewest
	serversOn
	serversOff
)

func (o serverOrder) String() string {
	return [...]string{"Server Order", "Newest", "Activity Sharing On", "Activity Sharing Off"}[o]
}

// inOrder puts the servers in an order.
func (o serverOrder) inOrder(all []backend.Guild, hidden []backend.ID) []backend.Guild {
	all = slices.Clone(all)
	slices.SortStableFunc(all, func(a, b backend.Guild) int {
		switch first := slices.Contains(hidden, a.ID); {
		case o == serversNewest:
			return b.Joined.Compare(a.Joined)
		case o == serversAsListed || first == slices.Contains(hidden, b.ID):
			return 0
		case first == (o == serversOff):
			return -1
		}
		return 1
	})
	return all
}

// activityServers is every server, with whether it sees what the account
// plays.
func activityServers(m *Model) ggui.Widget {
	return ggui.Component(func(ggui.Build) ggui.Widget {
		query, order := ggui.State(""), ggui.State(serversAsListed)
		entries := make([]ui.MenuEntry, 0, 4)
		for o := serversAsListed; o <= serversOff; o++ {
			entries = append(entries, ui.MenuRadio(o.String(), order, o))
		}
		sort := ui.MenuWith(widget.Row(
			widget.TextOf(ggui.Map(order, serverOrder.String)).Size(14).LineHeight(18.0/14).Weight(ggui.WeightMedium).NoWrap(),
			lucide.ChevronDown.Icon().Size(16),
		).Gap(4).Align(widget.AlignCenter), entries...).Name("Sort servers")
		sort.Trigger().Variant(tabShown).Pad(0).Radius(4)
		anyOn := ggui.Derived(func(r ggui.Read) bool { return len(m.sharing(r)) > 0 })
		all := ggui.View(anyOn, func(on bool) ggui.Widget {
			name := "Toggle All On"
			if on {
				name = "Toggle All Off"
			}
			return ui.ButtonWith(widget.Text(name).Size(14).LineHeight(18.0/14).Weight(ggui.WeightMedium).NoWrap(), func(u ggui.UI) {
				m.SetPrivacy(u, func(p *backend.Privacy) {
					if on {
						p.Hidden = hideAll(p.Hidden, u.Peek(m.Guilds))
						return
					}
					p.Hidden = nil
				})
			}).Variant(brandLink).Pad(0).Radius(4).Name(name)
		})
		type server struct {
			id         backend.ID
			name, icon string
			members    int
		}
		// The switches stay as they are laid out while one is turned, but
		// in the orders that go by them.
		listed := ggui.Derived(func(r ggui.Read) []server {
			var hidden []backend.ID
			if o := r.Get(order); o == serversOn || o == serversOff {
				hidden = r.Get(m.Privacy).Hidden
			}
			q := strings.ToLower(strings.TrimSpace(r.Get(query)))
			var out []server
			for _, g := range r.Get(order).inOrder(r.Get(m.Guilds), hidden) {
				if strings.Contains(strings.ToLower(g.Name), q) {
					out = append(out, server{g.ID, g.Name, g.IconURL, g.Members})
				}
			}
			return out
		}).WithEqual(slices.Equal[[]server])
		unknown := ggui.Map(m.Privacy, func(p backend.Privacy) bool { return !p.Known })
		rows := ggui.View(listed, func(all []server) ggui.Widget {
			rows := make([]ggui.Widget, len(all))
			for i, g := range all {
				note := ""
				if g.members > 0 {
					note = grouped(g.members) + " members"
					if g.members == 1 {
						note = "1 member"
					}
				}
				on := ggui.Bind(
					func(r ggui.Read) bool { return !slices.Contains(r.Get(m.Privacy).Hidden, g.id) },
					func(u ggui.UI, on bool) {
						m.SetPrivacy(u, func(p *backend.Privacy) {
							p.Hidden = slices.DeleteFunc(p.Hidden, func(id backend.ID) bool { return id == g.id })
							if !on {
								p.Hidden = append(p.Hidden, g.id)
							}
						})
					})
				rows[i] = widget.Row(
					serverFace(g.icon, g.name, 48, 12),
					widget.Expanded(label(g.name, note)),
					widget.Padding(toggle("Share activity with "+g.name, on, unknown), 3, 0, 0, 0),
				).Gap(16).Align(widget.AlignStart)
			}
			return widget.Column(rows...).Gap(24).Stretch()
		})
		return widget.Column(
			findField(query, "Search my servers"),
			widget.Padding(widget.Row(sort, widget.Spacer(), all).Align(widget.AlignCenter), 23, 0, 23, 0),
			rows,
		).Stretch()
	})
}

// findField is a field to find something by on a page.
func findField(query *ggui.StateValue[string], name string) ggui.Widget {
	return widget.Box(widget.Row(
		lucide.Search.Icon().Size(16).Color(theme.Fg),
		widget.Expanded(widget.TextInput(query).Lines(1).Name(name).Placeholder(name).Style(ggui.TextStyle{Size: 16})),
	).Gap(11).Align(widget.AlignCenter)).Height(40).Pad(0, 12).Radius(8).Fill(inputFill).Border(1, theme.InputBorder)
}

// radioNotes is values to choose one of, each with what it means under it.
func radioNotes[T comparable](name string, chosen ggui.Binding[T], all ...choice[T]) ggui.Widget {
	return ggui.View(ggui.Derived(func(r ggui.Read) T { return r.Get(chosen) }), func(now T) ggui.Widget {
		rows := make([]ggui.Widget, len(all))
		for i, c := range all {
			dot := widget.EmptyBox().Size(20, 20).Radius(10).Border(1, thin(0x97979f, 0x70))
			if c.value == now {
				dot = widget.Box(widget.Center(widget.EmptyBox().Size(8, 8).Radius(4).Fill(rgb(0xffffff)))).Size(20, 20).Radius(10).Fill(blurple)
			}
			text := widget.Column(
				widget.Text(c.label).Size(16).LineHeight(1.25).Weight(ggui.WeightRegular).Color(theme.Fg),
				widget.Text(c.note).Size(14).LineHeight(18.0/14).Weight(ggui.WeightRegular).Color(subtleColor),
			).Gap(4).Stretch()
			rows[i] = ui.ButtonWith(widget.Row(dot, widget.Expanded(text)).Gap(12).Align(widget.AlignStart),
				func(u ggui.UI) { u.Set(chosen, c.value) }).Variant(bareRow).Start().Pad(0).Radius(8).Name(name + ": " + c.label).Selected(c.value == now)
		}
		return widget.Column(rows...).Gap(16).Stretch()
	})
}

// choice is something to choose with what it means under it.
type choice[T comparable] struct {
	value       T
	label, note string
}

// brandLink is a text to press that does something.
var brandLink = ui.NewVariant("brand-link", func(t *theme.Theme) ui.ButtonStyle {
	return ui.ButtonStyle{Label: brandColor.In(t), HoverLabel: brandColor.In(t)}
})
