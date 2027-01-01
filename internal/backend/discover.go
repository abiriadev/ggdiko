package backend

// Discovered is a server Discord's Discover lists: one open to all.
type Discovered struct {
	ID                 ID
	Name, Description  string
	IconURL, BannerURL string
	// Online and Members are how many are there now and in all, as far
	// as Discord counts them.
	Online, Members int
	// Verified and Partnered are the marks Discord gives a server.
	Verified, Partnered bool
	// Discoverable is whether Discover lists it.
	Discoverable bool
	// Tag is the server's tag, if it has one, and TagBadge the address of
	// the tag's little picture.
	Tag, TagBadge string
	// Traits are the few words the server says of itself, at most five.
	Traits []Trait
	// Color is the one its card is dressed in where it has no banner, or
	// 0. Private is whether those outside see nothing of the card.
	Color   uint32
	Private bool
}

// GuildProfile is what those who run a server say of it on its card.
type GuildProfile struct {
	Name, Description string
	Color             uint32
	Private           bool
	Traits            []Trait
	// Icon is a picture to put in the place of the server's own, once
	// NewIcon is set: none takes it away.
	Icon    []byte
	NewIcon bool
}

// MaxTraits is how many words a server may say of itself.
const MaxTraits = 5

// Trait is a word a server says of itself, with an emoji before it, if any:
// one of Unicode, by itself or by the name Discord has for it, or one of a
// server's own by its ID.
type Trait struct {
	Emoji, Label string
	EmojiID      ID
}

// DiscoverCategory is one of the kinds Discover sorts servers into: its
// number at Discord, zero for all of them.
type DiscoverCategory int

const (
	DiscoverHome          DiscoverCategory = 0
	DiscoverGaming        DiscoverCategory = 1
	DiscoverMusic         DiscoverCategory = 2
	DiscoverEntertainment DiscoverCategory = 3
	DiscoverScience       DiscoverCategory = 5
	DiscoverEducation     DiscoverCategory = 6
)

// DiscoverQuery asks Discover for servers: those of a category, or with
// Search those that fit the words, of a category too if it is not zero.
// Language is the code of the one they speak, for a search. Offset skips the
// first ones.
type DiscoverQuery struct {
	Category DiscoverCategory
	Search   string
	Language string
	Offset   int
}

// DiscoverFound is a part of what Discover lists.
type DiscoverFound struct {
	Servers []Discovered
	// Total is how many there are in all, as far as Discord tells.
	Total int
	// Kinds are the categories of what a search found, the largest first.
	// They come with its first part.
	Kinds []DiscoverKind
}

// DiscoverKind is a category with how many of what was found are in it.
// Zero is all of them.
type DiscoverKind struct {
	Category DiscoverCategory
	Name     string
	Count    int
}

// DiscoverFeatured is how many servers a page of Discover shows, and
// DiscoverPage how many a search answers with at once.
const (
	DiscoverFeatured = 30
	DiscoverPage     = 12
)
