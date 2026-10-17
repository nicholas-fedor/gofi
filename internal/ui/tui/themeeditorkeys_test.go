// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/status"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// TestThemeEditorCancel covers esc closing an editor with no changes at once, and asking first
// with Discard changes once a color changed: its line names the theme and the colors changed,
// its focus starts on Discard, n and esc go back to the editor with the edits, and y, enter on
// Discard or a click on it close the editor.
func TestThemeEditorCancel(t *testing.T) {
	t.Parallel()

	_, closed := newBoardEditor(t, "gofi-dark").Key(keymap.Esc, "")
	assert.True(t, closed, "nothing changed, so esc closes at once")

	for _, back := range []string{keymap.Cancel, keymap.Esc} {
		editor := editorBoard(t, boardAccent)

		_, closed = editor.Key(keymap.Esc, "")
		assert.False(t, closed)
		require.NotNil(t, editor.confirm)
		assert.Equal(t, discardTitle, editor.confirm.title)
		assert.Equal(t, "gofi Dark copy · 1 colour changed", editor.confirm.lines[0].text) //nolint:misspell // The board spells it so.
		assert.Equal(t, confirmActionControl, editor.confirm.focus.At, "the focus starts on Discard")

		_, closed = editor.Key(back, "")
		assert.False(t, closed, "%s goes back", back)
		assert.Nil(t, editor.confirm)
		assert.Equal(t, boardAccent, editor.values[theme.Accent], "going back keeps the edits")
	}

	for name, discard := range map[string]func(*themeEditor) bool{
		"y": func(editor *themeEditor) bool {
			_, shut := editor.Key(keymap.Confirm, "y")

			return shut
		},
		"enter": func(editor *themeEditor) bool {
			_, shut := editor.Key(keymap.Enter, "")

			return shut
		},
		"click": func(editor *themeEditor) bool {
			_, shut := editor.Click(confirmActionControl)

			return shut
		},
	} {
		editor := editorBoard(t, boardAccent)
		editor.Key(keymap.Esc, "")
		assert.True(t, discard(editor), "%s discards", name)
	}

	editor := editorBoard(t, boardAccent)
	_, closed = editor.Click(confirmActionControl)
	assert.False(t, closed, "a click on the confirm's place does nothing while it is closed")
}

// TestThemeEditorPress covers clicks on the editor's controls: a token moves the cursor to it,
// an appearance is chosen, an arrow nudges its channel, a field takes focus, Cancel cancels and
// Save saves, while the confirm keeps every click from the editor and an unknown control does
// nothing.
func TestThemeEditorPress(t *testing.T) {
	t.Parallel()

	keeper := &fakeThemeKeeper{savePath: "/themes/gofi-dark-copy.toml"}
	editor := newBoardEditor(t, "gofi-dark")
	editor.keeper = keeper

	editor.press(editorListControl, boardAccentRow)
	assert.Equal(t, theme.Accent, editor.token())
	assert.Equal(t, editorListControl, editor.focus.At)

	editor.press(editorModeControl, 1)
	assert.Equal(t, theme.Light, editor.appearance)

	editor.press(editorBlueControl, -1)
	assert.Equal(t, "#61E0ED", editor.values[theme.Accent])
	assert.Equal(t, editorBlueControl, editor.focus.At)

	editor.press(editorNameControl, 0)
	assert.Equal(t, editorNameControl, editor.focus.At)

	cmd, closed := editor.press(editorSaveControl, 0)
	assert.False(t, closed)
	require.NotNil(t, cmd)
	assert.IsType(t, themeSavedMsg{}, cmd())
	assert.Len(t, keeper.created, 1)

	asking := editorBoard(t, boardAccent)
	asking.press(editorCancelControl, 0)
	require.NotNil(t, asking.confirm)

	asking.press(editorListControl, 0)
	assert.Equal(t, boardAccentRow, asking.cursor, "the confirm keeps clicks from the editor")

	cmd, closed = newBoardEditor(t, "gofi-dark").press(editorControls, 0)
	assert.Nil(t, cmd)
	assert.False(t, closed)
}

// TestThemeEditorPaste covers a paste into the Name field renaming the theme, a paste into the
// hex field taking the color, and a paste on the list or while the confirm shows doing nothing.
func TestThemeEditorPaste(t *testing.T) {
	t.Parallel()

	editor := newBoardEditor(t, "gofi-dark")

	editor.Paste("#FFFFFF")
	assert.Equal(t, "#0E1416", editor.values[theme.Background], "the list takes no paste")

	editor.focusOn(editorNameControl)
	editor.Paste(" 2")
	assert.Equal(t, "gofi Dark copy 2", editor.draft.Name)
	assert.Equal(t, "gofi-dark-copy-2", editor.draft.ID)

	editor.focusOn(editorHexControl)
	editor.Key(keymap.ClearLine, "")
	editor.Paste("#FFFFFF")
	assert.Equal(t, "#FFFFFF", editor.values[theme.Background])

	editor.Key(keymap.Esc, "")
	require.NotNil(t, editor.confirm)
	editor.Paste("#000000")
	assert.Equal(t, "#FFFFFF", editor.values[theme.Background])
}

// TestThemeEditorLand covers the outcome of a save: the saved theme closing the editor, a name
// taken meanwhile saying so, another failure keeping the editor open with its edits, a stale
// outcome dropped and a message of another dialog left alone.
func TestThemeEditorLand(t *testing.T) {
	t.Parallel()

	editor := editorBoard(t, boardAccent)
	editor.busy, editor.gen = true, 2

	_, closed, ok := editor.Land(themeSavedMsg{err: nil, owner: editor, saved: editor.draft, path: "", gen: 1})
	assert.True(t, ok, "a stale outcome is the editor's, and dropped")
	assert.False(t, closed)
	assert.True(t, editor.busy)

	_, closed, ok = editor.Land(themeSavedMsg{err: theme.ErrThemeTaken, owner: editor, saved: nil, path: "", gen: 2})
	assert.True(t, ok)
	assert.False(t, closed)
	assert.False(t, editor.busy)
	assert.Equal(t, status.NameTakenCopy, editor.status.Text)

	_, closed, _ = editor.Land(themeSavedMsg{err: errors.New("disk full"), owner: editor, saved: nil, path: "", gen: 2})
	assert.False(t, closed, "a failure keeps the edits")
	assert.Equal(t, form.ToneNone, editor.status.Tone, "the toast says why")

	_, closed, _ = editor.Land(themeSavedMsg{err: nil, owner: editor, saved: editor.draft, path: "", gen: 2})
	assert.True(t, closed)

	_, _, ok = editor.Land(themeKeptMsg{err: nil, owner: nil, kept: nil, gen: 0})
	assert.False(t, ok)
}

// TestThemeEditorRelease covers closing the editor repainting the screen.
func TestThemeEditorRelease(t *testing.T) {
	t.Parallel()

	paints := 0
	editor := newBoardEditor(t, "gofi-dark")
	editor.paint = func() { paints++ }

	editor.Release()
	assert.Equal(t, 1, paints)
}
