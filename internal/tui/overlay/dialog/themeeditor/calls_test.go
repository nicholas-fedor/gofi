// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package themeeditor

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme/keeper"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
)

// TestThemeEditorSaveRefused covers a name left empty and a name another theme has refused in the
// status line, with nothing saved.
func TestThemeEditorSaveRefused(t *testing.T) {
	t.Parallel()

	keeper := settings.NewThemeFiles(nil)
	editor := newBoardEditor(t, "gofi-dark")
	editor.deps.Keeper = keeper

	editor.focusOn(nameControl)
	editor.Key(keymap.ClearLine, "")
	assert.Nil(t, editor.save())
	assert.Equal(t, form.Status{Text: "Enter the name", Tone: form.ToneFailed}, editor.status)

	editor.Paste("Nord")
	assert.Nil(t, editor.save())
	assert.Equal(t, form.Status{Text: status.NameTakenCopy, Tone: form.ToneFailed}, editor.status)

	editor.Key(keymap.ClearLine, "")
	editor.Paste("Catppuccin")
	cmd, _ := editor.Key(keymap.Save, "")
	assert.Nil(t, cmd)
	assert.Equal(t, status.NameTakenCopy, editor.status.Text, "a family's name is taken")
	assert.Empty(t, keeper.Created)

	editor.busy = true
	editor.Key(keymap.ClearLine, "")
	editor.Paste("Dusk")
	assert.Nil(t, editor.save(), "a save in flight starts no other")
}

// TestThemeEditorSave covers a new theme saved in a new file and a theme the user saved going over
// its own file. Each delivers the theme saved, its file, and the save's number.
func TestThemeEditorSave(t *testing.T) {
	t.Parallel()

	keeper := settings.NewThemeFiles(nil)
	keeper.SavePath = "/themes/gofi-dark-copy.toml"

	editor := newBoardEditor(t, "gofi-dark")
	editor.deps.Keeper = keeper

	save := editor.save()
	require.NotNil(t, save)
	assert.True(t, editor.busy)

	msg, ok := save().(ask.ThemeSavedMsg)
	require.True(t, ok)
	assert.Equal(t, ask.ThemeSavedMsg{Err: nil, Owner: editor, Saved: editor.draft, Path: keeper.SavePath, Gen: 1}, msg)
	assert.Equal(t, []*theme.Theme{editor.draft}, keeper.Created)

	own := settings.UserTheme(t)
	deps := boardDeps(t)
	deps.Keeper = keeper

	replaced := newEdit(deps, own, append(settings.BuiltinThemes(t), own))
	replaced.save()()
	assert.Equal(t, []*theme.Theme{replaced.draft}, keeper.Replaced)
	assert.Len(t, keeper.Created, 1)
}

// TestSavedStatus covers a file another theme took saying the name is taken, and any other failure
// leaving the status line to the contrast check.
func TestSavedStatus(t *testing.T) {
	t.Parallel()

	assert.Equal(t, form.Status{Text: status.NameTakenCopy, Tone: form.ToneFailed}, savedStatus(keeper.ErrThemeTaken))
	assert.Equal(t, form.Status{Text: "", Tone: form.ToneNone}, savedStatus(errors.New("disk full")))
}

// TestSavedMsgCall covers a save returning the editor that asked and the save's number.
func TestSavedMsgCall(t *testing.T) {
	t.Parallel()

	editor := newBoardEditor(t, "gofi-dark")

	owner, gen := ask.ThemeSavedMsg{Err: nil, Owner: editor, Saved: nil, Path: "", Gen: 3}.Call()
	assert.Same(t, editor, owner)
	assert.Equal(t, uint64(3), gen)
}
