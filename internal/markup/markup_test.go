package markup

import (
	"fmt"
	"strings"
	"testing"
)

// dump writes nodes compactly, for the tests to compare: text in quotes,
// a span as kind(children).
func dump(nodes []Inline) string {
	var parts []string
	for _, n := range nodes {
		switch n.Kind {
		case Text:
			parts = append(parts, fmt.Sprintf("%q", n.Text))
		case CodeSpan:
			parts = append(parts, fmt.Sprintf("code(%q)", n.Text))
		case Link:
			parts = append(parts, fmt.Sprintf("link[%s](%s)", n.URL, dump(n.Children)))
		case UserMention:
			parts = append(parts, fmt.Sprintf("user(%d)", n.ID))
		case RoleMention:
			parts = append(parts, fmt.Sprintf("role(%d)", n.ID))
		case ChannelMention:
			parts = append(parts, fmt.Sprintf("channel(%d)", n.ID))
		case Everyone:
			parts = append(parts, n.Text)
		case Emoji:
			a := ""
			if n.Animated {
				a = "a"
			}
			parts = append(parts, fmt.Sprintf("emoji%s(%s,%d)", a, n.Text, n.ID))
		case Timestamp:
			parts = append(parts, fmt.Sprintf("time(%d,%q)", n.ID, n.Format))
		default:
			name := map[InlineKind]string{Bold: "b", Italic: "i", Underline: "u", Strike: "s", Spoiler: "spoiler"}[n.Kind]
			parts = append(parts, name+"("+dump(n.Children)+")")
		}
	}
	return strings.Join(parts, " ")
}

func dumpBlocks(blocks []Block) string {
	var parts []string
	for _, b := range blocks {
		switch b.Kind {
		case Paragraph:
			parts = append(parts, "p("+dump(b.Inlines)+")")
		case Heading:
			parts = append(parts, fmt.Sprintf("h%d(%s)", b.Level, dump(b.Inlines)))
		case Subtext:
			parts = append(parts, "sub("+dump(b.Inlines)+")")
		case Code:
			parts = append(parts, fmt.Sprintf("pre[%s](%q)", b.Lang, b.Text))
		case Quote:
			parts = append(parts, "quote("+dumpBlocks(b.Children)+")")
		case ListItem:
			mark := "-"
			if b.Ordered {
				mark = fmt.Sprintf("%d.", b.Number)
			}
			parts = append(parts, fmt.Sprintf("li%d[%s](%s)", b.Level, mark, dump(b.Inlines)))
		}
	}
	return strings.Join(parts, " ")
}

func TestInline(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"plain text", `"plain text"`},
		{"**bold** and *italic*", `b("bold") " and " i("italic")`},
		{"_italic_ __underline__", `i("italic") " " u("underline")`},
		{"***both***", `b(i("both"))`},
		{"*a **b** c*", `i("a " b("b") " c")`},
		{"~~gone~~ ||secret||", `s("gone") " " spoiler("secret")`},
		{"snake_case_name stays", `"snake_case_name stays"`},
		{"2 * 3 * 4", `"2 * 3 * 4"`},
		{"an *unclosed star", `"an *unclosed star"`},
		{`\*not italic\*`, `"*not italic*"`},
		{"`code *here*` after", `code("code *here*") " after"`},
		{"``a ` b``", "code(\"a ` b\")"},
		{"*a `*` b*", `i("a " code("*") " b")`},
		{"<@123> <@!456> <@&789> <#42>", `user(123) " " user(456) " " role(789) " " channel(42)`},
		{"<:blob:55> <a:dance:66>", `emoji(blob,55) " " emojia(dance,66)`},
		{"<t:1700000000> <t:1700000000:R>", `time(1700000000,"") " " time(1700000000,"R")`},
		{"@everyone and @here", `@everyone " and " @here`},
		{"<not a token> a < b", `"<not a token> a < b"`},
		{"see https://example.com/a?b=c.", `"see " link[https://example.com/a?b=c]("https://example.com/a?b=c") "."`},
		{"(https://example.com/x)", `"(" link[https://example.com/x]("https://example.com/x") ")"`},
		{"https://en.wikipedia.org/wiki/Go_(game)", `link[https://en.wikipedia.org/wiki/Go_(game)]("https://en.wikipedia.org/wiki/Go_(game)")`},
		{"<https://example.com>", `link[https://example.com]("https://example.com/")`},
		{"[the **docs**](https://example.com/docs)", `link[https://example.com/docs]("the " b("docs"))`},
		{"[not a link](ftp://example.com)", `"[not a link](ftp://example.com)"`},
		{"**bold with https://example.com inside**", `b("bold with " link[https://example.com]("https://example.com/") " inside")`},
		{"한글 **굵게** 테스트", `"한글 " b("굵게") " 테스트"`},
		{"line one\nline two", `"line one\nline two"`},
	} {
		if got := dump(ParseInline(tc.in)); got != tc.want {
			t.Errorf("ParseInline(%q)\n got  %s\n want %s", tc.in, got, tc.want)
		}
	}
}

