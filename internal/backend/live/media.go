package live

import (
	"context"
	"net/url"

	"github.com/diamondburned/arikawa/v3/api"
	"github.com/diamondburned/arikawa/v3/discord"
	"github.com/diamondburned/arikawa/v3/gateway"
	"github.com/diamondburned/arikawa/v3/utils/httputil"
	"github.com/diamondburned/arikawa/v3/utils/ws"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// stickerGIF is a format arikawa has no name for.
const stickerGIF discord.StickerFormatType = 4

func sticker(id discord.StickerID, name string, format discord.StickerFormatType) backend.Sticker {
	out := backend.Sticker{ID: backend.ID(id), Name: name}
	const pictures = "https://media.discordapp.net/stickers/"
	switch format {
	case discord.StickerFormatPNG:
		out.URL = pictures + id.String() + ".webp?size=320&quality=lossless"
	case discord.StickerFormatAPNG:
		out.URL = pictures + id.String() + ".png?size=320"
		out.Still = out.URL + "&passthrough=false"
	case stickerGIF:
		out.URL = pictures + id.String() + ".gif?size=320"
		out.Still = pictures + id.String() + ".webp?size=320&quality=lossless"
	case discord.StickerFormatLottie:
		out.URL, out.Lottie = pictures+id.String()+".json", true
	}
	return out
}

// stickersEvent carries a server's stickers after they were changed.
// arikawa does not know it.
type stickersEvent struct {
	GuildID  discord.GuildID   `json:"guild_id"`
	Stickers []discord.Sticker `json:"stickers"`
}

func (*stickersEvent) Op() ws.OpCode           { return 0 }
func (*stickersEvent) EventType() ws.EventType { return "GUILD_STICKERS_UPDATE" }

func init() {
	gateway.OpUnmarshalers.Add(func() ws.Event { return new(stickersEvent) })
}

// noteStickers keeps a server's stickers as they are now.
func (s *Session) noteStickers(ev *stickersEvent) {
	g, err := s.state.Cabinet.Guild(ev.GuildID)
	if err != nil {
		return
	}
	now := *g
	now.Stickers = ev.Stickers
	if err := s.state.Cabinet.GuildSet(&now, true); err == nil {
		s.emit(backend.GuildsChanged{})
	}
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

func (s *Session) GIFCategories(ctx context.Context) ([]backend.GIFCategory, error) {
	var got struct {
		Categories []struct {
			Name string `json:"name"`
			Src  string `json:"src"`
		} `json:"categories"`
		GIFs []struct {
			Src string `json:"src"`
		} `json:"gifs"`
	}
	params := url.Values{"locale": {"en-US"}, "media_format": {"gif"}}
	if err := s.state.Client.WithContext(ctx).RequestJSON(&got, "GET", api.Endpoint+"gifs/trending", httputil.WithSchema(nil, params)); err != nil {
		return nil, err
	}
	out := []backend.GIFCategory{{}}
	if len(got.GIFs) > 0 {
		out[0].Preview = got.GIFs[0].Src
	}
	for _, c := range got.Categories {
		if c.Name != "" {
			out = append(out, backend.GIFCategory{Name: c.Name, Preview: c.Src})
		}
	}
	return out, nil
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
	if out.Quiet {
		body["allowed_mentions"] = map[string]any{"parse": []string{"users", "roles", "everyone"}, "replied_user": false}
	}
	var msg discord.Message
	err := s.state.Client.WithContext(ctx).RequestJSON(&msg, "POST", api.EndpointChannels+channel.String()+"/messages", httputil.WithJSONBody(body))
	return &msg, err
}

// waves are Discord's own stickers for greeting someone who joined.
var waves = [...]backend.Sticker{
	sticker(749054660769218631, "Wave", discord.StickerFormatLottie),
	sticker(751606379340365864, "Wave", discord.StickerFormatLottie),
	sticker(754108890559283200, "Wave", discord.StickerFormatLottie),
	sticker(781291131828699156, "Wave", discord.StickerFormatAPNG),
	sticker(816087792291282944, "Sup", discord.StickerFormatLottie),
	sticker(819128604311027752, "Scream", discord.StickerFormatLottie),
}

// greetingSticker is the one of waves that Discord offers an account under
// a notice: always the same for the two.
func greetingSticker(self discord.UserID, notice discord.MessageID) backend.Sticker {
	return waves[(self.Time().UnixMilli()+notice.Time().UnixMilli())%int64(len(waves))]
}

func stickers(items []discord.StickerItem) []backend.Sticker {
	var out []backend.Sticker
	for _, it := range items {
		out = append(out, sticker(it.ID, it.Name, it.FormatType))
	}
	return out
}
