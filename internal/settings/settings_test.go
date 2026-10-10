// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"bytes"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/store"
)

// newSettings opens an empty store in a temporary folder and returns Settings over
// testRegistry along with the store, which is closed when the test ends.
func newSettings(t *testing.T) (*Settings, *store.Store) {
	t.Helper()

	st, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{})
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, st.Close()) })

	return New(st, testRegistry()), st
}

// TestSetGetReset covers Get, Set, Int and Reset on one key: defaults, stored values,
// setting the default storing nothing, and the errors for invalid values, unknown keys
// and a typed read of the wrong kind.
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

	rate, err := s.Int(ctx, "audio.rate")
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

	rate, err = s.Int(ctx, "audio.rate")
	require.NoError(t, err)
	assert.Equal(t, 44100, rate)

	_, err = s.Set(ctx, "audio.rate", []string{"22050"})
	require.ErrorIs(t, err, ErrInvalidValue)
	_, err = s.Set(ctx, "nope", []string{"1"})
	require.ErrorIs(t, err, ErrUnknownKey)
	require.ErrorIs(t, s.Reset(ctx, "nope"), ErrUnknownKey)
	_, err = s.Get(ctx, "nope")
	require.ErrorIs(t, err, ErrUnknownKey)

	_, err = s.Paths(ctx, "audio.rate")
	require.ErrorIs(t, err, ErrWrongKind)
}

// TestBool covers Bool reading a boolean setting's default, a stored value and the default
// again after a reset, and refusing a setting of another kind or an unknown key.
func TestBool(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	s, _ := newSettings(t)

	on, err := s.Bool(ctx, "ui.mouse")
	require.NoError(t, err)
	assert.True(t, on)

	_, err = s.Set(ctx, "ui.mouse", []string{"false"})
	require.NoError(t, err)

	on, err = s.Bool(ctx, "ui.mouse")
	require.NoError(t, err)
	assert.False(t, on)

	require.NoError(t, s.Reset(ctx, "ui.mouse"))

	on, err = s.Bool(ctx, "ui.mouse")
	require.NoError(t, err)
	assert.True(t, on)

	_, err = s.Bool(ctx, "audio.rate")
	require.ErrorIs(t, err, ErrWrongKind)

	_, err = s.Bool(ctx, "nope")
	require.ErrorIs(t, err, ErrUnknownKey)
}

// TestBuiltinSearchLocal covers the built-in search.local setting, which keeps the music
// folders in search until it is turned off.
func TestBuiltinSearchLocal(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	_, st := newSettings(t)
	s := New(st, Builtin())

	def, err := Builtin().Lookup("search.local")
	require.NoError(t, err)
	assert.Equal(t, KindBool, def.Kind)
	assert.NotEmpty(t, def.Doc)

	on, err := s.Bool(ctx, "search.local")
	require.NoError(t, err)
	assert.True(t, on, "the music folders start in search")

	_, err = s.Set(ctx, "search.local", []string{"false"})
	require.NoError(t, err)

	on, err = s.Bool(ctx, "search.local")
	require.NoError(t, err)
	assert.False(t, on)
}

// TestBuiltinMouse covers the built-in ui.mouse setting, which keeps the mouse in gofi until it
// is turned off, and takes effect when gofi starts.
func TestBuiltinMouse(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	_, st := newSettings(t)
	s := New(st, Builtin())

	def, err := Builtin().Lookup("ui.mouse")
	require.NoError(t, err)
	assert.Equal(t, KindBool, def.Kind)
	assert.True(t, def.Restart, "the mouse mode is set when gofi starts")
	assert.NotEmpty(t, def.Doc)

	on, err := s.Bool(ctx, "ui.mouse")
	require.NoError(t, err)
	assert.True(t, on, "gofi takes the mouse by default")

	_, err = s.Set(ctx, "ui.mouse", []string{"false"})
	require.NoError(t, err)

	on, err = s.Bool(ctx, "ui.mouse")
	require.NoError(t, err)
	assert.False(t, on)
}

// TestBuiltinFirstRun covers the built-in ui.first_run setting, which shows the first run until
// Skip or Start turns it off, and which a reset brings back. It needs no restart, since gofi
// reads it as it starts.
func TestBuiltinFirstRun(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	_, st := newSettings(t)
	s := New(st, Builtin())

	def, err := Builtin().Lookup("ui.first_run")
	require.NoError(t, err)
	assert.Equal(t, KindBool, def.Kind)
	assert.False(t, def.Restart)
	assert.NotEmpty(t, def.Doc)

	on, err := s.Bool(ctx, "ui.first_run")
	require.NoError(t, err)
	assert.True(t, on, "the first run shows by default")

	_, err = s.Set(ctx, "ui.first_run", []string{"false"})
	require.NoError(t, err)

	on, err = s.Bool(ctx, "ui.first_run")
	require.NoError(t, err)
	assert.False(t, on)

	require.NoError(t, s.Reset(ctx, "ui.first_run"))

	on, err = s.Bool(ctx, "ui.first_run")
	require.NoError(t, err)
	assert.True(t, on, "a reset brings the first run back")
}

