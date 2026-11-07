// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"fmt"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/audio/ffmpeg"
	"github.com/nicholas-fedor/gofi/internal/changes"
	"github.com/nicholas-fedor/gofi/internal/desktop/platform"
	"github.com/nicholas-fedor/gofi/internal/dirs"
	"github.com/nicholas-fedor/gofi/internal/doctor"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/history"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/library/stations/directory"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/artwork"
	accountdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/account"
	keyringdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/keyring"
	stationdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/station"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/stationimport"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/live"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/radio"
	settingsview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/settings"
	sourcesview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/sources"
)

// StationEditor adds, changes and removes the radio stations the Radio view lists, and reads the
// playlists its Import dialog names. Its calls run outside the update loop.
type StationEditor interface {
	// AddStation adds a station with the details known of it.
	AddStation(ctx context.Context, name, rawURL string, details stations.Details) (stations.Station, error)
	// UpdateStation changes the name, the stream URL, the genre and the country of the station
	// with name.
	UpdateStation(ctx context.Context, name string, change stations.Change) (stations.Station, error)
	// RemoveStation removes the station with name.
	RemoveStation(ctx context.Context, name string) error
	// ReadPlaylist reads the stations of the M3U or PLS playlist at path, which may start with ~.
	ReadPlaylist(ctx context.Context, path string) ([]stations.Entry, error)
	// ImportStations adds the stations of a playlist, leaving out each whose name a station has.
	ImportStations(ctx context.Context, entries []stations.Entry) (stations.Tally, error)
	// Find returns the station the user keeps with an ID, as a play or a favorite names it.
	Find(ctx context.Context, ref string) (stations.Station, error)
	// Keep returns the station the user added with a stream address, adding it first when the
	// stations do not hold it.
	Keep(ctx context.Context, entry *stations.Entry, details stations.Details) (stations.Station, error)
}

// LibrarySetup keeps the music folders the first run picks, which it counts and scans. Its calls
// run outside the update loop.
type LibrarySetup interface {
	// CountFiles counts the audio files a scan of folders would read.
	CountFiles(ctx context.Context, folders []string) (source.FileCount, error)
	// KeepFolders records folders as the music folders.
	KeepFolders(ctx context.Context, folders []string) error
	// Scan indexes the music folders.
	Scan(ctx context.Context) (source.ScanResult, error)
}

// MusicLibrary keeps the music folders. It reads them for the Sources view. It keeps, counts and
// scans the folders the first run picks. Its calls run outside the update loop.
type MusicLibrary interface {
	LibrarySetup

	// Folders reads the music folders.
	Folders(ctx context.Context) ([]string, error)
}

// YouTubeTools checks yt-dlp and finds the browsers yt-dlp reads cookies from, for the YouTube
// dialogs.
type YouTubeTools = accountdialog.Tools

// SettingsHooks are what the Settings view reaches beyond the settings themselves. Each is nil,
// or the zero value, for a model that has none, whose rows then show or do nothing.
type SettingsHooks struct {
	// Scanner scans the music folders for Rescan now.
	Scanner LibraryScanner
	// Scrobble links and unlinks ListenBrainz and Last.fm, and reads how they are linked.
	Scrobble ScrobbleLinker
	// Terminals finds the terminals the Terminal picker offers, or is nil to offer none.
	Terminals settingsview.TerminalFinder
	// Desktop checks the desktop's notification service, as gofi doctor does.
	Desktop doctor.DesktopProbe
	// Dirs are gofi's directories, whose themes directory holds the themes the user imported.
	Dirs dirs.Dirs
	// Platform is what the system supports, which decides the Desktop section's rows. Its zero
	// value supports nothing.
	Platform platform.Features
}

// ThemeKeeper reads the theme files the Import theme dialog names. It keeps the themes it imports
// and the themes the theme editor saves, and writes the themes the Settings view exports. It reads
// the themes directory again for a ui.theme the TUI does not know. Its calls run outside the update
// loop.
type ThemeKeeper interface {
	// ReadTheme reads a theme file for import, with an ID and a name no theme of taken has.
	ReadTheme(ctx context.Context, path string, taken []*theme.Theme) (*theme.Imported, error)
	// KeepTheme keeps an imported theme, so the theme picker lists it from now on.
	KeepTheme(ctx context.Context, th *theme.Theme) error
	// CreateTheme keeps a theme the theme editor made, in a new file, and returns the file's
	// path.
	CreateTheme(ctx context.Context, th *theme.Theme) (string, error)
	// ReplaceTheme keeps a theme the theme editor changed, over its own file, and returns the
	// file's path.
	ReplaceTheme(ctx context.Context, th *theme.Theme) (string, error)
	// ExportTheme writes a theme as gofi TOML, as gofi theme export does, and returns the path
	// of the file.
	ExportTheme(ctx context.Context, th *theme.Theme) (string, error)
	// LoadThemes reads the themes the themes directory keeps, such as one gofi theme import kept
	// while the TUI runs.
	LoadThemes(ctx context.Context) ([]*theme.Theme, error)
}

