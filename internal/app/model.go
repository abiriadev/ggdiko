// Package app is the client's window: a model of signals the views bind
// to, and the views. It reaches Discord only through package backend.
package app

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/ggstaxx/ggwd"
	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/platform"
	"github.com/ironpark/ggui/ui/chat"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/emoji"
)

// Phase is which screen the window shows.
type Phase int

const (
	// PhaseStarting is before the stored token has been looked for.
	PhaseStarting Phase = iota
	PhaseLogin
	PhaseConnecting
	PhaseReady
)

// pageSize is how many messages one request for history asks for.
const pageSize = 50

// connectTimeout is how long signing in may take.
const connectTimeout = 45 * time.Second

// TokenStore keeps the token between runs. *keychain.Scoped, which
// ggui.CurrentAppKeychain returns, is one. Its calls may block.
type TokenStore interface {
	Get(ctx context.Context, key string) (string, error)
	Set(ctx context.Context, key, value string) error
	Delete(ctx context.Context, key string) error
}

// History is how the shown channel's log is doing.
type History struct {
	// Loading is true while a page is on its way.
	Loading bool
	// AtStart is true once the channel's first message is loaded.
	AtStart bool
	// Err is why the last page failed, if it did.
	Err string
}

// channelLog is what is loaded of one channel.
type channelLog struct {
	msgs []backend.Message // oldest first
	hist History
	// loaded is true once the latest page has arrived.
	loaded bool
	// want is the message a jump is loading history for, if any, wantFrom
	// the one that told of it, and wantPages how many more pages it may ask
	// for.
	want, wantFrom backend.ID
	wantPages      int
}

