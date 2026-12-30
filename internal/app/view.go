package app

import (
	"bytes"
	"context"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/icons"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// Sizes of the window's fixed parts, in logical pixels.
const (
	railWidth     = 72
	channelsWidth = 240
	membersWidth  = 232
	headerHeight  = 48
	guildIconSize = 48
	// composerMaxHeight is where the composer stops growing and scrolls.
	composerMaxHeight = 240
)

// Root is the window's content: the login screen until a session is up,
// then the client.
func Root(m *Model) ggui.Widget {
	// Connecting keeps the login screen, with its controls held, so a
	// refused token comes back to the field it was typed in.
	screen := ggui.Map(m.Phase, func(p Phase) Phase {
		if p == PhaseConnecting {
			return PhaseLogin
		}
		return p
	})
	return ggui.View(screen, func(p Phase) ggui.Widget {
		switch p {
		case PhaseStarting:
			return widget.Center(ui.Spinner().Name("Starting"))
		case PhaseLogin:
			return loginView(m)
		}
		return clientView(m)
	})
}

func loginView(m *Model) ggui.Widget {
	busy := ggui.Map(m.Phase, func(p Phase) bool { return p == PhaseConnecting })
	field := ui.TextField(m.TokenDraft).Password().Name("Token").
		Placeholder("Paste your Discord token").
		BindDisabled(busy).
		OnSubmit(func(string) { ggui.RunAction(m.SubmitToken) })
	label := ggui.Map(busy, func(b bool) string {
		if b {
			return "Signing in..."
		}
		return "Sign in"
	})
	button := ui.Button("Sign in", m.SubmitToken).BindName(label).BindDisabled(busy)
	button.Relabel("Sign in")
	form := widget.Column(
		ui.Title("ggdiko"),
		ui.Caption("Sign in with the token of your Discord account. It is kept in this system's keychain."),
		keptAccounts(m, busy),
		ui.Field("Token", field).BindError(m.LoginErr),
		widget.Row(
			widget.Spacer(),
			ggui.If(busy, func() ggui.Widget { return ui.Spinner().Size(16).Name("Signing in") }),
			button,
		).Gap(12),
	).Gap(16).Stretch()
	return widget.Center(widget.Box(ui.Card(form).Pad(24)).Width(400))
}

func clientView(m *Model) ggui.Widget {
	return widget.Row(
		guildRail(m),
		channelPane(m),
		widget.Expanded(chatPane(m)),
	).Stretch()
}

// railPill is the mark beside a rail entry: tall for the shown one, a dot
// for one with something unread.
func railPill(selected, unread ggui.Source[bool]) ggui.Widget {
	height := ggui.Combine(selected, unread, func(on, unread bool) float64 {
		switch {
		case on:
			return 32
		case unread:
			return 8
		}
		return 0
	})
	return widget.Center(widget.EmptyBox().Width(4).Radius(2).BindHeight(height).Fill(theme.Fg))
}

// railBadge puts a count of mentions on the corner of a rail entry.
func railBadge(entry ggui.Widget, mentions int) ggui.Widget {
	if mentions == 0 {
		return entry
	}
	// The ring in the rail's color sets the badge off from the icon.
	badge := widget.Box(mentionBadge(mentions)).Pad(2).Radius(11).Fill(theme.Sidebar)
	return widget.Stack(entry).Over(widget.Align(badge).Right().Bottom(), ggui.EdgeInsets{Right: -4, Bottom: -4})
}

// mentionBadge is a count of mentions, as a red pill.
func mentionBadge(n int) ggui.Widget {
	text := strconv.Itoa(n)
	if n > 99 {
		text = "99+"
	}
	// No Center here: it would take all the width it is offered.
	return widget.Box(
		widget.Text(text).Size(11).Weight(ggui.WeightBold).Color(badgeText).NoWrap(),
	).Pad(1, 5).Radius(8).Fill(badgeFill)
}

// unreadMark is what a channel's row carries at its end: its mentions, or
// a dot while it only has something unread.
func unreadMark(c backend.Channel) ggui.Widget {
	if c.Mentions > 0 {
		return mentionBadge(c.Mentions)
	}
	return widget.EmptyBox().Size(8, 8).Radius(4).Fill(theme.Fg)
}

// channelPane is the shown server's name, its channels and the account.
func channelPane(m *Model) ggui.Widget {
	guildName := ggui.Combine(m.Guilds, m.Guild, func(gs []backend.Guild, id backend.ID) string {
		if id == backend.Home {
			return "Direct Messages"
		}
		for _, g := range gs {
			if g.ID == id {
				return g.Name
			}
		}
		return ""
	})
	header := widget.Box(
		widget.Row(
			widget.Expanded(ui.HeadingOf(guildName).NoWrap().Ellipsis()),
			inviteButton(m),
			serverButton(m),
		).Gap(4).Align(widget.AlignCenter),
	).Height(headerHeight).Pad(0, 8, 0, 16)

	selected := ggui.Bind(
		func(r ggui.Read) string {
			if r.Get(m.Page) == PageFriends {
				return friendsKey
			}
			return r.Get(m.Channel).String()
		},
		func(u ggui.UI, key string) {
			if key == friendsKey {
				m.OpenFriends(u)
				return
			}
			if strings.HasPrefix(key, talkerKey) {
				m.openTalker(u, key)
				return
			}
			id, err := strconv.ParseUint(key, 10, 64)
			if err != nil {
				return
			}
			// A voice channel is joined as it is shown.
			if slices.ContainsFunc(u.Peek(m.Channels), func(c backend.Channel) bool { return c.ID == backend.ID(id) && c.Kind.Speaks() }) {
				if call := u.Peek(m.Call); call.Channel != backend.ID(id) || call.State == backend.CallNone {
					m.JoinCall(u, backend.ID(id))
				}
			}
			m.SelectChannel(u, backend.ID(id))
		},
	)
	atHome := ggui.Map(m.Guild, func(id backend.ID) bool { return id == backend.Home })
	list := ggui.View(atHome, func(home bool) ggui.Widget {
		type shown struct {
			channels []backend.Channel
			voices   int
		}
		list := ggui.Derived(func(r ggui.Read) shown { return shown{r.Get(m.Channels), r.Get(m.Voices)} }).
			WithEqual(func(a, b shown) bool { return a.voices == b.voices && slices.Equal(a.channels, b.channels) })
		return ggui.View(list, func(s shown) ggui.Widget {
			entries := channelEntries(m, s.channels)
			if home {
				entries = append([]ui.SidebarEntry{friendsEntry(m)}, entries...)
			}
			return ui.Sidebar(selected, entries...).Name("Channels").Width(channelsWidth)
		})
	})

	return widget.Box(widget.Column(
		header,
		ui.Divider(),
		widget.Expanded(list),
		ui.Divider(),
		ringCards(m),
		callBar(m),
		accountBar(m),
	).Stretch()).Width(channelsWidth).Fill(theme.Card)
}

// voiceChatWidth is how wide the messages of a voice channel are, beside
// those in it.
const voiceChatWidth = 380

// friendsKey is the friends page among the channels of the direct messages.
const friendsKey = "friends"

func friendsEntry(m *Model) ui.SidebarEntry {
	return ui.SidebarItem(friendsKey, "Friends").Leading(lucide.Users.Icon().Size(16)).
		Action(ggui.View(m.Contacts, func(cs []backend.Contact) ggui.Widget {
			if n := incoming(cs); n > 0 {
				return mentionBadge(n)
			}
			return ggui.Empty()
		}))
}

// channelEntries turns a guild's channels, sorted as the backend sorts
// them, into sidebar rows: a section for each category, a row for each
// channel.
func channelEntries(m *Model, channels []backend.Channel) []ui.SidebarEntry {
	entries := make([]ui.SidebarEntry, 0, len(channels))
	for _, c := range channels {
		if c.Kind == backend.KindCategory {
			section := ui.SidebarSection(c.Name)
			if c.CanManage {
				section = section.Action(categoryMenu(m, c))
			}
			entries = append(entries, section)
			continue
		}
		entry := ui.SidebarItem(c.ID.String(), c.Name)
		if c.Kind == backend.KindDM || c.Kind == backend.KindGroupDM {
			// A conversation is a taller row, with a face.
			face := picture(c.IconURL, c.Name, 32, 16)
			if c.Kind == backend.KindDM {
				face = withStatus(face, c.Status, theme.Card)
			}
			entry = entry.Size(ui.SidebarSizeLarge).Leading(face)
		} else if c.Kind == backend.KindThread {
			// Under its channel.
			entry = entry.Leading(widget.Padding(channelIcon(c.Kind).Size(14).Color(theme.MutedFg), 0, 0, 0, 16))
		} else {
			entry = entry.Leading(channelIcon(c.Kind).Size(16))
		}
		if !c.Kind.Opens() {
			entry = entry.Disabled(true)
		}
		switch {
		case c.Unread:
			entry = entry.Action(unreadMark(c))
		case c.Muted:
			entry = entry.Action(lucide.BellOff.Icon().Size(14).Color(theme.MutedFg))
		case c.CanManage:
			entry = entry.Action(ui.ButtonWith(lucide.Settings2.Icon().Size(14), func(u ggui.UI) { m.editChannelDialog(u, c) }).
				Ghost().Size(ui.ButtonIconExtraSmall).Name("Edit " + c.Name)).ActionOnHover()
		}
		entries = append(entries, entry)
		if c.Kind.Speaks() {
			entries = append(entries, talkerEntries(m, c)...)
		}
	}
	return entries
}

func channelIcon(k backend.ChannelKind) *icons.Widget {
	switch k {
	case backend.KindVoice, backend.KindStage:
		return lucide.Volume2.Icon()
	case backend.KindAnnouncement:
		return lucide.Megaphone.Icon()
	case backend.KindForum:
		return lucide.MessagesSquare.Icon()
	case backend.KindThread:
		return lucide.CornerDownRight.Icon()
	case backend.KindDM:
		return lucide.AtSign.Icon()
	case backend.KindGroupDM:
		return lucide.Users.Icon()
	}
	return lucide.Hash.Icon()
}

// chatPane is the shown channel: its header, its messages and the
// composer.
func chatPane(m *Model) ggui.Widget {
	friends := ggui.Map(m.Page, func(p Page) bool { return p == PageFriends })
	return ggui.If(friends, func() ggui.Widget {
		return widget.Column(
			widget.Box(widget.Row(
				lucide.Users.Icon().Size(18).Color(theme.MutedFg), ui.Heading("Friends"),
			).Gap(8).Align(widget.AlignCenter)).Height(headerHeight).Pad(0, 16),
			ui.Divider(),
			widget.Expanded(friendsPage(m)),
		).Stretch()
	}).Else(func() ggui.Widget { return channelPage(m) })
}

func channelPage(m *Model) ggui.Widget {
	name := ggui.Map(m.Current, func(c backend.Channel) string { return c.Name })
	topic := ggui.Map(m.Current, func(c backend.Channel) string {
		if c.Kind == backend.KindThread {
			return "Thread in #" + m.channelName(c.ParentID)
		}
		return c.Topic
	})
	forum := ggui.Map(m.Current, func(c backend.Channel) backend.Channel {
		if c.Kind != backend.KindForum {
			return backend.Channel{}
		}
		return backend.Channel{ID: c.ID, Name: c.Name, Topic: c.Topic, Kind: c.Kind}
	})
	kind := ggui.Map(m.Current, func(c backend.Channel) backend.ChannelKind { return c.Kind })
	header := widget.Box(widget.Row(
		ggui.View(kind, func(k backend.ChannelKind) ggui.Widget { return channelIcon(k).Size(18).Color(theme.MutedFg) }),
		widget.Box(ui.HeadingOf(name).NoWrap().Ellipsis()).MaxWidth(360),
		widget.Expanded(ui.CaptionOf(topic).NoWrap().Ellipsis()),
		connBadge(m),
		callButton(m),
		threadsButton(m),
		muteButton(m),
		editChannelButton(m),
		ggui.View(forum, func(f backend.Channel) ggui.Widget {
			if f.ID.Valid() {
				return ggui.Empty()
			}
			return pinsButton(m)
		}),
		searchButton(m),
		ui.Tooltip(
			ui.ButtonWith(lucide.Users.Icon().Size(18), func(u ggui.UI) { u.Toggle(m.ShowMembers) }).
				Ghost().Size(ui.ButtonIconSmall).Name("Members").BindSelected(m.ShowMembers),
			"Members",
		),
	).Gap(8).Align(widget.AlignCenter)).Height(headerHeight).Pad(0, 16)

	hasChannel := ggui.Map(m.Channel, backend.ID.Valid)
	body := ggui.If(hasChannel, func() ggui.Widget {
		return ggui.View(forum, func(f backend.Channel) ggui.Widget {
			if f.ID.Valid() {
				return forumPage(m, f)
			}
			chat := widget.Column(
				widget.Expanded(messageList(m)),
				composer(m),
			).Stretch()
			// A voice channel has its talk in the middle, and what is
			// written beside it.
			return ggui.View(kind, func(k backend.ChannelKind) ggui.Widget {
				if !k.Speaks() {
					// The screens shared in the call of a direct message
					// show over what is written there.
					return widget.Column(callScreens(m), widget.Expanded(chat)).Stretch()
				}
				return widget.Row(
					widget.Expanded(voiceStage(m)),
					widget.Box(chat).Width(voiceChatWidth),
				).Stretch()
			})
		})
	}).Else(func() ggui.Widget {
		return ui.EmptyState("Nothing to show", "There is no conversation here you can read.")
	})

	// The search takes the member list's place while it is open.
	searching := ggui.Combine(m.ShowSearch, hasChannel, func(show, has bool) bool { return show && has })
	// A voice channel shows those in it, not all who could come.
	showMembers := ggui.Derived(func(r ggui.Read) bool {
		return r.Get(m.ShowMembers) && r.Get(hasChannel) && !r.Get(searching) && !r.Get(kind).Speaks()
	})
	return widget.Column(
		header,
		ui.Divider(),
		widget.Expanded(widget.Row(
			widget.Expanded(body),
			ggui.If(searching, func() ggui.Widget { return searchPane(m) }),
			ggui.If(showMembers, func() ggui.Widget { return membersPane(m) }),
		).Stretch()),
	).Stretch()
}

// membersPane lists who can see the shown channel, under the headings
// Discord groups them by.
func membersPane(m *Model) ggui.Widget {
	list := ggui.View(m.Members, func(l backend.MemberList) ggui.Widget {
		if len(l.Rows) == 0 {
			return widget.Padding(ui.Caption("No members to show yet."), 16)
		}
		rows := make([]ggui.Widget, len(l.Rows))
		for i, row := range l.Rows {
			if row.Section != "" {
				rows[i] = widget.Padding(
					ui.Caption(row.Section+" - "+strconv.Itoa(row.Count)).NoWrap().Ellipsis(), 16, 8, 4, 8)
				continue
			}
			rows[i] = memberRow(m, row.Member)
		}
		return widget.Scroll(widget.Padding(widget.Column(rows...).Stretch(), 0, 8, 12, 8))
	})
	return widget.Row(
		ui.Divider().Vertical(),
		widget.Box(list).Width(membersWidth).Fill(theme.Card),
	).Stretch()
}

func memberRow(m *Model, mem backend.Member) ggui.Widget {
	name := widget.Text(mem.User.Name).NoWrap().Ellipsis()
	switch {
	case mem.Status == backend.StatusOffline:
		name = name.Color(theme.MutedFg)
	case mem.Color != 0:
		name = name.Color(rgb(mem.Color))
	}
	text := []ggui.Widget{name}
	if mem.Activity != "" {
		text = append(text, widget.Text(mem.Activity).Size(12).Color(theme.MutedFg).NoWrap().Ellipsis())
	}
	return ui.ButtonWith(widget.Row(
		withStatus(picture(mem.User.AvatarURL, mem.User.Name, 32, 16), mem.Status, theme.Card),
		widget.Expanded(widget.Column(text...).Stretch()),
	).Gap(10).Align(widget.AlignCenter), func(u ggui.UI) { m.ShowProfile(u, mem.User) }).
		Ghost().Start().Pad(4, 8).Name("Profile of " + mem.User.Name)
}

// withStatus puts a status dot on the corner of an account's picture,
// ringed in the color of what is behind it.
func withStatus(pic ggui.Widget, s backend.Status, behind color.Color) ggui.Widget {
	dot := widget.Box(widget.EmptyBox().Size(8, 8).Radius(4).Fill(statusColor(s))).Pad(2).Radius(6).Fill(behind)
	return widget.Stack(pic).Over(widget.Align(dot).Right().Bottom(), ggui.EdgeInsets{Right: -2, Bottom: -2})
}

func statusColor(s backend.Status) color.Color {
	switch s {
	case backend.StatusOnline:
		return statusOnline
	case backend.StatusIdle:
		return statusIdle
	case backend.StatusDND:
		return statusDND
	}
	return statusOffline
}

// connBadge says so when the session is not connected.
func connBadge(m *Model) ggui.Widget {
	down := ggui.Map(m.Conn, func(s backend.ConnState) bool { return s != backend.Connected })
	return ggui.If(down, func() ggui.Widget { return ui.Badge("Reconnecting...") })
}

func composer(m *Model) ggui.Widget {
	return ggui.Component(func(b ggui.Build) ggui.Widget {
		// Typing in the composer is told to the channel.
		b.Watch(m.Draft, func(u ggui.UI, _ string) ggui.Cleanup {
			m.NoteTyping(u)
			return nil
		})
		return composerView(m)
	})
}

func composerView(m *Model) ggui.Widget {
	// The field is built again for each channel, which names it in its
	// placeholder; its key hands the focus on to the new one.
	//
	// It is a bare editor in a box of our own, not a ui.TextField, which
	// as a multiline field is never less than four lines tall: a composer
	// is one line that grows with what is typed.
	title := ggui.Map(m.Current, backend.Channel.Title)
	field := ggui.View(title, func(title string) ggui.Widget {
		// It has the keys as soon as its channel opens, to write or paste
		// into.
		return widget.AutoFocus(widget.TextInput(m.Draft).Lines(1).Name("Message").Key("composer").
			Placeholder("Message " + title).
			OnPasteImage(func(png []byte) bool {
				ggui.RunAction(func(u ggui.UI) { m.PasteImage(u, png) })
				return true
			}).
			OnKey(func(ev ggui.KeyEvent) bool {
				// Enter sends; with Shift it breaks the line, as the
				// editor does on its own.
				if ev.Kind != ggui.KeyPress {
					return false
				}
				// Copied files are attached, where the editor would paste
				// their names or nothing.
				if ev.Key == ggui.KeyV && ev.Mods.Cmd() {
					taken := false
					ggui.RunAction(func(u ggui.UI) { taken = m.PasteFiles(u) })
					if taken {
						return true
					}
				}
				// While completions are offered the keys choose among
				// them.
				if ev.Key == ggui.KeyArrowUp || ev.Key == ggui.KeyArrowDown || ev.Key == ggui.KeyTab ||
					ev.Key == ggui.KeyEnter || ev.Key == ggui.KeyNumpadEnter || ev.Key == ggui.KeyEscape {
					taken := false
					ggui.RunAction(func(u ggui.UI) {
						switch ev.Key {
						case ggui.KeyArrowUp:
							taken = m.MoveSuggestion(u, -1)
						case ggui.KeyArrowDown:
							taken = m.MoveSuggestion(u, 1)
						case ggui.KeyEscape:
							taken = m.DismissSuggestions(u)
						default:
							taken = m.AcceptSuggestion(u, u.Peek(m.SuggestAt))
						}
					})
					if taken {
						return true
					}
				}
				switch ev.Key {
				case ggui.KeyEscape:
					// Escape gives up a reply or an edit.
					taken := false
					ggui.RunAction(func(u ggui.UI) {
						if taken = m.Composing(u); taken {
							m.CancelCompose(u)
						}
					})
					return taken
				case ggui.KeyArrowUp:
					// Up in an empty composer edits the last message sent.
					taken := false
					ggui.RunAction(func(u ggui.UI) {
						if u.Peek(m.Draft) == "" && !m.Composing(u) {
							taken = m.EditLast(u)
						}
					})
					return taken
				case ggui.KeyEnter, ggui.KeyNumpadEnter:
					if ev.Mods.Shift {
						return false
					}
					ggui.RunAction(m.Send)
					return true
				}
				return false
			}))
	})
	empty := ggui.Derived(func(r ggui.Read) bool { return isBlank(r.Get(m.Draft)) && len(r.Get(m.Pending)) == 0 })
	// An edit changes the text alone.
	editing := ggui.Map(m.Editing, func(msg backend.Message) bool { return msg.ID.Valid() })
	failed := ggui.Map(m.SendErr, func(s string) bool { return s != "" })
	box := widget.Box(widget.Column(pendingView(m), widget.Row(
		ui.Tooltip(ui.ButtonWith(lucide.Paperclip.Icon().Size(16), m.ChooseFiles).Ghost().Size(ui.ButtonIconSmall).
			Name("Attach files").BindDisabled(editing), "Attach files"),
		widget.Expanded(widget.Box(field).Pad(6, 0).MaxHeight(composerMaxHeight)),
		pickerButton(m, lucide.ImagePlay.Icon().Size(16), "GIFs", nil, gifPicker, m.SendGIF).BindDisabled(editing),
		pickerButton(m, lucide.Sticker.Icon().Size(16), "Stickers", nil, stickerPicker, m.SendSticker).BindDisabled(editing),
		pickerButton(m, lucide.FaceSlightlySmiling.Icon().Size(16), "Emoji", nil, emojiPicker, m.InsertEmoji),
		ui.ButtonWith(lucide.SendHorizontal.Icon().Size(16), m.Send).Ghost().Name("Send").BindDisabled(empty),
	).Gap(8).Align(widget.AlignEnd)).Stretch()).Pad(6, 6, 6, 8).Radius(10).Fill(theme.Muted)
	return widget.Padding(widget.Column(
		ggui.If(failed, func() ggui.Widget {
			return widget.TextOf(m.SendErr).Color(theme.Destructive).Size(13)
		}),
		suggestionsView(m),
		composeBar(m),
		box,
		// The line is always there, so the composer does not jump when
		// someone starts typing.
		widget.Box(
			widget.Align(widget.TextOf(ggui.Map(m.Typing, typingLine)).Size(12).Color(theme.MutedFg).NoWrap().Ellipsis()).Left(),
		).Height(16).Pad(0, 4),
	).Gap(4).Stretch(), 0, 16, 4, 16)
}

// composeBar says what the draft is, above the composer, while it is an
// answer or an edit, with a button to make it a plain message again.
func composeBar(m *Model) ggui.Widget {
	type state struct {
		editing bool
		name    string // who is answered
	}
	what := ggui.Combine(m.Replying, m.Editing, func(reply, edit backend.Message) state {
		return state{editing: edit.ID.Valid(), name: reply.Author.Name}
	})
	return ggui.View(what, func(s state) ggui.Widget {
		var label ggui.Widget
		var cancel string
		switch {
		case s.editing:
			label, cancel = widget.RichText(
				widget.Span("Editing message").Weight(ggui.WeightMedium),
				widget.Span("  Escape to cancel, Enter to save").Color(theme.MutedFg),
			).Size(13), "Cancel edit"
		case s.name != "":
			label, cancel = widget.RichText(
				widget.Span("Replying to ").Color(theme.MutedFg),
				widget.Span(s.name).Weight(ggui.WeightMedium),
			).Size(13), "Cancel reply"
		default:
			return ggui.Empty()
		}
		return widget.Box(widget.Row(
			widget.Expanded(label),
			ui.ButtonWith(lucide.X.Icon().Size(14), m.CancelCompose).Ghost().Size(ui.ButtonIconExtraSmall).Name(cancel),
		).Gap(8).Align(widget.AlignCenter)).Pad(4, 6, 4, 14).Radius(8).Fill(theme.Card).Border(1, theme.Border)
	})
}

// pendingView lists the files the next message carries, each with a
// button that takes it off.
func pendingView(m *Model) ggui.Widget {
	return ggui.View(m.Pending, func(files []backend.Upload) ggui.Widget {
		if len(files) == 0 {
			return ggui.Empty()
		}
		chips := make([]ggui.Widget, len(files))
		for i, f := range files {
			chips[i] = widget.Box(widget.Row(
				pendingIcon(f),
				widget.Box(widget.Text(f.Name).Size(13).NoWrap().Ellipsis()).MaxWidth(200),
				ui.Caption(byteSize(int64(len(f.Data)))).NoWrap(),
				ui.ButtonWith(lucide.X.Icon().Size(14), func(u ggui.UI) { m.Detach(u, i) }).
					Ghost().Size(ui.ButtonIconSmall).Name("Remove "+f.Name),
			).Gap(6).Align(widget.AlignCenter)).Pad(2, 2, 2, 8).Radius(8).Fill(theme.Bg).Border(1, theme.Border)
		}
		return widget.Padding(widget.Wrap(chips...).Gap(6), 2, 0, 6, 0)
	})
}

// pendingIcon is a small copy of a picture to be sent, or the sign of a
// file.
func pendingIcon(f backend.Upload) ggui.Widget {
	icon := fileIcon(backend.Attachment{Name: f.Name}).Size(16).Color(theme.MutedFg)
	switch strings.ToLower(filepath.Ext(f.Name)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp":
	default:
		return icon
	}
	// The cache knows a picture by its address: these have none but what
	// they are.
	src := fmt.Sprintf("pending:%s:%d:%08x", f.Name, len(f.Data), crc32.ChecksumIEEE(f.Data))
	return widget.Box(widget.AsyncImage(src).Loader(func(context.Context, string) (image.Image, error) {
		img, _, err := image.Decode(bytes.NewReader(f.Data))
		return img, err
	}).MaxSize(96).Size(28, 28).Fit(ggui.FitCover).Alt(f.Name).Placeholder(widget.Center(icon)).Fallback(widget.Center(icon))).
		Size(28, 28).Radius(4).Clip()
}

func isBlank(s string) bool {
	for _, r := range s {
		if r != ' ' && r != '\n' && r != '\t' && r != '\r' {
			return false
		}
	}
	return true
}
