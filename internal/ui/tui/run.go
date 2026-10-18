// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/covers"
	"github.com/nicholas-fedor/gofi/internal/desktop/notify"
	"github.com/nicholas-fedor/gofi/internal/dirs"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/library/history"
	"github.com/nicholas-fedor/gofi/internal/library/podcasts"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/logging"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/local"
	"github.com/nicholas-fedor/gofi/internal/sources/radio"
	"github.com/nicholas-fedor/gofi/internal/sources/radio/browser"
	"github.com/nicholas-fedor/gofi/internal/sources/soundcloud"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/ytdlp"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/artwork"
)

// RunOptions configures [Run].
type RunOptions struct {
	// Connector builds the music servers of the user's accounts.
	Connector accounts.Connector
	// DataDir replaces the data directory when not empty.
	DataDir string
	// LogLevel is the lowest level written to the log file.
	LogLevel string
}

// playerSources are what the player plays from, registered before the TUI takes the screen.
type playerSources struct {
	// creds is the secrets store startup opened, or nil.
	creds secrets.Store
	// registry opens the queue's items from every source.
	registry *sources.Registry
	// pods are the podcasts.
	pods *podcasts.Library
	// connector builds the music servers, which the add flows enlist in the registry.
	connector accounts.Connector
	// conns are the music servers the user added.
	conns []accounts.Connection
	// videos are the YouTube and SoundCloud sources.
	videos youtubeSet
}

// playerDevices are what the controller plays through, which the TUI shows: the ffmpeg decoder
// and the audio output.
type playerDevices struct {
	// ff is the ffmpeg decoder, or nil when ffmpeg is not installed.
	ff *audio.FFmpeg
	// output is what the audio output plays through.
	output audio.Device
}

// radioLinks are what the Radio view's Browse shares with the clicks that follow its plays: the
// radio-browser.info client, and the stations played straight from it.
type radioLinks struct {
	// directory is the radio-browser.info client, which finds its servers at its first request.
	directory *browser.Client
	// picks are the stations played from Browse without being added.
	picks *stations.Picks
}

// streamBuffer is how far the audio output reads ahead of the device.
const streamBuffer = 150 * time.Millisecond

// The art cache loads the covers the TUI draws.
var _ artwork.CoverLoader = (*covers.Cache)(nil)

// Run owns a data directory and runs the TUI until the user quits or ctx is canceled. The saved
// queue is restored stopped, with the current entry at its saved position for play to resume
// from, and saved again on the way out. The album covers are kept in the art cache, whose
// fetches in flight end before the session closes.
//
// Parameters:
//   - ctx: cancellation for the whole run.
//   - opts: the data directory override and the log level.
//
// Returns:
//   - error: the failures of the run and of closing the log and the session, joined.
func Run(ctx context.Context, opts RunOptions) error {
	sess, err := session.Open(ctx, opts.DataDir)
	if err != nil {
		return fmt.Errorf("start player: %w", err)
	}

	log, logFile, err := logging.Open(filepath.Join(sess.Dirs.State, "gofi.log"), opts.LogLevel)
	if err != nil {
		return errors.Join(err, sess.Close())
	}

	log.Info().Str("data", sess.Dirs.Data).Msg("starting")

	if tightened := sess.Store.Tightened(); len(tightened) > 0 {
		log.Info().Strs("files", tightened).Msg("made the database files readable by the owner only")
	}

	coverCache, err := covers.New(covers.Options{Dir: sess.Dirs.Art(), Budget: 0, MissTTL: 0, Timeout: 0})
	if err != nil {
		return errors.Join(fmt.Errorf("open the art cache: %w", err), logFile.Close(), sess.Close())
	}

	// Libraries that print with the standard logger would draw over the TUI.
	stopStd := logging.CaptureStd(ctx, &log)

	err = runPlayer(log.WithContext(ctx), sess, coverCache, opts.Connector, &log)

	// The player has stopped, so every fetch has lost its waiters and ends at once.
	coverCache.Wait()
	stopStd()

	if err != nil {
		log.Error().Err(err).Msg("stopped")
	}

	return errors.Join(err, logFile.Close(), sess.Close())
}

