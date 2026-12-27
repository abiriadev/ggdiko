package app

import (
	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/ui/theme"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// Mount is the whole client as one widget: it makes the model, starts it
// and shows Root under the client's theme. setup, if not nil, sees the
// model before it starts.
func Mount(connect backend.Connector, tokens TokenStore, setup func(*Model)) ggui.Widget {
	return ggui.Component(func(b ggui.Build) ggui.Widget {
		m := NewModel(b.Port(), connect, tokens)
		b.OnCleanup(m.Close)
		if setup != nil {
			setup(m)
		}
		ggui.RunAction(m.Start)
		return theme.ProvideStatic(Theme(), Root(m))
	})
}
