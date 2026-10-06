// Copyright (c) 2026 - Nicholas Fedor <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"bytes"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/store"
)

func testRegistry() *Registry {
	return NewRegistry([]Def{
		{Key: "audio.rate", Kind: KindInt, Default: "44100", Choices: []string{"44100", "48000"}},
		{Key: "audio.level", Kind: KindInt, Default: "5"},
		{Key: "ui.mouse", Kind: KindBool, Default: "true"},
		{Key: "ui.theme", Kind: KindString, Default: "gofi"},
		{Key: "library.paths", Kind: KindPaths, Default: "[]"},
	})
}

func newSettings(t *testing.T) (*Settings, *store.Store) {
	t.Helper()

	st, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{})
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, st.Close()) })

	return New(st, testRegistry()), st
}

func TestParse(t *testing.T) {
	t.Parallel()

	home, err := os.UserHomeDir()
	require.NoError(t, err)

	cwd, err := os.Getwd()
	require.NoError(t, err)

	reg := testRegistry()

	tests := []struct {
		key  string
		want string
		args []string
		ok   bool
	}{
		{key: "audio.rate", args: []string{"48000"}, want: "48000", ok: true},
		{key: "audio.rate", args: []string{" 44100 "}, want: "44100", ok: true},
		{key: "audio.rate", args: []string{"22050"}},
		{key: "audio.rate", args: []string{"fast"}},
		{key: "audio.rate", args: []string{"44100", "48000"}},
		{key: "audio.rate"},
		{key: "audio.level", args: []string{"007"}, want: "7", ok: true},
		{key: "ui.mouse", args: []string{"FALSE"}, want: "false", ok: true},
		{key: "ui.mouse", args: []string{"yes"}},
		{key: "ui.theme", args: []string{"Nord"}, want: "Nord", ok: true},
		{
			key:  "library.paths",
			args: []string{"~/Music", "~/Music", "rel/dir", "/mnt/a b"},
			want: `["` + filepath.Join(home, "Music") + `","` + filepath.Join(cwd, "rel", "dir") +
				`","/mnt/a b"]`,
			ok: true,
		},
		{key: "library.paths", want: "[]", ok: true},
		{key: "library.paths", args: []string{" "}},
	}

	for _, tt := range tests {
		def, lookupErr := reg.Lookup(tt.key)
		require.NoError(t, lookupErr)

		got, parseErr := def.Parse(tt.args)
		if !tt.ok {
			require.ErrorIs(t, parseErr, ErrInvalidValue, "%s %q", tt.key, tt.args)

			continue
		}

		require.NoError(t, parseErr, "%s %q", tt.key, tt.args)
		assert.Equal(t, tt.want, got, "%s %q", tt.key, tt.args)
	}

	_, err = reg.Lookup("nope")
	require.ErrorIs(t, err, ErrUnknownKey)
}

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

func TestImportIsAllOrNothing(t *testing.T) {
	t.Parallel()

	ctx := t.Context()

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

			s, _ := newSettings(t)

			_, err := s.Import(ctx, strings.NewReader(tt.doc))
			require.Error(t, err)

			value, err := s.Get(ctx, "ui.theme")
			require.NoError(t, err)
			assert.True(t, value.Default, "nothing is written when any value fails")
		})
	}
}

func TestDisplay(t *testing.T) {
	t.Parallel()

	paths := Value{Def: Def{Kind: KindPaths}, Text: `["/a","/b"]`}
	assert.Equal(t, "/a\n/b", paths.Display())

	broken := Value{Def: Def{Kind: KindPaths}, Text: "oops"}
	assert.Equal(t, "oops", broken.Display())

	plain := Value{Def: Def{Kind: KindInt}, Text: "5"}
	assert.Equal(t, "5", plain.Display())
}

func TestBuiltinDefaultsAreValid(t *testing.T) {
	t.Parallel()

	for _, def := range Builtin().Defs() {
		_, err := def.Decode(def.Default)
		require.NoError(t, err, def.Key)

		if len(def.Choices) > 0 {
			assert.Contains(t, def.Choices, def.Default, def.Key)
		}
	}
}
