// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"image/color"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/chrome"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/toast"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/artists"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/nowplaying"
)

// TestNowPlayingInModel covers the Now playing view in the model:
//   - o opens it over the Artists tab, whose breadcrumb, tab and sidebar row give way to it.
//   - the arrows seek rather than move between the hidden tab's columns.
//   - the hidden tab's other keys do nothing.
//   - the settings key opens Settings in its place.
//   - a tab key closes it and opens that tab.
func TestNowPlayingInModel(t *testing.T) {
	t.Parallel()

	m, ctrl := fullTestModel(t)

	press(t, m, keyRune('1'))
	press(t, m, keyRune('o'))
	require.True(t, m.view.nowPlaying.Showing())

	frame := strings.Split(plainFrame(m), "\n")

	assert.Equal(t, []string{nowplaying.Title}, crumbsOf(&m.view))
	assert.Contains(t, frame[fullTop], "╮╭─ Now playing ")
	assert.True(t, tabHidden(&m.view))

	for row := fullTop + 1; row <= 8; row++ {
		assert.False(t, strings.HasPrefix(frame[row], "│▎"), "row %d selects no view", row)
	}

	ctrl.EXPECT().Seek(mock.Anything, mock.Anything).Return(nil).Once()

	assert.Nil(t, press(t, m, keyCode(tea.KeyRight)), "right seeks")
	assert.Equal(t, artists.PaneArtists, m.view.artists.Focus(), "the hidden columns stay put")

	// The mock expects no Add, so a key that reached the hidden tab fails the test.
	assert.Nil(t, press(t, m, keyRune('a')))

	press(t, m, keyRune(','))
	assert.False(t, m.view.nowPlaying.Showing())
	require.NotNil(t, m.view.settings, "the settings key opens Settings in its place")

	press(t, m, keyRune('o'))
	assert.Nil(t, m.view.settings, "the Now playing key closes Settings")
	require.True(t, m.view.nowPlaying.Showing())

	press(t, m, keyRune('3'))
	assert.False(t, m.view.nowPlaying.Showing())
	assert.Equal(t, tabTracks, m.view.tab)

	press(t, m, keyRune('o'))
	press(t, m, keyCode(tea.KeyEscape))
	assert.False(t, m.view.nowPlaying.Showing(), "esc closes it")
}

// TestSettingsInModel covers the Settings view in the model:
//   - the settings key opens it on the theme in use, with its breadcrumb and the sidebar's Settings
//     row selected.
//   - a move previews the theme under the cursor in the whole TUI.
//   - esc puts the kept theme back.
//   - esc again goes back to the section list, and esc once more closes the view.
//   - a tab key closes it after putting back a preview.
//   - enter keeps a preview, which a model without a settings store keeps for the session.
func TestSettingsInModel(t *testing.T) {
	t.Parallel()

	m, _ := fullTestModel(t)

	press(t, m, keyRune(','))
	require.NotNil(t, m.view.settings)

	frame := strings.Split(plainFrame(m), "\n")

	assert.Equal(t, []string{caption.SettingsLabel, form.AppearanceCopy}, crumbsOf(&m.view))
	assert.Contains(t, frame[fullTop], "╮╭─ Settings ")
	assert.True(t, strings.HasPrefix(frame[chrome.PanelHeight(36)-1], "│▎ ⚙ Settings"), "the Settings row is selected")
	assert.Equal(t, "gofi-dark", m.palette.Theme.ID)

	press(t, m, keyCode(tea.KeyDown))
	assert.Equal(t, "gofi-light", m.palette.Theme.ID, "the preview paints the whole TUI")

	press(t, m, keyCode(tea.KeyEscape))
	assert.Equal(t, "gofi-dark", m.palette.Theme.ID, "esc puts the kept theme back")
	require.NotNil(t, m.view.settings, "esc with a preview keeps the view open")

	press(t, m, keyCode(tea.KeyEscape))
	require.NotNil(t, m.view.settings, "esc with nothing to put back goes back to the section list")

	_, used := m.view.settings.Key(keymap.Esc, "")
	assert.False(t, used, "the section list has focus, so the view leaves esc to the model")

	press(t, m, keyCode(tea.KeyEscape))
	assert.Nil(t, m.view.settings, "esc in the section list closes the view")

	press(t, m, keyRune(','))
	press(t, m, keyCode(tea.KeyDown))
	press(t, m, tabPress(tabQueue))
	assert.Nil(t, m.view.settings)
	assert.Equal(t, tabQueue, m.view.tab)
	assert.Equal(t, "gofi-dark", m.palette.Theme.ID, "leaving the view puts the preview back")

	press(t, m, keyRune(','))
	press(t, m, keyCode(tea.KeyDown))
	assert.Nil(t, press(t, m, keyCode(tea.KeyEnter)), "without a store the keep writes nothing")
	press(t, m, keyRune(','))
	assert.Nil(t, m.view.settings)
	assert.Equal(t, "gofi-light", m.palette.Theme.ID, "the kept theme stays")
	assert.Equal(t, theme.Pick{Name: "gofi", Mode: theme.ModeLight}, theme.Pick{Name: m.opts.Theme, Mode: m.opts.Appearance})
}

