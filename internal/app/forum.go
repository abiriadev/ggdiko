package app

import (
	"context"
	"image/color"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/platform"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/markup"
)

// postFilter is which of a forum's posts are listed, and how.
type postFilter struct {
	// tags are the IDs of those a post must carry one of, each with a
	// space after it, or all of them with all.
	tags string
	all  bool
	// byDate lists the posts as they were made, not as they were last
	// answered, and gallery as pictures beside each other.
	byDate, gallery bool
}

func (f postFilter) has(tag backend.ID) bool {
	return slices.Contains(strings.Fields(f.tags), tag.String())
}

// with is the filter with a tag put in or taken out.
func (f postFilter) with(tag backend.ID) postFilter {
	if f.has(tag) {
		f.tags = strings.Replace(" "+f.tags, " "+tag.String()+" ", " ", 1)[1:]
	} else {
		f.tags += tag.String() + " "
	}
	return f
}

// forumPart is a forum as it was left: what is looked for in it, and the
// post that is being written.
type forumPart struct {
	forum backend.Channel
	look  backend.ForumLook
	tags  []backend.Tag
	// title is what is looked for, and the title of a post while writing.
	title, text *ggui.StateValue[string]
	files       *ggui.StateValue[[]backend.Upload]
	chosen      *ggui.StateValue[postFilter] // its tags are the post's
	filter      *ggui.StateValue[postFilter]
	writing     *ggui.StateValue[bool]
	// rules is whether what the forum asks of its posts is shown, and told
	// whether it was before a post was written.
	rules *ggui.StateValue[bool]
	told  bool
}

// forumAs is a forum as it was left, or as it is first seen.
func (m *Model) forumAs(forum backend.Channel) *forumPart {
	f := m.forums[forum.ID]
	if f == nil {
		f = &forumPart{
			title: ggui.State(""), text: ggui.State(""), chosen: ggui.State(postFilter{}),
			files:   ggui.State([]backend.Upload(nil)).WithEqual(func(a, b []backend.Upload) bool { return false }),
			writing: ggui.State(false), rules: ggui.State(false),
		}
		m.forums[forum.ID] = f
	}
	f.forum = forum
	if m.session != nil {
		f.look, f.tags = m.session.ForumLook(forum.ID), m.session.Tags(forum.ID)
	}
	if f.filter == nil {
		f.filter = ggui.State(f.first())
	}
	return f
}

// first is the filter a forum begins with.
func (f *forumPart) first() postFilter {
	return postFilter{byDate: f.look.ByDate, gallery: f.look.Gallery}
}

// write begins a post, or goes on with one. What the forum asks of its
// posts is shown the first time.
func (f *forumPart) write(u ggui.UI) {
	if !f.told && f.forum.Topic != "" {
		f.told = true
		u.Set(f.rules, true)
	}
	u.Set(f.writing, true)
}

// forumPage is a forum's posts, in place of messages, under what finds,
// orders and makes them.
func forumPage(m *Model, forum backend.Channel) ggui.Widget {
	return ggui.Component(func(b ggui.Build) ggui.Widget {
		f := m.forumAs(forum)
		list := ggui.State(ThreadList{}).WithEqual(func(a, b ThreadList) bool { return false })
		// What is asked of Discord is what is looked for, once its words
		// rest.
		ask := ggui.Derived(func(r ggui.Read) threadKind {
			now := r.Get(f.filter)
			k := threadKind{tags: now.tags, all: now.all, byDate: now.byDate}
			if !r.Get(f.writing) {
				k.name = strings.TrimSpace(r.Get(f.title))
			}
			return k
		})
		asked := false
		b.Watch(ask, func(u ggui.UI, k threadKind) ggui.Cleanup {
			wait := searchDelay
			if !asked || k.name == "" {
				wait = 0
			}
			asked = true
			if wait == 0 {
				m.port.Post(func(u ggui.UI) { m.askThreads(u, forum.ID, list, k.ask()) })
				return nil
			}
			return u.Async(k, func(ctx context.Context, k threadKind) (threadKind, error) {
				select {
				case <-ctx.Done():
				case <-time.After(wait):
				}
				return k, ctx.Err()
			}, func(u ggui.UI, k threadKind, err error) {
				if err == nil {
					m.askThreads(u, forum.ID, list, k.ask())
				}
			})
		})
		more := func(u ggui.UI) { m.nextThreads(u, forum.ID, list) }
		gallery := ggui.Map(f.filter, func(f postFilter) bool { return f.gallery })
		shown := ggui.Derived(func(r ggui.Read) postsShown {
			k := r.Get(ask)
			return postsShown{r.Get(list), k, r.Get(gallery)}
		})
		count := ggui.Map(shown, func(s postsShown) int {
			if s.list.stale && len(s.kind.of(s.list.Threads, f.tags)) == 0 {
				return -1
			}
			return len(s.kind.of(s.list.Threads, f.tags))
		})
		// The cards of the gallery stand further in than those of the list.
		return ggui.View(gallery, func(gallery bool) ggui.Widget {
			pad := []float64{20, 32, 4, 16}
			if gallery {
				pad = []float64{24, 24, 4, 24}
			}
			return widget.Scroll(widget.Padding(widget.Column(
				postHead(m, f, count),
				ggui.If(f.rules, func() ggui.Widget { return postRules(m, forum, ggui.SetTo(f.rules, false)) }),
				widget.Padding(forumBar(f), 16, 0, 20, 0),
				ggui.View(shown, func(s postsShown) ggui.Widget { return postList(m, f, s, more) }),
			).Stretch(), pad...))
		})
	})
}