// Model is the state of the window. Everything in it belongs to the UI
// goroutine: workers hand results back through Async and the port.
type Model struct {
	connect backend.Connector
	vault   *vault
	port    ggui.Port
	// toasts are what is said for a moment, the one shown first.
	toasts []toast
	// Now is the clock message times are read against.
	Now func() time.Time

	Phase      *ggui.StateValue[Phase]
	TokenDraft *ggui.StateValue[string]
	LoginErr   *ggui.StateValue[string]

	// The user's choices about the client itself.
	ThemeMode *ggui.StateValue[ThemeChoice]
	TextScale *ggui.StateValue[float64]
	// Shape is how the client is laid out; shape is the one it was last
	// built with, for what builds its parts to read.
	Shape *ggui.StateValue[Shape]
	shape Shape
	// Notify is whether to tell of new messages with notifications, and
	// NotifySound whether they make a sound.
	Notify      *ggui.StateValue[bool]
	NotifySound *ggui.StateValue[bool]
	// ShareSound is whether a shared screen goes with what the computer
	// plays.
	ShareSound *ggui.StateValue[bool]
	// Badge is whether the count of what waits shows on the program's icon.
	Badge *ggui.StateValue[bool]
	// Sound is how a call sounds: its devices and their loudness.
	Sound *ggui.StateValue[SoundPrefs]
	// Privacy is what the account lets Discord and others know of it, once
	// its settings were opened.
	Privacy *ggui.StateValue[backend.Privacy]
	// Favorites are the GIFs the account keeps, once they were read.
	Favorites *ggui.StateValue[favoriteGIFs]
	// Kept are the emoji and stickers the account keeps, once they were
	// read, and keptOnWay and keptEver count the changes to them as
	// keeping and keeps do those to the GIFs.
	Kept                *ggui.StateValue[keptExpressions]
	keptOnWay, keptEver int
	// pointed is the emoji or the sticker of a message that the pointer is
	// over, for the message's menu.
	pointed pointedAt
	// keeping counts the changes to them that are on their way, and keeps
	// those that are done. readAgain is whether to read them anew after that.
	keeping, keeps int
	readAgain      bool
	// Options are the choices Discord keeps for the account.
	Options *ggui.StateValue[backend.Options]
	// Focused is whether the window has the keyboard focus.
	Focused *ggui.StateValue[bool]

	// Accounts are the ones whose tokens are kept, the last used first.
	Accounts *ggui.StateValue[[]Account]
	Me       *ggui.StateValue[backend.User]
	Self     *ggui.StateValue[backend.Self]
	Conn     *ggui.StateValue[backend.ConnState]
	// Lost is whether the connection has been gone for so long that the
	// loading screen covers the client.
	Lost   *ggui.StateValue[bool]
	losses int
	// Returning is whether the account being signed in to is one whose token
	// was kept, so that there is nothing to ask.
	Returning *ggui.StateValue[bool]
	Guilds    *ggui.StateValue[[]backend.Guild]
	Guild     *ggui.StateValue[backend.ID]
	// OpenFolders are the folders of servers that are open.
	OpenFolders *ggui.StateValue[[]int64]
	// Requests are the direct messages that are only asked for.
	Requests *ggui.StateValue[[]backend.Channel]
	// HomeUnread counts the unread messages of the direct messages.
	HomeUnread *ggui.StateValue[int]
	Channels   *ggui.StateValue[[]backend.Channel]
	Channel    *ggui.StateValue[backend.ID]
	Messages   *ggui.StateValue[[]backend.Message]
	History    *ggui.StateValue[History]
	Draft      *ggui.StateValue[string]
	SendErr    *ggui.StateValue[string]
	// Call is the voice channel or call the account is in, Rings the
	// calls that ask for it, and Voices counts the changes of who is in
	// the voice channels of the shown server.
	Call   *ggui.StateValue[backend.Call]
	Rings  *ggui.StateValue[[]backend.Ring]
	Voices *ggui.StateValue[int]
	// Voiced is what goes on in the voice channels of the servers, of
	// those where something does.
	Voiced *ggui.StateValue[map[backend.ID]backend.Voiced]
	// transcript is the shown channel's list of messages.
	transcript *chat.MessageScrollerWidget
	// callSince is when the account came into its call.
	callSince *ggui.StateValue[time.Time]
	// Members is the shown channel's member list, and ShowMembers
	// whether its pane is open.
	Members     *ggui.StateValue[backend.MemberList]
	ShowMembers *ggui.StateValue[bool]
	// SideWidth is how wide the servers and the channels are together.
	SideWidth *ggui.StateValue[float64]
	// Offers completes the word being typed in the composer, and
	// EditOffers the one in the message being edited.
	Offers, EditOffers *Offers
	// Commands are the slash commands of the shown channel.
	Commands *ggui.StateValue[commandList]
	// command is the one that was picked for the draft: several bots may
	// have one of the same name.
	command backend.Command
	// Pending are the files the next message carries.
	Pending *ggui.StateValue[[]backend.Upload]
	// SendAt, when not zero, is when the next message is to be sent: it
	// is scheduled then, not sent now.
	SendAt *ggui.StateValue[time.Time]
	// window is how large the client is, for what opens over it.
	window *ggui.StateValue[ggui.Size]
	// settingsAt is the page the window of settings that was opened last
	// shows.
	settingsAt *ggui.StateValue[string]
	// shutSettings closes that window, where it is the whole window.
	shutSettings ggui.Action
	// leaving is what asks before changes in a whole window of settings
	// are left, while one is open.
	leaving *leaving
	// profileAt is whose profile the profile editor changes: the one
	// everywhere, or a server's.
	profileAt *ggui.StateValue[backend.ID]
	// VoiceChat is whether a voice channel shows what is written in it
	// beside the talk.
	VoiceChat *ggui.StateValue[bool]
	// VoiceNews counts what was written there while it was hidden, and
	// CallNews are the latest of that, which show beside the call, but in
	// the channels of NoNews. newsAt is when they go, and newsHeld
	// whether the pointer keeps them.
	VoiceNews *ggui.StateValue[int]
	CallNews  *ggui.StateValue[[]backend.Message]
	NoNews    *ggui.StateValue[map[backend.ID]bool]
	newsAt    time.Time
	newsHeld  bool
	// StageFocus is the tile of the call that is large, if any, StageRow
	// whether the others show under it, and ShowSilent whether those who
	// share nothing have a tile beside those who do.
	StageFocus *ggui.StateValue[tileOf]
	// FloatAt is where a screen floats while the page of its call does
	// not show, and ChatWide how wide what is written beside a call is.
	FloatAt              *ggui.StateValue[floatPlace]
	ChatWide             *ggui.StateValue[float64]
	StageRow, ShowSilent *ggui.StateValue[bool]
	// CallFull is whether the call has the whole screen, on fullCall.
	CallFull *ggui.StateValue[bool]
	fullCall ggui.OverlayHandle
	// shareAsked is whether the account is being asked what to share.
	shareAsked atomic.Bool
	// watchAsked is whose screen is on its way, and spoke when those in
	// the call spoke last.
	watchAsked *ggui.StateValue[backend.ID]
	spoke      map[backend.ID]time.Time
	// Heard is how others are heard, where that was changed.
	Heard *ggui.StateValue[map[heardKey]Heard]
	// chanHeld is the channel being dragged along the list, chanOver the
	// row it is over, and listed what is in the list but for threads.
	chanHeld *ggui.StateValue[channelDrag]
	chanOver *ggui.StateValue[backend.ID]
	listed   func(ggui.UI) []backend.Channel
	// accepted maps the completions put into drafts to Discord's tokens.
	accepted map[string]string
	// Typing names who is typing in the shown channel, the earliest
	// first.
	Typing *ggui.StateValue[[]string]
	// Replying is the message the draft answers, and Editing the one it
	// rewrites; either has a zero ID when there is none, and at most one
	// has not.
	Replying *ggui.StateValue[backend.Message]
	// ReplyPing is whether whoever is answered is told, and EditDraft the
	// new text of the message being edited.
	ReplyPing *ggui.StateValue[bool]
	mayPing   bool // whether that can be chosen
	EditDraft *ggui.StateValue[string]
	Editing   *ggui.StateValue[backend.Message]

	// Jumped is the latest jump to a message, and Marked the message it
	// marks, for a moment.
	Jumped *ggui.StateValue[jump]
	Marked *ggui.StateValue[backend.ID]
	flash  *flash
	// OnMessage is the message the keys are at, or zero.
	OnMessage *ggui.StateValue[backend.ID]

	// ShowSearch is whether the search pane is open, SearchDraft what is
	// typed in its field, and Search what it found.
	ShowSearch *ggui.StateValue[bool]
	// ThreadsOpen is whether the list of the shown channel's threads is
	// open.
	ThreadsOpen *ggui.StateValue[bool]
	// HideMuted are the servers whose muted channels are not listed.
	HideMuted *ggui.StateValue[map[backend.ID]bool]
	// VoiceOpen are the servers whose voice channels are listed though
	// they are not followed, and LiveHidden the events whose notice was
	// put away.
	VoiceOpen  *ggui.StateValue[map[backend.ID]bool]
	LiveHidden *ggui.StateValue[[]uint64]
	// ChoseChannels is whether the note over the channels to choose from
	// was put away.
	ChoseChannels *ggui.StateValue[bool]
	// OrderTold is whether it is not to be said again that channels are
	// moved only where all are shown.
	OrderTold *ggui.StateValue[bool]
	// serverMenuOpen is whether the menu of the shown server is open.
	serverMenuOpen *ggui.StateValue[bool]
	// SkinTone is the tone the emoji that come in some are put in, from 1
	// to 5, or 0, and EmojiUses how often each emoji was.
	SkinTone  *ggui.StateValue[int]
	EmojiUses *ggui.StateValue[map[string]int]
	// Trusted are the sites whose links are followed without asking.
	Trusted *ggui.StateValue[[]string]
	// WebTold are the channels where the word on the web was put away.
	WebTold *ggui.StateValue[[]uint64]
	// Folded are the categories whose channels are put away.
	Folded *ggui.StateValue[map[backend.ID]bool]
	// SearchHints is whether what the search field offers is open.
	SearchHints *ggui.StateValue[bool]
	// hintAt is which of what it offers is chosen, or less than zero, and
	// searched what was looked for in each server.
	hintAt   *ggui.StateValue[int]
	searched map[backend.ID][]string
	// searchPlace is the server, or the direct message, that the search is
	// of, and searchesLeft what was open in the others.
	searchPlace  backend.ID
	searchesLeft map[backend.ID]searchLeft
	SearchDraft  *ggui.StateValue[string]
	Search       *ggui.StateValue[Search]
	// searches numbers the searches, to tell the latest.
	searches int
	// visited are the channels shown before, the latest first.
	// forums are the forums that were shown, each as it was left.
	forums  map[backend.ID]*forumPart
	visited []switchPlace
	// switcher closes the quick switcher while it is open.
	switcher func()
	// heldUnread is the channel that was marked unread by hand, which
	// being shown does not mark read.
	heldUnread backend.ID
	// behind is whether the end of the shown channel is not in view: it is
	// read once it is. places are where channels that were left elsewhere
	// than at their end were scrolled to.
	behind bool
	places map[backend.ID]chat.TranscriptPosition
	// toPresent scrolls the shown messages to the latest.
	toPresent func()
	// composer focuses the message field: when a channel opens, and when
	// something is typed elsewhere in the client.
	composer ggui.FocusRef
	// sounds are those of the files in the shown channel, and VoiceSpeed is
	// how fast voice messages are played.
	sounds     map[backend.ID]*tune
	VoiceSpeed *ggui.StateValue[float64]
	// films are the videos of the shown channel, and unplayable those that
	// only the browser can play, by their addresses.
	films      map[filmKey]*film
	unplayable map[string]bool
	// messagesAt focuses the list of messages, and byKeys is whether the
	// keys got to it, which has Up go there from an empty message field.
	messagesAt ggui.FocusRef
	byKeys     bool
	// width is how wide the window was laid out, or 0 before that.
	width float64
	// searchAt focuses the search field of the header.
	searchAt ggui.FocusRef
	// searchInput is that field, for what moves its caret from outside.
	searchInput *widget.TextInputWidget
	// What the keyboard opens as well as the pointer: the pins, the inbox,
	// and the panel of the composer at each of its tabs.
	pinsOpen, inboxOpen               *ggui.StateValue[bool]
	gifsOpen, stickersOpen, emojiOpen *ggui.StateValue[bool]
	// been are the places shown, the oldest first, beenAt which of them is
	// shown now, and lastGuild the server last shown.
	been      []place
	beenAt    int
	lastGuild backend.ID

	// Page is what the wide pane shows.
	Page *ggui.StateValue[Page]
	// Contacts are the account's friends, requests and blocks.
	Contacts *ggui.StateValue[[]backend.Contact]
	// invited are the servers behind invites in messages, by their codes,
	// and InvitesSeen counts the answers about them.
	invited     map[string]loaded[backend.Discovered]
	InvitesSeen *ggui.StateValue[int]
	// plans are what the servers that messages link to events of have
	// planned.
	threadNews map[backend.ID]*ggui.StateValue[backend.ThreadNews]
	plans      map[backend.ID]*ggui.StateValue[fetched[backend.GuildEvent]]
	// pickers open the picker of a shown message, by its ID.
	pickers map[backend.ID]*ggui.StateValue[bool]
	// Saved are the messages kept for later: bookmarks and reminders.
	Saved *ggui.StateValue[[]backend.Saved]
	// Changes counts the changes of the servers, for what shows more of
	// one than Guilds and Channels hold.
	Changes     *ggui.StateValue[int]
	FriendDraft *ggui.StateValue[string]
	FriendsTab  *ggui.StateValue[int]
	// FriendNote goes with a friend request, and FriendAnswer is what came
	// of the last one.
	FriendNote   *ggui.StateValue[string]
	FriendAnswer *ggui.StateValue[FriendAnswer]

	// Fresh is the message the shown channel was read up to when it was
	// opened, if it held more: those after it are new. 0 is for none.
	Fresh *ggui.StateValue[backend.ID]
	// FreshDone is whether what is new there was marked as read.
	FreshDone *ggui.StateValue[bool]
	// Current is the shown channel, or the zero Channel.
	Current *ggui.DerivedValue[backend.Channel]

	session backend.Session
	// privacySaved is what Discord holds of Privacy, read from privacyOf,
	// and privacyBusy whether a change is on its way.
	privacySaved backend.Privacy
	privacyOf    backend.Session
	privacyBusy  bool
	unsubscribe  func()
	logs         map[backend.ID]*channelLog
	lastChannel  map[backend.ID]backend.ID // by guild
	desks        map[backend.ID]desk       // by channel, but for the one shown
	// Left is where each account was, by its ID. fromFriends has one that
	// was nowhere yet begin with its friends, and draftTurn counts what is
	// typed.
	Left        *ggui.StateValue[map[uint64]LeftOff]
	fromFriends bool
	draftTurn   int
	// placed is true once the session has been given its first screen.
	placed bool
	// guilds are the servers as they were read last, to look one up in.
	guilds []backend.Guild
	// reading is whether the servers are being read again, and what came
	// up since: that they changed, or only what is read in them.
	reading, guildsStale, readStale, peopleStale bool
	// wantGuild is a server to show as soon as it is among the servers.
	wantGuild backend.ID
	// typers are who is typing, by channel and account.
	typers map[backend.ID]map[backend.ID]typer
	// typed is when the session was last told the account is typing, by
	// channel.
	typed map[backend.ID]time.Time
	// notes shows notifications, or is nil where nothing does, and notified
	// are the channels that have one, with the servers they are in.
	notes    ggui.NotificationHost
	notified map[backend.ID]backend.ID
	// self is the account's ID, for code with no UI handle to read Me.
	self backend.ID
	// profiles are the profiles Discord gave, kept to show again at once.
	profiles map[profileKey]keptProfile
	// noteOf is whose note is to be written as its profile opens.
	noteOf backend.ID
	// profileAsks are what waits for each profile that was asked for.
	profileAsks map[profileKey][]func(ggui.UI, backend.Profile, error)
	// edited is the message being edited, whose mentions name the tokens
	// in the draft, with the accounts known when the edit began and the
	// guild it is in.
	edited       backend.Message
	editedPeople []backend.User
	editedGuild  backend.ID
	nonce        int
}

