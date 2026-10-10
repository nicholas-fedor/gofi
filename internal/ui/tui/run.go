// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/app/metadata"
	"github.com/nicholas-fedor/gofi/internal/art"
	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/dirs"
	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/logging"
	"github.com/nicholas-fedor/gofi/internal/mpris"
	"github.com/nicholas-fedor/gofi/internal/notify"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/replaygain"
	"github.com/nicholas-fedor/gofi/internal/resume"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/sessionbus"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/httpx"
	"github.com/nicholas-fedor/gofi/internal/sources/local"
	"github.com/nicholas-fedor/gofi/internal/sources/radio"
	"github.com/nicholas-fedor/gofi/internal/sources/radio/browser"
	"github.com/nicholas-fedor/gofi/internal/stations"
)

// RunOptions configures [Run].
type RunOptions struct {
	// DataDir replaces the data directory when not empty.
	DataDir string
	// LogLevel is the lowest level written to the log file.
	LogLevel string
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
var _ CoverLoader = (*art.Cache)(nil)

// radioOptions returns what the Radio view's dialogs and Browse work with: the library admin,
// which keeps the stations, and the radio-browser.info client and the picks.
//
// Returns:
//   - RadioOptions: the options.
func (a *instanceAdmins) radioOptions() RadioOptions {
	return RadioOptions{Stations: a.library, Directory: a.radio.directory, Picks: a.radio.picks}
}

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

	covers, err := art.New(art.Options{Dir: sess.Dirs.Art(), Budget: 0, MissTTL: 0, Timeout: 0})
	if err != nil {
		return errors.Join(fmt.Errorf("open the art cache: %w", err), logFile.Close(), sess.Close())
	}

	err = runPlayer(log.WithContext(ctx), sess, covers, &log)

	// The player has stopped, so every fetch has lost its waiters and ends at once.
	covers.Wait()

	if err != nil {
		log.Error().Err(err).Msg("stopped")
	}

	return errors.Join(err, logFile.Close(), sess.Close())
}