// threadKind is which posts of a forum are looked for, and in what order.
type threadKind struct {
	name, tags  string
	all, byDate bool
}

func (k threadKind) ask() backend.ThreadAsk {
	out := backend.ThreadAsk{Name: k.name, AllTags: k.all, ByDate: k.byDate}
	for _, id := range strings.Fields(k.tags) {
		if n, err := strconv.ParseUint(id, 10, 64); err == nil {
			out.Tags = append(out.Tags, backend.ID(n))
		}
	}
	return out
}

// of are the posts among threads that are looked for, in their order: what
// is pinned first, and the older ones last.
func (k threadKind) of(threads []backend.Thread, tags []backend.Tag) []backend.Thread {
	name := strings.ToLower(k.name)
	var wanted []string
	for _, id := range strings.Fields(k.tags) {
		for _, t := range tags {
			if t.ID.String() == id {
				wanted = append(wanted, t.Name)
			}
		}
	}
	out := slices.DeleteFunc(slices.Clone(threads), func(t backend.Thread) bool {
		carried := 0
		for _, tag := range wanted {
			if slices.Contains(t.Tags, tag) {
				carried++
			}
		}
		return !strings.Contains(strings.ToLower(t.Channel.Name), name) ||
			len(wanted) > 0 && (carried == 0 || k.all && carried < len(wanted))
	})
	slices.SortStableFunc(out, func(a, b backend.Thread) int {
		switch {
		case a.Pinned != b.Pinned:
			return after(b.Pinned)
		case a.Archived != b.Archived:
			return after(a.Archived)
		case k.byDate:
			// A post made later has the greater ID.
			return after(a.Channel.ID < b.Channel.ID)
		}
		return b.Last.Compare(a.Last)
	})
	return out
}

type postsShown struct {
	list    ThreadList
	kind    threadKind
	gallery bool
}

// postList are the posts of a forum that are looked for.
func postList(m *Model, f *forumPart, s postsShown, more ggui.Action) ggui.Widget {
	posts := s.kind.of(s.list.Threads, f.tags)
	var now, old []ggui.Widget
	for _, t := range posts {
		card := postCard
		if s.gallery {
			card = postTile
		}
		// The post is opened from the window, not from its card: what the
		// card starts ends with the forum's page, and the post would wait
		// for its messages for good.
		face := card(m, f, t, s.kind, func(ggui.UI) {
			m.port.Post(func(u ggui.UI) { m.OpenThread(u, t.Channel.ID) })
		})
		if t.Archived && !t.Pinned {
			old = append(old, face)
		} else {
			now = append(now, face)
		}
	}
	cards := func(list []ggui.Widget) ggui.Widget {
		if s.gallery {
			return widget.GridFill(tileLeast, list...).Gap(16)
		}
		return widget.Column(list...).Gap(16).Stretch()
	}
	var out []ggui.Widget
	if len(now) > 0 {
		out = append(out, cards(now))
	}
	if len(old) > 0 {
		out = append(out, widget.Padding(widget.Text("Older Posts").Size(14).LineHeight(18.0/14).Weight(ggui.WeightMedium).Color(theme.MutedFg).NoWrap(), 16, 0, -8, 0), cards(old))
	}
	if len(posts) == 0 && s.list.done && s.kind.name == "" {
		return noPosts(f, s.kind)
	}
	if len(posts) > 0 || s.list.Err != "" || s.list.Loading {
		out = append(out, moreThreads(s.list, more)...)
	}
	return widget.Padding(widget.Column(out...).Gap(16).Stretch(), 0, 0, 12, 0)
}

// noPosts stands where a forum has no post, or none with the tags that are
// chosen.
func noPosts(f *forumPart, k threadKind) ggui.Widget {
	title, note := "What do you want to post about in #"+f.forum.Name+"?", "Be the first to start the conversation!"
	if n := len(strings.Fields(k.tags)); n > 0 {
		tags := "this tag"
		if n > 1 {
			tags = "these tags"
		}
		title, note = "There are no posts with "+tags+" yet!", "Be the first to start a conversation with "+tags
	}
	parts := []ggui.Widget{
		widget.Padding(widget.Text(title).Size(16).LineHeight(1.25).Weight(ggui.WeightSemibold).Color(strongColor), 8, 0, 4, 0),
		widget.Text(note).Size(14).LineHeight(18.0 / 14),
	}
	if !f.forum.ReadOnly {
		parts = append(parts, widget.Padding(ui.Button("Create a post", f.write).Variant(cardButton).Size(ui.ButtonLarge).Name("Create a post"), 16, 0, 0, 0))
	}
	return widget.Padding(widget.Column(parts...).Align(widget.AlignCenter), 16, 16, 16, 16)
}

