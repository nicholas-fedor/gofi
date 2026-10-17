// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/settings"
)

// firstRunSetting records whether the first run shows, until Skip or Start turns it off.
const firstRunSetting = "ui.first_run"

// welcomeDue reports whether the first run shows at startup: while ui.first_run is on and gofi
// has no music folders and no servers.
//
// Parameters:
//   - ctx: bounds the settings reads.
//   - cfg: the settings.
//   - lineup: the sources, the local files first, then the servers.
//
// Returns:
//   - bool: whether the first run shows.
//   - error: the settings failure.
func welcomeDue(ctx context.Context, cfg *settings.Settings, lineup []Source) (bool, error) {
	if len(lineup) > 1 {
		return false, nil
	}

	on, err := cfg.Bool(ctx, firstRunSetting)
	if err != nil {
		return false, fmt.Errorf("read %s: %w", firstRunSetting, err)
	}

	folders, err := cfg.Paths(ctx, libraryPathsKey)
	if err != nil {
		return false, fmt.Errorf("read %s: %w", libraryPathsKey, err)
	}

	return on && len(folders) == 0, nil
}

// countWelcome counts the audio files of the Welcome dialog's folder, as it opens.
//
// Returns:
//   - tea.Cmd: the count, or nil when the dialog does not show or has no folder.
func (m *Model) countWelcome() tea.Cmd {
	if m.view.welcome == nil {
		return nil
	}

	return m.view.welcome.countNow()
}

// landScan takes in a scan of the music folders: the first run's, the one gofi library scan
// asked for, or a rescan gofi started itself. A failed scan is logged. A scan that changed the
// index counts the local files again for the sidebar and their card, and lists them again
// while they are the active source, with the cursor kept on its album where it can be.
//
// Parameters:
//   - msg: the outcome.
//
// Returns:
//   - tea.Cmd: the count and the commands for the local files' pages, or nil.
func (m *Model) landScan(msg *libraryScannedMsg) tea.Cmd {
	if msg.err != nil {
		m.log.Warn().Err(msg.err).Msg("could not scan the music folders")

		return nil
	}

	if !msg.changed {
		return nil
	}

	return tea.Batch(m.countLocal(), m.relistLocal())
}

// landStation takes in the outcome of adding a station. An added station shows in the Radio
// view, which lists the stations again. A failed add is logged, and its dialog says why.
//
// Parameters:
//   - msg: the outcome.
//
// Returns:
//   - tea.Cmd: the command that lists the stations again, or nil.
func (m *Model) landStation(msg *stationAddedMsg) tea.Cmd {
	if msg.err != nil {
		m.log.Warn().Err(msg.err).Msg("could not add the station")

		return nil
	}

	return m.view.radio.load()
}

// openWelcome opens the first run's Welcome dialog when the options ask for it and the model
// can keep what it picks, with the folder the options offer and the theme the screen shows.
//
// Parameters:
//   - ctx: the context the dialog's counts derive from.
func (m *Model) openWelcome(ctx context.Context) {
	if !m.opts.Welcome || m.opts.Setup == nil {
		return
	}

	var store settingSetter

	if m.opts.Settings != nil {
		store = m.opts.Settings
	}

	m.view.welcome = newWelcome(&welcomeDeps{
		parent: ctx, setup: m.opts.Setup, store: store, apply: m.applyTheme, run: m.run, folder: m.opts.Folder,
		kept: themePick{name: m.opts.Theme, mode: m.opts.Appearance}, themes: m.opts.Themes, detected: m.detected,
	})
}

// welcomeKey hands a key press to the Welcome dialog and does what it asks: open the Add
// Navidrome / Subsonic or Add station dialog over it, or close it.
//
// Parameters:
//   - key: the key press.
//   - text: the text the key types, or "".
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
func (m *Model) welcomeKey(key, text string) tea.Cmd {
	return m.welcomeAct(m.view.welcome.key(key, text))
}

// welcomeAct does what the Welcome dialog asks after a key press or a click: open the Add
// Navidrome / Subsonic or Add station dialog over it, or close it.
//
// Parameters:
//   - cmd: the command the key or click started, or nil.
//   - action: what the dialog asks of the model.
//
// Returns:
//   - tea.Cmd: cmd.
func (m *Model) welcomeAct(cmd tea.Cmd, action welcomeAction) tea.Cmd {
	switch action {
	case welcomeOpensJellyfin:
		return tea.Batch(cmd, m.withSecrets(serverFlow{form: nil, key: "", kind: flowJellyfin}))
	case welcomeOpensNavidrome:
		return tea.Batch(cmd, m.withSecrets(serverFlow{form: nil, key: "", kind: flowNavidrome}))
	case welcomeOpensPlex:
		return tea.Batch(cmd, m.withSecrets(serverFlow{form: nil, key: "", kind: flowPlex}))
	case welcomeOpensStation:
		m.openDialog(newStationDialog(m.opts.Setup, m.run))
	case welcomeCloses:
		m.view.welcome = nil
	case welcomeStays:
		// The dialog stays as it is.
	default:
		// Every action is listed above.
	}

	return cmd
}
