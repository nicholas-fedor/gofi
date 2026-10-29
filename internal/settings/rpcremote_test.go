// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestRemoteSendsCanonicalValues covers a change checked here before it is sent:
//   - the paths of a path list made absolute against this command's working directory and without
//     repeats.
//   - a number in its canonical text.
//   - an unknown key or invalid value failing as it does without an instance, before any call.
func TestRemoteSendsCanonicalValues(t *testing.T) {
	t.Parallel()

	cwd, err := os.Getwd()
	require.NoError(t, err)

	ctx := t.Context()
	live, _ := builtinSettings(t)
	cfg := Remote{Client: serveSettings(t, live), Registry: Builtin()}
	absolute := []string{filepath.Join(cwd, "rel", "dir"), "/music/a"}

	value, err := cfg.Set(ctx, "local.paths", []string{"rel/dir", "/music/a", "rel/dir"})
	require.NoError(t, err)
	assert.Equal(t, absolute[0]+"\n/music/a", value.Display())
	assert.Equal(t, "local.paths", value.Def.Key)

	paths, err := Get(ctx, live, LocalPaths)
	require.NoError(t, err)
	assert.Equal(t, absolute, paths, "the instance stores the paths made absolute here")

	value, err = cfg.Set(ctx, "audio.replaygain_preamp", []string{"+3.50"})
	require.NoError(t, err)
	assert.Equal(t, "3.5", value.Text)

	_, err = cfg.Set(ctx, "audio.replaygain", []string{"loud"})
	require.ErrorIs(t, err, ErrInvalidValue)

	_, err = cfg.Set(ctx, "no.such", []string{"1"})
	require.ErrorIs(t, err, ErrUnknownKey)

	keys, err := cfg.SetAll(ctx, map[string][]string{
		"local.paths": {"rel/dir"}, "audio.sample_rate": {" 48000 "},
	})
	require.NoError(t, err)
	assert.Equal(t, []string{"audio.sample_rate", "local.paths"}, keys)

	rate, err := live.Get(ctx, "audio.sample_rate")
	require.NoError(t, err)
	assert.Equal(t, "48000", rate.Text)

	_, err = cfg.SetAll(ctx, map[string][]string{"ui.theme": {"nord"}, "no.such": {"1"}})
	require.ErrorIs(t, err, ErrUnknownKey)

	_, err = cfg.SetAll(ctx, map[string][]string{"audio.sample_rate": {"22050"}})
	require.ErrorIs(t, err, ErrInvalidValue)

	theme, err := live.Get(ctx, "ui.theme")
	require.NoError(t, err)
	assert.True(t, theme.Default, "a refused import sends nothing")
}

// TestRemoteReads covers:
//   - reading the instance's settings with this gofi's definitions, so the restart note and path
//     lists show as they do without an instance.
//   - a setting this gofi does not define, left out of the list.
//   - an unknown key failing before any call.
//   - resetting one setting and every setting.
func TestRemoteReads(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	live, _ := builtinSettings(t)

	_, err := live.Set(ctx, "local.paths", []string{"/a", "/b"})
	require.NoError(t, err)

	// This gofi defines every setting the instance does but ui.mouse.
	own := NewRegistry(slices.DeleteFunc(Builtin().Defs(), func(def Def) bool { return def.Key == MouseKey }))
	cfg := Remote{Client: serveSettings(t, live), Registry: own}

	values, err := cfg.List(ctx)
	require.NoError(t, err)
	require.Len(t, values, len(Builtin().Defs())-1, "a setting this gofi does not define is left out")
	assert.Equal(t, "audio.sample_rate", values[0].Def.Key)
	assert.True(t, values[0].Def.Restart, "the definition is this gofi's own")

	value, err := cfg.Get(ctx, "local.paths")
	require.NoError(t, err)
	assert.Equal(t, "/a\n/b", value.Display())

	_, err = cfg.Get(ctx, MouseKey)
	require.ErrorIs(t, err, ErrUnknownKey, "a key this gofi does not define fails before any call")

	_, err = cfg.Set(ctx, "ui.theme", []string{"nord"})
	require.NoError(t, err)
	require.NoError(t, cfg.Reset(ctx, "ui.theme"))

	theme, err := live.Get(ctx, "ui.theme")
	require.NoError(t, err)
	assert.True(t, theme.Default)

	require.NoError(t, cfg.Reset(ctx, ""))

	paths, err := live.Get(ctx, "local.paths")
	require.NoError(t, err)
	assert.True(t, paths.Default, "a reset of every setting reaches the instance")

	require.ErrorIs(t, cfg.Reset(ctx, "no.such"), ErrUnknownKey)
}

// TestRemoteFailures covers each call to the instance failing once the connection is gone, with
// an error that says the running gofi did not answer.
func TestRemoteFailures(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	live, _ := builtinSettings(t)
	client := serveSettings(t, live)
	cfg := Remote{Client: client, Registry: Builtin()}

	require.NoError(t, client.Close())

	_, err := cfg.List(ctx)
	require.ErrorContains(t, err, "running gofi: ")

	_, err = cfg.Get(ctx, "ui.theme")
	require.ErrorContains(t, err, "running gofi: ")

	_, err = cfg.Set(ctx, "ui.theme", []string{"nord"})
	require.ErrorContains(t, err, "running gofi: ")

	require.ErrorContains(t, cfg.Reset(ctx, "ui.theme"), "running gofi: ")

	_, err = cfg.SetAll(ctx, map[string][]string{"ui.theme": {"nord"}})
	require.ErrorContains(t, err, "running gofi: ")
}

// TestDefaults covers the settings of a data directory without a database:
//   - each setting reads its default.
//   - every setting lists at its default in registry order.
//   - an unknown key fails.
func TestDefaults(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	cfg := Defaults{Registry: Builtin()}

	value, err := cfg.Get(ctx, "ui.theme")
	require.NoError(t, err)
	assert.Equal(t, "gofi", value.Text)
	assert.True(t, value.Default)

	_, err = cfg.Get(ctx, "no.such")
	require.ErrorIs(t, err, ErrUnknownKey)

	values, err := cfg.List(ctx)
	require.NoError(t, err)
	require.Len(t, values, len(Builtin().Defs()))
	assert.Equal(t, "audio.sample_rate", values[0].Def.Key)

	for _, each := range values {
		assert.True(t, each.Default, "%s is at its default", each.Def.Key)
	}
}
