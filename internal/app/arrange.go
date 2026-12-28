package app

import (
	"context"
	"slices"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// grip is the handle a row is dragged by.
func grip(name string) ggui.Widget {
	return widget.ReorderHandle(widget.Padding(lucide.GripVertical.Icon().Size(16).Color(theme.MutedFg), 6, 4)).Name("Move " + name)
}

// reorderRolesDialog changes which role outranks which, among those below
// the account's own.
func (m *Model) reorderRolesDialog(u ggui.UI, guild backend.ID) {
	if m.session == nil {
		return
	}
	was := slices.DeleteFunc(m.session.Roles(guild), func(r backend.Role) bool { return !r.Below })
	list := ggui.State(was).WithEqual(slices.Equal[[]backend.Role])
	ids := func(roles []backend.Role) []backend.ID {
		out := make([]backend.ID, len(roles))
		for i, r := range roles {
			out[i] = r.ID
		}
		return out
	}
	m.ask(u, question{
		title: "Reorder Roles", width: 480, button: "Save Order",
		body: widget.Column(
			ui.Caption("Drag a role up to have it outrank those under it. Roles above yours are not here."),
			widget.Reorderable(list, func(r backend.Role) backend.ID { return r.ID }, func(it widget.EachItem[backend.Role]) ggui.Widget {
				return ggui.View(it.Value, func(r backend.Role) ggui.Widget {
					return widget.Row(grip(r.Name), roleDot(r.Color), widget.Expanded(widget.Text(r.Name).NoWrap().Ellipsis())).
						Gap(8).Align(widget.AlignCenter)
				})
			}).Handles().Stretch(),
		).Gap(12).Stretch(),
		held: func(r ggui.Read) bool { return slices.Equal(ids(r.Get(list)), ids(was)) },
		submit: func(u ggui.UI) func(context.Context, backend.Session) error {
			order := ids(u.Peek(list))
			return func(ctx context.Context, s backend.Session) error { return s.MoveRoles(ctx, guild, order) }
		},
	})
}

// spot is a channel or a category in the list that is being put in order.
type spot struct {
	id, parent backend.ID
	name       string
	kind       backend.ChannelKind
}

func (s spot) category() bool { return s.kind == backend.KindCategory }

// tidy gives each channel the category it is listed under, and puts those
// to speak in after those to write in, as Discord shows them.
func tidy(list []spot) []spot {
	out := slices.Clone(list)
	speaks := func(s spot) bool { return s.kind == backend.KindVoice || s.kind == backend.KindStage }
	var in backend.ID
	start := 0
	sort := func(end int) {
		slices.SortStableFunc(out[start:end], func(a, b spot) int {
			switch {
			case speaks(a) == speaks(b):
				return 0
			case speaks(b):
				return -1
			}
			return 1
		})
	}
	for i := range out {
		if out[i].category() {
			sort(i)
			in, start = out[i].id, i+1
			continue
		}
		out[i].parent = in
	}
	sort(len(out))
	return out
}

// regroup puts the categories of a list in an order, each with its
// channels.
func regroup(list []spot, categories []spot) []spot {
	var out []spot
	for _, s := range list {
		if !s.category() && !s.parent.Valid() {
			out = append(out, s)
		}
	}
	for _, c := range categories {
		out = append(out, c)
		for _, s := range list {
			if !s.category() && s.parent == c.id {
				out = append(out, s)
			}
		}
	}
	return out
}

func categoriesOf(list []spot) []spot {
	return slices.DeleteFunc(slices.Clone(list), func(s spot) bool { return !s.category() })
}

// reorderChannelsDialog moves channels, also from category to category,
// and categories.
func (m *Model) reorderChannelsDialog(u ggui.UI, guild backend.ID) {
	if m.session == nil {
		return
	}
	var was []spot
	for _, c := range m.session.Channels(guild) {
		if c.Kind != backend.KindThread {
			was = append(was, spot{c.ID, c.ParentID, c.Name, c.Kind})
		}
	}
	was = tidy(was)
	list := ggui.State(was).WithEqual(slices.Equal[[]spot])
	key := func(s spot) backend.ID { return s.id }
	channels := func() ggui.Widget {
		moved := ggui.Bind(func(r ggui.Read) []spot { return r.Get(list) }, func(u ggui.UI, next []spot) { u.Set(list, tidy(next)) })
		return widget.Reorderable(moved, key, func(it widget.EachItem[spot]) ggui.Widget {
			return ggui.View(it.Value, func(s spot) ggui.Widget {
				if s.category() {
					return widget.Padding(ui.Caption(s.name).NoWrap().Ellipsis(), 10, 0, 2, 4)
				}
				return widget.Row(grip(s.name), channelIcon(s.kind).Size(16).Color(theme.MutedFg), widget.Expanded(widget.Text(s.name).NoWrap().Ellipsis())).
					Gap(8).Align(widget.AlignCenter)
			})
		}).Handles().Stretch()
	}
	categories := func() ggui.Widget {
		moved := ggui.Bind(func(r ggui.Read) []spot { return categoriesOf(r.Get(list)) },
			func(u ggui.UI, next []spot) { u.Set(list, regroup(u.Peek(list), next)) })
		return widget.Reorderable(moved, key, func(it widget.EachItem[spot]) ggui.Widget {
			return ggui.View(it.Value, func(s spot) ggui.Widget {
				return widget.Row(grip(s.name), widget.Expanded(widget.Text(s.name).NoWrap().Ellipsis())).Gap(8).Align(widget.AlignCenter)
			})
		}).Handles().Stretch()
	}
	parts := []ggui.Widget{}
	byCategory := ggui.State(false)
	if len(categoriesOf(was)) > 1 {
		parts = append(parts, ui.ToggleGroup(byCategory).Options([]bool{false, true}).Outline().Size(ui.ButtonSmall).Name("What to move").
			Format(func(v bool) string {
				if v {
					return "Categories"
				}
				return "Channels"
			}))
	}
	parts = append(parts, ggui.View(byCategory, func(on bool) ggui.Widget {
		if on {
			return widget.Column(ui.Caption("A category takes its channels with it."), categories()).Gap(8).Stretch()
		}
		return widget.Column(ui.Caption("Drag a channel into the category it should be in. It keeps its own permissions."), channels()).Gap(8).Stretch()
	}))
	m.ask(u, question{
		title: "Reorder Channels", width: 480, button: "Save Order",
		body: widget.Column(parts...).Gap(12).Stretch(),
		held: func(r ggui.Read) bool { return slices.Equal(r.Get(list), was) },
		submit: func(u ggui.UI) func(context.Context, backend.Session) error {
			var order []backend.Place
			for _, s := range u.Peek(list) {
				order = append(order, backend.Place{ID: s.id, Parent: s.parent})
			}
			return func(ctx context.Context, s backend.Session) error { return s.MoveChannels(ctx, guild, order) }
		},
	})
}

// nicknameDialog changes what a member is called in a server.
func (m *Model) nicknameDialog(u ggui.UI, g backend.Guild, who backend.User, now string, after func()) {
	if m.session == nil {
		return
	}
	field := backend.Field{ID: "nick", Label: "Nickname", Description: "Only for " + g.Name + ". Leave it empty to have none.",
		Kind: backend.FieldText, MaxLength: 32, Placeholder: who.Username}
	if now != "" {
		field.Values = []string{now}
	}
	title := "Nickname of " + who.Name
	if who.ID == m.self {
		title = "Your Nickname"
	}
	m.present(u, sheet{
		title: title, button: "Save", fields: []backend.Field{field},
		submit: func(ctx context.Context, s backend.Session, a backend.Answers) error {
			return s.SetNickname(ctx, g.ID, who.ID, answered(a, "nick"))
		},
		after: func(ggui.UI) {
			if after != nil {
				after()
			}
		},
	})
}
