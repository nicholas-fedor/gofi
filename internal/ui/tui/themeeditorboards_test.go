// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
)

// Sample data of the theme editor boards.
const (
	// boardAccent is the accent the boards give the copy of gofi Dark.
	boardAccent = "#7BD88F"
	// boardHardAccent is the accent of the contrast board, which falls short on the background.
	boardHardAccent = "#33464D"
	// boardAccentRow is the accent's place in design order.
	boardAccentRow = 8
	// boardSavedPath is the file the saved board's toast names.
	boardSavedPath = "~/.config/gofi/themes/gofi-dark-copy.toml"
)

// themeEditorBoard sets up the TUI state of the theme editor boards over the Settings board:
// the editor of a copy of gofi Dark with its accent typed into the hex field, which has focus,
// as the new theme board shows it, an accent below the contrast policy on the contrast board,
// Discard changes over the editor on the discard board, and on the saved board the copy saved,
// in use and under the cursor, with the toast that names its file.
//
// Parameters:
//   - t: the test.
//   - vw: the state to set up.
//   - board: the board's name.
//
// Returns:
//   - bool: whether board is a theme editor board.
func themeEditorBoard(t *testing.T, vw *view, board string) bool {
	t.Helper()

	switch board {
	case "settings-appearance-120x36-new-theme":
		vw.dialog = editorBoard(t, boardAccent)
	case "settings-appearance-120x36-theme-contrast":
		vw.dialog = editorBoard(t, boardHardAccent)
	case "settings-appearance-120x36-theme-discard":
		editor := editorBoard(t, boardAccent)
		editor.Key(keymap.Esc, "")
		vw.dialog = editor
	case "settings-appearance-120x36-theme-saved":
		state := boardCursorRig(t).state
		state.put(editorBoard(t, boardAccent).draft)
		vw.settings = state
		vw.toasts = toastState{shown: []toast{{
			expires: time.Time{}, title: toastSavedTitle + "gofi Dark copy", body: boardSavedPath, kind: toastInfo,
		}}}

		return true
	default:
		return false
	}

	vw.settings = boardCursorRig(t).state

	return true
}

// editorBoard returns the theme editor as the boards show it: a copy of gofi Dark, with the
// cursor moved down to the accent, enter pressed to edit it, and accent typed over its color.
//
// Parameters:
//   - t: the test.
//   - accent: the color typed.
//
// Returns:
//   - *themeEditor: the editor.
func editorBoard(t *testing.T, accent string) *themeEditor {
	t.Helper()

	editor := newBoardEditor(t, "gofi-dark")

	for range boardAccentRow {
		editor.Key(keymap.Down, "")
	}

	editor.Key(keymap.Enter, "")
	editor.Key(keymap.ClearLine, "")
	editor.Paste(accent)
	require.Equal(t, accent, editor.values[theme.Accent])

	return editor
}

// newBoardEditor returns the editor of a copy of one of the board's themes, which saves nothing
// and paints nothing.
//
// Parameters:
//   - t: the test.
//   - id: the theme's ID.
//
// Returns:
//   - *themeEditor: the editor.
func newBoardEditor(t *testing.T, id string) *themeEditor {
	t.Helper()

	from, err := theme.Resolve(boardThemes(t), id, theme.Dark)
	require.NoError(t, err)

	return newThemeEditor(&editorSeed{
		keeper: &fakeThemeKeeper{}, run: testRun(t), paint: func() {}, from: from, themes: boardThemes(t),
		replace: false,
	})
}