// NewModel makes the model. Call it in the root builder, whose port it is
// given, then Start.
func NewModel(port ggui.Port, connect backend.Connector, tokens TokenStore) *Model {
	m := &Model{
		connect: connect, vault: &vault{store: tokens}, port: port, Now: time.Now,
		Phase:       ggui.State(PhaseStarting),
		TokenDraft:  ggui.State(""),
		LoginErr:    ggui.State(""),
		Me:          ggui.State(backend.User{}),
		Conn:        ggui.State(backend.Connecting),
		Lost:        ggui.State(false),
		Returning:   ggui.State(false),
		Guilds:      ggui.State([]backend.Guild(nil)).WithEqual(slices.Equal[[]backend.Guild]),
		Guild:       ggui.State(backend.ID(0)),
		Requests:    ggui.State([]backend.Channel(nil)).WithEqual(slices.Equal[[]backend.Channel]),
		HomeUnread:  ggui.State(0),
		Channels:    ggui.State([]backend.Channel(nil)).WithEqual(slices.Equal[[]backend.Channel]),
		Channel:     ggui.State(backend.ID(0)),
		Messages:    ggui.State([]backend.Message(nil)).WithEqual(equalMessages),
		History:     ggui.State(History{}),
		Draft:       ggui.State(""),
		SendErr:     ggui.State(""),
		Members:     ggui.State(backend.MemberList{}).WithEqual(backend.MemberList.Equal),
		ShowMembers: ggui.State(true),
		SideWidth:   ggui.State[float64](sideWidth),
		Call:        ggui.State(backend.Call{}),
		Rings:       ggui.State([]backend.Ring(nil)).WithEqual(equalRings),
		Voices:      ggui.State(0),
		Voiced:      ggui.State(map[backend.ID]backend.Voiced(nil)).WithEqual(maps.Equal),
		callSince:   ggui.State(time.Time{}),
		Typing:      ggui.State([]string(nil)).WithEqual(slices.Equal[[]string]),
		ReplyPing:   ggui.State(true),
		EditDraft:   ggui.State(""),
		Replying:    ggui.State(backend.Message{}).WithEqual(backend.Message.Equal),
		Editing:     ggui.State(backend.Message{}).WithEqual(backend.Message.Equal),
	}
	m.window = ggui.State(ggui.Sz(1280, 720))
	m.Fresh = ggui.State(backend.ID(0))
	m.FreshDone = ggui.State(false)
	m.Current = ggui.Derived(func(r ggui.Read) backend.Channel {
		id := r.Get(m.Channel)
		for _, c := range r.Get(m.Channels) {
			if c.ID == id {
				return c
			}
		}
		for _, c := range r.Get(m.Requests) {
			if c.ID == id {
				return c
			}
		}
		return backend.Channel{}
	})
	m.SendAt = ggui.State(time.Time{})
	m.chanHeld, m.chanOver = ggui.State(channelDrag{}), ggui.State(backend.ID(0))
	m.VoiceChat = ggui.State(false)
	m.VoiceNews = ggui.State(0)
	m.CallNews = ggui.State([]backend.Message(nil)).WithEqual(equalMessages)
	m.NoNews = ggui.State(map[backend.ID]bool(nil)).WithEqual(maps.Equal[map[backend.ID]bool])
	m.StageFocus = ggui.State(tileOf{})
	m.FloatAt = ggui.State(floatPlace{width: floatLeast})
	m.ChatWide = ggui.State(chatWidth)
	m.VoiceSpeed = ggui.State(1.0)
	m.StageRow, m.ShowSilent, m.CallFull = ggui.State(true), ggui.State(true), ggui.State(false)
	m.watchAsked = ggui.State(backend.ID(0))
	m.spoke = map[backend.ID]time.Time{}
	m.Heard = ggui.State(map[heardKey]Heard(nil)).WithEqual(maps.Equal[map[heardKey]Heard])
	m.Pending = ggui.State([]backend.Upload(nil)).WithEqual(func(a, b []backend.Upload) bool {
		return slices.EqualFunc(a, b, func(x, y backend.Upload) bool {
			return x.Name == y.Name && x.Description == y.Description && x.Spoiler == y.Spoiler && len(x.Data) == len(y.Data) && (len(x.Data) == 0 || &x.Data[0] == &y.Data[0])
		})
	})
	m.Jumped = ggui.State(jump{})
	m.Marked = ggui.State(backend.ID(0))
	m.OnMessage = ggui.State(backend.ID(0))
	m.ShowSearch = ggui.State(false)
	m.ThreadsOpen = ggui.State(false)
	m.SkinTone = ggui.State(0)
	m.Trusted = ggui.State([]string(nil)).WithEqual(slices.Equal[[]string])
	m.WebTold = ggui.State([]uint64(nil)).WithEqual(slices.Equal[[]uint64])
	m.EmojiUses = ggui.State(map[string]int(nil)).WithEqual(maps.Equal[map[string]int])
	m.HideMuted = ggui.State(map[backend.ID]bool(nil)).WithEqual(maps.Equal[map[backend.ID]bool])
	m.VoiceOpen = ggui.State(map[backend.ID]bool(nil)).WithEqual(maps.Equal[map[backend.ID]bool])
	m.ChoseChannels, m.OrderTold, m.serverMenuOpen = ggui.State(false), ggui.State(false), ggui.State(false)
	m.LiveHidden = ggui.State([]uint64(nil)).WithEqual(slices.Equal)
	m.Folded = ggui.State(map[backend.ID]bool(nil)).WithEqual(maps.Equal[map[backend.ID]bool])
	m.SearchHints = ggui.State(false)
	m.hintAt = ggui.State(-1)
	m.searched = map[backend.ID][]string{}
	m.searchesLeft = map[backend.ID]searchLeft{}
	m.pinsOpen, m.inboxOpen = ggui.State(false), ggui.State(false)
	m.gifsOpen, m.stickersOpen, m.emojiOpen = ggui.State(false), ggui.State(false), ggui.State(false)
	m.SearchDraft = ggui.State("")
	m.Search = ggui.State(Search{}).WithEqual(func(a, b Search) bool { return false })
	m.ThemeMode = ggui.State(ThemeDark)
	m.TextScale = ggui.State(1.0)
	m.Shape = ggui.State(defaultShape)
	m.shape = defaultShape
	m.Notify = ggui.State(true)
	m.NotifySound = ggui.State(true)
	m.ShareSound = ggui.State(false)
	m.Badge = ggui.State(true)
	m.Left = ggui.State(map[uint64]LeftOff(nil)).WithEqual(func(a, b map[uint64]LeftOff) bool { return maps.EqualFunc(a, b, LeftOff.equal) })
	m.Sound = ggui.State(SoundPrefs{})
	m.Options = ggui.State(backend.DefaultOptions())
	m.Favorites = ggui.State(favoriteGIFs{}).WithEqual(never[favoriteGIFs])
	m.Kept = ggui.State(keptExpressions{}).WithEqual(never[keptExpressions])
	m.Privacy = ggui.State(backend.Privacy{}).WithEqual(backend.Privacy.Equal)
	m.Focused = ggui.State(true)
	m.Self = ggui.State(backend.Self{})
	m.Accounts = ggui.State([]Account(nil))
	m.OpenFolders = ggui.State([]int64(nil)).WithEqual(slices.Equal[[]int64])
	m.Page = ggui.State(PageChat)
	m.Contacts = ggui.State([]backend.Contact(nil)).WithEqual(slices.Equal[[]backend.Contact])
	m.invited, m.InvitesSeen = map[string]loaded[backend.Discovered]{}, ggui.State(0)
	m.threadNews = map[backend.ID]*ggui.StateValue[backend.ThreadNews]{}
	m.plans = map[backend.ID]*ggui.StateValue[fetched[backend.GuildEvent]]{}
	m.pickers = map[backend.ID]*ggui.StateValue[bool]{}
	m.Saved = ggui.State([]backend.Saved(nil)).WithEqual(func(a, b []backend.Saved) bool { return false })
	m.Changes = ggui.State(0)
	m.FriendDraft = ggui.State("")
	m.FriendsTab = ggui.State(0)
	m.FriendNote = ggui.State("")
	m.FriendAnswer = ggui.State(FriendAnswer{})
	m.Commands = ggui.State(commandList{}).WithEqual(func(a, b commandList) bool { return false })
	m.Offers = newOffers(m, m.Draft, true, suggestHeight)
	m.EditOffers = newOffers(m, m.EditDraft, false, editOffers)
	m.reset()
	return m
}

// written is what Discord is sent for a draft: its tokens in place of the
// completions taken, and emoji in place of their names.
func (m *Model) written(draft string) string {
	content := expandMentions(strings.TrimSpace(draft), m.accepted)
	return emoji.Expand(content, func(code string) bool {
		_, own := m.accepted[":"+code+":"]
		return own
	})
}

// CustomEmojis are the custom emoji of a guild, none before signing in.
func (m *Model) CustomEmojis(guild backend.ID) []backend.Emoji {
	if m.session == nil {
		return nil
	}
	return m.session.Emojis(guild)
}

// emojiGroup is the custom emoji of one server, under the name the
// picker shows them by.
type emojiGroup struct {
	name   string
	emojis []backend.Emoji
	// key tells the group from another of the same name.
	key string
	// title and icon are the server's own name and picture, which head
	// the group in the picker.
	title, icon string
	// locked are those the account would have with Nitro.
	locked []backend.Emoji
}

// Equal reports whether two groups are the same.
func (g emojiGroup) Equal(o emojiGroup) bool {
	return g.name == o.name && g.key == o.key && g.title == o.title && g.icon == o.icon && slices.Equal(g.emojis, o.emojis) && slices.Equal(g.locked, o.locked)
}

