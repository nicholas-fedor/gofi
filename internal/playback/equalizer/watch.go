// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package equalizer

import (
	"context"
	"fmt"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/audio/eq"
	"github.com/nicholas-fedor/gofi/internal/settings"
)

// Player applies the equalizer's curve to playback.
type Player interface {
	// SetEqualizer changes the equalizer's curve, or turns the equalizer off for a nil curve.
	SetEqualizer(ctx context.Context, curve *eq.Curve) error
}

// watcher hands the curve on as the settings change.
type watcher struct {
	// cfg holds the settings.
	cfg settings.Reader
	// player applies the curve.
	player Player
	// log receives the failures.
	log *zerolog.Logger
	// applied is the curve the player was last handed, or nil for none or the equalizer off.
	applied *eq.Curve
	// have reports whether the player was handed a curve yet.
	have bool
}

// Read reads the equalizer's settings as its curve.
//
// Parameters:
//   - ctx: bounds the reads.
//   - cfg: the settings.
//
// Returns:
//   - *eq.Curve: the curve, or nil while the equalizer is off.
//   - error: a read failure.
func Read(ctx context.Context, cfg settings.Reader) (*eq.Curve, error) {
	on, err := settings.Get(ctx, cfg, settings.Equalizer)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", settings.Equalizer.Name(), err)
	}

	if !on {
		return nil, nil //nolint:nilnil // A nil curve is the equalizer off, which the engine takes as such.
	}

	curve := eq.Curve{Gains: [eq.Bands]float64{}, Preamp: 0}

	curve.Preamp, err = settings.Get(ctx, cfg, settings.EqualizerPreamp)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", settings.EqualizerPreamp.Name(), err)
	}

	for band, key := range settings.EqualizerBands {
		curve.Gains[band], err = settings.Get(ctx, cfg, key)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", key.Name(), err)
		}
	}

	return &curve, nil
}

// Watch hands the equalizer's curve to player now and after each change of its settings, until
// ctx ends. A change to other settings does not wake the watch. A failure is logged and the
// watch goes on, so the next change can still apply.
//
// Parameters:
//   - ctx: the lifetime of the watch.
//   - cfg: the settings.
//   - player: applies the curve.
//   - log: receives the failures.
func Watch(ctx context.Context, cfg settings.Watcher, player Player, log *zerolog.Logger) {
	changes := cfg.Changes(ctx, settings.EqualizerKeys()...)
	watch := watcher{cfg: cfg, player: player, log: log, applied: nil, have: false}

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

// apply reads the curve and hands it to the player when it differs from the one it applied last.
// It logs a failure.
//
// Parameters:
//   - ctx: bounds the read and the call.
func (w *watcher) apply(ctx context.Context) {
	curve, err := Read(ctx, w.cfg)
	if err != nil {
		w.log.Warn().Err(err).Msg("could not read the equalizer settings")

		return
	}

	if w.have && same(curve, w.applied) {
		return
	}

	err = w.player.SetEqualizer(ctx, curve)
	if err != nil {
		if ctx.Err() == nil {
			w.log.Warn().Err(err).Msg("could not apply the equalizer settings")
		}

		return
	}

	w.applied, w.have = curve, true
}

// same reports whether two curves shape the sound alike, nil being the equalizer off.
//
// Parameters:
//   - a: a curve, or nil.
//   - b: another curve, or nil.
//
// Returns:
//   - bool: whether both are nil or both have the same gains.
func same(a, b *eq.Curve) bool {
	if a == nil || b == nil {
		return a == b
	}

	return *a == *b
}
