// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package app

import (
	"context"
	"fmt"
	"sync"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/audio/ffmpeg"
	"github.com/nicholas-fedor/gofi/internal/audio/output"
	"github.com/nicholas-fedor/gofi/internal/build"
	"github.com/nicholas-fedor/gofi/internal/changes"
	"github.com/nicholas-fedor/gofi/internal/covers"
	"github.com/nicholas-fedor/gofi/internal/desktop/launcher"
	"github.com/nicholas-fedor/gofi/internal/desktop/mpris"
	"github.com/nicholas-fedor/gofi/internal/desktop/systemd"
	"github.com/nicholas-fedor/gofi/internal/desktop/terminal"
	"github.com/nicholas-fedor/gofi/internal/desktop/tray"
	"github.com/nicholas-fedor/gofi/internal/desktop/widget"
	"github.com/nicholas-fedor/gofi/internal/e2eenv"
	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/library/history"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/followers"
	"github.com/nicholas-fedor/gofi/internal/playback/open"
	"github.com/nicholas-fedor/gofi/internal/playback/replaygain"
	"github.com/nicholas-fedor/gofi/internal/playback/resume"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/sources/local/watch"
	"github.com/nicholas-fedor/gofi/internal/tty"
	"github.com/nicholas-fedor/gofi/internal/ui/tui"
)

// player is the started player that a frontend runs in front of.
type player struct {
	// sess is the open session with the settings and the store.
	sess *session.Session
	// srcs are the registered sources.
	srcs *playerSources
	// keep are the keepers.
	keep *keepers
	// devices are the ffmpeg decoder and the audio output.
	devices *playerDevices
	// art is the art cache.
	art *covers.Cache
	// log is the logger for background failures.
	log *zerolog.Logger
	// ctrl is the running playback controller.
	ctrl *playback.Controller
	// feed holds the scrobbler's reports.
	feed *scrobble.Feed
	// events tell the frontend of the changes made outside it.
	events *changes.Hub
}

// playerDevices are what the controller plays through.
type playerDevices struct {
	// ffmpeg decodes the formats with no native decoder, or is nil when it is not installed.
	ffmpeg *ffmpeg.Decoder
	// output is the audio output the controller plays through.
	output output.Device
}

// frontend runs in front of the started player until the user quits or ctx is canceled.
//
// Parameters:
//   - ctx: cancellation for the frontend.
//   - started: the started player.
//
// Returns:
//   - error: the failure that stopped the frontend, or nil when the user quit.
type frontend func(ctx context.Context, started *player) error

// mode is how the player runs: with its own TUI in front, or as gofi serve, which runs a TUI on
// each terminal that attaches.
type mode struct {
	// events tell the TUI of the changes made outside it.
	events *changes.Hub
	// stop stops gofi serve, which runs a TUI on each terminal that attaches, or is nil when the
	// player runs its own TUI.
	stop func()
	// front runs in front of the player.
	front frontend
}

// runPlayer builds the player on the open session and runs run's frontend in front of it until
// it returns: the sources, the controller on the audio device with the saved queue restored,
// what follows the controller, the keepers, the socket's server and the watch of the music
// folders, and for gofi serve the tray icon.
//
// Parameters:
//   - ctx: cancellation for the player.
//   - sess: the open session with the settings and the store.
//   - art: the art cache, which the TUI draws covers from and the media controls show.
//   - log: the logger for background failures.
//   - run: how the player runs.
//
// Returns:
//   - error: the failure that stopped the player, or nil when the frontend returned cleanly.
func runPlayer(ctx context.Context, sess *session.Session, art *covers.Cache, log *zerolog.Logger, run *mode) error {
	srcs, feed := registerSources(ctx, sess, servers(), log), scrobble.NewFeed()

	ctrl, devices, err := openController(ctx, sess, srcs)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithCancel(ctx)

	var wg sync.WaitGroup

	// Cancel before waiting, so every goroutine below sees the shutdown.
	defer wg.Wait()
	defer cancel()

	wg.Go(func() { playback.Supervise(ctx, ctrl, log) })

	err = resume.Restore(ctx, ctrl, sess.Store)
	if err != nil {
		log.Warn().Err(err).Msg("could not restore the saved queue")
	}

	// The socket is bound from the start, so a command sent while gofi starts waits to be
	// answered rather than finding no gofi.
	sock := ipc.Bind(ctx, sess.Dirs.Socket(), log)

	// gofi serve has the desktop's controls raise and quit it, and shows in the system tray.
	var app mpris.App

	if run.stop != nil {
		finder := terminal.NewFinder(terminal.SystemDirs())
		opener := launcher.New(sess.Settings, systemd.User{}, finder, launcher.Self(), run.stop)

		app = opener

		wg.Go(func() { tray.Follow(ctx, ctrl, opener, sess.Settings, log) })
	}

	follow(ctx, &wg, sess, ctrl, srcs, feed, log)
	wg.Go(func() { followers.Supervise(ctx, ctrl, mpris.New(ctrl, art.Path, app, log), log) })
	wg.Go(func() { followers.Supervise(ctx, ctrl, widget.New(ctrl, art.Path, app, log), log) })

	started := &player{
		sess: sess, srcs: srcs, keep: newKeepers(sess, srcs, ctrl, devices.ffmpeg, run.events, log),
		devices: &devices, art: art, log: log, ctrl: ctrl, feed: feed, events: run.events,
	}

	var attacher tty.Attacher

	if run.stop != nil && ipc.CanAttach() {
		attacher = hostOf(ctx, started, run.stop)
	}

	srv := newServer(started, attacher, run.stop)
	watcher := watch.New(&watch.Options{
		Indexer: started.keep.library, Settings: sess.Settings, Log: log, Report: run.events.WatchStatus,
	})

	wg.Go(func() { sock.Serve(ctx, srv) })
	wg.Go(func() { watcher.Run(ctx, sess.Settings.Changes(ctx)) })
	wg.Go(func() { history.Follow(ctx, ctrl, started.keep.history, log) })

	return run.front(ctx, started)
}