// TestBuiltinNotificationsEnabled covers the built-in notifications.enabled setting, which shows
// desktop notifications until it is turned off, and takes effect without a restart, because the
// notifications read it before each one.
func TestBuiltinNotificationsEnabled(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	_, st := newSettings(t)
	s := New(st, Builtin())

	def, err := Builtin().Lookup("notifications.enabled")
	require.NoError(t, err)
	assert.Equal(t, KindBool, def.Kind)
	assert.NotEmpty(t, def.Doc)
	assert.False(t, def.Restart)

	on, err := s.Bool(ctx, "notifications.enabled")
	require.NoError(t, err)
	assert.True(t, on, "notifications start on")

	_, err = s.Set(ctx, "notifications.enabled", []string{"false"})
	require.NoError(t, err)

	on, err = s.Bool(ctx, "notifications.enabled")
	require.NoError(t, err)
	assert.False(t, on)
}

// TestBuiltinScrobble covers the built-in scrobbling settings: each is a boolean that starts on
// and takes effect without a restart, because the scrobbler reads it before each submission.
func TestBuiltinScrobble(t *testing.T) {
	t.Parallel()

	for _, key := range []string{"scrobble.listenbrainz", "scrobble.lastfm", "scrobble.servers"} {
		t.Run(key, func(t *testing.T) {
			t.Parallel()

			ctx := t.Context()
			_, st := newSettings(t)
			s := New(st, Builtin())

			def, err := Builtin().Lookup(key)
			require.NoError(t, err)
			assert.Equal(t, KindBool, def.Kind)
			assert.NotEmpty(t, def.Doc)
			assert.False(t, def.Restart)

			on, err := s.Bool(ctx, key)
			require.NoError(t, err)
			assert.True(t, on, "scrobbling starts on")

			_, err = s.Set(ctx, key, []string{"false"})
			require.NoError(t, err)

			on, err = s.Bool(ctx, key)
			require.NoError(t, err)
			assert.False(t, on)
		})
	}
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

// TestExportImportRoundTrip covers exporting settings to TOML and importing them into
// a fresh store, which reports every key and reproduces the same values.
func TestExportImportRoundTrip(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	src, _ := newSettings(t)

	_, err := src.Set(ctx, "audio.rate", []string{"48000"})
	require.NoError(t, err)
	_, err = src.Set(ctx, "ui.mouse", []string{"false"})
	require.NoError(t, err)
	_, err = src.Set(ctx, "library.paths", []string{"/music/a", "/music/b c"})
	require.NoError(t, err)

	var buf bytes.Buffer
	require.NoError(t, src.Export(ctx, &buf))
	assert.Contains(t, buf.String(), "[audio]")
	assert.Contains(t, buf.String(), "rate = 48000")

	dst, _ := newSettings(t)
	keys, err := dst.Import(ctx, &buf)
	require.NoError(t, err)
	assert.Equal(t, []string{
		"audio.level", "audio.rate", "library.paths", "ui.mouse", "ui.theme",
	}, keys)

	srcValues, err := src.List(ctx)
	require.NoError(t, err)
	dstValues, err := dst.List(ctx)
	require.NoError(t, err)
	assert.Equal(t, srcValues, dstValues)

	paths, err := dst.Paths(ctx, "library.paths")
	require.NoError(t, err)
	assert.Equal(t, []string{"/music/a", "/music/b c"}, paths)
}

// TestImportIsAllOrNothing covers Import of documents with one bad entry, which fails
// without writing the valid entries either.
func TestImportIsAllOrNothing(t *testing.T) {
	t.Parallel()

	// tests lists import documents that each pair a valid theme with one bad entry.
	tests := []struct {
		name string
		doc  string
	}{
		{name: "unknown key", doc: "[ui]\ntheme = \"nord\"\n[future]\nkey = 1\n"},
		{name: "invalid value", doc: "[ui]\ntheme = \"nord\"\n[audio]\nrate = 22050\n"},
		{name: "wrong type", doc: "[ui]\ntheme = \"nord\"\n[audio]\nrate = 4.5\n"},
		{name: "list of numbers", doc: "[ui]\ntheme = \"nord\"\n[library]\npaths = [1]\n"},
		{name: "not toml", doc: "theme = = nord"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ctx := t.Context()
			s, _ := newSettings(t)

			_, err := s.Import(ctx, strings.NewReader(tt.doc))
			require.Error(t, err)

			value, err := s.Get(ctx, "ui.theme")
			require.NoError(t, err)
			assert.True(t, value.Default, "nothing is written when any value fails")
		})
	}
}

// TestDisplay covers Value.Display, which lists paths one per line, shows unparsable
// paths text as is, and shows other kinds unchanged.
func TestDisplay(t *testing.T) {
	t.Parallel()

	paths := Value{Def: Def{Kind: KindPaths}, Text: `["/a","/b"]`}
	assert.Equal(t, "/a\n/b", paths.Display())

	broken := Value{Def: Def{Kind: KindPaths}, Text: "oops"}
	assert.Equal(t, "oops", broken.Display())

	plain := Value{Def: Def{Kind: KindInt}, Text: "5"}
	assert.Equal(t, "5", plain.Display())
}
