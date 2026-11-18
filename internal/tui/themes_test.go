// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"errors"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/tui/designtest/radio"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	accountdialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account"
	stationdialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/station"
	themeeditordialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/themeeditor"
	themeimportdialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/themeimport"
	settingsview "github.com/nicholas-fedor/gofi/internal/tui/panel/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
)

// errDiskFull is a write failure of the fake theme keeper.
var errDiskFull = errors.New("no space left on device")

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

// TestThemeEditorOpens covers n and New theme… opening the editor on a copy of the theme under the
// cursor. The editor paints the screen and takes the keys the player binds. It puts the screen back
// as esc closes it. e on a built-in theme opens a copy too. e on a theme the user saved opens Edit
// theme on it. A model with nothing to keep themes with opens nothing.
func TestThemeEditorOpens(t *testing.T) {
	t.Parallel()

	rig := editorRig(t, &fakeThemeKeeper{})
	before := rig.model.palette.Theme

	rig.send(t, keyRune('n'))

	editor := openedEditor(t, rig)
	editorTitled(t, rig, "New theme")
	assert.Equal(t, "gofi Dark copy", editor.Draft().Name)
	assert.Same(t, editor.Draft(), rig.model.palette.Theme, "the screen paints in the draft")

	rig.send(t, keyRune(' '))
	rig.send(t, keyRune('1'))
	assert.Same(t, editor, rig.model.view.dialog, "the player and the views get no key")

	rig.send(t, tea.KeyPressMsg{Code: tea.KeyEscape})
	assert.Nil(t, rig.model.view.dialog)
	assert.Same(t, before, rig.model.palette.Theme, "the screen paints as before")

	asked, ok := pointClick(rig.model, settingsview.NewThemeZone{})
	require.True(t, ok)
	require.NotNil(t, asked)
	rig.send(t, asked())
	openedEditor(t, rig)
	editorTitled(t, rig, "New theme")
	rig.model.closeDialog()

	rig.send(t, keyRune('e'))
	openedEditor(t, rig)
	editorTitled(t, rig, "New theme")
	rig.model.closeDialog()

	rig.send(t, keyRune('G'))
	rig.send(t, keyRune('e'))
	editorTitled(t, rig, "Edit theme")
	assert.Equal(t, "Dusk", openedEditor(t, rig).Draft().Name)
	rig.model.closeDialog()

	rig.model.opts.ThemeFiles = nil
	cmd, took := rig.model.dialogAsk(ask.EditThemeMsg{Theme: before, InPlace: false})
	assert.True(t, took)
	assert.Nil(t, cmd)
	assert.Nil(t, rig.model.view.dialog)
}

// TestThemeEditorRefused covers a window smaller than the full layout opening no editor, with a
// warning toast that says how large a window the editor needs and how large this one is.
func TestThemeEditorRefused(t *testing.T) {
	t.Parallel()

	rig := editorRig(t, &fakeThemeKeeper{})
	send(rig.model, tea.WindowSizeMsg{Width: 80, Height: 24})
	require.NotNil(t, rig.model.view.settings)

	cmd, asked := rig.model.dialogAsk(ask.EditThemeMsg{Theme: rig.model.palette.Theme, InPlace: false})
	assert.True(t, asked)
	assert.NotNil(t, cmd, "the toast's timer starts")
	assert.Nil(t, rig.model.view.dialog)

	shown := rig.model.view.toasts.Shown()
	require.Len(t, shown, 1)
	assert.Equal(t, ask.Warning, shown[0].Kind)
	assert.Equal(t, "Theme editor needs 120×28", shown[0].Title)
	assert.Equal(t, "This window is 80×24", shown[0].Body)
}

// TestThemeEditorShrinks covers a window shrunk below the full layout keeping the editor and its
// edits while it neither draws it nor hands it keys. The window grown back shows it again.
func TestThemeEditorShrinks(t *testing.T) {
	t.Parallel()

	rig, editor := editedEditor(t, &fakeThemeKeeper{})

	send(rig.model, tea.WindowSizeMsg{Width: 80, Height: 24})
	assert.Same(t, editor, rig.model.view.dialog)
	assert.NotContains(t, rig.model.frame().Plain(), "╭─ New theme ─")
	assert.False(t, rig.model.view.flowHolds(80, 24))

	send(rig.model, keyRune('x'))

	send(rig.model, tea.WindowSizeMsg{Width: 120, Height: 36})
	editorTitled(t, rig, "New theme")
	assert.NotContains(t, rig.model.frame().Plain(), settings.BoardAccent+"x", "the hidden editor takes no key")

	send(rig.model, keyRune('x'))
	assert.Contains(t, rig.model.frame().Plain(), settings.BoardAccent+"x")
	assert.Equal(t, settings.BoardAccent, editor.Draft().Value(theme.Accent), "the edits are kept")
}

