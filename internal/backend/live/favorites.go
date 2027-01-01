package live

import (
	"cmp"
	"context"
	"path"
	"slices"
	"strings"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// Where the favorite GIFs are kept: in a part of the settings a field for
// each, with its address and what there is to know of it.
const (
	partGIFs   = 2
	gifEntry   = 1
	gifFormat  = 1 // gifImage or gifVideo
	gifSource  = 2
	gifWide    = 3
	gifHigh    = 4
	gifOrder   = 5
	gifImage   = 1
	entryKey   = 1
	entryValue = 2
)

// favoriteGIFs reads them out of their part, the last one first.
func favoriteGIFs(part []byte) []backend.GIF {
	fields, err := protoFields(part)
	if err != nil {
		return nil
	}
	type kept struct {
		gif   backend.GIF
		order uint64
	}
	var all []kept
	for _, f := range fields {
		if f.num != gifEntry {
			continue
		}
		link, v := string(protoPart(f.data, entryKey)), protoPart(f.data, entryValue)
		wide, _ := protoNumber(v, gifWide)
		high, _ := protoNumber(v, gifHigh)
		order, _ := protoNumber(v, gifOrder)
		title := strings.ReplaceAll(path.Base(link), "-", " ")
		all = append(all, kept{backend.GIF{Title: title, URL: link, Preview: keptPicture(string(protoPart(v, gifSource)), int(wide), int(high))}, order})
	}
	slices.SortStableFunc(all, func(a, b kept) int { return cmp.Compare(b.order, a.order) })
	out := make([]backend.GIF, len(all))
	for i, k := range all {
		out[i] = k.gif
	}
	return out
}

// keptPicture is the picture of a favorite. Discord's own client keeps some
// as videos, which are not shown here: Tenor has the same as a GIF.
func keptPicture(src string, width, height int) backend.Picture {
	if strings.HasPrefix(src, "//") {
		src = "https:" + src
	}
	if at := strings.Index(src, "media.tenor.com/"); at >= 0 {
		id, name, _ := strings.Cut(src[at+len("media.tenor.com/"):], "/")
		if short, ok := strings.CutSuffix(id, "AAAPo"); ok {
			src = "https://media.tenor.com/" + short + "AAAAd/" + strings.TrimSuffix(name, path.Ext(name)) + ".gif"
		}
	}
	return backend.Picture{URL: src, Width: width, Height: height}
}

// keepGIF is the part with a GIF among the favorites, or without it.
func keepGIF(part []byte, g backend.GIF, keep bool) ([]byte, error) {
	fields, err := protoFields(part)
	if err != nil {
		return nil, err
	}
	var out, rest []byte
	last := uint64(0)
	for _, f := range fields {
		if f.num != gifEntry {
			rest = append(rest, f.wire...)
			continue
		}
		if string(protoPart(f.data, entryKey)) == g.URL {
			continue
		}
		order, _ := protoNumber(protoPart(f.data, entryValue), gifOrder)
		last = max(last, order)
		out = append(out, f.wire...)
	}
	if keep {
		src := cmp.Or(g.Preview.Moving, g.Preview.URL)
		v := slices.Concat(numberField(gifFormat, gifImage), dataField(gifSource, []byte(src)),
			numberField(gifWide, uint64(g.Preview.Width)), numberField(gifHigh, uint64(g.Preview.Height)), numberField(gifOrder, last+1))
		out = append(out, dataField(gifEntry, slices.Concat(dataField(entryKey, []byte(g.URL)), dataField(entryValue, v)))...)
	}
	return append(out, rest...), nil
}

func (s *Session) FavoriteGIFs(ctx context.Context) ([]backend.GIF, error) {
	settings, err := s.protoSettings(ctx, protoFrecency)
	if err != nil {
		return nil, err
	}
	return favoriteGIFs(protoPart(settings, partGIFs)), nil
}

func (s *Session) KeepGIF(ctx context.Context, g backend.GIF, keep bool) error {
	return s.changeProto(ctx, protoFrecency, map[int]func([]byte) ([]byte, error){
		partGIFs: func(part []byte) ([]byte, error) { return keepGIF(part, g, keep) },
	})
}
