package app

import (
	"slices"
	"strings"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/platform"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// textFiles are the endings of the names of files that Discord shows the
// text of, however long they are and whatever they are sent as.
var textFiles = func() map[string]bool {
	out := map[string]bool{}
	for _, end := range strings.Fields(`
1c 4d SAS abnf accesslog actionscript ada adoc alan angelscript ansi apache
apacheconf applescript arcade arduino arm armasm as asc asciidoc aspectj ass
atom autohotkey autoit avrasm awk axapta bash basic bat bbcode bf bind blade
bnf brainfuck c c++ cal capnp capnproto cc chaos chapel chpl cisco clj
clojure cls cmake cmake.in cmd coffee coffeescript console coq cos cpc cpp
cr craftcms crm crmsh crystal cs csharp cshtml cson csp css csv cxx cypher d
dart delphi dfm diff django dns docker dockerfile dos dpr dsconfig dst dts
dust dylan ebnf elixir elm erl erlang ex extempore f90 f95 fix fortran
freepascal fs fsharp gams gauss gawk gcode gdscript gemspec gf gherkin glsl
gms gn gni go godot golang golo gololang gradle graph groovy gss gyp h h++
haml handlebars haskell haxe hbs hcl hh hpp hs html html.handlebars html.hbs
http https hx hxx hy hylang i i7 iced iecst inform7 ini ino instances iol
irb irpf90 java javascript jinja jolie js json jsonc jsp jsx julia
julia-repl k kaos kdb kotlin kt lasso lassoscript lazarus ldif leaf lean
less lfm lisp livecodeserver livescript ln lock log lpr ls lua mak make
makefile markdown mathematica matlab mawk maxima md mel mercury mirc mizar
mk mkd mkdown ml mm mma mojolicious monkey moon moonscript mrc n1ql nawk nc
never nginx nginxconf nim nimrod nix nsis obj-c obj-c++ objc objective-c++
objectivec ocaml ocl ol openscad osascript oxygene p21 parser3 pas pascal
patch pcmk perl pf pf.conf pgsql php php3 php4 php5 php6 php7 pl plaintext
plist pm podspec pony postgres postgresql powershell pp processing profile
prolog properties proto protobuf ps ps1 puppet py pycon python python-repl
qml r razor razor-cshtml rb re reasonml rebol red red-system redbol rf rib
robot rpm rpm-spec rpm-specfile rs rsl rss ruby ruleslanguage rust sas sc
scad scala scheme sci scilab scl scss sh shell shexc smali smalltalk sml sol
solidity spec specfile sql srt ssa st stan stanfuncs stata step stp
structured-text styl stylus subunit supercollider svelte svg swift tao tap
tcl terraform tex text tf thor thrift tk toml tp ts tsql tsx ttml twig txt
typescript unicorn-rails-log v vala vb vba vbnet vbs vbscript verilog vhdl
vim vtt wl x++ x86asm xhtml xjb xl xml xpath xq xquery xsd xsl xtlang xtm
yaml yml zep zephir zone zsh
`) {
		out[end] = true
	}
	return out
}()

// fileEnding is what the name of a file ends in: all of it if it has no dot.
func fileEnding(name string) string { return name[strings.LastIndex(name, ".")+1:] }

// showsText reports whether a file is one that Discord shows the text of.
func showsText(a backend.Attachment) bool {
	return a.Picture.URL == "" && textFiles[fileEnding(a.Name)]
}

// isAudio reports whether a file is played where it is, which goes by its
// name too.
func isAudio(a backend.Attachment) bool {
	return a.ContentType != "" && slices.Contains([]string{"mp3", "m4a", "ogg", "opus", "wav", "flac"}, strings.ToLower(fileEnding(a.Name)))
}

// audioCard is the card of a sound: its name and size over the bar that it
// is played with.
func audioCard(m *Model, a backend.Attachment) ggui.Widget {
	url := a.URL
	name := widget.RichText(widget.Span(a.Name).Color(linkColor).OnTap(func() { _ = platform.OpenURL(url) })).
		Size(16).LineHeight(1.25).NoWrap().Ellipsis()
	head := widget.Row(
		widget.Box(widget.Center(lucide.FileMusic.Icon().Size(28).Color(subtleColor))).Size(24, 40),
		widget.Expanded(widget.Column(name,
			widget.Text(byteSize(a.Size)).Size(12).LineHeight(16.0/12).Color(theme.MutedFg).NoWrap(),
		)),
	).Gap(8).Align(widget.AlignCenter)
	return widget.Box(widget.Column(head, soundBar(m.soundOf(a))).Gap(4).Stretch()).Pad(16).Radius(8).MaxWidth(fileCardWidth).
		Fill(theme.Card).Border(1, cardLine)
}
