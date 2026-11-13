// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/tui/chrome"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	themeeditordialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/themeeditor"
	themeimportdialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/themeimport"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/toast"
	settingsview "github.com/nicholas-fedor/gofi/internal/tui/panel/settings"
)

// themesReadMsg delivers the themes the themes directory keeps, read again for a pick whose
// theme the TUI did not know.
type themesReadMsg struct {
	// err is why some themes did not load, or nil.
	err error
	// pick is the pick the themes were read for.
	pick theme.Pick
	// themes are the themes read.
	themes []*theme.Theme
}

// Copy of the theme editor's toasts, from the theme toasts legend.
const (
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

	return m.view.toasts.Push(ask.Warning, editorHeldTitle, editorHeldBody)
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

		return m.view.toasts.Push(ask.Error, toastSaveFailedTitle, ask.LogBody)
	default:
		// The theme was saved.
	}

	pushed := m.view.toasts.Push(ask.Info, toastSavedTitle+msg.Saved.Name,
		canvas.FitTail(format.HomePath(msg.Path), toast.BodyWidth))

	m.opts.Themes = theme.With(m.opts.Themes, msg.Saved)

	if m.view.settings == nil {
		m.applyTheme(msg.Saved.ID, m.opts.Appearance)

		return pushed
	}

	cmd := m.view.settings.Put(msg.Saved)
	m.view.settings.Resize(chrome.MainPanel(m.width, m.height))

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

// landThemeKept takes in a theme the Import theme dialog kept. The theme joins the themes the model
// paints with. The Settings view lists it and paints with it. The view keeps it as the theme in
// use.
//
// Parameters:
//   - msg: the outcome.
//
// Returns:
//   - tea.Cmd: the command that keeps the pick, or nil when the theme was not kept.
func (m *Model) landThemeKept(msg *themeimportdialog.KeptMsg) tea.Cmd {
	if msg.Err != nil {
		m.log.Warn().Err(msg.Err).Msg("could not keep the imported theme")

		return nil
	}

	m.opts.Themes = append(slices.Clone(m.opts.Themes), msg.Kept)

	if m.view.settings == nil {
		m.applyTheme(msg.Kept.ID, m.opts.Appearance)

		return nil
	}

	cmd := m.view.settings.Add(msg.Kept)
	m.view.settings.Resize(chrome.MainPanel(m.width, m.height))

	return cmd
}

// themeOutcome takes in the outcomes of the theme dialogs and of the export that change the model
// whatever shows: the theme imported and kept, the theme exported, and the theme the editor saved.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command the outcome starts, or nil.
//   - bool: whether the message was one of them.
func (m *Model) themeOutcome(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case themeimportdialog.KeptMsg:
		return m.landThemeKept(&msg), true
	case settingsview.ExportedMsg:
		return m.landThemeExported(&msg), true
	case themeeditordialog.SavedMsg:
		return m.landThemeSaved(&msg), true
	default:
		return nil, false
	}
}

// knowThemes adds the themes the TUI does not have yet, by ID, to the themes it paints with and
// to the Settings view's list while it shows.
//
// Parameters:
//   - read: the themes the themes directory keeps.
func (m *Model) knowThemes(read []*theme.Theme) {
	var added []*theme.Theme

	for _, th := range read {
		known := slices.ContainsFunc(m.opts.Themes, func(have *theme.Theme) bool { return have.ID == th.ID })
		if !known {
			added = append(added, th)
		}
	}

	if len(added) == 0 {
		return
	}

	m.opts.Themes = append(slices.Clone(m.opts.Themes), added...)

	if m.view.settings != nil {
		m.view.settings.Offer(added)
		m.view.settings.Resize(chrome.MainPanel(m.width, m.height))
	}
}

// knowsTheme reports whether a ui.theme value names a theme or a family the TUI has.
//
// Parameters:
//   - name: the ui.theme value.
//
// Returns:
//   - bool: whether the value resolves to a theme.
func (m *Model) knowsTheme(name string) bool {
	_, err := theme.Resolve(m.opts.Themes, name, theme.Dark)

	return err == nil
}

// landThemes takes in the themes the themes directory keeps, read again for a pick. The TUI paints
// with the new ones, and the Settings view lists them. The pick is taken in unless the settings
// changed again meanwhile. A pick whose theme is still unknown paints with the gofi theme, as at
// start. A theme that did not load is logged.
//
// Parameters:
//   - msg: the themes.
func (m *Model) landThemes(msg *themesReadMsg) {
	if msg.err != nil {
		m.log.Warn().Err(msg.err).Msg("some imported themes did not load")
	}

	m.knowThemes(msg.themes)

	if msg.pick == m.held {
		m.takePick(msg.pick)
	}
}

// readThemes reads the themes directory again, outside the update loop, for a pick whose theme
// the TUI does not know.
//
// Parameters:
//   - pick: the pick the settings hold.
//
// Returns:
//   - tea.Cmd: the read, which delivers a themesReadMsg.
func (m *Model) readThemes(pick theme.Pick) tea.Cmd {
	files := m.opts.ThemeFiles

	return m.run(func(ctx context.Context) tea.Msg {
		read, err := files.LoadThemes(ctx)

		return themesReadMsg{err: err, themes: read, pick: pick}
	})
}
