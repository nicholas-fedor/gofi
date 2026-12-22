// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestInterface covers the TUI settings at their defaults and once changed.
func TestInterface(t *testing.T) {
	t.Parallel()

	_, st := newSettings(t)
	s := New(st, Builtin())
	ctx := t.Context()

	ui, err := s.Interface(ctx)
	require.NoError(t, err)
	assert.Equal(t, Interface{Theme: "gofi", Appearance: "auto", CoverArt: "auto", Mouse: true, Motion: true}, ui)

	for key, value := range map[string]string{
		ThemeKey: "nord", AppearanceKey: "light", CoverArtKey: "sixel", MouseKey: "false", MotionKey: "false",
	} {
		_, err = s.Set(ctx, key, []string{value})
		require.NoError(t, err)
	}

	ui, err = s.Interface(ctx)
	require.NoError(t, err)
	assert.Equal(t, Interface{Theme: "nord", Appearance: "light", CoverArt: "sixel", Mouse: false, Motion: false}, ui)
}

// TestFirstRunDue covers the settings asking for the first run with ui.first_run on and no music
// folders. They do not ask once a folder or the dismissal is there, nor when the settings cannot be
// read.
func TestFirstRunDue(t *testing.T) {
	t.Parallel()

	_, st := newSettings(t)
	s := New(st, Builtin())
	ctx := t.Context()

	due, err := s.FirstRunDue(ctx)
	require.NoError(t, err)
	assert.True(t, due)

	_, err = s.Set(ctx, LocalPathsKey, []string{t.TempDir()})
	require.NoError(t, err)

	due, err = s.FirstRunDue(ctx)
	require.NoError(t, err)
	assert.False(t, due, "a music folder is there")

	require.NoError(t, s.Reset(ctx, LocalPathsKey))
	_, err = s.Set(ctx, FirstRunKey, []string{"false"})
	require.NoError(t, err)

	due, err = s.FirstRunDue(ctx)
	require.NoError(t, err)
	assert.False(t, due, "the first run was dismissed")

	require.NoError(t, st.Close())

	_, err = s.FirstRunDue(ctx)
	require.Error(t, err)
}

// TestBuiltinPodcasts covers the podcast settings:
//   - the feeds refresh every 6 hours by default.
//   - a change applies without a restart.
//   - the hours must be from 1 to 168.
func TestBuiltinPodcasts(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	s := newBuiltinSettings(t)

	def, err := Builtin().Lookup("podcasts.refresh_hours")
	require.NoError(t, err)
	assert.False(t, def.Restart)

	hours, err := Get(ctx, s, Key[int]{name: "podcasts.refresh_hours"})
	require.NoError(t, err)
	assert.Equal(t, 6, hours)

	for _, bad := range []string{"0", "169", "soon"} {
		_, err = s.Set(ctx, "podcasts.refresh_hours", []string{bad})
		require.ErrorIs(t, err, ErrInvalidValue, bad)
	}

	_, err = s.Set(ctx, "podcasts.refresh_hours", []string{"24"})
	require.NoError(t, err)

	hours, err = Get(ctx, s, Key[int]{name: "podcasts.refresh_hours"})
	require.NoError(t, err)
	assert.Equal(t, 24, hours)
}

// TestBuiltinRadio covers the radio settings:
//   - playing a station from radio-browser.info reports the start by default.
//   - the setting turns off without a restart.
//   - it sits between the scrobbling and the podcast settings in the list.
func TestBuiltinRadio(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	s := newBuiltinSettings(t)

	def, err := Builtin().Lookup("radio.report_clicks")
	require.NoError(t, err)
	assert.False(t, def.Restart)
	assert.Equal(t, kindBool, def.Kind)

	on, err := Get(ctx, s, Key[bool]{name: "radio.report_clicks"})
	require.NoError(t, err)
	assert.True(t, on)

	_, err = s.Set(ctx, "radio.report_clicks", []string{"false"})
	require.NoError(t, err)

	on, err = Get(ctx, s, Key[bool]{name: "radio.report_clicks"})
	require.NoError(t, err)
	assert.False(t, on)

	keys := make([]string, 0, len(Builtin().Defs()))
	for _, d := range Builtin().Defs() {
		keys = append(keys, d.Key)
	}

	assert.Subset(t, keys, []string{"scrobble.servers", "radio.report_clicks", "podcasts.refresh_hours"})
	assert.Less(t, indexOf(keys, "scrobble.servers"), indexOf(keys, "radio.report_clicks"))
	assert.Less(t, indexOf(keys, "radio.report_clicks"), indexOf(keys, "podcasts.refresh_hours"))
}

// indexOf returns where key is in keys, or -1.
//
// Parameters:
//   - keys: the keys.
//   - key: the key to find.
//
// Returns:
//   - int: the index, or -1.
func indexOf(keys []string, key string) int {
	for i, k := range keys {
		if k == key {
			return i
		}
	}

	return -1
}

// TestBuiltinEqualizer covers the equalizer's settings and the key list a follower watches. The
// equalizer is off by default. It has a preamp and ten bands at 0 dB, each from -12 to 12 and named
// for its frequency.
func TestBuiltinEqualizer(t *testing.T) {
	t.Parallel()

	reg := Builtin()

	on, err := reg.Lookup(EqualizerKey)
	require.NoError(t, err)
	assert.Equal(t, "false", on.Default)

	keys := EqualizerKeys()
	require.Len(t, keys, len(EqualizerBands)+2)
	assert.Equal(t, []string{EqualizerKey, EqualizerPreampKey}, keys[:2])

	for i, band := range EqualizerBands {
		assert.Equal(t, band.Name(), keys[i+2])

		def, lookupErr := reg.Lookup(band.Name())
		require.NoError(t, lookupErr)
		assert.Equal(t, "0", def.Default)
		assert.Equal(t, &bounds{Min: -12, Max: 12}, def.Bounds)
	}

	sixteen, err := reg.Lookup("audio.equalizer_16k")
	require.NoError(t, err)
	assert.Equal(t, "The equalizer's gain in dB at 16 kHz, from -12 to 12", sixteen.Doc)

	low, err := reg.Lookup("audio.equalizer_63")
	require.NoError(t, err)
	assert.Equal(t, "The equalizer's gain in dB at 63 Hz, from -12 to 12", low.Doc)
}