// thisServer is what the picker calls the emoji of the shown server.
const thisServer = "This Server"

// emojiGroups are the custom emoji the account can use where a guild is
// shown: that server's and, with Nitro, every other server's, and the
// animated ones only with Nitro.
func (m *Model) emojiGroups(guild backend.ID) []emojiGroup {
	if m.session == nil {
		return nil
	}
	premium := m.session.Premium()
	var out []emojiGroup
	add := func(name string, id backend.ID) {
		g := m.guildNow(id)
		var list, locked []backend.Emoji
		for _, e := range m.session.Emojis(id) {
			if premium || !e.Animated {
				list = append(list, e)
			} else {
				locked = append(locked, e)
			}
		}
		if len(list)+len(locked) > 0 {
			out = append(out, emojiGroup{name: name, locked: locked, key: id.String(), emojis: list, title: g.Name, icon: g.IconURL})
		}
	}
	add(thisServer, guild)
	if premium {
		for _, g := range m.guilds {
			if g.ID != guild {
				add(g.Name, g.ID)
			}
		}
	}
	return out
}

func (m *Model) reset() {
	m.guilds = nil
	m.logs = map[backend.ID]*channelLog{}
	m.places = map[backend.ID]chat.TranscriptPosition{}
	m.lastChannel = map[backend.ID]backend.ID{}
	m.desks = map[backend.ID]desk{}
	m.visited = nil
	m.forums = map[backend.ID]*forumPart{}
	m.typers = map[backend.ID]map[backend.ID]typer{}
	m.typed = map[backend.ID]time.Time{}
	m.accepted = map[string]string{}
	for channel := range m.notified {
		m.withdraw(channel)
	}
	m.notified = map[backend.ID]backend.ID{}
	m.placed = false
}

// SubmitToken signs in with the token typed on the login screen.
func (m *Model) SubmitToken(u ggui.UI) {
	token := cleanToken(u.Peek(m.TokenDraft))
	if token == "" {
		u.Set(m.LoginErr, "Enter a token.")
		return
	}
	m.signIn(u, token, 0)
}

// cleanToken takes what a user pastes for a token: surrounding space and
// the quotes a browser's console prints around a string.
func cleanToken(s string) string {
	return strings.Trim(strings.TrimSpace(s), `"'`)
}

// attach takes a session up: its events, its guilds and the first channel.
func (m *Model) attach(u ggui.UI, s backend.Session) {
	m.reset()
	m.session = s
	port := m.port
	m.unsubscribe = s.Subscribe(func(ev backend.Event) {
		port.Post(func(u ggui.UI) {
			if m.session == s {
				m.handle(u, ev)
			}
		})
	})
	u.Set(m.TokenDraft, "")
	u.Set(m.Commands, commandList{})
	m.self = s.Me().ID
	m.profiles, m.profileAsks = nil, nil // another account sees others' profiles its own way
	u.Set(m.Me, s.Me())
	u.Set(m.Self, s.Self())
	m.useOptions(u, s.Options())
	m.tellSound(u)
	m.tellHeard(u)
	u.Set(m.Conn, backend.Connected)
	u.Set(m.Lost, false)
	u.Set(m.Phase, PhaseReady)
	m.refreshContacts(u)
	m.refreshGuilds(u)
	u.Set(m.Saved, nil)
	m.refreshSaved()
	u.Set(m.Call, s.Call())
	u.Set(m.Rings, s.Rings())
}

// Close ends the session, keeping the token: for when the window closes.
func (m *Model) Close() {
	if m.unsubscribe != nil {
		m.unsubscribe()
		m.unsubscribe = nil
	}
	if m.session != nil {
		s := m.session
		m.session = nil
		go s.Close()
	}
}

func (m *Model) detach(u ggui.UI) {
	u.Set(m.Lost, false)
	m.Close()
	m.reset()
	u.Set(m.Phase, PhaseLogin)
	u.Set(m.Guilds, nil)
	u.Set(m.Voiced, nil)
	u.Set(m.Guild, 0)
	u.Set(m.HomeUnread, 0)
	u.Set(m.Requests, nil)
	u.Set(m.Channels, nil)
	u.Set(m.Channel, 0)
	u.Set(m.Messages, nil)
	u.Set(m.History, History{})
	u.Set(m.Draft, "")
	u.Set(m.SendErr, "")
	u.Set(m.Replying, backend.Message{})
	u.Set(m.Editing, backend.Message{})
	u.Set(m.Typing, nil)
	u.Set(m.Members, backend.MemberList{})
	u.Set(m.ShowSearch, false)
	u.Set(m.Page, PageChat)
	u.Set(m.Contacts, nil)
	u.Set(m.Favorites, favoriteGIFs{})
	u.Set(m.Kept, keptExpressions{})
	clear(m.invited)
	clear(m.plans)
	clear(m.threadNews)
	u.Set(m.FriendDraft, "")
	u.Set(m.FriendsTab, 0)
	u.Set(m.FriendNote, "")
	u.Set(m.FriendAnswer, FriendAnswer{})
	m.resetSearch(u)
	m.searchPlace = backend.Home
	clear(m.searchesLeft)
}

func (m *Model) handle(u ggui.UI, ev backend.Event) {
	switch ev := ev.(type) {
	case backend.MessageCreated:
		if u.Peek(m.Guild) == backend.Home {
			// A new message moves its conversation to the top.
			u.Set(m.Channels, m.session.Channels(backend.Home))
		}
		m.edit(u, ev.Message.ChannelID, func(msgs []backend.Message) []backend.Message {
			return insertMessage(msgs, ev.Message)
		})
		m.trim(u, ev.Message.ChannelID)
		if u.Peek(m.Channel) == ev.Message.ChannelID {
			m.markRead(u)
			m.freshen(u, ev.Message)
		}
		m.tellNews(u, ev.Message)
		m.tellThread(u, ev.Message.ChannelID)
		m.notify(u, ev)
		// A message ends its author's typing.
		m.stopTyping(u, ev.Message.ChannelID, ev.Message.Author.ID)
	case backend.MessageUpdated:
		m.edit(u, ev.Message.ChannelID, func(msgs []backend.Message) []backend.Message {
			i := slices.IndexFunc(msgs, func(x backend.Message) bool { return x.ID == ev.Message.ID })
			if i < 0 {
				return msgs
			}
			msgs = slices.Clone(msgs)
			msgs[i] = ev.Message
			return msgs
		})
		m.tellThread(u, ev.Message.ChannelID)
	case backend.Reacted:
		m.reacted(u, ev.ChannelID, ev.MessageID, func(rs []backend.Reaction) []backend.Reaction {
			return backend.Tally(rs, ev)
		})
	case backend.ReactionsCleared:
		m.reacted(u, ev.ChannelID, ev.MessageID, func(rs []backend.Reaction) []backend.Reaction {
			if ev.All {
				return nil
			}
			return slices.DeleteFunc(rs, func(r backend.Reaction) bool { return r.Emoji.Same(ev.Emoji) })
		})
	case backend.MessageDeleted:
		// A draft cannot answer or rewrite a message that is gone.
		if u.Peek(m.Editing).ID == ev.ID {
			m.CancelEdit(u)
		}
		if u.Peek(m.Replying).ID == ev.ID {
			u.Set(m.Replying, backend.Message{})
		}
		m.forgetOnDesks(ev.ChannelID, ev.ID)
		m.edit(u, ev.ChannelID, func(msgs []backend.Message) []backend.Message {
			i := slices.IndexFunc(msgs, func(x backend.Message) bool { return x.ID == ev.ID })
			if i < 0 {
				return msgs
			}
			return slices.Delete(slices.Clone(msgs), i, i+1)
		})
		m.tellThread(u, ev.ChannelID)
	case backend.GuildsChanged:
		m.guildsStale = true
		m.reread(u)
		m.tellThread(u, 0)
	case backend.MembersNamed:
		m.rename(u, ev)
	case backend.MembersChanged:
		if ev.GuildID == u.Peek(m.Guild) {
			m.refreshMembers(u)
		}
		if ev.GuildID == backend.Home {
			// A friend's status is among them.
			m.peopleStale = true
			m.reread(u)
		}
	case backend.FormOpened:
		m.openForm(u, ev.Form)
	case backend.VoiceChanged:
		if call := u.Peek(m.Call); call.State != backend.CallNone && call.Guild == ev.GuildID {
			for _, t := range m.session.Talkers(call.Channel) {
				if t.Speaking {
					m.spoke[t.User.ID] = time.Now()
				}
			}
		}
		if now := m.session.Voiced(ev.GuildID); now != u.Peek(m.Voiced)[ev.GuildID] {
			m.countVoiced(u)
		}
		if ev.GuildID == u.Peek(m.Guild) {
			u.Set(m.Voices, u.Peek(m.Voices)+1)
		}
	case backend.CallChanged:
		m.callChanged(u, ev)
	case backend.SelfChanged:
		u.Set(m.Self, m.session.Self())
		u.Set(m.Me, m.session.Me())
	case backend.OptionsChanged:
		m.useOptions(u, m.session.Options())
	case backend.RelationsChanged:
		m.peopleStale = true
		m.reread(u)
	case backend.TypingStarted:
		m.startTyping(u, ev.ChannelID, ev.User)
	case backend.ReadChanged:
		m.withdrawRead(ev.ChannelID)
		// One of the shown channels says it at once.
		if slices.ContainsFunc(u.Peek(m.Channels), func(c backend.Channel) bool { return c.ID == ev.ChannelID }) {
			u.Set(m.Channels, m.session.Channels(u.Peek(m.Guild)))
		}
		m.readStale = true
		m.reread(u)
	case backend.ConnChanged:
		if ev.State == backend.LoggedOut {
			m.Logout(u)
			u.Set(m.LoginErr, "Discord signed this session out. Sign in again.")
			return
		}
		m.connection(u, ev.State)
	}
}

