// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package themeeditor

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme/keeper"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
)

// newBoardEditor returns the editor of a copy of one of the built-in themes, which saves with a
// fake keeper and paints nothing.
//
// Parameters:
//   - t: the test.
//   - id: the theme's ID.
//
// Returns:
//   - *editor: the editor.
func newBoardEditor(t *testing.T, id string) *editor {
	t.Helper()

	from, err := theme.Resolve(settings.BuiltinThemes(t), id, theme.Dark)
	require.NoError(t, err)

	return newCopy(boardDeps(t), from, settings.BuiltinThemes(t))
}

// boardDeps returns what the boards' editors call at once, which is a fake keeper and a paint that
// does nothing.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - editorDeps: the dependencies.
func boardDeps(t *testing.T) editorDeps {
	t.Helper()

	return editorDeps{Keeper: settings.NewThemeFiles(nil), Run: designtest.Run(t), Paint: func() {}}
}

// editorBoard returns the theme editor as the boards show it. It is a copy of gofi Dark with the
// cursor moved down to the accent. Enter is pressed to edit it, and accent is typed over its
// color.
//
// Parameters:
//   - t: the test.
//   - accent: the color to type over the accent.
//
// Returns:
//   - *editor: the editor.
func editorBoard(t *testing.T, accent string) *editor {
	t.Helper()

	editor := newBoardEditor(t, "gofi-dark")

	for range settings.BoardAccentRow {
		editor.Key(keymap.Down, "")
	}

	editor.Key(keymap.Enter, "")
	editor.Key(keymap.ClearLine, "")
	editor.Paste(accent)
	require.Equal(t, accent, editor.values[theme.Accent])

	return editor
}

// TestNew covers the editors New and NewEdit return:
//   - the editor of a copy is named after the theme it copies, with the token list in focus on "bg"
//     and its color in the hex field.
//   - the Terminal theme's copy offers Auto too.
//   - the editor of a theme the user saved keeps its ID and name. It leaves the theme out of the
//     themes the name must not take.
func TestNew(t *testing.T) {
	t.Parallel()

	editor := newBoardEditor(t, "gofi-dark")
	assert.Equal(t, newThemeTitle, editor.title)
	assert.Equal(t, "gofi Dark copy", editor.name.Text())
	assert.Equal(t, "gofi-dark-copy", editor.draft.ID)
	assert.Equal(t, listControl, editor.focus.At)
	assert.Equal(t, theme.Background, editor.token())
	assert.Equal(t, "#0E1416", editor.hex.Text())
	assert.Equal(t, []theme.Appearance{theme.Dark, theme.Light}, editor.modes)
	assert.False(t, editor.Changed())

	terminal := newBoardEditor(t, theme.Terminal().ID)
	assert.Equal(t, []theme.Appearance{theme.Auto, theme.Dark, theme.Light}, terminal.modes)
	assert.Equal(t, "default", terminal.hex.Text())

	own := settings.UserTheme(t)
	inPlace := newEdit(boardDeps(t), own, append(settings.BuiltinThemes(t), own))
	assert.Equal(t, editThemeTitle, inPlace.title)
	assert.Equal(t, "Dusk", inPlace.name.Text())
	assert.Equal(t, "dusk", inPlace.draft.ID)
	assert.NotContains(t, inPlace.taken, own)
}

// TestThemeEditorLand covers the outcome of a save:
//   - the saved theme closes the editor.
//   - a name taken meanwhile says so.
//   - another failure keeps the editor open with its edits.
//   - a stale outcome is dropped.
//   - a message of another dialog is left alone.
func TestThemeEditorLand(t *testing.T) {
	t.Parallel()

	editor := editorBoard(t, settings.BoardAccent)
	editor.busy, editor.gen = true, 2

	_, closed, ok := editor.Land(ask.ThemeSavedMsg{Err: nil, Owner: editor, Saved: editor.draft, Path: "", Gen: 1})
	assert.True(t, ok, "a stale outcome is the editor's, and dropped")
	assert.False(t, closed)
	assert.True(t, editor.busy)

	_, closed, ok = editor.Land(ask.ThemeSavedMsg{Err: keeper.ErrThemeTaken, Owner: editor, Saved: nil, Path: "", Gen: 2})
	assert.True(t, ok)
	assert.False(t, closed)
	assert.False(t, editor.busy)
	assert.Equal(t, status.NameTakenCopy, editor.status.Text)

	_, closed, _ = editor.Land(ask.ThemeSavedMsg{Err: errors.New("disk full"), Owner: editor, Saved: nil, Path: "", Gen: 2})
	assert.False(t, closed, "a failure keeps the edits")
	assert.Equal(t, form.ToneNone, editor.status.Tone, "the toast says why")

	_, closed, _ = editor.Land(ask.ThemeSavedMsg{Err: nil, Owner: editor, Saved: editor.draft, Path: "", Gen: 2})
	assert.True(t, closed)

	_, _, ok = editor.Land(ask.ThemeKeptMsg{Err: nil, Owner: nil, Kept: nil, Gen: 0})
	assert.False(t, ok)
}

// TestThemeEditorRelease covers closing the editor repainting the screen.
func TestThemeEditorRelease(t *testing.T) {
	t.Parallel()

	paints := 0
	editor := newBoardEditor(t, "gofi-dark")
	editor.deps.Paint = func() { paints++ }

	editor.Release()
	assert.Equal(t, 1, paints)
}