// runPlayer opens the audio device and runs the controller, the saver and the TUI together,
// with the watch of the music folders, which rescans them once the TUI is up, and the recorder of
// the plays, which tells the TUI of each.
//
// Parameters:
//   - ctx: cancellation for the player.
//   - sess: the open session with the settings and the store.
//   - coverCache: the art cache, which the TUI draws covers from and the media controls show.
//   - connector: builds the music servers of the user's accounts.
//   - log: the logger for background failures.
//
// Returns:
//   - error: the failure that stopped the player, or nil when the user quit.
func runPlayer(
	ctx context.Context, sess *session.Session, coverCache *covers.Cache, connector accounts.Connector,
	log *zerolog.Logger,
) error {
	titles, streams, feed := radio.NewTitles(), radio.NewStreams(), scrobble.NewFeed()
	srcs := registerSources(ctx, sess, localRegistry(titles, streams), connector, log)

	ctrl, devices, err := newController(ctx, sess, srcs.registry, srcs.pods)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithCancel(ctx)

	var wg sync.WaitGroup

	// Cancel before waiting, so every goroutine below sees the shutdown.
	defer wg.Wait()
	defer cancel()

	wg.Go(func() { superviseController(ctx, ctrl, log) })

	err = restore(ctx, ctrl, sess)
	if err != nil {
		log.Warn().Err(err).Msg("could not restore the saved queue")
	}

	// The socket is bound from the start, so a command sent while the TUI starts waits to be
	// answered rather than finding no gofi. The server starts with the TUI, which shows the
	// changes the commands make.
	ln := listenRemote(ctx, sess, log)
	links := followStations(ctx, &wg, sess, streams, ctrl, log)

	followers := playerFollowers{
		sess: sess, ctrl: ctrl, titles: titles, covers: coverCache, srcs: &srcs, feed: feed, log: log,
	}
	followers.follow(ctx, &wg)

	lineup := srcs.lineup(ctx, sess, log)
	sender := &programSender{program: nil}
	admins := newAdmins(sess, &srcs, ctrl, devices.ff, sender.send, links, log)

	// The TUI follows the settings from before it reads them, so it misses no change.
	settingsChanges := sess.Settings.Changes(ctx)

	model, err := modelFromSettings(ctx, ctrl, sess, lineup, admins, &devices, coverCache, log)
	if err != nil {
		return errors.Join(err, closeRemote(ln))
	}

	program := tea.NewProgram(model, tea.WithContext(ctx))

	sender.program = program

	srv := newServer(ctrl, sess, srcs.videos, admins, srcs.pods, log)

	wg.Go(func() { bridge(ctx, ctrl, feed.Reports(), program.Send) })
	wg.Go(func() { forwardSettings(ctx, sess.Settings, settingsChanges, program.Send, log) })
	wg.Go(func() { serveRemote(ctx, ln, srv, log) })
	wg.Go(func() { watchLibrary(ctx, sess.Settings, admins.library, program.Send, log) })
	wg.Go(func() { history.Follow(ctx, ctrl, admins.history, log) })

	final, err := program.Run()
	farewell(final)

	return runError(err)
}

// newServer returns the IPC server of the running gofi, with its podcasts, its playlists, its
// favorites and its history, which it changes through the libraries the TUI lists them from.
//
// Parameters:
//   - ctrl: the controller the commands drive.
//   - sess: the open session with the settings and the store.
//   - videos: the YouTube sources, whose links gofi play takes.
//   - admins: the source keeper the commands change sources through, and the keepers of gofi's
//     own playlists, of the favorites and of the history.
//   - pods: the podcasts.
//   - log: the logger for the server's failures.
//
// Returns:
//   - *ipc.Server: the server, not yet serving.
func newServer(
	ctrl *playback.Controller, sess *session.Session, videos youtubeSet, admins *instanceAdmins,
	pods *podcasts.Library, log *zerolog.Logger,
) *ipc.Server {
	items := ipc.Resolvers{
		PathResolver:    local.NewCatalog(sess.Store, sources.LocalKey),
		StationResolver: admins.stationKeeper,
		LinkResolver:    videos.paste,
	}
	srv := ipc.NewServer(ctrl, items, sess.Settings, admins.keeper, log)
	srv.UsePodcasts(pods)
	srv.UsePlaylists(admins.playlists)
	srv.UseFavoritesAndHistory(admins.favorites, admins.history)

	return srv
}

