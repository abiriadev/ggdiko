package app

import (
	"image/color"
	"net/url"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/icons/lucide"
	"github.com/ironpark/ggui/platform"
	"github.com/ironpark/ggui/ui"
	"github.com/ironpark/ggui/ui/theme"
	"github.com/ironpark/ggui/widget"

	"github.com/abiriadev/ggdiko/internal/backend"
)

// connectionArt names Discord's own picture of each service an account
// can show on its profile, by the service's name in Discord's answers. A
// service not here gets a link's mark.
var connectionArt = map[string]string{
	"domain":    "8d54a5919eb645f9",
	"github":    "1cc92a6d139af44d",
	"spotify":   "40518c6ced9fed93",
	"youtube":   "c569f6e10f1fa390",
	"steam":     "b68f2f4df4af9085",
	"twitch":    "45900de231038a6d",
	"twitter":   "90d18081c2eb2ea3",
	"reddit":    "afc3f4fa75178004",
	"xbox":      "8cea2073e188eabe",
	"epicgames": "e87d94bf0041b63e",
	"skype":     "4f2cb7753e5d5e61",
	"instagram": "ea0692691904fca9",
	"roblox":    "268c81933d752854",
}

// connectionArtBase is where the pictures are; the tests draw their own.
var connectionArtBase = "https://discord.com/assets/"

// connectionNames are the services as Discord writes them.
var connectionNames = map[string]string{
	"domain": "Domain", "github": "GitHub", "spotify": "Spotify", "youtube": "YouTube", "steam": "Steam",
	"twitch": "Twitch", "twitter": "X", "reddit": "Reddit", "xbox": "Xbox", "epicgames": "Epic Games",
	"skype": "Skype", "instagram": "Instagram", "roblox": "Roblox", "battlenet": "Battle.net",
	"riotgames": "Riot Games", "leagueoflegends": "League of Legends", "playstation": "PlayStation",
	"paypal": "PayPal", "tiktok": "TikTok", "facebook": "Facebook", "ebay": "eBay",
	"crunchyroll": "Crunchyroll", "bluesky": "Bluesky", "mastodon": "Mastodon", "bungie": "Bungie",
	"amazon-music": "Amazon Music",
}

// connectionURL is where a connection leads, or "" for a service whose
// accounts have no page, as Discord links them.
func connectionURL(c backend.Connection) string {
	name, id := url.PathEscape(c.Name), url.PathEscape(c.ID)
	switch c.Kind {
	case "domain":
		return "https://" + c.Name + "/"
	case "github":
		return "https://github.com/" + name
	case "spotify":
		return "https://open.spotify.com/user/" + id
	case "youtube":
		return "https://www.youtube.com/channel/" + id
	case "steam":
		return "https://steamcommunity.com/profiles/" + id
	case "twitch":
		return "https://www.twitch.tv/" + name
	case "twitter":
		return "https://x.com/" + name
	case "reddit":
		return "https://www.reddit.com/u/" + name
	case "instagram":
		return "https://www.instagram.com/" + name
	case "roblox":
		return "https://roblox.com/users/" + id + "/profile"
	case "tiktok":
		return "https://www.tiktok.com/@" + name
	case "facebook":
		return "https://www.facebook.com/" + id
	case "ebay":
		return "https://www.ebay.com/usr/" + name
	case "bluesky":
		return "https://bsky.app/profile/" + name
	}
	return ""
}

// connectionMark is the picture of its service.
func connectionMark(c backend.Connection, size float64) ggui.Widget {
	if art, ok := connectionArt[c.Kind]; ok {
		return widget.AsyncImage(connectionArtBase+art+".png").Loader(loadImage).Size(size, size).Fit(ggui.FitContain).Alt("")
	}
	return lucide.Link.Icon().Size(16).Color(color.NRGBA{0x31, 0x33, 0x38, 0xff})
}

// connectionRows are a profile's accounts elsewhere, as Discord lists
// them: the service's picture in a white box of 24, the account's name,
// and an arrow after one that leads somewhere.
func connectionRows(cs []backend.Connection) ggui.Widget {
	rows := make([]ggui.Widget, len(cs))
	for i, c := range cs {
		mark := connectionMark(c, 18)
		service := connectionNames[c.Kind]
		if service == "" {
			service = c.Kind
		}
		box := widget.Box(widget.Center(mark)).Size(24, 24).Radius(8).Fill(color.White).Border(1, theme.Border)
		name := widget.Text(c.Name).Size(14).LineHeight(18.0 / 14).Weight(ggui.WeightRegular).NoWrap().Ellipsis()
		link := connectionURL(c)
		if link == "" {
			rows[i] = ui.Tooltip(widget.Row(box, widget.Flexible(name)).Gap(8).Align(widget.AlignCenter), service)
			continue
		}
		rows[i] = ui.Tooltip(ui.ButtonWith(widget.Row(
			box,
			widget.Flexible(name),
			widget.Padding(lucide.ArrowUpRight.Icon().Size(16), 0, 0, 0, -6),
		).Gap(8).Align(widget.AlignCenter), func(ggui.UI) { _ = platform.OpenURL(link) }).
			Variant(tabShown).Start().Pad(0).Radius(4).Name(service+", "+c.Name), "Open in Browser")
	}
	return widget.Column(rows...).Gap(16).Align(widget.AlignStart)
}
