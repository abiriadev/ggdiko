<div align="center">

# ggdiko

**A native Discord client written in Go, built on [ggui](https://github.com/ironpark/ggui).**

No Electron, no web view, no cgo: one binary that draws its own window.

[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)
![Go](https://img.shields.io/badge/go-1.27-00ADD8.svg)
![Status](https://img.shields.io/badge/status-prototype-orange.svg)

<img src="docs/screenshot.png" alt="ggdiko showing a channel with formatted messages, a picture, reactions, emoji completion and the member list" width="900">

<sub>The demo mode (`go run . -demo`), drawn by the client itself.</sub>

</div>

## What works

- **Servers and channels**: the server list in your order, categories, unread marks and mention badges.
- **Direct messages** and group DMs.
- **Messages**: history, live updates, replies, edits, deletes, pins.
- **Formatting**: bold, italics, code blocks, spoilers, quotes, lists, headings, mentions, timestamps.
- **Attachments and embeds**: inline pictures, file cards, link previews.
- **Sending**: text, file uploads, pasted pictures, mention and emoji completion.
- **Reactions** with an emoji picker, including the server's own emoji.
- **Presence**: the member list, online status, typing indicators.

Not there yet: voice and video, threads and forums, search, notifications, settings, and signing in with
email and password. The client is a prototype; expect rough edges.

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
keychain. Signing out forgets it.

## A word of caution

ggdiko is not affiliated with Discord. It talks to Discord the way the official web client does, which
Discord's terms of service do not allow for third-party programs. Accounts have been limited or closed
for it. Use an account you can afford to lose, and do not automate anything with it.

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
