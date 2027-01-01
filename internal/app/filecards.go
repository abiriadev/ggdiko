package app

import (
	"context"
	"errors"
	"image/color"
	"io"
	"path"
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
)

const (
	// textCardWidth is how wide the card of a text file is, and
	// textCardHeight and textCardOpen how much of the text it shows, folded
	// and unfolded.
	textCardWidth  = 302
	textCardHeight = 126
	textCardOpen   = 500
	// maxTextBytes is how much of a text file is read: a longer one is
	// only named.
	maxTextBytes = 100 << 10
)

// showsText reports whether a file is one that Discord shows the text of.
func showsText(a backend.Attachment) bool {
	if a.Size > maxTextBytes || a.Picture.URL != "" {
		return false
	}
	if strings.HasPrefix(a.ContentType, "text/") || strings.HasPrefix(a.ContentType, "application/json") {
		return true
	}
	_, known := codeLanguage(strings.TrimPrefix(path.Ext(a.Name), "."))
	return known
}

func isAudio(a backend.Attachment) bool { return strings.HasPrefix(a.ContentType, "audio/") }

// readTexts are the text files read so far, by their addresses without
// what signs them.
var readTexts sync.Map

// readText fetches a text file. It is a variable for the tests.
var readText = func(ctx context.Context, url string) (string, error) {
	key, _, _ := strings.Cut(url, "?")
	if text, ok := readTexts.Load(key); ok {
		return text.(string), nil
	}
	if strings.HasPrefix(url, "demo:") {
		return "Things to bring\n\n- tea, the good one\n- the big pot\n- cups for eight\n- a kettle that works\n- biscuits\n", nil
	}
	if !strings.HasPrefix(url, "https://cdn.discordapp.com/") {
		return "", errors.New("not a file of Discord's")
	}
	body, err := fetch(ctx, url)
	if err != nil {
		return "", err
	}
	defer body.Close()
	data, err := io.ReadAll(io.LimitReader(body, maxTextBytes+1))
	if err != nil {
		return "", err
	}
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	if len(data) > maxTextBytes || !utf8.ValidString(text) {
		return "", errors.New("not a text to show")
	}
	readTexts.Store(key, text)
	return text, nil
}

// textCard shows the beginning of a text file over its name, and more of
// it when it is unfolded. It is the card of any file until the text is
// there, and if it cannot be had.
func textCard(a backend.Attachment) ggui.Widget {
	return ggui.Component(func(b ggui.Build) ggui.Widget {
		type read struct {
			text string
			ok   bool
		}
		got := ggui.State(read{})
		key, _, _ := strings.Cut(a.URL, "?")
		if text, ok := readTexts.Load(key); ok {
			got = ggui.State(read{text.(string), true})
		} else {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			b.OnCleanup(cancel)
			port := b.Port()
			go func() {
				if text, err := readText(ctx, a.URL); err == nil {
					port.Post(func(u ggui.UI) { u.Set(got, read{text, true}) })
				}
			}()
		}
		return ggui.View(got, func(r read) ggui.Widget {
			if !r.ok {
				return fileCard(a)
			}
			return textCardOf(a, r.text)
		})
	})
}