// edit changes a channel's loaded messages, and the shown ones when that
// is the shown channel. A channel not loaded yet has nothing to change:
// its first page will hold the change.
func (m *Model) edit(u ggui.UI, channel backend.ID, fn func([]backend.Message) []backend.Message) {
	log := m.logs[channel]
	if log == nil || !log.loaded {
		return
	}
	log.msgs = fn(log.msgs)
	if u.Peek(m.Channel) == channel {
		u.Set(m.Messages, log.msgs)
	}
}

// rename shows members as their guild knows them in what is loaded of it.
func (m *Model) rename(u ggui.UI, ev backend.MembersNamed) {
	users := make(map[backend.ID]backend.User, len(ev.Users))
	for _, who := range ev.Users {
		users[who.ID] = who
	}
	named := func(msgs []backend.Message) []backend.Message {
		out := make([]backend.Message, len(msgs))
		for i, msg := range msgs {
			out[i] = msg.Named(users)
		}
		return out
	}
	for _, c := range m.session.Channels(ev.GuildID) {
		m.edit(u, c.ID, named)
	}
	if u.Peek(m.Guild) == ev.GuildID {
		found := u.Peek(m.Search)
		found.Msgs = named(found.Msgs)
		u.Set(m.Search, found)
	}
}

func equalMessages(a, b []backend.Message) bool {
	return slices.EqualFunc(a, b, backend.Message.Equal)
}

// insertMessage returns msgs with msg in its place by ID, or msgs itself
// when it is already there. msgs is not written to.
func insertMessage(msgs []backend.Message, msg backend.Message) []backend.Message {
	i, found := slices.BinarySearchFunc(msgs, msg.ID, func(x backend.Message, id backend.ID) int {
		switch {
		case x.ID < id:
			return -1
		case x.ID > id:
			return 1
		}
		return 0
	})
	if found {
		return msgs
	}
	return slices.Insert(slices.Clone(msgs), i, msg)
}

// mergeMessages returns msgs with those of a page before them, oldest first,
// or anywhere among them: some may have arrived while the page was on its
// way. Neither is written to.
func mergeMessages(msgs, page []backend.Message) []backend.Message {
	older := len(page)
	if len(msgs) > 0 {
		if i := slices.IndexFunc(page, func(x backend.Message) bool { return x.ID >= msgs[0].ID }); i >= 0 {
			older = i
		}
	}
	out := append(slices.Clip(page[:older:older]), msgs...)
	for _, msg := range page[older:] {
		out = insertMessage(out, msg)
	}
	return out
}

const (
	// mostAtEnd is how many messages a channel keeps at most while its end
	// is what is looked at, and keptAtEnd how many are left of more.
	mostAtEnd = 200
	keptAtEnd = 100
)

// trim lets go of the first messages of a channel that holds many, unless
// the reader is up among them. They are asked for again on the way there.
func (m *Model) trim(u ggui.UI, channel backend.ID) {
	log := m.logs[channel]
	if log == nil || len(log.msgs) <= mostAtEnd || log.hist.Loading || log.want.Valid() {
		return
	}
	shown := u.Peek(m.Channel) == channel
	if _, up := m.places[channel]; up && !shown || m.behind && shown {
		return
	}
	log.msgs = slices.Clone(log.msgs[len(log.msgs)-keptAtEnd:])
	log.hist.AtStart = false
	if shown {
		u.Set(m.Messages, log.msgs)
		u.Set(m.History, log.hist)
	}
}

// markRead tells the session the shown channel is read up to its last
// loaded message, if that is in view and the window has the focus.
func (m *Model) markRead(u ggui.UI) {
	id := u.Peek(m.Channel)
	log := m.logs[id]
	if m.session == nil || log == nil || !log.loaded || len(log.msgs) == 0 || !u.Peek(m.Focused) {
		return
	}
	if id == m.heldUnread {
		return // it was marked unread by hand
	}
	if m.behind {
		return // the latest is not in view
	}
	if m.chatHidden(u) {
		return // what is written there does not show
	}
	m.withdraw(id)
	m.session.MarkRead(id, log.msgs[len(log.msgs)-1].ID)
	u.Set(m.FreshDone, true)
}

// freshen begins what is new in the shown channel at a message that just
// came and is not read, unless something before it is new.
func (m *Model) freshen(u ggui.UI, msg backend.Message) {
	if msg.Author.ID == m.self || u.Peek(m.Fresh).Valid() && !u.Peek(m.FreshDone) {
		return
	}
	if read := m.session.LastRead(msg.ChannelID); read.Valid() && read < msg.ID {
		u.Set(m.Fresh, read)
		u.Set(m.FreshDone, false)
	}
}

// CatchUp goes to the latest message of the shown channel and has it read,
// as Escape does when there is nothing to give up.
func (m *Model) CatchUp(u ggui.UI) bool {
	if u.Peek(m.Page) != PageChat || !u.Peek(m.Channel).Valid() || m.toPresent == nil {
		return false
	}
	m.toPresent()
	m.heldUnread, m.behind = 0, false
	u.Set(m.Fresh, 0)
	m.markRead(u)
	m.focusDraft(u)
	return true
}

// reread reads again what events said is another now, the servers and the
// account's relations, off the UI thread and once for all the events that
// come while it does: in an account of a hundred servers the answer counts
// what is unread in thousands of channels, and the events come by the
// dozen.
func (m *Model) reread(u ggui.UI) {
	if m.reading || m.session == nil {
		return
	}
	m.reading = true
	s, at := m.session, u.Peek(m.Guild)
	changed, read, people := m.guildsStale, m.readStale, m.peopleStale
	m.guildsStale, m.readStale, m.peopleStale = false, false, false
	go func() {
		var guilds []backend.Guild
		var channels []backend.Channel
		var contacts []backend.Contact
		if changed || read {
			guilds = s.Guilds()
		}
		if read && !changed {
			channels = s.Channels(at)
		}
		if people {
			contacts = s.Contacts()
		}
		mentions, asked := homeMentions(s), s.Requests()
		m.port.Post(func(u ggui.UI) {
			m.reading = false
			if m.session == s {
				if people {
					u.Set(m.Contacts, contacts)
				}
				switch {
				case changed:
					u.Set(m.Changes, u.Peek(m.Changes)+1)
					m.useGuilds(u, guilds)
				case read:
					m.guilds = guilds
					u.Set(m.Guilds, guilds)
					if u.Peek(m.Guild) == at {
						u.Set(m.Channels, channels)
					}
				}
				u.Set(m.Requests, asked)
				u.Set(m.HomeUnread, incoming(u.Peek(m.Contacts))+pendingRequests(asked)+mentions)
			}
			// Events of another account's session may wait too.
			if m.guildsStale || m.readStale || m.peopleStale {
				m.reread(u)
			}
		})
	}()
}

// homeMentions counts what in the direct messages asks for the account.
func homeMentions(s backend.Session) int {
	n := 0
	for _, c := range s.Channels(backend.Home) {
		n += c.Mentions
	}
	return n
}

func (m *Model) countHome(u ggui.UI) {
	asked := m.session.Requests()
	u.Set(m.Requests, asked)
	u.Set(m.HomeUnread, incoming(u.Peek(m.Contacts))+pendingRequests(asked)+homeMentions(m.session))
}

func (m *Model) refreshGuilds(u ggui.UI) {
	if m.session == nil {
		return
	}
	m.useGuilds(u, m.session.Guilds())
}

// countVoiced takes up what goes on in the voice channels of the servers.
func (m *Model) countVoiced(u ggui.UI) {
	all := map[backend.ID]backend.Voiced{}
	for _, g := range m.guilds {
		if on := m.session.Voiced(g.ID); on != backend.VoicedNot {
			all[g.ID] = on
		}
	}
	u.Set(m.Voiced, all)
}

// useGuilds takes up the servers as they were read, and leaves one that is
// gone.
func (m *Model) useGuilds(u ggui.UI, guilds []backend.Guild) {
	m.guilds = guilds
	u.Set(m.Guilds, guilds)
	m.countVoiced(u)
	m.countHome(u)
	cur := u.Peek(m.Guild)
	has := func(id backend.ID) bool {
		return slices.ContainsFunc(guilds, func(g backend.Guild) bool { return g.ID == id })
	}
	switch {
	case !m.placed:
		cur = m.takePlace(u, guilds)
	case m.wantGuild.Valid() && has(m.wantGuild):
		// The server just made is here.
		cur, m.wantGuild = m.wantGuild, 0
	case cur != backend.Home && !has(cur):
		// The shown server is gone.
		cur = backend.Home
	}
	stays := m.placed && cur == u.Peek(m.Guild)
	m.placed = true
	switch u.Peek(m.Page) {
	case PageGuide, PageRoles, PageBoosts, PageMembers, PageDiscover:
		if stays {
			// What is shown in place of a channel stays up.
			u.Set(m.Channels, m.session.Channels(cur))
			return
		}
	}
	m.showGuild(u, cur)
}

