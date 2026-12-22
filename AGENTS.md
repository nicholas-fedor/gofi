# gofi

gofi is a terminal music player written in Go. It plays local files, Navidrome and other Subsonic servers, Jellyfin, Plex, YouTube, SoundCloud, internet radio, and podcasts.

## Commands

Run the checks on the packages you changed while you work.

```bash
go test -race ./internal/playback/...
golangci-lint run --config build/golangci-lint/golangci-lint.yaml ./internal/playback/...
```

| Command             | Does                                                          |
|---------------------|---------------------------------------------------------------|
| `task check`        | Runs every check except the end-to-end tests                  |
| `task e2e`          | Runs the end-to-end tests                                     |
| `task fmt`          | Formats the code and aligns structs                           |
| `task lint`         | Runs golangci-lint and betteralign on every package           |
| `task policy-check` | Checks rules such as the 400-line file limit                  |
| `task prose`        | Checks the Markdown and the Go comments                       |
| `task build`        | Builds `./bin/gofi`                                           |
| `task mocks`        | Regenerates the mocks after an interface changes              |
| `task docs:gen`     | Regenerates the CLI reference after a command or flag changes |
| `task generate`     | Regenerates the themes after `design/tokens.json` changes     |

- `task lint` must report 0 issues before every commit.
- The linters can rewrite files. Review `git diff` after they run.
- `task test` reuses the results of unchanged packages. Set `FRESH=true` to run every test again.

## Directory Rules

Before you change code in one of these directories, read its `AGENTS.md`.

| Directory           | Rules for                                                 |
|---------------------|-----------------------------------------------------------|
| `internal/accounts` | Account kinds, the accounts manager, and server mirroring |
| `internal/audio`    | The audio thread, output, decoders, and ffmpeg            |
| `internal/cli`      | Commands, flags, and terminal output                      |
| `internal/desktop`  | Linux desktop integration and other platforms             |
| `internal/ipc`      | The instance lock, the socket, and attached terminals     |
| `internal/library`  | Favorites, history, playlists, podcasts, and stations     |
| `internal/playback` | The playback controller and its subscribers               |
| `internal/scrobble` | Scrobbling services                                       |
| `internal/source`   | Source drivers, the local index, and YouTube              |
| `internal/store`    | SQLite, migrations, and table ownership                   |
| `internal/tui`      | Screens, components, and the locked design                |
| `build`             | Release artifacts and Linux packages                      |
| `e2e`               | End-to-end tests and fake services                        |

## Workflow

- Keep a change to a few hundred lines.
- Do not add stubs or scaffolding for later work.
- Do not generate packages in bulk from a plan.
- Write the test first for the audio engine, the playback controller, IPC, auth signing, the ICY parser, and theme parsing.
- A change is done when `task check` passes and the user has run it. Passing checks do not prove that gofi plays audio.

## Boundaries

### Always

- Keep credentials in the OS keyring or the encrypted file the user chose.
- Refuse to save a credential when no store is available.
- Redact a `*url.Error` before you log or return it.
- Give a reason with every `//nolint`, such as `//nolint:gosec // The path is the user's own settings file.`

### Ask First

- Creating or moving a tag
- Force-pushing or rewriting history
- Publishing anything
- Changing the design in `design/`

### Never

- Put a credential or a signed URL in the database, settings, logs, errors, flags, environment variables, IPC messages, the queue, the history, or an export.
- Store a password when the service offers a token.
- Add a dependency that needs cgo. Every release builds with `CGO_ENABLED=0`.
- Import `os/exec` outside the packages the `exec` rule in `build/golangci-lint/golangci-lint.yaml` allows.
- Edit generated mocks, themes, or CLI reference pages.
- Use an em dash in the UI, the docs, or messages.

## Architecture