// postHead is the field that finds a forum's posts, which grows to one
// that writes a new one. count is how many posts were found, or less than
// none while that is not known.
func postHead(m *Model, f *forumPart, count ggui.Source[int]) ggui.Widget {
	return ggui.View(f.writing, func(writing bool) ggui.Widget {
		if writing {
			return postEditor(m, f)
		}
		hint := "Search or create a post..."
		if f.forum.ReadOnly {
			hint = "Search"
		}
		parts := []ggui.Widget{
			lucide.Search.Icon().Size(26).Color(subtleColor),
			widget.Expanded(hinted(hintColor, widget.TextInput(f.title).Name("Search posts").Placeholder(hint).Filter(postTitle).Style(titleStyle).
				OnKey(func(ev ggui.KeyEvent) bool {
					if ev.Kind != ggui.KeyPress || ev.Key != ggui.KeyEnter || !ev.Mods.Shift || f.forum.ReadOnly {
						return false
					}
					ggui.RunAction(f.write)
					return true
				}))),
		}
		if f.forum.Topic != "" {
			parts = append(parts, rulesButton(f))
		}
		parts = append(parts, ui.Button("New Post", f.write).Leading(glyph("chat", 16)).Radius(8).Disabled(f.forum.ReadOnly).Name("New Post"))
		row := widget.Box(widget.Row(parts...).Gap(8).Align(widget.AlignCenter)).Height(48).Pad(0, 8, 0, 12)
		type state struct {
			named string
			count int
		}
		return ggui.View(ggui.Combine(f.title, count, func(q string, n int) state { return state{strings.TrimSpace(q), n} }), func(s state) ggui.Widget {
			if s.named == "" {
				return postFrame(row)
			}
			return postFrame(widget.Column(row, postCount(f, s.named, s.count)).Stretch())
		})
	})
}

// postTitle is what the title of a post may be.
func postTitle(s string) string { return cutTo(strings.ReplaceAll(s, "\n", " "), 100) }

var titleStyle = ggui.TextStyle{Size: 20, LineHeight: 1.2, Weight: ggui.WeightSemibold}

func postFrame(in ggui.Widget) ggui.Widget {
	return widget.Box(in).Radius(12).Fill(inputFill).Border(1, cardLine)
}

func rulesButton(f *forumPart) ggui.Widget {
	return ui.Tooltip(ui.ButtonWith(glyph("rules", 16), func(u ggui.UI) { u.Set(f.rules, !u.Peek(f.rules)) }).
		Variant(cardButton).Size(tool32).Name("Post Guidelines"), "Post Guidelines")
}

// postCount is what stands under what is looked for: how many posts there
// are, and the keys that make one of it.
func postCount(f *forumPart, named string, count int) ggui.Widget {
	small := func(text string) *widget.TextWidget {
		return widget.Text(text).Size(12).LineHeight(16.0 / 12).NoWrap()
	}
	said := "Searching..."
	switch {
	case count == 0:
		said = "No matching posts"
	case count > 0:
		said = plural(count, "post", "posts") + " with \"" + named + "\""
	}
	parts := []ggui.Widget{
		widget.Expanded(widget.Row(
			widget.Flexible(small(said).Ellipsis()),
			ui.ButtonWith(small("Clear").Weight(ggui.WeightSemibold).Color(textBrand), ggui.SetTo(f.title, "")).Variant(bareRow).Pad(0).Radius(4).Name("Clear the search"),
		).Gap(4).Align(widget.AlignCenter)),
	}
	if !f.forum.ReadOnly {
		parts = append(parts, keyCaps("Shift"), small("+").Color(subtleColor), keyCaps("Enter"), small("to create a new post").Color(subtleColor))
	}
	return widget.Column(widget.EmptyBox().Height(1).Fill(cardLine),
		widget.Box(widget.Row(parts...).Gap(4).Align(widget.AlignCenter)).Height(32).Pad(0, 12)).Stretch()
}

