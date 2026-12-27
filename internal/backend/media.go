package backend

// Sticker is a picture sent as a message of its own.
type Sticker struct {
	ID   ID
	Name string
	// URL is its picture, or "" for one in a format that is not drawn.
	URL string
}

// GIF is one of the moving pictures a search for them finds. It is sent as
// a message of its URL, which Discord shows as the picture.
type GIF struct {
	Title   string
	URL     string
	Preview Picture
}
