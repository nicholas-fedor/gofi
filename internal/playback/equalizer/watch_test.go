// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package equalizer

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strconv"
	"sync"
	"testing"
	"testing/synctest"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio/eq"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// errBroken is the failure the fakes inject.
var errBroken = errors.New("broken")

// fakePlayer records the curves it is handed, failing a set number of times first.
type fakePlayer struct {
	// handed are the curves each call was handed, in order, failed calls among them.
	handed []*eq.Curve
	// failures is how many more calls fail.
	failures int
	// mu guards handed and failures.
	mu sync.Mutex
}

var _ Player = (*fakePlayer)(nil)

// SetEqualizer records curve, and fails while failures remain.
//
// Parameters:
//   - curve: the curve, or nil for none.
//
// Returns:
//   - error: the failure, while any remain.
func (f *fakePlayer) SetEqualizer(_ context.Context, curve *eq.Curve) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.handed = append(f.handed, curve)

	if f.failures > 0 {
		f.failures--

		return errBroken
	}

	return nil
}

// calls returns a copy of the curves the player was handed.
//
// Returns:
//   - []*eq.Curve: the curves, in the order they were handed.
func (f *fakePlayer) calls() []*eq.Curve {
	f.mu.Lock()
	defer f.mu.Unlock()

	return slices.Clone(f.handed)
}

// failingReader fails every read of one key and reads every other key as its default.
type failingReader struct {
	// key is the key whose reads fail.
	key string
}

// Get fails for the failing key and returns the default of every other key.
//
// Parameters:
//   - key: the setting's key.
//
// Returns:
//   - settings.Value: the value.
//   - error: the failure for the failing key.
func (f failingReader) Get(_ context.Context, key string) (settings.Value, error) {
	if key == f.key {
		return settings.Value{}, errBroken
	}

	def, err := settings.Builtin().Lookup(key)
	if err != nil {
		return settings.Value{}, err
	}

	text := def.Default
	if key == settings.EqualizerKey {
		text = settings.TextTrue
	}

	return settings.Value{Text: text, Def: def, Default: false}, nil
}

// newSettings opens an empty store in a temporary folder until the test ends, and returns gofi's
// settings over it.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *settings.Settings: the settings.
func newSettings(t *testing.T) *settings.Settings {
	t.Helper()

	st, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{})
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, st.Close()) })

	return settings.New(st, settings.Builtin())
}

// TestReadWrite covers reading the defaults, which turn the equalizer off with a flat curve, and
// reading back a setting written whole. The values the Settings view shows read the same, and the
// curve that plays is the setting's while it is on.
func TestReadWrite(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	cfg := newSettings(t)

	set, err := Read(ctx, cfg)
	require.NoError(t, err)
	assert.Equal(t, Setting{Curve: eq.Curve{Gains: [eq.Bands]float64{}, Preamp: 0}, On: false}, set)
	assert.Nil(t, set.Active())

	want := Setting{Curve: eq.Curve{Gains: [eq.Bands]float64{0: 6, 9: -3}, Preamp: -2.5}, On: true}
	require.NoError(t, Write(ctx, cfg, want))

	set, err = Read(ctx, cfg)
	require.NoError(t, err)
	assert.Equal(t, want, set)
	assert.Equal(t, &want.Curve, set.Active())

	values, err := cfg.List(ctx)
	require.NoError(t, err)

	shown := settings.Values{}
	for _, value := range values {
		shown[value.Def.Key] = value
	}

	assert.Equal(t, want, FromValues(shown))
}

// failingSetter refuses every write of one key and stores nothing.
type failingSetter struct {
	// key is the key whose writes fail.
	key string
}

// Set fails for the failing key and accepts every other key.
//
// Parameters:
//   - key: the setting's key.
//
// Returns:
//   - settings.Value: always the zero Value.
//   - error: the failure for the failing key.
func (f failingSetter) Set(_ context.Context, key string, _ []string) (settings.Value, error) {
	if key == f.key {
		return settings.Value{}, errBroken
	}

	return settings.Value{}, nil
}

// TestWriteFailures covers each setting failing to write, with the setting's key in the error.
func TestWriteFailures(t *testing.T) {
	t.Parallel()

	set := Setting{Curve: eq.Curve{Gains: [eq.Bands]float64{}, Preamp: 0}, On: true}

	for _, key := range []string{settings.EqualizerKey, settings.EqualizerPreampKey, "audio.equalizer_2k"} {
		err := Write(t.Context(), failingSetter{key: key}, set)
		require.ErrorIs(t, err, errBroken, key)
		assert.ErrorContains(t, err, key)
	}
}

// TestBandKeys covers the keys of the band settings, which end with the bands' frequencies from the
// lowest up, in Hz below 1 kHz, and in kHz with a k from there.
func TestBandKeys(t *testing.T) {
	t.Parallel()

	for band, freq := range eq.Frequencies() {
		want := strconv.Itoa(int(freq))
		if freq >= 1000 {
			want = strconv.Itoa(int(freq)/1000) + "k"
		}

		assert.Equal(t, "audio.equalizer_"+want, settings.EqualizerBands[band].Name(), "band %d", band)
	}
}

// TestReadFailures covers each setting failing to read.
func TestReadFailures(t *testing.T) {
	t.Parallel()

	for _, key := range []string{settings.EqualizerKey, settings.EqualizerPreampKey, "audio.equalizer_2k"} {
		_, err := Read(t.Context(), failingReader{key: key})
		require.ErrorIs(t, err, errBroken, key)
		assert.ErrorContains(t, err, key)
	}
}

// TestWatchAppliesLive covers the watch handing the curve to the player when it starts, and again
// the moment an equalizer setting changes.
//
// It applies the change without a restart. A change to another setting, or one that sets a value
// already applied, hands nothing on, and a failed call is tried again at the next change. The watch
// ends with its context.
func TestWatchAppliesLive(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		cfg := newSettings(t)
		player := &fakePlayer{handed: nil, failures: 0, mu: sync.Mutex{}}
		log := zerolog.Nop()
		ctx, stop := context.WithCancel(t.Context())

		var wg sync.WaitGroup

		wg.Go(func() { Watch(ctx, cfg, player, &log) })
		synctest.Wait()

		set := func(key, value string) {
			_, err := cfg.Set(t.Context(), key, []string{value})
			require.NoError(t, err)
			synctest.Wait()
		}

		set(settings.EqualizerKey, "true")
		set("ui.theme", "nord")
		set(settings.EqualizerKey, "true")

		player.mu.Lock()
		player.failures = 1
		player.mu.Unlock()

		set("audio.equalizer_1k", "4")
		set(settings.EqualizerPreampKey, "-1")
		set(settings.EqualizerKey, "false")

		stop()
		wg.Wait()

		flat := &eq.Curve{Gains: [eq.Bands]float64{}, Preamp: 0}
		boost := &eq.Curve{Gains: [eq.Bands]float64{5: 4}, Preamp: 0}
		both := &eq.Curve{Gains: [eq.Bands]float64{5: 4}, Preamp: -1}
		assert.Equal(t, []*eq.Curve{nil, flat, boost, both, nil}, player.calls())
	})
}