// postEditor writes a new post of a forum.
func postEditor(m *Model, f *forumPart) ggui.Widget {
	post := func(u ggui.UI) {
		n := backend.NewThread{Name: strings.TrimSpace(u.Peek(f.title)), Content: strings.TrimSpace(m.written(u.Peek(f.text))), Files: u.Peek(f.files)}
		tags := u.Peek(f.chosen)
		for _, t := range f.tags {
			if tags.has(t.ID) {
				n.Tags = append(n.Tags, t.ID)
			}
		}
		if n.Name == "" || n.Content == "" && len(n.Files) == 0 || f.look.NeedsTag && len(n.Tags) == 0 {
			return
		}
		u.Set(f.title, "")
		u.Set(f.text, "")
		u.Set(f.files, nil)
		u.Set(f.chosen, postFilter{})
		u.Set(f.writing, false)
		m.port.Post(func(u ggui.UI) { m.StartThread(u, f.forum.ID, n) })
	}
	unfit := ggui.Derived(func(r ggui.Read) bool {
		return isBlank(r.Get(f.title)) || isBlank(r.Get(f.text)) && len(r.Get(f.files)) == 0 || f.look.NeedsTag && r.Get(f.chosen).tags == ""
	})
	name := widget.TextInput(f.title).Name("Title").Placeholder("Title").Filter(postTitle).Style(titleStyle)
	text := widget.TextInput(f.text).Lines(1).Name("Post").Placeholder("Enter a message...").Filter(func(s string) string { return cutTo(s, 4000) }).
		Style(ggui.TextStyle{Size: 16, LineHeight: 22.0 / 16})
	at := new(ggui.FocusRef)
	var first, words ggui.Widget = widget.AutoFocus(name), text
	ggui.RunAction(func(u ggui.UI) {
		// With a title there already the words come next.
		if !isBlank(u.Peek(f.title)) {
			first, words = name, widget.AutoFocus(text)
		}
	})
	shut := ui.ButtonWith(lucide.X.Icon().Size(26).Color(subtleColor), func(u ggui.UI) {
		u.Set(f.writing, false)
		u.Set(f.rules, false)
	}).Ghost().Size(tool32).Pad(0).Name("Close the post")
	media := ggui.View(f.files, func(files []backend.Upload) ggui.Widget {
		tiles := make([]ggui.Widget, 0, len(files)+1)
		for i, file := range files {
			tiles = append(tiles, ui.Tooltip(ui.ButtonWith(widget.Box(widget.Center(uploadFace(file, 76, 76))).Size(78, 78).Radius(12).Clip(), func(u ggui.UI) {
				u.Set(f.files, slices.Delete(slices.Clone(u.Peek(f.files)), i, i+1))
			}).Variant(bareRow).Pad(0).Radius(12).Name("Remove "+file.Name), "Remove Attachment"))
		}
		if len(files) < backend.MaxUploads {
			tiles = append(tiles, ui.ButtonWith(widget.Box(widget.Center(lucide.ImagePlus.Icon().Size(28))).Size(78, 78), func(u ggui.UI) { m.chooseMedia(u, f) }).
				Variant(mediaTile).Pad(0).Radius(12).Name("Add Media"))
		}
		return widget.Row(tiles...).Gap(8)
	})
	rows := []ggui.Widget{
		widget.Padding(widget.Row(
			widget.Box(shut).Size(26, 32),
			widget.Expanded(widget.Column(
				widget.Box(widget.Align(hinted(hintColor, first)).At(0, .5)).Height(32),
				reached(at, widget.Box(at.Attach(hinted(hintColor, words))).MinHeight(80)),
			).Stretch()),
			media,
		).Gap(8).Align(widget.AlignStart), 8, 8, 0, 12),
	}
	if len(f.tags) > 0 {
		rows = append(rows, widget.Padding(widget.Row(
			widget.Padding(glyph("tag", 16).Color(subtleColor), 4, 0),
			widget.Expanded(widget.Wrap(f.editorTags()...).Gap(4).RunGap(4)),
		).Gap(8).Align(widget.AlignStart), 20, 8, 16, 8))
	}
	smile := pickerButton(m, glyph("emoji", 20), "Add Emoji", nil, tabEmoji, picks{emoji: func(u ggui.UI, e backend.Emoji) {
		u.Set(f.text, u.Peek(f.text)+emojiCode(e))
	}})
	smile.Trigger().Variant(composeTool).Size(tool32)
	foot := []ggui.Widget{smile, widget.Spacer()}
	if f.forum.Topic != "" {
		foot = append(foot, rulesButton(f))
	}
	foot = append(foot, ui.Button("Post", post).Leading(glyph("chat", 16)).Radius(8).BindDisabled(unfit).Name("Send post"))
	rows = append(rows, widget.EmptyBox().Height(1).Fill(cardLine), widget.Padding(widget.Row(foot...).Gap(8).Align(widget.AlignCenter), 16, 8, 12, 8))
	return postFrame(widget.Column(rows...).Stretch())
}

// mediaTile adds files to a post.
var mediaTile = buttonLook("media-tile", func(t *theme.Theme) ui.ButtonStyle {
	return ui.ButtonStyle{Fill: dayLine, Hover: thin(0x96969f, 0x3d), Label: subtleColor, HoverLabel: strongColor, Border: cardLine.In(t)}
})

// chooseMedia asks for files and adds them to the post that is written.
func (m *Model) chooseMedia(u ggui.UI, f *forumPart) {
	dialogs := ggui.CurrentHost().Dialogs()
	m.readFiles(u, func() ([]string, error) {
		return uncanceled(dialogs.OpenFiles(platform.FileDialog{Title: "Attach files"}))
	}, func(u ggui.UI, files []backend.Upload) {
		all := append(slices.Clone(u.Peek(f.files)), files...)
		u.Set(f.files, all[:min(len(all), backend.MaxUploads)])
	})
}

// editorTags are the tags to give a post that is written. Those only
// moderators give are for them alone.
func (f *forumPart) editorTags() []ggui.Widget {
	var out []ggui.Widget
	for _, t := range f.tags {
		if t.Moderated && !f.forum.CanManage {
			continue
		}
		face := []ggui.Widget{widget.Text(t.Name).Size(12).LineHeight(16.0 / 12).Weight(ggui.WeightSemibold).NoWrap()}
		if t.Emoji.Name != "" || t.Emoji.ID.Valid() {
			face = append([]ggui.Widget{pictureOf(t.Emoji, 12)}, face...)
		}
		on := ggui.Map(f.chosen, func(c postFilter) bool { return c.has(t.ID) })
		out = append(out, ui.ButtonWith(widget.Row(face...).Gap(6).Align(widget.AlignCenter), func(u ggui.UI) {
			c := u.Peek(f.chosen)
			// As many as Discord takes.
			if c.has(t.ID) || len(strings.Fields(c.tags)) < 5 {
				u.Set(f.chosen, c.with(t.ID))
			}
		}).BindVariant(ggui.Map(on, func(on bool) *ui.ButtonVariant {
			if on {
				return postTagOn
			}
			return postTag
		})).Size(smallPill).BindSelected(on).Name("Tag "+t.Name))
	}
	return out
}

// postRules are what a forum asks of its posts.
func postRules(m *Model, forum backend.Channel, shut ggui.Action) ggui.Widget {
	head := []ggui.Widget{glyph("rules", 20).Color(strongColor),
		widget.Text("Post Guidelines").Size(20).LineHeight(1.2).Weight(ggui.WeightSemibold).Color(strongColor).NoWrap()}
	if forum.CanManage {
		head = append(head, ui.ButtonWith(glyph("pencil", 16), func(u ggui.UI) { m.port.Post(func(u ggui.UI) { m.editChannel(u, forum) }) }).
			Variant(headerIcon).Size(tool24).Name("Edit the guidelines"))
	}
	head = append(head, widget.Spacer(), ui.ButtonWith(lucide.X.Icon().Size(16), shut).Variant(headerIcon).Size(tool24).Name("Close guidelines"))
	return widget.Padding(widget.Box(widget.Column(
		widget.Box(widget.Row(head...).Gap(8).Align(widget.AlignCenter)).Height(24),
		widget.Box(markupBlocks(&bodyBuilder{m: m, size: 14, close: true}, forum.Topic)).Pad(16).Radius(8).Fill(cardButtonFill),
	).Gap(12).Stretch()).Pad(12).Radius(12).Fill(theme.Bg).Border(1, cardLine), 16, 0, 0, 0)
}

