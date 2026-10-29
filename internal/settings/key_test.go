// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"context"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/store"
)

// TestGet covers a typed read of an unset setting, of a stored one, of a key whose kind does not
// decode to the key's type, and of an unknown key.
func TestGet(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	s, _ := newSettings(t)

	level, err := Get(ctx, s, Key[int]{name: "audio.level"})
	require.NoError(t, err)
	assert.Equal(t, 5, level, "an unset setting reads as its default")

	_, err = s.Set(ctx, "audio.level", []string{"7"})
	require.NoError(t, err)

	level, err = Get(ctx, s, Key[int]{name: "audio.level"})
	require.NoError(t, err)
	assert.Equal(t, 7, level)

	_, err = Get(ctx, s, Key[bool]{name: "audio.level"})
	require.ErrorIs(t, err, ErrWrongKind)

	_, err = Get(ctx, s, Key[int]{name: "audio.nothing"})
	require.ErrorIs(t, err, ErrUnknownKey)
}

// TestKeysMatchDefs covers every typed key naming a built-in setting whose kind decodes to the
// key's type, so no typed read fails for its kind.
func TestKeysMatchDefs(t *testing.T) {
	t.Parallel()

	st, err := store.OpenEmpty(t.Context())
	require.NoError(t, err)
	t.Cleanup(func() { _ = st.Close() })

	s := New(st, Builtin())
	reads := map[string]func(ctx context.Context) error{
		ReplayGain.Name():         func(ctx context.Context) error { return getErr(ctx, s, ReplayGain) },
		ReplayGainPreamp.Name():   func(ctx context.Context) error { return getErr(ctx, s, ReplayGainPreamp) },
		ReplayGainClip.Name():     func(ctx context.Context) error { return getErr(ctx, s, ReplayGainClip) },
		ReplayGainFallback.Name(): func(ctx context.Context) error { return getErr(ctx, s, ReplayGainFallback) },
		Autostart.Name():          func(ctx context.Context) error { return getErr(ctx, s, Autostart) },
		Notifications.Name():      func(ctx context.Context) error { return getErr(ctx, s, Notifications) },
		Tray.Name():               func(ctx context.Context) error { return getErr(ctx, s, Tray) },
		ReportClicks.Name():       func(ctx context.Context) error { return getErr(ctx, s, ReportClicks) },
	}

	for name, get := range reads {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			require.NoError(t, get(t.Context()))
		})
	}
}

// getErr reads a typed setting and keeps only the failure.
//
// Parameters:
//   - ctx: bounds the read.
//   - r: the settings.
//   - k: the setting.
//
// Returns:
//   - error: the read failure.
func getErr[T any](ctx context.Context, r Reader, k Key[T]) error {
	_, err := Get(ctx, r, k)

	return err
}

// TestWatch covers a watch delivering:
//   - the current value first.
//   - the new value after a change to its setting.
//   - nothing after a change to another setting.
//   - only the latest value to a reader that fell behind.
//
// It also covers the channel closing once its context ends.
func TestWatch(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		s, _ := newSettings(t)
		ctx, stop := context.WithCancel(t.Context())
		readings := Watch(ctx, s, Key[int]{name: "audio.level"})

		first := <-readings
		require.NoError(t, first.Err)
		assert.Equal(t, 5, first.Value)
		assert.True(t, first.Default)

		_, err := s.Set(ctx, "ui.mouse", []string{"false"})
		require.NoError(t, err)
		synctest.Wait()
		assert.Empty(t, readings, "a change to another setting delivers nothing")

		_, err = s.Set(ctx, "audio.level", []string{"7"})
		require.NoError(t, err)
		synctest.Wait()

		_, err = s.Set(ctx, "audio.level", []string{"8"})
		require.NoError(t, err)
		synctest.Wait()

		latest := <-readings
		require.NoError(t, latest.Err)
		assert.Equal(t, 8, latest.Value, "a reader that fell behind gets the latest value")
		assert.False(t, latest.Default)

		stop()
		synctest.Wait()

		_, ok := <-readings
		assert.False(t, ok, "the channel closes when its context ends")
	})
}

// TestWatchFailure covers a watch delivering a read failure as a reading.
func TestWatchFailure(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		s, _ := newSettings(t)
		reading := <-Watch(t.Context(), s, Key[bool]{name: "audio.level"})

		require.ErrorIs(t, reading.Err, ErrWrongKind)
		assert.False(t, reading.Value)
	})
}
