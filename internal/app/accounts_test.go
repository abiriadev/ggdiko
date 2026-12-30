package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/ironpark/ggui"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/backend/fake"
)

func TestAccounts(t *testing.T) {
	h := ready(t, desktop)
	ctx := context.Background()
	mine, other := fake.DemoMe.ID, backend.ID(900)
	h.others = map[string]*fake.Session{"other-token": fake.New(backend.User{ID: other, Name: "Juniper Two", Username: "june_two", AvatarURL: "demo:forest"})}

	// The token an earlier version kept has moved to its account.
	if got, _ := h.tokens.Get(ctx, accountKey+mine.String()); got != goodToken {
		t.Errorf("the account's token = %q", got)
	}
	if _, err := h.tokens.Get(ctx, tokenKey); err == nil {
		t.Error("the old entry is still there")
	}
	h.p.Do(func(u ggui.UI) { u.Set(h.m.Draft, "for my eyes only") })
	h.p.Do(h.m.AddAccount)
	h.named("Continue as June")
	h.shot("login-accounts", desktop)
	h.p.Set(h.m.TokenDraft, "other-token")
	h.p.Tap("Sign in")
	h.wait("the other account", func() bool { return h.p.Read(h.m.Phase) == PhaseReady && h.p.Read(h.m.Me).ID == other })
	if got := h.p.Read(h.m.Draft); got != "" {
		t.Errorf("the draft of the first account is there: %q", got)
	}
	if list := (&vault{store: h.tokens}).list(ctx); len(list) != 2 || list[0].ID != other || list[1].ID != mine {
		t.Errorf("kept accounts = %+v", list)
	}

	h.p.Do(func(u ggui.UI) { h.m.SwitchAccount(u, mine) })
	h.wait("the first account", func() bool { return h.p.Read(h.m.Phase) == PhaseReady && h.p.Read(h.m.Me).ID == mine })
	h.p.Tap("Account")
	h.named("Switch Account")
	h.p.Tap("Switch Account")
	h.named("Juniper Two (june_two)")
	h.shot("switch-account", desktop)
	h.p.Tap("Juniper Two (june_two)")
	h.wait("the other account", func() bool { return h.p.Read(h.m.Phase) == PhaseReady && h.p.Read(h.m.Me).ID == other })

	// Signing out forgets this account and leaves the other.
	h.p.Do(h.m.Logout)
	h.wait("the token to go", func() bool { _, err := h.tokens.Get(ctx, accountKey+other.String()); return err != nil })
	if list := h.p.Read(h.m.Accounts); len(list) != 1 || list[0].ID != mine {
		t.Errorf("accounts = %+v", list)
	}
	h.p.Tap("Continue as June")
	h.wait("the first account", func() bool { return h.p.Read(h.m.Phase) == PhaseReady && h.p.Read(h.m.Me).ID == mine })
}

func TestDemoOpensSignedIn(t *testing.T) {
	var m *Model
	p := ggui.ProbeBuilder(func() ggui.Widget {
		return Mount(func(context.Context, string) (backend.Session, error) { return fake.Demo(demoNow), nil }, DemoTokens(), "", func(x *Model) { m = x })
	}, desktop)
	defer p.Close()
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		p.Frame()
		if p.Read(m.Phase) == PhaseReady {
			return
		}
	}
	t.Errorf("the demo is at phase %v", p.Read(m.Phase))
}

// lockedStore is a keychain that cannot be read for now.
type lockedStore struct {
	memTokens
	locked bool
}

func (l *lockedStore) Get(ctx context.Context, key string) (string, error) {
	if l.locked {
		return "", errors.New("locked")
	}
	return l.memTokens.Get(ctx, key)
}

func TestVault(t *testing.T) {
	ctx := context.Background()
	store := &lockedStore{}
	v := &vault{store: store}
	for id := backend.ID(1); id <= maxAccounts+1; id++ {
		v.keep(ctx, Account{ID: id}, "token "+id.String())
	}
	if list := v.list(ctx); len(list) != maxAccounts || list[0].ID != maxAccounts+1 {
		t.Errorf("accounts = %+v", list)
	}
	if _, err := store.Get(ctx, accountKey+"1"); err == nil {
		t.Error("the token of the account dropped is still there")
	}

	// A keychain that would not say what it holds is not written over.
	store.locked = true
	v = &vault{store: store}
	v.keep(ctx, Account{ID: 50}, "new")
	if got, err := v.token(ctx, 50); got != "new" || err != nil {
		t.Errorf("token = %q, %v", got, err)
	}
	store.locked = false
	if list := v.list(ctx); len(list) != maxAccounts+1 || list[0].ID != 50 {
		t.Errorf("accounts once unlocked = %+v", list)
	}
}