// forumBar orders a forum's posts and picks out those of a tag. The tags
// there is no room for are in the card at its end.
func forumBar(f *forumPart) ggui.Widget {
	small := func(text string) *widget.TextWidget {
		return widget.Text(text).Size(14).LineHeight(18.0 / 14).NoWrap()
	}
	of := func(get func(postFilter) bool, set func(*postFilter, bool)) ggui.Binding[bool] {
		return ggui.Bind(func(r ggui.Read) bool { return get(r.Get(f.filter)) }, func(u ggui.UI, on bool) {
			now := u.Peek(f.filter)
			set(&now, on)
			u.Set(f.filter, now)
		})
	}
	byDate := of(func(f postFilter) bool { return f.byDate }, func(f *postFilter, on bool) { f.byDate = on })
	gallery := of(func(f postFilter) bool { return f.gallery }, func(f *postFilter, on bool) { f.gallery = on })
	all := of(func(f postFilter) bool { return f.all }, func(f *postFilter, on bool) { f.all = on })
	entries := []ui.MenuEntry{
		ui.MenuLabel("Sort by"), ui.MenuRadio("Recently Active", byDate, false), ui.MenuRadio("Date Posted", byDate, true), ui.MenuSeparator(),
		ui.MenuLabel("View as"), ui.MenuRadio("List", gallery, false), ui.MenuRadio("Gallery", gallery, true), ui.MenuSeparator(),
	}
	if len(f.tags) > 0 {
		entries = append(entries, ui.MenuLabel("Tag Matching"), ui.MenuRadio("Match Some", all, false), ui.MenuRadio("Match All", all, true), ui.MenuSeparator())
	}
	entries = append(entries, ui.MenuItem("Reset to default", func(u ggui.UI) {
		now := f.first()
		now.tags = u.Peek(f.filter).tags
		u.Set(f.filter, now)
	}))
	order := ui.MenuWith(widget.Row(
		lucide.ArrowUpDown.Icon().Size(16).Color(theme.MutedFg),
		widget.Padding(small("Sort & View").Color(subtleColor).Weight(ggui.WeightMedium), 0, 4, 0, 8),
		lucide.ChevronDown.Icon().Size(20).Color(subtleColor),
	).Align(widget.AlignCenter), entries...).Name("Sort & View").Width(180)
	order.Trigger().Variant(forumPill).Size(barPill)
	if len(f.tags) == 0 {
		return widget.Row(order)
	}
	pill := func(t backend.Tag, size *ui.ButtonSizeVariant, words, picture float64) ggui.Widget {
		on := ggui.Map(f.filter, func(now postFilter) bool { return now.has(t.ID) })
		return ui.ButtonWith(tagFace(t.Name, t.Emoji, words, picture), func(u ggui.UI) { u.Set(f.filter, u.Peek(f.filter).with(t.ID)) }).
			BindVariant(ggui.Map(on, func(on bool) *ui.ButtonVariant {
				if on {
					return postTagOn
				}
				return postTag
			})).Size(size).BindSelected(on).Name("Posts tagged " + t.Name)
	}
	chosen := ggui.Map(f.filter, func(now postFilter) int { return len(strings.Fields(now.tags)) })
	badge := func(n int) ggui.Widget {
		return widget.Box(widget.Center(widget.Text(strconv.Itoa(n)).Size(12).LineHeight(16.0/12).Weight(ggui.WeightMedium).Color(badgeText).NoWrap())).
			Size(20, 20).Radius(10).Fill(blurple)
	}
	large := make([]ggui.Widget, len(f.tags))
	for i, t := range f.tags {
		large[i] = pill(t, largePill, 16, 16)
	}
	open := ggui.State(false)
	rest := ui.PopoverWith(widget.Row(ggui.View(chosen, func(n int) ggui.Widget {
		if n > 0 {
			return widget.Padding(badge(n), 0, 2, 0, 0)
		}
		return widget.Padding(small("All").Color(subtleColor), 0, 4, 0, 4)
	}), ggui.View(open, func(open bool) ggui.Widget {
		if open {
			return lucide.ChevronUp.Icon().Size(20).Color(subtleColor)
		}
		return lucide.ChevronDown.Icon().Size(20).Color(subtleColor)
	})).Gap(4).Align(widget.AlignCenter),
		widget.Column(
			ggui.View(chosen, func(n int) ggui.Widget {
				head := []ggui.Widget{widget.Text("Select Tags").Size(16).LineHeight(1.25).Weight(ggui.WeightSemibold).Color(subtleColor).NoWrap()}
				if n > 0 {
					head = append(head, badge(n))
				}
				return widget.Padding(widget.Box(widget.Row(head...).Gap(8).Align(widget.AlignCenter)).Height(20), 4, 8, 12, 8)
			}),
			widget.Wrap(large...).Gap(8).RunGap(8),
			widget.Padding(ui.Divider(), 16, 4, 8, 4),
			widget.Padding(widget.Row(ui.ButtonWith(widget.Text("Clear all").Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).Color(textBrand).NoWrap(), func(u ggui.UI) {
				now := u.Peek(f.filter)
				now.tags = ""
				u.Set(f.filter, now)
			}).Variant(bareRow).Pad(0).Radius(4).Name("Clear all")), 0, 0, 6, 0),
		).Stretch()).BindOpen(open).Name("See all tags").Align(widget.PopupEnd).Gap(8).Width(370).Pad(16)
	rest.Trigger().Variant(forumPill).Size(tagsPill)
	lined := make([]ggui.Widget, len(f.tags))
	for i, t := range f.tags {
		lined[i] = pill(t, tagPill, 14, 12)
	}
	return widget.Row(
		order,
		widget.Padding(widget.EmptyBox().Size(2, 24).Radius(2).Fill(dayLine), 4, 16),
		widget.Expanded(fitRow(8, rest, lined...)),
	).Align(widget.AlignStart)
}

