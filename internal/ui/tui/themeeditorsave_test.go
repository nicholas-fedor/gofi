// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	confirmdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/confirm"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/status"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/toast"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// TestThemeEditorContrast covers the status lines of the contrast check: readable, hard to read
// with the pair below the policy and the × on the token drawn in it, and a refused save showing
// in place of the check until the next edit.
func TestThemeEditorContrast(t *testing.T) {
	t.Parallel()

	line, pairs := editorBoard(t, boardAccent).contrastStatus()
	assert.Equal(t, form.Status{Text: status.ReadableCopy, Tone: form.ToneDone}, line)
	assert.Empty(t, pairs)

	hard := editorBoard(t, boardHardAccent)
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

	hard.focusOn(editorNameControl)
	hard.Key("a", "a")
	line, _ = hard.contrastStatus()
	assert.Equal(t, form.ToneFailed, line.Tone)
	assert.NotEqual(t, status.NameTakenCopy, line.Text, "an edit clears the refusal")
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
	assert.Same(t, saved, rig.model.palette.Theme)

	settings := rig.model.view.settings
	assert.Same(t, saved, settings.choices[settings.list.Cursor].theme)
	assert.Equal(t, saved.ID, settings.kept.name)

	shown := rig.model.view.toasts.Shown()
	require.Len(t, shown, 1)
	assert.Equal(t, toast.Info, shown[0].Kind)
	assert.Equal(t, "Saved theme gofi Dark copy", shown[0].Title)
	assert.Equal(t, keeper.savePath, shown[0].Body)
}

// TestThemeEditorReplaced covers a theme the user saved, changed and saved again: it goes over
// its own file and takes its old place in the model's themes and the Settings view's list.
func TestThemeEditorReplaced(t *testing.T) {
	t.Parallel()

	keeper := &fakeThemeKeeper{savePath: "/nowhere/themes/dusk.toml"}
	rig := editorRig(t, keeper)
	settings := rig.model.view.settings
	settings.list.Cursor = len(settings.choices) - 1
	count := len(rig.model.opts.Themes)

	rig.send(t, keyRune('e'))

	editor := openedEditor(t, rig)
	editor.focusOn(editorHexControl)
	editor.Key(keymap.ClearLine, "")
	editor.Paste("#000000")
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

	shown := rig.model.view.toasts.Shown()
	require.Len(t, shown, 1)
	assert.Equal(t, toast.Error, shown[0].Kind)
	assert.Equal(t, toastSaveFailedTitle, shown[0].Title)
	assert.Equal(t, toast.LogBody, shown[0].Body)

	closed := newFlowRig(t, false)
	closed.model.landThemeSaved(&themeSavedMsg{
		err: nil, owner: nil, saved: userTheme(t), path: "/nowhere/dusk.toml", gen: 0,
	})
	assert.Equal(t, "dusk", closed.model.opts.Theme)

	taken := newFlowRig(t, false)
	assert.Nil(t, taken.model.landThemeSaved(&themeSavedMsg{
		err: theme.ErrThemeTaken, owner: nil, saved: nil, path: "", gen: 0,
	}))
	assert.Empty(t, taken.model.view.toasts.Shown(), "the editor says the name is taken")
}

// TestThemeEditorSaveRefused covers a name left empty and a name another theme has refused in
// the status line, with nothing saved.
func TestThemeEditorSaveRefused(t *testing.T) {
	t.Parallel()

	keeper := &fakeThemeKeeper{}
	editor := newBoardEditor(t, "gofi-dark")
	editor.keeper = keeper

	editor.focusOn(editorNameControl)
	editor.Key(keymap.ClearLine, "")
	assert.Nil(t, editor.save())
	assert.Equal(t, form.Status{Text: "Enter the name", Tone: form.ToneFailed}, editor.status)

	editor.Paste("Nord")
	assert.Nil(t, editor.save())
	assert.Equal(t, form.Status{Text: status.NameTakenCopy, Tone: form.ToneFailed}, editor.status)

	editor.Key(keymap.ClearLine, "")
	editor.Paste("Catppuccin")
	cmd, _ := editor.Key(editorSaveKey, "")
	assert.Nil(t, cmd)
	assert.Equal(t, status.NameTakenCopy, editor.status.Text, "a family's name is taken")
	assert.Empty(t, keeper.created)

	editor.busy = true
	editor.Key(keymap.ClearLine, "")
	editor.Paste("Dusk")
	assert.Nil(t, editor.save(), "a save in flight starts no other")
}

// TestThemeEditorCancel covers esc closing an editor with no changes at once, and asking first
// with Discard changes once a color changed: its line names the theme and the colors changed,
// its focus starts on Discard, n and esc go back to the editor with the edits, and y, enter on
// Discard or a click on it close the editor.
func TestThemeEditorCancel(t *testing.T) {
	t.Parallel()

	_, closed := newBoardEditor(t, "gofi-dark").Key(keymap.Esc, "")
	assert.True(t, closed, "nothing changed, so esc closes at once")

	for _, back := range []string{keymap.Cancel, keymap.Esc} {
		editor := editorBoard(t, boardAccent)

		_, closed = editor.Key(keymap.Esc, "")
		assert.False(t, closed)
		require.NotNil(t, editor.confirm)
		assert.Equal(t, discardTitle, editor.confirm.Title())
		assert.Equal(t, "gofi Dark copy · 1 colour changed", editor.confirm.Lines()[0].Text) //nolint:misspell // The board spells it so.
		assert.Equal(t, confirmdialog.ActionControl, editor.confirm.Focus(), "the focus starts on Discard")

		_, closed = editor.Key(back, "")
		assert.False(t, closed, "%s goes back", back)
		assert.Nil(t, editor.confirm)
		assert.Equal(t, boardAccent, editor.values[theme.Accent], "going back keeps the edits")
	}

	for name, discard := range map[string]func(*themeEditor) bool{
		"y": func(editor *themeEditor) bool {
			_, shut := editor.Key(keymap.Confirm, "y")

			return shut
		},
		"enter": func(editor *themeEditor) bool {
			_, shut := editor.Key(keymap.Enter, "")

			return shut
		},
		"click": func(editor *themeEditor) bool {
			_, shut := editor.Click(confirmdialog.ActionControl)

			return shut
		},
	} {
		editor := editorBoard(t, boardAccent)
		editor.Key(keymap.Esc, "")
		assert.True(t, discard(editor), "%s discards", name)
	}

	editor := editorBoard(t, boardAccent)
	_, closed = editor.Click(confirmdialog.ActionControl)
	assert.False(t, closed, "a click on the confirm's place does nothing while it is closed")
}
