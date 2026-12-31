<div align="center">

# ggdiko

**A native Discord client written in Go, built on [ggui](https://github.com/ironpark/ggui).**

No Electron, no web view, no cgo: one binary that draws its own window.

[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)
![Go](https://img.shields.io/badge/go-1.27-00ADD8.svg)
![Status](https://img.shields.io/badge/status-prototype-orange.svg)

<img src="docs/screenshot.png" alt="ggdiko showing a server with its banner, threads under a channel, colored code, a thread notice and the member list with statuses" width="900">

<sub>The demo mode (`go run . -demo`), drawn by the client itself.</sub>

</div>

## What works

- **Servers and channels**: the server list in your order, categories that fold, unread marks and mention badges,
  the server's banner behind its name, and threads hung under their channel.
- **Direct messages** and group DMs.
- **Messages**: history, live updates, replies, edits, deletes, pins.
- **Formatting**: bold, italics, spoilers, quotes, lists, headings, mentions, timestamps, and code blocks colored
  by their language with [ggcode](https://github.com/ggstaxx/ggcode).
- **Attachments and embeds**: inline pictures, file cards, link previews.
- **Sending**: text, file uploads, pasted pictures and copied files, mention and emoji completion.
- **Reactions, stickers and GIFs**, each with a picker, including the server's own emoji and stickers. GIFs, animated emoji and every kind of sticker play, the Lottie ones drawn by [gglottie](https://github.com/ggstaxx/gglottie).
- **Threads and forums**: browse, open, start, join and leave.
- **Search** with filters, and jumping to a message.
- **Voice channels and calls**: join a voice channel or call a friend, with noise reduction, mute and deafen, and
  who is speaking. A voice channel has a page of its own, with its text chat beside those in it. The sound is
  encrypted from end to end (DAVE), and played and recorded by [ggau](https://github.com/ggstaxx/ggau).
- **Screen sharing**: share a screen or a window, and watch the ones others share, encrypted from end to end as
  well. Capture and H.264 are [ggvd](https://github.com/ggstaxx/ggvd)'s: the GPU through VA-API or VideoToolbox,
  or else OpenH264.
- **Invites**: make a link to a server, with the expiry and number of uses you choose.
- **Server management**: channels, roles and their order, permissions, invites, nicknames, the icon, emoji,
  time-outs, kicks and bans, and the audit log.
- **Bots**: slash commands with completion, buttons, menus and forms.
- **People**: profiles and the small card of an account, friends and requests, blocking, the member list with
  statuses, server tags and nameplates, typing indicators.
- **Yours to arrange**: server folders, muting, status, and the look: Discord's Light, Ash, Dark and Onyx themes, density, compact messages, font size, 12 or 24 hour time.
- **Notifications** on the desktop, by your settings on Discord; a click opens the channel.
- **Several accounts**, with a menu to switch between them.

Not there yet: cameras, the sound of a shared screen, and signing in with email and password. The client is a prototype; expect rough edges.

## Try it

You need [Nix](https://nixos.org/) with flakes; the dev shell brings Go and the `ggui` command.

```sh
git clone https://github.com/abiriadev/ggdiko
cd ggdiko
nix develop

# Look around without an account: made-up servers held in memory.
go run . -demo

# The real thing, rebuilt and restarted as you edit.
ggui dev
```

`ggui build` bundles the app for your platform.

### Signing in

For now ggdiko signs in with a token: paste yours on the login screen and it is kept in the system
keychain. Signing out forgets it. Up to five accounts are kept to switch between.

## A word of caution

ggdiko is not affiliated with Discord, and we cannot guarantee that using it complies with Discord's
Terms of Service. Use it at your own risk.

## How it is built

- [ggui](https://github.com/ironpark/ggui) draws the interface and runs the window.
- [arikawa](https://github.com/diamondburned/arikawa) and [ningen](https://github.com/diamondburned/ningen)
  speak Discord's protocol.
- [tls-client](https://github.com/bogdanfinn/tls-client) makes connections that look like a browser's.

The interface talks to an interface of its own (`internal/backend`), with two implementations: `live`
for Discord, and `fake`, an in-memory one that the tests and the demo mode run on.

```sh
go test ./...        # in `nix develop .#headless` on a machine with no display
staticcheck ./...
```

## License

[MIT](LICENSE)
