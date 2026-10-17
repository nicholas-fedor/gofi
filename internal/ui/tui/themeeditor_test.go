// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
)

// userTheme returns a theme the user saved, a copy of gofi Dark under an ID and a name of its
// own.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *theme.Theme: the theme.
func userTheme(t *testing.T) *theme.Theme {
	t.Helper()

	dark, err := theme.Resolve(boardThemes(t), "gofi-dark", theme.Dark)
	require.NoError(t, err)

	values := make(map[theme.Token]string, len(theme.Tokens()))
	for _, tok := range theme.Tokens() {
		values[tok] = dark.Value(tok)
	}

	th, err := theme.New("dusk", "Dusk", theme.Dark, values)
	require.NoError(t, err)

	return th
}

// TestNewThemeEditor covers the editor of a copy, named after the theme it copies with the token
// list in focus on bg and its color in the hex field, the Terminal theme's copy offering Auto
// too, and the editor of a theme the user saved keeping its ID and name and leaving it out of the
// themes the name must not take.
func TestNewThemeEditor(t *testing.T) {
	t.Parallel()

	editor := newBoardEditor(t, "gofi-dark")
	assert.Equal(t, newThemeTitle, editor.title)
	assert.Equal(t, "gofi Dark copy", editor.name.Text())
	assert.Equal(t, "gofi-dark-copy", editor.draft.ID)
	assert.Equal(t, editorListControl, editor.focus.At)
	assert.Equal(t, theme.Background, editor.token())
	assert.Equal(t, "#0E1416", editor.hex.Text())
	assert.Equal(t, []theme.Appearance{theme.Dark, theme.Light}, editor.modes)
	assert.False(t, editor.changed())

	terminal := newBoardEditor(t, theme.TerminalID)
	assert.Equal(t, []theme.Appearance{theme.Auto, theme.Dark, theme.Light}, terminal.modes)
	assert.Equal(t, "default", terminal.hex.Text())

	own := userTheme(t)
	inPlace := newThemeEditor(&editorSeed{
		keeper: &fakeThemeKeeper{}, run: testRun(t), paint: func() {}, from: own,
		themes: append(boardThemes(t), own), replace: true,
	})
	assert.Equal(t, editThemeTitle, inPlace.title)
	assert.Equal(t, "Dusk", inPlace.name.Text())
	assert.Equal(t, "dusk", inPlace.draft.ID)
	assert.NotContains(t, inPlace.taken, own)
}

// TestThemeEditorList covers the token list: down past the tenth token reaching the eleventh,
// left and right moving between the columns at the same row, the ends keeping the cursor, each
// move showing the token's color in the hex field, and enter focusing the hex field.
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
	assert.Equal(t, editorHexControl, editor.focus.At)
}

// TestThemeEditorFocus covers tab moving through every control in focus order and round to the
// first, shift+tab going back, and enter in a field or on a stepper going back to the list.
func TestThemeEditorFocus(t *testing.T) {
	t.Parallel()

	editor := newBoardEditor(t, "gofi-dark")

	for _, want := range []int{
		editorHexControl, editorRedControl, editorGreenControl, editorBlueControl, editorCancelControl,
		editorSaveControl, editorNameControl, editorModeControl, editorListControl,
	} {
		editor.Key(keymap.NextFocus, "")
		assert.Equal(t, want, editor.focus.At)
	}

	editor.Key(keymap.PrevFocus, "")
	assert.Equal(t, editorModeControl, editor.focus.At)

	editor.Key(keymap.Enter, "")
	assert.Equal(t, editorListControl, editor.focus.At)

	for _, control := range []int{editorNameControl, editorHexControl, editorRedControl} {
		editor.focusOn(control)
		editor.Key(keymap.Enter, "")
		assert.Equal(t, editorListControl, editor.focus.At, "enter goes back to the list from %d", control)
	}
}

// TestThemeEditorHex covers the hex field: a color typed in either case taking the token at once
// in upper case and painting the screen, text that is no color leaving the token as it was and
// dropped once the field loses focus, an ANSI name and default taken as theme files take them,
// and every change counted.
func TestThemeEditorHex(t *testing.T) {
	t.Parallel()

	paints := 0
	editor := newBoardEditor(t, "gofi-dark")
	editor.paint = func() { paints++ }

	editor.moveCursor(boardAccentRow)
	editor.Key(keymap.Enter, "")
	editor.Key(keymap.ClearLine, "")

	for _, char := range "#7bd88" {
		editor.Key(string(char), string(char))
	}

	assert.Equal(t, "#61E0EE", editor.values[theme.Accent], "a partial color changes nothing")
	assert.Zero(t, paints)

	editor.Key("f", "f")
	assert.Equal(t, "#7BD88F", editor.values[theme.Accent])
	assert.Equal(t, "#7bd88f", editor.hex.Text(), "the field keeps what was typed")
	assert.Equal(t, 1, paints)
	assert.Equal(t, 1, editor.changes())

	editor.Key("x", "x")
	editor.Key(keymap.NextFocus, "")
	assert.Equal(t, "#7BD88F", editor.hex.Text(), "leaving the field drops what is no color")

	editor.focusOn(editorHexControl)
	editor.Key(keymap.ClearLine, "")
	editor.Paste("bright-black")
	assert.Equal(t, "bright-black", editor.values[theme.Accent])

	editor.Key(keymap.ClearLine, "")
	editor.Paste("default")
	assert.Equal(t, "default", editor.values[theme.Accent])
	assert.Nil(t, editor.draft.Color(theme.Accent))
}

// TestThemeEditorSteppers covers left and right on a stepper nudging its channel by one, within
// 0 to 255, showing the new color in the hex field, and a color the terminal sets having no
// channels to nudge.
func TestThemeEditorSteppers(t *testing.T) {
	t.Parallel()

	editor := newBoardEditor(t, "gofi-dark")
	editor.moveCursor(boardAccentRow)
	editor.focusOn(editorRedControl)

	editor.Key(keymap.Right, "")
	assert.Equal(t, "#62E0EE", editor.values[theme.Accent])
	assert.Equal(t, "#62E0EE", editor.hex.Text())

	editor.focusOn(editorGreenControl)

	for range 40 {
		editor.Key("l", "l")
	}

	assert.Equal(t, "#62FFEE", editor.values[theme.Accent], "a channel stops at 255")

	editor.focusOn(editorBlueControl)
	editor.Key("h", "h")
	assert.Equal(t, "#62FFED", editor.values[theme.Accent])

	terminal := newBoardEditor(t, theme.TerminalID)
	terminal.focusOn(editorRedControl)
	terminal.Key(keymap.Right, "")
	assert.Equal(t, "default", terminal.values[theme.Background])
}

// TestThemeEditorAppearance covers left and right on the appearance choice choosing the one
// beside, within the choice, and the change counting as a change.
func TestThemeEditorAppearance(t *testing.T) {
	t.Parallel()

	editor := newBoardEditor(t, "gofi-dark")
	editor.focusOn(editorModeControl)

	editor.Key(keymap.Left, "")
	assert.Equal(t, theme.Dark, editor.appearance)

	editor.Key(keymap.Right, "")
	assert.Equal(t, theme.Light, editor.draft.Appearance)
	assert.True(t, editor.changed())

	editor.Key("l", "l")
	assert.Equal(t, theme.Light, editor.appearance)

	editor.Key("h", "h")
	assert.Equal(t, theme.Dark, editor.appearance)
	assert.False(t, editor.changed())
}
