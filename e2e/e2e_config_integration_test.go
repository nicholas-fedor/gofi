// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package e2e_test

import (
	"image/color"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
)

// themeBackground returns the background color of a built-in theme, as a dark terminal shows it.
//
// Parameters:
//   - t: the test.
//   - name: the theme's name, such as nord.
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

// TestConfigWhileRunning covers gofi config from a second process while gofi runs, which holds
// the instance lock: the commands reach the running gofi over its socket, which writes each
// change through its own settings. A ReplayGain mode set this way reads back from the running
// gofi, a theme set this way repaints the whole TUI at once, from the gofi background to the
// Nord one, and search.local set this way takes the music folders out of search and puts them
// back at once: the Local card says so, and the search asks no source, then the music folders
// again.
func TestConfigWhileRunning(t *testing.T) {
	t.Parallel()

	tui := startFull(t, "", nil)
	sb := tui.Sandbox()

	gofiBackground, nordBackground := themeBackground(t, "gofi"), themeBackground(t, "nord")
	require.False(t, sameColor(gofiBackground, nordBackground))
	assert.True(t, sameColor(gofiBackground, backgroundAt(t, tui, panelBlankCol, panelBlankRow)),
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
		return sameColor(nordBackground, backgroundAt(t, tui, panelBlankCol, panelBlankRow))
	}, screenTimeout)

	out, err = sb.Run(t.Context(), "", "config", "set", "audio.sample_rate", "48000")
	require.NoError(t, err)
	assert.Equal(t, "audio.sample_rate = 48000 (takes effect after a restart)\n", out)

	tui.Press(e2e.ViewSources)
	tui.WaitForFunc(t, "the Local card", containsAll("Sources 1 configured", "╭─ Local ─ files", "in search"),
		screenTimeout)

	out, err = sb.Run(t.Context(), "", "config", "set", "search.local", "false")
	require.NoError(t, err)
	assert.Equal(t, "search.local = false\n", out)

	tui.WaitFor(t, "not in search", screenTimeout)

	tui.Press("/")
	tui.Type("massive")
	tui.WaitFor(t, "0 results · 0 of 0 sources", screenTimeout)

	out, err = sb.Run(t.Context(), "", "config", "set", "search.local", "true")
	require.NoError(t, err)
	assert.Equal(t, "search.local = true\n", out)

	tui.Press("backspace")
	tui.Type("e")
	tui.WaitForFunc(t, "the local matches", containsAll("1 of 1 source", "Local 8"), screenTimeout)
}
