// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"fmt"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/audio/ffmpeg"
	"github.com/nicholas-fedor/gofi/internal/audio/output"
	"github.com/nicholas-fedor/gofi/internal/changes"
	"github.com/nicholas-fedor/gofi/internal/covers"
	"github.com/nicholas-fedor/gofi/internal/desktop/platform"
	"github.com/nicholas-fedor/gofi/internal/dirs"
	"github.com/nicholas-fedor/gofi/internal/doctor"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/history"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/library/stations/directory"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/source/local/scan"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/artwork"
	accountdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/account"
	settingsview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/settings"
)

// StationDirectory finds stations in radio-browser.info for the Radio view's Browse. Its calls
// run outside the update loop.
type StationDirectory interface {
	// Search returns the working stations that match query.
	Search(ctx context.Context, query *directory.Query) ([]directory.Station, error)
	// Tags returns the tags with the most working stations.
	Tags(ctx context.Context) ([]directory.Count, error)
	// Countries returns the countries with working stations.
	Countries(ctx context.Context) ([]directory.Count, error)
	// Languages returns the languages working stations speak.
	Languages(ctx context.Context) ([]directory.Count, error)
}

// ClickNoter remembers the radio-browser.info ID of a station played straight from Browse, so
// its start tells the directory, as the start of a station added from there does.
type ClickNoter interface {
	// Note remembers the ID of the station a stream URL plays.
	Note(rawURL, id string)
}