// ScrobbleLinker links ListenBrainz and Last.fm for the Settings view, and unlinks them, as the
// gofi scrobble commands do. Its calls run outside the update loop. Credentials go only to the
// secrets store, through the scrobble package's own link function.
type ScrobbleLinker interface {
	// ScrobbleStatuses reports each service's link, account and queued plays.
	ScrobbleStatuses(ctx context.Context) ([]scrobble.Status, error)
	// Begin starts a sign-in to a service with one of its methods.
	Begin(ctx context.Context, service, method string, in *signin.Inputs) (signin.Flow, error)
	// Link waits for the rest of a sign-in to a service, stores it and returns the account.
	Link(ctx context.Context, service string, flow signin.Flow) (string, error)
	// UnlinkScrobble removes a service's credentials, its link and its queued plays.
	UnlinkScrobble(ctx context.Context, service string) error
}

// LibraryScanner scans the music folders of the running gofi, as gofi local scan does over
// the socket, and tells the TUI how far the scan has come. Its calls run outside the update
// loop.
type LibraryScanner interface {
	// ScanLibrary indexes the music folders unless a scan runs already.
	ScanLibrary(ctx context.Context, progress func(found, total int)) (source.ScanResult, error)
}

// SourceList lists the sources gofi plays from, kept current as the user adds, edits and removes
// them, as [source.Registry] does.
type SourceList interface {
	// All returns the sources: the local files first, then the others by name.
	All() []source.Connection
	// Subscribe follows the sources: the channel receives what the registry lists now, then
	// after each change, until ctx ends.
	Subscribe(ctx context.Context) <-chan source.Listing
}

// ChangeSubscriber follows the changes made outside the TUI, as [changes.Bus] does.
type ChangeSubscriber interface {
	// Subscribe delivers the changes until ctx ends, then closes the channel.
	Subscribe(ctx context.Context) <-chan changes.Change
}

// RadioOptions configures the Radio view's listing, its dialogs and Browse.
type RadioOptions struct {
	// Stations adds, changes, removes and imports the stations the Radio view lists, and adds
	// the station the first run asks for. Without it, the Radio view opens none of its dialogs.
	Stations StationEditor
	// Listing lists the stations the Radio view shows. Without it, the Radio view lists none.
	Listing radio.StationLister
	// Directory is radio-browser.info, which Browse asks once it opens. Without it, the Radio
	// view offers no Browse.
	Directory radio.Directory
	// Picks remembers the stations played from Browse, so their starts tell the directory, or is
	// nil.
	Picks radio.Noter
}

// Options are what the TUI works with, and [New] builds the model from them. They carry the sources
// startup connected and the keepers of what gofi keeps. The settings, the store, the directories in
// Hooks, the accounts, the backend reader and the music library are required. Every other interface
// is nil for a TUI that has none, whose views then offer nothing for it.
type Options struct {
	// Log receives errors.
	Log zerolog.Logger
	// Radio holds what the Radio view lists and its dialogs and Browse work with.
	Radio RadioOptions
	// Accounts lists, removes and puts in search the sources the Sources view lists.
	Accounts sourcesview.Accounts
	// Backend reads where credentials are kept, which the Sources view names.
	Backend sourcesview.Backend
	// Library reads the music folders the Sources view names, and keeps, counts and scans the
	// folders the first run picks.
	Library MusicLibrary
	// SignIn serves the add, sign-in and Edit dialogs. It signs in to the sources they ask for and
	// adds them. It also signs in to them again and edits them.
	SignIn accountdialog.Accounts
	// YouTube checks yt-dlp and finds the browsers for the YouTube dialogs.
	YouTube YouTubeTools
	// Secrets opens the secrets store before a flow that keeps credentials opens.
	Secrets keyringdialog.Keeper
	// ThemeFiles reads the theme files the Import theme dialog names and keeps the themes it
	// imports.
	ThemeFiles ThemeKeeper
	// Covers loads the album covers the art tiles draw.
	Covers artwork.CoverLoader
	// Sources are the sources gofi plays from, which the TUI lists as each attach starts it.
	Sources SourceList
	// Events are the changes made outside the TUI, which the model follows for its lifetime, or
	// nil to follow none.
	Events ChangeSubscriber
	// FFmpeg is the ffmpeg decoder, or nil when ffmpeg is not installed, which the Radio view
	// shows for the stations only ffmpeg decodes.
	FFmpeg *ffmpeg.Decoder
	// Settings hold the ui settings the TUI starts with and follows, and keep what the Settings
	// view and the first run change.
	Settings *settings.Settings
	// Playlists keeps gofi's own playlists, which the Playlists view lists first.
	Playlists *playlists.Library
	// Favorites keeps the favorites, which the views mark and the Playlists view lists.
	Favorites *favorites.Library
	// History keeps the plays, which the Playlists view lists as Recently played.
	History *history.Log
	// Stop stops gofi serve, which the quit keys of an attached TUI call, or is nil when the TUI
	// is gofi itself and quitting it is quitting gofi.
	Stop func()
	// Hooks are what the Settings view reaches beyond the settings themselves.
	Hooks SettingsHooks
}

