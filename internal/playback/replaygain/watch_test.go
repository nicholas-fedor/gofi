// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package replaygain

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"testing/synctest"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// errBroken is the failure the fakes inject.
var errBroken = errors.New("broken")

// fakePlayer records the settings it is handed, failing a set number of times first.
type fakePlayer struct {
	// handed are the settings each call was handed, in order, failed calls among them.
	handed []Settings
	// failures is how many more calls fail.
	failures int
	// mu guards handed and failures.
	mu sync.Mutex
}

var _ Player = (*fakePlayer)(nil)

// SetReplayGain records gain, and fails while failures remain.
//
// Parameters:
//   - gain: the settings.
//
// Returns:
//   - error: the failure, while any remain.
func (f *fakePlayer) SetReplayGain(_ context.Context, gain Settings) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.handed = append(f.handed, gain)

	if f.failures > 0 {
		f.failures--

		return errBroken
	}

	return nil
}

// calls returns a copy of the settings the player was handed.
//
// Returns:
//   - []Settings: the settings, in the order they were handed.
func (f *fakePlayer) calls() []Settings {
	f.mu.Lock()
	defer f.mu.Unlock()

	return slices.Clone(f.handed)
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

// TestRead covers reading the defaults, which turn ReplayGain off with the clip limit on, and
// reading the settings the user set.
func TestRead(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	cfg := newSettings(t)

	gain, err := Read(ctx, cfg)
	require.NoError(t, err)
	assert.Equal(t, Settings{Mode: ModeOff, Preamp: 0, Fallback: 0, Clip: true}, gain)

	for key, value := range map[string]string{
		settings.ReplayGainKey: "auto", settings.ReplayGainPreampKey: "-2.5", settings.ReplayGainClipKey: "false", settings.ReplayGainFallbackKey: "-6",
	} {
		_, err = cfg.Set(ctx, key, []string{value})
		require.NoError(t, err, key)
	}

	gain, err = Read(ctx, cfg)
	require.NoError(t, err)
	assert.Equal(t, Settings{Mode: ModeAuto, Preamp: -2.5, Fallback: -6, Clip: false}, gain)
}

// fakeSettings reads gofi's settings from texts, failing a key a set number of times, and hands out
// one change channel.
type fakeSettings struct {
	// texts are the stored settings by key. A key without one reads as its default.
	texts map[string]string
	// changes is the channel Changes hands out.
	changes chan struct{}
	// fail is the key whose reads fail.
	fail string
	// failures is how many more reads of the failing key fail.
	failures int
	// mu guards failures.
	mu sync.Mutex
}

var _ settings.Watcher = (*fakeSettings)(nil)

// Get returns key's stored text, or its default unless the key's reads still fail.
//
// Parameters:
//   - key: the setting's key.
//
// Returns:
//   - settings.Value: the value.
//   - error: the failure, while the key's reads fail.
func (f *fakeSettings) Get(_ context.Context, key string) (settings.Value, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if key == f.fail && f.failures > 0 {
		f.failures--

		return settings.Value{}, errBroken
	}

	def, err := settings.Builtin().Lookup(key)
	if err != nil {
		return settings.Value{}, err
	}

	text, ok := f.texts[key]
	if !ok {
		return settings.Value{Text: def.Default, Def: def, Default: true}, nil
	}

	return settings.Value{Text: text, Def: def, Default: false}, nil
}

// Changes returns the change channel, whatever keys are asked for.
//
// Returns:
//   - <-chan struct{}: the channel.
func (f *fakeSettings) Changes(context.Context, ...string) <-chan struct{} {
	return f.changes
}

// TestReadFailures covers each setting failing to read, and a stored mode that is not one.
func TestReadFailures(t *testing.T) {
	t.Parallel()

	// tests lists how the settings fail and the setting the error names.
	tests := []struct {
		// texts are the stored settings.
		texts map[string]string
		// name names the case.
		name string
		// fail is the setting whose read fails, if any.
		fail string
	}{
		{texts: nil, name: "mode", fail: settings.ReplayGainKey},
		{texts: map[string]string{settings.ReplayGainKey: "loud"}, name: "unknown mode", fail: ""},
		{texts: nil, name: "preamp", fail: settings.ReplayGainPreampKey},
		{texts: nil, name: "clip", fail: settings.ReplayGainClipKey},
		{texts: nil, name: "fallback", fail: settings.ReplayGainFallbackKey},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			cfg := &fakeSettings{texts: tt.texts, changes: nil, fail: tt.fail, failures: 1, mu: sync.Mutex{}}

			_, err := Read(t.Context(), cfg)
			require.ErrorContains(t, err, cmp.Or(tt.fail, settings.ReplayGainKey))
		})
	}
}

// TestWatchAppliesLive covers the watch handing the settings to the player when it starts, and
// again the moment a ReplayGain setting changes.
//
// It applies the change without a restart. A change to another setting, or one that sets a value
// already applied, hands nothing on. The watch ends with its context.
func TestWatchAppliesLive(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		cfg := newSettings(t)
		player := &fakePlayer{handed: nil, failures: 0, mu: sync.Mutex{}}
		log := zerolog.Nop()

		off := Settings{Mode: ModeOff, Preamp: 0, Fallback: 0, Clip: true}
		album := Settings{Mode: ModeAlbum, Preamp: 0, Fallback: 0, Clip: true}
		louder := Settings{Mode: ModeAlbum, Preamp: 3, Fallback: 0, Clip: true}

		ctx, stop := context.WithCancel(t.Context())

		var wg sync.WaitGroup

		wg.Go(func() { Watch(ctx, cfg, player, &log) })
		synctest.Wait()

		set := func(key, value string) {
			_, err := cfg.Set(t.Context(), key, []string{value})
			require.NoError(t, err)
			synctest.Wait()
		}

		set(settings.ReplayGainKey, "album")
		set("ui.theme", "nord")
		set(settings.ReplayGainKey, "album")
		set(settings.ReplayGainPreampKey, "3")

		stop()
		wg.Wait()
		assert.Equal(t, []Settings{off, album, louder}, player.calls())
	})
}

// TestWatchFailures covers the watch logging a failed read and a failed apply, and going on for the
// next change to apply. The watch ends when the settings close their channel.
func TestWatchFailures(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		changes := make(chan struct{}, 1)
		cfg := &fakeSettings{
			texts:   map[string]string{settings.ReplayGainKey: "track"},
			changes: changes, fail: settings.ReplayGainKey, failures: 1, mu: sync.Mutex{},
		}
		player := &fakePlayer{handed: nil, failures: 1, mu: sync.Mutex{}}

		var logged bytes.Buffer

		log := zerolog.New(&logged)
		track := Settings{Mode: ModeTrack, Preamp: 0, Fallback: 0, Clip: true}

		var wg sync.WaitGroup

		wg.Go(func() { Watch(t.Context(), cfg, player, &log) })
		synctest.Wait()
		assert.Contains(t, logged.String(), "could not read the ReplayGain settings")

		changes <- struct{}{}

		synctest.Wait()
		assert.Contains(t, logged.String(), "could not apply the ReplayGain settings")

		changes <- struct{}{}

		synctest.Wait()

		close(changes)
		wg.Wait()
		assert.Equal(t, []Settings{track, track}, player.calls(), "the failed apply is tried again")
	})
}