// SelectGuild shows a guild and the channel last shown in it. backend.Home
// shows the direct messages.
func (m *Model) SelectGuild(u ggui.UI, id backend.ID) {
	// The one last shown comes back from Discover.
	if m.session == nil || u.Peek(m.Guild) == id && u.Peek(m.Page) != PageDiscover {
		return
	}
	m.showGuild(u, id)
}

func (m *Model) showGuild(u ggui.UI, id backend.ID) {
	u.Set(m.Guild, id)
	m.turnSearch(u, id)
	channels := m.session.Channels(id)
	u.Set(m.Channels, channels)
	if at := u.Peek(m.Page); id == backend.Home && (at == PageFriends || at == PageRequests || at == PageChat && m.isRequest(u, u.Peek(m.Channel))) {
		return // the friends stay up, and so do the requests
	}
	want := m.lastChannel[id]
	if !slices.ContainsFunc(channels, func(c backend.Channel) bool { return c.ID == want && c.Kind.Opens() }) {
		want = firstChannel(id, channels)
	}
	m.showChannel(u, want)
}

// firstChannel is the channel a server opens on for the first time, where it
// also welcomes those who come: Discord's is the one placed highest whatever
// category it is in, so that it need not head the list. Conversations open on
// the latest.
func firstChannel(guild backend.ID, channels []backend.Channel) backend.ID {
	var first backend.Channel
	for _, c := range channels {
		if !c.Kind.Readable() || c.Kind.Speaks() || c.Kind == backend.KindThread {
			continue
		}
		if guild == backend.Home {
			return c.ID
		}
		if !first.ID.Valid() || c.Position < first.Position || c.Position == first.Position && c.ID < first.ID {
			first = c
		}
	}
	return first.ID
}

// SelectChannel shows a channel of the shown guild.
func (m *Model) SelectChannel(u ggui.UI, id backend.ID) {
	if m.session == nil || u.Peek(m.Channel) == id {
		return
	}
	if !slices.ContainsFunc(u.Peek(m.Channels), func(c backend.Channel) bool { return c.ID == id && c.Kind.Opens() }) && !m.isRequest(u, id) {
		return
	}
	m.showChannel(u, id)
}

func (m *Model) showChannel(u ggui.UI, id backend.ID) {
	// Showing the channel already shown again, as a reconnect does, is no
	// opening of it.
	opened := u.Peek(m.Channel) != id || u.Peek(m.Page) != PageChat
	u.Set(m.Page, PageChat)
	m.heldUnread = 0
	if u.Peek(m.Channel) != id {
		m.behind = true // until the list says otherwise
		u.Set(m.VoiceChat, false)
		u.Set(m.VoiceNews, 0)
		u.Set(m.CallNews, nil)
		m.turnDesk(u, u.Peek(m.Channel), id)
	} else {
		u.Set(m.SendErr, "")
	}
	// A jump belongs to the channel it was made in.
	u.Set(m.Jumped, jump{N: u.Peek(m.Jumped).N})
	u.Set(m.Marked, 0)
	u.Set(m.Channel, id)
	if u.Peek(m.Guild) == backend.Home {
		m.turnSearch(u, id)
	}
	if !id.Valid() {
		u.Set(m.Messages, nil)
		u.Set(m.History, History{})
		u.Set(m.Members, backend.MemberList{})
		return
	}
	// The message field of a channel takes the keys as the channel opens,
	// as in Discord; a channel with none, a forum or one that cannot be
	// written in, leaves them where they are. Nothing is asked of a field
	// that is not there: the asking would wait for one.
	if cur := u.Peek(m.Current); opened && !cur.ReadOnly && cur.Kind != backend.KindForum {
		m.composer.Focus()
	}
	m.refreshMembers(u)
	m.lastChannel[u.Peek(m.Guild)] = id
	m.visit(place{u.Peek(m.Guild), id})
	m.useRoom(switchPlace{guild: backend.Guild{ID: u.Peek(m.Guild)}, channel: backend.Channel{ID: id}})
	m.publishTyping(u)
	if u.Peek(m.Current).Kind == backend.KindForum {
		// A forum holds posts, not messages of its own.
		u.Set(m.Messages, nil)
		u.Set(m.History, History{})
		return
	}
	// What was not read when the channel is opened is marked as new
	// while it is shown.
	var fresh backend.ID
	if u.Peek(m.Current).Unread {
		fresh = m.session.LastRead(id)
	}
	u.Set(m.Fresh, fresh)
	u.Set(m.FreshDone, false)
	log := m.log(id)
	u.Set(m.Messages, log.msgs)
	u.Set(m.History, log.hist)
	if !log.loaded && !log.hist.Loading {
		m.load(u, id)
	}
	m.markRead(u)
}

func (m *Model) log(id backend.ID) *channelLog {
	log := m.logs[id]
	if log == nil {
		log = &channelLog{}
		m.logs[id] = log
	}
	return log
}

// LoadOlder asks for the page before the shown channel's first loaded
// message. It does nothing while a page is on its way or none is left.
func (m *Model) LoadOlder(u ggui.UI) {
	id := u.Peek(m.Channel)
	if m.session == nil || !id.Valid() {
		return
	}
	log := m.log(id)
	if !log.loaded || log.hist.Loading || log.hist.AtStart {
		return
	}
	m.load(u, id)
}

// Retry asks again for a page that failed.
func (m *Model) Retry(u ggui.UI) {
	id := u.Peek(m.Channel)
	if m.session == nil || !id.Valid() {
		return
	}
	if log := m.log(id); !log.hist.Loading {
		m.load(u, id)
	}
}

// load fetches a channel's latest page, or once that is in the page
// before its first message.
func (m *Model) load(u ggui.UI, id backend.ID) {
	s, log := m.session, m.log(id)
	var before backend.ID
	if log.loaded && len(log.msgs) > 0 {
		before = log.msgs[0].ID
	}
	log.hist = History{Loading: true, AtStart: log.hist.AtStart}
	m.publishHistory(u, id, log)
	u.Async(before, func(ctx context.Context, before backend.ID) ([]backend.Message, error) {
		ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		return s.Messages(ctx, id, before, pageSize)
	}, func(u ggui.UI, page []backend.Message, err error) {
		if m.session != s || m.logs[id] != log {
			return
		}
		log.hist.Loading = false
		if err != nil {
			log.hist.Err = "Could not load messages: " + err.Error()
			log.want = 0
			m.publishHistory(u, id, log)
			return
		}
		log.hist.AtStart = len(page) < pageSize
		log.msgs = mergeMessages(log.msgs, page)
		log.loaded = true
		m.publishHistory(u, id, log)
		if u.Peek(m.Channel) == id {
			u.Set(m.Messages, log.msgs)
			m.markRead(u)
		}
		m.seek(u, id, log)
	})
}

func (m *Model) publishHistory(u ggui.UI, id backend.ID, log *channelLog) {
	if u.Peek(m.Channel) == id {
		u.Set(m.History, log.hist)
	}
}

// Send posts the draft to the shown channel. The draft is cleared at once
// and put back if the send fails and nothing was typed since.
func (m *Model) Send(u ggui.UI) {
	id := u.Peek(m.Channel)
	text := u.Peek(m.Draft)
	content := m.written(text)
	if m.shape.opts.Emoticons && !isCommand(text) {
		content = emoticons(content)
	}
	if m.session == nil || !id.Valid() {
		return
	}
	// One who answers has read what was new.
	u.Set(m.Fresh, 0)
	if letters(content) > m.most() {
		u.Set(m.SendErr, "Message is too long.")
		return
	}
	if isCommand(text) {
		known := u.Peek(m.Commands)
		if known.channel != id || known.loading {
			// Sent now it would be a message for all to read.
			u.Set(m.SendErr, "The commands of this channel are still loading. Try again in a moment.")
			m.loadCommands(u)
			return
		}
		if c, ok := commandIn(text, known.list, m.command); ok {
			m.StartCommand(u, c)
			return
		}
	}
	files := u.Peek(m.Pending)
	if content == "" && len(files) == 0 {
		return
	}
	if at := u.Peek(m.SendAt); !at.IsZero() {
		m.schedule(u, id, content, text, at)
		return
	}
	u.Set(m.Pending, nil)
	u.Set(m.Draft, "")
	m.deliver(u, backend.Outgoing{Content: content, Files: files}, text)
}

