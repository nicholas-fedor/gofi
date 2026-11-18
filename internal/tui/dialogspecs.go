// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	accountdialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account"
	confirmdialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/confirm"
	folderdialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/folder"
	keyringdialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/keyring"
	lastfmdialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/lastfm"
	listenbrainzdialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/listenbrainz"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/playlistname"
	stationdialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/station"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/stationimport"
	themeeditordialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/themeeditor"
	themeimportdialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/themeimport"
	welcomedialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/welcome"
)

// beneath is a dialog that shows in place of the open tab and the Settings view, beneath the other
// dialogs, such as the first run's Welcome dialog. The other dialogs open over it and close back
// to it.
type beneath interface {
	// Beneath marks the dialog.
	Beneath()
}

// Copy of the toast of a dialog the window is too small for, from the theme toasts legend.
const (
	// tooSmallTitle says how large a window a dialog needs, as in Theme editor needs 120×28.
	tooSmallTitle = "%s needs %d×%d"
	// windowSizeBody says how large the window is, as in This window is 80×24.
	windowSizeBody = "This window is %d×%d"
)

// viewDialogs returns the specs of the dialogs whose packages own them, each opened over the
// dialogs' runtime: the secrets gate and the confirmation, then the dialogs of the themes, the
// sources, the scrobbling services, the music folders, the playlists and the stations, and the
// first run's Welcome dialog.
//
// Returns:
//   - []dialog.Spec: the specs.
func (m *Model) viewDialogs() []dialog.Spec {
	// A nil library must reach the spec as no library at all.
	var names playlistname.Library

	if m.opts.Playlists != nil {
		names = m.opts.Playlists
	}

	// A nil editor must reach the specs as no stations at all.
	var kept stationdialog.Stations

	var importer stationimport.Importer

	if editor := m.opts.Radio.Stations; editor != nil {
		kept, importer = editor, editor
	}

	gate := keyringdialog.Deps{Keeper: m.opts.Secrets, Refused: m.refuseFlow}

	linker := m.opts.Hooks.Scrobble

	accounts := accountdialog.Deps{
		Parent: nil, Accounts: m.opts.SignIn, Logins: m.view.sources.YouTubeLogin, Tools: &m.opts.YouTube,
		Target: nil, Listed: func(key string) bool {
			_, ok := m.follower.ByKey(key)

			return ok
		},
		Run: nil, Now: nil,
	}

	themes := func() []*theme.Theme { return m.opts.Themes }

	return []dialog.Spec{
		keyringdialog.Spec(gate), confirmdialog.Spec(),
		themeeditordialog.Spec(m.opts.ThemeFiles, m.repaint, themes),
		themeimportdialog.Spec(m.opts.ThemeFiles, m.opts.ReadTheme, themes),
		accountdialog.Spec(accounts), lastfmdialog.Spec(linker), listenbrainzdialog.Spec(linker),
		folderdialog.Spec(), playlistname.Spec(names), stationdialog.Spec(kept), stationimport.Spec(importer),
		welcomedialog.Spec(m.firstRun()),
	}
}

// firstRun returns what the first run's Welcome dialog counts, previews and keeps with. It keeps
// the dismissal and the theme for the session only while the model has no settings.
//
// Returns:
//   - *welcomedialog.Deps: the dialog's deps.
func (m *Model) firstRun() *welcomedialog.Deps {
	resolver := &theme.Resolver{Themes: m.opts.Themes, Detected: m.detected}
	deps := &welcomedialog.Deps{
		Setup: m.opts.Setup, Settings: nil, Apply: m.applyTheme, Resolve: resolver.Resolve, KeepTheme: nil,
		Kept: func() theme.Pick { return m.held }, Folder: m.opts.Folder,
	}

	if m.opts.Settings != nil {
		deps.Settings, deps.KeepTheme = m.opts.Settings, m.keepPick
	}

	return deps
}

// dialogRuntime returns the runtime the dialogs run their work under: the TUI's context, its way
// of running work outside the update loop and its clock.
//
// Returns:
//   - *dialog.Runtime: the runtime.
func (m *Model) dialogRuntime() *dialog.Runtime {
	return &dialog.Runtime{Ctx: m.ctx, Run: m.run, Now: m.view.now}
}

// dialogLand takes in an outcome of the dialogs whose packages own them, whether the dialog still
// shows or not.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command the outcome starts, or nil.
//   - bool: whether the message was such an outcome.
func (m *Model) dialogLand(msg tea.Msg) (tea.Cmd, bool) {
	for _, spec := range m.viewDialogs() {
		if spec.Land == nil {
			continue
		}

		if cmd, ok := spec.Land(m.dialogRuntime(), msg); ok {
			return cmd, true
		}
	}

	return nil, false
}

// dialogAsk opens the dialog a view's message asks for. A dialog beneath the others shows in
// place of the open tab and the Settings view, which it closes. A dialog that shows only in the
// full layout opens in no smaller window, and a warning toast says how large the window must be.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command the dialog starts as it opens, or nil.
//   - bool: whether the message asked for a dialog.
func (m *Model) dialogAsk(msg tea.Msg) (tea.Cmd, bool) {
	for _, spec := range m.viewDialogs() {
		opened, cmd, ok := spec.Open(m.dialogRuntime(), msg)
		if !ok {
			continue
		}

		if opened == nil {
			return cmd, true
		}

		if _, under := opened.(beneath); under {
			m.closeSettings()
			m.closeWelcome()

			m.view.welcome = opened

			return cmd, true
		}

		if full, ok := opened.(dialog.FullOnly); ok && layout.For(m.width, m.height) != layout.Full {
			opened.Release()

			title := fmt.Sprintf(tooSmallTitle, full.FullOnly(), layout.FullMinWidth, layout.FullMinHeight)

			return m.view.toasts.Push(ask.Warning, title, fmt.Sprintf(windowSizeBody, m.width, m.height)), true
		}

		if !m.openDialog(opened) {
			return nil, true
		}

		return cmd, true
	}

	return nil, false
}
