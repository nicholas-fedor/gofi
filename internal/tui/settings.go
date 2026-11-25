// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/nowplaying"
	settingsview "github.com/nicholas-fedor/gofi/internal/tui/panel/settings"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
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
		ServiceName: scrobble.LabelOf, Apply: m.themes.Apply,
		Dirs: m.opts.Hooks.Dirs, LogLevel: m.opts.Log.GetLevel().String(), Output: now.Output,
		Kept: m.themes.Kept(), Themes: m.themes.List(), Detected: m.themes.Detected(),
	}

	if m.opts.Settings != nil {
		deps.Store, deps.Lister, deps.KeepPick = m.opts.Settings, m.opts.Settings, m.themes.KeepPick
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
