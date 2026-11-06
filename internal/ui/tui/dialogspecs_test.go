// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/adrg/xdg"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	confirmdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/confirm"
	folderdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/folder"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/live"
	tuiview "github.com/nicholas-fedor/gofi/internal/ui/tui/view"
)

// TestDialogAsk covers the dialog specs taking only the asks they answer: a message no view
// asks a dialog with is left to the other parts.
func TestDialogAsk(t *testing.T) {
	t.Parallel()

	m, _ := newTestModel(t, "dark")

	cmd, ok := m.dialogAsk(tea.KeyPressMsg{})
	assert.False(t, ok)
	assert.Nil(t, cmd)
	assert.Nil(t, m.view.dialog)
}

// TestOpenFolderDialog covers the Add folder dialog over the Settings view adding a folder under ~.
// The music folders setting expands the folder and keeps it once it names a folder that is there,
// and the dialog closes.
func TestOpenFolderDialog(t *testing.T) {
	t.Parallel()

	folder := filepath.Join(xdg.Home, "music-"+t.Name())
	require.NoError(t, os.MkdirAll(folder, 0o700))
	t.Cleanup(func() { _ = os.RemoveAll(folder) })

	m, cfg := settingsModel(t, nil)

	update(m, tuiview.AddFolderMsg{Keep: m.view.settings.AddFolder})
	require.IsType(t, &folderdialog.Dialog{}, m.view.dialog)

	update(m, tea.PasteMsg{Content: format.HomePath(folder)})
	update(m, tea.KeyPressMsg{Code: tea.KeyEnter})
	assert.Nil(t, m.view.dialog)

	folders, err := settings.Get(t.Context(), cfg, settings.LocalPaths)
	require.NoError(t, err)
	assert.Contains(t, folders, folder)
}

// TestSettingsRemoveFolder covers Remove on a music folder. The confirm dialog names the folder and
// says that its tracks leave the library. n keeps the folder, and y removes it from the settings.
// The last folder's dialog says its tracks stay.
func TestSettingsRemoveFolder(t *testing.T) {
	t.Parallel()

	m, cfg := settingsModel(t, nil)
	music := filepath.Join(xdg.Home, "Music")

	_, err := cfg.Set(t.Context(), settings.LocalPathsKey, []string{music, designtest.BoardNASFolder})
	require.NoError(t, err)
	update(m, live.SettingsMsg{Pick: theme.Pick{Name: m.opts.Theme, Mode: m.opts.Appearance}})
	require.Equal(t, []string{music, designtest.BoardNASFolder}, m.view.settings.Folders())

	update(m, removeFolder(m, designtest.BoardNASFolder))

	dialog, ok := m.view.dialog.(*confirmdialog.Dialog)
	require.True(t, ok)
	assert.Equal(t, "Remove "+designtest.BoardNASFolder, dialog.Title())
	assert.Equal(t, "Its tracks leave the library.", dialog.Lines()[1].Text)

	update(m, keyRune('n'))
	assert.Nil(t, m.view.dialog)

	update(m, removeFolder(m, designtest.BoardNASFolder))
	update(m, keyRune('y'))
	assert.Nil(t, m.view.dialog)

	folders, err := settings.Get(t.Context(), cfg, settings.LocalPaths)
	require.NoError(t, err)
	assert.Equal(t, []string{music}, folders)

	update(m, removeFolder(m, music))

	dialog, ok = m.view.dialog.(*confirmdialog.Dialog)
	require.True(t, ok)
	assert.Equal(t, "Its tracks stay in the library.", dialog.Lines()[1].Text, "the last folder's tracks stay")
}

// removeFolder returns the ask of the Settings view's Remove on a music folder.
//
// Parameters:
//   - m: the model, whose Settings view shows.
//   - folder: the folder.
//
// Returns:
//   - tuiview.RemoveFolderMsg: the ask.
func removeFolder(m *Model, folder string) tuiview.RemoveFolderMsg {
	state := m.view.settings
	others := slices.ContainsFunc(state.Folders(), func(each string) bool { return each != folder })

	return tuiview.RemoveFolderMsg{
		Remove: func() tea.Cmd { return state.RemoveFolder(folder) }, Folder: folder, Others: others,
	}
}
