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
}

// Trait is a word a server says of itself, with an emoji of Unicode before
// it, if any.
type Trait struct{ Emoji, Label string }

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
// Search those that fit the words. Offset skips the first ones.
type DiscoverQuery struct {
	Category DiscoverCategory
	Search   string
	Offset   int
}

// DiscoverPage is how many servers Discover answers with at once.
const DiscoverPage = 24
