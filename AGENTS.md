# gofi: AI Agent Guidelines

**Project:** Terminal music player
**Language:** Go, at the version `go.mod` names
**Repo:** nicholas-fedor/gofi
**Architecture:** single-owner playback controller, DI-wired, SQLite-backed

---

## Quick Summary

gofi is a terminal music player for any music source: local files, media servers, internet radio, and streaming services such as YouTube, YouTube Music, and Spotify. Every account-backed source plugs in as an `accounts.Kind`, and every source is listed as a `source.Connection` in the `source.Registry`, so new services are added without touching playback. v0.1 plays local files, Navidrome/Subsonic, Jellyfin, Plex, and internet radio. Local files are indexed. gofi keeps a copy of each music server's album and track listings, and browses every other source live. Every source is searched in parallel. Credentials live only in the OS keyring (or an opt-in age file). The TUI is bubbletea v2, built to a locked Penpot design. Code is under `internal/`, with no `pkg/` dir. `main.go` only calls `app.Run()`.

| Need                 | See                                                                                              |
|----------------------|--------------------------------------------------------------------------------------------------|
| UI design and tokens | `design/README.md`                                                                               |
| Go style             | [Code Style](#code-style), below                                                                 |
| Uber style guide     | [uber-go/guide](https://github.com/uber-go/guide/blob/master/style.md)                           |
| AdGuard Go rules     | [AdguardTeam/CodeGuidelines](https://github.com/AdguardTeam/CodeGuidelines/blob/master/Go/Go.md) |

---

## Working Agreements

1. **Small slices.** A few hundred LOC per change at most. No scaffolding for future phases, and no stubs: delete rather than stub.
2. **Done means proven.** A step is done only when `task check` passes and the user has run the demo.
3. **Tests first** for the audio engine, playback controller, IPC, auth signing, the ICY parser, and theme parsing.
4. **Commits.** While gofi is unreleased, commit verified slices to `main`. Never force-push, tag, rewrite history, or publish without the user's approval.

---

## Mandatory Rules

### 1. No `init()` Functions

Registration uses explicit calls. `internal/app` builds the table of source kinds through `internal/drivers` and puts the sources in the `source.Registry`, `cmd.NewRootCmd` registers the commands, and `decode.Open` picks a decoder by codec.

### 2. Current Go Idioms

- Generics, `range over func`, `errors.Join()`, and the `slices`/`maps` packages where they fit.
- Typed `sync/atomic` (`atomic.Int64`, `atomic.Pointer[T]`). `go.uber.org/atomic` is banned.

### 3. Validation Gate

```bash
task check    # fmt, vet (host and every release OS), modernize, mocks:check (every mock matches its interface), test (race, 80% coverage), lint, qmllint, prose (the Markdown and the Go comments, with Vale), policy-check, vuln
task lint     # go mod tidy -diff, golangci-lint (default: all, fix: true), betteralign
```

`task test` reuses the result of each package whose test binary, files, and environment are as they were when it last passed, so a run after a small change tests the packages the change affects. `FRESH=true task check` runs every test again. `task e2e` always runs every test, since `go test` does not track the gofi binary it drives. The heavy steps run at a low priority where `nice` exists.

`task lint` must report 0 issues before every commit. Every `//nolint` names the linter and gives a reason: `//nolint:gosec // The path is the user's own settings file.` `go build` and `task build` are fine for demos, but they never replace `task check`.

### 4. Context Everywhere

- Any function doing I/O, waiting, or spawning goroutines takes `context.Context` first.
- Propagate from the root `ctx`, which `app.Run` creates with the signal handling and hands to the command tree. Never `context.Background()` in packages.

### 5. Error Handling (Uber + AdGuard)

- Wrap with `%w`: `return fmt.Errorf("open track: %w", err)`. Succinct context, without the words `failed to`.
- Check with `errors.Is()` / `errors.As()`, never `==`.
- Return explicit zero values with errors. No naked returns.
- Log once, at the boundary. Never log and return.
- `ErrFoo` vars for `errors.Is`, `FooError` types for `errors.As`.
- **EOF is never wrapped.** Any `Read` must return a bare `io.EOF`. Test readers with `testing/iotest.TestReader`.
- **Ownership:** if a function returns an object that keeps reading from a handle, the caller owns closing it. Never `defer f.Close()` in a helper that hands `f` to a lazy decoder.

### 6. Single-Owner Playback Controller

- `internal/playback` owns all playback state in one goroutine.
- Commands are method calls that send on a command channel and wait for a reply.
- State goes out as versioned, immutable snapshots. `Subscribe(ctx)` delivers the latest snapshot only (1-slot, drops stale).
- The TUI, IPC server, and integrations (MPRIS, which the Plasma widget reads, the tray icon, scrobbling, notifications) are subscribers. They never mutate playback state directly, and no other package stores a copy of it.
- Subscribers take `playback.Subscriber`. The desktop integrations implement `followers.Follower` and run under `followers.Supervise`. Each run gets its own subscription, and a failed run is retried. A setting that turns an integration on and off is its `followers.Gate`.
- The controller opens items through its one `playback.Opener`, which `internal/playback/open` implements. Sources hand out encoded streams in `internal/audio` types. They import no `playback` package (`drivers-below-playback`), and no audio engine, `audio/decode`, `audio/output`, or `audio/ffmpeg` (`sources-below-audio`). The local files' scanner is the one exception, since it decodes each file through `audio/decode` or `audio/ffmpeg` to read its length. The controller gets a live stream's titles and details only through the stream's `audio.LiveFeed`. A source whose items are live says so with `source.Player.Live`, and the controller keeps such a stream connected only while it is about to be heard: a pause closes it and a resume opens it anew, and it opens after a track only once that track has decoded.
- Rules that count plays measure snapshots through `playback/plays`, and each rule sets its thresholds itself.
- Each scrobbling service the user links, such as ListenBrainz or Last.fm, is a `scrobble.Service`: its names, its setting, its credential items, the plays it takes, the `Sender` it opens, and its sign-in methods, handed out as `signin.Flow` steps. `internal/app` lists them as one `scrobble.Services`, and the dispatcher, `gofi scrobble`, and the Settings view walk that list. The music servers are no service: each hears of its own tracks' plays through the source's `source.Reporter`. The scrobbler reads credentials from the running gofi's one `secrets.Holder`, and the TUI gets its reports as a `changes.Bus` change the bus keeps for it.
- Each kind of account-backed source is an `accounts.Kind`. `internal/drivers` holds the one table of kinds with what they run with, and only `internal/app`, the tools, and the TUI's fakes build it (depguard). Its sign-in methods hand out `signin.Flow` steps, and its `Connect` builds the source as one `source.Connection`, which has the source's capabilities as fields and its `source.Player`. The accounts manager (`accounts/manager`) makes every account write and keeps the `source.Registry` current with every change to the sources. Both frontends add, edit, test, and remove sources through its methods. The registry lists the connections, local files first, and plays them. The TUI follows it (`Registry.Subscribe`) through a `sourcelist.Follower`, which holds the latest listing with the statuses and counts the TUI's own calls tell. A source driver imports no other driver, and `source` and `accounts` import none (depguard). Nor do the frontends (`internal/cli` and `internal/tui`), but for the files the depguard rule `frontends-above-drivers` names. Those are the commands that run a driver's own operation: `gofi local`, `gofi doctor`, and `gofi debug play`. Each kind tells the frontends of itself through its `accounts.Declaration`: its names, its sign-in methods with their pages, redirects, and edit rules, and the rules its add and edit follow. It plans each edit (`Kind.PlanEdit`), so no frontend keeps a kind's rules. The sign-in method and field names and the failure categories the frontends word live in `signin`. What YouTube's driver and the frontends share is in its leaves, which import no driver (depguard): `youtube/browsers`, `youtube/links`, `youtube/login`, and `youtube/ytdlp/toolchain`. `gofi play` tells a YouTube link from a path through `youtube/links`. A frontend calls a driver's tool, such as the yt-dlp check or the browsers on this computer, through a function `internal/app` hands it. A source's capabilities, its test among them (`Connection.Test`, which says what it read of the account as a `source.Tested`), are fields, never found by asserting a source's type. The local files' watch and scan status the frontends show are `source` types (`source.WatchStatus`, `source.ScanResult`, `source.FileCount`).

### 7. Audio Thread Rules

Code called from the sink's read goroutine (the `engine.Engine` and everything below it) must follow these rules.

- No network I/O and no logging. Decoders may read local files, because the sink reads ahead. Remote streams arrive through a read-ahead buffer.
- Never call back into the controller.
- Hold no lock across more than 1,024 frames.
- Signal outward only with a non-blocking send on a 1-slot channel.
- Never return a non-EOF error to oto or a device stream, because it closes the player permanently. On failure, emit silence and report through the signal path.

The output opens once per process. With `audio.sample_rate` on `auto`, Linux plays through `output.Following`, which speaks the PulseAudio protocol (PulseAudio or PipeWire) through `jfreymuth/pulse`. Each track plays at its own rate, and the output reopens its device stream between tracks at different rates, inside the audio package. The controller never sees the switch. Elsewhere, and with a fixed rate, the oto context opens once at that rate, and tracks at another rate are resampled through a band-limited filter.

### 8. No cgo, and `os/exec` Only for ffmpeg and yt-dlp

- **No cgo.** Every release target builds with `CGO_ENABLED=0`. On Linux, oto talks to PulseAudio (and PipeWire) natively and falls back to loading `libasound.so.2` through purego at runtime. Neither is a build dependency. `gofi doctor` reports when neither is available. Do not add dependencies that need cgo.
- **`os/exec`** is allowed only in `internal/audio/ffmpeg` (enforced by depguard). Use `exec.LookPath`, no shell, bind to `ctx`, and always `Wait`. The e2e test tooling (`e2e/terminal`, `e2e/harness`, `e2e/setup`, and `tools/tuidrive`) also runs the built gofi binary, behind the `e2e` build tag, and `e2e/fixture` looks ffmpeg up. The opt-in YouTube source also runs the user's yt-dlp, only from `internal/source/youtube/ytdlp` (and its test fake, `e2e/fake/ytdlptest`), under the same rules and with `--` before every link. To open the TUI from the desktop (the tray icon, MPRIS Raise), `internal/desktop/launcher` asks the user's systemd manager over D-Bus to run the terminal as a transient unit (`internal/desktop/systemd`), so gofi itself starts no process for it.

### 9. Secrets

- Stored only in the OS keyring (`zalando/go-keyring`) or an age scrypt file (`filippo.io/age`) the user explicitly chose. Never in the DB, settings, env vars, flags, argv, logs, error strings, IPC payloads, history, queue, or exports.
- Track IDs are opaque. Auth is attached only when a stream is opened. Signed URLs are never stored or sent over IPC. `*url.Error` is redacted before it is logged or returned.
- Prefer the least-powerful credential: Subsonic salt+token or apiKey, Jellyfin access token, Plex account token from the PIN flow. Never store a password when a token will do.
- Fail closed: if no store is available, refuse. Never fall back to plaintext.
- Keyring calls have timeouts. Store one item per credential field (OS size limits).

### 10. Storage and Settings

- SQLite via `modernc.org/sqlite` (pure Go, FTS5). `mattn/go-sqlite3`, BadgerDB, and viper are banned.
- One writer connection plus a read pool. Migrations run in `BEGIN IMMEDIATE`, take a `VACUUM INTO` backup first, and refuse a schema newer than the binary.
- Settings live in the DB behind a typed registry (`internal/settings`), with `gofi config export|import|reset`. Only bootstrap options live outside the DB: `--data-dir` (`GOFI_DATA_DIR`), `--log-level` (`GOFI_LOG_LEVEL`) and `--debug`.
- Artwork is cached on disk under `$XDG_CACHE_HOME/gofi/art/`, never in the DB.
- The local index keeps the order of each listing last asked for in memory, the tracks as ids and the albums whole (`index.listings`). A page costs the same at any depth and in any order. It reads an order again once `listing_version` has changed, which triggers on `tracks` raise with every change to what a listing shows. A page reads its rows by id in the same snapshot as the version (`store.View`).
- gofi copies each music server's album and track listings into the database (`accounts/mirror`), one copy per source, so no listing mixes two sources. A server names itself for copying with `source.Connection.Mirror`, and says what it knows of its library through `Marker`. The `mirror.Keeper` follows the `source.Registry` and brings one server's copies up to date at a time: as gofi starts, every 15 minutes, and whatever the server says after a refresh. It copies the albums only when the marker moved, and the tracks only when the albums changed. `Keeper.Serve` puts the copies in front of a server's own listings, which still answer what the copies cannot: the albums of a genre or a decade, an order the copies do not keep, an album's tracks, and everything until the first copy is whole. A copy lists in every order the local files do. Once one is whole, the keeper tells the registry the orders the server's source lists in (`Registry.Offer`). Until then the source offers the server's own. Search, covers, and playlists stay live. The TUI learns of a new copy as a `changes.Bus` change, which lists the active source again in place. After each server's copies, the keeper syncs the favorites of a server that keeps its own (`source.Connection.Stars`) through `favorites.Library.SyncServer`. From the first sync on, which `favorite_owners` records, the server's favorites are gofi's, and the library marks a change on the server before it writes it.
- Names sort by keys kept beside them in the local index and in each copy: a sort tag or a server's sort title, or else the name without a leading article. `sortkeys` holds the articles of `library.articles` in force and has the scanner and the mirror key their rows again when the setting changes. Each reads the articles inside its write.
- Each table belongs to the package that keeps its rows (the local index's to `source/local/index` and its scanner, `source/local/scan/scanner`), and other packages read and write those rows through it. The test in `internal/store/tables` lists the owners and fails on a query from anywhere else.
- Code reads and writes settings through typed keys (`settings.Get`, `settings.Watch`, `settings.Put`). Only `gofi config`, its TOML, and the Settings view, which edit settings by name, set them through the string keys. A follower of several settings asks `Changes` with their key constants.
- The libraries (`internal/library/**`) import neither a source driver nor a `cli`, `tui`, or `ipc` package, and of `audio` only its root vocabulary (depguard). Only a library's `rpc*.go` files import `ipc`: they declare its methods once as `ipc.Method` values, serve them (`Serve`), and call them through the running gofi (`Remote`, which implements the library's `Service`, as the local library does). A failure that is the caller's mistake is a `refusal.New` sentinel, which the socket answers as a refusal. The favorites, history, playlists, and stations libraries tell of each change they make through their `OnChange` hooks.

### 11. Single Instance and IPC

- The running `gofi`, with the TUI or as `gofi serve` without it, holds a file lock and owns playback, the DB writer, and the IPC socket.
- `gofi serve` runs a TUI of its own (`terminal.Host`) on each terminal that attaches, one at a time, and a new attach takes over. While `ui.resume` is on, the same model runs on each terminal, and a router passes it the results of its commands and the events that arrive between terminals. The client passes its terminal's descriptors over the socket (SCM_RIGHTS) with only the variables that say what the terminal draws. Keys, credentials, and the rest of the environment never cross the socket.
- CLI commands that change state are thin IPC clients (NDJSON, JSON-RPC 2.0 shaped, versioned handshake). With no instance running, DB-writing commands take the same lock first.
- `internal/ipc` is the transport alone and imports nothing of gofi's own but `dirs` (depguard). `ipc/attach` hands a terminal over the socket and imports only `ipc` and `ipc/tty`.
- Each domain declares its methods in its own files and provides a `Remote` client. A command calls the same interface with or without a running gofi. These domains are `settings`, `playback/remote`, the libraries, `accounts/manager`, `source/local/scan`, and `doctor`. Each registers its methods with `Serve`, and `accounts/manager` with `ServeSearch`.

### 12. XDG Only

No hardcoded paths. Use `adrg/xdg`: data `$XDG_DATA_HOME/gofi`, config `$XDG_CONFIG_HOME/gofi`, cache `$XDG_CACHE_HOME/gofi`, state and logs `$XDG_STATE_HOME/gofi`, socket under `$XDG_RUNTIME_DIR/gofi`. When that socket path is too long to bind, Linux and macOS put the socket in a private, owner-checked `$TMPDIR/gofi-<uid>` instead (`dirs.Dirs.Socket`).

### 13. UI Follows the Locked Design

- The TUI follows the Penpot design in `design/`. Layout, breakpoints, and copy match the boards.
- Colours come only from the semantic theme tokens. Hard-coded colours are forbidden.
- A design change starts in Penpot (and its changelog page), then `design/` is re-exported, then code changes.
- No em-dashes in UI copy, docs, or messages.
- Each screen is a package: a view under `internal/tui/panel/<screen>` or a dialog under `internal/tui/overlay/dialog/<dialog>`. The main panel's own packages (`panel/active`, `panel/cover`, `panel/tabs`, `panel/tablist`, and `panel/view`) are not screens.
- A view imports no other screen but its own sub-screens, and asks for a dialog through `foundations/ask`. The sub-screens are `albums/detail`, `artists/adding`, `artists/column`, `playlists/addto`, `playlists/detail`, `radio/browse`, `radio/browse/filters`, `search/results`, `sources/card`, and the Settings sections.
- A dialog imports no other dialog but the shared `confirm`, `signin`, and `status`. The account dialog imports its own steps, and the dialogs that run on it (`lastfm`, `listenbrainz`, and `station`) import it.
- Only `panel/tablist` imports the views, and only `overlay/dialog/specs` imports the dialogs. The TUI's assembly refers to the few view and dialog types its options take. These are depguard rules.
- What two screens draw alike is in a component under `internal/tui/components`, such as `list`, `grid`, `detail`, `table`, `form`, and `menu`. A component takes what it shows as values and imports no view, dialog, player, or part of the screen (`components-below-callers`). Of the domain it reads only the vocabulary it draws, such as `catalog` rows. The code for how a source shows is in `components/sourcecard`, and copy that several screens show the same is in `components/caption`.
- What shows around the open view is in a package per region: `header`, `tabstrip`, `sidebar`, `player` (with `full`, `compact`, `mini`, and `transport`), `upnext`, `overlay/toast`, and `overlay/help`. A region imports no other part of the TUI but the components and the foundations (depguard). `screen/frame` builds what each region shows in a frame and draws the regions. Their zones are tags, and `screen/mouse` (`clicks.go` and `wheel.go`) maps each one to what a click, a double-click, or the wheel does.
- The TUI's assembly (`internal/tui/assembly`) wires the screens to the services, and the TUI root runs what it builds. Neither imports a source driver, `covers`, `session`, or `desktop` package, nor any `audio` package but `audio/ffmpeg`, which `assembly.Options` takes for the Radio view (depguard). No part of the TUI imports `ipc` or `ipc/attach`. It shares only the terminal types of `ipc/tty`.

### 14. Entry Points

- `main.go` only calls `app.Run()`. It has neither logic nor signal handling.
- `internal/app` is the composition root. `Run` hardens the process and sets up the signals and the root context. It returns the exit code. The rest of the package only constructs: it calls each package's constructor in order and hands the results to the packages that need them (the session, the log, the source registry, the playback controller and its followers, the keepers, the IPC server, then `tui.New` and `tui.Run`). It exports nothing but `Run`, has no adapters, interface implementations, or helpers, and nothing imports it but `main.go`. If a function in `internal/app` would need a unit test for its behaviour, it belongs in a domain package.
- The command tree gets the player from `internal/app` as two `cmd.Player` funcs: one the root command calls only when it runs without a subcommand, and one `gofi serve` calls to run it without the TUI. No `cmd` package builds the player itself.
- Without a subcommand, `gofi` first opens the TUI of `gofi serve` through `internal/session/attach`, starting the systemd user service over D-Bus (`internal/desktop/systemd`) when it is installed, and runs its own player only when there is nothing to attach to.
- Each `internal/cli/cmd/<command>` package has one whole command, apart from `control`, which holds the commands that control the running gofi. Its `command.go` holds the cobra definitions and the glue that builds their run functions. Its other files do the work, one per subcommand, named for the subcommand, or named for what a command without subcommands does, such as `version`'s `print.go`. Domain logic is in the domain packages. All flags are in `internal/cli/flags/<command>`.
- Commands open the data directory through `internal/session`, which decides between the running gofi and a session of their own (read-only or under the instance lock). `internal/cli/owner` hands that session to a cobra run function. Commands print through `internal/cli/output`, ask through `internal/cli/confirm`, and format counts and times through `internal/format`. They keep no local copies of these.
- `version`, `help`, and `config` never open audio or the TUI: `internal/app` builds the player only inside the `cmd.Player` the root command calls.

### 15. Platforms and Packaging

- gofi builds for Linux, macOS, and Windows. The desktop integrations (MPRIS with gofi's extension for the Plasma widget, notifications, and the tray icon) share one session bus connection (`desktop/bus`) and are Linux only, in `_linux.go` files with `_other.go` no-ops. Opening the TUI on `gofi serve` needs a Unix system (`ipc.CanAttach`). The systemd user service, Start at login, `gofi` starting the service, and Open gofi need systemd, and fail safe where it is missing.
- Only the Linux release artifacts include desktop files (the `gofi-linux` build). The `gofi` package holds the binary, the app entry, the icons, and the D-Bus activation file, and the systemd unit in every format but apk. `gofi-plasma-widget` holds the plasmoid alone and depends on `gofi` and `plasma-workspace`, which the rpm only recommends, since openSUSE names it `plasma6-workspace`. Nothing Plasma-specific goes into `gofi`.
- `task install` installs each part only where its system supports it, and says what it skipped. CI lints the plasmoid in an Arch container (`lint-packaging.yaml`).

---

## Code Style

The table below is gofi's Go style. Where it differs from the Uber and AdGuard guides, follow the table. These choices are deliberate:

- Settings live in SQLite, behind a typed registry, rather than in a YAML file.
- Logging uses zerolog rather than slog.
- The package layout stays as it is: `internal/cli/cmd` and `internal/cli/flags`. Build metadata is in the leaf package `internal/build`.

| Rule                              | Detail                                                                                                                                     |
|-----------------------------------|--------------------------------------------------------------------------------------------------------------------------------------------|
| **Line length**                   | ≤120 columns (lll enforces it)                                                                                                             |
| **Indentation**                   | Tabs, max 4 levels deep                                                                                                                    |
| **Naming**                        | Packages named for their domain (`library.Track`, `playback.State`). No `models`, `utils`, `helpers`, or `common`. Interfaces end in `-er`. |
| **License header**                | `// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>` then the SPDX line (goheader enforces it)                                      |
| **Comments**                      | Go doc style above the code. No quotes around identifiers. Doc links name exported identifiers alone.                                      |
| **Receivers**                     | Pointer for mutating methods, value for read-only. One style per type.                                                                     |
| **Defer cleanup**                 | `defer f.Close()` right after a successful open, in the same function that owns `f`.                                                       |
| **Mutexes**                       | Field `mu sync.Mutex`, never embedded, never a pointer.                                                                                    |
| **Copy at boundaries**            | Copy slices and maps when storing or returning them.                                                                                       |
| **Interface compliance**          | `var _ Interface = (*Type)(nil)` for exported implementations.                                                                             |
| **Enums**                         | `const` + `iota`, starting at 1 unless 0 is a valid default.                                                                               |
| **No `goto`/`fallthrough`**       | Rewrite with loops or switches.                                                                                                            |
| **No `reflect`/`unsafe`**         | Unless a comment justifies it.                                                                                                             |
| **Imports**                       | In three groups: std, third-party, `github.com/nicholas-fedor/gofi` (goimports with the module's local prefix enforces it).                |
| **No mutable globals**            | Dependency injection from `internal/app`, through constructors and the TUI's `assembly.Options`. Package vars are only sentinel errors, read-only lookup tables, and build metadata. |
| **No fire-and-forget goroutines** | Track lifecycle and respect `ctx.Done()`. On panic, restore the terminal.                                                          |
| **Channel sizes**                 | 1 or unbuffered. Justify any other size.                                                                                                   |
| **File size**                     | ≤400 lines for hand-written Go outside the tests, mocks, and generated files (`task policy-check`). Split by responsibility.               |

### File Sets

Each kind of package keeps one set of files, named for their role. A reader then finds the same part in the same file everywhere. A role file that would pass 400 lines splits into files named for the role and the part, such as `view.go` and `table.go`. Small files for one message or one helper fold into their role's file.

- **View** (`internal/tui/panel/<screen>`): `doc.go`, `model.go` (the state, `New` and the contract methods), `keys.go`, `mouse.go`, `view.go` (drawing), `load.go` (commands and the messages they deliver), and `listing.go` where the view lists rows. A sub-screen is a view of its own in a subpackage.
- **Dialog** (`internal/tui/overlay/dialog/<dialog>`): `doc.go`, `model.go`, `keys.go`, `mouse.go`, `view.go`, `calls.go` (the work it runs and the messages that bring the outcomes), and `spec.go` (its `dialog.Spec`).
- **Driver** (`internal/source/<kind>`): `doc.go`, `kind.go` (its `accounts.Kind`, for an account-backed kind), `source.go` (its player), `browse.go`, `search.go`, `stream.go` (opening and seeking), and `map.go` (the service's values as `catalog` and `audio` types). The service's API client is in `client.go` or in a subpackage, such as `jellyfin/api`.
- **Library** (`internal/library/<collection>`): `doc.go`, the library's file named for its rows, `rpc.go` (its methods, `Serve`, and `Remote`), and `rpcremote.go` where `rpc.go` would pass 400 lines.

---

## Testing

- One `<file>_test.go` per production file, white-box in the same package. Black-box integration tests live in `<pkg>_integration_test.go` in package `<pkg>_test`.
- Table-driven tests with `t.Run` subtests, `t.Parallel()` everywhere it is safe, and a doc comment on every test and helper. `require` for fatal checks, `assert` for the rest.
- `task test` fails below 80% total coverage. Aim for 90% or more per package.
- **Doubles:** mockery (`task mocks`) generates testify mocks for every interface into `<pkg>/mocks/`. Never edit them. Behavioural fakes stay hand-written where call expectations would be brittle: the fake audio sink, the in-memory secrets store, `httptest` servers.
- Packages that resolve real paths, open a session, or connect to the session bus call `dirstest.RunIsolated` from a `TestMain` in the test file of their main source file. Only packages with a `main.go` and the end-to-end feature packages have a `main_test.go`.
- Race tests for anything concurrent, including a rapid skip/seek stress test for playback.
- TUI golden tests at 80×24, 120×36, and 200×50 compare rendered frames cell for cell with the board exports in `internal/tui/testdata/design/`, which the view and dialog packages' tests read through `internal/tui/designtest`. Full-frame golden tests live in `internal/tui/designtest/boards`, which runs the whole TUI through `designtest/rig`.
- `internal/tui/designtest/accounts` has one fake per kind of account-backed source, each recording what its kind's dialogs ask of it. Its `Accounts` hands each call to the fake of the source's kind.
- Benchmarks for hot paths (decode, resample, the engine's stream).
- The e2e build reaches its fakes and the null audio output through `internal/e2eenv`, which only `internal/app` and `internal/cli` read. No other package under `internal/` takes the `e2e` build tag (`task policy-check` enforces it), and a release build ignores the `GOFI_E2E_*` variables.
- The end-to-end tests live under `e2e/`: `terminal`, `harness`, `setup`, and `suite` behind the `e2e` tag, the feature tests in `e2e/tests/<feature>` (each with a `main_test.go` calling `suite.Main`), and the untagged `e2e/fixture` and one fake per outside service in `e2e/fake/<service>test`, which unit tests import too. Production never imports `e2e`: depguard denies it outside tests (`internal/tui/designtest` excepted), and `task policy-check` fails on an `e2e` package in `go list -deps .`, with or without the tag, or on the tag in `e2e/fake` or `e2e/fixture`. `task e2e` builds gofi once, names it in `GOFI_E2E_BINARY`, and runs the packages two at a time with `go test -p 2`.
- Audio fixtures are generated into `testdata/` (tracked despite the `*.flac`/`*.mp3` ignores).

---

## What Not to Do

| Anti-pattern                               | Why                                           |
|--------------------------------------------|-----------------------------------------------|
| Bulk-generating packages from a plan       | It produced 12.8k LOC that never played audio |
| Marking work done without a demo           | Lint and vet do not prove behaviour           |
| Wrapping `io.EOF` or erroring to oto       | Kills playback without an error               |
| `beep/speaker` or per-track `speaker.Init` | oto allows one context per process            |
| Resampling without a low-pass filter       | Folds ultrasonic noise into the audible band  |
| Playback state outside the controller      | Several sources of truth drift and race       |
| Plaintext credentials anywhere             | The point of gofi                             |
| Hard-coded colours or layout drift         | The design is locked in Penpot                |
| Logging to stderr while the TUI runs       | Corrupts the screen. Logs go to the state dir |

---

## Commit Hygiene

- Commit and push verified slices to `main` as Working Agreement 4 allows. Never tag, force-push, rewrite history, or publish without the user's approval.
- Conventional Commits with a scope where it helps: `feat(playback):`, `fix(secrets):`.
- Body: up to 5 imperative bullet points, without prose.

---

## AGENTS.md Scope

- Follows the [AGENTS.md open standard](https://kilo.ai/docs/customize/agents-md).
- Subdirectory `AGENTS.md` files override these rules within that subdirectory.