// The stations library keeps the stations the Radio view changes. The first run's setup adds the
// stations of the Add station dialog, and the editor those of Browse and of the station dialogs.
var (
	_ StationEditor          = (*stations.Library)(nil)
	_ stationdialog.Stations = StationEditor(nil)
	_ stationimport.Importer = StationEditor(nil)
	_ radio.Adder            = StationEditor(nil)
)

// These types implement the TUI's interfaces and those of its views:
//   - the radio-browser.info client finds the stations.
//   - the picks count their plays.
//   - the stations library lists them.
//   - the favorites library marks the favorite stations.
//   - the themes directory keeps the imported themes.
//   - the linker links the scrobbling services.
//   - the managers of each kind of server serve its dialogs.
//   - the changes bus delivers the changes made outside the TUI.
//
// The art cache, the session and the indexer are checked where app hands them in, so the TUI
// imports none of them.
var (
	_ radio.Directory        = (*directory.Client)(nil)
	_ radio.Noter            = (*stations.Picks)(nil)
	_ radio.StationLister    = (*stations.Library)(nil)
	_ radio.StationFavorites = (*favorites.Library)(nil)
	_ sourcesview.Accounts   = (*accounts.Manager)(nil)
	_ ThemeKeeper            = theme.Keeper{}
	_ ScrobbleLinker         = (*scrobble.Linker)(nil)
	_ accountdialog.Accounts = (*accounts.Manager)(nil)
	_ ChangeSubscriber       = (*changes.Bus)(nil)
)

// New returns the root model of the TUI. It reads the ui settings, the themes the user imported and
// whether the first run shows. It lists the local files and the sources startup connected. It
// follows the settings from before it reads them, so [Run] forwards every later change. Controller
// calls run with ctx, outside the update loop, and the requests made of the sources run under
// contexts derived from it.
//
// Parameters:
//   - ctx: the context controller calls run with, the root of the source requests, and the
//     lifetime of the settings' change signal.
//   - ctrl: the controller the model drives.
//   - opts: the sources, the keepers and the settings.
//
// Returns:
//   - *Model: the model, which shows the first run when gofi has no music folders and no
//     servers.
//   - error: the theme or settings failure.
func New(ctx context.Context, ctrl Controls, opts *Options) (*Model, error) {
	// The TUI follows every setting, since the Settings view shows the value of each.
	settingChanges := opts.Settings.Changes(ctx)

	themes, err := theme.LoadAll(opts.Hooks.Dirs.Themes())
	if themes == nil {
		return nil, fmt.Errorf("load themes: %w", err)
	}

	if err != nil {
		opts.Log.Warn().Err(err).Msg("some imported themes did not load")
	}

	ui, err := opts.Settings.Interface(ctx)
	if err != nil {
		return nil, err //nolint:wrapcheck // settings errors already say what failed.
	}

	// A ui.q that cannot be read leaves q closing the TUI.
	qQuits, err := live.ReadQuits(ctx, opts.Settings)
	if err != nil {
		opts.Log.Warn().Err(err).Msg("could not read what q does")
	}

	listed := opts.Sources.All()
	live.ApplyLocalSearch(ctx, listed, opts.Settings, &opts.Log)

	// The first run shows only while gofi has no servers, the local files alone listed.
	welcome := false
	if len(listed) <= 1 {
		welcome, err = opts.Settings.FirstRunDue(ctx)
		if err != nil {
			return nil, err //nolint:wrapcheck // settings errors already say what failed.
		}
	}

	cfg := &modelOptions{
		Options: *opts,
		Theme:   ui.Theme, Appearance: ui.Appearance, Folder: format.HomePath(dirs.Music()), CoverArt: ui.CoverArt,
		Listed: listed, Themes: themes, Mouse: ui.Mouse, Welcome: welcome, QQuits: qQuits,
		Admin: newSourcesAdmin(opts), Setup: opts.Library,
	}

	model := newModel(ctx, ctrl, cfg)

	model.changes = settingChanges
	model.listings = opts.Sources.Subscribe(ctx)

	if opts.Events != nil {
		model.events = opts.Events.Subscribe(ctx)
	}

	return model, nil
}