// runPlayer opens the audio device and runs the controller, the saver and the TUI together,
// with the watch of the music folders, which rescans them once the TUI is up.
//
// Parameters:
//   - ctx: cancellation for the player.
//   - sess: the open session with the settings and the store.
//   - covers: the art cache, which the TUI draws covers from and the media controls show.
//   - log: the logger for background failures.
//
// Returns:
//   - error: the failure that stopped the player, or nil when the user quit.
func runPlayer(ctx context.Context, sess *session.Session, covers *art.Cache, log *zerolog.Logger) error {
	titles, streams, feed := radio.NewTitles(), radio.NewStreams(), scrobble.NewFeed()
	registry := localRegistry(titles, streams)
	conns, creds := registerRemote(ctx, sess, registry, log)

	ctrl, devices, err := newController(ctx, sess, registry)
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

	wg.Go(func() { saveQueue(ctx, ctrl, sess, log) })
	wg.Go(func() { forwardTitles(ctx, titles, ctrl) })
	wg.Go(func() { desktopStopped(log, "media controls", mpris.Run(ctx, ctrl, covers.Path, log)) })
	wg.Go(func() { desktopStopped(log, "notifications", notify.Run(ctx, ctrl, sess.Settings, log)) })
	wg.Go(scrobble.Start(ctx, ctrl, sess, creds, feed, log))
	wg.Go(func() { replaygain.Watch(ctx, sess.Settings, ctrl, log) })

	lineup := connectSources(sess.Store, conns, localInSearch(ctx, sess.Settings, log))
	sender := &programSender{program: nil}
	admins := newAdmins(sess, creds, registry, ctrl, devices.ff, sender.send, links)

	// The TUI follows the settings from before it reads them, so it misses no change.
	settingsChanges := sess.Settings.Changes(ctx)

	model, err := modelFromSettings(ctx, ctrl, sess, lineup, admins, &devices, covers, log)
	if err != nil {
		return errors.Join(err, closeRemote(ln))
	}

	program := tea.NewProgram(model, tea.WithContext(ctx))

	sender.program = program

	srv := ipc.NewServer(ctrl, storeLibrary{db: sess.Store}, sess.Settings, admins.keeper, log)

	wg.Go(func() { bridge(ctx, ctrl, feed.Reports(), program.Send) })
	wg.Go(func() { forwardSettings(ctx, sess.Settings, settingsChanges, program.Send, log) })
	wg.Go(func() { serveRemote(ctx, ln, srv, log) })
	wg.Go(func() { keepLibrary(ctx, sess.Settings, admins.library, program.Send, log) })

	_, err = program.Run()

	return runError(err)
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

	registry.Register(local.Name, &local.Source{})
	registry.Register(radio.Name, stationSource)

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
//     keep what the first run picks and the stations the Radio view changes, and hold the
//     radio-browser.info client the Radio view's Browse asks.
//   - devices: the ffmpeg decoder, nil when ffmpeg is not installed, and the audio output.
//   - covers: loads the album covers the model draws.
//   - log: the logger the model writes to.
//
// Returns:
//   - *Model: the root model, which shows the first run when gofi has no music folders and no
//     servers.
//   - error: the theme or settings failure.
func modelFromSettings(
	ctx context.Context, ctrl *playback.Controller, sess *session.Session, lineup []Source, admins *instanceAdmins,
	devices *playerDevices, covers CoverLoader, log *zerolog.Logger,
) (*Model, error) {
	themes, err := loadThemes(sess.Dirs.Themes(), log)
	if err != nil {
		return nil, err
	}

	name, err := sess.Settings.Get(ctx, "ui.theme")
	if err != nil {
		return nil, fmt.Errorf("read theme: %w", err)
	}

	appearance, err := sess.Settings.Get(ctx, "ui.appearance")
	if err != nil {
		return nil, fmt.Errorf("read appearance: %w", err)
	}

	mouse, err := sess.Settings.Bool(ctx, "ui.mouse")
	if err != nil {
		return nil, fmt.Errorf("read mouse: %w", err)
	}

	welcome, err := welcomeDue(ctx, sess.Settings, lineup)
	if err != nil {
		return nil, err
	}

	admin := admins.accounts

	return NewModel(ctx, ctrl, &Options{
		Sources:    lineup,
		Themes:     themes,
		Theme:      name.Text,
		Appearance: appearance.Text,
		Mouse:      mouse,
		Log:        *log,
		Store:      sess.Store,
		Covers:     covers,
		FFmpeg:     devices.ff,
		Output:     devices.output,
		Settings:   sess.Settings,
		Admin:      admin,
		Adder:      admin,
		Secrets:    admin,
		ThemeFiles: themeFiles{dir: sess.Dirs.Themes()},
		Jellyfin:   admin,
		Plex:       admin,
		Setup:      admins.library,
		Hooks:      SettingsHooks{Scanner: admins.keeper, Scrobble: admin, Desktop: notify.Probe, Dirs: sess.Dirs},
		Radio:      admins.radioOptions(),
		Folder:     homeShort(dirs.Music()),
		Welcome:    welcome,
	}), nil
}

// saveQueue saves the queue as it changes until ctx is canceled, and once more then.
//
// Parameters:
//   - ctx: cancellation for the saver.
//   - ctrl: the controller whose queue is saved.
//   - sess: the session whose store holds the saved queue.
//   - log: the logger for save failures.
func saveQueue(ctx context.Context, ctrl *playback.Controller, sess *session.Session, log *zerolog.Logger) {
	err := resume.Run(ctx, ctrl, sess.Store, resume.DefaultInterval)
	if err != nil {
		log.Error().Err(err).Msg("could not save the queue")
	}
}

// followStations runs what follows the stations on wg until ctx is canceled: the fill of each
// station's unknown details from what its stream reports as it opens, and the clicks that tell
// radio-browser.info of each start of a station picked from it, added or played from Browse. The
// client names gofi and its version as the CLI's does, and finds the directory's servers at its
// first request: the first such start, or the first query of Browse once it opens, so a run that
// does neither never reaches the directory.
//
// Parameters:
//   - ctx: cancellation for both.
//   - wg: tracks the goroutines.
//   - sess: the session whose store holds the stations.
//   - streams: the report box the radio source fills.
//   - ctrl: the controller that takes the reports and whose plays count.
//   - log: the logger for fills and clicks that fail.
//
// Returns:
//   - radioLinks: the client and the picks, which Browse shares.
func followStations(
	ctx context.Context, wg *sync.WaitGroup, sess *session.Session, streams *radio.Streams,
	ctrl *playback.Controller, log *zerolog.Logger,
) radioLinks {
	links := radioLinks{directory: browser.NewDefault(metadata.GetInfo().Version), picks: stations.NewPicks()}

	wg.Go(func() { stations.ForwardStreams(ctx, sess.Store, streams, ctrl, log) })
	wg.Go(func() { stations.SendClicks(ctx, sess.Store, ctrl, links.directory, links.picks, log) })

	return links
}

// desktopStopped logs why a desktop integration stopped, if it failed. A session without a bus
// is logged at Info, because gofi runs on without the integration.
//
// Parameters:
//   - log: the logger.
//   - integration: names the integration, such as media controls.
//   - err: what the integration's Run returned.
func desktopStopped(log *zerolog.Logger, integration string, err error) {
	if err == nil {
		return
	}

	if errors.Is(err, sessionbus.ErrUnreachable) {
		log.Info().Err(err).Str("integration", integration).Msg("desktop integration is off")

		return
	}

	log.Warn().Err(err).Str("integration", integration).Msg("desktop integration stopped")
}
