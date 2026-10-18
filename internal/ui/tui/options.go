// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/dirs"
	"github.com/nicholas-fedor/gofi/internal/doctor"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/history"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/sources/jellyfin"
	"github.com/nicholas-fedor/gofi/internal/sources/local"
	"github.com/nicholas-fedor/gofi/internal/sources/plex"
	"github.com/nicholas-fedor/gofi/internal/sources/radio/browser"
	"github.com/nicholas-fedor/gofi/internal/sources/subsonic"
	"github.com/nicholas-fedor/gofi/internal/store"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/artwork"
	jellyfindialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/jellyfin"
	plexdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/plex"
	soundclouddialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/soundcloud"
	subsonicdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/subsonic"
	youtubedialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/youtube"
	sourcesview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/sources"
)

// StationDirectory finds stations in radio-browser.info for the Radio view's Browse. Its calls
// run outside the update loop.
type StationDirectory interface {
	// Search returns the working stations that match query.
	Search(ctx context.Context, query *browser.Query) ([]browser.Station, error)
	// Tags returns the tags with the most working stations.
	Tags(ctx context.Context) ([]browser.Count, error)
	// Countries returns the countries with working stations.
	Countries(ctx context.Context) ([]browser.Count, error)
	// Languages returns the languages working stations speak.
	Languages(ctx context.Context) ([]browser.Count, error)
}

// ClickNoter remembers the radio-browser.info ID of a station played straight from Browse, so
// its start tells the directory, as the start of a station added from there does.
type ClickNoter interface {
	// Note remembers the ID of the station a stream URL plays.
	Note(rawURL, id string)
}

