// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/toast"
)

// themeExportZone is the Settings view's Export… button.
type themeExportZone struct{}

// themeExportedMsg reports the export of the theme under the Settings view's cursor.
type themeExportedMsg struct {
	// err is why the theme was not written, or nil.
	err error
	// name is the theme's name.
	name string
	// path is where the theme went, with ~/ in place of the home directory.
	path string
}

// Theme export toast copy. No board shows it, so it follows the toasts the boards show: an info
// toast names the theme and the file, and a failure points at the log.
const (
	// toastExportedTitle comes before the name of a theme written to a file, as in Exported
	// Catppuccin Mocha. The file's path is the body.
	toastExportedTitle = "Exported "
	// toastExportFailedTitle reports a theme that was not written.
	toastExportFailedTitle = "Could not export theme"
)

// The Export… button takes clicks.
var _ clicker = themeExportZone{}

// click exports the theme under the cursor.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: the export, or nil when there is nothing to export.
func (themeExportZone) click(model *Model) tea.Cmd {
	return model.exportTheme()
}

// exportTheme writes the theme under the Settings view's cursor as gofi TOML, outside the update
// loop, unless the model has nothing to write themes with.
//
// Returns:
//   - tea.Cmd: the export, which reports a themeExportedMsg, or nil when the Settings view is
//     closed, its list is empty, or the model has nothing to write themes with.
func (m *Model) exportTheme() tea.Cmd {
	keeper := m.opts.ThemeFiles
	if keeper == nil || m.view.settings == nil {
		return nil
	}

	chosen, ok := m.view.settings.current()
	if !ok {
		return nil
	}

	th := chosen.theme

	return m.run(func(ctx context.Context) tea.Msg {
		path, err := keeper.ExportTheme(ctx, th)

		return themeExportedMsg{err: err, name: th.Name, path: shortenHome(path)}
	})
}

// landThemeExported reports an export in a toast: an info toast with the file's path, cut from
// its start so the file's name shows, or an error toast that points at the log, which holds the
// failure.
//
// Parameters:
//   - msg: the outcome.
//
// Returns:
//   - tea.Cmd: the info toast's timer, or nil.
func (m *Model) landThemeExported(msg *themeExportedMsg) tea.Cmd {
	if msg.err != nil {
		m.log.Warn().Err(msg.err).Msg("could not export the theme")

		return m.view.toasts.Push(toast.Error, toastExportFailedTitle, toast.LogBody)
	}

	body := canvas.FitTail(msg.path, toast.BodyWidth)

	return m.view.toasts.Push(toast.Info, toastExportedTitle+msg.name, body)
}
