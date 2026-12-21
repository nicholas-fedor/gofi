// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/adrg/xdg"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// errTest is a failure the tests give the fakes.
var errTest = errors.New("test failure")

// TestSettingsStore covers the store answering as the settings would and recording each write.
// It also covers the store refusing a key no setting has, a value the setting does not take, and
// every write once it is told to fail.
func TestSettingsStore(t *testing.T) {
	t.Parallel()

	store := NewSettingsStore()

	value, err := store.Set(t.Context(), "audio.replaygain_clip", []string{"false"})
	require.NoError(t, err)
	assert.Equal(t, "false", value.Text)
	assert.False(t, value.Default)

	_, err = store.Set(t.Context(), "no.such", []string{"x"})
	require.ErrorIs(t, err, settings.ErrUnknownKey)

	_, err = store.Set(t.Context(), "audio.replaygain_clip", []string{"maybe"})
	require.Error(t, err)
	require.NotErrorIs(t, err, settings.ErrUnknownKey)

	store.Err = errTest
	_, err = store.Set(t.Context(), "ui.mouse", []string{"true"})
	require.ErrorIs(t, err, errTest)

	assert.Equal(t, []string{
		"audio.replaygain_clip=false", "no.such=x", "audio.replaygain_clip=maybe", "ui.mouse=true",
	}, store.Writes())
}

// TestSettingsReaders covers the lister and the links answering with what they hold, or failing.
func TestSettingsReaders(t *testing.T) {
	t.Parallel()

	lister := &Lister{Err: nil, Values: Values()}
	values, err := lister.List(t.Context())
	require.NoError(t, err)
	assert.Equal(t, lister.Values, values)

	links := &ScrobbleLinks{Err: errTest, Statuses: BoardLinks()}
	statuses, err := links.ScrobbleStatuses(t.Context())
	require.ErrorIs(t, err, errTest)
	assert.Equal(t, links.Statuses, statuses)
}

// TestSettingsBoardData covers the settings the boards change from their defaults, the links, the
// directories, the output, and the desktop the boards show.
func TestSettingsBoardData(t *testing.T) {
	t.Parallel()

	byKey := map[string]settings.Value{}
	for _, value := range Values() {
		byKey[value.Def.Key] = value
	}

	assert.Equal(t, "album", byKey["audio.replaygain"].Text)
	assert.Equal(t, "-6", byKey["audio.replaygain_fallback"].Text)
	assert.Contains(t, byKey["local.paths"].Text, BoardNASFolder)
	assert.True(t, byKey["ui.mouse"].Default)

	assert.Equal(t, scrobble.ListenBrainz, BoardLinks()[0].Service)
	assert.Equal(t, filepath.Join(xdg.Home, ".cache", "gofi"), BoardDirs().Cache)
	assert.Empty(t, BoardOutput().Backend)

	themes := Themes(t)
	assert.Len(t, themes, 9)
	assert.Equal(t, "Terminal (ANSI)", themes[2].Name)
	assert.Equal(t, 96, Panel().Width)
	assert.Len(t, designtest.Region(t, SettingsBoard, new(Panel())), Panel().Height)

	server, err := BoardProbe(t.Context())
	require.NoError(t, err)
	assert.Equal(t, boardNotifier, server)
}

// TestUserTheme covers the user's theme taking its own ID and name with gofi Dark's colors.
func TestUserTheme(t *testing.T) {
	t.Parallel()

	th := UserTheme(t)
	assert.Equal(t, "dusk", th.ID)
	assert.Equal(t, "Dusk", th.Name)
	assert.Equal(t, "#0E1416", th.Value(theme.Background))
	assert.Equal(t, "#61E0EE", th.Value(theme.Accent))
}