// farewell deletes the kitty graphics images the TUI uploaded, which live in the terminal until
// deleted. The screen is the shell's again by then, so the deletes are all gofi writes to it.
//
// Parameters:
//   - final: the model the program ended with.
func farewell(final tea.Model) {
	if done, ok := final.(*Model); ok {
		_, _ = os.Stdout.WriteString(done.Farewell()) //nolint:errcheck // Nothing is left to report to.
	}
}

// registerSources registers every source the player plays from: the music servers, the YouTube
// and SoundCloud sources and the podcasts, beside the local files and the radio registry holds.
// It runs before the TUI takes the screen, so the secrets file can ask for its passphrase on
// the terminal.
//
// Parameters:
//   - ctx: bounds the queries and credential reads.
//   - sess: the session with the sources and the secrets settings.
//   - registry: the registry of the local files and the radio, which takes the other sources.
//   - connector: builds the music servers.
//   - log: the logger for failures.
//
// Returns:
//   - playerSources: the sources.
func registerSources(
	ctx context.Context, sess *session.Session, registry *sources.Registry, connector accounts.Connector,
	log *zerolog.Logger,
) playerSources {
	openSecrets := func(ctx context.Context) (secrets.Store, error) {
		return sess.Secrets(ctx, secrets.TerminalAsker(os.Stdin, os.Stderr))
	}
	conns, creds := connector.Start(ctx, sess.Store, openSecrets, registry, httpx.NewClient(), log)
	videos := registerVideos(ctx, sess, registry, creds, log)
	pods, creds := registerPodcasts(ctx, sess, registry, creds, log)

	return playerSources{
		creds: creds, registry: registry, pods: pods, connector: connector, conns: conns, videos: videos,
	}
}

// lineup returns the sources the TUI lists: the local files, the music servers, and the YouTube
// and SoundCloud sources.
//
// Parameters:
//   - ctx: bounds the settings read.
//   - sess: the session with the store and the settings.
//   - log: the logger for failures.
//
// Returns:
//   - []Source: the sources, in the sidebar's order.
func (s *playerSources) lineup(ctx context.Context, sess *session.Session, log *zerolog.Logger) []Source {
	return withServices(connectSources(sess.Store, s.conns, localInSearch(ctx, sess.Settings, log)), s.videos.list)
}

// registerVideos registers a YouTube source for every YouTube account, as [youtube.Register]
// does, through the yt-dlp on the PATH, with the secrets store startup opened for a Google
// account's client and sign-in, and a SoundCloud source for every SoundCloud account, as
// [soundcloud.Register] does, which the lineup lists after the YouTube sources.
//
// Parameters:
//   - ctx: bounds the query and the credential reads.
//   - sess: the session with the accounts.
//   - registry: receives the sources.
//   - creds: the secrets store startup opened, or nil.
//   - log: the logger for a missing yt-dlp.
//
// Returns:
//   - youtubeSet: the YouTube and SoundCloud sources, and the first YouTube source that plays,
//     which plays links.
func registerVideos(
	ctx context.Context, sess *session.Session, registry *sources.Registry, creds secrets.Store, log *zerolog.Logger,
) youtubeSet {
	client, links := httpx.NewClient(), youtube.NewLinkHolder()

	videos := youtube.Register(ctx, sess.Store, registry, &youtube.RegisterOptions{
		Creds: creds, Find: ytdlp.FindRunner, HTTP: client, Links: links,
	}, log)
	tracks := soundcloud.Register(ctx, sess.Store, registry, creds, client, log)

	return youtubeSet{paste: links, list: append(youtubeSources(videos), soundcloudSources(tracks)...)}
}

