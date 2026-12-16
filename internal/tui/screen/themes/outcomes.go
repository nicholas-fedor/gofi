// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package themes

import (
	"errors"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme/keeper"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/toast"
)

// Copy of the theme editor's toasts, from the theme toasts legend.
const (
	// toastSavedTitle comes before the name of a theme the editor saved, as in Saved theme gofi
	// Dark copy. The file's path is the body.
	toastSavedTitle = "Saved theme "
	// toastSaveFailedTitle reports a theme the editor did not save.
	toastSaveFailedTitle = "Could not save theme"
)

// The copy of the toasts after a theme export. No board shows it, so it follows the toasts the boards show. An info
// toast gives the theme's name and the file's path, and a failure points at the log.
const (
	// toastExportedTitle comes before the name of a theme written to a file, as in Exported
	// Catppuccin Mocha. The file's path is the body.
	toastExportedTitle = "Exported "
	// toastExportFailedTitle reports a theme that was not written.
	toastExportFailedTitle = "Could not export theme"
)

// Background takes the terminal's background color, which the auto appearance follows, and
// repaints with it. The Settings view, while it shows, previews the auto appearance with it.
//
// Parameters:
//   - msg: the terminal's answer.
func (t *Themes) Background(msg *tea.BackgroundColorMsg) {
	t.detected = theme.Light
	if msg.IsDark() {
		t.detected = theme.Dark
	}

	if settings := t.settings(); settings != nil {
		settings.Appearance().Detect(t.detected)
	}

	t.Repaint()
}

// LandThemes takes in the themes read again from the themes directory for a pick. The TUI paints
// with the new ones, and the Settings view lists them. The pick is taken in unless the settings
// changed again meanwhile. A pick whose theme is still unknown paints with the gofi theme, as at
// start. A theme that did not load is logged.
//
// Parameters:
//   - msg: the themes.
func (t *Themes) LandThemes(msg *ReadMsg) {
	if msg.err != nil {
		t.log.Warn().Err(msg.err).Msg("some imported themes did not load")
	}

	t.know(msg.themes)

	if msg.pick == t.held {
		t.takePick(msg.pick)
	}
}

// SettingsChanged takes in the theme and appearance the settings hold after a change. A theme or
// appearance other than the one the screen shows repaints the whole TUI at once. A theme the TUI
// does not know, such as one gofi theme import kept while the TUI runs, reads the themes directory
// again first. The pick is taken in once the themes are read. While the Settings view or the first
// run previews a theme, the new pick becomes the one it puts back. The screen shows the preview
// until the view closes. The Settings view, while it shows, reads the settings its sections show
// again.
//
// Parameters:
//   - pick: the theme and appearance the settings hold after the change.
//
// Returns:
//   - tea.Cmd: the read of the themes directory and of the Settings view's settings, or nil.
func (t *Themes) SettingsChanged(pick theme.Pick) tea.Cmd {
	t.held = pick

	var read tea.Cmd

	if t.knows(pick.Name) || t.files == nil {
		t.takePick(pick)
	} else {
		read = t.read(pick)
	}

	if settings := t.settings(); settings != nil {
		read = tea.Batch(read, settings.Open())
	}

	return read
}

// ThemeOutcome takes in the outcomes of the theme dialogs and of the export that change the
// themes whatever shows: the theme imported and kept, the theme exported, and the theme the editor
// saved.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command the outcome starts, or nil.
//   - bool: whether the message was one of them.
func (t *Themes) ThemeOutcome(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case ask.ThemeKeptMsg:
		return t.landThemeKept(&msg), true
	case ask.ThemeExportedMsg:
		return t.landThemeExported(&msg), true
	case ask.ThemeSavedMsg:
		return t.landThemeSaved(&msg), true
	default:
		return nil, false
	}
}

// landThemeExported reports an export in a toast. An info toast shows the file's path, with the
// home directory as ~/, cut from its start so the file's name shows. An error toast points at the
// log, which holds the failure.
//
// Parameters:
//   - msg: the outcome.
//
// Returns:
//   - tea.Cmd: the toast's timer.
func (t *Themes) landThemeExported(msg *ask.ThemeExportedMsg) tea.Cmd {
	if msg.Err != nil {
		t.log.Warn().Err(msg.Err).Msg("could not export the theme")

		return t.toasts.Push(ask.Error, toastExportFailedTitle, ask.LogBody)
	}

	body := canvas.FitTail(format.HomePath(msg.Path), toast.BodyWidth)

	return t.toasts.Push(ask.Info, toastExportedTitle+msg.Name, body)
}

// landThemeKept takes in a theme the Import theme dialog kept. The theme joins the themes the TUI
// paints with. The Settings view lists it and paints with it. The view keeps it as the theme in
// use.
//
// Parameters:
//   - msg: the outcome.
//
// Returns:
//   - tea.Cmd: the command that keeps the pick, or nil when the theme was not kept.
func (t *Themes) landThemeKept(msg *ask.ThemeKeptMsg) tea.Cmd {
	if msg.Err != nil {
		t.log.Warn().Err(msg.Err).Msg("could not keep the imported theme")

		return nil
	}

	t.themes = append(slices.Clone(t.themes), msg.Kept)

	settings := t.settings()
	if settings == nil {
		t.Apply(msg.Kept.ID, t.mode)

		return nil
	}

	cmd := settings.Appearance().Add(msg.Kept)
	settings.Resize(t.area())

	return cmd
}

// landThemeSaved takes in the theme the editor saved. The theme joins the themes the TUI paints
// with, or takes the place of the one it changed. The Settings view lists it with the cursor on it
// and keeps it as the theme in use. An info toast gives the file's path. A failure is logged and
// reported in an error toast that points at the log, while the editor keeps the edits. A name
// taken meanwhile is the editor's to say.
//
// Parameters:
//   - msg: the outcome.
//
// Returns:
//   - tea.Cmd: the command that keeps the pick and the toast's timer, or nil.
func (t *Themes) landThemeSaved(msg *ask.ThemeSavedMsg) tea.Cmd {
	switch {
	case errors.Is(msg.Err, keeper.ErrThemeTaken):
		return nil
	case msg.Err != nil:
		t.log.Warn().Err(msg.Err).Msg("could not save the theme")

		return t.toasts.Push(ask.Error, toastSaveFailedTitle, ask.LogBody)
	default:
		// The theme was saved.
	}

	pushed := t.toasts.Push(ask.Info, toastSavedTitle+msg.Saved.Name,
		canvas.FitTail(format.HomePath(msg.Path), toast.BodyWidth))

	t.themes = theme.With(t.themes, msg.Saved)

	settings := t.settings()
	if settings == nil {
		t.Apply(msg.Saved.ID, t.mode)

		return pushed
	}

	cmd := settings.Appearance().Put(msg.Saved)
	settings.Resize(t.area())

	return tea.Batch(cmd, pushed)
}

// takePick takes in the pick stored in the settings. While the Settings view or the first run
// shows, it puts that pick back when it closes. Otherwise a pick other than the one the screen
// shows repaints the whole TUI.
//
// Parameters:
//   - pick: the theme and appearance the settings hold.
func (t *Themes) takePick(pick theme.Pick) {
	switch settings := t.settings(); {
	case settings != nil:
		settings.Appearance().Stored(pick)
	case t.beneath():
		// The first run reads the pick the settings hold as it skips.
	case pick != t.Kept():
		t.Apply(pick.Name, pick.Mode)
	default:
		// The screen shows the pick already.
	}
}
