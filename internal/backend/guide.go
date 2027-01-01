package backend

import "slices"

// Onboarding is what a server asks those who join it, to give them
// channels and roles: Discord's "Channels & Roles".
type Onboarding struct {
	Prompts []Prompt
	// Chosen are the options the account picked, by their IDs.
	Chosen []ID
}

// Prompt is one question of a server's onboarding.
type Prompt struct {
	ID    ID
	Title string
	// Single is true where one option only may be picked, and Required
	// where one must be.
	Single, Required bool
	Options          []PromptOption
	// Joining is true where it is asked as one joins, and Kind is how
	// Discord draws it. Both are only for a server's settings.
	Joining bool
	Kind    int
}

// PromptOption is an answer to a prompt.
type PromptOption struct {
	ID                 ID
	Title, Description string
	Emoji              Emoji
	// Channels and Roles are what it gives, which only a server's
	// settings tell.
	Channels, Roles []ID
}

// Newcomers is how a community greets those new to it: the channels they
// all get, the questions that give them more, and the guide.
type Newcomers struct {
	Enabled bool
	// Mode is which channels Discord counts before it lets the server turn
	// the questions on.
	Mode     int
	Channels []ID
	Prompts  []Prompt
	// Guided is whether the guide is on.
	Guided bool
	Guide  Guide
}

// Pick is what is chosen once an option of a prompt is turned on or off:
// one of a prompt that takes one only takes the place of the other.
func (o Onboarding) Pick(prompt Prompt, option ID) []ID {
	chosen := slices.Clone(o.Chosen)
	if i := slices.Index(chosen, option); i >= 0 {
		return slices.Delete(chosen, i, i+1)
	}
	if prompt.Single {
		chosen = slices.DeleteFunc(chosen, func(id ID) bool {
			return slices.ContainsFunc(prompt.Options, func(p PromptOption) bool { return p.ID == id })
		})
	}
	return append(chosen, option)
}

// Guide is a server's guide for those new to it: a welcome, things to
// do first, and channels worth reading.
type Guide struct {
	Welcome string
	// WelcomeBy wrote the welcome, if Discord says who.
	WelcomeBy User
	Actions   []GuideAction
	Resources []GuideResource
}

// GuideAction is a thing to do first: it leads to a channel.
type GuideAction struct {
	ChannelID          ID
	Title, Description string
	Emoji              Emoji
	// Done is true once the account did it.
	Done bool
	// Talk is true where it is done by writing in the channel, and not by
	// a look at it. Icon is the picture it has.
	Talk bool
	Icon string
}

// GuideResource is a channel worth reading.
type GuideResource struct {
	ChannelID          ID
	Title, Description string
	Icon               string
}
