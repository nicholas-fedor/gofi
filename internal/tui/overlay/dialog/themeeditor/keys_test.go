// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package themeeditor

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// TestThemeEditorList covers the token list:
//   - down from the tenth token moves to the eleventh.
//   - left and right move between the columns at the same row.
//   - the ends keep the cursor.
//   - each move shows the token's color in the hex field.
//   - enter focuses the hex field.
func TestThemeEditorList(t *testing.T) {
	t.Parallel()

	editor := newBoardEditor(t, "gofi-dark")

	editor.Key(keymap.Up, "")
	assert.Equal(t, 0, editor.cursor, "up from the first token stays")

	for range tokenColumnRows {
		editor.Key(keymap.Down, "")
	}

	assert.Equal(t, theme.AccentFg, editor.token(), "down from the tenth reaches the eleventh")
	assert.Equal(t, "#0E1416", editor.hex.Text())

	editor.Key(keymap.Right, "")
	assert.Equal(t, theme.AccentFg, editor.token(), "right from the second column stays")

	editor.Key(keymap.Left, "")
	assert.Equal(t, theme.Background, editor.token())

	editor.Key(keymap.Left, "")
	assert.Equal(t, theme.Background, editor.token(), "left from the first column stays")

	editor.Key("l", "l")
	editor.Key("j", "j")
	assert.Equal(t, theme.SelectionBg, editor.token())

	editor.Key("k", "k")
	editor.Key("h", "h")
	assert.Equal(t, theme.Background, editor.token())

	editor.moveCursor(len(theme.Tokens()) - 1)
	editor.Key(keymap.Down, "")
	assert.Equal(t, theme.ArtPlaceholder, editor.token(), "down from the last token stays")

	editor.Key(keymap.Enter, "")
	assert.Equal(t, hexControl, editor.focus.At)
}

// TestThemeEditorFocus covers tab moving through every control in focus order and round to the
// first, shift+tab going back, and enter in a field or on a stepper going back to the list.
func TestThemeEditorFocus(t *testing.T) {
	t.Parallel()

	editor := newBoardEditor(t, "gofi-dark")

	for _, want := range []int{
		hexControl, redControl, greenControl, blueControl, cancelControl,
		saveControl, nameControl, modeControl, listControl,
	} {
		editor.Key(keymap.NextFocus, "")
		assert.Equal(t, want, editor.focus.At)
	}

	editor.Key(keymap.PrevFocus, "")
	assert.Equal(t, modeControl, editor.focus.At)

	editor.Key(keymap.Enter, "")
	assert.Equal(t, listControl, editor.focus.At)

	for _, control := range []int{nameControl, hexControl, redControl} {
		editor.focusOn(control)
		editor.Key(keymap.Enter, "")
		assert.Equal(t, listControl, editor.focus.At, "enter goes back to the list from %d", control)
	}
}

// TestThemeEditorPaste covers a paste into the Name field renaming the theme. A paste into the
// hex field takes the color. A paste on the list or while the confirm shows does nothing.
func TestThemeEditorPaste(t *testing.T) {
	t.Parallel()

	editor := newBoardEditor(t, "gofi-dark")

	editor.Paste("#FFFFFF")
	assert.Equal(t, "#0E1416", editor.values[theme.Background], "the list takes no paste")

	editor.focusOn(nameControl)
	editor.Paste(" 2")
	assert.Equal(t, "gofi Dark copy 2", editor.draft.Name)
	assert.Equal(t, "gofi-dark-copy-2", editor.draft.ID)

	editor.focusOn(hexControl)
	editor.Key(keymap.ClearLine, "")
	editor.Paste("#FFFFFF")
	assert.Equal(t, "#FFFFFF", editor.values[theme.Background])

	editor.Key(keymap.Esc, "")
	require.NotNil(t, editor.confirm)
	editor.Paste("#000000")
	assert.Equal(t, "#FFFFFF", editor.values[theme.Background])
}

// TestThemeEditorCancel covers esc closing an editor with no changes at once. Once a color
// changed, esc asks first with Discard changes:
//   - its line shows the theme's name and how many colors changed.
//   - its focus starts on Discard.
//   - n and esc go back to the editor with the edits.
//   - y closes the editor. enter on Discard and a click on it do too.
func TestThemeEditorCancel(t *testing.T) {
	t.Parallel()

	_, closed := newBoardEditor(t, "gofi-dark").Key(keymap.Esc, "")
	assert.True(t, closed, "nothing changed, so esc closes at once")

	for _, back := range []string{keymap.Cancel, keymap.Esc} {
		editor := editorBoard(t, settings.BoardAccent)

		_, closed = editor.Key(keymap.Esc, "")
		assert.False(t, closed)
		require.NotNil(t, editor.confirm)
		assert.Equal(t, discardTitle, designtest.Title(t, editor.confirm))
		assert.Equal(t, "gofi Dark copy · 1 colour changed", designtest.Rows(t, editor.confirm)[0]) //nolint:misspell // The board spells it so.
		assert.Equal(t, designtest.Control(t, editor.confirm, discardCopy), designtest.Focused(t, editor.confirm),
			"the focus starts on Discard")

		_, closed = editor.Key(back, "")
		assert.False(t, closed, "%s goes back", back)
		assert.Nil(t, editor.confirm)
		assert.Equal(t, settings.BoardAccent, editor.values[theme.Accent], "going back keeps the edits")
	}

	for name, discard := range map[string]func(*editor) bool{
		"y": func(editor *editor) bool {
			_, shut := editor.Key(keymap.Confirm, "y")

			return shut
		},
		"enter": func(editor *editor) bool {
			_, shut := editor.Key(keymap.Enter, "")

			return shut
		},
		"click": func(editor *editor) bool {
			_, shut := editor.Click(designtest.Control(t, editor.confirm, discardCopy))

			return shut
		},
	} {
		editor := editorBoard(t, settings.BoardAccent)
		editor.Key(keymap.Esc, "")
		assert.True(t, discard(editor), "%s discards", name)
	}

	asking := editorBoard(t, settings.BoardAccent)
	asking.Key(keymap.Esc, "")

	editor := editorBoard(t, settings.BoardAccent)
	_, closed = editor.Click(designtest.Control(t, asking.confirm, discardCopy))
	assert.False(t, closed, "a click on the confirm's place does nothing while it is closed")
}
