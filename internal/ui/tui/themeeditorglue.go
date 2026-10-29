// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"errors"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/format"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	themeeditordialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/themeeditor"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/toast"
)

// themeNewZone is the Settings view's New theme… button.
type themeNewZone struct{}

// Copy of the theme editor's toasts, from the theme toasts legend.
const (
	// editorTooSmallTitle says how large a window the editor needs, as in Theme editor needs
	// 120×28.
	editorTooSmallTitle = "Theme editor needs %d×%d"
	// windowSizeBody says how large the window is, as in This window is 80×24.
	windowSizeBody = "This window is %d×%d"
	// editorHeldTitle says the theme editor's edits come first, in the warning toast of a flow
	// dialog refused while the editor holds edits out of sight. No board shows it.
	editorHeldTitle = "Finish the theme first"
	// editorHeldBody says how the editor shows again.
	editorHeldBody = "Make the window larger"
	// toastSavedTitle comes before the name of a theme the editor saved, as in Saved theme gofi
	// Dark copy. The file's path is the body.
	toastSavedTitle = "Saved theme "
	// toastSaveFailedTitle reports a theme the editor did not save.
	toastSaveFailedTitle = "Could not save theme"
)

// The New theme… button takes clicks.
var _ clicker = themeNewZone{}

// click opens the theme editor with a copy of the theme under the cursor.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: the toast of a window too small for the editor, or nil.
func (themeNewZone) click(model *Model) tea.Cmd {
	return model.openNewTheme()
}

// openNewTheme opens the theme editor with a copy of the theme under the Settings view's cursor.
//
// Returns:
//   - tea.Cmd: the toast of a window too small for the editor, or nil.
func (m *Model) openNewTheme() tea.Cmd {
	return m.openEditor(func(*theme.Theme) bool { return false })
}

// openEditTheme opens the theme editor on the theme under the Settings view's cursor. For a theme
// the user saved, the editor opens on the theme itself, so a save writes over its file. For a
// built-in theme, it opens on a copy, since gofi never writes over a built-in theme.
//
// Returns:
//   - tea.Cmd: the toast of a window too small for the editor, or nil.
func (m *Model) openEditTheme() tea.Cmd {
	return m.openEditor(func(th *theme.Theme) bool { return !theme.IsBuiltin(th.ID) })
}

// openEditor opens the theme editor on the theme under the Settings view's cursor, unless the
// Settings view is closed or the model has nothing to keep themes with. A window smaller than
// the full layout cannot show the editor, so a warning toast says how large it must be.
//
// Parameters:
//   - inPlace: reports whether the editor changes the theme itself rather than a copy.
//
// Returns:
//   - tea.Cmd: the toast's timer, or nil.
func (m *Model) openEditor(inPlace func(th *theme.Theme) bool) tea.Cmd {
	if m.view.settings == nil || m.opts.ThemeFiles == nil {
		return nil
	}

	if layout.For(m.width, m.height) != layout.Full {
		title := fmt.Sprintf(editorTooSmallTitle, layout.FullMinWidth, layout.FullMinHeight)

		return m.view.toasts.Push(toast.Warning, title, fmt.Sprintf(windowSizeBody, m.width, m.height))
	}

	chosen, ok := m.view.settings.Current()
	if !ok {
		return nil
	}

	deps := themeeditordialog.Deps{Keeper: m.opts.ThemeFiles, Run: m.run, Paint: m.repaint}

	editor := themeeditordialog.New(deps, chosen, m.opts.Themes)
	if inPlace(chosen) {
		editor = themeeditordialog.NewEdit(deps, chosen, m.opts.Themes)
	}

	m.openDialog(editor)
	m.repaint()

	return nil
}

// editorHeld reports whether the theme editor holds edits it has not saved while it is open in a
// window smaller than the full layout. There it neither shows nor takes keys.
//
// Returns:
//   - bool: whether a hidden editor holds unsaved edits.
func (m *Model) editorHeld() bool {
	editor, ok := m.view.dialog.(*themeeditordialog.Dialog)

	return ok && !m.view.dialogShows(m.width, m.height) && editor.Changed()
}

// refuseFlow refuses a flow dialog while a hidden theme editor holds unsaved edits, which the
// dialog would drop as it took the editor's place. It notes the refusal for its toast. The editor
// keeps its edits and shows again once the window grows back.
//
// Returns:
//   - bool: whether the flow is refused.
func (m *Model) refuseFlow() bool {
	if !m.editorHeld() {
		return false
	}

	m.view.refused = true

	return true
}

// refusedToast raises the warning toast of a flow dialog refused since the last update.
//
// Returns:
//   - tea.Cmd: the toast's timer, or nil when nothing was refused.
func (m *Model) refusedToast() tea.Cmd {
	if !m.view.refused {
		return nil
	}

	m.view.refused = false

	return m.view.toasts.Push(toast.Warning, editorHeldTitle, editorHeldBody)
}

// landThemeSaved takes in the theme the editor saved. The theme joins the themes the model paints
// with, or takes the place of the one it changed. The Settings view lists it with the cursor on it
// and keeps it as the theme in use. An info toast names the file. A failure is logged and reported
// in an error toast that points at the log, while the editor keeps the edits. A name taken
// meanwhile is the editor's to say.
//
// Parameters:
//   - msg: the outcome.
//
// Returns:
//   - tea.Cmd: the command that keeps the pick and the toast's timer, or nil.
func (m *Model) landThemeSaved(msg *themeeditordialog.SavedMsg) tea.Cmd {
	switch {
	case errors.Is(msg.Err, theme.ErrThemeTaken):
		return nil
	case msg.Err != nil:
		m.log.Warn().Err(msg.Err).Msg("could not save the theme")

		return m.view.toasts.Push(toast.Error, toastSaveFailedTitle, toast.LogBody)
	default:
		// The theme was saved.
	}

	pushed := m.view.toasts.Push(toast.Info, toastSavedTitle+msg.Saved.Name,
		canvas.FitTail(format.HomePath(msg.Path), toast.BodyWidth))

	m.opts.Themes = theme.With(m.opts.Themes, msg.Saved)

	if m.view.settings == nil {
		m.applyTheme(msg.Saved.ID, m.opts.Appearance)

		return pushed
	}

	cmd := m.view.settings.Put(msg.Saved)
	m.view.settings.Resize(panelHeight(m.height))

	return tea.Batch(cmd, pushed)
}

// themeEditorClick hands a click to the theme editor when it hit one of the editor's controls,
// which focuses the control and presses it.
//
// Parameters:
//   - tag: the tag of the zone the click hit.
//
// Returns:
//   - tea.Cmd: the command the press starts, or nil.
//   - bool: whether the zone is a control of the theme editor.
func (m *Model) themeEditorClick(tag any) (tea.Cmd, bool) {
	zone, ok := tag.(themeeditordialog.Zone)
	if !ok {
		return nil, false
	}

	editor, ok := m.view.dialog.(*themeeditordialog.Dialog)
	if !ok {
		return nil, true
	}

	cmd, closed := editor.Press(zone.Control, zone.Item)
	if closed {
		m.closeDialog()
	}

	return cmd, true
}