var (
	// forumPill is the look of the menus in a forum's bar, barPill the size
	// of the first and tagsPill that of the last.
	forumPill = buttonLook("forum-pill", func(t *theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Fill: cardButtonFill, Hover: hoveredFill.In(t), Label: subtleColor, HoverLabel: subtleColor, Border: cardLine.In(t)}
	})
	barPill = ui.NewVariant("bar-pill", func(*theme.Theme) ui.ButtonSize {
		return ui.ButtonSize{Pad: ggui.Insets(0, 7, 0, 11), Height: 32, TextSize: 14, Radius: 16}
	})
	tagsPill = ui.NewVariant("tags-pill", func(*theme.Theme) ui.ButtonSize {
		return ui.ButtonSize{Pad: ggui.Insets(0, 4, 0, 7), Height: 32, TextSize: 14, Radius: 16}
	})
	// postTag is the look of a tag, postTagOn that of a chosen one. They
	// are small where a post is given them, larger in the bar, and largest
	// in the card of them all.
	postTag = buttonLook("post-tag", func(t *theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Fill: cardButtonFill, Hover: hoveredFill.In(t), Label: strongColor, Border: barLine.In(t)}
	})
	postTagOn = buttonLook("post-tag-on", func(t *theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Fill: thin(0x5764f3, 0x29), Hover: thin(0x5764f3, 0x3d), Label: strongColor, Border: blurple}
	})
	smallPill = ui.NewVariant("small-pill", func(*theme.Theme) ui.ButtonSize {
		return ui.ButtonSize{Pad: ggui.Insets(0, 8), Height: 24, TextSize: 12, Radius: 12}
	})
	tagPill = ui.NewVariant("tag-pill", func(*theme.Theme) ui.ButtonSize {
		return ui.ButtonSize{Pad: ggui.Insets(0, 8), Height: 30, TextSize: 14, Radius: 15}
	})
	largePill = ui.NewVariant("large-pill", func(*theme.Theme) ui.ButtonSize {
		return ui.ButtonSize{Pad: ggui.Insets(0, 12), Height: 40, TextSize: 16, Radius: 20}
	})
)

// tagFace is a forum's tag: its emoji, if it has one, and its name.
func tagFace(name string, emoji backend.Emoji, size, picture float64) ggui.Widget {
	text := widget.Text(name).Size(size).LineHeight((size + 4) / size).Color(strongColor).NoWrap()
	if emoji.Name == "" && !emoji.ID.Valid() {
		return text
	}
	gap := 4.0
	if size > 14 {
		gap = 8
	}
	return widget.Row(pictureOf(emoji, picture), text).Gap(gap).Align(widget.AlignCenter)
}

// postTags are the tags of a post, as its card has them, a pin before them
// where it is pinned.
func postTags(f *forumPart, t backend.Thread) ggui.Widget {
	var tags []ggui.Widget
	if t.Pinned {
		tags = append(tags, widget.Box(widget.Center(glyph("pin", 14).Color(badgeText))).Size(22, 22).Radius(11).Fill(blurple))
	}
	for _, tag := range t.Tags {
		var emoji backend.Emoji
		if i := slices.IndexFunc(f.tags, func(x backend.Tag) bool { return x.Name == tag }); i >= 0 {
			emoji = f.tags[i].Emoji
		}
		tags = append(tags, widget.Box(tagFace(tag, emoji, 12, 12)).Pad(3, 8).Radius(12).Fill(cardButtonFill).Border(1, barLine))
	}
	if len(tags) == 0 {
		return nil
	}
	return widget.Wrap(tags...).Gap(8).RunGap(4).Align(widget.AlignCenter)
}

// postName is a post's title, with what is looked for picked out.
func postName(t backend.Thread, k threadKind, size float64, ink color.Color) ggui.Widget {
	b := &bodyBuilder{}
	if k.name != "" {
		b.marks = []string{strings.ToLower(k.name)}
	}
	var spans []widget.TextSpan
	for i, piece := range b.marked(t.Channel.Name) {
		switch {
		case piece == "":
		case i%2 == 1:
			spans = append(spans, widget.Span(piece).Background(markFill))
		default:
			spans = append(spans, widget.Span(piece))
		}
	}
	return widget.RichText(spans...).Size(size).LineHeight((size + 4) / size).Weight(ggui.WeightSemibold).Color(ink).MaxLines(2).Ellipsis()
}

// postInks are the colors of a post's title and words: what was read is
// quiet.
func postInks(t backend.Thread) (title, text color.Color) {
	if t.Channel.Unread {
		return strongColor, theme.Fg
	}
	return theme.MutedFg, theme.MutedFg
}

