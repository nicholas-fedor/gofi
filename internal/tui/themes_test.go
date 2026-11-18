// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/designtest/radio"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	accountdialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account"
	stationdialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/station"
	themeeditordialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/themeeditor"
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
	rig.model.opts.ThemeFiles, rig.model.opts.ReadTheme = keeper, keeper.ReadTheme
	rig.model.opts.Themes = append(rig.model.opts.Themes, settings.UserTheme(t))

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
//   - *themeeditordialog.Dialog: the editor.
func openedEditor(t *testing.T, rig *flowRig) *themeeditordialog.Dialog {
	t.Helper()

	editor, ok := rig.model.view.dialog.(*themeeditordialog.Dialog)
	require.True(t, ok, "the theme editor is open")

	return editor
}

// editedEditor returns the editor rig's theme editor of a copy, opened with n. The board's accent
// is typed into the hex field, which has focus.
//
// Parameters:
//   - t: the test.
//   - keeper: keeps the themes.
//
// Returns:
//   - *flowRig: the rig.
//   - *themeeditordialog.Dialog: the editor.
func editedEditor(t *testing.T, keeper *fakeThemeKeeper) (*flowRig, *themeeditordialog.Dialog) {
	t.Helper()

	rig := editorRig(t, keeper)
	rig.send(t, keyRune('n'))

	editor := openedEditor(t, rig)
	editor.Press(themeeditordialog.ListControl, settings.BoardAccentRow)
	editor.Press(themeeditordialog.HexControl, 0)
	editor.Key(keymap.ClearLine, "")
	editor.Paste(settings.BoardAccent)
	require.Equal(t, settings.BoardAccent, editor.Draft().Value(theme.Accent))

	return rig, editor
}

// heldEditor returns the editor rig's theme editor with the board's accent typed in, hidden by a
// window shrunk to 80x24.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *flowRig: the rig.
//   - *themeeditordialog.Dialog: the editor.
func heldEditor(t *testing.T) (*flowRig, *themeeditordialog.Dialog) {
	t.Helper()

	rig, editor := editedEditor(t, &fakeThemeKeeper{})
	require.True(t, editor.Changed())

	send(rig.model, tea.WindowSizeMsg{Width: 80, Height: 24})
	require.True(t, rig.model.editorHeld())

	return rig, editor
}

// editorTitled asserts that the screen shows the theme editor under a title.
//
// Parameters:
//   - t: the test.
//   - rig: the rig.
//   - title: New theme or Edit theme.
func editorTitled(t *testing.T, rig *flowRig, title string) {
	t.Helper()

	assert.Contains(t, rig.model.frame().Plain(), "╭─ "+title+" ─")
}

// TestEditorHeldRefusesFlows covers a flow dialog asked for while a hidden theme editor holds
// unsaved edits. The dialog does not open, and the editor keeps its place and its edits. A warning
// toast says why. The editor shows again with its edits once the window grows back.
func TestEditorHeldRefusesFlows(t *testing.T) {
	t.Parallel()

	rig, editor := heldEditor(t)

	assert.NotNil(t, send(rig.model, ask.ImportThemeMsg{}), "the toast's timer starts")
	assert.Same(t, editor, rig.model.view.dialog, "the Import theme dialog does not open")
	assert.False(t, rig.model.view.refused, "the refusal's toast went up")

	shown := rig.model.view.toasts.Shown()
	require.Len(t, shown, 1)
	assert.Equal(t, ask.Warning, shown[0].Kind)
	assert.Equal(t, editorHeldTitle, shown[0].Title)
	assert.Equal(t, editorHeldBody, shown[0].Body)

	assert.False(t, rig.model.openDialog(stationdialog.New(stationdialog.Deps{
		Adder: radio.NewStations(), Editor: nil, Remover: nil, Run: testRun(t),
	})))
	refused, ok := rig.model.dialogAsk(gated(ask.AddSourceMsg{Kind: accountdialog.Subsonic().Name}))
	assert.True(t, ok)
	assert.Nil(t, refused, "the secrets store is not asked for a flow that cannot open")
	assert.Same(t, editor, rig.model.view.dialog)

	send(rig.model, tea.WindowSizeMsg{Width: 120, Height: 36})
	editorTitled(t, rig, "New theme")
	assert.Equal(t, settings.BoardAccent, editor.Draft().Value(theme.Accent), "the edits are kept")
}

// TestThemeEditorClosedZone covers a click on a zone of the theme editor that lands once the
// editor has closed. The zone stays the editor's, so no other control takes the click. The click
// does nothing.
func TestThemeEditorClosedZone(t *testing.T) {
	t.Parallel()

	rig := editorRig(t, &fakeThemeKeeper{})
	rig.send(t, keyRune('n'))
	openedEditor(t, rig)

	cancel := dialog.EditorZone{Control: themeeditordialog.CancelControl, Item: 0}
	rig.model.themeEditorClick(cancel)
	require.Nil(t, rig.model.view.dialog, "Cancel closes an editor with no changes")

	cmd, ok := rig.model.themeEditorClick(cancel)
	assert.True(t, ok, "the editor's zone is taken while it is closed")
	assert.Nil(t, cmd)
}
