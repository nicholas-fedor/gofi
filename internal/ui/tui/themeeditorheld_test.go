// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	stationdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/station"
	themeimportdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/themeimport"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/toast"
)

// heldEditor returns the editor rig's theme editor with the board's accent typed in, hidden by a
// window shrunk to 80x24.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *flowRig: the rig.
//   - *themeEditor: the editor.
func heldEditor(t *testing.T) (*flowRig, *themeEditor) {
	t.Helper()

	rig := editorRig(t, &fakeThemeKeeper{})
	rig.send(t, keyRune('n'))

	editor := openedEditor(t, rig)
	editor.moveCursor(boardAccentRow)
	editor.focusOn(editorHexControl)
	editor.Key(keymap.ClearLine, "")
	editor.Paste(boardAccent)
	require.True(t, editor.changed())

	send(rig.model, tea.WindowSizeMsg{Width: 80, Height: 24})
	require.True(t, rig.model.editorHeld())

	return rig, editor
}

// TestEditorHeldRefusesFlows covers a flow dialog asked for while a hidden theme editor holds
// unsaved edits: the dialog does not open, the editor keeps its place and its edits, a warning
// toast says why, and the editor shows again with its edits once the window grows back.
func TestEditorHeldRefusesFlows(t *testing.T) {
	t.Parallel()

	rig, editor := heldEditor(t)

	assert.NotNil(t, send(rig.model, importThemeMsg{}), "the toast's timer starts")

	assert.Same(t, editor, rig.model.view.dialog, "the Import theme dialog does not open")
	assert.False(t, rig.model.view.refused, "the refusal's toast went up")

	shown := rig.model.view.toasts.Shown()
	require.Len(t, shown, 1)
	assert.Equal(t, toast.Warning, shown[0].Kind)
	assert.Equal(t, editorHeldTitle, shown[0].Title)
	assert.Equal(t, editorHeldBody, shown[0].Body)

	assert.False(t, rig.model.openDialog(stationdialog.New(stationdialog.Deps{
		Adder: designtest.NewStations(), Editor: nil, Remover: nil, Run: testRun(t),
	})))
	assert.Nil(t, rig.model.withSecrets(serverFlow{form: nil, key: "", kind: flowNavidrome}),
		"the secrets store is not asked for a flow that cannot open")
	assert.Same(t, editor, rig.model.view.dialog)

	send(rig.model, tea.WindowSizeMsg{Width: 120, Height: 36})
	assert.Contains(t, rig.model.frame().Plain(), "╭─ New theme ─")
	assert.Equal(t, boardAccent, editor.values[theme.Accent], "the edits are kept")
}

// TestEditorHeldWithoutEdits covers the flows a hidden theme editor lets open: one without
// edits, which the flow dialog replaces, and one that shows in the full layout.
func TestEditorHeldWithoutEdits(t *testing.T) {
	t.Parallel()

	rig := editorRig(t, &fakeThemeKeeper{})
	rig.send(t, keyRune('n'))
	openedEditor(t, rig)

	assert.False(t, rig.model.editorHeld(), "the editor shows")

	send(rig.model, tea.WindowSizeMsg{Width: 80, Height: 24})
	assert.False(t, rig.model.editorHeld(), "the editor holds no edits")

	send(rig.model, importThemeMsg{})

	_, ok := rig.model.view.dialog.(*themeimportdialog.Dialog)
	assert.True(t, ok, "the Import theme dialog takes the editor's place")
	assert.Nil(t, rig.model.refusedToast())
}
