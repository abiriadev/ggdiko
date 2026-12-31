package live

import (
	"context"
	"encoding/json"
	"github.com/diamondburned/arikawa/v3/discord"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// heard waits for an event of type E.
func heard[E backend.Event](t *testing.T, s backend.Session, cause func()) E {
	t.Helper()
	ch := make(chan E, 16)
	defer s.Subscribe(func(ev backend.Event) {
		if e, ok := ev.(E); ok {
			select {
			case ch <- e:
			default:
			}
		}
	})()
	cause()
	select {
	case e := <-ch:
		return e
	case <-time.After(5 * time.Second):
		var zero E
		t.Fatalf("no %T came", zero)
		return zero
	}
}

func TestContacts(t *testing.T) {
	m, s := connectMock(t)
	if got := s.Contacts(); len(got) != 1 || got[0].User.Name != "Marlow" || got[0].Relation != backend.RelationFriend {
		t.Fatalf("contacts = %+v", got)
	}
	heard[backend.RelationsChanged](t, s, func() {
		m.dispatch("RELATIONSHIP_ADD", map[string]any{"id": "103", "type": 3, "user": map[string]any{"id": "103", "username": "hazel"}})
	})
	if got := s.Contacts(); len(got) != 2 || got[0].User.Name != "hazel" || got[0].Relation != backend.RelationIncoming {
		t.Fatalf("contacts = %+v", got)
	}
	heard[backend.RelationsChanged](t, s, func() {
		m.dispatch("RELATIONSHIP_REMOVE", map[string]any{"id": "103", "type": 3})
	})
	if got := s.Contacts(); len(got) != 1 {
		t.Fatalf("contacts = %+v", got)
	}
}

func TestRelationRequests(t *testing.T) {
	m, s := connectMock(t)
	var got []string
	record := func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		text, _ := json.Marshal(body)
		if r.Header.Get("X-Context-Properties") == "" {
			t.Errorf("%s %s says not where it comes from", r.Method, r.URL.Path)
		}
		got = append(got, r.Method+" "+string(text))
		w.WriteHeader(http.StatusNoContent)
	}
	m.handle("POST /api/v9/users/@me/relationships", record)
	m.handle("PUT /api/v9/users/@me/relationships/103", record)
	m.handle("DELETE /api/v9/users/@me/relationships/103", record)
	ctx := context.Background()
	for _, err := range []error{
		s.Befriend(ctx, "hazel", ""),
		s.Befriend(ctx, "hazel", "hi"),
		s.SetRelation(ctx, 103, backend.RelationFriend),
		s.SetRelation(ctx, 103, backend.RelationBlocked),
		s.SetRelation(ctx, 103, backend.RelationNone),
	} {
		if err != nil {
			t.Error(err)
		}
	}
	want := []string{`POST {"discriminator":null,"username":"hazel"}`,
		`POST {"discriminator":null,"note":"hi","username":"hazel"}`, `PUT {}`, `PUT {"type":2}`, `DELETE null`}
	if !slices.Equal(got, want) {
		t.Errorf("asked %q, want %q", got, want)
	}
}

func TestOpenDM(t *testing.T) {
	m, s := connectMock(t)
	m.handle("POST /api/v9/users/@me/channels", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{"id": "3009", "type": 1, "recipients": []any{map[string]any{"id": "103", "username": "hazel"}}})
	})
	ctx := context.Background()
	if id, err := s.OpenDM(ctx, 101); err != nil || id != 3001 {
		t.Errorf("the one there is: %v, %v", id, err) // without a request
	}
	if id, err := s.OpenDM(ctx, 103); err != nil || id != 3009 {
		t.Errorf("a new one: %v, %v", id, err)
	}
	if !slices.ContainsFunc(s.Channels(backend.Home), func(c backend.Channel) bool { return c.ID == 3009 && c.Name == "hazel" }) {
		t.Error("the new one is not listed")
	}
}

func TestProfile(t *testing.T) {
	m, s := connectMock(t)
	m.handle("GET /api/v9/users/101/profile", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("guild_id") != guildID {
			t.Errorf("query = %v", r.URL.Query())
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"user":{"id":"101","username":"marlow","global_name":"Marlow","avatar":null},
			"user_profile":{"bio":"tea","pronouns":"they/them","accent_color":null},
			"guild_member":{"nick":"Mar","roles":["7000"],"joined_at":"2026-01-02T03:04:05.000000+00:00"},
			"guild_member_profile":{"guild_id":"1000","bio":"","pronouns":""},
			"mutual_guilds":[{"id":"1000","nick":null},{"id":"1","nick":null}],"mutual_friends_count":2}`))
	})
	m.handle("GET /api/v9/users/@me/notes/101", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{"note": "owes me a book"})
	})
	p, err := s.Profile(context.Background(), 1000, 101)
	if err != nil {
		t.Fatal(err)
	}
	if p.User.Name != "Mar" || p.Bio != "tea" || p.Pronouns != "they/them" || p.Joined.Year() != 2026 || p.MutualFriends != 2 || p.Note != "owes me a book" ||
		len(p.Mutual) != 1 || p.Mutual[0].Name != "Maple Lodge" || p.Mutual[0].ID != 1000 || !slices.Equal(p.Roles, []backend.Role{{ID: 7000, Name: "maintainers", Color: 0x3498db, Hoist: true}}) {
		t.Errorf("profile = %+v", p)
	}
}

func TestCrowned(t *testing.T) {
	admin := discord.Role{Permissions: discord.PermissionAdministrator}
	hoisted := discord.Role{Hoist: true}
	both := discord.Role{Hoist: true, Permissions: discord.PermissionAdministrator}
	if !crowned([]discord.Role{admin, hoisted}) {
		t.Error("the owner is not marked where no role of administrators has a heading")
	}
	if crowned([]discord.Role{hoisted, both}) {
		t.Error("the owner is marked where the administrators have a heading")
	}
}