// TestThemeEditorSaved covers a new theme saved. The editor closes. The theme joins the model's
// themes and the Settings view's list with the cursor on it, in use and kept. The screen paints in
// it, and an info toast names the file.
func TestThemeEditorSaved(t *testing.T) {
	t.Parallel()

	keeper := &fakeThemeKeeper{savePath: "/nowhere/themes/gofi-dark-copy.toml"}
	rig := editorRig(t, keeper)
	rig.send(t, keyRune('n'))

	save, _ := openedEditor(t, rig).Press(themeeditordialog.SaveControl, 0)
	require.NotNil(t, save)
	send(rig.model, save())

	require.Len(t, keeper.created, 1)
	saved := keeper.created[0]
	assert.Nil(t, rig.model.view.dialog)
	assert.Contains(t, rig.model.opts.Themes, saved)
	assert.Same(t, saved, rig.model.palette.Theme)

	current, ok := rig.model.view.settings.Current()
	require.True(t, ok)
	assert.Same(t, saved, current)

	shown := rig.model.view.toasts.Shown()
	require.Len(t, shown, 1)
	assert.Equal(t, ask.Info, shown[0].Kind)
	assert.Equal(t, "Saved theme gofi Dark copy", shown[0].Title)
	assert.Equal(t, keeper.savePath, shown[0].Body)

	rig.model.closeSettings()
	assert.Equal(t, saved.ID, rig.model.opts.Theme, "the saved theme is kept")
}

// TestThemeEditorReplaced covers a theme the user saved, changed and saved again: it goes over
// its own file and takes its old place in the model's themes and the Settings view's list.
func TestThemeEditorReplaced(t *testing.T) {
	t.Parallel()

	keeper := &fakeThemeKeeper{savePath: "/nowhere/themes/dusk.toml"}
	rig := editorRig(t, keeper)
	count := len(rig.model.opts.Themes)

	rig.send(t, keyRune('G'))
	rig.send(t, keyRune('e'))

	editor := openedEditor(t, rig)
	editor.Press(themeeditordialog.HexControl, 0)
	editor.Key(keymap.ClearLine, "")
	editor.Paste("#000000")

	save, _ := editor.Press(themeeditordialog.SaveControl, 0)
	send(rig.model, save())

	require.Len(t, keeper.replaced, 1)
	assert.Empty(t, keeper.created)
	assert.Len(t, rig.model.opts.Themes, count)
	assert.Same(t, keeper.replaced[0], rig.model.opts.Themes[count-1])
	shown, ok := rig.model.view.settings.Current()
	require.True(t, ok)
	assert.Same(t, keeper.replaced[0], shown, "the list holds it where it was, with the cursor on it")
	assert.Equal(t, "#000000", rig.model.opts.Themes[count-1].Value(theme.Background))
}

// TestThemeEditorSaveFails covers a failed save keeping the editor open with its edits. The failure
// is logged and reported in an error toast that points at the log. A theme saved while the Settings
// view is closed paints the screen.
func TestThemeEditorSaveFails(t *testing.T) {
	t.Parallel()

	keeper := &fakeThemeKeeper{saveErr: errDiskFull}
	rig := editorRig(t, keeper)
	rig.send(t, keyRune('n'))

	editor := openedEditor(t, rig)
	save, _ := editor.Press(themeeditordialog.SaveControl, 0)
	send(rig.model, save())

	assert.Same(t, editor, rig.model.view.dialog)
	assert.Contains(t, rig.log.String(), "could not save the theme")

	shown := rig.model.view.toasts.Shown()
	require.Len(t, shown, 1)
	assert.Equal(t, ask.Error, shown[0].Kind)
	assert.Equal(t, toastSaveFailedTitle, shown[0].Title)
	assert.Equal(t, ask.LogBody, shown[0].Body)

	closed := newFlowRig(t, false)
	closed.model.landThemeSaved(&ask.ThemeSavedMsg{
		Err: nil, Owner: nil, Saved: settings.UserTheme(t), Path: "/nowhere/dusk.toml", Gen: 0,
	})
	assert.Equal(t, "dusk", closed.model.opts.Theme)

	taken := newFlowRig(t, false)
	assert.Nil(t, taken.model.landThemeSaved(&ask.ThemeSavedMsg{
		Err: theme.ErrThemeTaken, Owner: nil, Saved: nil, Path: "", Gen: 0,
	}))
	assert.Empty(t, taken.model.view.toasts.Shown(), "the editor says the name is taken")
}

