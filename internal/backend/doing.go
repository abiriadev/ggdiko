package backend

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
