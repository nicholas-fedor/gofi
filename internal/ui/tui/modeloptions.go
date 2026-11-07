// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/source"
	welcomedialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/welcome"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/foundations/theme"
	sourcesview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/sources"
)

// modelOptions configures a new model: the options the TUI was given, what [New] read as the TUI
// starts, and the narrow views of the options the Sources view and the first run take.
type modelOptions struct { // betteralign:ignore // The embedded options come first, as embeddedstructfieldcheck asks.
	Options
	startState

	// Admin changes the sources the Sources view lists and reads the details its cards show.
	Admin sourceAdmin
	// Setup keeps the music folders the first run picks. A model without one shows no first
	// run.
	Setup welcomedialog.Setup
}

// sourceAdmin is what the Sources view changes the sources through and reads the details of its
// cards from: the accounts, where credentials are kept and the music folders.
type sourceAdmin interface {
	sourcesview.Accounts
	sourcesview.Backend
	sourcesview.Folders
}

// sourceAccounts is the Sources view's accounts under a name apart from their Accounts method, so
// an admin can embed them.
type sourceAccounts = sourcesview.Accounts

// sourceBackend is the Sources view's reader of where credentials are kept under a name apart
// from its Backend method, so an admin can embed it.
type sourceBackend = sourcesview.Backend

// sourcesAdmin is the options' accounts, reader of where credentials are kept and music library,
// as the Sources view takes them.
type sourcesAdmin struct {
	sourceAccounts
	sourceBackend
	MusicLibrary
}

// startState is what [New] reads of the settings and the sources as the TUI starts.
type startState struct {
	// Theme is the ui.theme setting.
	Theme string
	// Appearance is the ui.appearance setting: auto, dark or light.
	Appearance string
	// Folder is the folder the first run offers, such as ~/Music, or "".
	Folder string
	// CoverArt is the ui.cover_art setting: auto, kitty, sixel or blocks.
	CoverArt string
	// Listed are the sources the TUI browses, in display order: the local files first, then the
	// servers by name. The first one is active at startup.
	Listed []source.Connection
	// Themes are the themes to choose from.
	Themes []*theme.Theme
	// Mouse is the ui.mouse setting: whether gofi takes the mouse, which it then hears in cell
	// motion mode. Off, the terminal keeps the mouse for its own selection.
	Mouse bool
	// Welcome shows the first run's Welcome dialog at startup, for a gofi with no music
	// folders and no servers whose first run was not dismissed.
	Welcome bool
	// QQuits is the ui.q setting as the TUI starts: whether q quits gofi serve rather than
	// closing the TUI.
	QQuits bool
}

// newSourcesAdmin returns the options' accounts, reader of where credentials are kept and music
// library as the Sources view takes them.
//
// Parameters:
//   - opts: the options.
//
// Returns:
//   - sourcesAdmin: the admin.
func newSourcesAdmin(opts *Options) sourcesAdmin {
	return sourcesAdmin{sourceAccounts: opts.Accounts, sourceBackend: opts.Backend, MusicLibrary: opts.Library}
}
