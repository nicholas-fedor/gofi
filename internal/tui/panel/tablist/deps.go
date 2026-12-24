// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tablist

import (
	"context"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/audio/ffmpeg"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/changes"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/history"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp/toolchain"
	"github.com/nicholas-fedor/gofi/internal/sourcelist"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/station"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/stationimport"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/active"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/playlists/addto"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/radio"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/radio/browse"
	sourcesview "github.com/nicholas-fedor/gofi/internal/tui/panel/sources"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// StationEditor adds, changes, and removes the radio stations the Radio view lists, and reads the
// playlists its Import dialog names, with its calls run outside the update loop.
type StationEditor interface {
	// AddStation adds a station with the details known of it.
	AddStation(ctx context.Context, name, rawURL string, details stations.Details) (stations.Station, error)
	// UpdateStation changes the name, the stream URL, the genre, and the country of the station
	// with name.
	UpdateStation(ctx context.Context, name string, change stations.Change) (stations.Station, error)
	// RemoveStation removes the station with name.
	RemoveStation(ctx context.Context, name string) error
	// ReadPlaylist reads the stations of the M3U or PLS playlist at path, which may start with ~.
	ReadPlaylist(ctx context.Context, path string) ([]stations.Entry, error)
	// ImportStations adds the stations of a playlist, leaving out each whose name a station has.
	ImportStations(ctx context.Context, entries []stations.Entry) (stations.Tally, error)
	// Find returns the station the user keeps with an ID.
	Find(ctx context.Context, ref string) (stations.Station, error)
	// Keep returns the station the user added with a stream address, adding it first when the
	// stations do not hold it.
	Keep(ctx context.Context, entry *stations.Entry, details stations.Details) (stations.Station, error)
}

// RadioOptions configures the Radio view's listing, its dialogs, and Browse.
type RadioOptions struct {
	// Stations adds, changes, removes, and imports the stations the Radio view lists, and adds the
	// station the first run requests. Without it, the Radio view opens none of its dialogs.
	Stations StationEditor
	// Listing lists the stations the Radio view shows, which are none without it.
	Listing radio.StationLister
	// Directory is radio-browser.info, which Browse asks once it opens. Without it, the Radio view
	// offers no Browse.
	Directory browse.Directory
	// Picks remembers the stations played from Browse, whose starts are then reported to the
	// directory, or is nil without one.
	Picks browse.Noter
}

// Deps is what [New] builds the views over.
type Deps struct {
	// Log receives the failures of the views' calls.
	Log *zerolog.Logger
	// Run turns work into a command that runs outside the update loop.
	Run ask.Run
	// Player plays the items the views pick and edits the queue.
	Player view.Player
	// State returns the latest playback snapshot, which the views act on.
	State func() *playback.State
	// Sources are the TUI's sources, which the Search and Sources views list beside the tabs.
	Sources *active.Sources
	// Follower holds the sources and what the TUI learns of each.
	Follower *sourcelist.Follower
	// Radio is what the Radio view lists and its dialogs and Browse work with.
	Radio *RadioOptions
	// FFmpeg is the ffmpeg decoder, or nil when ffmpeg is not installed.
	FFmpeg *ffmpeg.Decoder
	// Playlists keeps gofi's own playlists, or is nil while gofi keeps none.
	Playlists *playlists.Library
	// Favorites keeps the favorites, or is nil while gofi keeps none.
	Favorites *favorites.Library
	// Articles returns the articles names sort without, which order the favorites the views list.
	Articles func() catalog.Articles
	// History keeps the plays, which the Playlists view lists as Recently played, or is nil.
	History *history.Log
	// Accounts changes the servers the Sources view lists.
	Accounts sourcesview.Accounts
	// Backend reads where credentials are kept, which the Sources view names.
	Backend sourcesview.Backend
	// Folders reads the music folders the Sources view names.
	Folders sourcesview.Folders
	// Ytdlp looks at yt-dlp, whose state the Sources view shows with a YouTube source, or is nil.
	Ytdlp func(ctx context.Context) toolchain.Toolchain
	// Kinds declares the kinds of source listed in the add source menu, or is nil to declare none.
	// The Playlists and Search views read what each declares of its tracks.
	Kinds accounts.Declarer
	// Scrobble holds the scrobbler's latest report, which the Now playing view shows.
	Scrobble *scrobble.Reports
	// Toasts shows the toasts the Add to playlist menu reports its outcomes in.
	Toasts addto.Notifier
	// SourceName names a source as the sidebar lists it, without its host.
	SourceName func(key string) string
	// SourceTitle names a source as the sidebar lists it, with a server's host after it.
	SourceTitle func(key string) string
	// Changed tells the TUI that one of gofi's own libraries changed.
	Changed func(kind changes.Kind) tea.Cmd
	// Covered reports whether a menu or a dialog shows, which the Add to playlist menu does not
	// open over.
	Covered func() bool
	// Settings is what the Settings view opens over beyond the other views.
	Settings *SettingsDeps
}

// The stations library keeps the stations the Radio view changes. The first run's setup adds the
// stations of the Add station dialog, and the editor those of Browse and of the station dialogs.
var (
	_ StationEditor          = (*stations.Library)(nil)
	_ station.Stations       = StationEditor(nil)
	_ stationimport.Importer = StationEditor(nil)
	_ browse.Adder           = StationEditor(nil)
)
