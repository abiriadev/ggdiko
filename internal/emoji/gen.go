//go:build ignore

// gen writes data.txt from Unicode's emoji-test.txt
// (https://unicode.org/Public/emoji/latest/emoji-test.txt), for what each
// emoji is called, and Discord's own table of emoji, which is the JSON in
// its web client's script that begins with {"emojis":[{"names":
//
//	go run gen.go emoji-test.txt discord.json > data.txt
//
// The table gives the groups and their order, the names typed between
// colons, and which emoji come in tones of skin. Left out are the
// variants in those tones, and those newer than maxVersion, which the
// fonts of a system a few years old do not draw.
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
)

const maxVersion = 15.1

// categories are the groups of Discord's table, in its order.
var categories = []struct{ key, name string }{
	{"people", "People"}, {"nature", "Nature"}, {"food", "Food"}, {"activity", "Activities"},
	{"travel", "Travel"}, {"objects", "Objects"}, {"symbols", "Symbols"}, {"flags", "Flags"},
}

func main() {
	if len(os.Args) != 3 {
		log.Fatal("gen.go emoji-test.txt discord.json")
	}
	names := unicodeNames(os.Args[1])
	raw, err := os.ReadFile(os.Args[2])
	if err != nil {
		log.Fatal(err)
	}
	var table struct {
		Emojis []struct {
			Names        []string
			Surrogates   string
			HasDiversity bool
			Diversity    []string
		}
		EmojisByCategory map[string][2]int
	}
	if err := json.Unmarshal(raw, &table); err != nil {
		log.Fatal(err)
	}
	out := bufio.NewWriter(os.Stdout)
	defer out.Flush()
	for _, c := range categories {
		fmt.Fprintf(out, "# %s\n", c.name)
		at := table.EmojisByCategory[c.key]
		for _, e := range table.Emojis[at[0]:at[1]] {
			name, ok := names[plain(e.Surrogates)]
			if letter, found := strings.CutPrefix(e.Names[0], "regional_indicator_"); found {
				name, ok = "regional indicator "+letter, true
			}
			if !ok || len(e.Diversity) > 0 {
				continue
			}
			toned := ""
			if e.HasDiversity {
				toned = "+"
			}
			fmt.Fprintf(out, "%s\t%s\t%s\t%s\n", e.Surrogates, name, strings.Join(e.Names, " "), toned)
		}
	}
}

// plain is an emoji without the marks that ask for its colored form,
// which the two lists do not write alike.
func plain(glyph string) string { return strings.ReplaceAll(glyph, "\ufe0f", "") }

// unicodeNames are the names in emoji-test.txt, by the plain emoji.
func unicodeNames(path string) map[string]string {
	f, err := os.Open(path)
	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()
	out := map[string]string{}
	for in := bufio.NewScanner(f); in.Scan(); {
		head, tail, ok := strings.Cut(in.Text(), "; fully-qualified")
		if !ok {
			continue
		}
		// tail: "     # <emoji> E1.0 name"
		_, tail, _ = strings.Cut(tail, "# ")
		fields := strings.SplitN(tail, " ", 3)
		if len(fields) != 3 {
			continue
		}
		version, err := strconv.ParseFloat(strings.TrimPrefix(fields[1], "E"), 64)
		if err != nil || version > maxVersion || strings.Contains(fields[2], "skin tone") {
			continue
		}
		var glyph strings.Builder
		for _, code := range strings.Fields(head) {
			r, _ := strconv.ParseUint(code, 16, 32)
			glyph.WriteRune(rune(r))
		}
		out[plain(glyph.String())] = fields[2]
	}
	return out
}
