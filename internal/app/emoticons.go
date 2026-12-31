package app

import (
	"strings"
)

// emoticonOf are the faces typed with punctuation and the emoji Discord
// sends in their place.
var emoticonOf = map[string]string{
	":)": "\U0001F642", ":-)": "\U0001F642", "=)": "\U0001F642",
	":D": "\U0001F604", ":-D": "\U0001F604", "=D": "\U0001F604",
	":(": "\U0001F626", ":-(": "\U0001F626", "=(": "\U0001F626",
	";)": "\U0001F609", ";-)": "\U0001F609",
	":P": "\U0001F61B", ":-P": "\U0001F61B", "=P": "\U0001F61B", ":p": "\U0001F61B",
	":O": "\U0001F62E", ":-O": "\U0001F62E", ":o": "\U0001F62E",
	":|": "\U0001F610", ":-|": "\U0001F610",
	":'(": "\U0001F622", ">:(": "\U0001F620", ":@": "\U0001F620",
	"<3": "\u2764\uFE0F", "</3": "\U0001F494",
	":*": "\U0001F617", "B)": "\U0001F60E", "8)": "\U0001F60E",
	":$": "\U0001F633", "O:)": "\U0001F607", "]:)": "\U0001F608",
	":/": "\U0001F615", ":\\": "\U0001F615", ":-/": "\U0001F615",
}

// emoticons puts emoji in place of the faces typed with punctuation, as
// Discord does: only one that stands as a word by itself, and none in
// code.
func emoticons(text string) string {
	var out strings.Builder
	code := false
	for i, line := range strings.Split(text, "\n") {
		if i > 0 {
			out.WriteByte('\n')
		}
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			code = !code
			out.WriteString(line)
			continue
		}
		if code {
			out.WriteString(line)
			continue
		}
		inline := false
		for j, word := range strings.Split(line, " ") {
			if j > 0 {
				out.WriteByte(' ')
			}
			// A word between backticks is code too.
			ticks := strings.Count(word, "`")
			if e, ok := emoticonOf[word]; ok && !inline && ticks == 0 {
				word = e
			}
			if ticks%2 == 1 {
				inline = !inline
			}
			out.WriteString(word)
		}
	}
	return out.String()
}
