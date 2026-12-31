package backend

import "time"

// DoingKind is the kind of thing an account is doing.
type DoingKind int

const (
	DoingNothing DoingKind = iota
	DoingPlay
	DoingListen
	DoingWatch // or stream
)

// Doing is what an account is doing, in the parts a line of a list shows:
// the first of what it plays, hears or watches, and what it says itself.
type Doing struct {
	Kind DoingKind
	// Name is what it plays, or whom it hears, and Hint the same as a
	// sentence. More counts what it does besides.
	Name, Hint string
	More       int
	// Emoji and Says are the account's own words about itself.
	Emoji Emoji
	Says  string
}

// Activity is one thing an account does, or did, with all a card of it on
// a profile says.
type Activity struct {
	Kind DoingKind
	// Head is what the card is headed with: "Playing", "Listening to
	// Spotify".
	Head string
	// Name is the game, or the song, and Details and State what is said
	// under it.
	Name, Details, State string
	// Picture is the address of the large picture, and Small of the little
	// one on it. An activity without one has that of the game App.
	Picture, Small string
	App            ID
	// Since is when it began, and Until when it ends or ended; either may
	// be zero.
	Since, Until time.Time
	// Link is where what is heard can be played, if anywhere.
	Link string
}
