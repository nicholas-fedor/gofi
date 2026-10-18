// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
)

// readThemesFor sends the model a change of the settings to a pick, and the themes it reads for
// it, as the program would.
//
// Parameters:
//   - t: the test.
//   - m: the model.
//   - pick: the theme and appearance the settings hold.
//
// Returns:
//   - themesReadMsg: the themes read, which the model has not taken in yet.
func readThemesFor(t *testing.T, m *Model, pick theme.Pick) themesReadMsg {
	t.Helper()

	_, cmd := m.Update(settingsChangedMsg{pick: pick})
	require.NotNil(t, cmd, "an unknown theme reads the themes directory")

	read, ok := cmd().(themesReadMsg)
	require.True(t, ok)

	return read
}

// TestSettingsChangedReadsThemes covers ui.theme changing to a theme the TUI does not know, such
// as one gofi theme import kept while the TUI runs: the screen waits while the TUI reads the
// themes directory again, then paints with the theme. A theme still unknown after the read
// paints with the gofi theme, as at start, with no second read, and a theme that did not load
// is logged.
func TestSettingsChangedReadsThemes(t *testing.T) {
	t.Parallel()

	m, _ := fullTestModel(t)

	var logged strings.Builder

	m.log = zerolog.New(&logged)

	files := &fakeThemeKeeper{loaded: []*theme.Theme{importedTheme(t)}, loadErr: errors.New("bad.toml: invalid")}
	m.opts.ThemeFiles = files

	read := readThemesFor(t, m, theme.Pick{Name: "dusk", Mode: theme.ModeDark})
	assert.Equal(t, "gofi-dark", m.palette.Theme.ID, "the screen waits for the themes")

	_, cmd := m.Update(read)
	assert.Nil(t, cmd)
	assert.Equal(t, "dusk", m.palette.Theme.ID, "the new theme paints the TUI")
	assert.True(t, slices.ContainsFunc(m.opts.Themes, func(th *theme.Theme) bool { return th.ID == "dusk" }))
	assert.Contains(t, logged.String(), "some imported themes did not load")

	_, cmd = m.Update(settingsChangedMsg{pick: theme.Pick{Name: "dusk", Mode: theme.ModeDark}})
	assert.Nil(t, cmd, "a theme the TUI knows reads nothing")

	m.Update(readThemesFor(t, m, theme.Pick{Name: "nope", Mode: theme.ModeDark}))
	assert.Equal(t, "gofi-dark", m.palette.Theme.ID, "an unknown theme paints with the gofi theme")
	assert.Equal(t, 2, files.loads)

	count := len(m.opts.Themes)

	m.Update(readThemesFor(t, m, theme.Pick{Name: "nope", Mode: theme.ModeDark}))
	assert.Len(t, m.opts.Themes, count, "a theme the TUI has joins it once")
}

// TestSettingsChangedReadsThemesInSettings covers a theme read while the Settings view shows: the
// view lists it at the end with the preview and the cursor where they were, and the pick becomes
// the one the view puts back as it closes.
func TestSettingsChangedReadsThemesInSettings(t *testing.T) {
	t.Parallel()

	m, _ := fullTestModel(t)
	m.opts.ThemeFiles = &fakeThemeKeeper{loaded: []*theme.Theme{importedTheme(t)}}

	press(t, m, keyRune(','))
	require.NotNil(t, m.view.settings)

	before, ok := m.view.settings.Current()
	require.True(t, ok)

	m.Update(readThemesFor(t, m, theme.Pick{Name: "dusk", Mode: theme.ModeDark}))
	assert.Equal(t, "gofi-dark", m.palette.Theme.ID, "the preview stays")

	after, ok := m.view.settings.Current()
	require.True(t, ok)
	assert.Same(t, before, after, "the cursor stays")

	press(t, m, keyRune('G'))

	last, ok := m.view.settings.Current()
	require.True(t, ok)
	assert.Equal(t, "dusk", last.ID, "the list ends on the theme read")

	press(t, m, keyRune('g'))
	require.Equal(t, "gofi-dark", m.palette.Theme.ID)

	m.closeSettings()
	assert.Equal(t, "dusk", m.palette.Theme.ID, "closing puts back the theme the settings hold")
}

// TestSettingsChangedReadsThemesStale covers themes read for a pick the settings changed again
// meanwhile: the TUI paints with the themes, but keeps the later pick.
func TestSettingsChangedReadsThemesStale(t *testing.T) {
	t.Parallel()

	m, _ := fullTestModel(t)
	m.opts.ThemeFiles = &fakeThemeKeeper{loaded: []*theme.Theme{importedTheme(t)}}

	read := readThemesFor(t, m, theme.Pick{Name: "dusk", Mode: theme.ModeDark})

	m.Update(settingsChangedMsg{pick: theme.Pick{Name: "nord", Mode: theme.ModeDark}})
	require.Equal(t, "nord", m.palette.Theme.ID)

	m.Update(read)
	assert.Equal(t, "nord", m.palette.Theme.ID, "the later pick stays")
	assert.True(t, m.knowsTheme("dusk"))
}

// TestSettingsChangedWithoutThemeFiles covers a model with no themes directory to read, which
// takes an unknown theme in at once and paints with the gofi theme.
func TestSettingsChangedWithoutThemeFiles(t *testing.T) {
	t.Parallel()

	m, _ := fullTestModel(t)
	m.opts.ThemeFiles = nil

	_, cmd := m.Update(settingsChangedMsg{pick: theme.Pick{Name: "dusk", Mode: theme.ModeDark}})
	assert.Nil(t, cmd)
	assert.Equal(t, "dusk", m.opts.Theme)
	assert.Equal(t, "gofi-dark", m.palette.Theme.ID)
}

// TestLoadThemes covers the themes to choose from: the built-in set first, then the ones the
// themes directory keeps, and a file that is no theme left out and logged.
func TestLoadThemes(t *testing.T) {
	t.Parallel()

	builtin, err := theme.Builtin()
	require.NoError(t, err)

	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "broken.toml"), []byte("not = [a theme"), 0o600))

	var logs bytes.Buffer

	log := zerolog.New(&logs)

	themes, err := loadThemes(dir, &log)
	require.NoError(t, err)
	assert.Len(t, themes, len(builtin))
	assert.Contains(t, logs.String(), "some imported themes did not load")

	logs.Reset()

	themes, err = loadThemes(filepath.Join(dir, "none"), &log)
	require.NoError(t, err)
	assert.Equal(t, builtin[0].ID, themes[0].ID)
}
