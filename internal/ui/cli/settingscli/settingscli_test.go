// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settingscli

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/store"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/settingscli/mocks"
)

// TestMain runs the tests away from the real home directory and the desktop's session bus.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

// brokenWriter is an output that refuses every write.
type brokenWriter struct{}

var (
	// errRefused is the failure the mocks return.
	errRefused = errors.New("refused")
	// errBroken is the failure brokenWriter returns.
	errBroken = errors.New("output closed")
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

// TestListGetSet covers listing the defaults, setting scalar and list values with a note on the
// ones that take effect after a restart, getting a list back, clearing it, and rejecting unknown
// keys.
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
		"library.watch              true     default\n"+
		"library.poll_minutes       15       default\n"+
		"search.local               true     default\n"+
		"ui.theme                   gofi     default\n"+
		"ui.appearance              auto     default\n"+
		"ui.mouse                   true     default\n"+
		"ui.cover_art               auto     default\n"+
		"ui.first_run               true     default\n"+
		"notifications.enabled      true     default\n"+
		"secrets.backend            keyring  default\n"+
		"scrobble.listenbrainz      true     default\n"+
		"scrobble.lastfm            true     default\n"+
		"scrobble.servers           true     default\n"+
		"radio.report_clicks        true     default\n"+
		"podcasts.refresh_hours     6        default\n", out.String())

	out.Reset()
	require.NoError(t, Set(ctx, &out, s, "audio.sample_rate", []string{"48000"}))
	assert.Equal(t, "audio.sample_rate = 48000 (takes effect after a restart)\n", out.String())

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
	assert.Equal(t, "library.paths = (none)\n", out.String())

	out.Reset()
	require.NoError(t, Get(ctx, &out, s, "library.paths"))
	assert.Empty(t, out.String(), "an empty list prints nothing")

	require.ErrorIs(t, Get(ctx, &out, s, "nope"), settings.ErrUnknownKey)
	require.ErrorIs(t, Set(ctx, &out, s, "nope", []string{"1"}), settings.ErrUnknownKey)
}

// TestReset covers a reset printing each setting it changed back to its default, with a note on
// the ones that take effect after a restart, a reset of a setting already at its default
// printing nothing, a reset of every setting, and an unknown key.
func TestReset(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	s := newSettings(t)

	var out bytes.Buffer
	require.NoError(t, Set(ctx, &out, s, "audio.sample_rate", []string{"48000"}))
	require.NoError(t, Set(ctx, &out, s, "ui.theme", []string{"nord"}))
	require.NoError(t, Set(ctx, &out, s, "library.paths", []string{"/a"}))

	out.Reset()
	require.NoError(t, Reset(ctx, &out, s, "audio.sample_rate"))
	assert.Equal(t, "audio.sample_rate = 44100 (takes effect after a restart)\n", out.String())

	out.Reset()
	require.NoError(t, Reset(ctx, &out, s, "audio.sample_rate"))
	assert.Empty(t, out.String(), "a setting at its default does not change")

	out.Reset()
	require.NoError(t, Reset(ctx, &out, s, ""))
	assert.Equal(t, "library.paths = (none)\nui.theme = gofi\n", out.String())

	require.ErrorIs(t, Reset(ctx, &out, s, "nope"), settings.ErrUnknownKey)
}

