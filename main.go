// Command ggdiko is a Discord client built on ggui. Run it with ggui dev,
// which rebuilds and restarts it as you edit, and bundle it with ggui
// build.
package main

import (
	"context"
	"flag"
	"log"
	"time"

	"github.com/ironpark/ggui"
	_ "github.com/ironpark/ggui/inspect/panel" // the inspector; empty unless built with ggui_inspector, as ggui dev does

	"github.com/abiriadev/ggdiko/internal/app"
	"github.com/abiriadev/ggdiko/internal/backend"
	"github.com/abiriadev/ggdiko/internal/backend/fake"
	"github.com/abiriadev/ggdiko/internal/backend/live"
)

// appID names the app to the system: its window class, its keychain
// entries, its single instance.
const appID = "com.github.abiriadev.ggdiko"

func main() {
	demo := flag.Bool("demo", false, "show made-up servers held in memory instead of signing in to Discord: any token is taken, and nothing is kept")
	flag.Parse()

	connect := live.Connect
	if *demo {
		connect = fake.Connector(fake.Demo(time.Now()), "")
		connect = anyToken(connect)
	}

	a := ggui.NewApp(ggui.AppConfig{
		ID:        appID,
		Title:     "ggdiko",
		Width:     1100,
		Height:    720,
		MinWidth:  640,
		MinHeight: 400,
		Resizable: true,
		// F1 toggles the widget inspector in a ggui dev build.
		Inspector: "f1",
	}, func(ggui.Build) ggui.Widget {
		if *demo {
			// Neither the user's accounts nor their settings are the
			// demo's to read or change.
			return app.Mount(connect, app.DemoTokens(), "", nil)
		}
		return app.Mount(connect, ggui.CurrentAppKeychain(), app.PrefsPath(), nil)
	})
	if err := a.Run(); err != nil {
		log.Fatal(err)
	}
}

// anyToken makes a connector take whatever is typed as the token.
func anyToken(c backend.Connector) backend.Connector {
	return func(ctx context.Context, _ string) (backend.Session, error) { return c(ctx, "") }
}
