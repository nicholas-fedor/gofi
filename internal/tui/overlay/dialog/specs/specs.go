// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package specs

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/library/history"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/settings"
	youtubelogin "github.com/nicholas-fedor/gofi/internal/source/youtube/login"
	"github.com/nicholas-fedor/gofi/internal/sourcelist"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme/importer"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	accountdialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/call"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/link"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/youtube"
	confirmdialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/confirm"
	detailsdialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/details"
	equalizerdialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/equalizer"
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

// Deps is what the dialogs open over: the libraries and stores they change, the accounts they sign
// in to, the themes, and what the first run previews and keeps with.
type Deps struct {
	// Stations keeps the stations the station dialogs add, edit, and import, or is nil.
	Stations interface {
		stationdialog.Stations
		stationimport.Importer
	}
	// Secrets opens the secrets store before a flow that keeps credentials opens, or is nil.
	Secrets keyringdialog.Keeper
	// Scrobble links ListenBrainz and Last.fm.
	Scrobble link.Linker
	// Accounts serves the add, sign-in, and Edit dialogs.
	Accounts call.Accounts
	// ThemeFiles keeps the themes imported through the Import theme dialog and the theme editor's saves,
	// or is nil.
	ThemeFiles interface {
		themeeditordialog.Keeper
		themeimportdialog.Keeper
	}
	// Setup keeps, counts, and scans the folders the first run picks, or is nil.
	Setup welcomedialog.Setup
	// Playlists keeps gofi's own playlists, which the playlist dialogs use by name, or is nil for a
	// TUI without playlists.
	Playlists *playlists.Library
	// Refused reports whether a flow is refused, for which the secrets store is then not asked.
	Refused func() bool
	// Logins returns the YouTube login of a source by key.
	Logins func(key string) (youtubelogin.Login, bool)
	// Tools checks yt-dlp and finds the browsers for the YouTube dialogs.
	Tools *youtube.Tools
	// Listed reports whether gofi lists a source by key.
	Listed func(key string) bool
	// Themes returns the themes the TUI paints with.
	Themes func() []*theme.Theme
	// ReadTheme reads the theme files picked in the Import theme dialog, or is nil.
	ReadTheme func(ctx context.Context, path string, taken []*theme.Theme) (*importer.Imported, error)
	// Repaint repaints the screen, which paints in the draft while the theme editor is open.
	Repaint func()
	// Settings keeps the first run's dismissal and theme, or is nil.
	Settings *settings.Settings
	// Apply previews a theme and appearance.
	Apply func(name, mode string)
	// KeepTheme keeps a pick in Settings.
	KeepTheme func(pick theme.Pick) tea.Cmd
	// Kept returns the pick stored in the settings.
	Kept func() theme.Pick
	// History counts the plays gofi heard for the Details dialog, or is nil for a TUI without
	// history.
	History *history.Log
	// Sources finds a track's source, whose server counts its plays, or is nil.
	Sources *sourcelist.Follower
	// Folder is the music folder the first run offers.
	Folder string
	// Detected is the terminal appearance, which the first run resolves the auto appearance with.
	Detected theme.Appearance
}

// List returns the spec of every dialog, each opened over the dialogs' runtime: the secrets gate
// and the confirmation, then the dialogs of the themes, the sources, the scrobbling services, the
// music folders, the playlists, the stations, and the equalizer, and the first run's Welcome
// dialog.
//
// Parameters:
//   - deps: what the dialogs open over.
//
// Returns:
//   - []dialog.Spec: the specs.
func List(deps *Deps) []dialog.Spec {
	// The spec must receive a nil library as no library at all.
	var names playlistname.Library

	if deps.Playlists != nil {
		names = deps.Playlists
	}

	// The specs must receive a nil editor as no stations at all.
	var kept stationdialog.Stations

	var imports stationimport.Importer

	if deps.Stations != nil {
		kept, imports = deps.Stations, deps.Stations
	}

	// The Details dialog must receive a nil history or source list as none at all.
	counts := detailsdialog.Deps{History: nil, Sources: nil}

	if deps.History != nil {
		counts.History = deps.History
	}

	if deps.Sources != nil {
		counts.Sources = deps.Sources
	}

	// The Equalizer dialog must receive nil settings as none at all.
	var equalizing equalizerdialog.Settings

	if deps.Settings != nil {
		equalizing = deps.Settings
	}

	gate := keyringdialog.Deps{Keeper: deps.Secrets, Refused: deps.Refused}

	accounts := accountdialog.Deps{
		Parent: nil, Accounts: deps.Accounts, Logins: deps.Logins, Tools: deps.Tools, Target: nil,
		Listed: deps.Listed, Run: nil, Now: nil,
	}

	resolver := &theme.Resolver{Themes: deps.Themes(), Detected: deps.Detected}
	welcome := welcomedialog.Deps{
		Setup: deps.Setup, Settings: nil, Apply: deps.Apply, Resolve: resolver.Resolve, KeepTheme: nil,
		Kept: deps.Kept, Folder: deps.Folder,
	}

	return []dialog.Spec{
		keyringdialog.Spec(gate), confirmdialog.Spec(), detailsdialog.Spec(counts),
		themeeditordialog.Spec(deps.ThemeFiles, deps.Repaint, deps.Themes),
		themeimportdialog.Spec(deps.ThemeFiles, deps.ReadTheme, deps.Themes),
		accountdialog.Spec(accounts), lastfmdialog.Spec(deps.Scrobble), listenbrainzdialog.Spec(deps.Scrobble),
		folderdialog.Spec(), playlistname.Spec(names), stationdialog.Spec(kept), stationimport.Spec(imports),
		equalizerdialog.Spec(equalizing),
		welcomedialog.Spec(welcomedialog.DepsFor(welcome, deps.Settings, deps.KeepTheme)),
	}
}
