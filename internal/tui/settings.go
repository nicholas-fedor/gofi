// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/toast"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/nowplaying"
	settingsview "github.com/nicholas-fedor/gofi/internal/tui/panel/settings"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// settingsSavedMsg reports that a kept pick was written to the settings.
type settingsSavedMsg struct {
	// err is the failed write, or nil.
	err error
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

// newSettings returns the Settings view on the theme settings in use, over the model's options
// as they are now.
//
// A model without a settings store keeps what is picked there for the session only.
//
// Parameters:
//   - now: the Now playing view, which names the audio output the Playback section shows.
//   - sources: the Sources view, whose sources, music folders and activity the sections read.
//
// Returns:
//   - panelview.Settings: the view, which reads nothing until it opens.
//
//nolint:ireturn // The cover holds the view as its contract.
func (m *Model) newSettings(now *nowplaying.State, sources settingsview.Sources) panelview.Settings {
	deps := settingsview.Deps{
		Store: nil, Lister: nil, Links: nil, Sources: sources, Scrobble: &m.view.scrobble,
		Probe: m.opts.Hooks.Desktop, Terminals: m.opts.Hooks.Terminals, Platform: m.opts.Hooks.Platform,
		Exporter: nil, KeepPick: nil,
		ServiceName: scrobble.LabelOf, Apply: m.applyTheme,
		Dirs: m.opts.Hooks.Dirs, LogLevel: m.opts.Log.GetLevel().String(), Output: now.Output,
		Kept: theme.Pick{Name: m.opts.Theme, Mode: m.opts.Appearance}, Themes: m.opts.Themes, Detected: m.detected,
	}

	if m.opts.Settings != nil {
		deps.Store, deps.Lister, deps.KeepPick = m.opts.Settings, m.opts.Settings, m.keepPick
	}

	if m.opts.Hooks.Scrobble != nil {
		deps.Links = m.opts.Hooks.Scrobble
	}

	if m.opts.ThemeFiles != nil {
		deps.Exporter = m.opts.ThemeFiles
	}

	return settingsview.New(m.runtimes.Plain(), &deps)
}

// settingsNoted takes a message the Settings view reads or writes, logging its failure, and
// reports whether it was one.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - bool: whether it was the Settings view's.
func (m *Model) settingsNoted(msg tea.Msg) bool {
	return settingsview.Noted(msg, &m.log)
}

// keepPick keeps a pick in the settings, as the Settings view keeps the theme it previews.
//
// Parameters:
//   - pick: the theme and appearance.
//
// Returns:
//   - tea.Cmd: the writes, which deliver a settingsSavedMsg.
func (m *Model) keepPick(pick theme.Pick) tea.Cmd {
	var store settings.Setter = m.opts.Settings

	return m.run(func(ctx context.Context) tea.Msg {
		return settingsSavedMsg{err: savePick(ctx, store, pick)}
	})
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
func (m *Model) landThemeExported(msg *ask.ThemeExportedMsg) tea.Cmd {
	if msg.Err != nil {
		m.log.Warn().Err(msg.Err).Msg("could not export the theme")

		return m.view.toasts.Push(ask.Error, toastExportFailedTitle, ask.LogBody)
	}

	body := canvas.FitTail(format.HomePath(msg.Path), toast.BodyWidth)

	return m.view.toasts.Push(ask.Info, toastExportedTitle+msg.Name, body)
}

// savePick writes a pick to the settings.
//
// Parameters:
//   - ctx: cancellation for the writes.
//   - store: the settings.
//   - pick: the pick.
//
// Returns:
//   - error: the failed writes, or nil.
func savePick(ctx context.Context, store settings.Setter, pick theme.Pick) error {
	_, themeErr := store.Set(ctx, settings.ThemeKey, []string{pick.Name})
	_, modeErr := store.Set(ctx, settings.AppearanceKey, []string{pick.Mode})

	err := errors.Join(themeErr, modeErr)
	if err != nil {
		return fmt.Errorf("keep theme: %w", err)
	}

	return nil
}