// localRegistry returns the sources that need no account: the local files, and internet radio,
// which reports what each station says is on air to titles and what it says about its stream to
// streams.
//
// Parameters:
//   - titles: receives the stations' titles.
//   - streams: receives what the stations say about their streams.
//
// Returns:
//   - *sources.Registry: the registry, which takes the remote sources next.
func localRegistry(titles *radio.Titles, streams *radio.Streams) *sources.Registry {
	registry := sources.NewRegistry()

	// The radio source reads the report box on the controller's goroutine, so it takes the box
	// before the controller runs.
	stationSource := radio.NewSource(httpx.NewClient(), titles)
	stationSource.UseStreams(streams)

	registry.Register(sources.LocalKey, &local.Source{})
	registry.Register(sources.RadioKey, stationSource)

	return registry
}

// runError turns the program's exit error into the run's result. A killed program is the normal
// quit path, unless bubbletea killed it after recovering from a panic, which fails the run.
//
// Parameters:
//   - err: the error [tea.Program.Run] returned, or nil.
//
// Returns:
//   - error: nil for a clean quit, or the wrapped failure.
func runError(err error) error {
	if err == nil || (errors.Is(err, tea.ErrProgramKilled) && !errors.Is(err, tea.ErrProgramPanic)) {
		return nil
	}

	return fmt.Errorf("run tui: %w", err)
}

// modelFromSettings builds the root model from the settings.
//
// Parameters:
//   - ctx: cancellation for the settings reads, the model's controller calls and its requests
//     to the sources.
//   - ctrl: the controller the model drives.
//   - sess: the session with the settings.
//   - lineup: the sources the model browses, in display order.
//   - admins: change the sources the Sources view lists, add the servers the add flows ask for,
//     keep what the first run picks and the stations the Radio view changes, hold the
//     radio-browser.info client the Radio view's Browse asks, and keep gofi's own playlists, the
//     favorites and the history, which the Playlists view lists.
//   - devices: the ffmpeg decoder, nil when ffmpeg is not installed, and the audio output.
//   - coverCache: loads the album covers the model draws.
//   - log: the logger the model writes to.
//
// Returns:
//   - *Model: the root model, which shows the first run when gofi has no music folders and no
//     servers.
//   - error: the theme or settings failure.
func modelFromSettings(
	ctx context.Context, ctrl *playback.Controller, sess *session.Session, lineup []Source, admins *instanceAdmins,
	devices *playerDevices, coverCache artwork.CoverLoader, log *zerolog.Logger,
) (*Model, error) {
	themes, err := loadThemes(sess.Dirs.Themes(), log)
	if err != nil {
		return nil, err
	}

	ui, err := readInterface(ctx, sess.Settings)
	if err != nil {
		return nil, err
	}

	welcome, err := welcomeDue(ctx, sess.Settings, lineup)
	if err != nil {
		return nil, err
	}

	return NewModel(ctx, ctrl, &Options{
		Sources:    lineup,
		Playlists:  admins.playlists.Library,
		Favorites:  admins.favorites.Library,
		History:    admins.history.Log,
		Themes:     themes,
		Theme:      ui.theme,
		Appearance: ui.appearance,
		Mouse:      ui.mouse,
		CoverArt:   ui.coverArt,
		Log:        *log,
		Store:      sess.Store,
		Covers:     coverCache,
		FFmpeg:     devices.ff,
		Output:     devices.output,
		Settings:   sess.Settings,
		Admin: struct {
			*accounts.Manager
			*local.Indexer
			*session.Session
		}{Manager: admins.accounts, Indexer: admins.library, Session: sess},
		Subsonic:   admins.subsonic,
		Secrets:    admins.secrets,
		ThemeFiles: theme.NewKeeper(sess.Dirs.Themes()),
		Jellyfin:   admins.jellyfin,
		Plex:       admins.plex,
		YouTube:    youtubeAdmin{Manager: admins.youtube},
		SoundCloud: soundcloudAdmin{Manager: admins.soundcloud},
		Setup: struct {
			*local.Indexer
			*stations.Library
		}{Indexer: admins.library, Library: admins.stations},
		Hooks: SettingsHooks{
			Scanner: admins.library, Scrobble: admins.scrobble, Desktop: notify.Probe, Dirs: sess.Dirs,
		},
		Radio:   admins.radioOptions(),
		Folder:  format.HomePath(dirs.Music()),
		Welcome: welcome,
	}), nil
}
