# dave-go, with one addition

This is github.com/thomas-vilte/dave-go v0.6.2 (Apache 2.0, see LICENSE),
without its tests, examples and documents, and with one file added:
`session/ranges.go`. `go.mod` of ggdiko replaces the module by this
directory.

dave-go encrypts Opus alone. A screen that is shared is H.264, of which
parts stay in the clear, and the keys to encrypt it with are inside the
session. `Session.EncryptRanges` encrypts a frame whose clear parts the
caller names; what those parts are for H.264 is in `internal/voice` of
ggdiko.

To move to a newer dave-go: copy its packages over these and keep
`session/ranges.go`.
