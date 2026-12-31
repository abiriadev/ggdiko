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
