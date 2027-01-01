package app

import (
	"context"
	"errors"
	"io"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/platform"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/markup"
)

const (
	// textCardWidth is the least width of the card of a text file, and
	// textCardShare the most of the window's. textCardLeast and textCardOpen
	// are how tall its text is, and textCardFolded how tall at most while it
	// is folded.
	textCardWidth  = 302
	textCardShare  = 0.5
	textCardLeast  = 118
	textCardFolded = 126
	textCardOpen   = 500
	// foldedLines and openLines are how many lines there are in it.
	foldedLines = 6
	openLines   = 100
	// maxTextBytes is how much of a text file is read.
	maxTextBytes = 50001
	// textViewerWidth is how wide the dialog with all of it is.
	textViewerWidth = 1024
)

// fileText is the text of a file, and how many bytes more there are.
type fileText struct {
	text string
	left int64
}

// readTexts are the text files read so far, by their addresses without
// what signs them.
var readTexts sync.Map

// readText fetches the beginning of a text file that has size bytes. It is a
// variable for the tests.
var readText = func(ctx context.Context, url string, size int64) (fileText, error) {
	key, _, _ := strings.Cut(url, "?")
	if text, ok := readTexts.Load(key); ok {
		return text.(fileText), nil
	}
	if strings.HasPrefix(url, "demo:") {
		return fileText{text: "Things to bring\n\n- tea, the good one\n- the big pot\n- cups for eight\n- a kettle that works\n- biscuits\n"}, nil
	}
	if !strings.HasPrefix(url, "https://cdn.discordapp.com/") {
		return fileText{}, errors.New("not a file of Discord's")
	}
	body, err := fetch(ctx, url)
	if err != nil {
		return fileText{}, err
	}
	defer body.Close()
	data, err := io.ReadAll(io.LimitReader(body, maxTextBytes))
	if err != nil {
		return fileText{}, err
	}
	out := fileText{left: max(0, size-int64(len(data)))}
	// The last letter may be cut in two.
	for i := 0; out.left > 0 && i < utf8.UTFMax && !utf8.Valid(data); i++ {
		data = data[:len(data)-1]
	}
	if !utf8.Valid(data) {
		return fileText{}, errors.New("not a text to show")
	}
	out.text = strings.ReplaceAll(string(data), "\r\n", "\n")
	readTexts.Store(key, out)
	return out, nil
}

// textCard shows the beginning of a text file over its name, and more of
// it when it is unfolded. It is the card of any file until the text is
// there, and if it cannot be had.
func textCard(m *Model, a backend.Attachment) ggui.Widget {
	return ggui.Component(func(b ggui.Build) ggui.Widget {
		type read struct {
			fileText
			ok bool
		}
		got := ggui.State(read{})
		key, _, _ := strings.Cut(a.URL, "?")
		if text, ok := readTexts.Load(key); ok {
			got = ggui.State(read{text.(fileText), true})
		} else {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			b.OnCleanup(cancel)
			port := b.Port()
			go func() {
				if text, err := readText(ctx, a.URL, a.Size); err == nil {
					port.Post(func(u ggui.UI) { u.Set(got, read{text, true}) })
				}
			}()
		}
		return ggui.View(got, func(r read) ggui.Widget {
			if !r.ok {
				return fileCard(a)
			}
			return textCardOf(m, a, r.fileText)
		})
	})
}

// textLook is how the text of a file is shown: as what language, whether
// its lines wrap, and whether markdown is drawn as what it stands for.
type textLook struct {
	lang       *ggui.StateValue[string]
	wrap, mark *ggui.StateValue[bool]
}

// isMarkdown reports whether a language is one that can be drawn.
func isMarkdown(lang string) bool {
	return slices.Contains([]string{"markdown", "md", "mkd", "mkdown"}, lang)
}

// view draws text as it is to look.
func (l textLook) view(m *Model, text, notice string, pad ggui.EdgeInsets) ggui.Widget {
	type look struct {
		lang       string
		wrap, mark bool
	}
	now := ggui.Derived(func(r ggui.Read) look { return look{r.Get(l.lang), r.Get(l.wrap), r.Get(l.mark)} })
	return ggui.View(now, func(now look) ggui.Widget {
		if now.mark && isMarkdown(now.lang) && m != nil {
			return widget.Padding(fileMarkdown(m, text, strings.TrimSpace(notice)), 8, 16)
		}
		code := codeText(strings.ReplaceAll(text+notice, "\t", "    "), now.lang, 16.0/codeSize, now.wrap)
		padded := widget.Padding(code, pad.Top, pad.Right, pad.Bottom, pad.Left)
		if now.wrap {
			return padded
		}
		return widget.Scroll(padded).Horizontal()
	})
}

