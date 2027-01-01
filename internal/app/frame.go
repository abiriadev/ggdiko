package app

import (
	"image/color"
	"time"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// The looks of the buttons that are an icon alone. Those of a channel's
// header change their color under the pointer and have no ground; those
// of the title bar and beside the account have one.
var (
	toolLook = buttonLook("tool", func(t *theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Label: t.MutedFg, HoverLabel: subtleColor}
	})
	toolOn = buttonLook("tool-on", func(*theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Label: strongColor, HoverLabel: subtleColor}
	})
	titleTool = buttonLook("title-tool", func(t *theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Hover: rowTint, Label: t.MutedFg, HoverLabel: strongColor}
	})
	panelTool = buttonLook("panel-tool", func(*theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Hover: hoveredFill, Label: subtleColor, HoverLabel: strongColor}
	})
	// The microphone and the speaker, with what opens their devices, are
	// a little brighter under the pointer than the way to the settings.
	soundTool = buttonLook("sound-tool", func(t *theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Hover: t.SidebarAccent, Label: subtleColor, HoverLabel: strongColor}
	})
	panelStopped = buttonLook("panel-stopped", func(*theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Fill: stoppedTint, Hover: stoppedHover, Label: stoppedInk, HoverLabel: stoppedInk}
	})
	// railLook is an entry of the rail that is not a picture: it takes
	// Discord's own color under the pointer, as it does while it is shown.
	railLook = buttonLook("rail", func(*theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Fill: rowTint, Hover: blurple, Label: theme.Fg, HoverLabel: badgeText}
	})
	railShown = buttonLook("rail-shown", func(*theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Fill: blurple, Hover: blurple, Label: badgeText, HoverLabel: badgeText}
	})
	nameLook = buttonLook("name", func(*theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Hover: rowTint, Label: strongColor, HoverLabel: strongColor}
	})
	// nameHeld is nameLook while what it opens is open.
	nameHeld = buttonLook("name-held", func(*theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Fill: rowTint, Hover: rowTint, Label: strongColor, HoverLabel: strongColor}
	})
	rowTool = buttonLook("row-tool", func(*theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Label: subtleColor, HoverLabel: strongColor}
	})
	bareLook = buttonLook("bare", func(*theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Label: channelColor, HoverLabel: theme.Fg}
	})
)

// The sizes of those buttons.
var (
	tool32    = ui.NewVariant("tool-32", func(*theme.Theme) ui.ButtonSize { return square(32, 8) })
	chevron16 = ui.NewVariant("chevron-16", func(*theme.Theme) ui.ButtonSize {
		return ui.ButtonSize{Height: 32, Radius: .5}
	})
	tool32Square = ui.NewVariant("tool-32-square", func(*theme.Theme) ui.ButtonSize { return square(32, .5) })
	tool40       = ui.NewVariant("tool-40", func(*theme.Theme) ui.ButtonSize { return square(40, 8) })
	tool20       = ui.NewVariant("tool-20", func(*theme.Theme) ui.ButtonSize { return square(20, 4) })
	tool24       = ui.NewVariant("tool-24", func(*theme.Theme) ui.ButtonSize { return square(24, 6) })
)

// square is the size of a button that holds an icon.
func square(side, radius float64) ui.ButtonSize {
	return ui.ButtonSize{Height: side, Square: true, Radius: radius}
}

// glyph is one of the client's own filled icons, in the color of what it
// is in.
func glyph(name string, size float64) *widget.SVGWidget {
	return widget.SVGFrom(art(name)).Size(size, size)
}

// How long the pill beside a server takes from one height to another.
const pillTime = 200 * time.Millisecond

// railPill is the mark beside an entry of the rail: as tall as the icon
// beside the shown one, half that under the pointer, and a dot for one
// with something unread.
func railPill(selected, unread, over ggui.Source[bool]) ggui.Widget {
	height := ggui.Derived(func(r ggui.Read) float64 {
		switch {
		case r.Get(selected):
			return 40
		case r.Get(over):
			return 20
		case r.Get(unread):
			return 8
		}
		return 0
	})
	// Half of it is past the window's edge, which leaves the other half
	// round on the one side. One that goes slides out there whole.
	width := ggui.Map(height, func(h float64) float64 {
		if h == 0 {
			return 4
		}
		return 8
	})
	pill := widget.AnimatedBox().Collapsible().BindHeight(height).BindWidth(width).Radius(4).Fill(strongColor).Duration(pillTime)
	return nudged(widget.Align(pill).Left(), -4, 0)
}

// railRow is an entry of the rail with the pill at the window's edge.
func railRow(m *Model, selected, unread ggui.Source[bool], entry ggui.Widget) ggui.Widget {
	return railRowAt(m.shape.pad(), selected, unread, entry)
}

// railRowAt is railRow for an entry that begins at x.
func railRowAt(x float64, selected, unread ggui.Source[bool], entry ggui.Widget) ggui.Widget {
	over := ggui.State(false)
	return widget.Row(
		widget.Box(railPill(selected, unread, over)).Width(x),
		widget.Within(entry).OnHover(func(in bool) { ggui.RunAction(ggui.SetTo(over, in)) }),
	)
}

