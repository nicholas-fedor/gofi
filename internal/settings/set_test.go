// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"database/sql"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestSetGetReset covers Get, Set, Int and Reset on one key:
//   - defaults and stored values.
//   - setting the default storing nothing.
//   - the errors for invalid values, unknown keys and a typed read of the wrong kind.
func TestSetGetReset(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	s, _ := newSettings(t)

	value, err := s.Get(ctx, "audio.rate")
	require.NoError(t, err)
	assert.True(t, value.Default)
	assert.Equal(t, "44100", value.Text)

	value, err = s.Set(ctx, "audio.rate", []string{"48000"})
	require.NoError(t, err)
	assert.False(t, value.Default)

	rate, err := Get(ctx, s, Key[int]{name: "audio.rate"})
	require.NoError(t, err)
	assert.Equal(t, 48000, rate)

	_, err = s.Set(ctx, "audio.rate", []string{"44100"})
	require.NoError(t, err)

	value, err = s.Get(ctx, "audio.rate")
	require.NoError(t, err)
	assert.True(t, value.Default, "setting the default stores nothing")

	_, err = s.Set(ctx, "audio.rate", []string{"48000"})
	require.NoError(t, err)
	require.NoError(t, s.Reset(ctx, "audio.rate"))

	rate, err = Get(ctx, s, Key[int]{name: "audio.rate"})
	require.NoError(t, err)
	assert.Equal(t, 44100, rate)

	_, err = s.Set(ctx, "audio.rate", []string{"22050"})
	require.ErrorIs(t, err, ErrInvalidValue)
	_, err = s.Set(ctx, "nope", []string{"1"})
	require.ErrorIs(t, err, ErrUnknownKey)
	require.ErrorIs(t, s.Reset(ctx, "nope"), ErrUnknownKey)
	_, err = s.Get(ctx, "nope")
	require.ErrorIs(t, err, ErrUnknownKey)

	_, err = Get(ctx, s, Key[[]string]{name: "audio.rate"})
	require.ErrorIs(t, err, ErrWrongKind)
}

// TestResetAllKeepsUnknownKeys covers List and Reset of every key when the store holds
// a key this registry does not know, as written by a newer gofi. The unknown key is
// neither listed nor removed.
func TestResetAllKeepsUnknownKeys(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	s, st := newSettings(t)

	_, err := s.Set(ctx, "ui.theme", []string{"nord"})
	require.NoError(t, err)

	require.NoError(t, st.Write(ctx, func(tx *sql.Tx) error {
		_, execErr := tx.ExecContext(ctx,
			"INSERT INTO settings (key, value, updated_at) VALUES ('future.key', 'x', 0)")

		return execErr
	}))

	values, err := s.List(ctx)
	require.NoError(t, err)
	require.Len(t, values, 5, "unknown keys are not listed")

	require.NoError(t, s.Reset(ctx, ""))

	value, err := s.Get(ctx, "ui.theme")
	require.NoError(t, err)
	assert.True(t, value.Default)

	var kept string
	require.NoError(t, st.Read().QueryRowContext(ctx,
		"SELECT value FROM settings WHERE key = 'future.key'").Scan(&kept))
	assert.Equal(t, "x", kept, "a newer gofi's settings survive a reset")
}

// TestSetAll covers storing several settings in one write:
//   - the keys come back sorted.
//   - a value equal to its default is stored as unset.
//   - watchers hear of the write once.
//   - an unknown key or an invalid value fails before anything is written.
func TestSetAll(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	s, _ := newSettings(t)
	changes := s.Changes(ctx)

	keys, err := s.SetAll(ctx, map[string][]string{
		"ui.theme": {"nord"}, "audio.level": {"9"}, "local.paths": {"/music/a", "/music/b"}, "ui.mouse": {"true"},
	})
	require.NoError(t, err)
	assert.Equal(t, []string{"audio.level", "local.paths", "ui.mouse", "ui.theme"}, keys)
	assert.True(t, pending(changes))
	assert.False(t, pending(changes), "one write tells each watcher once")

	theme, err := s.Get(ctx, "ui.theme")
	require.NoError(t, err)
	assert.Equal(t, Value{Text: "nord", Def: theme.Def, Default: false}, theme)

	mouse, err := s.Get(ctx, "ui.mouse")
	require.NoError(t, err)
	assert.True(t, mouse.Default, "the default is stored as unset")

	paths, err := Get(ctx, s, Key[[]string]{name: "local.paths"})
	require.NoError(t, err)
	assert.Equal(t, []string{"/music/a", "/music/b"}, paths)

	// tests lists the values that fail, each alongside a valid change that is not written either.
	tests := []struct {
		want   error
		values map[string][]string
		name   string
	}{
		{name: "unknown key", values: map[string][]string{"ui.theme": {"gofi"}, "no.such": {"1"}}, want: ErrUnknownKey},
		{name: "invalid value", values: map[string][]string{"ui.theme": {"gofi"}, "audio.rate": {"1"}}, want: ErrInvalidValue},
	}

	for _, tt := range tests {
		_, err = s.SetAll(ctx, tt.values)
		require.ErrorIs(t, err, tt.want, tt.name)

		theme, err = s.Get(ctx, "ui.theme")
		require.NoError(t, err)
		assert.Equal(t, "nord", theme.Text, "%s: nothing is written", tt.name)
	}

	assert.False(t, pending(changes), "a failed write tells nobody")
}