func textCardOf(m *Model, a backend.Attachment, file fileText) ggui.Widget {
	open := ggui.State(false)
	look := textLook{ggui.State(strings.ToLower(a.Name[strings.LastIndex(a.Name, ".")+1:])), ggui.State(true), ggui.State(true)}
	all := strings.Split(file.text, "\n")
	paper := ggui.View(open, func(full bool) ggui.Widget {
		most := foldedLines
		if full {
			most = openLines
		}
		notice := ""
		switch left := len(all) - most; {
		case file.left > 0:
			notice = "... (" + wholeKB(file.left) + " left)"
		case full && left > 0:
			notice = "\n... (" + countOf(left, "line") + " left)"
		}
		text := look.view(m, strings.Join(all[:min(most, len(all))], "\n"), notice, ggui.EdgeInsets{Top: 16, Right: 26, Bottom: 8, Left: 16})
		tall := ggui.Map(look.tall(m), func(tall bool) float64 {
			if full || tall {
				return textCardOpen - 2
			}
			return textCardFolded - 2
		})
		return capped(widget.Box(thinBar(widget.Scroll(text))).MinHeight(textCardLeast-2), tall)
	})
	icon := func(name string, src ggui.Widget, do ggui.Action) ggui.Widget {
		return ui.Tooltip(ui.ButtonWith(src, do).Ghost().Pad(0).Radius(4).Name(name), name)
	}
	var foot []ggui.Widget
	if len(all) > foldedLines {
		lines := countOf(len(all), "line")
		if file.left > 0 {
			lines = "More than " + lines
		}
		foot = append(foot, widget.Padding(ggui.View(open, func(full bool) ggui.Widget {
			mark, name := lucide.ChevronDown.Icon(), "Expand ("+lines+")"
			if full {
				mark, name = lucide.ChevronUp.Icon(), "Collapse ("+lines+")"
			}
			return ui.Tooltip(ui.ButtonWith(mark.Size(20), ggui.SetTo(open, !full)).Variant(cardButton).Size(foldSize).Name(name), name)
		}), 0, 8, 0, 0))
	}
	foot = append(foot, widget.Expanded(widget.Padding(textFileName(a), 0, 16, 0, 0)),
		look.language(widget.PopupStart),
		widget.Padding(icon("View whole file", lucide.Maximize2.Icon().Size(18), func(u ggui.UI) { look.show(u, m, a, file) }), 0, 0, 0, 16),
		widget.Padding(look.more(a), 0, 4, 0, 16))
	card := widget.Box(widget.Column(
		widget.Box(paper).Fill(theme.Bg),
		widget.EmptyBox().Height(1).Fill(cardLine),
		widget.Box(widget.Row(foot...).Align(widget.AlignCenter)).Pad(12).Fill(theme.Card),
	).Stretch()).MinWidth(textCardWidth).Radius(8).Clip().Border(1, cardLine)
	most := 640.0
	if m != nil && m.width > 0 {
		most = max(textCardWidth, m.width*textCardShare)
	}
	return fitContent(card, most)
}

// tall reports whether the text is not cut at so many lines, as markdown
// that is drawn is not.
func (l textLook) tall(m *Model) ggui.Source[bool] {
	return ggui.Derived(func(r ggui.Read) bool { return m != nil && r.Get(l.mark) && isMarkdown(r.Get(l.lang)) })
}

func textFileName(a backend.Attachment) ggui.Widget {
	return ui.Tooltip(widget.Column(
		widget.Text(a.Name).Size(14).LineHeight(18.0/14).NoWrap().Ellipsis(),
		widget.Text(wholeKB(a.Size)).Size(12).LineHeight(16.0/12).Color(subtleColor).NoWrap(),
	), a.Name+" ("+wholeKB(a.Size)+")")
}

// wholeKB is a size in thousands of bytes, rounded up, as Discord has it on
// these cards alone.
func wholeKB(n int64) string { return strconv.FormatInt((n+999)/1000, 10) + " KB" }

