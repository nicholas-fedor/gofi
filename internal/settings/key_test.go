// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"context"
	"errors"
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
	require.ErrorIs(t, err, errWrongKind)

	_, err = Get(ctx, s, Key[int]{name: "audio.nothing"})
	require.ErrorIs(t, err, ErrUnknownKey)
}

// TestPut covers storing a typed setting of each kind, which then reads back as stored, and a
// value the setting refuses, which stores nothing.
func TestPut(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	s, _ := newSettings(t)

	require.NoError(t, Put(ctx, s, Key[int]{name: "audio.level"}, 7))
	require.NoError(t, Put(ctx, s, Key[bool]{name: "ui.mouse"}, false))
	require.NoError(t, Put(ctx, s, Key[string]{name: "ui.theme"}, "rose-pine"))
	require.NoError(t, Put(ctx, s, Key[[]string]{name: "local.paths"}, []string{"/music", "/nas/music"}))

	level, err := Get(ctx, s, Key[int]{name: "audio.level"})
	require.NoError(t, err)
	assert.Equal(t, 7, level)

	mouse, err := Get(ctx, s, Key[bool]{name: "ui.mouse"})
	require.NoError(t, err)
	assert.False(t, mouse)

	theme, err := Get(ctx, s, Key[string]{name: "ui.theme"})
	require.NoError(t, err)
	assert.Equal(t, "rose-pine", theme)

	paths, err := Get(ctx, s, Key[[]string]{name: "local.paths"})
	require.NoError(t, err)
	assert.Equal(t, []string{"/music", "/nas/music"}, paths)

	require.Error(t, Put(ctx, s, Key[int]{name: "audio.rate"}, 22_050), "a value outside the choices")

	rate, err := Get(ctx, s, Key[int]{name: "audio.rate"})
	require.NoError(t, err)
	assert.Equal(t, 44_100, rate, "a refused value stores nothing")
}

// TestKeysMatchDefs covers the typed keys. Each is the key of a built-in setting whose kind
// decodes to the key's type. A typed read then cannot fail for the setting's kind.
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
		Motion.Name():             func(ctx context.Context) error { return getErr(ctx, s, Motion) },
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
//   - only the latest value to a reader that was slower than the changes.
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

		require.ErrorIs(t, reading.Err, errWrongKind)
		assert.False(t, reading.Value)
	})
}

// TestQuitsServe covers reading what "q" does. The default closes the TUI, and "quit" makes it
// quit gofi serve. A failed read, here of settings that do not define ui.q, is reported with the
// key.
func TestQuitsServe(t *testing.T) {
	t.Parallel()

	cfg := newBuiltinSettings(t)

	quits, err := QuitsServe(t.Context(), cfg)
	require.NoError(t, err)
	assert.False(t, quits, "the default closes the TUI")

	_, err = cfg.Set(t.Context(), QActionKey, []string{quitsServe})
	require.NoError(t, err)

	quits, err = QuitsServe(t.Context(), cfg)
	require.NoError(t, err)
	assert.True(t, quits)

	_, err = QuitsServe(t.Context(), New(nil, newRegistry(nil)))
	require.ErrorIs(t, err, ErrUnknownKey)
	assert.ErrorContains(t, err, QActionKey)
}

// errLocked is the failure of a settings reader whose database is locked.
var errLocked = errors.New("database locked")

// textReader is settings with the same text for every key, under the key's built-in definition.
type textReader struct {
	// text is the value of every key.
	text string
}

// Get returns the fixed text.
//
// Parameters:
//   - _: unused.
//   - key: the setting.
//
// Returns:
//   - Value: the value, with the fixed text and the key's definition.
//   - error: the lookup failure of a key no built-in setting has.
func (r textReader) Get(_ context.Context, key string) (Value, error) {
	def, err := Builtin().Lookup(key)
	if err != nil {
		return Value{}, err
	}

	return Value{Text: r.text, Def: def, Default: false}, nil
}

// lockedReader is settings that cannot be read.
type lockedReader struct{}

// Get fails.
//
// Returns:
//   - Value: always the zero value.
//   - error: always the failure of a locked database.
func (lockedReader) Get(context.Context, string) (Value, error) {
	return Value{}, errLocked
}

// TestLocalSearch covers reading search.local: a boolean reads as itself, and a value that is not
// a boolean or a failed read is reported with the key.
func TestLocalSearch(t *testing.T) {
	t.Parallel()

	tests := []struct {
		cfg     Reader
		wantErr error
		name    string
		want    bool
		failed  bool
	}{
		{name: "off", cfg: textReader{text: TextFalse}, want: false},
		{name: "on", cfg: textReader{text: TextTrue}, want: true},
		{name: "not a boolean", cfg: textReader{text: "maybe"}, failed: true},
		{name: "unreadable", cfg: lockedReader{}, wantErr: errLocked, failed: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			on, err := LocalSearch(t.Context(), tt.cfg)
			if !tt.failed {
				require.NoError(t, err)
				assert.Equal(t, tt.want, on)

				return
			}

			require.ErrorContains(t, err, SearchLocalKey)

			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
			}
		})
	}
}
