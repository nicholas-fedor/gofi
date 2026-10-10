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
	"github.com/nicholas-fedor/gofi/internal/sources/plex"
	"github.com/nicholas-fedor/gofi/internal/sources/radio"
	"github.com/nicholas-fedor/gofi/internal/stations"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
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

// streamBuffer is how far the audio output reads ahead of the device.
const streamBuffer = 150 * time.Millisecond

// The art cache loads the covers the TUI draws.
var _ CoverLoader = (*art.Cache)(nil)

// Run owns a data directory and runs the TUI until the user quits or ctx is canceled. The saved
// queue is restored paused, and saved again on the way out. The album covers are kept in the
// art cache, whose fetches in flight end before the session closes.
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

// runPlayer opens the audio device and runs the controller, the saver and the TUI together.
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

	wg.Go(func() {
		runErr := ctrl.Run(ctx)
		if runErr != nil {
			log.Error().Err(runErr).Msg("controller stopped")
		}
	})

	err = restore(ctx, ctrl, sess)
	if err != nil {
		log.Warn().Err(err).Msg("could not restore the saved queue")
	}

	wg.Go(func() { saveQueue(ctx, ctrl, sess, log) })
	wg.Go(func() { serveRemote(ctx, ctrl, sess, log) })
	wg.Go(func() { forwardTitles(ctx, titles, ctrl) })
	wg.Go(func() { stations.ForwardStreams(ctx, sess.Store, streams, ctrl, log) })
	wg.Go(func() { desktopStopped(log, "media controls", mpris.Run(ctx, ctrl, covers.Path, log)) })
	wg.Go(func() { desktopStopped(log, "notifications", notify.Run(ctx, ctrl, sess.Settings, log)) })
	wg.Go(scrobble.Start(ctx, ctrl, sess, creds, feed, log))
	wg.Go(func() { replaygain.Watch(ctx, sess.Settings, ctrl, log) })

	lineup := connectSources(sess.Store, conns, localInSearch(ctx, sess.Settings, log))
	admin := newAccountAdmin(&adminDeps{
		creds: creds, open: openSecretsLater(sess), registry: registry, http: httpx.NewClient(), queue: ctrl,
		db: sess.Store, cfg: sess.Settings, plexTV: plex.TVBase(),
	})

	model, err := modelFromSettings(ctx, ctrl, sess, lineup, admin, &devices, covers, log)
	if err != nil {
		return err
	}

	program := tea.NewProgram(model, tea.WithContext(ctx))

	wg.Go(func() { bridge(ctx, ctrl, feed.Reports(), program.Send) })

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

// newController opens the audio device at the configured sample rate and builds the playback
// controller on it, playing from registry with the configured ReplayGain.
//
// Parameters:
//   - ctx: cancellation for the settings reads and the device open.
//   - sess: the session with the settings.
//   - registry: the sources the controller plays from, which take ffmpeg when it is installed.
//
// Returns:
//   - *playback.Controller: the controller, not yet running.
//   - playerDevices: the ffmpeg decoder, nil when ffmpeg is not installed, and what the audio
//     output plays through.
//   - error: the settings or audio device failure.
func newController(
	ctx context.Context, sess *session.Session, registry *sources.Registry,
) (*playback.Controller, playerDevices, error) {
	rate, err := sess.Settings.Int(ctx, "audio.sample_rate")
	if err != nil {
		return nil, playerDevices{}, fmt.Errorf("read sample rate: %w", err)
	}

	// The first track plays at its gain from its first frame, before the watch starts.
	gain, err := replaygain.Read(ctx, sess.Settings)
	if err != nil {
		return nil, playerDevices{}, fmt.Errorf("read ReplayGain: %w", err)
	}

	engine := audio.NewEngine(rate)

	// ffmpeg decodes straight to the output rate, so nothing needs resampling after it. Without
	// it, the formats only ffmpeg reads fail to open, and gofi doctor says why. ff is nil then.
	ff, err := audio.FindFFmpeg(rate)
	if err == nil {
		registry.UseFFmpeg(ff)
	}

	sink, err := audio.Open(ctx, audio.Options{
		AppName:      appName,
		SampleRate:   rate,
		DeviceBuffer: 0,
		StreamBuffer: streamBuffer,
	}, engine)
	if err != nil {
		return nil, playerDevices{}, fmt.Errorf("%w (run gofi doctor)", err)
	}

	devices := playerDevices{ff: ff, output: sink.Device()}

	return playback.New(sink, engine, registry, playback.Options{Rand: nil, Tick: 0, Gain: gain}), devices, nil
}

// restore loads the saved queue into the controller.
//
// Parameters:
//   - ctx: cancellation for the load and the restore.
//   - ctrl: the controller to restore into.
//   - sess: the session whose store holds the saved queue.
//
// Returns:
//   - error: the load or restore failure.
func restore(ctx context.Context, ctrl *playback.Controller, sess *session.Session) error {
	saved, err := resume.Load(ctx, sess.Store)
	if err != nil {
		return fmt.Errorf("load queue: %w", err)
	}

	err = ctrl.Restore(ctx, &saved)
	if err != nil {
		return fmt.Errorf("restore queue: %w", err)
	}

	return nil
}

// modelFromSettings builds the root model from the settings.
//
// Parameters:
//   - ctx: cancellation for the settings reads, the model's controller calls and its requests
//     to the sources.
//   - ctrl: the controller the model drives.
//   - sess: the session with the settings.
//   - lineup: the sources the model browses, in display order.
//   - admin: changes the sources the Sources view lists, and adds the servers the add flows
//     ask for.
//   - devices: the ffmpeg decoder, nil when ffmpeg is not installed, and the audio output.
//   - covers: loads the album covers the model draws.
//   - log: the logger the model writes to.
//
// Returns:
//   - *Model: the root model, which shows the first run when gofi has no music folders and no
//     servers.
//   - error: the theme or settings failure.
func modelFromSettings(
	ctx context.Context, ctrl *playback.Controller, sess *session.Session, lineup []Source, admin *accountAdmin,
	devices *playerDevices, covers CoverLoader, log *zerolog.Logger,
) (*Model, error) {
	// Themes come from the built-in set, and the settings pick one of them.
	themes, err := theme.Builtin()
	if err != nil {
		return nil, fmt.Errorf("load themes: %w", err)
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
		Jellyfin:   admin,
		Plex:       admin,
		Setup:      &libraryAdmin{db: sess.Store, cfg: sess.Settings, ff: devices.ff},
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

// serveRemote answers gofi commands on the session's socket until ctx is canceled. Playback
// carries on without remote control when the socket cannot be bound.
//
// Parameters:
//   - ctx: cancellation for the server.
//   - ctrl: the controller the commands drive.
//   - sess: the session whose directories name the socket and whose store resolves paths.
//   - log: the logger for server failures.
func serveRemote(ctx context.Context, ctrl *playback.Controller, sess *session.Session, log *zerolog.Logger) {
	ln, err := ipc.Listen(ctx, sess.Dirs.Socket())
	if err != nil {
		log.Warn().Err(err).Msg("remote control is off")

		return
	}

	err = ipc.NewServer(ctrl, storeLibrary{db: sess.Store}, log).Serve(ctx, ln)
	if err != nil {
		log.Error().Err(err).Msg("remote control stopped")
	}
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