func posterInk(t backend.Thread, quiet color.Color) color.Color {
	if t.First.Author.Color == 0 {
		return quiet
	}
	return nameInk(t.First.Author)
}

// postFoot is how a post was answered: the emoji given most, or the one the
// forum has for a first answer, how many messages it has, and when.
func postFoot(m *Model, f *forumPart, t backend.Thread, size float64, ink color.Color, at string) ggui.Widget {
	var foot []ggui.Widget
	if answer, ok := postAnswer(f, t); ok {
		fill, line, count := ggui.Widget(nil), postAnswerLook, color.Color(subtleColor)
		if answer.Me {
			line, count = postAnswered, reactedColor
		}
		parts := []ggui.Widget{pictureOf(answer.Emoji, 20)}
		if answer.Count > 0 {
			parts = append(parts, widget.Text(strconv.Itoa(answer.Count)).Size(14).LineHeight(1).Weight(ggui.WeightSemibold).Color(count).NoWrap())
		}
		fill = ui.ButtonWith(widget.Row(parts...).Gap(6).Align(widget.AlignCenter), func(u ggui.UI) {
			msg := t.First
			msg.ChannelID, msg.ID = t.Channel.ID, t.Channel.ID
			m.reactTo(msg, answer.Emoji, answer.Me)
		}).Variant(line).Size(answerSize).Name(emojiName(answer.Emoji) + " on " + t.Channel.Name)
		foot = append(foot, widget.Padding(fill, 0, 4, 0, 0))
	}
	if ink == nil {
		ink = theme.Fg
	}
	said := widget.Row(glyph("chat", size).Color(ink), widget.Text(strconv.Itoa(t.Messages)).Color(ink).Size(14).LineHeight(1).Weight(ggui.WeightMedium).NoWrap()).
		Gap(4).Align(widget.AlignCenter)
	if at == "" {
		// In the gallery the emoji is at the end.
		foot = append([]ggui.Widget{said, widget.Spacer()}, foot...)
	} else {
		foot = append(foot, said)
	}
	if at != "" {
		foot = append(foot, widget.Text("\u2022").Size(16).LineHeight(1).Color(dayLine).NoWrap(), widget.Text(at).Size(14).LineHeight(18.0/14).NoWrap())
	}
	return widget.Box(widget.Row(foot...).Gap(8).Align(widget.AlignCenter)).Height(28)
}

// postAnswer is the emoji that stands for how a post was answered.
func postAnswer(f *forumPart, t backend.Thread) (backend.Reaction, bool) {
	if len(t.First.Reactions) > 0 {
		return slices.MaxFunc(t.First.Reactions, func(a, b backend.Reaction) int { return a.Count - b.Count }), true
	}
	if e := f.look.Reaction; (e.Name != "" || e.ID.Valid()) && t.First.ID.Valid() && !t.Archived {
		return backend.Reaction{Emoji: e}, true
	}
	return backend.Reaction{}, false
}

var (
	postAnswerLook = buttonLook("post-answer", func(t *theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Fill: pollTile, Hover: hoveredFill.In(t), Label: subtleColor, HoverLabel: strongColor}
	})
	postAnswered = buttonLook("post-answered", func(t *theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Fill: mentionFill, Hover: mentionFill, Label: reactedColor.In(t), Border: blurple}
	})
	answerSize = ui.NewVariant("post-answer", func(*theme.Theme) ui.ButtonSize {
		return ui.ButtonSize{Pad: ggui.Insets(0, 7), Height: 28, TextSize: 14, Radius: 8}
	})
)

// reactTo gives an emoji to a message that is not among those shown, or
// takes it back.
func (m *Model) reactTo(msg backend.Message, e backend.Emoji, mine bool) {
	m.port.Post(func(u ggui.UI) {
		m.do("Could not react", func(ctx context.Context, s backend.Session) error {
			if mine {
				return s.Unreact(ctx, msg.ChannelID, msg.ID, e)
			}
			return s.React(ctx, msg.ChannelID, msg.ID, e)
		}, func(ggui.UI) {})
	})
}

// postCard is one post of a forum's list: its tags, its title, how it
// begins, then how it was answered, with its picture at the end.
func postCard(m *Model, f *forumPart, t backend.Thread, k threadKind, open ggui.Action) ggui.Widget {
	titleInk, textInk := postInks(t)
	var parts []ggui.Widget
	if tags := postTags(f, t); tags != nil {
		parts = append(parts, widget.Padding(tags, 0, 0, 8, 0))
	}
	parts = append(parts, widget.Padding(postName(t, k, 20, titleInk), 0, 8, 6, 0))
	if t.First.ID.Valid() {
		b := &bodyBuilder{m: m, msg: t.First, size: 14, ink: textInk, pressed: true}
		spans := append([]widget.TextSpan{
			widget.Span(t.First.Author.Name).Weight(ggui.WeightSemibold).Color(posterInk(t, textInk)),
			widget.Span(": ").Weight(ggui.WeightSemibold).Color(theme.Fg),
		}, b.open(onOneLine(markup.Parse(t.First.Content)))...)
		parts = append(parts, widget.Padding(widget.RichText(spans...).Size(14).LineHeight(18.0/14).Weight(ggui.WeightMedium).Color(textInk).NoWrap().Ellipsis(), 0, 0, 4, 0))
	}
	at := t.Last
	if k.byDate {
		at = t.Channel.ID.Time()
	}
	when := ""
	if !at.IsZero() {
		when = shortAgo(at, m.Now())
	}
	parts = append(parts, postFoot(m, f, t, 14, nil, when))
	card := []ggui.Widget{widget.Expanded(widget.Column(parts...).Stretch())}
	if thumb := postPicture(t.First); thumb.URL != "" {
		card = append(card, widget.Box(widget.AsyncImage(backend.Resized(thumb.URL, 2*postThumb, 2*postThumb)).Loader(loadImage).
			Size(postThumb, postThumb).Fit(ggui.FitCover).Placeholder(widget.EmptyBox().Size(postThumb, postThumb).Fill(theme.Muted))).
			Size(postThumb, postThumb).Radius(8).Clip())
	}
	return postPress(m, t, ui.ButtonWith(widget.Row(card...).Gap(12).Align(widget.AlignStart), open).Name("Open "+t.Channel.Name).Pad(13, 11, 9, 11))
}

