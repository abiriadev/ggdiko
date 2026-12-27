package live

import (
	"testing"

	"github.com/diamondburned/arikawa/v3/discord"

	"github.com/abiriadev/ggdiko/internal/backend"
)

func TestAttachmentConversion(t *testing.T) {
	image := attachment(discord.Attachment{
		Filename: "SPOILER_cat.png", ContentType: "image/png", Size: 2048,
		URL: "https://cdn.discordapp.com/attachments/1/2/SPOILER_cat.png?ex=1", Proxy: "https://media.discordapp.net/attachments/1/2/SPOILER_cat.png?ex=1",
		Width: 800, Height: 600,
	})
	if !image.Spoiler || image.Video || image.Picture.Width != 800 || image.Picture.URL == "" {
		t.Errorf("image = %+v", image)
	}
	if got, want := backend.Resized(image.Picture.URL, 400, 300), "https://media.discordapp.net/attachments/1/2/SPOILER_cat.png?ex=1&width=400&height=300"; got != want {
		t.Errorf("resized = %q, want %q", got, want)
	}

	video := attachment(discord.Attachment{Filename: "clip.mp4", ContentType: "video/mp4", Proxy: "https://media.discordapp.net/attachments/1/2/clip.mp4", Width: 1280, Height: 720})
	if !video.Video || video.Picture.URL != "https://media.discordapp.net/attachments/1/2/clip.mp4?format=webp" {
		t.Errorf("video = %+v", video)
	}

	// No type: the name decides.
	old := attachment(discord.Attachment{Filename: "old.JPG", Proxy: "https://media.discordapp.net/x.jpg", Width: 10, Height: 10})
	if old.Picture.URL == "" {
		t.Errorf("an untyped picture = %+v", old)
	}

	file := attachment(discord.Attachment{Filename: "notes.txt", ContentType: "text/plain; charset=utf-8", Size: 12})
	if file.Picture.URL != "" || file.Video || file.Spoiler {
		t.Errorf("file = %+v", file)
	}
}

func TestEmbedConversion(t *testing.T) {
	rich := embed(discord.Embed{
		Type: discord.NormalEmbed, Title: "Title", Description: "text", URL: "https://example.com", Color: 0x5865f2,
		Author: &discord.EmbedAuthor{Name: "author"}, Footer: &discord.EmbedFooter{Text: "footer"},
		Provider:  &discord.EmbedProvider{Name: "site"},
		Thumbnail: &discord.EmbedThumbnail{URL: "https://example.com/t.png", Proxy: "https://images-ext-1.discordapp.net/t.png", Width: 64, Height: 64},
		Fields:    []discord.EmbedField{{Name: "k", Value: "v", Inline: true}},
	})
	want := backend.Embed{
		Provider: "site", Author: "author", Title: "Title", URL: "https://example.com", Description: "text", Footer: "footer",
		Color:     0x5865f2,
		Thumbnail: backend.Picture{URL: "https://images-ext-1.discordapp.net/t.png", Width: 64, Height: 64},
		Fields:    []backend.EmbedField{{Name: "k", Value: "v", Inline: true}},
	}
	if !rich.Equal(want) {
		t.Errorf("rich embed = %+v\nwant %+v", rich, want)
	}

	// A bare picture's preview shows its thumbnail as the picture.
	bare := embed(discord.Embed{
		Type: discord.ImageEmbed, URL: "https://example.com/p.png",
		Thumbnail: &discord.EmbedThumbnail{URL: "https://example.com/p.png", Width: 640, Height: 480},
	})
	if bare.Image.URL != "https://example.com/p.png" || bare.Thumbnail.URL != "" || bare.Video {
		t.Errorf("image embed = %+v", bare)
	}
	gif := embed(discord.Embed{Type: discord.GIFVEmbed, Thumbnail: &discord.EmbedThumbnail{URL: "https://example.com/g.png"}, Video: &discord.EmbedVideo{URL: "https://example.com/g.mp4"}})
	if gif.Image.URL == "" || !gif.Video {
		t.Errorf("gif embed = %+v", gif)
	}
}
