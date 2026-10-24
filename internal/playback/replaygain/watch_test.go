// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package replaygain

import (
	"bytes"
	"context"
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"testing/synctest"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/replaygain/mocks"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// errBroken is the failure the fakes inject.
var errBroken = errors.New("broken")

// newSettings opens an empty store in a temporary folder and returns gofi's settings over it,
// closing the store when the test ends.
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
	assert.Equal(t, playback.GainSettings{Mode: playback.GainOff, Preamp: 0, Fallback: 0, Clip: true}, gain)

	for key, value := range map[string]string{
		settings.ReplayGainKey: "auto", settings.ReplayGainPreampKey: "-2.5", settings.ReplayGainClipKey: "false", settings.ReplayGainFallbackKey: "-6",
	} {
		_, err = cfg.Set(ctx, key, []string{value})
		require.NoError(t, err, key)
	}

	gain, err = Read(ctx, cfg)
	require.NoError(t, err)
	assert.Equal(t, playback.GainSettings{Mode: playback.GainAuto, Preamp: -2.5, Fallback: -6, Clip: false}, gain)
}

// TestReadFailures covers each setting failing to read, and a stored mode that is not one.
func TestReadFailures(t *testing.T) {
	t.Parallel()

	mode := settings.Value{Text: "auto", Def: settings.Def{}, Default: false}

	// tests lists how the settings fail and the setting the error names.
	tests := []struct {
		// name names the case.
		name string
		// fail sets up the reads up to the failing one.
		fail func(cfg *mocks.MockSettingReader)
		// want is the setting the error names.
		want string
	}{
		{
			name: "mode",
			fail: func(cfg *mocks.MockSettingReader) {
				cfg.EXPECT().Get(mock.Anything, settings.ReplayGainKey).Return(settings.Value{}, errBroken)
			},
			want: settings.ReplayGainKey,
		},
		{
			name: "unknown mode",
			fail: func(cfg *mocks.MockSettingReader) {
				cfg.EXPECT().Get(mock.Anything, settings.ReplayGainKey).Return(settings.Value{Text: "loud"}, nil)
			},
			want: settings.ReplayGainKey,
		},
		{
			name: "preamp",
			fail: func(cfg *mocks.MockSettingReader) {
				cfg.EXPECT().Get(mock.Anything, settings.ReplayGainKey).Return(mode, nil)
				cfg.EXPECT().Float(mock.Anything, settings.ReplayGainPreampKey).Return(0, errBroken)
			},
			want: settings.ReplayGainPreampKey,
		},
		{
			name: "clip",
			fail: func(cfg *mocks.MockSettingReader) {
				cfg.EXPECT().Get(mock.Anything, settings.ReplayGainKey).Return(mode, nil)
				cfg.EXPECT().Float(mock.Anything, settings.ReplayGainPreampKey).Return(0, nil)
				cfg.EXPECT().Bool(mock.Anything, settings.ReplayGainClipKey).Return(false, errBroken)
			},
			want: settings.ReplayGainClipKey,
		},
		{
			name: "fallback",
			fail: func(cfg *mocks.MockSettingReader) {
				cfg.EXPECT().Get(mock.Anything, settings.ReplayGainKey).Return(mode, nil)
				cfg.EXPECT().Float(mock.Anything, settings.ReplayGainPreampKey).Return(0, nil)
				cfg.EXPECT().Bool(mock.Anything, settings.ReplayGainClipKey).Return(true, nil)
				cfg.EXPECT().Float(mock.Anything, settings.ReplayGainFallbackKey).Return(0, errBroken)
			},
			want: settings.ReplayGainFallbackKey,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			cfg := mocks.NewMockSettingReader(t)
			tt.fail(cfg)

			_, err := Read(t.Context(), cfg)
			require.ErrorContains(t, err, tt.want)
		})
	}
}

// TestWatchAppliesLive covers the watch handing the settings to the player when it starts, and
// again the moment a ReplayGain setting changes, so the change applies without a restart. A
// change to another setting, or one that sets a value already applied, hands nothing on, and
// the watch ends with its context.
func TestWatchAppliesLive(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		cfg := newSettings(t)
		player := mocks.NewMockPlayer(t)
		log := zerolog.Nop()

		off := playback.GainSettings{Mode: playback.GainOff, Preamp: 0, Fallback: 0, Clip: true}
		album := playback.GainSettings{Mode: playback.GainAlbum, Preamp: 0, Fallback: 0, Clip: true}
		louder := playback.GainSettings{Mode: playback.GainAlbum, Preamp: 3, Fallback: 0, Clip: true}

		player.EXPECT().SetReplayGain(mock.Anything, off).Return(nil).Once()
		player.EXPECT().SetReplayGain(mock.Anything, album).Return(nil).Once()
		player.EXPECT().SetReplayGain(mock.Anything, louder).Return(nil).Once()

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
	})
}

// TestWatchFailures covers the watch logging a failed read and a failed apply and going on, so
// the next change still applies, and ending when the settings close their channel.
func TestWatchFailures(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		cfg := mocks.NewMockSettingReader(t)
		player := mocks.NewMockPlayer(t)
		changes := make(chan struct{}, 1)

		var logged bytes.Buffer

		log := zerolog.New(&logged)
		track := playback.GainSettings{Mode: playback.GainTrack, Preamp: 0, Fallback: 0, Clip: true}

		cfg.EXPECT().Changes(mock.Anything).Return(changes)
		cfg.EXPECT().Get(mock.Anything, settings.ReplayGainKey).Return(settings.Value{}, errBroken).Once()
		cfg.EXPECT().Get(mock.Anything, settings.ReplayGainKey).Return(settings.Value{Text: "track"}, nil).Times(2)
		cfg.EXPECT().Float(mock.Anything, mock.Anything).Return(0, nil)
		cfg.EXPECT().Bool(mock.Anything, settings.ReplayGainClipKey).Return(true, nil)
		player.EXPECT().SetReplayGain(mock.Anything, track).Return(errBroken).Once()
		player.EXPECT().SetReplayGain(mock.Anything, track).Return(nil).Once()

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
	})
}