// postPress is a post's card with what it does.
func postPress(m *Model, t backend.Thread, card *ui.ButtonWidget) ggui.Widget {
	return ui.ContextMenuFunc(card.Variant(postButton).Start().Radius(12), func() []ui.MenuEntry {
		return m.channelEntries(t.Channel)
	})
}

// postButton is a post's card.
var postButton = buttonLook("post", func(t *theme.Theme) ui.ButtonStyle {
	return ui.ButtonStyle{Fill: theme.Bg.In(t), Hover: theme.Popover.In(t), Label: theme.Fg, Border: cardLine.In(t)}
})

// tileLeast is the least a post of the gallery is wide.
const tileLeast = 340

// postTile is one post of a forum's gallery: who made it and when, its
// title, and its picture or how it begins, with its tags over that.
func postTile(m *Model, f *forumPart, t backend.Thread, k threadKind, open ggui.Action) ggui.Widget {
	titleInk, textInk := postInks(t)
	when := shortAgo(t.Channel.ID.Time(), m.Now())
	if strings.HasSuffix(when, " ago") && when[0] != '>' {
		when = "Posted " + when
	}
	who := t.First.Author.Name
	if who == "" {
		who = t.Owner.Name
	}
	head := widget.Padding(widget.Column(
		widget.Row(
			widget.Flexible(widget.Text(who).Size(14).LineHeight(18.0/14).Weight(ggui.WeightSemibold).Color(posterInk(t, textInk)).NoWrap().Ellipsis()),
			widget.Text(when).Size(12).LineHeight(18.0/12).NoWrap(),
		).Gap(8).Align(widget.AlignCenter),
		widget.Box(postName(t, k, 16, titleInk)).Height(20).Clip(),
	).Gap(4).Stretch(), 14, 13, 11, 13)
	var face ggui.Widget
	if thumb := postPicture(t.First); thumb.URL != "" {
		face = widget.Box(widget.Stack(widget.AsyncImage(backend.Resized(thumb.URL, 1000, 1000)).Loader(loadImage).Fit(ggui.FitCover).
			Placeholder(widget.Fill(widget.Box(widget.EmptyBox()).Fill(theme.Muted)))).Expand()).Radius(8).Clip()
	} else {
		b := &bodyBuilder{m: m, msg: t.First, size: 16, ink: textInk, pressed: true}
		face = widget.Box(widget.Align(&overhang{BoxWidget: widget.Box(b.blocks(markup.Parse(t.First.Content), 0, false))}).Left().Top()).Pad(12, 12, 0, 12).
			Radius(8).Clip().Fill(theme.Bg).Border(1, cardLine)
	}
	over := widget.Stack(face).Expand()
	if tags := postTags(f, t); tags != nil {
		over = over.Over(widget.Align(tags).At(0, 1), ggui.Insets(12, 12, 8, 12))
	}
	return postPress(m, t, ui.ButtonWith(widget.Column(
		head,
		widget.Padding(widget.AspectRatio(1.5, over), 0, 13),
		widget.Padding(postFoot(m, f, t, 16, theme.MutedFg, ""), 12, 17, 13, 13),
	).Stretch(), open).Name("Open "+t.Channel.Name).Pad(0))
}

// fitRow lays as many of items side by side as there is room for, and last
// after them.
func fitRow(gap float64, last ggui.Widget, items ...ggui.Widget) ggui.Widget {
	return ggui.Custom(func(m *ggui.Mount) *fitRowNode {
		n := &fitRowNode{gap: gap, last: m.Slot(last)}
		for _, w := range items {
			n.items = append(n.items, m.Slot(w))
		}
		return n
	})
}

type fitRowNode struct {
	gap   float64
	last  ggui.ChildSlot
	items []ggui.ChildSlot
	shown int
}

// Layout implements ggui.CustomNode.
func (n *fitRowNode) Layout(lc *ggui.Layout, c ggui.Constraints) ggui.Size {
	free := ggui.Constraints{MaxW: c.MaxW, MaxH: c.MaxH}
	end := lc.Measure(n.last, free)
	x, high := 0.0, end.H
	n.shown = 0
	for _, item := range n.items {
		size := lc.Measure(item, free)
		if x+size.W+n.gap+end.W > c.MaxW {
			break
		}
		lc.Place(item, ggui.Pt(x, 0))
		x, high = x+size.W+n.gap, max(high, size.H)
		n.shown++
	}
	lc.Place(n.last, ggui.Pt(x, 0))
	return c.Constrain(ggui.Sz(c.MaxW, high))
}

// Paint implements ggui.CustomNode.
func (n *fitRowNode) Paint(pc *ggui.Paint) {
	for _, item := range n.items[:n.shown] {
		pc.Child(item)
	}
	pc.Child(n.last)
}