// StationLister lists the stations the Radio view shows. Its calls run outside the update loop.
type StationLister interface {
	// Stations returns every station by name.
	Stations(ctx context.Context) ([]stations.Station, error)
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

// ThemeKeeper reads the theme files the Import theme dialog names, keeps the themes it imports
// and the themes the theme editor saves, writes the themes the Settings view exports, and reads
// the themes directory again for a ui.theme the TUI does not know. Its calls run outside the
// update loop.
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
// secrets store, through the scrobble package's own link functions.
type ScrobbleLinker interface {
	// ScrobbleStatuses reports each service's link, account and queued plays.
	ScrobbleStatuses(ctx context.Context) ([]scrobble.Status, error)
	// LinkListenBrainz checks a ListenBrainz user token and stores it.
	LinkListenBrainz(ctx context.Context, token secrets.Secret) (string, error)
	// StartLastfm starts a Last.fm sign-in with the user's own API account.
	StartLastfm(ctx context.Context, key, secret secrets.Secret) (*scrobble.LastfmLink, error)
	// WaitLastfm waits for the user to allow gofi on Last.fm, then stores the sign-in.
	WaitLastfm(ctx context.Context, link *scrobble.LastfmLink) (string, error)
	// UnlinkScrobble removes a service's credentials, its link and its queued plays.
	UnlinkScrobble(ctx context.Context, service string) error
}

// LibraryScanner scans the music folders of the running gofi, as gofi local scan does over
// the socket, and tells the TUI how far the scan has come. Its calls run outside the update
// loop.
type LibraryScanner interface {
	// ScanLibrary indexes the music folders unless a scan runs already.
	ScanLibrary(ctx context.Context, progress func(found, total int)) (scan.Result, error)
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
	Listing StationLister
	// Directory is radio-browser.info, which Browse asks once it opens. Without it, the Radio
	// view offers no Browse.
	Directory StationDirectory
	// Picks remembers the stations played from Browse, so their starts tell the directory, or is
	// nil.
	Picks ClickNoter
}

// Options are what the TUI works with: the sources startup connected, and the keepers of what
// gofi keeps, which [New] builds the model from. The settings, the store, the directories in
// Hooks, the accounts, the backend reader and the music library are required. Every other
// interface is nil for a TUI that has none, whose views then offer nothing for it.
type Options struct {
	// Log receives errors.
	Log zerolog.Logger
	// Radio holds what the Radio view lists and its dialogs and Browse work with.
	Radio RadioOptions
	// Accounts lists, removes and puts in search the sources the Sources view lists.
	Accounts SourceAccounts
	// Backend reads where credentials are kept, which the Sources view names.
	Backend BackendReader
	// Library reads the music folders the Sources view names, and keeps, counts and scans the
	// folders the first run picks.
	Library MusicLibrary
	// SignIn signs in to the sources the add, sign-in and Edit dialogs ask for, adds them, signs
	// in to them again and edits them.
	SignIn accountdialog.Accounts
	// YouTube checks yt-dlp and finds the browsers for the YouTube dialogs.
	YouTube YouTubeTools
	// Secrets opens the secrets store before a flow that keeps credentials opens.
	Secrets SecretsKeeper
	// ThemeFiles reads the theme files the Import theme dialog names and keeps the themes it
	// imports.
	ThemeFiles ThemeKeeper
	// Covers loads the album covers the art tiles draw.
	Covers artwork.CoverLoader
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
	// Sources are the sources gofi plays from, which the TUI lists as each attach starts it.
	Sources SourceList
	// Events are the changes made outside the TUI, which the model follows for its lifetime, or
	// nil to follow none.
	Events ChangeSubscriber
	// Output is what the audio output plays through, which the Now playing view and the
	// Settings view name.
	Output output.Device
}

// The art cache loads the covers, the radio-browser.info client finds the stations, the picks
// count their plays, the stations library lists them, the indexer scans the music folders for
// the Settings view and keeps what the first run picks, the themes directory keeps the imported
// themes, the linker links the scrobbling services, and the managers of each kind of server serve
// its dialogs.
var (
	_ artwork.CoverLoader    = (*covers.Cache)(nil)
	_ StationDirectory       = (*directory.Client)(nil)
	_ ClickNoter             = (*stations.Picks)(nil)
	_ StationLister          = (*stations.Library)(nil)
	_ LibraryScanner         = (*scan.Indexer)(nil)
	_ MusicLibrary           = (*scan.Indexer)(nil)
	_ ThemeKeeper            = theme.Keeper{}
	_ ScrobbleLinker         = (*scrobble.Linker)(nil)
	_ accountdialog.Accounts = (*accounts.Manager)(nil)
	_ ChangeSubscriber       = (*changes.Bus)(nil)
)

// New returns the root model of the TUI: it reads the ui settings, the themes the user imported
// and whether the first run shows, and lists the local files and the sources startup connected.
// It follows the settings from before it reads them, so [Run] forwards every later change.
// Controller calls run with ctx, outside the update loop, and the requests made of the sources
// run under contexts derived from it.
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
	qQuits, err := closeAction(ctx, opts.Settings)
	if err != nil {
		opts.Log.Warn().Err(err).Msg("could not read what q does")
	}

	listed := opts.Sources.All()
	applyLocalSearch(ctx, listed, opts.Settings, &opts.Log)

	// The first run shows only while gofi has no servers, the local files alone listed.
	welcome := false
	if len(listed) <= 1 {
		welcome, err = opts.Settings.FirstRunDue(ctx)
		if err != nil {
			return nil, err //nolint:wrapcheck // settings errors already say what failed.
		}
	}

	cfg := &modelOptions{
		Log: opts.Log, Radio: opts.Radio, Admin: newSourcesAdmin(opts),
		SignIn: opts.SignIn, YouTube: opts.YouTube, Secrets: opts.Secrets, ThemeFiles: opts.ThemeFiles,
		Setup: opts.Library, Covers: opts.Covers,
		FFmpeg: opts.FFmpeg, Settings: opts.Settings, Hooks: opts.Hooks,
		Theme: ui.Theme, Appearance: ui.Appearance, Folder: format.HomePath(dirs.Music()), CoverArt: ui.CoverArt,
		Output: opts.Output, Sources: listed, Playlists: opts.Playlists, Favorites: opts.Favorites,
		History: opts.History, Themes: themes, Mouse: ui.Mouse, Welcome: welcome, Stop: opts.Stop,
		QQuits: qQuits,
	}

	model := newModel(ctx, ctrl, cfg)

	model.changes = settingChanges
	model.listings = opts.Sources.Subscribe(ctx)

	if opts.Events != nil {
		model.events = opts.Events.Subscribe(ctx)
	}

	return model, nil
}
