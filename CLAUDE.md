Discord GUI client built on [ggui](https://github.com/ironpark/ggui).

## Tools

- Use nix. Check out `flake.nix` for the current dev shell; `.envrc` loads it through direnv.
- Go, without cgo (`CGO_ENABLED=0`). ggui opens system libraries at run time through purego.
- Use the `ggui` command to run and bundle the app: `ggui dev`, `ggui build`, `ggui doctor`. `ggui.toml` configures it.
- A ggui checkout lives at `~/lab/ggui` for reading its source, docs (`docs/`) and examples (`examples/`).

## Conventions

- See `.editorconfig` for code style. Go code is formatted with gofmt.
- Lint with `staticcheck ./...`, test with `go test ./...`.

## Commit convention

- Use conventional commit.
- Do not use co-author.

## Characters

- Use ASCII in code, comments, docs and commit messages. Avoid unicode that is hard to type on a keyboard:
  - em-dash: use an ASCII dash, `:` or other punctuation.
  - arrows: use `->`.
  - ellipsis: use `...`.
  - centered dot (U+00B7): use `,`.
  - emojis.
- Text visible in the UI is exempt, but consider a proper icon where one fits better.
- Chat responses are exempt.
