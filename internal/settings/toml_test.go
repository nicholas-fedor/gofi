// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"bytes"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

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
	_, err = src.Set(ctx, "local.paths", []string{"/music/a", "/music/b c"})
	require.NoError(t, err)

	var buf bytes.Buffer
	require.NoError(t, exportTOML(ctx, src, &buf))
	assert.Contains(t, buf.String(), "[audio]")
	assert.Contains(t, buf.String(), "rate = 48000")

	dst, _ := newSettings(t)
	keys, err := importTOML(ctx, dst, &buf)
	require.NoError(t, err)
	assert.Equal(t, []string{
		"audio.level", "audio.rate", "local.paths", "ui.mouse", "ui.theme",
	}, keys)

	srcValues, err := src.List(ctx)
	require.NoError(t, err)
	dstValues, err := dst.List(ctx)
	require.NoError(t, err)
	assert.Equal(t, srcValues, dstValues)

	paths, err := Get(ctx, dst, Key[[]string]{name: "local.paths"})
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
		{name: "list of numbers", doc: "[ui]\ntheme = \"nord\"\n[local]\npaths = [1]\n"},
		{name: "not toml", doc: "theme = = nord"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ctx := t.Context()
			s, _ := newSettings(t)

			_, err := importTOML(ctx, s, strings.NewReader(tt.doc))
			require.Error(t, err)

			value, err := s.Get(ctx, "ui.theme")
			require.NoError(t, err)
			assert.True(t, value.Default, "nothing is written when any value fails")
		})
	}
}

// TestReadTOML covers reading a document into each setting's arguments, without checking the
// values:
//   - nested tables become dotted keys.
//   - lists become one argument each.
//   - a document that is not TOML or holds a value of a type no setting takes is refused.
func TestReadTOML(t *testing.T) {
	t.Parallel()

	values, err := ReadTOML(strings.NewReader(
		"[audio]\nrate = 22050\ngain = -6.5\n[ui]\nmouse = false\ntheme = \"nord\"\n" +
			"[local]\npaths = [\"/a\", \"/b\"]\n[future.deep]\nkey = 1\n",
	))
	require.NoError(t, err)
	assert.Equal(t, map[string][]string{
		"audio.rate": {"22050"}, "audio.gain": {"-6.5"}, "ui.mouse": {"false"}, "ui.theme": {"nord"},
		"local.paths": {"/a", "/b"}, "future.deep.key": {"1"},
	}, values)

	_, err = ReadTOML(strings.NewReader("theme = = nord"))
	require.Error(t, err)

	_, err = ReadTOML(strings.NewReader("[local]\npaths = [1]\n"))
	require.ErrorIs(t, err, ErrInvalidValue)

	_, err = ReadTOML(strings.NewReader("[ui]\nwhen = 1979-05-27T07:32:00Z\n"))
	require.ErrorIs(t, err, ErrInvalidValue)
}

// TestReadTOMLRenamed covers the settings of the local files under their library prefix, which an
// import reads as their local keys. It also covers a file that names a setting both ways, whose
// local key wins.
func TestReadTOMLRenamed(t *testing.T) {
	t.Parallel()

	values, err := ReadTOML(strings.NewReader(
		"[library]\npaths = [\"/a\"]\nwatch = false\npoll_minutes = 30\n",
	))
	require.NoError(t, err)
	assert.Equal(t, map[string][]string{
		LocalPathsKey: {"/a"}, LocalWatchKey: {"false"}, LocalPollKey: {"30"},
	}, values)

	values, err = ReadTOML(strings.NewReader("[library]\npaths = [\"/old\"]\n[local]\npaths = [\"/new\"]\n"))
	require.NoError(t, err)
	assert.Equal(t, map[string][]string{LocalPathsKey: {"/new"}}, values)
}