// deliver sends a message to the open channel, as an answer if one was
// being written. If it fails, draft and the files are put back.
func (m *Model) deliver(u ggui.UI, out backend.Outgoing, draft string) {
	id, s := u.Peek(m.Channel), m.session
	if s == nil || !id.Valid() {
		return
	}
	// The next key typed tells the channel again.
	delete(m.typed, id)
	replying := u.Peek(m.Replying)
	ping, mayPing := u.Peek(m.ReplyPing), m.mayPing
	out.Quiet = replying.ID.Valid() && m.mayPing && !u.Peek(m.ReplyPing)
	u.Set(m.Replying, backend.Message{})
	m.nonce++
	out.Nonce, out.ReplyTo = strconv.FormatInt(time.Now().UnixNano(), 10)+strconv.Itoa(m.nonce), replying.ID
	files := out.Files
	u.Set(m.SendErr, "")
	u.Async(out, func(ctx context.Context, out backend.Outgoing) (backend.Message, error) {
		// A file takes longer than a line of text.
		ctx, cancel := context.WithTimeout(ctx, time.Duration(1+len(files))*30*time.Second)
		defer cancel()
		return s.Send(ctx, id, out)
	}, func(u ggui.UI, msg backend.Message, err error) {
		if m.session != s {
			return
		}
		if err != nil {
			if u.Peek(m.Channel) == id {
				u.Set(m.SendErr, "Message not sent: "+err.Error())
				if u.Peek(m.Draft) == "" && !u.Peek(m.Editing).ID.Valid() {
					u.Set(m.Draft, draft)
					if len(u.Peek(m.Pending)) == 0 {
						u.Set(m.Pending, files)
					}
					if !u.Peek(m.Replying).ID.Valid() {
						u.Set(m.Replying, replying)
					}
				}
			} else if _, busy := m.desks[id]; !busy {
				m.putDesk(id, desk{draft: draft, files: files, replying: replying, ping: ping, mayPing: mayPing, err: "Message not sent: " + err.Error()})
			}
			return
		}
		// The gateway's echo usually comes first; whichever does, the
		// message is put in once.
		m.edit(u, id, func(msgs []backend.Message) []backend.Message {
			return insertMessage(msgs, msg)
		})
	})
}

// StartReply makes the draft an answer to msg.
func (m *Model) StartReply(u ggui.UI, msg backend.Message) {
	if m.session == nil || msg.ChannelID != u.Peek(m.Channel) {
		return
	}
	m.CancelCompose(u)
	// The account does not tell itself, and in a direct message the other
	// is told in any case.
	m.mayPing = u.Peek(m.Guild) != backend.Home && msg.Author.ID != m.self
	u.Set(m.ReplyPing, true)
	u.Set(m.Replying, msg)
	m.port.Post(m.focusDraft)
}

// StartEdit has one of the account's messages rewritten where it is.
func (m *Model) StartEdit(u ggui.UI, msg backend.Message) {
	if m.session == nil || msg.ChannelID != u.Peek(m.Channel) || msg.Author.ID != u.Peek(m.Me).ID {
		return
	}
	m.edited, m.editedGuild = msg, u.Peek(m.Guild)
	m.editedPeople = people(u.Peek(m.Members), u.Peek(m.Messages))
	u.Set(m.Editing, msg)
	u.Set(m.EditDraft, msg.Content)
	u.Set(m.SendErr, "")
}

// EditLast starts editing the account's latest message among the shown
// ones. It reports whether there was one.
func (m *Model) EditLast(u ggui.UI) bool {
	me := u.Peek(m.Me).ID
	msgs := u.Peek(m.Messages)
	for i := len(msgs) - 1; i >= 0; i-- {
		if msgs[i].Author.ID == me {
			m.StartEdit(u, msgs[i])
			return true
		}
	}
	return false
}

// Composing reports whether the draft answers a message.
func (m *Model) Composing(u ggui.UI) bool { return u.Peek(m.Replying).ID.Valid() }

// CancelCompose makes the draft a plain new message again.
func (m *Model) CancelCompose(u ggui.UI) { u.Set(m.Replying, backend.Message{}) }

// CancelEdit leaves the message being rewritten as it is, and gives the
// message field the keys again.
func (m *Model) CancelEdit(u ggui.UI) {
	if !u.Peek(m.Editing).ID.Valid() {
		return
	}
	u.Set(m.Editing, backend.Message{})
	u.Set(m.EditDraft, "")
	m.port.Post(m.focusDraft)
}

// SaveEdit sends the message being rewritten. One with nothing left in it
// is to be deleted, if that is meant.
func (m *Model) SaveEdit(u ggui.UI) {
	msg := u.Peek(m.Editing)
	if !msg.ID.Valid() {
		return
	}
	content := m.written(u.Peek(m.EditDraft))
	switch {
	case letters(content) > m.most():
		u.Set(m.SendErr, "Message is too long.")
	case content == "" && len(msg.Attachments) == 0:
		m.CancelEdit(u)
		m.confirmDelete(u, msg, false)
	default:
		m.saveEdit(u, msg, content)
	}
}

// saveEdit sends an edit's new content. A failure is reported beside the
// composer.
func (m *Model) saveEdit(u ggui.UI, old backend.Message, content string) {
	s, id := m.session, old.ChannelID
	m.CancelEdit(u)
	u.Set(m.SendErr, "")
	if content == strings.TrimSpace(old.Content) {
		return
	}
	u.Async(content, func(ctx context.Context, content string) (backend.Message, error) {
		ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		return s.Edit(ctx, id, old.ID, content)
	}, func(u ggui.UI, msg backend.Message, err error) {
		if m.session != s {
			return
		}
		if err != nil {
			if u.Peek(m.Channel) == id {
				u.Set(m.SendErr, "Message not edited: "+err.Error())
			}
			return
		}
		m.handle(u, backend.MessageUpdated{Message: msg})
	})
}

// DeleteMessage takes a message away. It leaves the list when Discord
// says it is gone.
func (m *Model) DeleteMessage(u ggui.UI, msg backend.Message) {
	if m.session == nil {
		return
	}
	s, id := m.session, msg.ChannelID
	u.Set(m.SendErr, "")
	u.Async(msg.ID, func(ctx context.Context, message backend.ID) (struct{}, error) {
		ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		return struct{}{}, s.Delete(ctx, id, message)
	}, func(u ggui.UI, _ struct{}, err error) {
		if m.session != s {
			return
		}
		if err != nil {
			if u.Peek(m.Channel) == id {
				u.Set(m.SendErr, "Message not deleted: "+err.Error())
			}
			return
		}
		m.handle(u, backend.MessageDeleted{ChannelID: id, ID: msg.ID})
	})
}

// reacted changes the reactions of a message that is shown, if it is.
func (m *Model) reacted(u ggui.UI, channel, id backend.ID, change func([]backend.Reaction) []backend.Reaction) {
	m.edit(u, channel, func(msgs []backend.Message) []backend.Message {
		i := slices.IndexFunc(msgs, func(x backend.Message) bool { return x.ID == id })
		if i < 0 {
			return msgs
		}
		msgs = slices.Clone(msgs)
		msgs[i].Reactions = change(slices.Clone(msgs[i].Reactions))
		return msgs
	})
}

// ToggleReaction adds the account's reaction with an emoji to a message,
// or takes it back if it is there.
func (m *Model) ToggleReaction(u ggui.UI, msg backend.Message, emoji backend.Emoji) {
	if m.session == nil {
		return
	}
	s, id := m.session, msg.ChannelID
	// The message as it is now, not as it was when its row was built.
	mine := false
	if log := m.logs[id]; log != nil {
		for _, cur := range log.msgs {
			if cur.ID != msg.ID {
				continue
			}
			for _, r := range cur.Reactions {
				if r.Emoji.Same(emoji) {
					mine = r.Me
				}
			}
		}
	}
	u.Set(m.SendErr, "")
	u.Async(emoji, func(ctx context.Context, emoji backend.Emoji) (struct{}, error) {
		ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		if mine {
			return struct{}{}, s.Unreact(ctx, id, msg.ID, emoji)
		}
		return struct{}{}, s.React(ctx, id, msg.ID, emoji)
	}, func(u ggui.UI, _ struct{}, err error) {
		if err != nil && m.session == s && u.Peek(m.Channel) == id {
			u.Set(m.SendErr, "Reaction not sent: "+err.Error())
		}
	})
}

// typer is someone typing in a channel.
type typer struct {
	name string
	// since orders the typers; until is when the typing lapses.
	since, until time.Time
}

const (
	// typingLasts is how long a typing event holds without another.
	typingLasts = 10 * time.Second
	// typingEvery is how often the account's own typing is told again.
	typingEvery = 8 * time.Second
)

func (m *Model) startTyping(u ggui.UI, channel backend.ID, who backend.User) {
	if who.ID == m.self {
		return
	}
	now := m.Now()
	in := m.typers[channel]
	if in == nil {
		in = map[backend.ID]typer{}
		m.typers[channel] = in
	}
	t := in[who.ID]
	if t.since.IsZero() {
		t.since = now
	}
	t.name, t.until = who.Name, now.Add(typingLasts)
	in[who.ID] = t
	m.publishTyping(u)
	// Look again once it has lapsed, unless it was renewed by then.
	port, s := m.port, m.session
	time.AfterFunc(typingLasts+100*time.Millisecond, func() {
		port.Post(func(u ggui.UI) {
			if m.session == s {
				m.publishTyping(u)
			}
		})
	})
}

func (m *Model) stopTyping(u ggui.UI, channel, who backend.ID) {
	if _, ok := m.typers[channel][who]; ok {
		delete(m.typers[channel], who)
		m.publishTyping(u)
	}
}

