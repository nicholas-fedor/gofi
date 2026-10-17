// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"errors"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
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
func readThemesFor(t *testing.T, m *Model, pick themePick) themesReadMsg {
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

	read := readThemesFor(t, m, themePick{name: "dusk", mode: appearanceDark})
	assert.Equal(t, "gofi-dark", m.palette.Theme.ID, "the screen waits for the themes")

	_, cmd := m.Update(read)
	assert.Nil(t, cmd)
	assert.Equal(t, "dusk", m.palette.Theme.ID, "the new theme paints the TUI")
	assert.True(t, slices.ContainsFunc(m.opts.Themes, func(th *theme.Theme) bool { return th.ID == "dusk" }))
	assert.Contains(t, logged.String(), "some imported themes did not load")

	_, cmd = m.Update(settingsChangedMsg{pick: themePick{name: "dusk", mode: appearanceDark}})
	assert.Nil(t, cmd, "a theme the TUI knows reads nothing")

	m.Update(readThemesFor(t, m, themePick{name: "nope", mode: appearanceDark}))
	assert.Equal(t, "gofi-dark", m.palette.Theme.ID, "an unknown theme paints with the gofi theme")
	assert.Equal(t, 2, files.loads)

	count := len(m.opts.Themes)

	m.Update(readThemesFor(t, m, themePick{name: "nope", mode: appearanceDark}))
	assert.Len(t, m.opts.Themes, count, "a theme the TUI has joins it once")
}

// TestSettingsChangedReadsThemesInSettings covers a theme read while the Settings view shows: the
// view lists it at the end with the preview and the cursor where they were, and the pick becomes
// the one esc puts back.
func TestSettingsChangedReadsThemesInSettings(t *testing.T) {
	t.Parallel()

	m, _ := fullTestModel(t)
	m.opts.ThemeFiles = &fakeThemeKeeper{loaded: []*theme.Theme{importedTheme(t)}}

	press(t, m, keyRune(','))
	require.NotNil(t, m.view.settings)

	cursor, rows := m.view.settings.list.Cursor, len(m.view.settings.choices)

	m.Update(readThemesFor(t, m, themePick{name: "dusk", mode: appearanceDark}))
	assert.Equal(t, "gofi-dark", m.palette.Theme.ID, "the preview stays")
	require.Len(t, m.view.settings.choices, rows+1)
	assert.Equal(t, "dusk", m.view.settings.choices[rows].theme.ID)
	assert.Equal(t, cursor, m.view.settings.list.Cursor)
	assert.Equal(t, themePick{name: "dusk", mode: appearanceDark}, m.view.settings.kept)

	press(t, m, keyCode(tea.KeyEscape))
	assert.Equal(t, "dusk", m.palette.Theme.ID, "esc puts back the theme the settings hold")
}

// TestSettingsChangedReadsThemesStale covers themes read for a pick the settings changed again
// meanwhile: the TUI paints with the themes, but keeps the later pick.
func TestSettingsChangedReadsThemesStale(t *testing.T) {
	t.Parallel()

	m, _ := fullTestModel(t)
	m.opts.ThemeFiles = &fakeThemeKeeper{loaded: []*theme.Theme{importedTheme(t)}}

	read := readThemesFor(t, m, themePick{name: "dusk", mode: appearanceDark})

	m.Update(settingsChangedMsg{pick: themePick{name: "nord", mode: appearanceDark}})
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

	_, cmd := m.Update(settingsChangedMsg{pick: themePick{name: "dusk", mode: appearanceDark}})
	assert.Nil(t, cmd)
	assert.Equal(t, "dusk", m.opts.Theme)
	assert.Equal(t, "gofi-dark", m.palette.Theme.ID)
}
