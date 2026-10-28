// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package replaygain

import (
	"context"
	"fmt"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/settings"
)

// Player applies ReplayGain settings to playback.
type Player interface {
	// SetReplayGain changes the ReplayGain settings.
	SetReplayGain(ctx context.Context, gain playback.GainSettings) error
}

// watcher hands the settings on as they change.
type watcher struct {
	// cfg holds the settings.
	cfg settings.Reader
	// player applies them.
	player Player
	// log receives the failures.
	log *zerolog.Logger
	// applied is what the player was last handed.
	applied playback.GainSettings
	// have reports whether the player was handed any settings yet.
	have bool
}

// The playback controller applies the settings, and gofi's settings are what the watch reads.
var _ Player = (*playback.Controller)(nil)

// keys are the ReplayGain settings, which the watch follows.
var keys = []string{
	settings.ReplayGain.Name(), settings.ReplayGainPreamp.Name(), settings.ReplayGainClip.Name(),
	settings.ReplayGainFallback.Name(),
}

// Read reads the ReplayGain settings.
//
// Parameters:
//   - ctx: bounds the reads.
//   - cfg: the settings.
//
// Returns:
//   - playback.GainSettings: the settings.
//   - error: a read failure, or a mode that is not one.
func Read(ctx context.Context, cfg settings.Reader) (playback.GainSettings, error) {
	mode, err := settings.Get(ctx, cfg, settings.ReplayGain)
	if err != nil {
		return playback.GainSettings{}, fmt.Errorf("read %s: %w", settings.ReplayGain.Name(), err)
	}

	gain := playback.GainSettings{Mode: playback.GainOff, Preamp: 0, Fallback: 0, Clip: false}

	gain.Mode, err = playback.ParseGainMode(mode)
	if err != nil {
		return playback.GainSettings{}, fmt.Errorf("read %s: %w", settings.ReplayGain.Name(), err)
	}

	gain.Preamp, err = settings.Get(ctx, cfg, settings.ReplayGainPreamp)
	if err != nil {
		return playback.GainSettings{}, fmt.Errorf("read %s: %w", settings.ReplayGainPreamp.Name(), err)
	}

	gain.Clip, err = settings.Get(ctx, cfg, settings.ReplayGainClip)
	if err != nil {
		return playback.GainSettings{}, fmt.Errorf("read %s: %w", settings.ReplayGainClip.Name(), err)
	}

	gain.Fallback, err = settings.Get(ctx, cfg, settings.ReplayGainFallback)
	if err != nil {
		return playback.GainSettings{}, fmt.Errorf("read %s: %w", settings.ReplayGainFallback.Name(), err)
	}

	return gain, nil
}

// Watch hands the ReplayGain settings to player now and after each change of one of them,
// until ctx ends. A change to other settings does not wake the watch. A failure is logged and the watch goes on, so the
// next change can still apply.
//
// Parameters:
//   - ctx: the lifetime of the watch.
//   - cfg: the settings.
//   - player: applies the settings.
//   - log: receives the failures.
func Watch(ctx context.Context, cfg settings.Watcher, player Player, log *zerolog.Logger) {
	changes := cfg.Changes(ctx, keys...)
	watch := watcher{
		cfg: cfg, player: player, log: log,
		applied: playback.GainSettings{Mode: playback.GainOff, Preamp: 0, Fallback: 0, Clip: false}, have: false,
	}

	for {
		watch.apply(ctx)

		select {
		case <-ctx.Done():
			return
		case _, ok := <-changes:
			if !ok {
				return
			}
		}
	}
}

// apply reads the settings and hands them to the player when they differ from the ones it
// applied last, logging a failure.
//
// Parameters:
//   - ctx: bounds the read and the call.
func (w *watcher) apply(ctx context.Context) {
	gain, err := Read(ctx, w.cfg)
	if err != nil {
		w.log.Warn().Err(err).Msg("could not read the ReplayGain settings")

		return
	}

	if w.have && gain == w.applied {
		return
	}

	err = w.player.SetReplayGain(ctx, gain)
	if err != nil {
		if ctx.Err() == nil {
			w.log.Warn().Err(err).Msg("could not apply the ReplayGain settings")
		}

		return
	}

	w.applied, w.have = gain, true
}
