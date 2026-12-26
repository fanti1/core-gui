# Contributing

Bug reports, translations and code are welcome.

## Reporting a bug

Use the [issue form](https://github.com/fanti1/core-gui/issues/new/choose) and paste the result of
**About → Copy diagnostics**. Security problems go through [SECURITY.md](SECURITY.md).

## Limits of the project

These do not change, so a pull request that breaks one cannot be accepted:

- Nothing touches the game: no memory access, injection, hooks, drivers, `ptrace`, overlay or game files.
- The handle to CS2 never has more than `PROCESS_SET_INFORMATION | PROCESS_QUERY_LIMITED_INFORMATION`.
- No administrator rights, no network, no telemetry, no automatic updates.
- No GUI framework and no new runtime dependencies.
- It stays light: up to 15 MB of RAM and 3 MB of `.exe`.
- No promises of more FPS, and none about the anti-cheat: only Valve decides that.

## Working on the code

You need [Go](https://go.dev); it downloads the exact version in `go.mod` by itself. Before a pull request:

```sh
gofmt -l .                                   # prints nothing
GOOS=windows go vet ./... && GOOS=linux go vet ./...
go test ./...
```

- The tests never touch a real CS2: they start a fake process with that name and only look at that one.
- Logic goes in `internal/`, without system calls and with tests. System calls go in the
  `*_windows.go` and `*_linux.go` files. The [code layout](docs/TECHNICAL.md#code-layout) has the details.
- Code, comments and commits are in English. Every file starts with the SPDX and copyright lines.
- If a call to the system changes, change the tables in `docs/TECHNICAL.md` too.
- After an intended change to the drawing, run `UPDATE_GOLDEN=1 go test ./internal/...` and look at the images.
- After a change to the icon or the manifest, run `go generate` and commit the result.

## Translations

The texts are in `internal/i18n/languages.go`. Tests check that every language has every text with the same
`%s`, and on Windows that no text is cut in the window. To look at the result, set `COREGUI_RENDER_DIR` to
an existing folder and run `go test -run TestTextsFit .`: it saves an image of each state and language.

By contributing you agree that your work is licensed under the [GPL-3.0](LICENSE).