// TestExportImportFiles covers exporting to a file with exportMode permissions and to the
// writer, without a path or for -, importing the file into fresh settings with a note on each changed setting that takes
// effect after a restart, and failing on missing paths.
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

	for _, stdout := range []string{"", stdoutPath} {
		out.Reset()
		require.NoError(t, Export(ctx, &out, src, stdout))
		assert.Contains(t, out.String(), "sample_rate = 96000")
		assert.Contains(t, out.String(), "replaygain_fallback = -6.5")
	}

	_, err = os.Stat(stdoutPath)
	require.ErrorIs(t, err, os.ErrNotExist, "- writes to standard output, not to a file named -")

	dst := newSettings(t)

	out.Reset()
	require.NoError(t, Import(ctx, &out, dst, path))
	assert.Equal(t, fmt.Sprintf("imported %d settings\n", len(settings.Builtin().Defs()))+
		"audio.sample_rate = 96000 (takes effect after a restart)\n", out.String(),
		"every setting is imported, and the changed one that needs a restart says so")

	rate, err := dst.Int(ctx, "audio.sample_rate")
	require.NoError(t, err)
	assert.Equal(t, 96000, rate)

	fallback, err := dst.Float(ctx, "audio.replaygain_fallback")
	require.NoError(t, err)
	assert.InDelta(t, -6.5, fallback, 0, "a decimal setting survives the round trip")

	out.Reset()
	require.NoError(t, Import(ctx, &out, dst, path))
	assert.Equal(t, fmt.Sprintf("imported %d settings\n", len(settings.Builtin().Defs())), out.String(),
		"importing the same values again changes nothing that needs a restart")

	require.ErrorIs(t, Import(ctx, &out, dst, filepath.Join(t.TempDir(), "missing.toml")), os.ErrNotExist)
	require.Error(t, Export(ctx, &out, src, filepath.Join(t.TempDir(), "no", "dir.toml")))
}

// TestImportRefuses covers an import that writes nothing: a file larger than any export, a file
// that is not TOML, and a file with a setting that does not exist.
func TestImportRefuses(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	dir := t.TempDir()

	// tests lists each refused file's content and the failure it gives.
	tests := []struct {
		want    error
		name    string
		content string
	}{
		{name: "too large", content: "# " + strings.Repeat("x", maxImport) + "\n", want: ErrImportTooLarge},
		{name: "not toml", content: "theme = = nord"},
		{name: "unknown setting", content: "[ui]\ntheme = \"nord\"\n[no]\nsuch = 1\n", want: settings.ErrUnknownKey},
	}

	for _, tt := range tests {
		path := filepath.Join(dir, strings.ReplaceAll(tt.name, " ", "-")+".toml")
		require.NoError(t, os.WriteFile(path, []byte(tt.content), 0o600))

		s := newSettings(t)

		var out bytes.Buffer

		err := Import(ctx, &out, s, path)
		require.Error(t, err, tt.name)

		if tt.want != nil {
			require.ErrorIs(t, err, tt.want, tt.name)
		}

		theme, getErr := s.Get(ctx, "ui.theme")
		require.NoError(t, getErr)
		assert.True(t, theme.Default, "%s: nothing is written", tt.name)
		assert.Empty(t, out.String(), tt.name)
	}
}

// TestPrintFailures covers each command failing when the settings fail, and the table failing
// when its output cannot be written.
func TestPrintFailures(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	cfg := mocks.NewMockWriter(t)
	cfg.EXPECT().List(mock.Anything).Return(nil, errRefused)

	var out bytes.Buffer

	require.ErrorIs(t, List(ctx, &out, cfg), errRefused)
	require.ErrorIs(t, Reset(ctx, &out, cfg, ""), errRefused)
	require.ErrorIs(t, Export(ctx, &out, cfg, ""), errRefused)

	path := filepath.Join(t.TempDir(), "settings.toml")
	require.NoError(t, os.WriteFile(path, []byte("[ui]\ntheme = \"nord\"\n"), 0o600))
	require.ErrorIs(t, Import(ctx, &out, cfg, path), errRefused)

	failing := mocks.NewMockWriter(t)
	failing.EXPECT().List(mock.Anything).Return([]settings.Value{}, nil).Once()
	failing.EXPECT().Reset(mock.Anything, "ui.theme").Return(errRefused).Once()
	failing.EXPECT().SetAll(mock.Anything, map[string][]string{"ui.theme": {"nord"}}).Return(nil, errRefused).Once()
	failing.EXPECT().List(mock.Anything).Return([]settings.Value{}, nil).Once()

	require.ErrorIs(t, Reset(ctx, &out, failing, "ui.theme"), errRefused)
	require.ErrorIs(t, Import(ctx, &out, failing, path), errRefused)

	require.ErrorIs(t, List(ctx, brokenWriter{}, newSettings(t)), errBroken)
}

// Write refuses the bytes.
//
// Returns:
//   - int: always 0.
//   - error: always errBroken.
func (brokenWriter) Write([]byte) (int, error) {
	return 0, errBroken
}
