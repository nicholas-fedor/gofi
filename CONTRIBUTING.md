# Contributing to gofi

Thank you for helping with gofi. This guide covers the tools, the checks every change must pass, and the conventions the code follows. [AGENTS.md](AGENTS.md) has the full set of project rules. Read it before a larger change.

## Contents

- [Setup](#setup)
- [The Gate](#the-gate)
- [Other Tasks](#other-tasks)
- [Architecture Rules](#architecture-rules)
- [Code Style](#code-style)
- [Tests](#tests)
- [Design Changes](#design-changes)
- [Commit Messages](#commit-messages)
- [Pull Requests](#pull-requests)
- [Releases](#releases)
- [AI-Assisted Contributions](#ai-assisted-contributions)
- [License](#license)

## Setup

| Tool                                                   | Version          | Used by                               |
|--------------------------------------------------------|------------------|---------------------------------------|
| [Go](https://go.dev/dl/)                               | The `go.mod` one | Everything                            |
| [Task](https://taskfile.dev)                           | 3.x              | Every task below                      |
| [golangci-lint](https://golangci-lint.run)             | v2               | `task fmt`, `task lint`, `task e2e`   |
| [GoReleaser](https://goreleaser.com)                   | v2               | `task release:snapshot`               |
| [Syft](https://github.com/anchore/syft)                | Any              | The SBOMs of `task release:snapshot`  |
| ffmpeg                                                 | Any              | The ffmpeg tests, and `task fixtures` |
| dbus-daemon                                            | Any              | The D-Bus tests on Linux              |
| Qt 6 `qmllint`                                         | 6.x              | `task qmllint` on Linux, optional     |
| [Vale](https://vale.sh/docs/install)                   | 3.x              | `task prose`                          |

The ffmpeg and D-Bus tests skip themselves when their tool is missing, so install both to run the whole suite. `task qmllint` skips the Plasma widget's QML where Qt 6 is missing. `task fixtures` also needs `flac`, `metaflac`, and `python3`. betteralign, mockery, and govulncheck run through `go tool` at the versions `go.mod` pins, so they need no install.

```bash
git clone https://github.com/nicholas-fedor/gofi
cd gofi
task check
```

`task` alone lists every task.

## The Gate

Every change passes both of these before it is committed:

```bash
task check
task e2e
```

`task check` runs, in order:

1. `fmt`: golangci-lint's formatters, then `betteralign -apply` to align structs.
2. `vet`: `go vet` for the host, and without cgo for linux/arm64, darwin/arm64, and windows/amd64.
3. `modernize`: fails when `go fix` suggests a change. `FIX=true task modernize` applies them.
4. `mocks:check`: fails when a mock differs from what mockery generates, or mocks an interface its package no longer declares.
5. `test`: every package with the race detector, and a gate of 80% total coverage.
6. `lint`: `go mod tidy -diff`, golangci-lint with `build/golangci-lint/golangci-lint.yaml`, and betteralign. It must report 0 issues.
7. `qmllint`: lints the Plasma widget's QML with Qt 6 `qmllint` on Linux.
8. `prose`: checks the hand-written Markdown and the comments in Go sources with Vale.
9. `policy-check`: fails on a broken repository policy, such as a hand-written file over 400 lines or a doc link to an unexported name.
10. `vuln`: govulncheck.

The lint config enables every linter and sets `issues.fix`, so `task check` can rewrite files. Review `git diff` after it runs, before you commit. CI fails when golangci-lint would still rewrite a file.

`task e2e` lints the code behind the `e2e` build tag, then builds gofi with that tag once and drives the real binary in a pseudo-terminal, with the fakes under `e2e/fake` and a null audio sink. It runs the test packages under `e2e/tests` one at a time, each by feature. `go test -tags e2e ./e2e/tests/views` runs one feature alone. CI runs it on Linux.

Pass `BETTERALIGN=/path/to/betteralign` to `task check`, `task fmt`, or `task lint` to use a betteralign other than `$(go env GOPATH)/bin/betteralign`.

## Other Tasks

| Task                    | Does                                                                                       |
|-------------------------|--------------------------------------------------------------------------------------------|
| `task build`            | Builds `./bin/gofi` without cgo, with the version stamped in                               |
| `task run -- ARGS`      | Builds and runs gofi                                                                       |
| `task install`          | Installs gofi to `$GOBIN`                                                                  |
| `task docs:gen`         | Regenerates the Hugo CLI reference in `docs/content/usage/cli-reference/`                        |
| `task docs`             | Serves the documentation site at `http://localhost:1313/` with live reload                 |
| `task docs:check`       | Assembles the published site with this checkout as `nightly` and checks its links          |
| `task docs:demo`        | Records the home page's demo of gofi, as `docs/README.md` describes                        |
| `task mocks`            | Regenerates the mockery mocks                                                              |
| `task generate`         | Regenerates the built-in themes and the docs site's theme colours from `design/tokens.json` |
| `task fixtures`         | Regenerates the audio, library, ReplayGain, and cover art test fixtures                    |
| `task prose`            | Checks the hand-written Markdown and the Go comments with [Vale](https://vale.sh)          |
| `task bench`            | Runs the benchmarks                                                                        |
| `task fuzz`             | Runs each fuzz target for 30 seconds, or `FUZZTIME`                                        |
| `task release:snapshot` | Builds every release artifact locally. Does not sign or publish them                       |
| `task clean`            | Removes `bin/`, `dist/`, and the coverage profile                                          |

Run `task docs:gen` after any change to a command's description, arguments, examples, or flags, and commit the regenerated pages. `task test` fails while the committed pages differ from what the command tree generates. Run `task mocks` after changing an interface. Never edit the generated mocks, themes, or CLI pages by hand.

`task prose` downloads Vale's style packages into `build/vale/styles/` on its first run. The configuration is `.vale.ini`. gofi's own rules are in `build/vale/styles/Overrides/`, and the words it accepts are in `build/vale/styles/config/vocabularies/`. Each rule the configuration turns off has its reason beside it. The comments in Go sources are read as Markdown. In them, the name that labels an item of a `Parameters:` or `Returns:` list is left alone, and so is a literal value in straight quotes.

The documentation site in `docs/` is a Hugo site with the Hextra theme, pulled in as a Hugo module, so building it needs Hugo and Go. [docs/README.md](docs/README.md) covers its tasks, how to write its pages, and how its versions are published.

## Architecture Rules

These are the rules a change most often runs into. [AGENTS.md](AGENTS.md) explains each one.

- **One owner of playback state.** `internal/playback` owns it in one goroutine. The TUI, the IPC server, MPRIS, scrobbling, and notifications subscribe to its snapshots and send it commands. No other package stores a copy.
- **The audio thread** (the `engine.Engine` and everything below it) does no network I/O and no logging, never calls back into the controller, and never returns a non-EOF error to oto. A failure plays silence and is reported through the signal channel.
- **No cgo.** Every release target builds with `CGO_ENABLED=0`. Do not add a dependency that needs cgo.
- **`os/exec` only for ffmpeg and yt-dlp**, in `internal/audio/ffmpeg*.go` and `internal/source/youtube/ytdlp`. depguard enforces it. The e2e harness (`e2e/terminal`, `e2e/harness`, and `e2e/setup`) also runs the built gofi binary, behind the `e2e` tag. Production code never imports `e2e`.
- **Secrets** live only in the OS keyring or the encrypted file the user chose. Never put a credential in the database, settings, logs, errors, IPC, flags, or environment variables. Keep the least powerful credential, and fail closed when no store is available. [SECURITY.md](SECURITY.md) lists what each source stores.
- **Settings** live in the database behind the typed registry in `internal/settings`. Only `--data-dir`, `--log-level`, and `--debug` live outside it.
- **Paths** come from `adrg/xdg`, never hard-coded.
- **Context everywhere.** Anything that does I/O, waits, or starts a goroutine takes a `context.Context` first, from the root context in `internal/app`.
- **No `init()` functions and no globals.** Wiring happens in `internal/app`, the composition root, which only calls constructors and hands the results on. Any logic belongs in a domain package. Build metadata is the one exception.

## Code Style

gofi follows the Go house style that AGENTS.md describes, with three deliberate differences: settings live in SQLite, logging uses zerolog, and the package layout stays as it is. The essentials:

- Every Go file starts with the license header that goheader checks:

  ```go
  // Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
  // SPDX-License-Identifier: AGPL-3.0-or-later
  ```

- Give every package a `doc.go`, and every declaration a doc comment. Functions list their inputs and outputs under `Parameters:` and `Returns:`. Comments describe what the code does and why, never its history.
- Wrap errors with `%w` and short context (`open track: %w`, never "failed to"). Check them with `errors.Is` and `errors.As`. Never wrap `io.EOF`.
- Set every field in a struct literal, and give every `switch` a `default`. Declare types, then constants, variables, and functions.
- Keep lines within 120 columns, files within 400 lines, and nesting within 4 levels.
- Group imports in three: the standard library, third-party modules, then `github.com/nicholas-fedor/gofi`.
- Every `//nolint` names the linter and gives a reason: `//nolint:gosec // The path is the user's own settings file.`
- Take colours only from the theme tokens. Keep UI copy terse, and never use an em dash in gofi, its docs, or its messages.

## Tests

- One `<file>_test.go` per production file, in the same package. Black-box tests of the exported API go in `<pkg>_integration_test.go`, in package `<pkg>_test`.
- Table-driven tests with `t.Run`, `t.Parallel()` wherever it is safe, and a doc comment on every test, table, and helper. Use testify: `require` for fatal checks, `assert` for the rest.
- Tests never use the network or your home directory. Use `httptest` servers, `t.TempDir()`, a private `dbus-daemon`, and, in packages that resolve paths, a `TestMain` that calls `dirstest.RunIsolated`, which points `HOME` and the XDG variables at a temporary directory.
- mockery generates testify mocks for every exported interface under `internal/` into `<pkg>/mocks/`. Hand-written fakes are fine where call expectations would be brittle, such as the fake audio sink and the in-memory secrets store.
- Race tests cover anything concurrent. Use `testing/synctest` for anything driven by time.
- The TUI tests compare rendered frames cell for cell with text exports of the design boards in `internal/tui/testdata/design/`, at 80×24, 120×36, and 200×50. The view and dialog packages read them through `internal/tui/designtest`.
- A test that exposes a bug stays in the suite. Fix the bug rather than weaken the test.

## Design Changes

The TUI follows a locked design in the Penpot file **tui**. `design/` is a read-only snapshot of it: PNG exports of every board, and the colour tokens in `tokens.json`.

A change to the layout, copy, keys, or colours goes in this order:

1. Change the board in Penpot, and log the change on its **99 Changelog** page.
2. Re-export `design/`.
3. Change the code to match, and run `task generate` if the tokens changed.

`task generate` builds the built-in themes from `tokens.json`, and writes the gofi Light and gofi Dark colours into the docs site's `docs/assets/css/custom.css` and `docs/root/site.css`. Where an upstream palette misses the [contrast policy](https://gofi.nickfedor.com/latest/usage/themes/#contrast-policy), its colours are adjusted, and `tokens.json` records each change under the theme's `adjustments`.

Code follows the design, never the other way round. [design/README.md](design/README.md) describes the cell grid, the breakpoints, and the tokens.

## Commit Messages

gofi uses [Conventional Commits](https://www.conventionalcommits.org) with the Angular types:

```text
<type>(<scope>): <subject>

- <bullet point 1>
- <bullet point 2>
- <bullet point 3>
```

- **Types:** `feat`, `fix`, `docs`, `style`, `refactor`, `perf`, `test`, `build`, `ci`, `chore`, and `revert`.
- **Scope** is optional, such as `feat(playback)` or `fix(secrets)`.
- **Subject:** imperative, lower case, without a trailing period.
- **Body:** up to 5 bullet points. The most important comes first. Each is imperative and starts with a capital letter. No prose body.
- Add a footer only for a breaking change or an issue reference.

```text
fix(scrobble): retry a failed submission after the backoff

- Keep the play in the queue when the service is unreachable
- Double the wait after each failure, up to an hour
- Drop plays older than 14 days
```

## Pull Requests

- Open pull requests against `main`. Keep each one to one change of a few hundred lines at most.
- The title uses the commit format, such as `feat(theme): import base24 schemes`.
- The body follows this layout:

  ```markdown
  This PR <brief 2-3 sentence description>

  ## Problem

  <prose>

  ## Solution

  <prose>

  ## Changes

  - <flat bullet>
  - <flat bullet>
  ```

- CI runs the linters, the tests on Linux, macOS, and Windows, the end-to-end tests on Linux, and gosec and govulncheck. Every check must pass.
- CodeRabbit reviews every pull request. Work through each of its comments, either with a fix or with a reply that says why the comment does not apply.

## Releases

Maintainers release by pushing a `vMAJOR.MINOR.PATCH` tag. The Release workflow runs the linters and tests, then GoReleaser builds every target without cgo, packages them as archives, and `.deb`, `.rpm`, `.apk` and Arch packages, writes SBOMs, signs `checksums.txt` with Sigstore keyless signing, and attests the build provenance. The configuration is `build/goreleaser/goreleaser.yaml`.

`task release:snapshot` builds the same artifacts into `dist/` locally. It does not sign or publish them. Running the Release workflow by hand with `DRY_RUN` builds and signs a snapshot in CI without publishing it.

## AI-Assisted Contributions

AI tools are welcome, on the same terms as any other code: you review and understand every line you submit, you can explain what it does and why, and it passes the gate and the review like any other change.

## License

By contributing, you agree that your contributions are licensed under the [GNU Affero General Public License v3.0 or later](LICENSE.md).
