// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/store"
)

// newBuiltinSettings opens an empty store in a temporary folder and returns Settings over the
// built-in registry, closing the store when the test ends.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *Settings: the settings.
func newBuiltinSettings(t *testing.T) *Settings {
	t.Helper()

	st, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{})
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, st.Close()) })

	return New(st, Builtin())
}

// TestBuiltinReplayGain covers the ReplayGain settings:
//   - off by default, with the clip limit on and both gains at 0 dB.
//   - all applied without a restart.
//   - the modes each accepts.
//   - the gains normalized and held to -15 to 15 dB.
func TestBuiltinReplayGain(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	s := newBuiltinSettings(t)

	mode, err := s.Get(ctx, "audio.replaygain")
	require.NoError(t, err)
	assert.Equal(t, "off", mode.Text)

	clip, err := Get(ctx, s, Key[bool]{name: "audio.replaygain_clip"})
	require.NoError(t, err)
	assert.True(t, clip)

	for _, key := range []string{"audio.replaygain_preamp", "audio.replaygain_fallback"} {
		gain, getErr := s.Float(ctx, key)
		require.NoError(t, getErr, key)
		assert.Zero(t, gain, key)
	}

	for _, key := range []string{
		"audio.replaygain", "audio.replaygain_preamp", "audio.replaygain_clip", "audio.replaygain_fallback",
	} {
		def, lookupErr := s.registry.Lookup(key)
		require.NoError(t, lookupErr)
		assert.False(t, def.Restart, "%s applies without a restart", key)
	}

	for _, name := range []string{"off", "track", "album", "auto"} {
		_, err = s.Set(ctx, "audio.replaygain", []string{name})
		require.NoError(t, err, name)
	}

	_, err = s.Set(ctx, "audio.replaygain", []string{"loud"})
	require.ErrorIs(t, err, ErrInvalidValue)

	_, err = Get(ctx, s, Key[int]{name: "audio.replaygain_preamp"})
	require.ErrorIs(t, err, ErrWrongKind)
}

// TestBuiltinDefaultsAreCanonical covers every built-in default reading back as itself, so a
// default written out and set again is stored as unset.
func TestBuiltinDefaultsAreCanonical(t *testing.T) {
	t.Parallel()

	for _, def := range Builtin().Defs() {
		if def.Kind == KindPaths {
			continue
		}

		got, err := def.Parse([]string{def.Default})
		require.NoError(t, err, def.Key)
		assert.Equal(t, def.Default, got, def.Key)
	}
}

// TestExportImportFloat covers a decimal setting in TOML: exported as a float, and imported
// from a float or a whole number.
func TestExportImportFloat(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	src := newBuiltinSettings(t)

	_, err := src.Set(ctx, "audio.replaygain_preamp", []string{"-2.5"})
	require.NoError(t, err)

	var out bytes.Buffer
	require.NoError(t, src.Export(ctx, &out))
	assert.Contains(t, out.String(), "replaygain_preamp = -2.5")
	assert.Contains(t, out.String(), "replaygain_fallback = 0.0")

	dst := newBuiltinSettings(t)

	_, err = dst.Import(ctx, &out)
	require.NoError(t, err)

	preamp, err := dst.Float(ctx, "audio.replaygain_preamp")
	require.NoError(t, err)
	assert.InDelta(t, -2.5, preamp, 0)

	_, err = dst.Import(ctx, strings.NewReader("[audio]\nreplaygain_fallback = -6\n"))
	require.NoError(t, err)

	fallback, err := dst.Float(ctx, "audio.replaygain_fallback")
	require.NoError(t, err)
	assert.InDelta(t, -6, fallback, 0)
}

// TestSampleRate covers the output sample rate:
//   - auto by default.
//   - a rate in Hz from the choices.
//   - a rate gofi does not offer, refused.
//   - a whole number from an export made while the setting held numbers alone, such as a stored
//     96000.
func TestSampleRate(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	s := newBuiltinSettings(t)

	rate, err := s.SampleRate(ctx)
	require.NoError(t, err)
	assert.Equal(t, SampleRateAuto, rate)

	_, err = s.Set(ctx, SampleRateKey, []string{"192000"})
	require.NoError(t, err)

	rate, err = s.SampleRate(ctx)
	require.NoError(t, err)
	assert.Equal(t, 192_000, rate)

	_, err = s.Set(ctx, SampleRateKey, []string{"12345"})
	require.ErrorIs(t, err, ErrInvalidValue)

	_, err = s.Import(ctx, strings.NewReader("[audio]\nsample_rate = 96000\n"))
	require.NoError(t, err)

	rate, err = s.SampleRate(ctx)
	require.NoError(t, err)
	assert.Equal(t, 96_000, rate)

	for _, text := range []string{"", "fast", "-48000", "0"} {
		_, err = ParseSampleRate(text)
		require.ErrorIs(t, err, ErrInvalidValue, text)
	}
}
