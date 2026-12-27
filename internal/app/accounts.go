package app

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/widget"
	"github.com/ironpark/keychain"

	"github.com/abiriadev/ggdiko/internal/backend"
)

const (
	// accountsKey names the list of accounts in the keychain, and
	// accountKey with an account's ID its token. Each token has an entry
	// of its own, since some keychains bound how much one holds.
	accountsKey = "discord-accounts"
	accountKey  = "discord-token-"
	// tokenKey named the one token kept before there were several
	// accounts. It is read once and moved.
	tokenKey = "discord-token"
	// maxAccounts is how many accounts are kept, as many as Discord's own
	// client does.
	maxAccounts = 5
)

// Account is a Discord account whose token is kept.
type Account struct {
	ID        backend.ID `json:"id"`
	Name      string     `json:"name"`
	Username  string     `json:"username"`
	AvatarURL string     `json:"avatar,omitempty"`
}

// vault keeps the accounts and their tokens, the one used last first. The
// keychain may not be there (a headless session): what it does not take is
// still known until the client closes. Its calls may block.
type vault struct {
	store TokenStore

	mu       sync.Mutex
	loaded   bool // whether the keychain said what it has
	accounts []Account
	tokens   map[backend.ID]string
}

func (v *vault) load(ctx context.Context) {
	if v.loaded {
		return
	}
	if v.tokens == nil {
		v.tokens = map[backend.ID]string{}
	}
	text, err := v.store.Get(ctx, accountsKey)
	if err == nil {
		var old []Account
		_ = json.Unmarshal([]byte(text), &old)
		for _, a := range old {
			if !slices.ContainsFunc(v.accounts, func(o Account) bool { return o.ID == a.ID }) {
				v.accounts = append(v.accounts, a)
			}
		}
	}
	v.loaded = err == nil || errors.Is(err, keychain.ErrNotFound)
}

func (v *vault) save(ctx context.Context) {
	if !v.loaded {
		return // it would write over accounts that could not be read
	}
	if len(v.accounts) == 0 {
		_ = v.store.Delete(ctx, accountsKey)
		return
	}
	if text, err := json.Marshal(v.accounts); err == nil {
		_ = v.store.Set(ctx, accountsKey, string(text))
	}
}

func (v *vault) list(ctx context.Context) []Account {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.load(ctx)
	return slices.Clone(v.accounts)
}

// token is an account's token, or with no ID the one an earlier version
// of the client kept.
func (v *vault) token(ctx context.Context, id backend.ID) (string, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.load(ctx)
	if !id.Valid() {
		return v.store.Get(ctx, tokenKey)
	}
	if t, ok := v.tokens[id]; ok {
		return t, nil
	}
	return v.store.Get(ctx, accountKey+id.String())
}

// keep remembers an account as the one used last.
func (v *vault) keep(ctx context.Context, a Account, token string) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.load(ctx)
	v.accounts = slices.DeleteFunc(v.accounts, func(o Account) bool { return o.ID == a.ID })
	v.accounts = slices.Insert(v.accounts, 0, a)
	for len(v.accounts) > maxAccounts {
		v.drop(ctx, v.accounts[maxAccounts].ID)
	}
	v.tokens[a.ID] = token
	err := v.store.Set(ctx, accountKey+a.ID.String(), token)
	v.save(ctx)
	if err == nil {
		_ = v.store.Delete(ctx, tokenKey)
	}
}

// forget drops an account and its token, or with no ID the token of an
// earlier version.
func (v *vault) forget(ctx context.Context, id backend.ID) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.load(ctx)
	if !id.Valid() {
		_ = v.store.Delete(ctx, tokenKey)
		return
	}
	v.drop(ctx, id)
	v.save(ctx)
}

func (v *vault) drop(ctx context.Context, id backend.ID) {
	v.accounts = slices.DeleteFunc(v.accounts, func(o Account) bool { return o.ID == id })
	delete(v.tokens, id)
	_ = v.store.Delete(ctx, accountKey+id.String())
}

// keychainTimeout bounds a wait for the keychain, which may ask the user
// to unlock it.
const keychainTimeout = 5 * time.Second

// Start signs in with the account used last, or shows the login screen.
func (m *Model) Start(u ggui.UI) {
	v := m.vault
	type kept struct {
		accounts []Account
		token    string
	}
	u.Async(struct{}{}, func(ctx context.Context, _ struct{}) (kept, error) {
		ctx, cancel := context.WithTimeout(ctx, keychainTimeout)
		defer cancel()
		k := kept{accounts: v.list(ctx)}
		var err error
		k.token, err = v.token(ctx, first(k.accounts).ID)
		return k, err
	}, func(u ggui.UI, k kept, err error) {
		if u.Peek(m.Phase) != PhaseStarting {
			return
		}
		u.Set(m.Accounts, k.accounts)
		if err != nil || k.token == "" {
			u.Set(m.Phase, PhaseLogin)
			return
		}
		m.signIn(u, k.token, first(k.accounts).ID)
	})
}

func first(accounts []Account) Account {
	if len(accounts) == 0 {
		return Account{}
	}
	return accounts[0]
}

