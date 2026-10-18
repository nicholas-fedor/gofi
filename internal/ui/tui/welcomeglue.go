// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/sources/local"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	welcomedialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/welcome"
	settingsview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/settings"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// LibrarySetup keeps the music folders the first run picks, which it counts and scans. Its calls
// run outside the update loop.
type LibrarySetup interface {
	// CountFiles counts the audio files a scan of folders would read.
	CountFiles(ctx context.Context, folders []string) (local.FileCount, error)
	// KeepFolders records folders as the music folders.
	KeepFolders(ctx context.Context, folders []string) error
	// Scan indexes the music folders.
	Scan(ctx context.Context) (local.Result, error)
}

// MusicLibrary keeps the music folders: it reads them for the Sources view, and keeps, counts
// and scans the folders the first run picks. Its calls run outside the update loop.
type MusicLibrary interface {
	LibrarySetup

	// Folders reads the music folders.
	Folders(ctx context.Context) ([]string, error)
}

// libraryScannedMsg delivers the outcome of a scan of the music folders: the one the first run
// starts after keeping them, the one gofi library scan asks for, or a rescan the running gofi
// starts itself.
type libraryScannedMsg struct {
	// err is the failure, or nil.
	err error
	// changed reports whether the scan added, changed or removed a track, which the local
	// files' listings and count then show.
	changed bool
}

// welcomeDismissedMsg delivers the outcome of recording the first run dismissed.
type welcomeDismissedMsg struct {
	// err is the failure, or nil.
	err error
}

// Settings the first run reads.
const (
	// firstRunSetting records whether the first run shows, until Skip or Start turns it off.
	firstRunSetting = "ui.first_run"
	// libraryPathsKey lists the music folders.
	libraryPathsKey = "library.paths"
)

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

	return m.view.welcome.Count()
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

// openWelcome opens the first run's Welcome dialog when the options ask for it and the model
// can keep what it picks, with the folder the options offer and the theme the screen shows. A
// model without settings keeps the theme and the dismissal for the session only.
//
// Parameters:
//   - ctx: the context the dialog's counts derive from.
func (m *Model) openWelcome(ctx context.Context) {
	if !m.opts.Welcome || m.opts.Setup == nil {
		return
	}

	resolver := &theme.Resolver{Themes: m.opts.Themes, Detected: m.detected}
	deps := welcomedialog.Deps{
		Parent: ctx, Count: m.opts.Setup.CountFiles, Apply: m.applyTheme, Resolve: resolver.Resolve,
		Keep: m.keepFolders, KeepTheme: nil, Dismiss: nil, Folder: m.opts.Folder,
		Kept: theme.Pick{Name: m.opts.Theme, Mode: m.opts.Appearance}, Appearances: welcomeAppearances(),
	}

	if m.opts.Settings != nil {
		deps.KeepTheme, deps.Dismiss = m.keepWelcomeTheme, m.dismissWelcome
	}

	m.view.welcome = welcomedialog.New(&deps)
}

// welcomeAppearances returns the choices of the Welcome dialog's appearance row, as the Settings
// view's appearance choice names them.
//
// Returns:
//   - []welcomedialog.Appearance: Auto, Dark and Light.
func welcomeAppearances() []welcomedialog.Appearance {
	appearances := make([]welcomedialog.Appearance, 0, len(theme.Modes()))

	for _, mode := range theme.Modes() {
		appearances = append(appearances, welcomedialog.Appearance{Mode: mode, Label: form.AppearanceLabel(mode)})
	}

	return appearances
}

// dismissWelcome records in ui.first_run that the first run was dismissed, so it shows at no
// later start until the setting is reset.
//
// Returns:
//   - tea.Cmd: the write, which delivers a welcomeDismissedMsg.
func (m *Model) dismissWelcome() tea.Cmd {
	var store settingsview.Setter = m.opts.Settings

	return m.run(func(ctx context.Context) tea.Msg {
		_, err := store.Set(ctx, firstRunSetting, []string{"false"})
		if err != nil {
			err = fmt.Errorf("set %s: %w", firstRunSetting, err)
		}

		return welcomeDismissedMsg{err: err}
	})
}

