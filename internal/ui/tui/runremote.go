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
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/gofi"
	"github.com/nicholas-fedor/gofi/internal/sources/plex"
	"github.com/nicholas-fedor/gofi/internal/sources/soundcloud"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/ytdlp"
)

// instanceAdmins change what the running gofi keeps, for the TUI's views and flows and for the
// commands that reach it over its socket alike.
type instanceAdmins struct {
	// accounts changes the sources and adds the servers.
	accounts *accountAdmin
	// library keeps the music folders and the stations, and scans the folders.
	library *libraryAdmin
	// keeper makes the changes the commands ask for over the socket, and scans the folders for
	// the Settings view, telling the TUI of each.
	keeper *instanceKeeper
	// radio is the radio-browser.info client and the stations played from Browse.
	radio radioLinks
	// playlists keeps gofi's own playlists for the commands, telling the TUI of each change, through
	// the library the Playlists view lists them from.
	playlists playlistWrites
	// favorites keeps the favorites for the commands, telling the TUI of each change, through the
	// library the views mark their rows from.
	favorites favoriteWrites
	// history keeps the plays for the commands and the follower of the plays, telling the TUI of
	// each change, through the log the Playlists view lists them from.
	history historyWrites
}

// programSender hands messages to the program, which is made after the admins that send them.
// The program runs only once it is named, so no message is sent before it can take it.
type programSender struct {
	// program is the program, once it is made.
	program *tea.Program
}

// newAdmins returns the admins of the running gofi: the account admin of its sources, the
// library admin of its music folders and stations, the keeper of the changes the commands and
// the Settings view ask for, which tells the TUI of each, and the keepers of gofi's own
// playlists, of the favorites and of the history, which tell the TUI of each change too. gofi's
// own playlists join the registry as the gofi source.
//
// Parameters:
//   - sess: the session with the settings and the store.
//   - srcs: the sources startup registered. Their registry receives the playback source of each
//     source the add flows add, built with their connector, and the gofi source of gofi's own
//     playlists. Their secrets store, or nil, holds the credentials, and the first YouTube
//     source the add flow adds plays links while none does.
//   - ctrl: the controller, whose queue loses the songs of a removed source.
//   - ff: the ffmpeg decoder, which the scans read lengths with, or nil.
//   - send: hands the keeper's messages to the TUI, such as [tea.Program.Send].
//   - radio: the radio-browser.info client and the stations played from Browse.
//
// Returns:
//   - *instanceAdmins: the admins.
func newAdmins(
	sess *session.Session, srcs *playerSources, ctrl *playback.Controller, ff *audio.FFmpeg, send func(tea.Msg),
	radio radioLinks,
) *instanceAdmins {
	admins := &instanceAdmins{
		accounts: newAccountAdmin(&adminDeps{
			creds: srcs.creds, open: openSecretsLater(sess), registry: srcs.registry, connector: srcs.connector,
			http: httpx.NewClient(), queue: ctrl,
			db: sess.Store, cfg: sess.Settings, keepFile: useSecretsFileLater(sess), plexTV: plex.TVBase(),
			scrobble: scrobble.DefaultEndpoints(), lastfmPoll: lastfmPollEvery,
			videos:           videoTools{find: ytdlp.FindRunner, probe: ytdlp.Probe, paste: srcs.videos.paste, poll: 0},
			soundcloudListen: soundcloud.ListenAddress,
		}),
		library:   newLibraryAdmin(sess.Store, sess.Settings, ff),
		keeper:    nil,
		radio:     radio,
		playlists: playlistWrites{Library: playlists.NewLibrary(sess.Store), send: send},
		favorites: favoriteWrites{Library: favorites.NewLibrary(sess.Store), send: send},
		history:   historyWrites{Log: history.NewLog(sess.Store), send: send},
	}

	srcs.registry.Register(sources.PlaylistsKey, gofi.NewSource(admins.playlists.Library))

	admins.keeper = &instanceKeeper{accounts: admins.accounts, library: admins.library, send: send}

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

// serveRemote answers gofi commands on the socket until ctx is canceled. The commands change the
// session's own settings, so every watcher of them hears of the change, and the sources in
// search, the stations and the index through the TUI's admins, which tell the TUI.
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

// radioOptions returns what the Radio view's dialogs and Browse work with: the library admin,
// which keeps the stations, and the radio-browser.info client and the picks.
//
// Returns:
//   - RadioOptions: the options.
func (a *instanceAdmins) radioOptions() RadioOptions {
	return RadioOptions{Stations: a.library, Directory: a.radio.directory, Picks: a.radio.picks}
}
