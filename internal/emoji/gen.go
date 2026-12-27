//go:build ignore

// gen writes data.txt from Unicode's emoji-test.txt
// (https://unicode.org/Public/emoji/latest/emoji-test.txt):
//
//	go run gen.go < emoji-test.txt > data.txt
//
// It keeps the fully-qualified emoji a keyboard shows, without the skin
// tone variants, and none newer than maxVersion, which the fonts of a
// system a few years old still draw.
package main

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"
)

const maxVersion = 15.1

func main() {
	in := bufio.NewScanner(os.Stdin)
	out := bufio.NewWriter(os.Stdout)
	defer out.Flush()
	group, wrote := "", ""
	for in.Scan() {
		line := in.Text()
		if name, ok := strings.CutPrefix(line, "# group: "); ok {
			group = name
			continue
		}
		if group == "Component" || strings.HasPrefix(line, "#") {
			continue
		}
		head, tail, ok := strings.Cut(line, "; fully-qualified")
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
		if group != wrote {
			fmt.Fprintf(out, "# %s\n", group)
			wrote = group
		}
		fmt.Fprintf(out, "%s\t%s\n", glyph.String(), fields[2])
	}
}
