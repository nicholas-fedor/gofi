// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settingscli

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// newSettings returns settings with the builtin registry, backed by a store in a temporary
// directory that is closed when the test ends.
func newSettings(t *testing.T) *settings.Settings {
	t.Helper()

	st, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{})
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, st.Close()) })

	return settings.New(st, settings.Builtin())
}

// TestListGetSet covers listing the defaults, setting scalar and list values, getting a list
// back, clearing it, and rejecting unknown keys.
func TestListGetSet(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	s := newSettings(t)

	var out bytes.Buffer
	require.NoError(t, List(ctx, &out, s))
	assert.Equal(t, "audio.sample_rate          44100    default\n"+
		"audio.replaygain           off      default\n"+
		"audio.replaygain_preamp    0        default\n"+
		"audio.replaygain_clip      true     default\n"+
		"audio.replaygain_fallback  0        default\n"+
		"library.paths              (none)   default\n"+
		"search.local               true     default\n"+
		"ui.theme                   gofi     default\n"+
		"ui.appearance              auto     default\n"+
		"ui.mouse                   true     default\n"+
		"ui.first_run               true     default\n"+
		"notifications.enabled      true     default\n"+
		"secrets.backend            keyring  default\n"+
		"scrobble.listenbrainz      true     default\n"+
		"scrobble.lastfm            true     default\n"+
		"scrobble.servers           true     default\n", out.String())

	out.Reset()
	require.NoError(t, Set(ctx, &out, s, "audio.sample_rate", []string{"48000"}))
	assert.Equal(t, "audio.sample_rate = 48000 (applies after restart)\n", out.String())

	out.Reset()
	require.NoError(t, Set(ctx, &out, s, "audio.replaygain_preamp", []string{"+3.50"}))
	assert.Equal(t, "audio.replaygain_preamp = 3.5\n", out.String(), "a ReplayGain setting applies at once")

	out.Reset()
	require.NoError(t, Set(ctx, &out, s, "library.paths", []string{"/a", "/b"}))
	assert.Equal(t, "library.paths = /a, /b\n", out.String())

	out.Reset()
	require.NoError(t, Get(ctx, &out, s, "library.paths"))
	assert.Equal(t, "/a\n/b\n", out.String())

	out.Reset()
	require.NoError(t, Set(ctx, &out, s, "library.paths", nil))
	out.Reset()
	require.NoError(t, Get(ctx, &out, s, "library.paths"))
	assert.Empty(t, out.String(), "an empty list prints nothing")

	require.ErrorIs(t, Get(ctx, &out, s, "nope"), settings.ErrUnknownKey)
	require.ErrorIs(t, Set(ctx, &out, s, "nope", []string{"1"}), settings.ErrUnknownKey)
}

// TestExportImportFiles covers exporting to a file with exportMode permissions and to the
// writer, importing the file into fresh settings, and failing on missing paths.
func TestExportImportFiles(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	src := newSettings(t)
	path := filepath.Join(t.TempDir(), "settings.toml")

	var out bytes.Buffer
	require.NoError(t, Set(ctx, &out, src, "audio.sample_rate", []string{"96000"}))
	require.NoError(t, Set(ctx, &out, src, "audio.replaygain_fallback", []string{"-6.5"}))
	require.NoError(t, Export(ctx, &out, src, path))

	info, err := os.Stat(path)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(exportMode), info.Mode().Perm())

	out.Reset()
	require.NoError(t, Export(ctx, &out, src, ""))
	assert.Contains(t, out.String(), "sample_rate = 96000")
	assert.Contains(t, out.String(), "replaygain_fallback = -6.5")

	dst := newSettings(t)

	out.Reset()
	require.NoError(t, Import(ctx, &out, dst, path))
	assert.Equal(t, fmt.Sprintf("imported %d settings\n", len(settings.Builtin().Defs())), out.String(),
		"every setting is imported")

	rate, err := dst.Int(ctx, "audio.sample_rate")
	require.NoError(t, err)
	assert.Equal(t, 96000, rate)

	fallback, err := dst.Float(ctx, "audio.replaygain_fallback")
	require.NoError(t, err)
	assert.InDelta(t, -6.5, fallback, 0, "a decimal setting survives the round trip")

	require.Error(t, Import(ctx, &out, dst, filepath.Join(t.TempDir(), "missing.toml")))
	require.Error(t, Export(ctx, &out, src, filepath.Join(t.TempDir(), "no", "dir.toml")))
}