// more is the button with what else can be done with the text.
func (l textLook) more(a backend.Attachment) ggui.Widget {
	return ggui.View(l.lang, func(lang string) ggui.Widget {
		entries := []ui.MenuEntry{
			ui.MenuItem("Download", func(ggui.UI) { _ = platform.OpenURL(a.URL) }),
			ui.MenuCheck("Wrap Text", l.wrap),
		}
		if isMarkdown(lang) {
			entries = append(entries, ui.MenuCheck("Render Markdown", l.mark))
		}
		menu := ui.MenuWith(lucide.Ellipsis.Icon().Size(18), entries...).Name("More of " + a.Name)
		menu.Trigger().Ghost().Pad(0).Radius(4)
		menu.Popup().Side(widget.PopupTop).Align(widget.PopupStart)
		return ui.Tooltip(menu, "More")
	})
}

// language is the button that has the text read as another language.
func (l textLook) language(align widget.PopupAlignment) ggui.Widget {
	open := ggui.State(false)
	card := ggui.If(open, func() ggui.Widget {
		query := ggui.State("")
		list := ggui.View(query, func(q string) ggui.Widget {
			q = strings.ToLower(strings.TrimSpace(q))
			var rows []ggui.Widget
			for _, name := range textLanguages {
				if !strings.Contains(name, q) {
					continue
				}
				face := []ggui.Widget{widget.Expanded(widget.Text(name).Size(16).LineHeight(1.25).Weight(ggui.WeightMedium).Color(strongColor).NoWrap().Ellipsis())}
				rows = append(rows, ui.ButtonWith(ggui.View(l.lang, func(now string) ggui.Widget {
					if now == name {
						return widget.Row(append(face, lucide.Check.Icon().Size(16).Color(strongColor))...).Align(widget.AlignCenter)
					}
					return widget.Row(face...).Align(widget.AlignCenter)
				}), func(u ggui.UI) {
					u.Set(l.lang, name)
					u.Set(open, false)
				}).Variant(bareRow).Pad(10, 8).Radius(4).Name(name))
			}
			return thinBar(widget.Scroll(widget.Column(rows...).Stretch()))
		})
		return widget.Column(
			litField(40, widget.Padding(widget.Align(widget.AutoFocus(hinted(hintColor, widget.TextInput(query).Lines(1).Name("Search languages").
				Placeholder("Search languages").Style(ggui.TextStyle{Size: 16})))).Left(), 0, 11)),
			widget.Padding(widget.Box(list).Height(200), 4, 0, 4, 4),
		).Stretch()
	})
	pop := ui.PopoverWith(lucide.Code.Icon().Size(18), card).BindOpen(open).Name("Change language").
		Side(widget.PopupLeft).Align(align).Gap(8).Width(192).Pad(8, 8, 4, 8)
	pop.Trigger().Ghost().Pad(0).Radius(4)
	return ui.Tooltip(pop, "Change language")
}

// show opens all there is of the text in a dialog.
func (l textLook) show(u ggui.UI, m *Model, a backend.Attachment, file fileText) {
	look := textLook{ggui.State(u.Peek(l.lang)), ggui.State(u.Peek(l.wrap)), ggui.State(u.Peek(l.mark))}
	notice := ""
	if file.left > 0 {
		notice = "... (" + wholeKB(file.left) + " left)"
	}
	box := widget.Box(widget.HugY(widget.Column(
		widget.EmptyBox().Height(7),
		widget.Flexible(widget.Box(thinBar(widget.Scroll(look.view(m, file.text, notice, ggui.EdgeInsets{Top: 8, Right: 18, Bottom: 8, Left: 8})))).MinHeight(116)),
		ui.Divider(),
		widget.Padding(widget.Row(
			widget.Expanded(widget.Padding(textFileName(a), 0, 16, 0, 0)),
			look.language(widget.PopupEnd),
			widget.Padding(look.more(a), 0, 4, 0, 16),
		).Align(widget.AlignCenter), 16, 15),
	).Stretch())).MaxWidth(textViewerWidth).Radius(12).Clip().Fill(theme.Card).Border(1, theme.Border).Shadow(dialogShadow)
	u.Present(ggui.NewOverlay(ggui.OverlaySpec{
		Layer: ggui.LayerModal, Modal: true, TrapFocus: true, DismissOnEsc: true, DismissOnScrim: true,
		Scrim: windowScrim,
		Build: func(func()) ggui.Widget {
			return widget.Padding(widget.Center(widget.Semantics(box, ggui.RoleDialog, "Plaintext file previews")), 56, 24)
		},
	}))
}

