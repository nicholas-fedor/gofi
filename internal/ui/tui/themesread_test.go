// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/live"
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

	_, cmd := m.Update(live.SettingsMsg{Pick: pick})
	require.NotNil(t, cmd, "an unknown theme reads the themes directory")

	read, ok := cmd().(themesReadMsg)
	require.True(t, ok)

	return read
}

// TestSettingsChangedReadsThemes covers ui.theme changing to a theme the TUI does not know, such as
// one gofi theme import kept while the TUI runs. The screen waits while the TUI reads the themes
// directory again, then paints with the theme. A theme still unknown after the read paints with the
// gofi theme, as at start, with no second read. A theme that did not load is logged.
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

	_, cmd = m.Update(live.SettingsMsg{Pick: theme.Pick{Name: "dusk", Mode: theme.ModeDark}})
	assert.Nil(t, cmd, "a theme the TUI knows reads nothing")

	m.Update(readThemesFor(t, m, theme.Pick{Name: "nope", Mode: theme.ModeDark}))
	assert.Equal(t, "gofi-dark", m.palette.Theme.ID, "an unknown theme paints with the gofi theme")
	assert.Equal(t, 2, files.loads)

	count := len(m.opts.Themes)

	m.Update(readThemesFor(t, m, theme.Pick{Name: "nope", Mode: theme.ModeDark}))
	assert.Len(t, m.opts.Themes, count, "a theme the TUI has joins it once")
}

// TestSettingsChangedReadsThemesInSettings covers a theme read while the Settings view shows. The
// view lists it at the end with the preview and the cursor where they were. The pick becomes the
// one the view puts back as it closes.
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

	m.Update(live.SettingsMsg{Pick: theme.Pick{Name: "nord", Mode: theme.ModeDark}})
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

	_, cmd := m.Update(live.SettingsMsg{Pick: theme.Pick{Name: "dusk", Mode: theme.ModeDark}})
	assert.Nil(t, cmd)
	assert.Equal(t, "dusk", m.opts.Theme)
	assert.Equal(t, "gofi-dark", m.palette.Theme.ID)
}
