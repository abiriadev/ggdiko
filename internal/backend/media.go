package backend

// Sticker is a picture sent as a message of its own.
type Sticker struct {
	ID   ID
	Name string
	// URL is its picture, or "" for one in a format that is not known.
	URL string
	// Lottie says that URL is a Lottie file, an animation in vectors, and
	// not a picture.
	Lottie bool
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
