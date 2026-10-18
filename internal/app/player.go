// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package app

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/app/metadata"
	"github.com/nicholas-fedor/gofi/internal/covers"
	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/library/history"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/replaygain"
	"github.com/nicholas-fedor/gofi/internal/playback/resume"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/sources/local/watch"
	"github.com/nicholas-fedor/gofi/internal/ui/tui"
)

// runPlayer builds the player on the open session and runs it until the user quits: the
// sources, the controller on the audio device with the saved queue restored, what follows the
// controller, the keepers, the socket's server, the watch of the music folders and the TUI.
//
// Parameters:
//   - ctx: cancellation for the player.
//   - sess: the open session with the settings and the store.
//   - art: the art cache, which the TUI draws covers from and the media controls show.
//   - log: the logger for background failures.
//
// Returns:
//   - error: the failure that stopped the player, or nil when the user quit.
func runPlayer(ctx context.Context, sess *session.Session, art *covers.Cache, log *zerolog.Logger) error {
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

	// The socket is bound from the start, so a command sent while the TUI starts waits to be
	// answered rather than finding no gofi.
	sock := ipc.Bind(ctx, sess.Dirs.Socket(), log)

	follow(ctx, &wg, sess, ctrl, srcs, feed, art, log)

	events := tui.NewEvents()
	keep := newKeepers(sess, srcs, ctrl, devices.FFmpeg, events, log)

	model, err := tui.New(ctx, ctrl, tuiOptions(sess, srcs, keep, &devices, art, log))
	if err != nil {
		return errors.Join(err, sock.Close())
	}

	srv := newServer(ctrl, sess, srcs, keep, events, log)
	watcher := watch.New(&watch.Options{
		Indexer: keep.library, Settings: sess.Settings, Log: log, Report: events.WatchStatus,
	})

	wg.Go(func() { sock.Serve(ctx, srv) })
	wg.Go(func() { watcher.Run(ctx, sess.Settings.Changes(ctx)) })
	wg.Go(func() { history.Follow(ctx, ctrl, keep.history, log) })

	//nolint:wrapcheck // The TUI wraps the failure of its program itself.
	return tui.Run(ctx, model, &tui.Feeds{States: ctrl, Reports: feed.Reports(), Events: events})
}

// openController opens the audio device and builds the playback controller on it, playing from
// the registered sources at the configured ReplayGain, with the podcasts' episodes resuming
// where they were left.
//
// Parameters:
//   - ctx: cancellation for the settings reads and the device open.
//   - sess: the session with the settings.
//   - srcs: the registered sources and the podcasts.
//
// Returns:
//   - *playback.Controller: the controller, not yet running.
//   - playback.Devices: the ffmpeg decoder and the audio output.
//   - error: the settings or audio device failure.
func openController(
	ctx context.Context, sess *session.Session, srcs *playerSources,
) (*playback.Controller, playback.Devices, error) {
	// The first track plays at its gain from its first frame, before the watch starts.
	gain, err := replaygain.Read(ctx, sess.Settings)
	if err != nil {
		return nil, playback.Devices{}, fmt.Errorf("read ReplayGain: %w", err)
	}

	//nolint:wrapcheck // The device's failure says what failed and points at gofi doctor.
	return playback.OpenDevice(ctx, &playback.DeviceOptions{
		Settings: sess.Settings, Sources: srcs.registry, Resumer: srcs.pods, AppName: metadata.Name, Gain: gain,
	})
}