// keepFolders keeps the folders the first run picked as the music folders and scans them.
//
// Parameters:
//   - folders: the folders.
//
// Returns:
//   - tea.Cmd: the work, which delivers a libraryScannedMsg.
func (m *Model) keepFolders(folders []string) tea.Cmd {
	setup := m.opts.Setup

	return m.run(func(ctx context.Context) tea.Msg {
		err := setup.KeepFolders(ctx, folders)
		if err != nil {
			return libraryScannedMsg{err: err, changed: false}
		}

		_, err = setup.Scan(ctx)

		return libraryScannedMsg{err: err, changed: err == nil}
	})
}

// keepWelcomeTheme keeps the theme the first run picked in the settings.
//
// Parameters:
//   - pick: the theme and appearance.
//
// Returns:
//   - tea.Cmd: the writes, which deliver a settingsSavedMsg.
func (m *Model) keepWelcomeTheme(pick theme.Pick) tea.Cmd {
	var store settingsview.Setter = m.opts.Settings

	return m.run(func(ctx context.Context) tea.Msg {
		return settingsSavedMsg{err: savePick(ctx, store, pick)}
	})
}

// welcomeKey hands a key press to the Welcome dialog and does what it asks: open the Add
// Jellyfin, Add Navidrome / Subsonic, Link Plex or Add station dialog over it, or close it.
//
// Parameters:
//   - key: the key press.
//   - text: the text the key types, or "".
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
func (m *Model) welcomeKey(key, text string) tea.Cmd {
	return m.welcomeAct(m.view.welcome.Key(key, text))
}

// welcomeAct does what the Welcome dialog asks after a key press or a click: open the Add
// Jellyfin, Add Navidrome / Subsonic, Link Plex or Add station dialog over it, or close it.
//
// Parameters:
//   - cmd: the command the key or click started, or nil.
//   - action: what the dialog asks of the model.
//
// Returns:
//   - tea.Cmd: cmd, with the command the dialog it opens starts.
func (m *Model) welcomeAct(cmd tea.Cmd, action welcomedialog.Action) tea.Cmd {
	switch action {
	case welcomedialog.OpensJellyfin:
		return tea.Batch(cmd, m.withSecrets(serverFlow{form: nil, key: "", kind: flowJellyfin}))
	case welcomedialog.OpensNavidrome:
		return tea.Batch(cmd, m.withSecrets(serverFlow{form: nil, key: "", kind: flowNavidrome}))
	case welcomedialog.OpensPlex:
		return tea.Batch(cmd, m.withSecrets(serverFlow{form: nil, key: "", kind: flowPlex}))
	case welcomedialog.OpensStation:
		m.openAddStation(m.opts.Radio.Stations)
	case welcomedialog.Closes:
		m.view.welcome = nil
	case welcomedialog.Stays:
		// The dialog stays as it is.
	default:
		// Every action is listed above.
	}

	return cmd
}

// welcomeClick hands a click to the Welcome dialog when it hit one of the dialog's controls,
// which focuses the control, and presses it when it is not a folder, as enter does.
//
// Parameters:
//   - tag: the tag of the zone the click hit.
//
// Returns:
//   - tea.Cmd: the command the press starts, or nil.
//   - bool: whether the zone is a control of the Welcome dialog.
func (m *Model) welcomeClick(tag any) (tea.Cmd, bool) {
	zone, ok := tag.(welcomedialog.Zone)
	if !ok {
		return nil, false
	}

	if m.view.welcome == nil {
		return nil, true
	}

	return m.welcomeAct(m.view.welcome.Click(zone.Index)), true
}
