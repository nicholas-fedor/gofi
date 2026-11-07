// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package themeeditor

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/designtest/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	confirmdialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/confirm"
)

// TestThemeEditorCancel covers esc closing an editor with no changes at once. Once a color
// changed, esc asks first with Discard changes:
//   - its line names the theme and the colors changed.
//   - its focus starts on Discard.
//   - n and esc go back to the editor with the edits.
//   - y, enter on Discard or a click on it close the editor.
func TestThemeEditorCancel(t *testing.T) {
	t.Parallel()

	_, closed := newBoardEditor(t, "gofi-dark").Key(keymap.Esc, "")
	assert.True(t, closed, "nothing changed, so esc closes at once")

	for _, back := range []string{keymap.Cancel, keymap.Esc} {
		editor := editorBoard(t, settings.BoardAccent)

		_, closed = editor.Key(keymap.Esc, "")
		assert.False(t, closed)
		require.NotNil(t, editor.confirm)
		assert.Equal(t, discardTitle, editor.confirm.Title())
		assert.Equal(t, "gofi Dark copy · 1 colour changed", editor.confirm.Lines()[0].Text) //nolint:misspell // The board spells it so.
		assert.Equal(t, confirmdialog.ActionControl, editor.confirm.Focus(), "the focus starts on Discard")

		_, closed = editor.Key(back, "")
		assert.False(t, closed, "%s goes back", back)
		assert.Nil(t, editor.confirm)
		assert.Equal(t, settings.BoardAccent, editor.values[theme.Accent], "going back keeps the edits")
	}

	for name, discard := range map[string]func(*Dialog) bool{
		"y": func(editor *Dialog) bool {
			_, shut := editor.Key(keymap.Confirm, "y")

			return shut
		},
		"enter": func(editor *Dialog) bool {
			_, shut := editor.Key(keymap.Enter, "")

			return shut
		},
		"click": func(editor *Dialog) bool {
			_, shut := editor.Click(confirmdialog.ActionControl)

			return shut
		},
	} {
		editor := editorBoard(t, settings.BoardAccent)
		editor.Key(keymap.Esc, "")
		assert.True(t, discard(editor), "%s discards", name)
	}

	editor := editorBoard(t, settings.BoardAccent)
	_, closed = editor.Click(confirmdialog.ActionControl)
	assert.False(t, closed, "a click on the confirm's place does nothing while it is closed")
}
