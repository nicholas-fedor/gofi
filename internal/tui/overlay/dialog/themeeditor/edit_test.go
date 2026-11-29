// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package themeeditor

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
)

// TestThemeEditorHex covers the hex field:
//   - a color typed in either case takes the token at once in upper case and paints the screen.
//   - text that is no color leaves the token as it was, and is dropped once the field loses
//     focus.
//   - an ANSI name and default are taken as theme files take them.
//   - every change is counted.
func TestThemeEditorHex(t *testing.T) {
	t.Parallel()

	paints := 0
	editor := newBoardEditor(t, "gofi-dark")
	editor.deps.Paint = func() { paints++ }

	editor.moveCursor(settings.BoardAccentRow)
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

	editor.focusOn(hexControl)
	editor.Key(keymap.ClearLine, "")
	editor.Paste("bright-black")
	assert.Equal(t, "bright-black", editor.values[theme.Accent])

	editor.Key(keymap.ClearLine, "")
	editor.Paste("default")
	assert.Equal(t, "default", editor.values[theme.Accent])
	assert.Nil(t, editor.draft.Color(theme.Accent))
}

// TestThemeEditorSteppers covers left and right on a stepper nudging its channel by one, within
// 0 to 255. The hex field shows the new color. A color the terminal sets has no channels to
// nudge.
func TestThemeEditorSteppers(t *testing.T) {
	t.Parallel()

	editor := newBoardEditor(t, "gofi-dark")
	editor.moveCursor(settings.BoardAccentRow)
	editor.focusOn(redControl)

	editor.Key(keymap.Right, "")
	assert.Equal(t, "#62E0EE", editor.values[theme.Accent])
	assert.Equal(t, "#62E0EE", editor.hex.Text())

	editor.focusOn(greenControl)

	for range 40 {
		editor.Key("l", "l")
	}

	assert.Equal(t, "#62FFEE", editor.values[theme.Accent], "a channel stops at 255")

	editor.focusOn(blueControl)
	editor.Key("h", "h")
	assert.Equal(t, "#62FFED", editor.values[theme.Accent])

	terminal := newBoardEditor(t, theme.Terminal().ID)
	terminal.focusOn(redControl)
	terminal.Key(keymap.Right, "")
	assert.Equal(t, "default", terminal.values[theme.Background])
}

// TestThemeEditorAppearance covers left and right on the appearance choice choosing the one
// beside, within the choice. The change counts as a change.
func TestThemeEditorAppearance(t *testing.T) {
	t.Parallel()

	editor := newBoardEditor(t, "gofi-dark")
	editor.focusOn(modeControl)

	editor.Key(keymap.Left, "")
	assert.Equal(t, theme.Dark, editor.appearance)

	editor.Key(keymap.Right, "")
	assert.Equal(t, theme.Light, editor.draft.Appearance)
	assert.True(t, editor.Changed())

	editor.Key("l", "l")
	assert.Equal(t, theme.Light, editor.appearance)

	editor.Key("h", "h")
	assert.Equal(t, theme.Dark, editor.appearance)
	assert.False(t, editor.Changed())
}

// TestThemeEditorContrast covers the status lines of the contrast check:
//   - readable.
//   - hard to read, with the pair below the policy and the × on the token drawn in it.
//   - a refused save showing in place of the check until the next edit.
func TestThemeEditorContrast(t *testing.T) {
	t.Parallel()

	line, pairs := editorBoard(t, settings.BoardAccent).contrastStatus()
	assert.Equal(t, form.Status{Text: status.ReadableCopy, Tone: form.ToneDone}, line)
	assert.Empty(t, pairs)

	hard := editorBoard(t, settings.BoardHardAccent)
	line, pairs = hard.contrastStatus()
	assert.Equal(t, form.Status{Text: "Hard to read · 2 pairs below the contrast policy", Tone: form.ToneFailed}, line)
	assert.Equal(t, "accent on bg 1.8 < 4.5:1 · accent-fg on accent 1.8 < 4.5:1", pairs)
	assert.True(t, hard.failing(theme.Accent))
	assert.True(t, hard.failing(theme.AccentFg), "the buttons' text on the accent falls short too")
	assert.False(t, hard.failing(theme.Background), "the token drawn on keeps no mark")

	hard.status = form.Status{Text: status.NameTakenCopy, Tone: form.ToneFailed}
	line, pairs = hard.contrastStatus()
	assert.Equal(t, status.NameTakenCopy, line.Text)
	assert.Empty(t, pairs)

	hard.focusOn(nameControl)
	hard.Key("a", "a")
	line, _ = hard.contrastStatus()
	assert.Equal(t, form.ToneFailed, line.Tone)
	assert.NotEqual(t, status.NameTakenCopy, line.Text, "an edit clears the refusal")
}
