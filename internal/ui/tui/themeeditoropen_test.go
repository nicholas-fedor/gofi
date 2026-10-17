// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/toast"
)

// editorRig returns a model in the full layout with the Settings view open on gofi Dark, which
// keeps themes with keeper. A theme the user saved, Dusk, follows the built-in themes.
//
// Parameters:
//   - t: the test.
//   - keeper: keeps the themes.
//
// Returns:
//   - *flowRig: the rig.
func editorRig(t *testing.T, keeper *fakeThemeKeeper) *flowRig {
	t.Helper()

	rig := newFlowRig(t, false)
	rig.model.opts.ThemeFiles = keeper
	rig.model.opts.Themes = append(rig.model.opts.Themes, userTheme(t))
	rig.send(t, keyRune(','))
	require.NotNil(t, rig.model.view.settings)

	return rig
}

// openedEditor returns the theme editor open over the rig's model.
//
// Parameters:
//   - t: the test.
//   - rig: the rig.
//
// Returns:
//   - *themeEditor: the editor.
func openedEditor(t *testing.T, rig *flowRig) *themeEditor {
	t.Helper()

	editor, ok := rig.model.view.dialog.(*themeEditor)
	require.True(t, ok, "the theme editor is open")

	return editor
}

// TestThemeEditorOpens covers n and New theme… opening the editor on a copy of the theme under
// the cursor, which paints the screen, takes the keys the player binds and puts the screen
// back as esc closes it, e on a built-in theme opening a copy too, e on a theme the user saved
// opening Edit theme on it, and a model with nothing to keep themes with opening nothing.
func TestThemeEditorOpens(t *testing.T) {
	t.Parallel()

	rig := editorRig(t, &fakeThemeKeeper{})
	before := rig.model.palette.Theme

	rig.send(t, keyRune('n'))

	editor := openedEditor(t, rig)
	assert.Equal(t, newThemeTitle, editor.title)
	assert.Equal(t, "gofi Dark copy", editor.name.Text())
	assert.Same(t, editor.draft, rig.model.palette.Theme, "the screen paints in the draft")

	rig.send(t, keyRune(' '))
	rig.send(t, keyRune('1'))
	assert.Same(t, editor, rig.model.view.dialog, "the player and the views get no key")

	rig.send(t, tea.KeyPressMsg{Code: tea.KeyEscape})
	assert.Nil(t, rig.model.view.dialog)
	assert.Same(t, before, rig.model.palette.Theme, "the screen paints as before")

	assert.Nil(t, themeNewZone{}.click(rig.model))
	assert.Equal(t, newThemeTitle, openedEditor(t, rig).title)
	rig.model.closeDialog()

	rig.send(t, keyRune('e'))
	assert.Equal(t, newThemeTitle, openedEditor(t, rig).title, "a built-in theme opens a copy")
	rig.model.closeDialog()

	settings := rig.model.view.settings
	settings.list.Cursor = len(settings.choices) - 1
	rig.send(t, keyRune('e'))
	assert.Equal(t, editThemeTitle, openedEditor(t, rig).title)
	assert.Equal(t, "Dusk", openedEditor(t, rig).name.Text())
	rig.model.closeDialog()

	rig.model.opts.ThemeFiles = nil
	assert.Nil(t, rig.model.openNewTheme())
	assert.Nil(t, rig.model.view.dialog)
}

// TestThemeEditorRefused covers a window smaller than the full layout opening no editor, with a
// warning toast that says how large a window the editor needs and how large this one is.
func TestThemeEditorRefused(t *testing.T) {
	t.Parallel()

	rig := editorRig(t, &fakeThemeKeeper{})
	send(rig.model, tea.WindowSizeMsg{Width: 80, Height: 24})
	require.NotNil(t, rig.model.view.settings)

	assert.NotNil(t, rig.model.openNewTheme())
	assert.Nil(t, rig.model.view.dialog)

	shown := rig.model.view.toasts.Shown()
	require.Len(t, shown, 1)
	assert.Equal(t, toast.Warning, shown[0].Kind)
	assert.Equal(t, "Theme editor needs 120×28", shown[0].Title)
	assert.Equal(t, "This window is 80×24", shown[0].Body)
}

// TestThemeEditorShrinks covers a window shrunk below the full layout keeping the editor and
// its edits while it neither draws it nor hands it keys, and the window grown back showing it
// again.
func TestThemeEditorShrinks(t *testing.T) {
	t.Parallel()

	rig := editorRig(t, &fakeThemeKeeper{})
	rig.send(t, keyRune('n'))

	editor := openedEditor(t, rig)
	editor.moveCursor(boardAccentRow)
	editor.focusOn(editorHexControl)
	editor.Key(keymap.ClearLine, "")
	editor.Paste(boardAccent)

	send(rig.model, tea.WindowSizeMsg{Width: 80, Height: 24})
	assert.Same(t, editor, rig.model.view.dialog)
	assert.NotContains(t, rig.model.frame().Plain(), "╭─ New theme ─")
	assert.False(t, rig.model.view.flowHolds(80, 24))

	send(rig.model, keyRune('x'))
	assert.Equal(t, boardAccent, editor.hex.Text(), "the hidden editor takes no key")

	send(rig.model, tea.WindowSizeMsg{Width: 120, Height: 36})
	assert.Contains(t, rig.model.frame().Plain(), "╭─ New theme ─")

	send(rig.model, keyRune('x'))
	assert.Equal(t, boardAccent+"x", editor.hex.Text())
	assert.Equal(t, boardAccent, editor.values[theme.Accent], "the edits are kept")
}
