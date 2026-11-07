// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package e2e drives the real gofi binary in a pseudo-terminal for end-to-end tests, the way a
// browser test drives a web page.
//
// Every file but this one is behind the e2e build tag, so go build, go test and task check
// leave the harness out. task e2e vets, lints and runs it:
//
//	go test -tags e2e -count=1 ./e2e/...
//
// # Harness
//
// [Build] compiles gofi with the e2e tag, which swaps the audio device for a null sink that
// pulls frames in real time. Playback then advances on machines without audio and plays nothing
// aloud. [Launch] gives gofi a [Sandbox] and runs [Options.Setup] in it. Then it starts gofi in a
// pseudo-terminal. In a sandbox, HOME, every XDG directory and the data directory are temporary.
// The environment holds nothing else but PATH and a session bus address that names a socket
// nothing listens on. The keyring library would otherwise find the desktop's bus by the user's
// ID, whatever XDG_RUNTIME_DIR says. An in-memory terminal emulator reads the output and answers
// gofi's terminal queries as a dark xterm would. A [Term] reads the screen as text with
// [Term.Screen] and [Term.Text], and colors and attributes with [Term.Cell]. [Term.Press],
// [Term.Type], [Term.Resize] and the mouse calls [Term.Click], [Term.DoubleClick], [Term.Drag],
// [Term.WheelUp] and [Term.WheelDown] act as a person would. They send the mouse as an xterm
// does in SGR mode. [Term.Wait] and [Term.WaitFor] wait for the screen. [Locate] finds the cell
// to click from the screen's text. [Term.Close] quits with ctrl+c and reports a panic or an exit
// with an error. It then reads every file of the sandbox, the log, the database and the caches
// among them. It reports [ErrLeak] when one holds a credential of the fakes or the secrets file's
// passphrase in plaintext. [Sandbox.Leaks] looks for others.
//
// Tests use [Start], whose [TUI] fails the test instead of returning errors and closes gofi
// when the test ends:
//
//	func TestAlbums(t *testing.T) {
//		tui := e2e.Start(t, e2e.Options{
//			Binary: binary, // from e2e.Build in TestMain
//			Setup: func(ctx context.Context, sb *e2e.Sandbox) error {
//				return e2e.SeedLibrary(ctx, sb, e2e.DefaultLibrary())
//			},
//			Width: 80, Height: 24,
//		})
//		tui.WaitFor(t, "Mezzanine", 20*time.Second)
//		tui.Press("/")
//		tui.Type("mezz")
//		tui.WaitFor(t, "Local 4", 10*time.Second)
//		tui.Snapshot("search") // kept with go test -artifacts
//	}
//
// # Fixtures
//
// [SeedLibrary] writes albums such as [fixture.DefaultLibrary] as silent WAV files with ID3v1 tags,
// minutes long. It indexes them with gofi local scan. [SeedCoverLibrary] writes albums as silent
// MP3 files whose ID3v2 tags hold a front cover in one color. [subsonictest.New] serves albums such as
// [fixture.RemoteLibrary] as a fake Subsonic server. [AddSubsonic] adds it with gofi auth init and gofi
// source add and keeps the credentials in an encrypted secrets file. gofi then asks for the
// file's passphrase on the terminal at start, which [Options.Passphrase] answers. [TUI.Answer]
// answers the prompts gofi asks later, while the TUI hands the terminal over.
// [Sandbox.InitSecrets] creates the file alone. [jellyfintest.New] serves albums as a fake Jellyfin
// server. It signs in with a password, or through Quick Connect once the test approves the code.
// [AddJellyfin] adds it with a password. [AddPlex] adds the server of a fake plex.tv, such as the
// one in package plextest. The e2e build of gofi reaches it at the address GOFI_E2E_PLEX_TV names
// in [Options.Env].
// [stationtest.New] serves a fake internet radio station that streams silent MP3 audio with ICY
// headers and metadata, and [AddStation] adds it with gofi radio add. [RadioBrowserEnv] points
// the binary at a fake radio-browser.info, such as the one package browsertest serves. It does so
// through a variable that only builds with the e2e tag read. [stationtest.NewHLS] serves a station
// that streams over HLS, a live playlist of silent MP3 segments whose ID3 tags name what is on
// air. [podcasttest.New] serves a podcast's feed and its episodes with byte ranges, and
// [AddPodcast] adds it with gofi podcast add. [LinkListenBrainz] links a fake ListenBrainz, such
// as the one listenbrainztest serves, with gofi scrobble listenbrainz login. It keeps the token
// in the secrets file. [ListenBrainzEnv] points the binary at the fake through a variable that
// only builds with the e2e tag read. [LinkLastfm] links a fake Last.fm that knows
// [lastfmtest.E2EAccount] with gofi scrobble lastfm login, and [LastfmEnv] points the binary at it.
//
// # Driver
//
// tools/tuidrive runs gofi the same way and reads [Drive] commands, one per line, from
// standard input or a FIFO. It prints the screen as text after each one:
//
//	printf 'wait Mezzanine 20s\nkeys /\ntype mezz\nwait Local\nresize 37 12\nquit\n' |
//		go run -tags e2e ./tools/tuidrive
//
// For an interactive session, start it on a FIFO and write commands to it as they come:
//
//	mkfifo /tmp/gofi.in
//	go run -tags e2e ./tools/tuidrive -in /tmp/gofi.in -subsonic Navidrome > /tmp/gofi.out &
//	echo 'keys ]' > /tmp/gofi.in
//	echo quit > /tmp/gofi.in
//
// Its flags are:
//   - -width and -height for the terminal.
//   - -library=false to start without the local library.
//   - -subsonic NAME to add the fake server.
//   - -binary to reuse a build.
//   - -keep to keep the sandbox for a look at the database and the log.
//
// # Limits
//
// The harness runs on Linux and macOS, where pseudo-terminals exist. The sandbox has no keyring,
// so credentials go to the encrypted secrets file. The tests create it with gofi auth init or
// through the TUI's No keyring available dialog. No test reaches an OS keyring that answers. The
// gofi binary is built without the race detector, which covers the harness only.
package e2e
