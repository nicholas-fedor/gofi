// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package themeeditor

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// TestThemeEditorPress covers clicks on the editor's controls:
//   - a token moves the cursor to it.
//   - an appearance is chosen.
//   - an arrow nudges its channel.
//   - a field takes focus.
//   - Cancel cancels and Save saves.
//   - the confirm keeps every click from the editor.
//   - an unknown control does nothing.
func TestThemeEditorPress(t *testing.T) {
	t.Parallel()

	keeper := settings.NewThemeKeeper(nil)
	keeper.SavePath = "/themes/gofi-dark-copy.toml"
	editor := newBoardEditor(t, "gofi-dark")
	editor.deps.Keeper = keeper

	editor.press(listControl, settings.BoardAccentRow)
	assert.Equal(t, theme.Accent, editor.token())
	assert.Equal(t, listControl, editor.focus.At)

	editor.press(modeControl, 1)
	assert.Equal(t, theme.Light, editor.appearance)

	editor.press(blueControl, -1)
	assert.Equal(t, "#61E0ED", editor.values[theme.Accent])
	assert.Equal(t, blueControl, editor.focus.At)

	editor.press(nameControl, 0)
	assert.Equal(t, nameControl, editor.focus.At)

	cmd, closed := editor.press(saveControl, 0)
	assert.False(t, closed)
	require.NotNil(t, cmd)
	assert.IsType(t, ask.ThemeSavedMsg{}, cmd())
	assert.Len(t, keeper.Created, 1)

	asking := editorBoard(t, settings.BoardAccent)
	asking.press(cancelControl, 0)
	require.NotNil(t, asking.confirm)

	asking.press(listControl, 0)
	assert.Equal(t, settings.BoardAccentRow, asking.cursor, "the confirm keeps clicks from the editor")

	cmd, closed = newBoardEditor(t, "gofi-dark").press(controls, 0)
	assert.Nil(t, cmd)
	assert.False(t, closed)
}

// TestThemeEditorClick covers a click on a button of Discard changes. Cancel goes back to the
// editor, and Discard closes it. A click with no confirm showing does nothing.
func TestThemeEditorClick(t *testing.T) {
	t.Parallel()

	asking := editorBoard(t, settings.BoardAccent)
	asking.Key(keymap.Esc, "")

	editor := editorBoard(t, settings.BoardAccent)

	_, closed := editor.Click(designtest.Control(t, asking.confirm, discardCopy))
	assert.False(t, closed, "no confirm shows")

	editor.Key(keymap.Esc, "")
	require.NotNil(t, editor.confirm)

	_, closed = editor.Click(designtest.Control(t, editor.confirm, box.CancelCopy))
	assert.False(t, closed)
	assert.Nil(t, editor.confirm, "Cancel goes back to the editor")

	editor.Key(keymap.Esc, "")
	_, closed = editor.Click(designtest.Control(t, editor.confirm, discardCopy))
	assert.True(t, closed, "Discard closes the editor")
}
