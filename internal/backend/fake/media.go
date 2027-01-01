package fake

import (
	"context"
	"slices"
	"strings"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// SetStickers gives a guild its stickers.
func (s *Session) SetStickers(guild backend.ID, stickers ...backend.Sticker) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stickers == nil {
		s.stickers = map[backend.ID][]backend.Sticker{}
	}
	s.stickers[guild] = stickers
}

// SetPremium gives the account Nitro, or takes it away.
func (s *Session) SetPremium(on bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.premium = on
}

func (s *Session) Premium() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.premium
}

func (s *Session) StickerSets() []backend.StickerSet {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []backend.StickerSet
	for _, g := range s.guilds {
		if list := s.stickers[g.ID]; len(list) > 0 {
			out = append(out, backend.StickerSet{Guild: g.ID, Name: g.Name, Stickers: slices.Clone(list)})
		}
	}
	return out
}

func (s *Session) Stickers(ctx context.Context, guild backend.ID) ([]backend.Sticker, error) {
	if err := s.wait(ctx); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.stickers[guild]), s.SendErr
}

// gifs are what every search for a GIF looks through.
var gifs = []backend.GIF{
	{Title: "Tea time", URL: "https://example.com/tea", Preview: backend.Picture{URL: "demo:moving-sunset", Width: 320, Height: 240}},
	{Title: "Waves", URL: "https://example.com/waves", Preview: backend.Picture{URL: "demo:moving-ocean", Width: 320, Height: 240}},
	{Title: "Falling leaves", URL: "https://example.com/leaves", Preview: backend.Picture{URL: "demo:moving-forest", Width: 320, Height: 240}},
}

func (s *Session) GIFCategories(ctx context.Context) ([]backend.GIFCategory, error) {
	if err := s.wait(ctx); err != nil {
		return nil, err
	}
	return []backend.GIFCategory{{Preview: gifs[2].Preview.URL}, {Name: "tea", Preview: gifs[0].Preview.URL}, {Name: "waves", Preview: gifs[1].Preview.URL}}, nil
}

func (s *Session) GIFs(ctx context.Context, query string) ([]backend.GIF, error) {
	if err := s.wait(ctx); err != nil {
		return nil, err
	}
	var out []backend.GIF
	for _, g := range gifs {
		if strings.Contains(strings.ToLower(g.Title), strings.ToLower(query)) {
			out = append(out, g)
		}
	}
	return out, nil
}

// attach puts in a message what is sent beside its text: its sticker, or
// the picture its text is the address of.
func (s *Session) attach(m *backend.Message, sticker backend.ID) {
	for _, list := range s.stickers {
		for _, st := range list {
			if st.ID == sticker {
				m.Stickers = []backend.Sticker{st}
				return
			}
		}
	}
	for _, g := range gifs {
		if g.URL == m.Content {
			picture := g.Preview
			picture.Moving = picture.URL
			picture.URL = strings.Replace(picture.URL, "moving-", "", 1)
			m.Embeds = []backend.Embed{{URL: g.URL, Image: picture, Video: true}}
		}
	}
}

func (s *Session) FavoriteGIFs(ctx context.Context) ([]backend.GIF, error) {
	if err := s.wait(ctx); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.favorites), nil
}

func (s *Session) KeepGIF(ctx context.Context, g backend.GIF, keep bool) error {
	if err := s.wait(ctx); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.SendErr != nil {
		return s.SendErr
	}
	s.favorites = slices.DeleteFunc(slices.Clone(s.favorites), func(o backend.GIF) bool { return o.URL == g.URL })
	if keep {
		s.favorites = slices.Insert(s.favorites, 0, g)
	}
	return nil
}
