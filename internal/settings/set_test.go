// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/store"
)

// TestSetGetReset covers Get, Set, Int, and Reset on one key:
//   - defaults and stored values.
//   - setting the default storing nothing.
//   - the errors for invalid values, unknown keys, and a typed read of the wrong kind.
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
	require.ErrorIs(t, err, errWrongKind)
}

// TestResetAllKeepsUnknownKeys covers List and Reset of every key when the store has a key this
// registry does not know, as written by a newer gofi. The unknown key is neither listed nor
// removed.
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

// pending reports whether a change is waiting on ch, without waiting for one.
//
// Parameters:
//   - ch: the channel from Changes.
//
// Returns:
//   - bool: whether a value was waiting.
func pending(ch <-chan struct{}) bool {
	select {
	case _, ok := <-ch:
		return ok
	default:
		return false
	}
}

// TestChanges covers:
//   - every watcher hearing each kind of change: Set, Reset, and Import.
//   - several changes before a read leaving one value to read.
//   - a failed Set telling nobody.
//   - a watcher's channel closing once its context ends while the others still hear changes.
func TestChanges(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	s, _ := newSettings(t)

	first, second := s.Changes(ctx), s.Changes(ctx)
	assert.False(t, pending(first), "nothing changed yet")

	_, err := s.Set(ctx, "audio.level", []string{"7"})
	require.NoError(t, err)
	assert.True(t, pending(first))
	assert.True(t, pending(second))

	_, err = s.Set(ctx, "audio.level", []string{"8"})
	require.NoError(t, err)
	require.NoError(t, s.Reset(ctx, "audio.level"))
	assert.True(t, pending(first))
	assert.False(t, pending(first), "changes made while a watcher was busy collapse into one")
	assert.True(t, pending(second))

	_, err = s.Set(ctx, "audio.level", []string{"loud"})
	require.ErrorIs(t, err, ErrInvalidValue)
	assert.False(t, pending(first), "a failed change tells nobody")

	_, err = importTOML(ctx, s, strings.NewReader("[audio]\nlevel = 3\n"))
	require.NoError(t, err)
	assert.True(t, pending(first))
	assert.True(t, pending(second))
}

// TestChangesClose covers a watcher's channel closing once its context ends, which leaves the list
// of watchers, while another watcher still hears changes.
func TestChangesClose(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		s, _ := newSettings(t)

		watchCtx, stop := context.WithCancel(t.Context())
		closing, staying := s.Changes(watchCtx), s.Changes(t.Context())

		stop()
		synctest.Wait()

		_, ok := <-closing
		assert.False(t, ok, "the channel closes when its context ends")

		_, err := s.Set(t.Context(), "audio.level", []string{"7"})
		require.NoError(t, err)
		assert.True(t, pending(staying))

		s.mu.Lock()
		assert.Len(t, s.watchers, 1)
		s.mu.Unlock()
	})
}

// TestChangesKeyed covers a watcher that names keys hearing only of changes to those keys, with a
// reset of every setting counting as one. A watcher without keys hears of every change.
func TestChangesKeyed(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	s, _ := newSettings(t)

	level, every := s.Changes(ctx, "audio.level", "audio.rate"), s.Changes(ctx)

	_, err := s.Set(ctx, "ui.mouse", []string{"false"})
	require.NoError(t, err)
	assert.False(t, pending(level), "a change to another setting is not heard")
	assert.True(t, pending(every))

	_, err = s.SetAll(ctx, map[string][]string{"ui.theme": {"nord"}, "audio.rate": {"48000"}})
	require.NoError(t, err)
	assert.True(t, pending(level), "one of several changed settings is enough")
	assert.True(t, pending(every))

	require.NoError(t, s.Reset(ctx, ""))
	assert.True(t, pending(level), "a reset of every setting is heard")
	assert.True(t, pending(every))
}

// TestBoolGate covers a gate that reads its setting, and hears of a change to it but not of a
// change to another setting.
func TestBoolGate(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		st, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{})
		require.NoError(t, err)

		defer func() { _ = st.Close() }()

		s := New(st, Builtin())
		gate := NewBoolGate(s, Tray)
		changes := gate.Changes(t.Context())

		on, err := gate.Enabled(t.Context())
		require.NoError(t, err)
		assert.True(t, on, "the tray shows by default")

		_, err = s.Set(t.Context(), NotificationsKey, []string{"false"})
		require.NoError(t, err)
		synctest.Wait()

		select {
		case <-changes:
			require.FailNow(t, "another setting changed the gate")
		default:
		}

		_, err = s.Set(t.Context(), TrayKey, []string{"false"})
		require.NoError(t, err)
		synctest.Wait()

		select {
		case <-changes:
		default:
			require.FailNow(t, "the gate did not hear of its setting")
		}

		on, err = gate.Enabled(t.Context())
		require.NoError(t, err)
		assert.False(t, on)
	})
}
