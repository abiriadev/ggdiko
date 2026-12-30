package app

import (
	"context"
	"fmt"
	"image/color"
	"slices"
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

// pollWidth is how wide a poll's card is, as Discord's.
const pollWidth = 440

// Vote votes for answers of a message's poll, or with none takes the
// account's vote back.
func (m *Model) Vote(_ ggui.UI, msg backend.Message, answers []int) {
	m.do("Your vote was not counted", func(ctx context.Context, s backend.Session) error {
		return s.Vote(ctx, msg.ChannelID, msg.ID, answers)
	}, nil)
}

// timeLeft says how long a poll stays open, as Discord says it.
func timeLeft(ends, now time.Time) string {
	d := ends.Sub(now)
	switch {
	case ends.IsZero():
		return ""
	case d <= 0:
		return "Poll closed"
	case d < time.Hour:
		return strconv.Itoa(max(int(d.Minutes()), 1)) + "m left"
	case d < 48*time.Hour:
		return strconv.Itoa(int(d.Hours())) + "h left"
	}
	return strconv.Itoa(int(d.Hours()/24)) + "d left"
}

// pollView is a message's poll: its question, and its answers to pick
// from, or with their votes once the account voted or the poll closed.
func pollView(m *Model, msg backend.Message) ggui.Widget {
	p := msg.Poll
	over := p.Closed || !p.Ends.IsZero() && !p.Ends.After(m.Now())
	voted := slices.ContainsFunc(p.Answers, func(a backend.PollAnswer) bool { return a.Me })
	results := over || voted
	picked := ggui.State([]int(nil))
	total := p.Votes()
	rows := make([]ggui.Widget, len(p.Answers))
	for i, a := range p.Answers {
		face := []ggui.Widget{}
		if a.Emoji.Name != "" || a.Emoji.ID.Valid() {
			face = append(face, emojiGlyph(a.Emoji, 20))
		}
		face = append(face, widget.Expanded(widget.Text(a.Text).Size(14).Weight(ggui.WeightMedium).Color(strongColor)))
		if results {
			// How the votes fell: a bar as long as the answer's share.
			share := 0.0
			if total > 0 {
				share = float64(a.Votes) / float64(total)
			}
			fill, edge := color.Color(theme.Muted), color.Color(theme.Border)
			if a.Me {
				fill, edge = mentionFill, blurple
			}
			face = append(face,
				widget.Text(countOf(a.Votes, "vote")).Size(12).Color(theme.MutedFg).NoWrap(),
				widget.Text(strconv.Itoa(int(share*100+0.5))+"%").Size(14).Weight(ggui.WeightSemibold).NoWrap(),
			)
			if a.Me {
				face = append(face, lucide.CircleCheck.Icon().Size(18).Color(blurple))
			}
			// The bar lies under what the row says, which is as wide as
			// the card.
			const wide = pollWidth - 2*16
			bar := widget.Row(
				widget.Box(widget.EmptyBox()).Width(share*wide).Height(44).Radius(8).Fill(fill),
				widget.Expanded(widget.EmptyBox()),
			)
			rows[i] = widget.Box(widget.Stack(bar).Over(
				widget.Box(widget.Row(face...).Gap(8).Align(widget.AlignCenter)).Width(wide).Height(44).Pad(0, 12), ggui.EdgeInsets{},
			)).Height(44).Radius(8).Fill(theme.Secondary).Border(1, edge)
			continue
		}
		on := ggui.Map(picked, func(ids []int) bool { return slices.Contains(ids, a.ID) })
		mark := ggui.View(on, func(on bool) ggui.Widget {
			radius := 10.0
			if p.Multi {
				radius = 4
			}
			if on {
				return widget.Box(widget.Center(lucide.Check.Icon().Size(13).Color(color.White))).Size(20, 20).Radius(radius).Fill(blurple)
			}
			return widget.Box(widget.EmptyBox()).Size(20, 20).Radius(radius).Border(1, theme.MutedFg)
		})
		rows[i] = ui.ButtonWith(widget.Row(append(face, mark)...).Gap(8).Align(widget.AlignCenter), func(u ggui.UI) {
			now := slices.Clone(u.Peek(picked))
			switch at := slices.Index(now, a.ID); {
			case at >= 0:
				now = slices.Delete(now, at, at+1)
			case p.Multi:
				now = append(now, a.ID)
			default:
				now = []int{a.ID}
			}
			u.Set(picked, now)
		}).Secondary().Start().Pad(12, 12).Radius(8).BindSelected(on).Name("Answer " + a.Text)
	}
	hint := "Select one answer"
	if p.Multi {
		hint = "Select one or more answers"
	}
	if over {
		hint = "Final results"
	}
	foot := []string{countOf(total, "vote")}
	if left := timeLeft(p.Ends, m.Now()); left != "" && !p.Closed {
		foot = append(foot, left)
	} else if p.Closed {
		foot = append(foot, "Poll closed")
	}
	bottom := []ggui.Widget{widget.Expanded(widget.Text(strings.Join(foot, "  \u2022  ")).Size(14).Color(theme.MutedFg).NoWrap())}
	switch {
	case over:
	case voted:
		bottom = append(bottom, ui.Button("Remove Vote", func(u ggui.UI) { m.Vote(u, msg, nil) }).Link().Name("Remove Vote"))
	default:
		none := ggui.Map(picked, func(ids []int) bool { return len(ids) == 0 })
		bottom = append(bottom, ui.Button("Vote", func(u ggui.UI) { m.Vote(u, msg, u.Peek(picked)) }).BindDisabled(none).Name("Vote"))
	}
	return widget.Align(widget.Box(widget.Column(
		widget.Text(p.Question).Size(16).Weight(ggui.WeightSemibold).Color(strongColor),
		widget.Text(hint).Size(14).Color(theme.MutedFg),
		widget.Column(rows...).Gap(8).Stretch(),
		widget.Row(bottom...).Gap(8).Align(widget.AlignCenter),
	).Gap(8).Stretch()).Width(pollWidth).Pad(16).Radius(8).Fill(theme.Card).Border(1, theme.Border)).Left()
}

// pollHours are how long Discord lets a poll stay open, in hours.
var pollHours = []int{1, 4, 8, 24, 72, 168, 336}

func hoursLabel(h int) string {
	switch {
	case h < 24:
		return countOf(h, "hour")
	case h == 24:
		return "24 hours"
	case h < 168:
		return countOf(h/24, "day")
	}
	return countOf(h/168, "week")
}

// pollDialog asks for a poll and posts it to the shown channel, as
// Discord's Create a Poll does.
func (m *Model) pollDialog(u ggui.UI) {
	channel := u.Peek(m.Channel)
	if m.session == nil || !channel.Valid() {
		return
	}
	type answer struct {
		text  *ggui.StateValue[string]
		emoji *ggui.StateValue[backend.Emoji]
	}
	blank := func() answer { return answer{ggui.State(""), ggui.State(backend.Emoji{})} }
	question := ggui.State("")
	answers := ggui.State([]answer{blank(), blank()}).WithEqual(func(a, b []answer) bool { return false })
	hours, multi := ggui.State(24), ggui.State(false)
	var dialog ggui.OverlayHandle
	// What is asked, as it stands: the answers with something written.
	read := func(r func(*ggui.StateValue[string]) string, e func(*ggui.StateValue[backend.Emoji]) backend.Emoji, list []answer) []backend.PollAnswer {
		var out []backend.PollAnswer
		for _, a := range list {
			if text := strings.TrimSpace(r(a.text)); text != "" {
				out = append(out, backend.PollAnswer{Text: text, Emoji: e(a.emoji)})
			}
		}
		return out
	}
	unfit := ggui.Derived(func(r ggui.Read) bool {
		list := r.Get(answers)
		got := read(func(s *ggui.StateValue[string]) string { return r.Get(s) },
			func(s *ggui.StateValue[backend.Emoji]) backend.Emoji { return r.Get(s) }, list)
		return isBlank(r.Get(question)) || len(got) < 2
	})
	post := func(u ggui.UI) {
		ask := backend.NewPoll{
			Question: strings.TrimSpace(u.Peek(question)), Hours: u.Peek(hours), Multi: u.Peek(multi),
			Answers: read(func(s *ggui.StateValue[string]) string { return u.Peek(s) },
				func(s *ggui.StateValue[backend.Emoji]) backend.Emoji { return u.Peek(s) }, u.Peek(answers)),
		}
		dialog.Dismiss()
		m.do("The poll was not posted", func(ctx context.Context, s backend.Session) error {
			_, err := s.Send(ctx, channel, backend.Outgoing{Poll: &ask})
			return err
		}, nil)
	}
	field := func(w ggui.Widget) ggui.Widget {
		return widget.Box(w).MinHeight(40).Pad(8, 12).Radius(8).Fill(theme.Bg).Border(1, theme.Border)
	}
	rows := ggui.View(answers, func(list []answer) ggui.Widget {
		out := make([]ggui.Widget, 0, len(list)+1)
		for i, a := range list {
			face := ggui.View(a.emoji, func(e backend.Emoji) ggui.Widget {
				if e.Name == "" && !e.ID.Valid() {
					return lucide.FaceSlightlySmiling.Icon().Size(20).Color(theme.MutedFg)
				}
				return emojiGlyph(e, 20)
			})
			emoji := pickerButton(m, face, fmt.Sprintf("Emoji of answer %d", i+1), nil, tabEmoji,
				picks{emoji: func(u ggui.UI, e backend.Emoji) { u.Set(a.emoji, e) }})
			emoji.Trigger().Ghost().Size(ui.ButtonIconSmall)
			row := []ggui.Widget{
				emoji,
				widget.Expanded(widget.TextInput(a.text).Name(fmt.Sprintf("Answer %d", i+1)).Placeholder("Type your answer").
					OnChange(limit(a.text, backend.MaxPollAnswer)).Style(ggui.TextStyle{Size: 16})),
			}
			if len(list) > 2 {
				row = append(row, ui.ButtonWith(lucide.Trash.Icon().Size(16), func(u ggui.UI) {
					u.Set(answers, slices.Delete(slices.Clone(u.Peek(answers)), i, i+1))
				}).Ghost().Size(ui.ButtonIconSmall).Name(fmt.Sprintf("Remove answer %d", i+1)))
			}
			out = append(out, widget.Box(widget.Row(row...).Gap(6).Align(widget.AlignCenter)).
				Height(40).Pad(0, 6).Radius(8).Fill(theme.Bg).Border(1, theme.Border))
		}
		if len(list) < backend.MaxPollAnswers {
			out = append(out, widget.Align(ui.Button("Add another answer", func(u ggui.UI) {
				u.Set(answers, append(slices.Clone(u.Peek(answers)), blank()))
			}).Secondary().Leading(lucide.Plus.Icon().Size(16)).Name("Add another answer")).Right())
		}
		return widget.Column(out...).Gap(8).Stretch()
	})
	count := ggui.Map(question, func(q string) string { return fmt.Sprintf("%d / %d", len([]rune(q)), backend.MaxPollQuestion) })
	label := func(text string) ggui.Widget { return widget.Text(text).Size(16).Weight(ggui.WeightMedium) }
	dialog = u.Present(ui.Dialog("Create a Poll", widget.Box(widget.Scroll(widget.Column(
		label("Question"),
		field(widget.TextInput(question).Name("Question").Placeholder("What question do you want to ask?").
			OnChange(limit(question, backend.MaxPollQuestion)).Style(ggui.TextStyle{Size: 16})),
		widget.Align(widget.TextOf(count).Size(12).Color(theme.MutedFg)).Right(),
		label("Answers"),
		rows,
		label("Duration"),
		ui.Select(hours).Options(pollHours).Format(hoursLabel).Name("Duration").MinWidth(440-2*24),
	).Gap(8).Stretch())).MaxHeight(440)).Name("Create a Poll").Width(480).
		Footer(widget.Row(
			widget.Expanded(ui.Switch(multi, "Allow Multiple Answers")),
			ui.Button("Post", post).BindDisabled(unfit).Name("Post poll"),
		).Gap(12).Align(widget.AlignCenter)))
}

// limit keeps what is typed into a field to so many letters.
func limit(text *ggui.StateValue[string], most int) func(string) {
	return func(now string) {
		if r := []rune(now); len(r) > most {
			ggui.RunAction(ggui.SetTo(text, string(r[:most])))
		}
	}
}
