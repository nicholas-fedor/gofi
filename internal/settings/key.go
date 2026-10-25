// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"context"
	"fmt"
)

// Key names a setting whose decoded value has type T, so a reader gets the value without naming
// its kind.
type Key[T any] struct {
	// name is the setting's key, as the registry lists it.
	name string
}

// Reading is one read of a typed setting.
type Reading[T any] struct {
	// Err is the read failure. Value and Default are zero when it is set.
	Err error
	// Value is the setting's value.
	Value T
	// Default reports whether the setting is unset, so Value is its default.
	Default bool
}

// Reader reads settings by key, as [Settings] does.
type Reader interface {
	// Get returns a setting's value, and whether it is the default.
	Get(ctx context.Context, key string) (Value, error)
}

// Watcher reads settings and says when they change, as [Settings] does.
type Watcher interface {
	Reader
	// Changes returns a channel that receives a value after any of keys changes, or after any
	// setting changes when there are no keys. It is closed once ctx ends.
	Changes(ctx context.Context, keys ...string) <-chan struct{}
}

var _ Watcher = (*Settings)(nil)

// The typed keys.
var (
	// ReplayGain is the ReplayGain mode: off, track, album or auto.
	ReplayGain = Key[string]{name: ReplayGainKey}
	// ReplayGainPreamp is the gain added to ReplayGain's, in dB.
	ReplayGainPreamp = Key[float64]{name: ReplayGainPreampKey}
	// ReplayGainClip is whether ReplayGain is lowered where it would make a track's peak clip.
	ReplayGainClip = Key[bool]{name: ReplayGainClipKey}
	// ReplayGainFallback is the gain of a track without ReplayGain tags, in dB.
	ReplayGainFallback = Key[float64]{name: ReplayGainFallbackKey}
	// Autostart is whether gofi starts in the background at login, as its systemd user service.
	Autostart = Key[bool]{name: AutostartKey}
	// Notifications is whether gofi shows a desktop notification for each new track.
	Notifications = Key[bool]{name: NotificationsKey}
	// Tray is whether gofi shows its tray icon.
	Tray = Key[bool]{name: TrayKey}
	// ReportClicks is whether playing a station from radio-browser.info tells it the station
	// started.
	ReportClicks = Key[bool]{name: ReportClicksKey}
)

// Name returns the setting's key.
//
// Returns:
//   - string: the key, as the registry lists it.
func (k Key[T]) Name() string {
	return k.name
}

// Get returns a typed setting's value.
//
// Parameters:
//   - ctx: bounds the read.
//   - cfg: the settings.
//   - key: the setting.
//
// Returns:
//   - T: the value, or its default while it is unset.
//   - error: [ErrWrongKind] when the setting's kind does not decode to T, or the read failure.
//
//nolint:ireturn // T is the concrete type the key names, not an interface.
func Get[T any](ctx context.Context, cfg Reader, key Key[T]) (T, error) {
	reading := Read(ctx, cfg, key)

	return reading.Value, reading.Err
}

// Watch follows a typed setting. The channel receives the setting's current value first, then
// its value after each change to it. A reader that falls behind gets only the latest value. The
// channel is closed once ctx ends.
//
// Parameters:
//   - ctx: the lifetime of the channel.
//   - cfg: the settings.
//   - key: the setting.
//
// Returns:
//   - <-chan Reading[T]: the readings, with room for one.
func Watch[T any](ctx context.Context, cfg Watcher, key Key[T]) <-chan Reading[T] {
	changes := cfg.Changes(ctx, key.name)
	readings := make(chan Reading[T], 1)

	go func() {
		defer close(readings)

		for {
			offer(readings, Read(ctx, cfg, key))

			select {
			case <-ctx.Done():
				return
			case _, ok := <-changes:
				if !ok {
					return
				}
			}
		}
	}()

	return readings
}

// Read reads a typed setting once, with whether it is the default.
//
// Parameters:
//   - ctx: bounds the read.
//   - cfg: the settings.
//   - key: the setting.
//
// Returns:
//   - Reading[T]: the value and whether it is the default, or the failure.
func Read[T any](ctx context.Context, cfg Reader, key Key[T]) Reading[T] {
	var zero T

	value, err := cfg.Get(ctx, key.name)
	if err != nil {
		return Reading[T]{Err: err, Value: zero, Default: false}
	}

	decoded, err := value.Def.Decode(value.Text)
	if err != nil {
		return Reading[T]{Err: err, Value: zero, Default: false}
	}

	typed, ok := decoded.(T)
	if !ok {
		return Reading[T]{Err: fmt.Errorf("%w: %s", ErrWrongKind, key.name), Value: zero, Default: false}
	}

	return Reading[T]{Err: nil, Value: typed, Default: value.Default}
}

// offer puts a reading in a one-slot channel that only its sender fills, replacing a reading the
// receiver has not taken yet.
//
// Parameters:
//   - readings: the channel.
//   - reading: the newest reading.
func offer[T any](readings chan Reading[T], reading Reading[T]) {
	select {
	case readings <- reading:
		return
	default:
	}

	select {
	case <-readings:
	default:
	}

	readings <- reading
}