// TestThemeEditorZones covers the editor's controls taking clicks through the model. A token row
// moves the cursor, and an arrow nudges. Cancel closes an editor with no changes. The zones reach
// the editor while it holds the mouse.
func TestThemeEditorZones(t *testing.T) {
	t.Parallel()

	rig := editorRig(t, &fakeThemeKeeper{})
	rig.send(t, keyRune('n'))

	editor := openedEditor(t, rig)
	require.True(t, rig.model.view.flowTakes(themeeditordialog.Zone{Control: 0, Item: 0}))

	cmd, ok := rig.model.themeEditorClick(themeeditordialog.Zone{
		Control: themeeditordialog.ListControl, Item: settings.BoardAccentRow,
	})
	assert.True(t, ok)
	assert.Nil(t, cmd)

	rig.model.themeEditorClick(themeeditordialog.Zone{Control: themeeditordialog.RedControl, Item: 1})
	assert.Equal(t, "#62E0EE", editor.Draft().Value(theme.Accent), "the cursor moved to the accent")

	rig.model.themeEditorClick(themeeditordialog.Zone{Control: themeeditordialog.RedControl, Item: -1})
	rig.model.themeEditorClick(themeeditordialog.Zone{Control: themeeditordialog.CancelControl, Item: 0})
	assert.Nil(t, rig.model.view.dialog, "back to the colors it opened with, Cancel closes at once")

	cmd, ok = rig.model.themeEditorClick(themeeditordialog.Zone{Control: themeeditordialog.CancelControl, Item: 0})
	assert.True(t, ok, "the editor's zone is taken while it is closed")
	assert.Nil(t, cmd)

	_, ok = rig.model.themeEditorClick(settingsview.NewThemeZone{})
	assert.False(t, ok, "another zone is not the editor's")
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

	send(rig.model, ask.ImportThemeMsg{})

	_, ok := rig.model.view.dialog.(*themeimportdialog.Dialog)
	assert.True(t, ok, "the Import theme dialog takes the editor's place")
	assert.Nil(t, rig.model.refusedToast())
}

// readThemesFor sends the model a change of the settings to a pick, and the themes it reads for
// it, as the program would.
//
// Parameters:
//   - t: the test.
//   - m: the model.
//   - pick: the theme and appearance the settings hold.
//
// Returns:
//   - themesReadMsg: the themes read, which the model has not taken in yet.
func readThemesFor(t *testing.T, m *Model, pick theme.Pick) themesReadMsg {
	t.Helper()

	_, cmd := m.Update(live.SettingsMsg{Pick: pick})
	require.NotNil(t, cmd, "an unknown theme reads the themes directory")

	read, ok := cmd().(themesReadMsg)
	require.True(t, ok)

	return read
}

