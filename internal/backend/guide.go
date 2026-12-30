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
}

// PromptOption is an answer to a prompt.
type PromptOption struct {
	ID                 ID
	Title, Description string
	Emoji              Emoji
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
}

// GuideResource is a channel worth reading.
type GuideResource struct {
	ChannelID          ID
	Title, Description string
}