// publishTyping drops the typing that has lapsed and shows the shown
// channel's.
func (m *Model) publishTyping(u ggui.UI) {
	now := m.Now()
	for _, in := range m.typers {
		for id, t := range in {
			if !now.Before(t.until) {
				delete(in, id)
			}
		}
	}
	in := m.typers[u.Peek(m.Channel)]
	typing := make([]typer, 0, len(in))
	for _, t := range in {
		typing = append(typing, t)
	}
	slices.SortFunc(typing, func(a, b typer) int {
		if c := a.since.Compare(b.since); c != 0 {
			return c
		}
		return strings.Compare(a.name, b.name)
	})
	names := make([]string, len(typing))
	for i, t := range typing {
		names[i] = t.name
	}
	u.Set(m.Typing, names)
}

// NoteTyping tells the shown channel the account is typing, at most once
// in a while. Call it when the draft changes.
func (m *Model) NoteTyping(u ggui.UI) {
	id := u.Peek(m.Channel)
	if m.session == nil || !id.Valid() || isBlank(u.Peek(m.Draft)) {
		return
	}
	if isCommand(u.Peek(m.Draft)) {
		// A command is no message: no one is told of it.
		m.loadCommands(u)
		return
	}
	now := m.Now()
	if last, ok := m.typed[id]; ok && now.Sub(last) < typingEvery {
		return
	}
	m.typed[id] = now
	s := m.session
	u.Async(id, func(ctx context.Context, id backend.ID) (struct{}, error) {
		ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		return struct{}{}, s.Typing(ctx, id)
	}, func(ggui.UI, struct{}, error) {})
}

// refreshMembers reads the shown channel's member list again. Reading it
// also asks the session to keep it coming.
func (m *Model) refreshMembers(u ggui.UI) {
	id := u.Peek(m.Channel)
	if m.session == nil || !id.Valid() {
		return
	}
	u.Set(m.Members, m.session.Members(id))
}

// Attach adds files to the next message, as far as Discord takes them: a
// file too large, or more than a message carries, is refused with a note.
func (m *Model) Attach(u ggui.UI, files ...backend.Upload) {
	pending := slices.Clone(u.Peek(m.Pending))
	note := ""
	for _, f := range files {
		switch {
		case len(f.Data) > backend.MaxUploadSize:
			note = f.Name + " is larger than " + byteSize(backend.MaxUploadSize) + "."
		case len(pending) >= backend.MaxUploads:
			note = "A message carries at most " + strconv.Itoa(backend.MaxUploads) + " files."
		default:
			pending = append(pending, f)
		}
	}
	u.Set(m.Pending, pending)
	u.Set(m.SendErr, note)
}

// Detach takes the file at index i off the next message.
func (m *Model) Detach(u ggui.UI, i int) {
	pending := u.Peek(m.Pending)
	if i < 0 || i >= len(pending) {
		return
	}
	u.Set(m.Pending, slices.Delete(slices.Clone(pending), i, i+1))
}

// readUpload reads a file, if it is not larger than Discord takes.
func readUpload(path string) (backend.Upload, error) {
	info, err := os.Stat(path)
	if err != nil {
		return backend.Upload{}, err
	}
	if info.Size() > backend.MaxUploadSize {
		return backend.Upload{}, fmt.Errorf("%s is larger than %s", filepath.Base(path), byteSize(backend.MaxUploadSize))
	}
	data, err := os.ReadFile(path)
	return backend.Upload{Name: filepath.Base(path), Data: data}, err
}

// ChooseFiles asks for files with the system's dialog and attaches them.
func (m *Model) ChooseFiles(u ggui.UI) {
	dialogs := ggui.CurrentHost().Dialogs()
	m.attachFiles(u, func() ([]string, error) {
		return uncanceled(dialogs.OpenFiles(platform.FileDialog{Title: "Attach files"}))
	})
}

// uncanceled are the files that were chosen, none where nothing was.
func uncanceled(paths []string, err error) ([]string, error) {
	if errors.Is(err, platform.ErrCanceled) {
		return nil, nil
	}
	return paths, err
}

// attachFiles attaches the files at the paths found, which it reads off
// the UI thread.
func (m *Model) attachFiles(u ggui.UI, find func() ([]string, error)) {
	m.readFiles(u, find, func(u ggui.UI, files []backend.Upload) { m.Attach(u, files...) })
}

// readFiles reads the files at the paths found, off the UI thread, and
// hands them to take.
func (m *Model) readFiles(u ggui.UI, find func() ([]string, error), take func(ggui.UI, []backend.Upload)) {
	u.Async(struct{}{}, func(context.Context, struct{}) ([]backend.Upload, error) {
		paths, err := find()
		if err != nil {
			return nil, err
		}
		var out []backend.Upload
		for _, p := range paths {
			file, err := readUpload(p)
			if err != nil {
				return nil, err
			}
			out = append(out, file)
		}
		return out, nil
	}, func(u ggui.UI, files []backend.Upload, err error) {
		if err != nil {
			u.Set(m.SendErr, "Could not attach: "+err.Error())
			return
		}
		take(u, files)
	})
}

// PasteImage attaches a picture pasted into the composer. An edit takes
// no files.
func (m *Model) PasteImage(u ggui.UI, png []byte) {
	if u.Peek(m.Editing).ID.Valid() {
		return
	}
	m.Attach(u, backend.Upload{Name: "image.png", Data: png})
}

// PastePicture attaches the picture on the clipboard, and reports whether
// there was one. A picture goes before words that came with it, as the
// address a browser copies beside a picture, or the cells of a table
// beside their likeness: Discord's own client does the same.
func (m *Model) PastePicture(u ggui.UI) bool {
	if u.Peek(m.Editing).ID.Valid() {
		return false
	}
	picture, ok := clipboardPicture()
	if !ok {
		return false
	}
	m.Attach(u, picture)
	return true
}

// pictureTypes are the pictures taken from the clipboard as they are,
// beside those ggui reads and hands on as PNG.
var pictureTypes = map[string]string{
	"image/webp": "image.webp", "image/avif": "image.avif", "image/tiff": "image.tiff", "image/svg+xml": "image.svg",
}

// clipboardPicture is the picture the clipboard holds. Tests replace the
// clipboard under it.
func clipboardPicture() (backend.Upload, bool) {
	if png, ok := platform.ReadImage(ggui.CurrentClipboard()); ok {
		return backend.Upload{Name: "image.png", Data: png}, true
	}
	data, typ, err := ggwd.ClipboardData(slices.Sorted(maps.Keys(pictureTypes))...)
	if err != nil || len(data) == 0 || pictureTypes[typ] == "" {
		return backend.Upload{}, false
	}
	return backend.Upload{Name: pictureTypes[typ], Data: data}, true
}

// PasteFiles attaches the files on the clipboard, as a file manager
// copies them, and reports whether there were any: a paste of them is not
// one of their names.
func (m *Model) PasteFiles(u ggui.UI) bool {
	paths := clipboardFiles()
	if len(paths) == 0 || u.Peek(m.Editing).ID.Valid() {
		return false
	}
	m.attachFiles(u, func() ([]string, error) { return paths, nil })
	return true
}

// clipboardFiles are the paths of the files the clipboard holds. Tests
// replace it.
var clipboardFiles = func() []string {
	// GNOME's file managers name them in a type of their own as well.
	data, _, err := ggwd.ClipboardData("text/uri-list", "x-special/gnome-copied-files")
	if err != nil {
		return nil
	}
	return filePaths(string(data))
}

// filePaths are the local files among the addresses in list, one to a
// line.
func filePaths(list string) []string {
	var out []string
	for line := range strings.Lines(list) {
		at, err := url.Parse(strings.TrimSpace(line))
		if err == nil && at.Scheme == "file" && (at.Host == "" || at.Host == "localhost") && at.Path != "" {
			out = append(out, at.Path)
		}
	}
	return out
}

// PinMessage pins a message to its channel, or takes it down again.
func (m *Model) PinMessage(u ggui.UI, msg backend.Message, pinned bool) {
	if m.session == nil {
		return
	}
	s, id := m.session, msg.ChannelID
	u.Set(m.SendErr, "")
	u.Async(msg.ID, func(ctx context.Context, message backend.ID) (struct{}, error) {
		ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		return struct{}{}, s.Pin(ctx, id, message, pinned)
	}, func(u ggui.UI, _ struct{}, err error) {
		if err != nil && m.session == s && u.Peek(m.Channel) == id {
			u.Set(m.SendErr, "Pin not changed: "+err.Error())
		}
	})
}

// Pins asks for the pinned messages of the shown channel and hands them,
// or why they did not come, to done.
func (m *Model) Pins(u ggui.UI, done func(ggui.UI, []backend.Message, error)) {
	if m.session == nil {
		return
	}
	s := m.session
	u.Async(u.Peek(m.Channel), func(ctx context.Context, channel backend.ID) ([]backend.Message, error) {
		ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		return s.Pins(ctx, channel)
	}, done)
}

// kindOf is the kind of the shown channel, if channel is the one shown.
// It is for handlers, which run outside the widgets' reads.
func (m *Model) kindOf(channel backend.ID) backend.ChannelKind {
	var kind backend.ChannelKind
	ggui.RunAction(func(u ggui.UI) {
		if cur := u.Peek(m.Current); cur.ID == channel {
			kind = cur.Kind
		}
	})
	return kind
}
