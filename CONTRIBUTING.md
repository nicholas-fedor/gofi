# Contributing to gofi

[AGENTS.md](AGENTS.md) has the full project rules. Read it before a larger change.

## Setup

| Tool                                       | Version             | Needed for                  |
|--------------------------------------------|---------------------|-----------------------------|
| [Go](https://go.dev/dl/)                   | The one in `go.mod` | Everything                  |
| [Task](https://taskfile.dev)               | 3                   | Every task                  |
| [golangci-lint](https://golangci-lint.run) | 2                   | `task check` and `task e2e` |
| [Vale](https://vale.sh/docs/install)       | 3                   | `task check`                |
| ffmpeg                                     | Any                 | The ffmpeg tests            |
| dbus-daemon                                | Any                 | The D-Bus tests on Linux    |
| Qt 6 `qmllint`                             | 6                   | Linting the Plasma widget   |
| [GoReleaser](https://goreleaser.com)       | 2                   | `task release:snapshot`     |
| [Syft](https://github.com/anchore/syft)    | Any                 | `task release:snapshot`     |

The tests that need ffmpeg or dbus-daemon are skipped without them.

```bash
git clone https://github.com/nicholas-fedor/gofi
cd gofi
task check
```

## Checks

Run both commands before you commit.

```bash
task check
task e2e
```

`task check` runs these tasks in order. You can also run each one alone.

| Task           | Does                                                                        |
|----------------|-----------------------------------------------------------------------------|
| `fmt`          | Formats the code and aligns structs                                         |
| `vet`          | Runs `go vet` for every release system                                      |
| `modernize`    | Fails when `go fix` suggests a change. `FIX=true task modernize` applies it |
| `mocks:check`  | Fails when a mock is out of date                                            |
| `test`         | Runs the tests with the race detector. Fails below 80% coverage             |
| `lint`         | Runs golangci-lint and betteralign, and checks that `go.mod` is tidy        |
| `qmllint`      | Lints the Plasma widget on Linux                                            |
| `prose`        | Checks the Markdown and the Go comments with Vale                           |
| `policy-check` | Checks repository rules, such as the 400-line file limit                    |
| `vuln`         | Runs govulncheck                                                            |

`fmt` and `lint` can rewrite files. Review `git diff` before you commit.

`task e2e` builds gofi and drives it in a pseudo-terminal. It uses fake services and plays no sound. Run one feature alone with its package.

```bash
go test -tags e2e ./e2e/tests/views
```

## Other Tasks

| Task                    | Does                                                 |
|-------------------------|------------------------------------------------------|
| `task build`            | Builds `./bin/gofi`                                  |
| `task run -- ARGS`      | Builds and runs gofi                                 |
| `task install`          | Installs gofi                                        |
| `task mocks`            | Regenerates the mocks                                |
| `task generate`         | Regenerates the themes from `design/tokens.json`     |
| `task fixtures`         | Regenerates the test fixtures                        |
| `task docs`             | Serves the documentation at `http://localhost:1313/` |
| `task docs:gen`         | Regenerates the CLI reference                        |
| `task docs:check`       | Checks the links of the documentation                |
| `task docs:demo`        | Records the demo for the docs and the README         |
| `task bench`            | Runs the benchmarks                                  |
| `task fuzz`             | Runs each fuzz target for 30 seconds                 |
| `task release:snapshot` | Builds every release artifact without publishing     |
| `task clean`            | Removes the build output                             |

`task` lists every task.

- Run `task docs:gen` after you change a command or its flags.
- Run `task mocks` after you change an interface.
- Never edit the generated mocks, themes, or CLI pages by hand.

[docs/README.md](docs/README.md) covers the documentation site.

## Code

`task lint` checks most of the style. These rules matter most in review.

- Only `internal/playback` changes the playback state.
- Code on the audio thread never logs, uses the network, or returns an error other than EOF.
- Do not add a dependency that needs cgo.
- Run no external program other than ffmpeg and yt-dlp.
- Keep credentials in the keyring or the encrypted file and nowhere else.
- Pass a `context.Context` to anything that does I/O, waits, or starts a goroutine.
- Do not use `init()` functions or mutable globals.
- Give every declaration a doc comment.
- Give a reason with every `//nolint`.

Every Go file starts with the license header.

```go
// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later
```

## Tests

- Write one `<file>_test.go` per source file in the same package.
- Put black-box tests in `<pkg>_integration_test.go`.
- Use table-driven tests with `t.Run` and `t.Parallel()`.
- Never use the network or your home directory.
- Use `testing/synctest` for code that depends on time.
- Fix the bug a failing test shows. Do not weaken the test.

The TUI tests compare each frame with an export of its design board.

## Design Changes

The TUI follows a design in Penpot. `design/` is an export of it. Change them in this order:

1. The board in Penpot and its **99 Changelog** page
2. The export in `design/`
3. The code

Run `task generate` if the colors changed. [design/README.md](design/README.md) describes the layout and the colors.

## Commit Messages

gofi uses [Conventional Commits](https://www.conventionalcommits.org) with the Angular types.

```text
fix(scrobble): retry a failed submission after the backoff

- Keep the play in the queue when the service is unreachable
- Double the wait after each failure, up to an hour
- Drop plays older than 14 days
```

- The scope is optional.
- Write the subject in the imperative and in lower case, without a period at the end.
- Use up to five bullet points and no prose.
- Add a footer only for a breaking change or an issue reference.

## Pull Requests

- Open pull requests against `main`.
- Keep each one to one change of a few hundred lines at most.
- Write the title like a commit subject.
- Answer every CodeRabbit comment with a fix or a reason to skip it.

Use this layout for the description.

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

## Releases

A maintainer tags the next release on `main` with one of these tasks.

```bash
task tag:bump-patch # v1.2.3 to v1.2.4
task tag:bump-minor # v1.2.3 to v1.3.0
task tag:bump-major # v1.2.3 to v2.0.0
```

Confirm the new tag to sign and push it. The Release workflow then tests, builds, signs, and publishes the release.

## AI-Assisted Contributions

You can use AI tools. Review and understand every line you submit, and be ready to explain it.

## License

Your contributions are licensed under the [GNU Affero General Public License v3.0 or later](LICENSE.md).
