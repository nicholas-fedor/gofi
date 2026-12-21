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

// Setting is the equalizer as the user sets it, with whether it is on and its curve.
type Setting struct {
	// Curve is the curve, which plays while the equalizer is on.
	Curve eq.Curve
	// On reports whether the equalizer is on.
	On bool
}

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
	// applied is the curve the player was last handed, or nil for the equalizer off.
	applied *eq.Curve
	// have reports whether the player was handed a curve yet.
	have bool
}

// Read reads the equalizer's settings.
//
// Parameters:
//   - ctx: bounds the reads.
//   - cfg: the settings.
//
// Returns:
//   - Setting: the setting.
//   - error: a read failure.
func Read(ctx context.Context, cfg settings.Reader) (Setting, error) {
	set := Setting{Curve: eq.Curve{Gains: [eq.Bands]float64{}, Preamp: 0}, On: false}

	var err error

	set.On, err = settings.Get(ctx, cfg, settings.Equalizer)
	if err != nil {
		return Setting{}, fmt.Errorf("read %s: %w", settings.Equalizer.Name(), err)
	}

	set.Curve.Preamp, err = settings.Get(ctx, cfg, settings.EqualizerPreamp)
	if err != nil {
		return Setting{}, fmt.Errorf("read %s: %w", settings.EqualizerPreamp.Name(), err)
	}

	for band, key := range settings.EqualizerBands {
		set.Curve.Gains[band], err = settings.Get(ctx, cfg, key)
		if err != nil {
			return Setting{}, fmt.Errorf("read %s: %w", key.Name(), err)
		}
	}

	return set, nil
}

// FromValues reads the equalizer's setting from the values the Settings view shows.
//
// Parameters:
//   - values: the settings' values.
//
// Returns:
//   - Setting: the setting.
func FromValues(values settings.Values) Setting {
	set := Setting{
		Curve: eq.Curve{Gains: [eq.Bands]float64{}, Preamp: values.Number(settings.EqualizerPreampKey)},
		On:    values.On(settings.EqualizerKey),
	}

	for band, key := range settings.EqualizerBands {
		set.Curve.Gains[band] = values.Number(key.Name())
	}

	return set
}

// Write stores the equalizer's setting, one value after another, which a follower of the equalizer
// may hear of between them.
//
// Parameters:
//   - ctx: bounds the writes.
//   - cfg: the settings.
//   - set: the setting.
//
// Returns:
//   - error: the first write that failed.
func Write(ctx context.Context, cfg settings.Setter, set Setting) error {
	err := settings.Put(ctx, cfg, settings.EqualizerPreamp, set.Curve.Preamp)
	if err != nil {
		return fmt.Errorf("write %s: %w", settings.EqualizerPreamp.Name(), err)
	}

	for band, key := range settings.EqualizerBands {
		err = settings.Put(ctx, cfg, key, set.Curve.Gains[band])
		if err != nil {
			return fmt.Errorf("write %s: %w", key.Name(), err)
		}
	}

	err = settings.Put(ctx, cfg, settings.Equalizer, set.On)
	if err != nil {
		return fmt.Errorf("write %s: %w", settings.Equalizer.Name(), err)
	}

	return nil
}

// Active returns the curve that plays, which is the setting's while the equalizer is on.
//
// Returns:
//   - *eq.Curve: a copy of the curve, or nil while the equalizer is off.
func (s *Setting) Active() *eq.Curve {
	if !s.On {
		return nil
	}

	curve := s.Curve

	return &curve
}

// Watch hands the equalizer's curve to player now and after each change of its settings, until ctx
// ends. A change to other settings does not wake the watch. A failure is logged and the watch goes
// on, so the next change can still apply.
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

// apply reads the curve and hands it to the player when it differs from the one it applied last,
// and logs a failure.
//
// Parameters:
//   - ctx: bounds the read and the call.
func (w *watcher) apply(ctx context.Context) {
	set, err := Read(ctx, w.cfg)
	if err != nil {
		w.log.Warn().Err(err).Msg("could not read the equalizer settings")

		return
	}

	curve := set.Active()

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

// same reports whether two curves shape the sound alike, where a nil curve is the equalizer off.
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
