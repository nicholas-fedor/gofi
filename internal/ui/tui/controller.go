// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"fmt"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/replaygain"
	"github.com/nicholas-fedor/gofi/internal/playback/resume"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/queue"
)

// Controls is the part of the playback controller the TUI drives: the playback keys, and the
// queue edits of the Queue view.
type Controls interface {
	queue.Controls

	Play(ctx context.Context, items []playback.Item, start int) error
	Add(ctx context.Context, items []playback.Item) error
	Toggle(ctx context.Context) error
	Next(ctx context.Context) error
	Prev(ctx context.Context) error
	Seek(ctx context.Context, pos time.Duration) error
	SetVolume(ctx context.Context, volume float64) error
	SetRepeat(ctx context.Context, mode playback.Repeat) error
	SetShuffle(ctx context.Context, on bool) error
}

// newController opens the audio device at the configured sample rate and builds the playback
// controller on it, playing from registry with the configured ReplayGain.
//
// Parameters:
//   - ctx: cancellation for the settings reads and the device open.
//   - sess: the session with the settings.
//   - registry: the sources the controller plays from, which take ffmpeg when it is installed.
//   - resumer: says where items resume, such as the podcasts' episodes.
//
// Returns:
//   - *playback.Controller: the controller, not yet running.
//   - playerDevices: the ffmpeg decoder, nil when ffmpeg is not installed, and what the audio
//     output plays through.
//   - error: the settings or audio device failure.
func newController(
	ctx context.Context, sess *session.Session, registry *sources.Registry, resumer playback.Resumer,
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

	opts := playback.Options{Rand: nil, Tick: 0, Gain: gain, Resumer: resumer}

	return playback.New(sink, engine, registry, opts), devices, nil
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
