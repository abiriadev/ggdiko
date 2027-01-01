package live

import (
	"slices"
	"testing"

	"github.com/abiriadev/ggdiko/internal/backend"
)

func TestFavoriteGIFs(t *testing.T) {
	gif := func(name string) backend.GIF {
		return backend.GIF{Title: name, URL: "https://example.com/" + name, Preview: backend.Picture{URL: "https://example.com/" + name + ".gif", Width: 20, Height: 300}}
	}
	part := boolField(2, true)
	for _, name := range []string{"one", "two", "three", "two"} {
		var err error
		if part, err = keepGIF(part, gif(name), true); err != nil {
			t.Fatal(err)
		}
	}
	part, _ = keepGIF(part, gif("one"), false)
	if got, want := favoriteGIFs(part), []backend.GIF{gif("two"), gif("three")}; !slices.Equal(got, want) {
		t.Errorf("kept %+v", got)
	}
	if !protoBool(part, 2, false) {
		t.Error("lost what it did not know")
	}
	for src, want := range map[string]string{
		"//media.tenor.com/abcAAAPo/tea.mp4":                                                    "https://media.tenor.com/abcAAAAd/tea.gif",
		"https://images-ext-1.discordapp.net/external/x/https/media.tenor.com/abcAAAPo/tea.mp4": "https://media.tenor.com/abcAAAAd/tea.gif",
		"https://example.com/tea.webp":                                                          "https://example.com/tea.webp",
	} {
		if got := keptPicture(src, 1, 1).URL; got != want {
			t.Errorf("%s is shown as %s", src, got)
		}
	}
}
