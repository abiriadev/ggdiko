package app

import (
	"math/rand/v2"
	"strings"
)

// emptyWords is what stands under a tab of a profile with nothing in it.
type emptyWords struct{ activity, friends, servers string }

// someWords picks one of the lines Discord has for each, as it does, anew
// for each profile opened. name is whose it is.
func someWords(name string) *emptyWords {
	pick := func(of []string) string { return of[rand.IntN(len(of))] }
	return &emptyWords{strings.Replace(pick(noActivity), "{name}", name, 1), pick(noFriends), pick(noServers)}
}

var (
	noActivity = []string{
		"Looks like this profile is still a work in progress - send them a message to say hi!",
		"Profile under construction \U0001f6a7 - ask them about their plans for decorating",
		"{name} keeps their profile simple - ask what they're into",
		"Still waiting to see what they'll share next - why not break the ice?",
		"No activity shared yet - drop them a friendly hello to start chatting",
		"Gaming console offline - they must be achievement hunting in secret",
		"Their gaming console isn't linked \U0001f3af ask them what their gaming setup looks like",
		"They must be touching grass...ask them what that's like",
		"They're shy \U0001f449 \U0001f448...say hey to break the ice",
		"So mysterious! ask them to tell you a secret",
		"They're going for that minimalist aesthetic \u2728 ask them for tips",
	}
	noFriends = []string{
		"No mutual friends yet - perfect time to make a new connection",
		"Join the same servers to meet more mutual friends \U0001f91d",
		"Your friend networks are like separate galaxies - time for them to collide!",
		"Friendship multiverse detected - time for a crossover episode! \U0001f3ac",
		"Your friends haven't met their friends yet - time for a legendary crossover! \u26a1\ufe0f",
	}
	noServers = []string{
		"Time to impress them with your taste...drop an invite link to your favorite server",
		"No shared server = no shared emoji options...time to create a server for all your favorite memes together",
		"Join the same servers to unlock shared emotes and more VC channels to hang in",
		"Ask them to invite you to their favorite server so you can bond",
		"Shared server inventory: empty but full of potential \u2728",
	}
)