// runTUI runs the TUI on the started player until the user quits or ctx is canceled.
//
// Parameters:
//   - ctx: cancellation for the TUI.
//   - started: the started player.
//
// Returns:
//   - error: the failure that stopped the TUI, or nil when the user quit.
func runTUI(ctx context.Context, started *player) error {
	model, err := tui.New(ctx, started.ctrl, tuiOptions(started, nil))
	if err != nil {
		//nolint:wrapcheck // The TUI says what failed to start.
		return err
	}

	//nolint:wrapcheck // The TUI wraps the failure of its program itself.
	return tui.Run(ctx, model, feedsOf(started), nil)
}

// hostOf returns the host of gofi serve's TUIs on the started player, whose quit keys call stop.
//
// Parameters:
//   - ctx: gofi serve's lifetime, which the TUI it keeps between terminals lives within.
//   - started: the started player.
//   - stop: stops gofi serve.
//
// Returns:
//   - *tui.Host: the host.
func hostOf(ctx context.Context, started *player, stop func()) *tui.Host {
	return tui.NewHost(ctx, started.ctrl, tuiOptions(started, stop), feedsOf(started))
}

// feedsOf returns what the TUI follows from the started player.
//
// Parameters:
//   - started: the started player.
//
// Returns:
//   - *tui.Feeds: the snapshots, the scrobbler's reports and the events.
func feedsOf(started *player) *tui.Feeds {
	return &tui.Feeds{States: started.ctrl, Reports: started.feed.Reports(), Events: started.events}
}

// waitForStop keeps the started player running with nothing in front of it until ctx is
// canceled, as gofi serve runs it, while attached terminals run their own TUIs.
//
// Parameters:
//   - ctx: cancellation for the player, such as the stop signal or the Q key.
//
// Returns:
//   - error: always nil.
func waitForStop(ctx context.Context, _ *player) error {
	<-ctx.Done()

	return nil
}

// openController opens the audio device at the configured sample rate and builds the playback
// controller on it, playing from the registered sources at the configured ReplayGain, with the
// podcasts' episodes resuming where they were left. ffmpeg decodes straight to the rate a track
// plays at. Without it, the formats only ffmpeg reads fail to open, and gofi doctor says why.
//
// Parameters:
//   - ctx: cancellation for the settings reads and the device open.
//   - sess: the session with the settings.
//   - srcs: the registered sources and the podcasts.
//
// Returns:
//   - *playback.Controller: the controller, not yet running.
//   - playerDevices: the ffmpeg decoder and the audio output.
//   - error: the settings or audio device failure.
func openController(
	ctx context.Context, sess *session.Session, srcs *playerSources,
) (*playback.Controller, playerDevices, error) {
	// The first track plays at its gain from its first frame, before the watch starts.
	gain, err := replaygain.Read(ctx, sess.Settings)
	if err != nil {
		return nil, playerDevices{}, fmt.Errorf("read ReplayGain: %w", err)
	}

	rate, err := sess.Settings.SampleRate(ctx)
	if err != nil {
		return nil, playerDevices{}, fmt.Errorf("read sample rate: %w", err)
	}

	engine, sink, err := audio.Open(ctx, audio.OpenOptions{
		AppName: build.Name, SampleRate: rate, Null: e2eenv.Read().NullAudio,
	})
	if err != nil {
		return nil, playerDevices{}, fmt.Errorf("%w (run gofi doctor)", err)
	}

	ff, err := ffmpeg.Find(ctx, engine.DecodeRate())
	if err != nil {
		ff = nil
	}

	srcs.registry.UseFFmpeg(ff != nil)

	ctrl := playback.New(sink, engine, open.New(srcs.registry, ff), playback.Options{
		Rand: nil, Tick: 0, Gain: gain, Resumer: srcs.pods,
	})

	return ctrl, playerDevices{ffmpeg: ff, output: sink.Device()}, nil
}
