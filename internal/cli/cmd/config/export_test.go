// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package config

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/settings"
)

// TestExportImportFiles covers these cases:
//   - exporting to a file with 0600 permissions.
//   - exporting to the writer, without a path or for -.
//   - importing the file into fresh settings, with a note on each changed setting that takes effect
//     after a restart.
//   - failing on missing paths.
func TestExportImportFiles(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	src := newSettings(t)
	path := filepath.Join(t.TempDir(), "settings.toml")

	var out bytes.Buffer
	require.NoError(t, setSetting(ctx, &out, src, "audio.sample_rate", []string{"96000"}))
	require.NoError(t, setSetting(ctx, &out, src, "audio.replaygain_fallback", []string{"-6.5"}))
	require.NoError(t, exportSettings(ctx, &out, src, path))

	info, err := os.Stat(path)
	require.NoError(t, err)
	dirstest.AssertMode(t, exportMode, info)

	for _, stdout := range []string{"", stdoutPath} {
		out.Reset()
		require.NoError(t, exportSettings(ctx, &out, src, stdout))
		assert.Contains(t, out.String(), "sample_rate = '96000'")
		assert.Contains(t, out.String(), "replaygain_fallback = -6.5")
	}

	_, err = os.Stat(stdoutPath)
	require.ErrorIs(t, err, os.ErrNotExist, "- writes to standard output, not to a file named -")

	dst := newSettings(t)

	out.Reset()
	require.NoError(t, importSettings(ctx, &out, dst, path))
	assert.Equal(t, fmt.Sprintf("imported %d settings\n", len(settings.Builtin().Defs()))+
		"audio.sample_rate = 96000 (takes effect after a restart)\n", out.String(),
		"every setting is imported, and the changed one that needs a restart says so")

	rate, err := dst.SampleRate(ctx)
	require.NoError(t, err)
	assert.Equal(t, 96000, rate)

	fallback, err := settings.Get(ctx, dst, settings.ReplayGainFallback)
	require.NoError(t, err)
	assert.InDelta(t, -6.5, fallback, 0, "a decimal setting survives the round trip")

	out.Reset()
	require.NoError(t, importSettings(ctx, &out, dst, path))
	assert.Equal(t, fmt.Sprintf("imported %d settings\n", len(settings.Builtin().Defs())), out.String(),
		"importing the same values again changes nothing that needs a restart")

	require.ErrorIs(t, importSettings(ctx, &out, dst, filepath.Join(t.TempDir(), "missing.toml")), os.ErrNotExist)
	require.Error(t, exportSettings(ctx, &out, src, filepath.Join(t.TempDir(), "no", "dir.toml")))
}