// edgeMark is the mark of something unread at the edge of the channels.
func edgeMark(row ggui.Widget) ggui.Widget {
	mark := widget.EmptyBox().Size(4, 8).Corners(ggui.Corners{TopRight: 4, BottomRight: 4}).Fill(strongColor)
	return widget.Stack(row).Over(nudged(widget.Align(mark).Left(), -8, 0))
}

// inked is the mark of a kind of channel in a color of its own.
func inked(k backend.ChannelKind, size float64, ink color.Color) ggui.Widget {
	if name := kindGlyph(k); name != "" {
		return glyph(name, size).Color(ink)
	}
	return channelIcon(k).Size(size).Color(ink)
}

// sideScroll is the scroll of a list beside the chat, whose bar shows only
// while the pointer is over the list.
func sideScroll(list *widget.ScrollWidget) ggui.Widget {
	ink := &hoverInk{}
	return atOnce(widget.Within(list.Bar(ink)).OnHover(func(in bool) {
		ink.on = in
		ggui.WakeAt(ggui.FrameTime())
	}))
}

// atOnce has what is in w lit as soon as the pointer is over it: Discord
// fades its buttons, but not the rows of its lists and the tools over the
// chat.
func atOnce(w ggui.Widget) ggui.Widget {
	return theme.Override(func(t *theme.Tokens) { t.MotionFast = time.Nanosecond }, w)
}

// hoverInk is the color of a scrollbar while it is on, and none else.
type hoverInk struct{ on bool }

func (i *hoverInk) RGBA() (r, g, b, a uint32) { return i.Resolve(ggui.Env{}).RGBA() }

// Resolve is what ggui asks a color of the theme for as it draws.
func (i *hoverInk) Resolve(env ggui.Env) color.Color {
	if !i.on {
		return color.Transparent
	}
	return ggui.ResolveColor(theme.Var("thumb"), env)
}

// soundMenu is the arrow beside the account's microphone, or beside its
// speaker: which device it is, how loud, and the way to the rest.
func soundMenu(m *Model, mic bool, look *ui.ButtonVariant, size *ui.ButtonSizeVariant) ggui.Widget {
	name := "Output Options"
	if mic {
		name = "Input Options"
	}
	open := ggui.State(false)
	card := ggui.If(open, func() ggui.Widget {
		found := m.soundDevices()
		line := func() ggui.Widget { return widget.Padding(ui.Divider(), 8) }
		pick := func(mic bool) ggui.Widget {
			if mic {
				return devicePicker("Input Device", m.micChoice(), ggui.Map(found, func(d devices) []backend.SoundDevice { return d.mics }))
			}
			return devicePicker("Output Device", m.speakerChoice(), ggui.Map(found, func(d devices) []backend.SoundDevice { return d.speakers }))
		}
		slide := func(name string, v ggui.Binding[float64]) ggui.Widget {
			return widget.Padding(widget.Column(
				widget.Text(name).Style(line18).Color(strongColor).NoWrap(),
				ui.Slider(v, 0, 200).Step(1).LargeStep(10).Name(name),
			).Gap(8).Stretch(), 8)
		}
		var rows []ggui.Widget
		switch {
		case size == stageArrow:
			// The one of a call's page has both.
			rows = []ggui.Widget{pick(true), pick(false), line(),
				slide("Input Volume", m.micLoudness()), slide("Output Volume", m.loudness()), line(),
				ui.ButtonWith(widget.Row(widget.Expanded(widget.Text("Deafen").Style(line18).NoWrap()),
					ggui.View(ggui.Map(m.Call, func(c backend.Call) bool { return c.Deafened }), func(on bool) ggui.Widget {
						if !on {
							return widget.EmptyBox().Size(20, 20).Radius(4).Border(1, theme.Border)
						}
						return widget.Box(widget.Center(lucide.Check.Icon().Size(16).Color(theme.PrimaryFg))).Size(20, 20).Radius(4).Fill(theme.Primary)
					})).Align(widget.AlignCenter), m.ToggleDeafen).Variant(nameLook).Pad(8).Radius(2).Name("Deafen")}
		case mic:
			rows = []ggui.Widget{pick(true), line(), slide("Input Volume", m.micLoudness())}
		default:
			rows = []ggui.Widget{pick(false), line(), slide("Output Volume", m.loudness())}
		}
		rows = append(rows, line(), ui.ButtonWith(widget.Row(
			glyph("gear", 20).Color(subtleColor), widget.Text("Voice Settings").Style(line18).NoWrap(),
		).Gap(8).Align(widget.AlignCenter), func(u ggui.UI) {
			u.Set(open, false)
			m.port.Post(m.openVoice)
		}).Variant(nameLook).Start().Pad(8).Radius(2).Name("Voice Settings"))
		return widget.Column(rows...).Stretch()
	})
	arrow := ggui.View(open, func(up bool) ggui.Widget {
		if up {
			return lucide.ChevronUp.Icon().Size(16)
		}
		return lucide.ChevronDown.Icon().Size(16)
	})
	popover := ui.PopoverWith(arrow, card).BindOpen(open).Name(name).Side(widget.PopupTop).Align(widget.PopupStart).Width(222).Pad(8)
	popover.Trigger().Variant(look).Size(size)
	return ui.Tooltip(popover, name)
}

