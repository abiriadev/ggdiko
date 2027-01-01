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

// withFileTools puts the buttons for a file of a message over its upper
// right corner while the pointer is on it, as Discord does: over a picture
// in it, and over a card a little out of it.
func withFileTools(m *Model, msg backend.Message, a backend.Attachment, view ggui.Widget) ggui.Widget {
	if m == nil || !msg.ID.Valid() || msg.Forwarded {
		return view
	}
	own := a.ID.Valid() && msg.Author.ID == m.self && !msg.Private
	seen := a.Picture.URL != ""
	saved := (!seen || a.Video) && webLink(a.URL) && !showsText(a)
	var tools []ggui.Widget
	add := func(icon ggui.Widget, name string, act ggui.Action) {
		tools = append(tools, ui.Tooltip(ui.ButtonWith(icon, act).Variant(composeTool).Pad(6).Radius(0).Name(name+" "+a.Name), name))
	}
	if own {
		add(glyph("pencil", 20), "Modify Attachment", func(u ggui.UI) { m.fileDialog(u, msg, a) })
		if len(msg.Attachments) > 1 || msg.Content != "" {
			add(glyph("trash", 20), "Delete", func(u ggui.UI) { m.confirmRemoveFile(u, msg, a) })
		}
	}
	if saved {
		add(lucide.Download.Icon().Size(20), "Download", func(ggui.UI) { _ = platform.OpenURL(a.URL) })
	}
	if len(tools) == 0 {
		return view
	}
	hover := ggui.State(false)
	room, out := ggui.EdgeInsets{Top: 4, Right: 4}, 0.0
	if !seen {
		room, out = ggui.EdgeInsets{}, 8
	}
	bar := func() ggui.Widget {
		return nudged(widget.Align(widget.Box(widget.Row(tools...)).Radius(5).Clip().Fill(theme.Popover)).At(1, 0), out, -out)
	}
	return widget.Within(widget.Stack(view).Over(ggui.If(hover, bar), room)).
		OnHover(func(over bool) { ggui.RunAction(ggui.SetTo(hover, over)) })
}

// setFiles changes the files of a message of the account's.
func (m *Model) setFiles(msg backend.Message, files []backend.Attachment) {
	m.attempt(func(ctx context.Context, s backend.Session) error {
		return s.SetFiles(ctx, msg.ChannelID, msg.ID, files)
	}, func(u ggui.UI, err error) {
		if err != nil {
			u.Set(m.SendErr, sentence(err))
		}
	})
}

func (m *Model) confirmRemoveFile(u ggui.UI, msg backend.Message, a backend.Attachment) {
	m.confirm(u, "Are you sure?", []widget.TextSpan{widget.Span("This will remove this attachment from this message permanently.")}, "Remove Attachment", func(ggui.UI) {
		m.setFiles(msg, slices.DeleteFunc(slices.Clone(msg.Attachments), func(x backend.Attachment) bool { return x.ID == a.ID }))
	})
}

// fileDialog changes what is said of a file that was sent, and whether it
// is covered. What it is called stays.
func (m *Model) fileDialog(u ggui.UI, msg backend.Message, a backend.Attachment) {
	about, spoiler := ggui.State(a.Description), ggui.State(a.Spoiler)
	var parts []ggui.Widget
	if a.Picture.URL != "" {
		w, h := fitWithin(a.Picture.Width, a.Picture.Height, 300, 150)
		parts = append(parts, widget.Padding(widget.Align(pictureWith(a.Picture, a.Name, w, h, false, 0, func(ggui.UI) {})).Left(), 0, 0, 0, 16))
	}
	parts = append(parts, labeled("Filename", widget.Opacity(litFieldOn(nil, 40, inLine(0, 12, widget.Expanded(widget.Text(a.Name).Size(16).Color(theme.MutedFg).NoWrap().Ellipsis()))), .5)))
	if a.Picture.URL != "" && !a.Video {
		parts = append(parts, labeled("Description (Alt Text)", altField(about)))
	}
	parts = append(parts, spoilerCheck(spoiler))
	var shown ggui.OverlayHandle
	shown = modal{
		title: "Modify Attachment", body: widget.Column(parts...).Gap(16).Stretch(),
		buttons: []*ui.ButtonWidget{
			ui.Button("Cancel", func(ggui.UI) { shown.Dismiss() }).Secondary(),
			ui.Button("Save", func(u ggui.UI) {
				shown.Dismiss()
				files := slices.Clone(msg.Attachments)
				for i := range files {
					if files[i].ID == a.ID {
						files[i].Description, files[i].Spoiler = strings.TrimSpace(u.Peek(about)), u.Peek(spoiler)
					}
				}
				m.setFiles(msg, files)
			}),
		},
	}.show(u)
}

// withEmbedCross puts a cross beside a preview of a link under the pointer,
// for those who may take the previews off the message. With Shift held it
// does not ask.
func withEmbedCross(m *Model, msg backend.Message, view ggui.Widget) ggui.Widget {
	if m == nil || !msg.ID.Valid() || msg.Forwarded || msg.Private || msg.Author.ID != m.self && !m.rightsTo(msg).clear {
		return view
	}
	hover, shift := ggui.State(false), false
	hide := func(ggui.UI) {
		m.attempt(func(ctx context.Context, s backend.Session) error { return s.HideEmbeds(ctx, msg) }, func(u ggui.UI, err error) {
			if err != nil {
				u.Set(m.SendErr, sentence(err))
			}
		})
	}
	cross := ui.ButtonWith(lucide.X.Icon().Size(16), func(u ggui.UI) {
		if shift {
			hide(u)
			return
		}
		var shown ggui.OverlayHandle
		shown = modal{
			title: "Are you sure?", near: true, sure: true,
			body: widget.Column(
				widget.Text("This will remove all embeds on this message for everyone.").Size(16).LineHeight(1.25),
				widget.Text("Hold shift when clearing embeds to skip this modal.").Size(16).LineHeight(1.25).Color(theme.MutedFg),
			).Gap(12).Stretch(),
			buttons: []*ui.ButtonWidget{
				ui.Button("Cancel", func(ggui.UI) { shown.Dismiss() }).Secondary(),
				ui.Button("Remove All Embeds", func(ggui.UI) {
					shown.Dismiss()
					m.port.Post(hide)
				}).Destructive(),
			},
		}.show(u)
	}).Variant(composeTool).Pad(2).Radius(4).Name("Remove all embeds")
	return widget.Within(widget.Stack(widget.Padding(view, 0, 20, 0, 0)).Over(ggui.If(hover, func() ggui.Widget {
		return nudged(widget.Align(widget.Pointer(cross).OnMove(func(ev ggui.PointerEvent) { shift = ev.Mods.Shift })).At(1, 0), 0, -2)
	}))).
		OnHover(func(over bool) { ggui.RunAction(ggui.SetTo(hover, over)) })
}
