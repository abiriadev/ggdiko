package emoji

import (
	"strings"
	"testing"
)

func TestSplit(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"plain 12 #tag * star", "plain 12 #tag * star"},
		{"hi \U0001F600!", "hi |[\U0001F600]|!"},
		{"\U0001F600\U0001F601", "[\U0001F600]|[\U0001F601]"},
		{"\U0001F44D\U0001F3FD ok", "[\U0001F44D\U0001F3FD]| ok"},
		{"\u2764 \u2764\uFE0F", "[\u2764]| |[\u2764\uFE0F]"},
		{"1\uFE0F\u20E3 1", "[1\uFE0F\u20E3]| 1"},
		{"\U0001F1F0\U0001F1F7\U0001F1EF\U0001F1F5", "[\U0001F1F0\U0001F1F7]|[\U0001F1EF\U0001F1F5]"},
		{"\U0001F468\u200D\U0001F469\u200D\U0001F467.", "[\U0001F468\u200D\U0001F469\u200D\U0001F467]|."},
		{"\u00A9 \u2122\uFE0F \u00AE", "\u00A9 \u2122\uFE0F \u00AE"},
		{"\uD55C\uAE00 \u2B50", "\uD55C\uAE00 |[\u2B50]"},
	} {
		var got []string
		for _, p := range Split(tc.in) {
			if p.Emoji {
				p.Text = "[" + p.Text + "]"
			}
			got = append(got, p.Text)
		}
		if s := strings.Join(got, "|"); s != tc.want {
			t.Errorf("Split(%q) = %q, want %q", tc.in, s, tc.want)
		}
	}
}
