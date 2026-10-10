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

// SettingReader reads the ReplayGain settings and signals when settings change.
type SettingReader interface {
	// Get returns a setting's value.
	Get(ctx context.Context, key string) (settings.Value, error)
	// Bool returns a boolean setting's value.
	Bool(ctx context.Context, key string) (bool, error)
	// Float returns a decimal setting's value.
	Float(ctx context.Context, key string) (float64, error)
	// Changes returns a channel that receives a value after settings change, closed once ctx
	// ends.
	Changes(ctx context.Context) <-chan struct{}
}

// Player applies ReplayGain settings to playback.
type Player interface {
	// SetReplayGain changes the ReplayGain settings.
	SetReplayGain(ctx context.Context, gain playback.GainSettings) error
}

// watcher hands the settings on as they change.
type watcher struct {
	// cfg holds the settings.
	cfg SettingReader
	// player applies them.
	player Player
	// log receives the failures.
	log *zerolog.Logger
	// applied is what the player was last handed.
	applied playback.GainSettings
	// have reports whether the player was handed any settings yet.
	have bool
}

// The ReplayGain settings.
const (
	// modeKey is the ReplayGain mode.
	modeKey = "audio.replaygain"
	// preampKey is the gain added to each track's ReplayGain, in dB.
	preampKey = "audio.replaygain_preamp"
	// clipKey is whether the clip limit is on.
	clipKey = "audio.replaygain_clip"
	// fallbackKey is the gain of tracks without ReplayGain data, in dB.
	fallbackKey = "audio.replaygain_fallback"
)

// The playback controller applies the settings, and gofi's settings are what the watch reads.
var (
	_ Player        = (*playback.Controller)(nil)
	_ SettingReader = (*settings.Settings)(nil)
)

// Read reads the ReplayGain settings.
//
// Parameters:
//   - ctx: bounds the reads.
//   - cfg: the settings.
//
// Returns:
//   - playback.GainSettings: the settings.
//   - error: a read failure, or a mode that is not one.
func Read(ctx context.Context, cfg SettingReader) (playback.GainSettings, error) {
	mode, err := cfg.Get(ctx, modeKey)
	if err != nil {
		return playback.GainSettings{}, fmt.Errorf("read %s: %w", modeKey, err)
	}

	gain := playback.GainSettings{Mode: playback.GainOff, Preamp: 0, Fallback: 0, Clip: false}

	gain.Mode, err = playback.ParseGainMode(mode.Text)
	if err != nil {
		return playback.GainSettings{}, fmt.Errorf("read %s: %w", modeKey, err)
	}

	gain.Preamp, err = cfg.Float(ctx, preampKey)
	if err != nil {
		return playback.GainSettings{}, fmt.Errorf("read %s: %w", preampKey, err)
	}

	gain.Clip, err = cfg.Bool(ctx, clipKey)
	if err != nil {
		return playback.GainSettings{}, fmt.Errorf("read %s: %w", clipKey, err)
	}

	gain.Fallback, err = cfg.Float(ctx, fallbackKey)
	if err != nil {
		return playback.GainSettings{}, fmt.Errorf("read %s: %w", fallbackKey, err)
	}

	return gain, nil
}

// Watch hands the ReplayGain settings to player now and after each change, until ctx ends. A
// change to other settings hands nothing on. A failure is logged and the watch goes on, so the
// next change can still apply.
//
// Parameters:
//   - ctx: the lifetime of the watch.
//   - cfg: the settings.
//   - player: applies the settings.
//   - log: receives the failures.
func Watch(ctx context.Context, cfg SettingReader, player Player, log *zerolog.Logger) {
	changes := cfg.Changes(ctx)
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
