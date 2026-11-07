// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package themeeditor

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// TestThemeEditorList covers the token list:
//   - down past the tenth token reaches the eleventh.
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
	assert.Equal(t, HexControl, editor.focus.At)
}

// TestThemeEditorFocus covers tab moving through every control in focus order and round to the
// first. Shift+tab goes back. Enter in a field or on a stepper goes back to the list.
func TestThemeEditorFocus(t *testing.T) {
	t.Parallel()

	editor := newBoardEditor(t, "gofi-dark")

	for _, want := range []int{
		HexControl, RedControl, GreenControl, BlueControl, CancelControl,
		SaveControl, NameControl, ModeControl, ListControl,
	} {
		editor.Key(keymap.NextFocus, "")
		assert.Equal(t, want, editor.focus.At)
	}

	editor.Key(keymap.PrevFocus, "")
	assert.Equal(t, ModeControl, editor.focus.At)

	editor.Key(keymap.Enter, "")
	assert.Equal(t, ListControl, editor.focus.At)

	for _, control := range []int{NameControl, HexControl, RedControl} {
		editor.focusOn(control)
		editor.Key(keymap.Enter, "")
		assert.Equal(t, ListControl, editor.focus.At, "enter goes back to the list from %d", control)
	}
}

// TestThemeEditorPaste covers a paste into the Name field renaming the theme. A paste into the
// hex field takes the color. A paste on the list or while the confirm shows does nothing.
func TestThemeEditorPaste(t *testing.T) {
	t.Parallel()

	editor := newBoardEditor(t, "gofi-dark")

	editor.Paste("#FFFFFF")
	assert.Equal(t, "#0E1416", editor.values[theme.Background], "the list takes no paste")

	editor.focusOn(NameControl)
	editor.Paste(" 2")
	assert.Equal(t, "gofi Dark copy 2", editor.draft.Name)
	assert.Equal(t, "gofi-dark-copy-2", editor.draft.ID)

	editor.focusOn(HexControl)
	editor.Key(keymap.ClearLine, "")
	editor.Paste("#FFFFFF")
	assert.Equal(t, "#FFFFFF", editor.values[theme.Background])

	editor.Key(keymap.Esc, "")
	require.NotNil(t, editor.confirm)
	editor.Paste("#000000")
	assert.Equal(t, "#FFFFFF", editor.values[theme.Background])
}