// devicePicker is a row that says which device is in use and opens those
// there are beside it.
func devicePicker(name string, chosen ggui.Binding[string], found ggui.Source[[]backend.SoundDevice]) ggui.Widget {
	at := ggui.Derived(func(r ggui.Read) string { return r.Get(chosen) })
	return ggui.View(found, func(list []backend.SoundDevice) ggui.Widget {
		ids, names := deviceNames(list)
		entries := make([]ui.MenuEntry, len(ids))
		for i, id := range ids {
			entries[i] = ui.MenuRadio(names[id], chosen, id)
		}
		menu := ui.MenuWith(widget.Row(
			widget.Expanded(widget.Column(
				widget.Text(name).Style(line18).NoWrap(),
				ggui.View(at, func(id string) ggui.Widget {
					return widget.Text(cmp(names[id], "Unavailable device")).Size(12).LineHeight(16.0 / 12).Color(theme.MutedFg).NoWrap().Ellipsis()
				}),
			).Gap(2).Stretch()),
			lucide.ChevronRight.Icon().Size(20).Color(theme.MutedFg),
		).Gap(8).Align(widget.AlignCenter), entries...).Name(name)
		menu.Trigger().Variant(nameLook).Start().Pad(8).Radius(2)
		menu.Popup().Side(widget.PopupRight).Align(widget.PopupStart).Gap(12)
		return menu
	})
}

// menuGlyph is one of the client's own icons before an entry of a menu.
func menuGlyph(name string) ggui.Widget { return glyph(name, 20) }

// dimmed lets much of the ground through what is drawn, down to opacity,
// until the pointer is over it.
func dimmed(w ggui.Widget, opacity float64, lit ggui.Source[bool]) ggui.Widget {
	over := ggui.State(false)
	shown := ggui.Derived(func(r ggui.Read) float64 {
		if r.Get(over) || r.Get(lit) {
			return 1
		}
		return opacity
	})
	return widget.Within(widget.Opacity(w, opacity).BindOpacity(shown)).OnHover(func(in bool) {
		ggui.RunAction(ggui.SetTo(over, in))
	})
}

// litWhile is a tool's look: lit while what it opens is open.
func litWhile(open ggui.Source[bool], look *ui.ButtonVariant) ggui.Source[*ui.ButtonVariant] {
	return ggui.Map(open, func(on bool) *ui.ButtonVariant {
		if on {
			return toolOn
		}
		return look
	})
}

// hinted draws what the fields in w say while they are empty in ink.
func hinted(ink color.Color, w ggui.Widget) ggui.Widget {
	return ggui.WithEnv(func(env ggui.Env) ggui.Env {
		style := env.EditorStyle()
		style.Muted = ggui.ResolveColor(ink, env)
		return env.With(ggui.EditorStyleKey, style)
	}, w)
}

// sideHandle is the right edge of the channels, which is dragged to make
// them wider or narrower, or moved with the arrows, Home and End.
func sideHandle(m *Model) ggui.Widget {
	over, held := ggui.State(false), ggui.State(false)
	to := func(w float64) { ggui.RunAction(ggui.SetTo(m.SideWidth, min(max(w, sideMin), sideMax))) }
	fill := ggui.Map(ggui.Combine(over, held, func(a, b bool) bool { return a || b }), func(on bool) color.Color {
		if on {
			return theme.SidebarAccent
		}
		return color.Transparent
	})
	bar := widget.AnimatedBox(widget.EmptyBox()).Width(4).BindFill(fill).Duration(200 * time.Millisecond)
	from, start := 0.0, 0.0
	grip := widget.Pointer(widget.Column(widget.Expanded(bar))).Cursor(ggui.CursorShapeEWResize).
		OnHover(func(in bool) { ggui.RunAction(ggui.SetTo(over, in)) }).
		OnDown(func(ev ggui.PointerEvent) {
			ggui.RunAction(func(u ggui.UI) { from, start = u.Peek(m.SideWidth), ev.Pos.X; u.Set(held, true) })
		}).
		OnDrag(func(ev ggui.PointerEvent) { to(from + ev.Pos.X - start) }).
		OnUp(func(ggui.PointerEvent) { ggui.RunAction(ggui.SetTo(held, false)) })
	step := func(by float64) { ggui.RunAction(func(u ggui.UI) { by += u.Peek(m.SideWidth) }); to(by) }
	return widget.Semantics(widget.Focus(grip).OnKey(func(key ggui.KeyboardKey) {
		switch key {
		case ggui.KeyArrowLeft:
			step(-10)
		case ggui.KeyArrowRight:
			step(10)
		case ggui.KeyHome:
			to(sideMin)
		case ggui.KeyEnd:
			to(sideMax)
		}
	}), ggui.RoleSeparator, "Resize Sidebar")
}
