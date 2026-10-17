// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"os"
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/adrg/xdg"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ui/format"
	folderdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/folder"
)

// TestOpenFolderDialog covers the Add folder dialog over the Settings view adding a folder under
// ~, which the music folders setting expands and keeps once it names a folder that is there,
// closing the dialog.
func TestOpenFolderDialog(t *testing.T) {
	t.Parallel()

	folder := filepath.Join(xdg.Home, "music-"+t.Name())
	require.NoError(t, os.MkdirAll(folder, 0o700))
	t.Cleanup(func() { _ = os.RemoveAll(folder) })

	m, cfg := settingsModel(t, nil)

	m.openFolderDialog()
	require.IsType(t, &folderdialog.Dialog{}, m.view.dialog)

	update(m, tea.PasteMsg{Content: format.HomePath(folder)})
	update(m, tea.KeyPressMsg{Code: tea.KeyEnter})
	assert.Nil(t, m.view.dialog)

	folders, err := cfg.Paths(t.Context(), libraryPathsKey)
	require.NoError(t, err)
	assert.Contains(t, folders, folder)
}