// fileMarkdown draws the markdown of a file: its parts stand apart, where a
// message keeps its empty lines.
func fileMarkdown(m *Model, text, notice string) ggui.Widget {
	b := &bodyBuilder{m: m, size: 16, boxed: true}
	var parts, items []ggui.Widget
	for _, part := range markdownParts(text) {
		blocks := markup.Parse(part)
		for i, block := range blocks {
			if block.Kind == markup.Heading {
				size := []float64{24, 20, 16}[block.Level-1]
				parts = append(parts, b.text(block.Inlines, inlineStyle{weight: ggui.WeightSemibold, size: size, color: strongColor}, false))
				continue
			}
			if block.Kind == markup.ListItem {
				// The items of a list are right under one another.
				if i == 0 || blocks[i-1].Kind != markup.ListItem {
					parts, items = append(parts, nil), nil
				}
				items = append(items, b.listItem(block, false))
				parts[len(parts)-1] = widget.Column(items...)
				continue
			}
			parts = append(parts, b.block(block, 0, false))
		}
	}
	if notice != "" {
		parts = append(parts, widget.Text(notice).Color(subtleColor))
	}
	return widget.Column(parts...).Gap(8)
}

// markdownParts cuts markdown at its empty lines, but for those in a block
// of code.
func markdownParts(text string) []string {
	var parts, part []string
	fenced := false
	end := func() {
		if len(part) > 0 {
			parts = append(parts, strings.Join(part, "\n"))
			part = nil
		}
	}
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			fenced = !fenced
		}
		if !fenced && strings.TrimSpace(line) == "" {
			end()
			continue
		}
		part = append(part, line)
	}
	if fenced {
		part = append(part, "```")
	}
	end()
	return parts
}

// textLanguages are the languages a text can be read as, in Discord's order:
// first those it knows, then the other names of them.
var textLanguages = strings.Fields(`
ada agda ansi asciidoc asm awk bash batch c c-sharp caddy capnp cedar
cedarschema clojure cmake commonlisp cpp css d dart devicetree diff
dockerfile dot elisp elixir elm erlang fish fsharp gleam glsl go graphql
groovy haskell hcl hlsl html idris ini java javascript jinja2 jq json julia
kotlin lean lua luau markdown markdown_inline matlab meson ninja nix objc
ocaml perl php postscript powershell prolog python query r rego rescript
ron ruby rust scala scheme scss solidity sparql sql ssh-config starlark
styx svelte swift textproto thrift tlaplus toml tsx typescript typst
verilog vhdl vim vue wit x86asm xml yaml yuri zig zsh h hpp cc cxx c++ hxx
h++ hh arduino js node mjs cjs jsx ts mts cts rs cs csharp c# yml docker
gql hbs htm xhtml handlebars html.hbs html.handlebars htmlbars erb twig
craftcms xsl rss atom xsd plist svg mathml xjb wsf less kt kts pl pm ps ps1
psm1 psd1 pwsh tf tfvars sh shell console shellsession ex exs erl hs fs f#
ml mli sml re reasonml scm rkt clj edn rb cr crystal gemspec podspec irb
thor v sv svh objectivec mm obj-c obj-c++ objective-c++ dos bat cmd lisp
capnproto dts adoc patch golang jinja django jsp nixos arm mips armasm
mipsasm avrasm pgsql postgres postgresql n1ql gradle php-template cmake.in
md mkdown mkd py gyp ipython jsonc python-repl pycon node-repl clojure-repl
erlang-repl julia-repl jldoctest
`)

var (
	// cardButton is a button in a card of a message.
	cardButton = ui.NewVariant("card", func(t *theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Fill: cardButtonFill, Hover: hoveredFill.In(t), Label: strongColor, Border: barLine.In(t)}
	})
	foldSize = ui.NewVariant("fold", func(*theme.Theme) ui.ButtonSize {
		return ui.ButtonSize{Height: 40, Square: true, Radius: 8, IconSize: 20}
	})
)
