package backend

import (
	"strconv"
	"strings"
)

// Sticker is a picture sent as a message of its own.
type Sticker struct {
	ID   ID
	Name string
	// URL is its picture, or "" for one in a format that is not known.
	URL string
	// Still is the picture of one that moves held still, or "" for one that
	// has no such picture or does not move.
	Still string
	// Lottie says that URL is a Lottie file, an animation in vectors, and
	// not a picture.
	Lottie bool
}

// StickerHome is where a sticker is from: a pack of Discord's own, or a
// server that lets anyone in, with its stickers. It is empty if that is not
// to be known.
type StickerHome struct {
	Pack   string
	Place  Discovered
	Others []Sticker
}

// stickerFull is the size stickers are made at, and asked for at when no
// other is wanted.
const stickerFull = 320

// stickerSizes are the sizes Discord makes of a sticker's picture, of those
// the client has a use for.
var stickerSizes = []int{56, 96, 160, 240, stickerFull}

// StickerAt is the address of a sticker's picture at a size of so many
// pixels, or the next larger one there is. Another address is left as it is.
func StickerAt(url string, pixels int) string {
	for _, size := range stickerSizes {
		if size >= pixels {
			return strings.Replace(url, "size=320", "size="+strconv.Itoa(size), 1)
		}
	}
	return url
}

// StickerSet is the stickers of a server.
type StickerSet struct {
	Guild    ID
	Name     string
	Stickers []Sticker
}

// GIF is one of the moving pictures a search for them finds. It is sent as
// a message of its URL, which Discord shows as the picture.
type GIF struct {
	Title   string
	URL     string
	Preview Picture
}

// GIFCategory is a search for GIFs that is offered, with one it finds.
type GIFCategory struct {
	Name    string
	Preview string // the address of the picture
}
