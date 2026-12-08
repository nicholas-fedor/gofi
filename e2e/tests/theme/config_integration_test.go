// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package theme_test

import (
	"image/color"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/suite"
	"github.com/nicholas-fedor/gofi/e2e/terminal"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// themeBackground returns the background color of a built-in theme, as a dark terminal shows it.
//
// Parameters:
//   - t: the test.
//   - name: the theme's name, such as "nord".
//
// Returns:
//   - color.Color: the theme's background.
func themeBackground(t *testing.T, name string) color.Color {
	t.Helper()

	themes, err := theme.Builtin()
	require.NoError(t, err)

	chosen, err := theme.Resolve(themes, name, theme.Dark)
	require.NoError(t, err)

	return chosen.Color(theme.Background)
}

// TestConfigWhileRunning covers gofi config from a second process while gofi runs and holds the
// instance lock. The commands call the running gofi over its socket, and it writes each change
// through its own settings. Set this way:
//   - a ReplayGain mode reads back from the running gofi.
//   - a theme repaints the whole TUI at once, from the gofi background to the Nord one.
//   - search.local takes the music folders out of search and puts them back at once. The Local
//     card says so. The search asks no source, then the music folders again.
func TestConfigWhileRunning(t *testing.T) {
	t.Parallel()

	tui := suite.StartFull(t, "", nil)
	sb := tui.Term().Sandbox()

	gofiBackground, nordBackground := themeBackground(t, "gofi"), themeBackground(t, "nord")
	require.False(t, suite.SameColor(gofiBackground, nordBackground))
	assert.True(t, suite.SameColor(gofiBackground, suite.BackgroundAt(t, tui, suite.PanelBlankCol, suite.PanelBlankRow)),
		"the TUI starts in the gofi theme")

	out, err := sb.Run(t.Context(), "", "config", "set", "audio.replaygain", "track")
	require.NoError(t, err)
	assert.Equal(t, "audio.replaygain = track\n", out)

	out, err = sb.Run(t.Context(), "", "config", "get", "audio.replaygain")
	require.NoError(t, err)
	assert.Equal(t, "track\n", out)

	out, err = sb.Run(t.Context(), "", "config", "set", "ui.theme", "nord")
	require.NoError(t, err)
	assert.Equal(t, "ui.theme = nord\n", out)

	tui.WaitForFunc(t, "the Nord repaint", func([]string) bool {
		return suite.SameColor(nordBackground, suite.BackgroundAt(t, tui, suite.PanelBlankCol, suite.PanelBlankRow))
	}, suite.ScreenTimeout)

	out, err = sb.Run(t.Context(), "", "config", "set", "audio.sample_rate", "48000")
	require.NoError(t, err)
	assert.Equal(t, "audio.sample_rate = 48000 (takes effect after a restart)\n", out)

	tui.Press(terminal.ViewSources)
	tui.WaitForFunc(t, "the Local card", suite.ContainsAll("Sources 1 configured", "╭─ Local ─ files", "in search"),
		suite.ScreenTimeout)

	out, err = sb.Run(t.Context(), "", "config", "set", "search.local", "false")
	require.NoError(t, err)
	assert.Equal(t, "search.local = false\n", out)

	tui.WaitFor(t, "not in search", suite.ScreenTimeout)

	tui.Press("/")
	tui.Type("massive")
	tui.WaitFor(t, "0 results · 0 of 0 sources", suite.ScreenTimeout)

	out, err = sb.Run(t.Context(), "", "config", "set", "search.local", "true")
	require.NoError(t, err)
	assert.Equal(t, "search.local = true\n", out)

	tui.Press("backspace")
	tui.Type("e")
	tui.WaitForFunc(t, "the local matches", suite.ContainsAll("1 of 1 source", "Local 8"), suite.ScreenTimeout)
}