func textCardOf(a backend.Attachment, text string) ggui.Widget {
	open := ggui.State(false)
	lines := strings.Count(strings.TrimSuffix(text, "\n"), "\n") + 1
	lang := strings.TrimPrefix(path.Ext(a.Name), ".")
	shown := strings.ReplaceAll(strings.TrimSuffix(text, "\n"), "\t", "    ")
	paper := ggui.View(open, func(full bool) ggui.Widget {
		height := float64(textCardHeight)
		if full {
			height = min(textCardOpen, max(textCardHeight, float64(lines)*16+30))
		}
		code := widget.Padding(codeText(shown, lang, 16.0/codeSize, false), 16)
		var in ggui.Widget = widget.Scroll(code).Horizontal()
		if full {
			in = widget.Scroll(in)
		}
		return widget.Box(thinBar(in)).Height(height - 2).Clip()
	})
	url := a.URL
	icon := func(name string, src ggui.Widget, do ggui.Action) ggui.Widget {
		return ui.Tooltip(ui.ButtonWith(src, do).Ghost().Pad(0).Radius(4).Name(name), name)
	}
	fold := ggui.View(open, func(full bool) ggui.Widget {
		mark, name := lucide.ChevronDown.Icon(), "Expand ("+countOf(lines, "line")+")"
		if full {
			mark, name = lucide.ChevronUp.Icon(), "Collapse"
		}
		return ui.Tooltip(ui.ButtonWith(mark.Size(20), ggui.SetTo(open, !full)).Variant(cardButton).Size(foldSize).Name(name), name)
	})
	foot := widget.Row(
		fold,
		widget.Expanded(widget.Column(
			widget.Text(a.Name).Size(14).LineHeight(18.0/14).NoWrap().Ellipsis(),
			widget.Text(strconv.FormatInt((a.Size+1023)/1024, 10)+" KB").Size(12).LineHeight(16.0/12).Color(subtleColor).NoWrap(),
		)),
		icon("View whole file", lucide.Maximize2.Icon().Size(18), func(ggui.UI) { _ = platform.OpenURL(url) }),
		widget.Padding(icon("Download", lucide.Download.Icon().Size(18), func(ggui.UI) { _ = platform.OpenURL(url) }), 0, 4, 0, 8),
	).Gap(8).Align(widget.AlignCenter)
	return widget.Box(widget.Column(
		paper,
		widget.EmptyBox().Height(1).Fill(cardLine),
		widget.Box(foot).Height(64).Pad(0, 11).Fill(theme.Card),
	).Stretch()).MaxWidth(textCardWidth).Radius(8).Clip().Border(1, cardLine)
}

var (
	// cardButton is a button in a card of a message.
	cardButton = ui.NewVariant("card", func(t *theme.Theme) ui.ButtonStyle {
		return ui.ButtonStyle{Fill: cardButtonFill, Hover: hoveredFill.In(t), Label: strongColor, Border: barLine.In(t)}
	})
	foldSize = ui.NewVariant("fold", func(*theme.Theme) ui.ButtonSize {
		return ui.ButtonSize{Height: 40, Square: true, Radius: 8, IconSize: 20}
	})
)

// audioCard is the card of a sound: its name and size over the bar that
// Discord plays it with. The client does not play files yet: the button
// opens it in the browser.
func audioCard(a backend.Attachment) ggui.Widget {
	url := a.URL
	opens := func(ggui.UI) { _ = platform.OpenURL(url) }
	mono := func(text string) *widget.TextWidget {
		return widget.Text(text).Size(12).LineHeight(1).Weight(ggui.WeightMedium).Font(ggui.DefaultMonoFont()).Color(color.White).NoWrap()
	}
	name := widget.RichText(widget.Span(a.Name).Color(linkColor).OnTap(func() { _ = platform.OpenURL(url) })).
		Size(16).LineHeight(1.25).NoWrap().Ellipsis()
	head := widget.Row(
		widget.Box(widget.Center(lucide.FileMusic.Icon().Size(28).Color(subtleColor))).Size(24, 40),
		widget.Expanded(widget.Column(name,
			widget.Text(byteSize(a.Size)).Size(12).LineHeight(16.0/12).Color(theme.MutedFg).NoWrap(),
		)),
	).Gap(8).Align(widget.AlignCenter)
	bar := widget.Box(widget.Row(
		ui.ButtonWith(widget.Box(widget.Center(lucide.Play.Icon().Size(20).Color(color.White))).Size(32, 32), opens).Ghost().Pad(0).Radius(8).Name("Play "+a.Name),
		widget.Padding(mono("-:-- / -:--"), 0, 10, 0, 12),
		widget.Expanded(widget.EmptyBox().Height(6).Radius(3).Fill(color.NRGBA{0xc9, 0xca, 0xce, 0x4d})),
		widget.EmptyBox().Width(6),
		widget.Box(widget.Center(lucide.Volume2.Icon().Size(20).Color(color.White))).Size(32, 32),
	).Align(widget.AlignCenter)).Height(32).Radius(8).Fill(color.NRGBA{A: 0x66})
	return widget.Box(widget.Column(head, bar).Gap(4).Stretch()).Pad(16).Radius(8).MaxWidth(fileCardWidth).
		Fill(theme.Card).Border(1, cardLine)
}
