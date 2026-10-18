// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"fmt"
	"net"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/history"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/gofi"
	"github.com/nicholas-fedor/gofi/internal/sources/jellyfin"
	"github.com/nicholas-fedor/gofi/internal/sources/local"
	"github.com/nicholas-fedor/gofi/internal/sources/plex"
	"github.com/nicholas-fedor/gofi/internal/sources/soundcloud"
	"github.com/nicholas-fedor/gofi/internal/sources/subsonic"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/ytdlp"
	sourcesview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/sources"
)

// instanceAdmins change what the running gofi keeps, for the TUI's views and flows and for the
// commands that reach it over its socket alike.
type instanceAdmins struct {
	// accounts lists, removes and puts in search the sources, for the Sources view, and finds,
	// names and registers the sources the managers of each kind add.
	accounts *accounts.Manager
	// subsonic adds, signs in to again and edits the Subsonic servers.
	subsonic *subsonic.Manager
	// jellyfin adds, signs in to again and edits the Jellyfin servers.
	jellyfin *jellyfin.Manager
	// plex links, links again and renames the Plex servers.
	plex *plex.Manager
	// youtube adds, signs in to again and edits the YouTube sources.
	youtube *youtube.Manager
	// soundcloud adds, signs in to again and renames the SoundCloud sources.
	soundcloud *soundcloud.Manager
	// secrets holds the secrets store the flows keep credentials in, and keeps them in the
	// encrypted secrets file once the user picks it.
	secrets *secrets.Holder
	// scrobble links and unlinks ListenBrainz and Last.fm for the Settings view.
	scrobble *scrobble.Linker
	// library keeps the music folders and scans them for the first run, the Settings view, the
	// commands and the watch of the folders, telling the TUI how the scans go.
	library *local.Indexer
	// stations keeps the stations the Radio view and the first run change.
	stations *stations.Library
	// stationKeeper makes the changes the gofi radio commands ask for over the socket, telling
	// the TUI of each, and finds the stations gofi play names.
	stationKeeper *stations.Keeper
	// keeper makes the changes the commands ask for over the socket, telling the TUI of each.
	keeper ipc.Keepers
	// radio is the radio-browser.info client and the stations played from Browse.
	radio radioLinks
	// playlists keeps gofi's own playlists for the commands, telling the TUI of each change, through
	// the library the Playlists view lists them from.
	playlists playlists.Keeper
	// favorites keeps the favorites for the commands, telling the TUI of each change, through the
	// library the views mark their rows from.
	favorites favorites.Keeper
	// history keeps the plays for the commands and the follower of the plays, telling the TUI of
	// each change, through the log the Playlists view lists them from.
	history history.Keeper
}

// programSender hands messages to the program, which is made after the admins that send them.
// The program runs only once it is named, so no message is sent before it can take it.
type programSender struct {
	// program is the program, once it is made.
	program *tea.Program
}

// The holder of the source that plays links resolves the links the commands name, and the
// search picker puts the sources they name in search.
var (
	_ ipc.LinkResolver = (*youtube.LinkHolder)(nil)
	_ ipc.SourcePicker = (*accounts.SearchPicker)(nil)
)

// newAdmins returns the admins of the running gofi: the manager of its sources and the managers
// of each kind of source, the holder of its secrets store, the scrobble linker, the indexer of
// its music folders, the library and the keeper of its stations, the keepers of the changes the
// commands ask for, which tell the TUI of each, and the keepers of gofi's own playlists, of the
// favorites and of the history, which tell the TUI of each change too. gofi's own playlists join
// the registry as the gofi source.
//
// Parameters:
//   - sess: the session with the settings and the store.
//   - srcs: the sources startup registered. Their registry receives the playback source of each
//     source the add flows add, built with their connector, and the gofi source of gofi's own
//     playlists. Their secrets store, or nil, holds the credentials, and the first YouTube
//     source the add flow adds plays links while none does.
//   - ctrl: the controller, whose queue loses the songs of a removed source.
//   - ff: the ffmpeg decoder, which the scans read lengths with, or nil.
//   - send: hands the keepers' messages to the TUI, such as [tea.Program.Send].
//   - radio: the radio-browser.info client and the stations played from Browse.
//   - log: the logger for what the rescans of the music folders found.
//
// Returns:
//   - *instanceAdmins: the admins.
func newAdmins(
	sess *session.Session, srcs *playerSources, ctrl *playback.Controller, ff *audio.FFmpeg, send func(tea.Msg),
	radio radioLinks, log *zerolog.Logger,
) *instanceAdmins {
	creds := secrets.NewHolder(srcs.creds, openSecretsLater(sess), useSecretsFileLater(sess))
	client := httpx.NewClient()
	accts := accounts.NewManager(&accounts.ManagerOptions{
		Registry: srcs.registry, Queue: ctrl, Creds: creds, HTTP: client, DB: sess.Store, Settings: sess.Settings,
		Connector: srcs.connector,
	})
	admins := &instanceAdmins{
		secrets:  creds,
		scrobble: scrobble.NewLinker(sess.Store, creds, scrobble.DefaultEndpoints(), client),
		accounts: accts,
		subsonic: subsonic.NewManager(accts),
		jellyfin: jellyfin.NewManager(accts),
		plex:     plex.NewManager(accts, plex.TVBase()),
		youtube: youtube.NewManager(accts, &youtube.ManagerOptions{
			Find: ytdlp.FindRunner, Probe: ytdlp.Probe, Links: srcs.videos.paste, Poll: 0,
		}),
		soundcloud: soundcloud.NewManager(accts, soundcloud.ListenAddress),
		library: local.NewIndexer(&local.IndexerOptions{
			DB: sess.Store, Settings: sess.Settings, FFmpeg: ff, Log: log,
			Progress: func(percent int, running bool) { send(scanProgressMsg{percent: percent, running: running}) },
			Scanned:  func(changed bool) { send(libraryScannedMsg{err: nil, changed: changed}) },
		}),
		stations:      stations.NewLibrary(sess.Store, nil),
		stationKeeper: stations.NewKeeper(sess.Store, func() { send(stationsChangedMsg{}) }),
		keeper:        ipc.Keepers{SourcePicker: nil, StationKeeper: nil, LibraryScanner: nil},
		radio:         radio,
		playlists:     playlists.NewKeeper(playlists.NewLibrary(sess.Store), func() { send(playlistsChangedMsg{}) }),
		favorites:     favorites.NewKeeper(favorites.NewLibrary(sess.Store), func() { send(favoritesChangedMsg{}) }),
		history:       history.NewKeeper(history.NewLog(sess.Store), func() { send(historyChangedMsg{}) }),
	}

	srcs.registry.Register(sources.PlaylistsKey, gofi.NewSource(admins.playlists.Library))

	admins.keeper = ipc.Keepers{
		SourcePicker: accounts.NewSearchPicker(accts, func(key string, on bool) {
			send(sourcesview.SearchMsg{Err: nil, Key: key, On: on})
		}),
		StationKeeper:  admins.stationKeeper,
		LibraryScanner: admins.library,
	}

	return admins
}