// SettingsHooks are what the Settings view reaches beyond the settings themselves. Each is nil,
// or the zero value, for a model that has none, whose rows then show or do nothing.
type SettingsHooks struct {
	// Scanner scans the music folders for Rescan now.
	Scanner LibraryScanner
	// Scrobble links and unlinks ListenBrainz and Last.fm, and reads how they are linked.
	Scrobble ScrobbleLinker
	// Desktop checks the desktop's notification service, as gofi doctor does.
	Desktop doctor.DesktopProbe
	// Dirs are gofi's directories.
	Dirs dirs.Dirs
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

// LibraryScanner scans the music folders of the running gofi, as gofi library scan does over
// the socket, and tells the TUI how far the scan has come. Its calls run outside the update
// loop.
type LibraryScanner interface {
	// ScanLibrary indexes the music folders unless a scan runs already.
	ScanLibrary(ctx context.Context, progress func(found, total int)) (local.Result, error)
}

// subsonicServers adds the Subsonic servers the add flows ask for, signs in to them again, and
// edits them for the Sources view's Edit dialog.
type subsonicServers interface {
	subsonicdialog.Adder
	subsonicdialog.Editor
}

// jellyfinServers adds the Jellyfin servers the flows ask for, signs in to them again, and edits
// them for the Sources view's Edit dialog.
type jellyfinServers interface {
	jellyfindialog.Adder
	jellyfindialog.Editor
}

// plexServers links the Plex servers the flows ask for, links them again, and renames them for
// the Sources view's Edit dialog.
type plexServers interface {
	plexdialog.Linker
	plexdialog.Editor
}

// youtubeAdder checks yt-dlp for the YouTube dialogs, finds the browsers their picker offers,
// adds the YouTube sources they ask for, signs in to a source's Google account again, and edits a
// source. It hands back the source the TUI lists, so it stays inside the package, and the tests
// fake it by hand.
type youtubeAdder interface {
	youtubedialog.Adder[Source]
	youtubedialog.Editor[Source]
}

// soundcloudAdder starts the sign-ins the SoundCloud dialogs ask for, adds the SoundCloud sources
// they approve, signs in to a source again, and renames one. It hands back the source the TUI
// lists, so it stays inside the package, and the tests fake it by hand.
type soundcloudAdder interface {
	soundclouddialog.Adder[Source]
	soundclouddialog.Renamer
}

// RadioOptions configures the Radio view's dialogs and Browse for [NewModel].
type RadioOptions struct {
	// Stations adds, changes, removes and imports the stations the Radio view lists. Without it,
	// the Radio view opens none of its dialogs.
	Stations StationEditor
	// Directory is radio-browser.info, which Browse asks once it opens. Without it, the Radio
	// view offers no Browse.
	Directory StationDirectory
	// Picks remembers the stations played from Browse, so their starts tell the directory, or is
	// nil.
	Picks ClickNoter
}

// Options configures [NewModel].
type Options struct {
	// Log receives errors.
	Log zerolog.Logger
	// Radio holds what the Radio view's dialogs and Browse work with.
	Radio RadioOptions
	// Admin changes the sources the Sources view lists and reads the details its cards show.
	Admin sourcesview.Admin
	// Subsonic adds, signs in to again and edits the Subsonic servers the dialogs ask for. A
	// model without it opens no add flow and edits no Subsonic server.
	Subsonic subsonicServers
	// Jellyfin adds, signs in to again and edits the Jellyfin servers the flows ask for, or is
	// nil.
	Jellyfin jellyfinServers
	// Plex links, links again and renames the Plex servers the flows ask for, or is nil.
	Plex plexServers
	// YouTube adds the YouTube sources the add flow asks for, or is nil to offer no YouTube.
	YouTube youtubeAdder
	// SoundCloud adds the SoundCloud sources the add flow asks for, signs in to them again and
	// renames them, or is nil to open none of those dialogs.
	SoundCloud soundcloudAdder
	// Secrets opens the secrets store before a flow that keeps credentials opens, or is nil to
	// open the flows at once.
	Secrets SecretsKeeper
	// ThemeFiles reads the theme files the Import theme dialog names and keeps the themes it
	// imports, or is nil to offer no import.
	ThemeFiles ThemeKeeper
	// Setup keeps the music folders and stations the first run picks. A model without one
	// shows no first run.
	Setup LibrarySetup
	// Covers loads the album covers the art tiles draw. A model without it draws placeholders.
	Covers artwork.CoverLoader
	// Store is the open database, which lists the radio stations. A model without one lists no
	// stations.
	Store *store.Store
	// FFmpeg is the ffmpeg decoder, or nil when ffmpeg is not installed, which the Radio view
	// shows for the stations only ffmpeg decodes.
	FFmpeg *audio.FFmpeg
	// Settings keeps the theme the Settings view keeps. A model without them keeps it for the
	// session only.
	Settings *settings.Settings
	// Hooks are what the Settings view reaches beyond the settings themselves.
	Hooks SettingsHooks
	// Theme is the ui.theme setting.
	Theme string
	// Appearance is the ui.appearance setting: auto, dark or light.
	Appearance string
	// Folder is the folder the first run offers, such as ~/Music, or "".
	Folder string
	// CoverArt is the ui.cover_art setting: auto, kitty, sixel or blocks.
	CoverArt string
	// Output is what the audio output plays through, which the Now playing view and the
	// Settings view name. The zero device leaves their rows out.
	Output audio.Device
	// Sources are the sources the TUI browses, in display order: the local files first, then
	// the servers by name. The first one is active at startup.
	Sources []Source
	// Playlists keeps gofi's own playlists, which the Playlists view lists first, or is nil to
	// list none.
	Playlists *playlists.Library
	// Favorites keeps the favorites, which the views mark and the Playlists view lists, or is nil
	// to keep none.
	Favorites *favorites.Library
	// History keeps the plays, which the Playlists view lists as Recently played, or is nil to
	// list none.
	History *history.Log
	// Themes are the themes to choose from.
	Themes []*theme.Theme
	// Mouse is the ui.mouse setting: whether gofi takes the mouse, which it then hears in cell
	// motion mode. Off, the terminal keeps the mouse for its own selection.
	Mouse bool
	// Welcome shows the first run's Welcome dialog at startup, for a gofi with no music
	// folders and no servers whose first run was not dismissed.
	Welcome bool
}

// The radio-browser.info client finds the stations, the picks count their plays, the indexer
// scans the music folders for the Settings view and keeps what the first run picks with the
// stations library, the themes directory keeps the imported themes, the linker links the
// scrobbling services, and the managers of each kind of server serve its dialogs.
var (
	_ StationDirectory = (*browser.Client)(nil)
	_ ClickNoter       = (*stations.Picks)(nil)
	_ LibraryScanner   = (*local.Indexer)(nil)
	_ ThemeKeeper      = theme.Keeper{}
	_ ScrobbleLinker   = (*scrobble.Linker)(nil)
	_ subsonicServers  = (*subsonic.Manager)(nil)
	_ jellyfinServers  = (*jellyfin.Manager)(nil)
	_ plexServers      = (*plex.Manager)(nil)
)
