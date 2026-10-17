// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
)

// TestThemeEditorContrast covers the status lines of the contrast check: readable, hard to read
// with the pair below the policy and the × on the token drawn in it, and a refused save showing
// in place of the check until the next edit.
func TestThemeEditorContrast(t *testing.T) {
	t.Parallel()

	status, pairs := editorBoard(t, boardAccent).contrastStatus()
	assert.Equal(t, flowStatus{text: readableCopy, tone: toneDone}, status)
	assert.Empty(t, pairs)

	hard := editorBoard(t, boardHardAccent)
	status, pairs = hard.contrastStatus()
	assert.Equal(t, flowStatus{text: "Hard to read · 2 pairs below the contrast policy", tone: toneFailed}, status)
	assert.Equal(t, "accent on bg 1.8 < 4.5:1 · accent-fg on accent 1.8 < 4.5:1", pairs)
	assert.True(t, hard.failing(theme.Accent))
	assert.True(t, hard.failing(theme.AccentFg), "the buttons' text on the accent falls short too")
	assert.False(t, hard.failing(theme.Background), "the token drawn on keeps no mark")

	hard.status = flowStatus{text: nameTakenCopy, tone: toneFailed}
	status, pairs = hard.contrastStatus()
	assert.Equal(t, nameTakenCopy, status.text)
	assert.Empty(t, pairs)

	hard.focusOn(editorNameControl)
	hard.key("a", "a")
	status, _ = hard.contrastStatus()
	assert.Equal(t, toneFailed, status.tone)
	assert.NotEqual(t, nameTakenCopy, status.text, "an edit clears the refusal")
}

// TestThemeEditorSaved covers a new theme saved: the editor closes, the theme joins the model's
// themes and the Settings view's list with the cursor on it, in use and kept, the screen paints
// in it, and an info toast names the file.
func TestThemeEditorSaved(t *testing.T) {
	t.Parallel()

	keeper := &fakeThemeKeeper{savePath: "/nowhere/themes/gofi-dark-copy.toml"}
	rig := editorRig(t, keeper)
	rig.send(t, keyRune('n'))

	editor := openedEditor(t, rig)
	save := editor.save()
	require.NotNil(t, save)
	send(rig.model, save())

	require.Len(t, keeper.created, 1)
	saved := keeper.created[0]
	assert.Nil(t, rig.model.view.dialog)
	assert.Contains(t, rig.model.opts.Themes, saved)
	assert.Same(t, saved, rig.model.palette.theme)

	settings := rig.model.view.settings
	assert.Same(t, saved, settings.choices[settings.list.cursor].theme)
	assert.Equal(t, saved.ID, settings.kept.name)

	shown := rig.model.view.toasts.shown
	require.Len(t, shown, 1)
	assert.Equal(t, toastInfo, shown[0].kind)
	assert.Equal(t, "Saved theme gofi Dark copy", shown[0].title)
	assert.Equal(t, keeper.savePath, shown[0].body)
}

// TestThemeEditorReplaced covers a theme the user saved, changed and saved again: it goes over
// its own file and takes its old place in the model's themes and the Settings view's list.
func TestThemeEditorReplaced(t *testing.T) {
	t.Parallel()

	keeper := &fakeThemeKeeper{savePath: "/nowhere/themes/dusk.toml"}
	rig := editorRig(t, keeper)
	settings := rig.model.view.settings
	settings.list.cursor = len(settings.choices) - 1
	count := len(rig.model.opts.Themes)

	rig.send(t, keyRune('e'))

	editor := openedEditor(t, rig)
	editor.focusOn(editorHexControl)
	editor.key(clearKey, "")
	editor.paste("#000000")
	send(rig.model, editor.save()())

	require.Len(t, keeper.replaced, 1)
	assert.Empty(t, keeper.created)
	assert.Len(t, rig.model.opts.Themes, count)
	assert.Same(t, keeper.replaced[0], rig.model.opts.Themes[count-1])
	assert.Same(t, keeper.replaced[0], settings.choices[len(settings.choices)-1].theme)
	assert.Equal(t, "#000000", rig.model.opts.Themes[count-1].Value(theme.Background))
}

// TestThemeEditorSaveFails covers a failed save keeping the editor open with its edits, logged
// and reported in an error toast that points at the log, and a theme saved while the Settings
// view is closed painting the screen.
func TestThemeEditorSaveFails(t *testing.T) {
	t.Parallel()

	keeper := &fakeThemeKeeper{saveErr: errDiskFull}
	rig := editorRig(t, keeper)
	rig.send(t, keyRune('n'))

	editor := openedEditor(t, rig)
	send(rig.model, editor.save()())

	assert.Same(t, editor, rig.model.view.dialog)
	assert.Contains(t, rig.log.String(), "could not save the theme")

	shown := rig.model.view.toasts.shown
	require.Len(t, shown, 1)
	assert.Equal(t, toastError, shown[0].kind)
	assert.Equal(t, toastSaveFailedTitle, shown[0].title)
	assert.Equal(t, toastLogBody, shown[0].body)

	closed := newFlowRig(t, false)
	closed.model.landThemeSaved(&themeSavedMsg{
		err: nil, owner: nil, saved: userTheme(t), path: "/nowhere/dusk.toml", gen: 0,
	})
	assert.Equal(t, "dusk", closed.model.opts.Theme)

	taken := newFlowRig(t, false)
	assert.Nil(t, taken.model.landThemeSaved(&themeSavedMsg{
		err: theme.ErrThemeTaken, owner: nil, saved: nil, path: "", gen: 0,
	}))
	assert.Empty(t, taken.model.view.toasts.shown, "the editor says the name is taken")
}

// TestThemeEditorSaveRefused covers a name left empty and a name another theme has refused in
// the status line, with nothing saved.
func TestThemeEditorSaveRefused(t *testing.T) {
	t.Parallel()

	keeper := &fakeThemeKeeper{}
	editor := newBoardEditor(t, "gofi-dark")
	editor.keeper = keeper

	editor.focusOn(editorNameControl)
	editor.key(clearKey, "")
	assert.Nil(t, editor.save())
	assert.Equal(t, flowStatus{text: "Enter the name", tone: toneFailed}, editor.status)

	editor.paste("Nord")
	assert.Nil(t, editor.save())
	assert.Equal(t, flowStatus{text: nameTakenCopy, tone: toneFailed}, editor.status)

	editor.key(clearKey, "")
	editor.paste("Catppuccin")
	cmd, _ := editor.key(editorSaveKey, "")
	assert.Nil(t, cmd)
	assert.Equal(t, nameTakenCopy, editor.status.text, "a family's name is taken")
	assert.Empty(t, keeper.created)

	editor.busy = true
	editor.key(clearKey, "")
	editor.paste("Dusk")
	assert.Nil(t, editor.save(), "a save in flight starts no other")
}
