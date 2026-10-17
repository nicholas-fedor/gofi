// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/adrg/xdg"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
)

// folderRig returns the Add folder dialog with the folders it adds recorded, and its checks run
// at once.
func folderRig(t *testing.T) (*folderDialog, *[]string) {
	t.Helper()

	var kept []string

	dialog := newFolderDialog(func(root string) tea.Cmd {
		kept = append(kept, root)

		return nil
	}, testRun(t))

	return dialog, &kept
}

// TestFolderDialogAdds covers adding a folder under ~, which the dialog expands as the music
// folders setting stores it and keeps once it names a folder that is there, closing the
// dialog.
func TestFolderDialogAdds(t *testing.T) {
	t.Parallel()

	folder := filepath.Join(xdg.Home, "music-"+t.Name())
	require.NoError(t, os.MkdirAll(folder, 0o700))
	t.Cleanup(func() { _ = os.RemoveAll(folder) })

	dialog, kept := folderRig(t)
	dialog.paste(homeShort(folder))

	cmd, closed := dialog.key(keymap.Enter, "")
	require.False(t, closed)
	require.NotNil(t, cmd)

	_, closed, ok := dialog.land(cmd())
	assert.True(t, ok)
	assert.True(t, closed)
	assert.Equal(t, []string{folder}, *kept)
}

// TestFolderDialogRefuses covers the paths the dialog refuses: an empty one, one that names
// nothing, and a file, each saying why and keeping nothing. Editing the path clears the status.
func TestFolderDialogRefuses(t *testing.T) {
	t.Parallel()

	file := filepath.Join(t.TempDir(), "song.flac")
	require.NoError(t, os.WriteFile(file, []byte("x"), 0o600))

	dialog, kept := folderRig(t)

	cmd, _ := dialog.key(keymap.Enter, "")
	assert.Nil(t, cmd)
	assert.Equal(t, flowStatus{text: "Enter the folder", tone: toneFailed}, dialog.status)

	for _, path := range []string{"/no/such/folder", file} {
		dialog.folder.wipe()
		dialog.focus.at = folderFieldControl
		dialog.paste(path)

		cmd, _ = dialog.click(folderAddControl)
		require.NotNil(t, cmd, path)

		_, closed, ok := dialog.land(cmd())
		assert.True(t, ok)
		assert.False(t, closed, path)
		assert.Equal(t, flowStatus{text: folderMissingCopy, tone: toneFailed}, dialog.status, path)
	}

	assert.Empty(t, *kept)

	dialog.focus.at = folderFieldControl
	dialog.key("a", "a")
	assert.Equal(t, toneNone, dialog.status.tone, "an edit clears the status")
}

// TestFolderDialogControls covers the focus keys, Cancel and esc closing the dialog, clicks
// out of the focus order doing nothing, a check the dialog no longer waits for being dropped,
// and a paste reaching the path only while it has focus.
func TestFolderDialogControls(t *testing.T) {
	t.Parallel()

	dialog, _ := folderRig(t)

	_, closed := dialog.key(keymap.Esc, "")
	assert.True(t, closed)

	dialog.key(keymap.NextFocus, "")
	assert.Equal(t, folderCancelControl, dialog.focus.at)

	dialog.paste("ignored")
	assert.True(t, dialog.folder.empty(), "the paste reaches no button")

	_, closed = dialog.key(keymap.Enter, "")
	assert.True(t, closed, "Cancel closes the dialog")

	_, closed = dialog.click(-1)
	assert.False(t, closed)

	_, closed = dialog.click(folderCancelControl)
	assert.True(t, closed)

	dialog.gen = 2
	_, closed, ok := dialog.land(folderCheckedMsg{err: nil, owner: dialog, root: "/a", gen: 1})
	assert.True(t, ok, "an old check is the dialog's")
	assert.False(t, closed, "and is dropped")

	_, _, ok = dialog.land(scrobbleChangedMsg{})
	assert.False(t, ok)

	dialog.release()
}

// TestFolderDialogDraw covers the dialog drawn in the flow dialogs' style: the title, the Folder
// field, and Cancel and Add, in the middle of the area above the player.
func TestFolderDialogDraw(t *testing.T) {
	t.Parallel()

	dialog, _ := folderRig(t)
	dialog.paste("~/Music")

	pal := gofiPalette(t)
	cv := canvas.New(120, 30, pal.Base)
	dialog.draw(cv, &layout.Rect{Col: 0, Row: 0, Width: 120, Height: 30}, pal)

	plain := cv.Plain()
	assert.Contains(t, plain, "╭─ Add folder ─")
	assert.Contains(t, plain, folderLabelCopy)
	assert.Contains(t, plain, "~/Music▏")
	assert.Contains(t, plain, "Cancel    Add")
	assert.Equal(t, formGaps(1), dialog.gaps())
	assert.Equal(t, 1, strings.Count(plain, "╭─"))
}
