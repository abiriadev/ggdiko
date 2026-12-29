package app

import (
	"context"
	"image/color"
	"strconv"
	"strings"
	"time"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// Page is what the wide pane shows: a channel, or the friends.
type Page int

const (
	PageChat Page = iota
	PageFriends
)

// do runs work of the session's away from the UI and then calls after,
// if it went well, or says in a notice what did not. It belongs to the
// client, not to the widget that asked, which may close meanwhile.
func (m *Model) do(failed string, work func(context.Context, backend.Session) error, after ggui.Action) {
	s := m.session
	if s == nil {
		return
	}
	m.port.Post(func(u ggui.UI) {
		u.Async(struct{}{}, func(ctx context.Context, _ struct{}) (struct{}, error) {
			ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
			defer cancel()
			return struct{}{}, work(ctx, s)
		}, func(u ggui.UI, _ struct{}, err error) {
			switch {
			case m.session != s:
			case err != nil:
				ui.Toast(failed, err.Error()).Error().Show(u)
			case after != nil:
				after(u)
			}
		})
	})
}

// OpenFriends shows the friends in place of a channel.
func (m *Model) OpenFriends(u ggui.UI) {
	if m.session == nil {
		return
	}
	if u.Peek(m.Guild) != backend.Home {
		m.showGuild(u, backend.Home)
	}
	m.showChannel(u, 0)
	u.Set(m.Page, PageFriends)
}

// refreshContacts reads the account's relations again.
func (m *Model) refreshContacts(u ggui.UI) {
	if m.session == nil {
		return
	}
	u.Set(m.Contacts, m.session.Contacts())
	m.countHome(u)
}

// RelationTo is what an account is to this one.
func (m *Model) RelationTo(u ggui.UI, id backend.ID) backend.Relation {
	return relationIn(u.Peek(m.Contacts), id)
}

func relationIn(cs []backend.Contact, id backend.ID) backend.Relation {
	for _, c := range cs {
		if c.User.ID == id {
			return c.Relation
		}
	}
	return backend.RelationNone
}

// SetRelation makes an account a friend, blocks it, or with RelationNone
// ends whatever it is.
func (m *Model) SetRelation(_ ggui.UI, id backend.ID, r backend.Relation) {
	m.do("That did not work", func(ctx context.Context, s backend.Session) error {
		return s.SetRelation(ctx, id, r)
	}, nil)
}

// AddFriend asks the account called what is typed to be a friend.
func (m *Model) AddFriend(u ggui.UI) {
	name := strings.TrimPrefix(strings.TrimSpace(u.Peek(m.FriendDraft)), "@")
	if name == "" {
		return
	}
	m.do("The request was not sent", func(ctx context.Context, s backend.Session) error {
		return s.Befriend(ctx, name)
	}, func(u ggui.UI) {
		u.Set(m.FriendDraft, "")
		ui.Toast("Friend request sent", "To "+name+".").Success().Show(u)
	})
}

// MessageUser shows the direct messages with an account.
func (m *Model) MessageUser(_ ggui.UI, id backend.ID) {
	var channel backend.ID
	m.do("The conversation could not be opened", func(ctx context.Context, s backend.Session) (err error) {
		channel, err = s.OpenDM(ctx, id)
		return err
	}, func(u ggui.UI) {
		m.lastChannel[backend.Home] = channel
		u.Set(m.Page, PageChat)
		m.showGuild(u, backend.Home)
	})
}

// friendsPage lists the account's friends, requests and blocks.
func friendsPage(m *Model) ggui.Widget {
	list := func(empty string, keep func(backend.Contact) bool) ggui.Widget {
		return ggui.View(m.Contacts, func(cs []backend.Contact) ggui.Widget {
			var rows []ggui.Widget
			for _, c := range cs {
				if keep(c) {
					rows = append(rows, contactRow(m, c))
				}
			}
			if len(rows) == 0 {
				return widget.Padding(ui.Caption(empty), 16, 8)
			}
			return widget.Scroll(widget.Padding(widget.Column(rows...).Stretch(), 8, 0))
		})
	}
	is := func(r ...backend.Relation) func(backend.Contact) bool {
		return func(c backend.Contact) bool {
			for _, want := range r {
				if c.Relation == want {
					return true
				}
			}
			return false
		}
	}
	pending := ggui.Map(m.Contacts, func(cs []backend.Contact) string {
		if n := incoming(cs); n > 0 {
			return strconv.Itoa(n)
		}
		return ""
	})
	tabs := []struct {
		label, empty string
		keep         func(backend.Contact) bool
	}{
		{"Online", "None of your friends is online.", func(c backend.Contact) bool {
			return c.Relation == backend.RelationFriend && c.Status != backend.StatusOffline
		}},
		{"All", "You have no friends here yet.", is(backend.RelationFriend)},
		{"Pending", "There are no friend requests.", is(backend.RelationIncoming, backend.RelationOutgoing)},
		{"Blocked", "You have blocked nobody.", is(backend.RelationBlocked)},
	}
	entries := make([]ui.TabEntry, len(tabs))
	for i, t := range tabs {
		entries[i] = ui.Tab(t.label, nil)
		if t.label == "Pending" {
			entries[i] = entries[i].BindBadge(pending)
		}
	}
	noName := ggui.Map(m.FriendDraft, isBlank)
	return widget.Padding(widget.Column(
		widget.Row(
			widget.Expanded(ui.TextField(m.FriendDraft).Name("Username").Placeholder("Add a friend by username").
				OnSubmit(func(string) { ggui.RunAction(m.AddFriend) })),
			ui.Button("Send Friend Request", m.AddFriend).BindDisabled(noName),
		).Gap(8),
		widget.Align(ui.Tabs(m.FriendsTab, entries...).Line()).Left(),
		widget.Expanded(ggui.View(m.FriendsTab, func(i int) ggui.Widget { return list(tabs[i].empty, tabs[i].keep) })),
	).Gap(12).Stretch(), 16, 16, 0, 16)
}

func incoming(cs []backend.Contact) int {
	n := 0
	for _, c := range cs {
		if c.Relation == backend.RelationIncoming {
			n++
		}
	}
	return n
}

// contactRow is one account of the friends page, with what can be done
// about it.
func contactRow(m *Model, c backend.Contact) ggui.Widget {
	id, name := c.User.ID, c.User.Name
	line := c.Activity
	switch {
	case c.Relation == backend.RelationIncoming:
		line = "Asks to be your friend"
	case c.Relation == backend.RelationOutgoing:
		line = "Friend request sent"
	case c.Relation == backend.RelationBlocked:
		line = "Blocked"
	case line == "":
		line = statusName(c.Status)
	}
	face := picture(c.User.AvatarURL, name, 36, 18)
	if c.Relation == backend.RelationFriend {
		face = withStatus(face, c.Status, theme.Bg)
	}
	who := ui.ButtonWith(widget.Row(
		face,
		widget.Expanded(widget.Column(
			widget.Text(name).Weight(ggui.WeightMedium).NoWrap().Ellipsis(),
			widget.Text(line).Size(12).Color(theme.MutedFg).NoWrap().Ellipsis(),
		).Stretch()),
	).Gap(12).Align(widget.AlignCenter), func(u ggui.UI) { m.ShowProfile(u, c.User) }).
		Ghost().Start().Pad(6, 8).Name("Profile of " + name)
	row := []ggui.Widget{widget.Expanded(who)}
	button := func(label string, r backend.Relation) *ui.ButtonWidget {
		return ui.Button(label, func(u ggui.UI) { m.SetRelation(u, id, r) }).Outline().Size(ui.ButtonSmall).Name(label + " " + name)
	}
	switch c.Relation {
	case backend.RelationFriend:
		row = append(row,
			ui.Tooltip(ui.ButtonWith(lucide.MessageCircle.Icon().Size(16), func(u ggui.UI) { m.MessageUser(u, id) }).
				Ghost().Size(ui.ButtonIconSmall).Name("Message "+name), "Message"),
			ui.Tooltip(ui.ButtonWith(lucide.UserMinus.Icon().Size(16), func(u ggui.UI) { m.confirmUnfriend(u, c.User) }).
				Ghost().Size(ui.ButtonIconSmall).Name("Remove "+name), "Remove Friend"))
	case backend.RelationIncoming:
		row = append(row, button("Accept", backend.RelationFriend), button("Ignore", backend.RelationNone))
	case backend.RelationOutgoing:
		row = append(row, button("Cancel", backend.RelationNone))
	case backend.RelationBlocked:
		row = append(row, button("Unblock", backend.RelationNone))
	}
	return widget.Row(row...).Gap(4).Align(widget.AlignCenter)
}

func (m *Model) confirmUnfriend(u ggui.UI, who backend.User) {
	u.Present(ui.AlertDialog("Remove "+who.Name+"?", "They will no longer be your friend.").
		Confirm("Remove", func(u ggui.UI) { m.SetRelation(u, who.ID, backend.RelationNone) }).Destructive())
}

func (m *Model) confirmBlock(u ggui.UI, who backend.User) {
	u.Present(ui.AlertDialog("Block "+who.Name+"?", "They can no longer write to you, and their messages are hidden.").
		Confirm("Block", func(u ggui.UI) { m.SetRelation(u, who.ID, backend.RelationBlocked) }).Destructive())
}

func statusName(s backend.Status) string {
	switch s {
	case backend.StatusOnline:
		return "Online"
	case backend.StatusIdle:
		return "Idle"
	case backend.StatusDND:
		return "Do Not Disturb"
	}
	return "Offline"
}

// profileState is what a profile's dialog has to show. Until the profile
// arrives it is the name alone.
type profileState struct {
	loading bool
	err     string
	profile backend.Profile
}

// ShowProfile opens the profile of an account, as the shown server knows
// it.
func (m *Model) ShowProfile(u ggui.UI, who backend.User) {
	if m.session == nil {
		return
	}
	guild := u.Peek(m.Guild)
	state := ggui.State(profileState{loading: true, profile: backend.Profile{User: who}}).
		WithEqual(func(a, b profileState) bool { return false })
	note := ggui.State("")
	var dialog ggui.OverlayHandle
	dismiss := func() { dialog.Dismiss() }
	s := m.session
	load := func() { m.loadProfile(s, guild, who, state, note) }
	dialog = u.Present(ui.Dialog("", profileView(m, m.guildNow(guild), state, note, load, dismiss)).Name("Profile of " + who.Name).Width(440))
	load()
}

// loadProfile asks for a profile to show in state and note.
func (m *Model) loadProfile(s backend.Session, guild backend.ID, who backend.User, state *ggui.StateValue[profileState], note *ggui.StateValue[string]) {
	m.port.Post(func(u ggui.UI) {
		u.Async(who.ID, func(ctx context.Context, id backend.ID) (backend.Profile, error) {
			ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
			defer cancel()
			return s.Profile(ctx, guild, id)
		}, func(u ggui.UI, p backend.Profile, err error) {
			if err != nil {
				u.Set(state, profileState{err: "The rest of the profile could not be loaded.", profile: backend.Profile{User: who}})
				return
			}
			u.Set(note, p.Note)
			u.Set(state, profileState{profile: p})
		})
	})
}

func profileView(m *Model, g backend.Guild, state ggui.Source[profileState], note *ggui.StateValue[string], reload, dismiss func()) ggui.Widget {
	return ggui.View(state, func(st profileState) ggui.Widget {
		p := st.profile
		names := []ggui.Widget{
			widget.Row(widget.Text(p.User.Name).Size(20).Weight(ggui.WeightSemibold), authorTag(p.User)).Gap(8).Align(widget.AlignCenter),
		}
		handle := p.User.Username
		if p.Pronouns != "" {
			handle += "  (" + p.Pronouns + ")"
		}
		names = append(names, ui.Caption(handle))
		parts := []ggui.Widget{widget.Row(
			picture(backend.MovingFace(p.User.AvatarURL), p.User.Name, 72, 36),
			widget.Expanded(widget.Column(names...).Gap(2).Stretch()),
		).Gap(16).Align(widget.AlignCenter)}
		section := func(title string, body ggui.Widget) {
			parts = append(parts, widget.Column(ui.Caption(title), body).Gap(4).Stretch())
		}
		if p.User.ID != m.self {
			parts = append(parts, ggui.View(m.Contacts, func(cs []backend.Contact) ggui.Widget {
				var moderate ggui.Widget
				if !p.Joined.IsZero() { // a member still
					moderate = moderateButton(m, g, p, reload, dismiss)
				}
				return profileActions(m, p.User, relationIn(cs, p.User.ID), dismiss, moderate)
			}))
		} else if !p.Joined.IsZero() && g.May.Has(backend.MayRenameSelf) {
			parts = append(parts, widget.Row(ui.Button("Change Nickname", func(u ggui.UI) { m.nicknameDialog(u, g, p.User, p.Nick, reload) }).Outline()))
		}
		switch {
		case st.loading:
			parts = append(parts, widget.Row(ui.Spinner().Size(14).Name("Loading profile"), ui.Caption("Loading...")).Gap(8))
		case st.err != "":
			parts = append(parts, widget.Text(st.err).Size(13).Color(theme.Destructive))
		}
		if !p.TimedOut.IsZero() {
			parts = append(parts, widget.Text("Timed out until "+p.TimedOut.Local().Format("January 2, 15:04")+".").Size(13).Color(theme.Destructive))
		}
		if p.Bio != "" {
			section("About", messageBody(m, backend.Message{Content: p.Bio}))
		}
		if len(p.Roles) > 0 {
			chips := make([]ggui.Widget, len(p.Roles))
			for i, r := range p.Roles {
				chips[i] = roleChip(r)
			}
			section("Roles", widget.Wrap(chips...).Gap(6))
		}
		since := "On Discord since " + p.User.ID.Time().Local().Format("January 2, 2006")
		if !p.Joined.IsZero() {
			since += "\nIn this server since " + p.Joined.Local().Format("January 2, 2006")
		}
		section("Member since", widget.Text(since).Size(14))
		if p.User.ID != m.self && !st.loading && st.err == "" {
			mutual := "No servers in common"
			if n := len(p.Mutual); n > 0 {
				mutual = "In common: " + strings.Join(p.Mutual[:min(n, 5)], ", ")
				if n > 5 {
					mutual += " and " + strconv.Itoa(n-5) + " more"
				}
			}
			switch p.MutualFriends {
			case 0:
			case 1:
				mutual += "\n1 friend in common"
			default:
				mutual += "\n" + strconv.Itoa(p.MutualFriends) + " friends in common"
			}
			section("Servers and friends", widget.Text(mutual).Size(14))
			saved := p.Note
			section("Note (only you can see this)", ui.TextField(note).Name("Note").Placeholder("Add a note").
				OnCommit(func(text string) {
					if text == saved {
						return
					}
					saved = text
					m.do("The note was not saved", func(ctx context.Context, s backend.Session) error {
						return s.SetNote(ctx, p.User.ID, text)
					}, nil)
				}))
		}
		return widget.Box(widget.Scroll(widget.Column(parts...).Gap(16).Stretch())).MaxHeight(520)
	})
}

// profileActions are the buttons of a profile, by what the account is to
// this one.
func profileActions(m *Model, who backend.User, r backend.Relation, dismiss func(), moderate ggui.Widget) ggui.Widget {
	set := func(label string, to backend.Relation) ggui.Widget {
		return ui.Button(label, func(u ggui.UI) { m.SetRelation(u, who.ID, to) }).Outline()
	}
	var buttons []ggui.Widget
	if r != backend.RelationBlocked {
		buttons = append(buttons, ui.Button("Message", func(u ggui.UI) {
			dismiss()
			m.MessageUser(u, who.ID)
		}).Name("Message "+who.Name))
	}
	switch r {
	case backend.RelationNone:
		if !who.Bot {
			buttons = append(buttons, set("Add Friend", backend.RelationFriend))
		}
	case backend.RelationFriend:
		buttons = append(buttons, ui.Button("Remove Friend", func(u ggui.UI) { m.confirmUnfriend(u, who) }).Outline())
	case backend.RelationIncoming:
		buttons = append(buttons, set("Accept Request", backend.RelationFriend))
	case backend.RelationOutgoing:
		buttons = append(buttons, set("Cancel Request", backend.RelationNone))
	}
	if r == backend.RelationBlocked {
		buttons = append(buttons, set("Unblock", backend.RelationNone))
	} else {
		buttons = append(buttons, ui.Button("Block", func(u ggui.UI) { m.confirmBlock(u, who) }).Outline())
	}
	if moderate != nil {
		buttons = append(buttons, moderate)
	}
	return widget.Wrap(buttons...).Gap(8)
}

// roleDot is a role's color, or gray for none.
func roleDot(c uint32) ggui.Widget {
	var dot color.Color = theme.MutedFg
	if c != 0 {
		dot = rgb(c)
	}
	return widget.EmptyBox().Size(10, 10).Radius(5).Fill(dot)
}

func roleChip(r backend.Role) ggui.Widget {
	return widget.Box(widget.Row(
		roleDot(r.Color),
		widget.Text(r.Name).Size(13).NoWrap(),
	).Gap(6).Align(widget.AlignCenter)).Pad(2, 8).Radius(6).Fill(theme.Muted)
}

// opensProfile makes a tap on w open an account's profile.
func opensProfile(m *Model, who backend.User, w ggui.Widget) ggui.Widget {
	return widget.Pointer(w).Cursor(ggui.CursorShapePointer).OnTap(func(u ggui.UI) { m.ShowProfile(u, who) })
}

// hiddenRow stands for a message of a blocked account until the reader
// asks for it.
func hiddenRow(row func() ggui.Widget) ggui.Widget {
	shown := ggui.State(false)
	return ggui.If(shown, row).Else(func() ggui.Widget {
		return widget.Padding(widget.Row(
			ui.Caption("A message of an account you blocked."),
			ui.Button("Show", ggui.SetTo(shown, true)).Ghost().Size(ui.ButtonSmall).Name("Show blocked message"),
		).Gap(4).Align(widget.AlignCenter), 4, 16, 4, 16+messageInset)
	})
}