// closeRemote closes the socket of a gofi that stops before it serves it.
//
// Parameters:
//   - ln: the socket, or nil when it could not be bound.
//
// Returns:
//   - error: the close failure, or nil.
func closeRemote(ln net.Listener) error {
	if ln == nil {
		return nil
	}

	err := ln.Close()
	if err != nil {
		return fmt.Errorf("close the socket: %w", err)
	}

	return nil
}

// listenRemote binds the session's socket, for the gofi commands to reach the running gofi.
// Playback carries on without remote control when the socket cannot be bound.
//
// Parameters:
//   - ctx: bounds binding the socket.
//   - sess: the session whose directories name the socket.
//   - log: the logger for the bind failure.
//
// Returns:
//   - [net.Listener]: the socket, or nil when it could not be bound.
func listenRemote(ctx context.Context, sess *session.Session, log *zerolog.Logger) net.Listener {
	ln, err := ipc.Listen(ctx, sess.Dirs.Socket())
	if err != nil {
		log.Warn().Err(err).Msg("remote control is off")

		return nil
	}

	return ln
}

// openSecretsLater returns how the Sources view and the add flows open the secrets store when
// startup did not, because no server was added yet: the store the settings name, opened
// without asking for anything, since the TUI holds the terminal. The secrets file, which needs
// its passphrase, fails closed with [secrets.ErrLocked] then.
//
// Parameters:
//   - sess: the session with the secrets settings.
//
// Returns:
//   - func(context.Context) (secrets.Store, error): opens the store.
func openSecretsLater(sess *session.Session) func(ctx context.Context) (secrets.Store, error) {
	locked := func(string) secrets.Prompter {
		return func(context.Context) (secrets.Secret, error) { return secrets.Secret{}, secrets.ErrLocked }
	}

	return func(ctx context.Context) (secrets.Store, error) {
		return sess.Secrets(ctx, locked)
	}
}

// serveRemote answers gofi commands on the socket until ctx is canceled. The commands change the
// session's own settings, so every watcher of them hears of the change, and the sources in
// search, the stations and the index through the running gofi's keepers, which tell the TUI.
//
// Parameters:
//   - ctx: cancellation for the server.
//   - ln: the socket, or nil when it could not be bound, which serves nothing.
//   - srv: the server.
//   - log: the logger for server failures.
func serveRemote(ctx context.Context, ln net.Listener, srv *ipc.Server, log *zerolog.Logger) {
	if ln == nil {
		return
	}

	err := srv.Serve(ctx, ln)
	if err != nil {
		log.Error().Err(err).Msg("remote control stopped")
	}
}

// send hands a message to the program.
//
// Parameters:
//   - msg: the message.
func (p *programSender) send(msg tea.Msg) {
	p.program.Send(msg)
}

// useSecretsFileLater returns how the No keyring available dialog keeps credentials in the
// encrypted secrets file while the TUI runs: through the session, which creates the file or
// unlocks it and saves the choice.
//
// Parameters:
//   - sess: the session with the secrets settings and the file's path.
//
// Returns:
//   - func(context.Context, secrets.Asker) (secrets.Store, error): creates or unlocks the file.
func useSecretsFileLater(sess *session.Session) func(ctx context.Context, ask secrets.Asker) (secrets.Store, error) {
	opts := secrets.FileOptions{WorkFactor: 0}

	return func(ctx context.Context, ask secrets.Asker) (secrets.Store, error) {
		return sess.UseSecretsFile(ctx, ask, opts)
	}
}

// superviseController runs the playback controller until ctx is canceled, and logs why it stopped
// if it failed.
//
// Parameters:
//   - ctx: cancellation for the controller.
//   - ctrl: the controller.
//   - log: the logger for the failure.
func superviseController(ctx context.Context, ctrl *playback.Controller, log *zerolog.Logger) {
	err := ctrl.Run(ctx)
	if err != nil {
		log.Error().Err(err).Msg("controller stopped")
	}
}

// radioOptions returns what the Radio view's dialogs and Browse work with: the stations library,
// and the radio-browser.info client and the picks.
//
// Returns:
//   - RadioOptions: the options.
func (a *instanceAdmins) radioOptions() RadioOptions {
	return RadioOptions{Stations: a.stations, Directory: a.radio.directory, Picks: a.radio.picks}
}
