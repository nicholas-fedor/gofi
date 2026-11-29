// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package folder

import (
	"context"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/confirm"
)

// TestSpec covers the music folders' asks:
//   - the Add folder dialog.
//   - the question before a folder is removed, which says the tracks leave the library while
//     other folders stay and stay with the last one, and whose yes removes the folder.
//   - any other message, which the spec leaves.
func TestSpec(t *testing.T) {
	t.Parallel()

	rt := &dialog.Runtime{Run: func(fn func(ctx context.Context) tea.Msg) tea.Cmd {
		return func() tea.Msg { return fn(t.Context()) }
	}}

	opened, cmd, ok := Spec().Open(rt, ask.AddFolderMsg{Keep: func(string) tea.Cmd { return nil }})
	require.True(t, ok)
	assert.Nil(t, cmd)
	assert.IsType(t, &folderDialog{}, opened)

	removed := false
	remove := ask.RemoveFolderMsg{
		Remove: func() tea.Cmd { removed = true; return nil }, Folder: "/srv/music", Others: true,
	}

	opened, _, ok = Spec().Open(rt, remove)
	require.True(t, ok)

	question, isConfirm := opened.(*confirm.Dialog)
	require.True(t, isConfirm)
	assert.Equal(t, "Remove /srv/music", designtest.Title(t, question))
	assert.Equal(t, droppedTracksCopy, designtest.Rows(t, question)[1])

	question.Key("y", "")
	assert.True(t, removed, "yes removes the folder")

	remove.Others = false
	opened, _, _ = Spec().Open(rt, remove)
	last, isConfirm := opened.(*confirm.Dialog)
	require.True(t, isConfirm)
	assert.Equal(t, keptTracksCopy, designtest.Rows(t, last)[1], "the last folder's tracks stay")

	opened, cmd, ok = Spec().Open(rt, tea.KeyPressMsg{})
	assert.False(t, ok)
	assert.Nil(t, opened)
	assert.Nil(t, cmd)
	assert.Nil(t, Spec().Land, "the dialogs alone take their outcomes")
}
