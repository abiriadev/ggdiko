package live

import (
	"context"
	"net/url"

	"github.com/diamondburned/arikawa/v3/api"
	"github.com/diamondburned/arikawa/v3/discord"
	"github.com/diamondburned/arikawa/v3/utils/httputil"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// stickerGIF is a format arikawa has no name for.
const stickerGIF discord.StickerFormatType = 4

func sticker(id discord.StickerID, name string, format discord.StickerFormatType) backend.Sticker {
	out := backend.Sticker{ID: backend.ID(id), Name: name}
	const pictures = "https://media.discordapp.net/stickers/"
	switch format {
	case discord.StickerFormatPNG, discord.StickerFormatAPNG:
		out.URL = pictures + id.String() + ".png?size=320"
	case stickerGIF:
		out.URL = pictures + id.String() + ".gif"
	case discord.StickerFormatLottie:
		out.URL, out.Lottie = pictures+id.String()+".json", true
	}
	return out
}

func (s *Session) Stickers(ctx context.Context, guild backend.ID) ([]backend.Sticker, error) {
	if guild == backend.Home {
		return nil, nil
	}
	var list []struct {
		discord.StickerItem
		Available *bool `json:"available"`
	}
	if err := s.state.Client.WithContext(ctx).RequestJSON(&list, "GET", api.EndpointGuilds+guild.String()+"/stickers"); err != nil {
		return nil, err
	}
	out := make([]backend.Sticker, 0, len(list))
	for _, st := range list {
		// One is not available after the server lost its boosts.
		if st.Available == nil || *st.Available {
			out = append(out, sticker(st.ID, st.Name, st.FormatType))
		}
	}
	return out, nil
}

func (s *Session) Premium() bool { return s.premium }

func (s *Session) StickerSets() []backend.StickerSet {
	guilds, err := s.state.Cabinet.Guilds()
	if err != nil {
		return nil
	}
	var out []backend.StickerSet
	for _, g := range guilds {
		set := backend.StickerSet{Guild: backend.ID(g.ID), Name: g.Name}
		for _, st := range g.Stickers {
			// One is not available after the server lost its boosts.
			if st.Available {
				set.Stickers = append(set.Stickers, sticker(st.ID, st.Name, st.FormatType))
			}
		}
		if len(set.Stickers) > 0 {
			out = append(out, set)
		}
	}
	return out
}

func (s *Session) GIFs(ctx context.Context, query string) ([]backend.GIF, error) {
	params := url.Values{"locale": {"en-US"}, "media_format": {"gif"}}
	path := "gifs/trending-gifs"
	if query != "" {
		path = "gifs/search"
		params.Set("q", query)
	}
	var list []struct {
		Title   string `json:"title"`
		URL     string `json:"url"`
		Preview string `json:"preview"`
		Width   int    `json:"width"`
		Height  int    `json:"height"`
	}
	if err := s.state.Client.WithContext(ctx).RequestJSON(&list, "GET", api.Endpoint+path, httputil.WithSchema(nil, params)); err != nil {
		return nil, err
	}
	out := make([]backend.GIF, len(list))
	for i, g := range list {
		out[i] = backend.GIF{Title: g.Title, URL: g.URL, Preview: backend.Picture{URL: g.Preview, Width: g.Width, Height: g.Height}}
	}
	return out, nil
}

// sendSticker sends a message with a sticker, which arikawa's own request
// has no place for.
func (s *Session) sendSticker(ctx context.Context, channel backend.ID, out backend.Outgoing) (*discord.Message, error) {
	body := map[string]any{"content": out.Content, "nonce": out.Nonce, "sticker_ids": []string{out.Sticker.String()}}
	if out.ReplyTo.Valid() {
		body["message_reference"] = map[string]any{"message_id": out.ReplyTo.String()}
	}
	var msg discord.Message
	err := s.state.Client.WithContext(ctx).RequestJSON(&msg, "POST", api.EndpointChannels+channel.String()+"/messages", httputil.WithJSONBody(body))
	return &msg, err
}

func stickers(items []discord.StickerItem) []backend.Sticker {
	var out []backend.Sticker
	for _, it := range items {
		out = append(out, sticker(it.ID, it.Name, it.FormatType))
	}
	return out
}
