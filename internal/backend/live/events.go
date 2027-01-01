package live

import (
	"context"
	"slices"
	"time"

	"github.com/diamondburned/arikawa/v3/api"
	"github.com/diamondburned/arikawa/v3/discord"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// How an event is held, and how far along it is, by Discord's numbers.
const (
	eventInVoice, eventElsewhere = 2, 3
	eventActive, eventOver       = 2, 3
)

func (s *Session) Events(ctx context.Context, guild backend.ID) ([]backend.GuildEvent, error) {
	var list []struct {
		ID          discord.Snowflake `json:"id"`
		Name        string            `json:"name"`
		Description string            `json:"description"`
		Start       time.Time         `json:"scheduled_start_time"`
		End         *time.Time        `json:"scheduled_end_time"`
		Channel     discord.ChannelID `json:"channel_id"`
		Meta        *struct {
			Location string `json:"location"`
		} `json:"entity_metadata"`
		Rule  *eventRule `json:"recurrence_rule"`
		Apart []struct {
			ID     discord.Snowflake `json:"event_exception_id"`
			Called bool              `json:"is_canceled"`
		} `json:"guild_scheduled_event_exceptions"`
		Count   int           `json:"user_count"`
		Status  int           `json:"status"`
		Image   string        `json:"image"`
		Creator *discord.User `json:"creator"`
	}
	if err := s.ask(ctx, &list, "GET", guildPath(guild)+"/scheduled-events?with_user_count=true", nil); err != nil {
		return nil, err
	}
	// Which of them the account is interested in is asked apart. Without
	// the answer the events still show.
	var mine []struct {
		Event discord.Snowflake `json:"guild_scheduled_event_id"`
	}
	_ = s.ask(ctx, &mine, "GET", api.EndpointUsers+"@me/scheduled-events?guild_ids="+guild.String(), nil)
	out := make([]backend.GuildEvent, len(list))
	for i, e := range list {
		ev := backend.GuildEvent{
			ID: backend.ID(e.ID), Name: e.Name, Description: e.Description, Start: e.Start, Channel: idOf(e.Channel),
			Interested: e.Count, Live: e.Status == eventActive,
			Going: slices.ContainsFunc(mine, func(m struct {
				Event discord.Snowflake `json:"guild_scheduled_event_id"`
			}) bool {
				return m.Event == e.ID
			}),
		}
		if e.End != nil {
			ev.End = *e.End
		}
		ev.Repeat = e.Rule.repeat()
		for _, x := range e.Apart {
			if x.Called {
				// Such an ID is the time the event would have started.
				ev.Skipped = append(ev.Skipped, x.ID.Time())
			}
		}
		if e.Meta != nil {
			ev.Where = e.Meta.Location
		}
		if e.Image != "" {
			ev.ImageURL = cdn + "guild-events/" + e.ID.String() + "/" + e.Image + ".png?size=512"
		}
		if e.Creator != nil {
			ev.By = s.user(*e.Creator, discord.GuildID(guild))
		}
		out[i] = ev
	}
	slices.SortFunc(out, func(a, b backend.GuildEvent) int { return a.Start.Compare(b.Start) })
	return out, nil
}

// eventRule is how Discord writes how often an event comes again. Its
// weekdays count from Monday, as 0, and are those of the time in UTC.
type eventRule struct {
	Start     time.Time `json:"start"`
	Frequency int       `json:"frequency"`
	Interval  int       `json:"interval"`
	Weekdays  []int     `json:"by_weekday"`
	Nth       []struct {
		N   int `json:"n"`
		Day int `json:"day"`
	} `json:"by_n_weekday"`
}

// The frequencies of a rule, by Discord's numbers.
const (
	everyYear = iota
	everyMonth
	everyWeek
	everyDay
)

func (r *eventRule) repeat() backend.EventRepeat {
	switch {
	case r == nil:
		return backend.RepeatNever
	case r.Frequency == everyWeek && r.Interval == 1:
		return backend.RepeatWeekly
	case r.Frequency == everyWeek && r.Interval == 2:
		return backend.RepeatFortnightly
	case r.Frequency == everyMonth && len(r.Nth) == 1:
		return backend.RepeatMonthly
	case r.Frequency == everyYear:
		return backend.RepeatYearly
	case r.Frequency == everyDay && len(r.Weekdays) == 5:
		return backend.RepeatWorkdays
	case r.Frequency == everyDay && len(r.Weekdays) == 0:
		return backend.RepeatDaily
	}
	return backend.RepeatOther
}

// ruleOf is the rule of an event, or nil for one that is held once.
func ruleOf(e backend.GuildEvent) any {
	at := e.Start.UTC()
	day := (int(at.Weekday()) + 6) % 7
	rule := map[string]any{"start": at.Format(time.RFC3339), "interval": 1}
	switch e.Repeat {
	case backend.RepeatWeekly, backend.RepeatFortnightly:
		rule["frequency"], rule["by_weekday"] = everyWeek, []int{day}
		if e.Repeat == backend.RepeatFortnightly {
			rule["interval"] = 2
		}
	case backend.RepeatMonthly:
		rule["frequency"] = everyMonth
		rule["by_n_weekday"] = []any{map[string]int{"n": backend.NthWeekday(at), "day": day}}
	case backend.RepeatYearly:
		rule["frequency"], rule["by_month"], rule["by_month_day"] = everyYear, []int{int(at.Month())}, []int{at.Day()}
	case backend.RepeatDaily:
		rule["frequency"] = everyDay
	case backend.RepeatWorkdays:
		// Monday here may be Sunday or Tuesday there.
		shift := day - (int(e.Start.Weekday())+6)%7
		days := make([]int, 5)
		for i := range days {
			days[i] = (i + shift + 7) % 7
		}
		rule["frequency"], rule["by_weekday"] = everyDay, days
	default:
		return nil
	}
	return rule
}

func (s *Session) SetInterested(ctx context.Context, guild, event backend.ID, on bool) error {
	method := "DELETE"
	if on {
		method = "PUT"
	}
	return s.ask(ctx, nil, method, guildPath(guild)+"/scheduled-events/"+event.String()+"/users/@me", nil)
}

// eventBody is an event as Discord takes a new one.
func eventBody(e backend.GuildEvent) map[string]any {
	body := map[string]any{
		"name": e.Name, "description": e.Description, "privacy_level": 2,
		"scheduled_start_time": e.Start.UTC().Format(time.RFC3339),
	}
	// A rule of another kind than can be written here is left as it is.
	if e.Repeat != backend.RepeatOther {
		body["recurrence_rule"] = ruleOf(e)
	}
	if len(e.Cover) > 0 {
		body["image"] = inline(e.Cover)
	}
	if e.Channel.Valid() {
		body["entity_type"], body["channel_id"] = eventInVoice, e.Channel.String()
		body["entity_metadata"], body["scheduled_end_time"] = nil, nil
		return body
	}
	body["entity_type"], body["channel_id"] = eventElsewhere, nil
	body["entity_metadata"] = map[string]any{"location": e.Where}
	body["scheduled_end_time"] = e.End.UTC().Format(time.RFC3339)
	return body
}

func (s *Session) CreateEvent(ctx context.Context, guild backend.ID, e backend.GuildEvent) (backend.ID, error) {
	var made struct {
		ID discord.Snowflake `json:"id"`
	}
	err := s.ask(ctx, &made, "POST", guildPath(guild)+"/scheduled-events", eventBody(e))
	return backend.ID(made.ID), err
}

func (s *Session) EditEvent(ctx context.Context, guild backend.ID, e backend.GuildEvent) error {
	return s.ask(ctx, nil, "PATCH", guildPath(guild)+"/scheduled-events/"+e.ID.String(), eventBody(e))
}

func (s *Session) StartEvent(ctx context.Context, guild, event backend.ID) error {
	return s.setEvent(ctx, guild, event, eventActive)
}

func (s *Session) EndEvent(ctx context.Context, guild, event backend.ID) error {
	return s.setEvent(ctx, guild, event, eventOver)
}

func (s *Session) setEvent(ctx context.Context, guild, event backend.ID, status int) error {
	return s.ask(ctx, nil, "PATCH", guildPath(guild)+"/scheduled-events/"+event.String(), map[string]any{"status": status})
}

func (s *Session) EventPeople(ctx context.Context, guild, event backend.ID) ([]backend.User, error) {
	var list []struct {
		User discord.User `json:"user"`
	}
	if err := s.ask(ctx, &list, "GET", guildPath(guild)+"/scheduled-events/"+event.String()+"/users?limit=100&with_member=true", nil); err != nil {
		return nil, err
	}
	out := make([]backend.User, len(list))
	for i, p := range list {
		out[i] = s.user(p.User, discord.GuildID(guild))
	}
	return out, nil
}

func (s *Session) CancelEvent(ctx context.Context, guild, event backend.ID) error {
	return s.ask(ctx, nil, "DELETE", guildPath(guild)+"/scheduled-events/"+event.String(), nil)
}

func (s *Session) SkipEvent(ctx context.Context, guild, event backend.ID, at time.Time) error {
	return s.ask(ctx, nil, "POST", guildPath(guild)+"/scheduled-events/"+event.String()+"/exceptions", map[string]any{
		"original_scheduled_start_time": at.UTC().Format(time.RFC3339), "is_canceled": true,
	})
}