// TestSettingsFollowsTheTerminal covers the Settings view while the terminal reports its
// background: the view previews auto with the appearance it reports.
func TestSettingsFollowsTheTerminal(t *testing.T) {
	t.Parallel()

	m, _ := fullTestModel(t)
	m.opts.Appearance = theme.ModeAuto

	press(t, m, keyRune(','))
	m.Update(tea.BackgroundColorMsg{Color: color.White})

	require.NotNil(t, m.view.settings)

	shown, ok := m.view.settings.Current()
	require.True(t, ok)
	assert.Equal(t, "gofi-light", shown.ID, "the cursor follows auto to gofi Light")
}

// TestCoversCloseInTheMiniLayout covers a resize to the mini layout closing the Now playing and the
// Settings views, which only the compact and full layouts draw. The resize also puts back a theme
// preview.
func TestCoversCloseInTheMiniLayout(t *testing.T) {
	t.Parallel()

	m, _ := fullTestModel(t)

	press(t, m, keyRune(','))
	press(t, m, keyCode(tea.KeyDown))
	require.Equal(t, "gofi-light", m.palette.Theme.ID)

	m.Update(tea.WindowSizeMsg{Width: 37, Height: 12})
	assert.Nil(t, m.view.settings)
	assert.Equal(t, "gofi-dark", m.palette.Theme.ID)

	m.Update(tea.WindowSizeMsg{Width: layout.FullMinWidth, Height: 36})
	press(t, m, keyRune('o'))
	require.True(t, m.view.nowPlaying.Showing())

	m.Update(tea.WindowSizeMsg{Width: 37, Height: 12})
	assert.False(t, m.view.nowPlaying.Showing())

	press(t, m, keyRune('o'))
	assert.False(t, m.view.nowPlaying.Showing(), "the mini layout opens no view")
}

// TestCoverKeySets covers the keys that close the Now playing and Settings views, and the keys
// that reach the model past them.
func TestCoverKeySets(t *testing.T) {
	t.Parallel()

	for _, key := range []string{"1", "6", keymap.Search, keymap.Settings, keymap.NowPlaying, keymap.SourceMenu} {
		assert.True(t, coverLeaves(key), key)
	}

	for _, key := range []string{"a", "j", keymap.Enter, "[", keymap.ViewToggle, keymap.Space} {
		assert.False(t, coverLeaves(key), key)
	}

	for _, key := range []string{keymap.Space, "n", keymap.Left, "shift+right", "-", "m", keymap.Help, "q", keymap.Quit, keymap.Refresh} {
		assert.True(t, coverPasses(key), key)
	}

	for _, key := range []string{"a", "A", "j", keymap.Down, keymap.Enter, "[", "]", keymap.ViewToggle, keymap.Esc} {
		assert.False(t, coverPasses(key), key)
	}
}

// TestCoversLeaveTheRemoveDialog covers the Sources view's remove dialog keeping every key from
// what covers the open tab: o and the settings key open nothing over it, and esc closes the
// dialog rather than dismiss a toast.
func TestCoversLeaveTheRemoveDialog(t *testing.T) {
	t.Parallel()

	m, _ := sourcesModel(t)

	pressAndLoad(t, m, tabPress(tabSources))
	pressAndLoad(t, m, keyRune('j'))
	pressAndLoad(t, m, keyRune('x'))
	require.True(t, m.view.sources.Removing())

	m.view.toasts.Push(toast.Error, toast.PlayTitle, toast.LogBody)

	press(t, m, keyRune('o'))
	press(t, m, keyRune(','))
	assert.False(t, m.view.nowPlaying.Showing())
	assert.Nil(t, m.view.settings)

	press(t, m, keyCode(tea.KeyEscape))
	assert.False(t, m.view.sources.Removing(), "esc closes the dialog")
	assert.Equal(t, []string{toast.PlayTitle}, titlesOf(&m.view.toasts), "the toast stays")
}