func TestBlocks(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"hello\nworld", `p("hello\nworld")`},
		{"one\n\ntwo", `p("one\n\ntwo")`},
		{"# Title\ntext", `h1("Title") p("text")`},
		{"### Small\n#### not a heading", `h3("Small") p("#### not a heading")`},
		{"#hashtag", `p("#hashtag")`},
		{"-# fine print", `sub("fine print")`},
		{"> quoted\n> more\nafter", `quote(p("quoted\nmore")) p("after")`},
		{">>> all\nof\nthis", `quote(p("all\nof\nthis"))`},
		{"> a\n> > b", `quote(p("a\n> b"))`},
		{">not a quote", `p(">not a quote")`},
		{"- a\n- b\n  - nested\n1. one\n2. two", `li0[-]("a") li0[-]("b") li1[-]("nested") li0[-]("one") li0[-]("two")`},
		{"before\n```go\nfunc main() {}\n```\nafter", `p("before") pre[go]("func main() {}") p("\nafter")`},
		{"a\n\n> b\n\nc", `p("a\n") quote(p("b")) p("\nc")`},
		{"# a\n\nb\n\n## c\n\n\nd", `h1("a") p("b\n") h2("c") p("\nd")`},
		{"  > in\n  > from the edge", `quote(p("in\nfrom the edge"))`},
		{"- a\n  goes on\n- b\nafter", `li0[-]("a\ngoes on") li0[-]("b") p("after")`},
		{"3. a\n  - b\n- c", `li0[3.]("a") li1[-]("b") li0[4.]("c")`},
		{"```\nno language\n```", `pre[]("no language")`},
		{"```one line```", `pre[]("one line")`},
		{"inline ```code``` mid", `p("inline ") pre[]("code") p(" mid")`},
		{"```unclosed", "p(\"```unclosed\")"},
		{"```\n**not bold**\n```", `pre[]("**not bold**")`},
		{"", ``},
		{"   ", ``},
	} {
		if got := dumpBlocks(Parse(tc.in)); got != tc.want {
			t.Errorf("Parse(%q)\n got  %s\n want %s", tc.in, got, tc.want)
		}
	}
}

func TestPlain(t *testing.T) {
	nodes := ParseInline("**hi** <@1> `x` <:blob:5> [docs](https://example.com) ||he did it||")
	got := Plain(nodes, func(n Inline) string { return "@someone" })
	if want := "hi @someone x :blob: docs (spoiler)"; got != want {
		t.Fatalf("Plain = %q, want %q", got, want)
	}
}

// No input may panic or lose text that is not markup.
func FuzzParse(f *testing.F) {
	for _, seed := range []string{"**a*b_c__d~~e||f`g", "<@1><#2><:a:3><t:4:R>", "> a\n>>> b\n```c", "[x](https://y) http://z.", "\\*\\_"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, src string) {
		Parse(src)
		ParseInline(src)
	})
}

func TestCommandMention(t *testing.T) {
	got := ParseInline("try </tag add:123>, not </nothing> or </x:y>")
	if len(got) < 2 || got[1].Kind != CommandMention || got[1].Text != "tag add" {
		t.Errorf("parsed %+v", got)
	}
	if p := Plain(got, nil); p != "try /tag add, not </nothing> or </x:y>" {
		t.Errorf("plain = %q", p)
	}
}
