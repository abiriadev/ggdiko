package live

import (
	"strings"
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

	// An article has its thumbnail large, a video too and no words with
	// it, and white is no color.
	thumb := &discord.EmbedThumbnail{URL: "https://example.com/t.png", Width: 1200, Height: 630}
	article := embed(discord.Embed{Type: discord.ArticleEmbed, Title: "News", Description: "words", Thumbnail: thumb, Color: 0xffffff})
	if article.Image.URL != thumb.URL || article.Thumbnail.URL != "" || article.Description != "words" || article.Color != 0 {
		t.Errorf("article embed = %+v", article)
	}
	video := embed(discord.Embed{Type: discord.VideoEmbed, Title: "Tea", Description: "words", Thumbnail: thumb, Video: &discord.EmbedVideo{}})
	if video.Image.URL != thumb.URL || !video.Video || video.Description != "" {
		t.Errorf("video embed = %+v", video)
	}

	// A link straight to a video has no picture, which the proxy makes, and
	// the file of a GIF is the host's where the proxy has none.
	direct := embed(discord.Embed{Type: discord.VideoEmbed, URL: "https://example.com/a.mp4",
		Video: &discord.EmbedVideo{URL: "https://example.com/a.mp4", Proxy: "https://images-ext-1.discordapp.net/a.mp4", Width: 640, Height: 360}})
	if direct.VideoURL != "https://images-ext-1.discordapp.net/a.mp4" || direct.Image.Width != 640 || !strings.Contains(direct.Image.URL, "format=webp") {
		t.Errorf("link to a video = %+v", direct)
	}
	page := embed(discord.Embed{Type: discord.VideoEmbed, Thumbnail: thumb, Video: &discord.EmbedVideo{URL: "https://example.com/embed"}})
	if page.VideoURL != "" {
		t.Errorf("a page that plays a video = %+v", page)
	}
	loop := embed(discord.Embed{Type: discord.GIFVEmbed, Thumbnail: thumb, Video: &discord.EmbedVideo{URL: "https://example.com/g.mp4"}})
	if loop.VideoURL != "https://example.com/g.mp4" {
		t.Errorf("a GIF = %+v", loop)
	}

	// A link to several pictures comes as an embed for each.
	var list []backend.Embed
	for _, name := range []string{"a", "b", "c"} {
		e := backend.Embed{URL: "https://example.com/post", Image: backend.Picture{URL: name}}
		if name == "a" {
			e.Title = "Post"
		}
		list = addEmbed(list, e)
	}
	if len(list) != 1 || len(list[0].More) != 2 {
		t.Errorf("three pictures of a link = %+v", list)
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

func TestMovingPictures(t *testing.T) {
	const ext = "https://images-ext-1.discordapp.net/external/sig/https/"
	gifv := func(proxy, url string) backend.Picture {
		return embed(discord.Embed{Type: discord.GIFVEmbed, Thumbnail: &discord.EmbedThumbnail{Proxy: proxy, URL: url, Width: 20, Height: 10}}).Image
	}
	for name, c := range map[string]struct {
		got         backend.Picture
		url, moving string
	}{
		"a GIF sent as a file": {
			attachment(discord.Attachment{Filename: "a.gif", ContentType: "image/gif", Proxy: "https://media.discordapp.net/attachments/1/2/a.gif?ex=1", Width: 20, Height: 10}).Picture,
			"https://media.discordapp.net/attachments/1/2/a.gif?ex=1&format=webp", "https://media.discordapp.net/attachments/1/2/a.gif?ex=1",
		},
		"another picture": {
			attachment(discord.Attachment{Filename: "a.webp", ContentType: "image/webp", Proxy: "https://media.discordapp.net/attachments/1/2/a.webp", Width: 20, Height: 10}).Picture,
			"https://media.discordapp.net/attachments/1/2/a.webp?animated=true", "",
		},
		"a still one": {
			attachment(discord.Attachment{Filename: "a.png", ContentType: "image/png", Proxy: "https://media.discordapp.net/attachments/1/2/a.png?ex=1", Width: 20, Height: 10}).Picture,
			"https://media.discordapp.net/attachments/1/2/a.png?ex=1", "",
		},
		"a video": {
			attachment(discord.Attachment{Filename: "a.mp4", ContentType: "video/mp4", Proxy: "https://media.discordapp.net/attachments/1/2/a.mp4", Width: 20, Height: 10}).Picture,
			"https://media.discordapp.net/attachments/1/2/a.mp4?format=webp", "",
		},
		"the picker's GIF": {
			gifv(ext+"static.klipy.com/ii/a/b.webp", "https://static.klipy.com/ii/a/b.webp"),
			ext + "static.klipy.com/ii/a/b.webp", ext + "static.klipy.com/ii/a/b.webp?animated=true",
		},
		"Tenor's still": {
			gifv(ext+"media.tenor.com/xyzAAAAe/tea-time.png", "https://media.tenor.com/xyzAAAAe/tea-time.png"),
			ext + "media.tenor.com/xyzAAAAe/tea-time.png", "https://media.tenor.com/xyzAAAAd/tea-time.gif",
		},
		"Tenor's GIF": {
			gifv(ext+"media1.tenor.com/m/xyzAAAAC/tea-time.gif", "https://media1.tenor.com/m/xyzAAAAC/tea-time.gif"),
			ext + "media1.tenor.com/m/xyzAAAAC/tea-time.gif?format=webp", ext + "media1.tenor.com/m/xyzAAAAC/tea-time.gif",
		},
		"one that is not known": {
			gifv(ext+"example.com/a.png", "https://example.com/a.png"), ext + "example.com/a.png", "",
		},
	} {
		if want := (backend.Picture{URL: c.url, Moving: c.moving, Width: 20, Height: 10}); c.got != want {
			t.Errorf("%s is %+v, want %+v", name, c.got, want)
		}
	}
}

func TestMovingFace(t *testing.T) {
	for url, want := range map[string]string{
		"https://cdn.discordapp.com/avatars/1/a_ff.png?size=128":                "https://cdn.discordapp.com/avatars/1/a_ff.gif?size=128",
		"https://cdn.discordapp.com/guilds/1/users/2/avatars/a_ff.png?size=128": "https://cdn.discordapp.com/guilds/1/users/2/avatars/a_ff.gif?size=128",
		"https://cdn.discordapp.com/avatars/1/ff.png?size=128":                  "https://cdn.discordapp.com/avatars/1/ff.png?size=128",
		"demo:sunset": "demo:sunset",
		"":            "",
	} {
		if got := backend.MovingFace(url); got != want {
			t.Errorf("%q moves at %q, want %q", url, got, want)
		}
	}
}

func TestSystemText(t *testing.T) {
	ann := discord.User{ID: 1, Username: "ann"}
	bob := discord.GuildUser{User: discord.User{ID: 2, Username: "bob"}}
	self := discord.GuildUser{User: ann}
	name := func(u discord.User) string { return u.Username }
	tests := []struct {
		msg  discord.Message
		want string
	}{
		{discord.Message{Type: discord.DefaultMessage, Content: "hi"}, ""},
		{discord.Message{Type: discord.InlinedReplyMessage, Content: "hi"}, ""},
		{discord.Message{Type: discord.RecipientAddMessage, Mentions: []discord.GuildUser{bob}}, "ann added bob to the group."},
		{discord.Message{Type: discord.RecipientRemoveMessage, Mentions: []discord.GuildUser{bob}}, "ann removed bob from the group."},
		{discord.Message{Type: discord.RecipientRemoveMessage, Mentions: []discord.GuildUser{self}}, "ann left the group."},
		{discord.Message{Type: discord.ChannelNameChangeMessage, Content: "plans"}, "ann changed the group name: plans"},
		{discord.Message{Type: discord.ChannelPinnedMessage}, "ann pinned a message to this channel."},
		{discord.Message{ID: 1169993382467219570, Type: discord.GuildMemberJoinMessage}, "Everyone welcome ann!"},
		{discord.Message{ID: 1170731578377375834, Type: discord.GuildMemberJoinMessage}, "ann joined the party."},
		{discord.Message{Type: discord.NitroBoostMessage}, "ann just boosted the server!"},
		{discord.Message{Type: discord.NitroTier2Message, Content: "3"}, "ann just boosted the server 3 times! Maple Lodge has achieved Level 2!"},
	}
	for _, tt := range tests {
		tt.msg.Author = ann
		if got := systemText("ann", "Maple Lodge", tt.msg, name); got != tt.want {
			t.Errorf("type %d: %q, want %q", tt.msg.Type, got, tt.want)
		}
	}
}

func TestSafetyNoticeEmbed(t *testing.T) {
	got := embed(discord.Embed{
		Type:  "safety_system_notification",
		Title: "Important message from Discord regarding your account",
		Fields: []discord.EmbedField{
			{Name: "client_version_message", Value: "To see the details, update the app."},
			{Name: "body", Value: "We removed this violation."},
			{Name: "header", Value: "We removed a violation from your account"},
			{Name: "theme", Value: "default"},
			{Name: "learn_more_link", Value: "https://support.discord.com/x"},
			{Name: "ctas", Value: "learn_more_link"},
			{Name: "timestamp", Value: "1798340942.436188"},
		},
	})
	if got.Title != "We removed a violation from your account" || got.Description != "We removed this violation." ||
		got.URL != "https://support.discord.com/x" || len(got.Fields) != 0 ||
		got.Notice != (backend.AccountNotice{Kind: backend.SystemNotice, Link: true}) || got.Time.Unix() != 1798340942 {
		t.Errorf("embed = %+v", got)
	}
}

func TestPictureOfDeleted(t *testing.T) {
	const id = 3 << 22
	if got, want := pictureOf(discord.User{ID: id, Discriminator: "0000"}), "https://cdn.discordapp.com/embed/avatars/3.png?size=128"; got != want {
		t.Errorf("the picture is %q, want %q", got, want)
	}
}