// TestWriteTOML covers writing values as tables by the first part of each key, which ReadTOML reads
// back. It also covers refusing a stored value that does not decode.
func TestWriteTOML(t *testing.T) {
	t.Parallel()

	reg := testRegistry()
	rate, err := reg.Lookup("audio.rate")
	require.NoError(t, err)

	paths, err := reg.Lookup("local.paths")
	require.NoError(t, err)

	var buf bytes.Buffer
	require.NoError(t, WriteTOML(&buf, []Value{
		{Text: "48000", Def: rate, Default: false}, {Text: `["/a"]`, Def: paths, Default: false},
	}))
	assert.Equal(t, "[audio]\nrate = 48000\n\n[local]\npaths = ['/a']\n", buf.String())

	values, err := ReadTOML(&buf)
	require.NoError(t, err)
	assert.Equal(t, map[string][]string{"audio.rate": {"48000"}, "local.paths": {"/a"}}, values)

	err = WriteTOML(&buf, []Value{{Text: "fast", Def: rate, Default: false}})
	require.ErrorIs(t, err, ErrInvalidValue)
}

// TestParseFloat covers parsing a decimal setting: the canonical text, the bounds with their
// ends included, and the text it refuses.
func TestParseFloat(t *testing.T) {
	t.Parallel()

	def, err := Builtin().Lookup("audio.replaygain_preamp")
	require.NoError(t, err)

	// tests lists each argument with the canonical text Parse returns, or ok false when Parse
	// rejects it.
	tests := []struct {
		arg  string
		want string
		ok   bool
	}{
		{arg: "+3.50", want: "3.5", ok: true},
		{arg: " -0.25 ", want: "-0.25", ok: true},
		{arg: "-0", want: "0", ok: true},
		{arg: "15", want: "15", ok: true},
		{arg: "-15", want: "-15", ok: true},
		{arg: "1e1", want: "10", ok: true},
		{arg: "15.01"},
		{arg: "-16"},
		{arg: "NaN"},
		{arg: "Inf"},
		{arg: "loud"},
	}

	for _, tt := range tests {
		got, parseErr := def.Parse([]string{tt.arg})
		if !tt.ok {
			require.ErrorIs(t, parseErr, ErrInvalidValue, tt.arg)

			continue
		}

		require.NoError(t, parseErr, tt.arg)
		assert.Equal(t, tt.want, got, tt.arg)
	}

	_, err = def.decode("loud")
	require.ErrorIs(t, err, ErrInvalidValue, "a stored value that is not a number")
}

// TestParseInt covers parsing a whole number setting with bounds: the minutes between checks of a
// folder gofi cannot watch. It covers the canonical text, the bounds with their ends included, and
// the text it refuses.
func TestParseInt(t *testing.T) {
	t.Parallel()

	def, err := Builtin().Lookup("local.poll_minutes")
	require.NoError(t, err)

	// tests lists each argument with the canonical text Parse returns, or ok false when Parse
	// rejects it.
	tests := []struct {
		arg  string
		want string
		ok   bool
	}{
		{arg: "15", want: "15", ok: true},
		{arg: " 007 ", want: "7", ok: true},
		{arg: "1", want: "1", ok: true},
		{arg: "1440", want: "1440", ok: true},
		{arg: "0"},
		{arg: "-5"},
		{arg: "1441"},
		{arg: "1.5"},
		{arg: "often"},
	}

	for _, tt := range tests {
		got, parseErr := def.Parse([]string{tt.arg})
		if !tt.ok {
			require.ErrorIs(t, parseErr, ErrInvalidValue, tt.arg)

			continue
		}

		require.NoError(t, parseErr, tt.arg)
		assert.Equal(t, tt.want, got, tt.arg)
	}

	_, err = def.Parse([]string{"0"})
	require.EqualError(t, err, "invalid value: local.poll_minutes must be from 1 to 1440")
}

// TestFormatFloat covers the canonical text of numbers: the shortest decimal, and zero without
// a sign.
func TestFormatFloat(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "3.5", formatFloat(3.5))
	assert.Equal(t, "-0.25", formatFloat(-0.25))
	assert.Equal(t, "0", formatFloat(0))
	assert.Equal(t, "0", formatFloat(-1*0.0))
	assert.Equal(t, "15", formatFloat(15))
}