// TestSettingsChangedReadsThemes covers ui.theme changing to a theme the TUI does not know, such as
// one gofi theme import kept while the TUI runs. The screen waits while the TUI reads the themes
// directory again, then paints with the theme. A theme still unknown after the read paints with the
// gofi theme, as at start, with no second read. A theme that did not load is logged.
func TestSettingsChangedReadsThemes(t *testing.T) {
	t.Parallel()

	m, _ := fullTestModel(t)

	var logged strings.Builder

	m.log = zerolog.New(&logged)

	files := &fakeThemeKeeper{loaded: []*theme.Theme{importedTheme(t)}, loadErr: errors.New("bad.toml: invalid")}
	m.opts.ThemeFiles = files

	read := readThemesFor(t, m, theme.Pick{Name: "dusk", Mode: theme.ModeDark})
	assert.Equal(t, "gofi-dark", m.palette.Theme.ID, "the screen waits for the themes")

	_, cmd := m.Update(read)
	assert.Nil(t, cmd)
	assert.Equal(t, "dusk", m.palette.Theme.ID, "the new theme paints the TUI")
	assert.True(t, slices.ContainsFunc(m.opts.Themes, func(th *theme.Theme) bool { return th.ID == "dusk" }))
	assert.Contains(t, logged.String(), "some imported themes did not load")

	_, cmd = m.Update(live.SettingsMsg{Pick: theme.Pick{Name: "dusk", Mode: theme.ModeDark}})
	assert.Nil(t, cmd, "a theme the TUI knows reads nothing")

	m.Update(readThemesFor(t, m, theme.Pick{Name: "nope", Mode: theme.ModeDark}))
	assert.Equal(t, "gofi-dark", m.palette.Theme.ID, "an unknown theme paints with the gofi theme")
	assert.Equal(t, 2, files.loads)

	count := len(m.opts.Themes)

	m.Update(readThemesFor(t, m, theme.Pick{Name: "nope", Mode: theme.ModeDark}))
	assert.Len(t, m.opts.Themes, count, "a theme the TUI has joins it once")
}

// TestSettingsChangedReadsThemesInSettings covers a theme read while the Settings view shows. The
// view lists it at the end with the preview and the cursor where they were. The pick becomes the
// one the view puts back as it closes.
func TestSettingsChangedReadsThemesInSettings(t *testing.T) {
	t.Parallel()

	m, _ := fullTestModel(t)
	m.opts.ThemeFiles = &fakeThemeKeeper{loaded: []*theme.Theme{importedTheme(t)}}

	press(t, m, keyRune(','))
	require.NotNil(t, m.view.settings)

	before, ok := m.view.settings.Current()
	require.True(t, ok)

	m.Update(readThemesFor(t, m, theme.Pick{Name: "dusk", Mode: theme.ModeDark}))
	assert.Equal(t, "gofi-dark", m.palette.Theme.ID, "the preview stays")

	after, ok := m.view.settings.Current()
	require.True(t, ok)
	assert.Same(t, before, after, "the cursor stays")

	press(t, m, keyRune('G'))

	last, ok := m.view.settings.Current()
	require.True(t, ok)
	assert.Equal(t, "dusk", last.ID, "the list ends on the theme read")

	press(t, m, keyRune('g'))
	require.Equal(t, "gofi-dark", m.palette.Theme.ID)

	m.closeSettings()
	assert.Equal(t, "dusk", m.palette.Theme.ID, "closing puts back the theme the settings hold")
}

// TestSettingsChangedReadsThemesStale covers themes read for a pick the settings changed again
// meanwhile: the TUI paints with the themes, but keeps the later pick.
func TestSettingsChangedReadsThemesStale(t *testing.T) {
	t.Parallel()

	m, _ := fullTestModel(t)
	m.opts.ThemeFiles = &fakeThemeKeeper{loaded: []*theme.Theme{importedTheme(t)}}

	read := readThemesFor(t, m, theme.Pick{Name: "dusk", Mode: theme.ModeDark})

	m.Update(live.SettingsMsg{Pick: theme.Pick{Name: "nord", Mode: theme.ModeDark}})
	require.Equal(t, "nord", m.palette.Theme.ID)

	m.Update(read)
	assert.Equal(t, "nord", m.palette.Theme.ID, "the later pick stays")
	assert.True(t, m.knowsTheme("dusk"))
}

// TestSettingsChangedWithoutThemeFiles covers a model with no themes directory to read, which
// takes an unknown theme in at once and paints with the gofi theme.
func TestSettingsChangedWithoutThemeFiles(t *testing.T) {
	t.Parallel()

	m, _ := fullTestModel(t)
	m.opts.ThemeFiles = nil

	_, cmd := m.Update(live.SettingsMsg{Pick: theme.Pick{Name: "dusk", Mode: theme.ModeDark}})
	assert.Nil(t, cmd)
	assert.Equal(t, "dusk", m.opts.Theme)
	assert.Equal(t, "gofi-dark", m.palette.Theme.ID)
}
