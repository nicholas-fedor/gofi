// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/designtest/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	themeeditordialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/themeeditor"
)

// boardSavedPath is the file the theme editor's saved board's toast names.
const boardSavedPath = "~/.config/gofi/themes/gofi-dark-copy.toml"

// themeEditorBoard sets up the TUI state of the theme editor boards over the Settings board. The
// new theme board shows the editor of a copy of gofi Dark with its accent typed into the hex field,
// which has focus. The contrast board shows an accent below the contrast policy. The discard board
// shows Discard changes over the editor. The saved board shows the copy saved, in use and under the
// cursor, with the toast that names its file.
//
// Parameters:
//   - t: the test.
//   - vw: the state to set up.
//   - board: the board's name.
//
// Returns:
//   - bool: whether board is a theme editor board.
func themeEditorBoard(t *testing.T, vw *boardState, board string) bool {
	t.Helper()

	switch board {
	case "settings-appearance-120x36-new-theme":
		showDialog(vw, editorBoard(t, settings.BoardAccent))
	case "settings-appearance-120x36-theme-contrast":
		showDialog(vw, editorBoard(t, settings.BoardHardAccent))
	case "settings-appearance-120x36-theme-discard":
		editor := editorBoard(t, settings.BoardAccent)
		editor.Key(keymap.Esc, "")
		showDialog(vw, editor)
	case "settings-appearance-120x36-theme-saved":
		state := boardSettings(t)
		state.Appearance().Put(editorBoard(t, settings.BoardAccent).Draft())
		vw.settings = state
		vw.toasts = boardToast(toastSavedTitle+"gofi Dark copy", boardSavedPath)

		return true
	default:
		return false
	}

	vw.settings = boardSettings(t)

	return true
}

// editorBoard returns the theme editor as the boards show it, on a copy of gofi Dark. The cursor is
// moved down to the accent, and enter is pressed to edit it. Then accent is typed over its color.
//
// Parameters:
//   - t: the test.
//   - accent: the color typed.
//
// Returns:
//   - *themeeditordialog.Dialog: the editor.
func editorBoard(t *testing.T, accent string) *themeeditordialog.Dialog {
	t.Helper()

	editor := newBoardEditor(t, "gofi-dark")

	for range settings.BoardAccentRow {
		editor.Key(keymap.Down, "")
	}

	editor.Key(keymap.Enter, "")
	editor.Key(keymap.ClearLine, "")
	editor.Paste(accent)
	require.Equal(t, accent, editor.Draft().Value(theme.Accent))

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
//   - *themeeditordialog.Dialog: the editor.
func newBoardEditor(t *testing.T, id string) *themeeditordialog.Dialog {
	t.Helper()

	from, err := theme.Resolve(settings.Themes(t), id, theme.Dark)
	require.NoError(t, err)

	deps := themeeditordialog.Deps{Keeper: settings.NewThemeKeeper(nil), Run: testRun(t), Paint: func() {}}

	return themeeditordialog.New(deps, from, settings.Themes(t))
}