- `main.go` only calls `app.Run()`.
- `internal/app` only calls constructors and hands the results on. It exports nothing but `Run`. Code that needs a unit test belongs in a domain package.
- Only `internal/playback` holds and changes playback state.
- Settings live in SQLite. Read and write them through the typed keys in `internal/settings` with `settings.Get`, `settings.Put`, and `settings.Watch`. Only `gofi config` and the Settings view use the string keys.
- Only `--data-dir`, `--log-level`, and `--debug` live outside the database.
- Take every path from `internal/dirs`, which follows the XDG directories.
- Log to the log file with zerolog. Output to stderr corrupts the TUI.
- depguard enforces the import rules between packages. Each rule states its reason. Change a rule only when the design calls for it, and never copy code to get around one.

## Go Style

Follow the [Uber](https://github.com/uber-go/guide/blob/master/style.md) and [AdGuard](https://github.com/AdguardTeam/CodeGuidelines/blob/master/Go/Go.md) guides except where this file differs.

### Structure

- Do not use `init()`, `goto`, `fallthrough`, or mutable globals. Use package variables only for sentinel errors, read-only tables, and build metadata.
- Pass dependencies through constructors.
- Do not use `reflect` or `unsafe` without a comment that justifies it.
- Name packages for their domain. Do not use `models`, `utils`, `helpers`, or `common`.
- End interface names in `-er`.
- Keep lines within 120 columns, files within 400 lines, and nesting within 4 levels.
- Start enums at 1 unless 0 is a valid default.
- Add `var _ Interface = (*Type)(nil)` for exported implementations.
- Copy slices and maps when you store or return them.
- Use pointer receivers for methods that mutate and value receivers for the rest. Keep one kind per type.
- Prefer generics, range functions, `slices`, and `maps` where they fit.

### Comments

- Write a Go doc comment above each declaration.
- List a function's parameters under `Parameters:` and its results under `Returns:`.
- Do not put quotes around identifiers.
- Link only exported identifiers.

### Errors

```go
if err != nil {
 return nil, fmt.Errorf("open track: %w", err)
}
```

- Do not write "failed to" in the message.
- Compare errors with `errors.Is` and `errors.As`.
- Name sentinel errors `ErrFoo` and error types `FooError`.
- Return explicit zero values with an error. Do not use naked returns.
- Log an error once where it is handled. Do not log it and return it.
- Return `io.EOF` from a `Read` without wrapping it.

### Concurrency

- Take a `context.Context` first in any function that does I/O, waits, or starts a goroutine.
- Never call `context.Background()` in a package. The root context comes from `app.Run`.
- Stop every goroutine when its context ends. Restore the terminal on a panic.
- Use typed `sync/atomic` values.
- Name a mutex field `mu`. Do not embed it or make it a pointer.
- Use unbuffered channels or a buffer of 1. Justify any other size.

### Files and Handles

- Defer `Close` right after a successful open in the function that owns the handle.
- When a function returns an object that still reads from a handle, its caller closes the handle.

## Tests

- Write one `<file>_test.go` per source file in the same package.
- Put black-box tests in `<pkg>_integration_test.go` in package `<pkg>_test`.
- Use table-driven tests with `t.Run`. Call `t.Parallel()` wherever it is safe.
- Use `require` for checks that must stop the test and `assert` for the rest.
- Give every test and helper a doc comment.
- Test anything concurrent under the race detector.
- Test every reader with `iotest.TestReader`.
- Benchmark hot paths such as decoding, resampling, and the engine's stream.
- Aim for 90% coverage per package. `task test` fails below 80% in total.
- mockery generates a mock for every exported interface in `internal`. Write a fake by hand where call expectations would be brittle, such as the audio sink and the secrets store.
- In a package that resolves real paths, opens a session, or connects to the session bus, call `dirstest.RunIsolated` from `TestMain`. Put `TestMain` in the test file of the package's main source file.
- Name a test file `main_test.go` only beside a `main.go` or in `e2e/tests`.
- Generate audio fixtures into `testdata/` with `task fixtures`. Git tracks them despite the ignore rules for audio files.

## Commits

```text
fix(scrobble): retry a failed submission after the backoff

- Keep the play in the queue when the service is unreachable
- Double the wait after each failure, up to an hour
```

- Use Conventional Commits with an optional scope.
- Write up to five imperative bullet points and no prose.