// signIn connects with a token: the one kept for the account id, or with
// none one of an account yet to be known.
func (m *Model) signIn(u ggui.UI, token string, id backend.ID) {
	u.Set(m.LoginErr, "")
	u.Set(m.Phase, PhaseConnecting)
	connect, v := m.connect, m.vault
	type signedIn struct {
		session  backend.Session
		accounts []Account
	}
	u.Async(token, func(ctx context.Context, token string) (signedIn, error) {
		ctx, cancel := context.WithTimeout(ctx, connectTimeout)
		defer cancel()
		s, err := connect(ctx, token)
		if errors.Is(err, backend.ErrBadToken) {
			v.forget(ctx, id)
		} else if err == nil {
			me := s.Me()
			v.keep(ctx, Account{ID: me.ID, Name: me.Name, Username: me.Username, AvatarURL: me.AvatarURL}, token)
		}
		return signedIn{s, v.list(ctx)}, err
	}, func(u ggui.UI, in signedIn, err error) {
		if u.Peek(m.Phase) != PhaseConnecting {
			if in.session != nil {
				in.session.Close()
			}
			return
		}
		u.Set(m.Accounts, in.accounts)
		switch {
		case errors.Is(err, backend.ErrBadToken):
			u.Set(m.LoginErr, "Discord refused this token. Check it and try again.")
			u.Set(m.Phase, PhaseLogin)
		case err != nil:
			u.Set(m.LoginErr, "Could not connect: "+err.Error())
			u.Set(m.Phase, PhaseLogin)
		default:
			m.attach(u, in.session)
		}
	})
}

// SwitchAccount leaves the account signed in, if any, for another whose
// token is kept.
func (m *Model) SwitchAccount(u ggui.UI, id backend.ID) {
	if m.session != nil && m.self == id {
		return
	}
	m.detach(u)
	u.Set(m.LoginErr, "")
	u.Set(m.Phase, PhaseConnecting)
	v := m.vault
	u.Async(id, func(ctx context.Context, id backend.ID) (string, error) {
		ctx, cancel := context.WithTimeout(ctx, keychainTimeout)
		defer cancel()
		return v.token(ctx, id)
	}, func(u ggui.UI, token string, err error) {
		if err != nil || token == "" {
			u.Set(m.LoginErr, "The keychain does not have this account's token. Paste it to sign in again.")
			u.Set(m.Phase, PhaseLogin)
			return
		}
		m.signIn(u, token, id)
	})
}

// AddAccount leaves the account signed in for the login screen. Its token
// is kept, to come back to.
func (m *Model) AddAccount(u ggui.UI) {
	m.detach(u)
	u.Set(m.LoginErr, "")
}

// Logout ends the session and forgets the account's token.
func (m *Model) Logout(u ggui.UI) {
	id := m.self
	m.detach(u)
	u.Set(m.LoginErr, "")
	m.ForgetAccount(u, id)
}

// ForgetAccount drops an account's token from this computer.
func (m *Model) ForgetAccount(u ggui.UI, id backend.ID) {
	u.Set(m.Accounts, slices.DeleteFunc(slices.Clone(u.Peek(m.Accounts)), func(a Account) bool { return a.ID == id }))
	v := m.vault
	// Not begun by the button pressed: it goes, and would take the work
	// with it.
	m.port.Post(func(u ggui.UI) {
		u.Async(id, func(ctx context.Context, id backend.ID) (struct{}, error) {
			v.forget(ctx, id)
			return struct{}{}, nil
		}, func(ggui.UI, struct{}, error) {})
	})
}

// accountEntry is the submenu that changes the account.
func accountEntry(m *Model, accounts []Account, me backend.ID) ui.MenuEntry {
	var entries []ui.MenuEntry
	for _, a := range accounts {
		if a.ID != me {
			entries = append(entries, ui.MenuItem(a.Name+" ("+a.Username+")", func(ggui.UI) {
				m.port.Post(func(u ggui.UI) { m.SwitchAccount(u, a.ID) })
			}).Leading(picture(a.AvatarURL, a.Name, 20, 10)))
		}
	}
	if len(entries) > 0 {
		entries = append(entries, ui.MenuSeparator())
	}
	entries = append(entries, ui.MenuItem("Add Account", func(ggui.UI) { m.port.Post(m.AddAccount) }).
		Leading(lucide.UserPlus.Icon().Size(16)))
	return ui.Submenu("Switch Account", entries...).Leading(lucide.Users.Icon().Size(16))
}

// keptAccounts lists on the login screen the accounts to go on with.
func keptAccounts(m *Model, busy ggui.Readable[bool]) ggui.Widget {
	return ggui.View(m.Accounts, func(accounts []Account) ggui.Widget {
		if len(accounts) == 0 {
			return ggui.Empty()
		}
		rows := []ggui.Widget{ui.Caption("Continue as")}
		for _, a := range accounts {
			face := widget.Row(
				picture(a.AvatarURL, a.Name, 32, 16),
				widget.Expanded(widget.Column(
					widget.Text(a.Name).NoWrap().Ellipsis(),
					ui.Caption(a.Username).NoWrap().Ellipsis(),
				).Stretch()),
			).Gap(8).Align(widget.AlignCenter)
			rows = append(rows, widget.Row(
				widget.Expanded(ui.ButtonWith(face, func(u ggui.UI) { m.SwitchAccount(u, a.ID) }).
					Outline().Start().Pad(6, 8).Name("Continue as "+a.Name).BindDisabled(busy)),
				ui.Tooltip(ui.ButtonWith(lucide.X.Icon().Size(16), func(u ggui.UI) { m.ForgetAccount(u, a.ID) }).
					Ghost().Size(ui.ButtonIconSmall).Name("Forget "+a.Name).BindDisabled(busy), "Forget this account"),
			).Gap(4).Align(widget.AlignCenter))
		}
		return widget.Column(append(rows, ui.Divider(), ui.Caption("Or sign in to another"))...).Gap(8).Stretch()
	})
}

// DemoTokens is a store in memory that has a token already, for a client
// that opens signed in and leaves nothing behind.
func DemoTokens() TokenStore {
	store := keychain.Scope(keychain.NewMemory(), "demo")
	_ = store.Set(context.Background(), tokenKey, "demo")
	return store
}
