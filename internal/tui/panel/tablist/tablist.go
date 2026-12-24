// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tablist

import (
	"context"
	"time"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/audio/ffmpeg"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/sourcelist"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/kind"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/active"
	albumsview "github.com/nicholas-fedor/gofi/internal/tui/panel/albums"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/artists"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/nowplaying"
	playlistsview "github.com/nicholas-fedor/gofi/internal/tui/panel/playlists"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/playlists/addto"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/playlists/detail"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/radio"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/radio/browse"
	searchview "github.com/nicholas-fedor/gofi/internal/tui/panel/search"
	sourcesview "github.com/nicholas-fedor/gofi/internal/tui/panel/sources"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/tabs"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/tracks"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// Views are the views of the main panel. Those are the tabs' views in strip order, the Search and
// Now playing views that show in the open tab's place, and the Add to playlist menu.
type Views struct {
	// Artists is the Artists view, with its three columns, their cursors, and the column in focus.
	Artists *artists.State
	// Albums is the Albums view, with its listing, its cover grid, its order, and its artist
	// filter.
	Albums *albumsview.State
	// Tracks is the Tracks view, with the tracks of the active source, the cursor, and the scroll
	// position.
	Tracks *tracks.State
	// Lists is the Playlists view, with its source, its listing, and its playlist detail.
	Lists *playlistsview.State
	// Queue is the cursor and scroll position of the Queue view.
	Queue *queue.State
	// Radio is the Radio view, with its stations, cursor, and stream title age, and its Browse.
	Radio *radio.State
	// Sources is the Sources view, with its cards, cursor, details, remove dialog, and add source
	// menu.
	Sources *sourcesview.State
	// Search is the Search view.
	Search *searchview.State
	// NowPlaying is the Now playing view.
	NowPlaying *nowplaying.State
	// AddTo is the Add to playlist menu, which hangs under the row under the cursor.
	AddTo *addto.Menu
	// NewSettings builds the Settings view over the settings, the themes, and the terminal's
	// appearance as they are when it opens.
	NewSettings func() view.Settings
}

// ownPlaylists is gofi's own playlists as both the Playlists view and the Add to playlist menu
// read and change them.
type ownPlaylists interface {
	detail.Library
	addto.Library
}

// New builds every view of the main panel over its tab's runtime.
//
// The tabs are the Artists, the Albums, the Tracks, the Playlists, the Queue, the Radio, and the
// Sources views. The Search and the Now playing views show with the Settings view in the open tab's
// place.
//
// The Artists view lists one artist's albums in the order the Albums tab keeps for them. The
// Playlists view lists the sources that keep playlists, gofi's own lists first, which New hands the
// follower. The Albums tab is the one open first.
//
// Parameters:
//   - ctx: the context the views' requests run under.
//   - deps: what the views are built over.
//
// Returns:
//   - Views: the views.
func New(ctx context.Context, deps *Deps) Views {
	rts := newRuntimes(ctx, deps)
	lists := ownLists(deps)

	// A nil *library.Lists handed over as the interface would read as lists of gofi's own.
	var builtins detail.Builtins

	if lists != nil {
		deps.Follower.Own(lists, playlists.Sorts())

		builtins = lists
	}

	var views Views

	views.AddTo = addto.New(addto.Deps{
		Library: ownLibrary(deps), Run: deps.Run, Sources: deps.Follower.ByKey, Toasts: deps.Toasts,
		Log: deps.Log, Changed: deps.Changed, Covered: deps.Covered,
	})

	tab := playlistsview.Tab()

	views.Lists = playlistsview.New(rts.For(tab.Count, tab.Title), playlistsview.Deps{
		Library: ownLibrary(deps), Builtins: builtins, Sources: deps.Follower,
		Load: active.LoadPlaylistItems(deps.Run), SourceName: deps.SourceName, Stations: deps.Radio.Stations,
		Kinds: deps.Kinds,
	})
	views.Radio = radio.New(rts.For(radio.Tab().Count, radio.Tab().Title), radioDeps(deps))
	views.Sources = sourcesview.New(rts.For(sourcesview.Tab().Count, sourcesview.Tab().Title), sourcesview.Deps{
		Lineup:   deps.Sources.ForTab(sourcelist.CountAlbums, deps.Log, sourcesview.Title),
		Accounts: deps.Accounts, Backend: deps.Backend, Folders: deps.Folders, Log: deps.Log,
		Kinds: addKinds(deps.Kinds), Declarer: deps.Kinds, Ytdlp: deps.Ytdlp,
	})
	views.NowPlaying = nowplaying.New(rts.Plain(), nowplaying.Deps{
		Reports: deps.Scrobble, ServiceName: scrobble.LabelOf, SourceName: deps.SourceTitle,
		Sources: deps.Follower,
	})
	views.Search = searchview.New(rts.Plain(), searchview.Deps{
		Lineup: deps.Sources.ForTab(sourcelist.CountAlbums, deps.Log, searchview.Title), Asker: nil,
		LoadPlaylist: active.LoadPlaylistItems(deps.Run), Kinds: deps.Kinds,
	})
	views.Queue = queue.New(rts.For(queue.Tab().Count, queue.Tab().Title))
	views.Albums = albumsview.New(rts.For(albumsview.Tab().Count, albumsview.Tab().Title))
	views.Tracks = tracks.New(rts.For(tracks.Tab().Count, tracks.Tab().Title))
	views.Artists = artists.New(rts.For(artists.Tab().Count, artists.Tab().Title), func() catalog.AlbumSort {
		return views.Albums.ArtistOrder()
	})

	views.NewSettings = func() view.Settings { return newSettings(deps, rts, views.NowPlaying, views.Sources) }

	views.Albums.Show()

	return views
}

// Entries returns the tabs of the strip and the sidebar, in strip order, each with its view.
//
// Returns:
//   - []tabs.Entry: the tabs.
func (v *Views) Entries() []tabs.Entry {
	return []tabs.Entry{
		{Tab: artists.Tab(), View: v.Artists},
		{Tab: albumsview.Tab(), View: v.Albums},
		{Tab: tracks.Tab(), View: v.Tracks},
		{Tab: playlistsview.Tab(), View: v.Lists},
		{Tab: queue.Tab(), View: v.Queue},
		{Tab: radio.Tab(), View: v.Radio},
		{Tab: sourcesview.Tab(), View: v.Sources},
	}
}

// ownLibrary returns gofi's own playlists as the Playlists view and the Add to playlist menu edit
// them.
//
// Parameters:
//   - deps: what the views are built over.
//
// Returns:
//   - ownPlaylists: the playlists, or nil while gofi keeps none.
//
//nolint:ireturn,iface // A missing library must reach the view and the menu as a nil interface.
func ownLibrary(deps *Deps) ownPlaylists {
	if deps.Playlists == nil {
		return nil
	}

	return deps.Playlists
}

// ownLists returns gofi's own lists, which are Favorites and Recently played while gofi keeps them,
// and the user's playlists.
//
// Parameters:
//   - deps: gofi's own playlists, or nil for none, and the favorites and the plays.
//
// Returns:
//   - *library.Lists: the lists, or nil without playlists.
func ownLists(deps *Deps) *library.Lists {
	if deps.Playlists == nil {
		return nil
	}

	return library.NewLists(deps.Playlists, deps.Favorites, deps.History)
}

// addKinds returns the kinds the account dialog adds, in its order, as entries of the add source
// menu, each with the label its kind declares.
//
// Parameters:
//   - accts: hands out what each kind declares, or nil.
//
// Returns:
//   - []sourcesview.AddKind: each kind with its label.
func addKinds(accts accounts.Declarer) []sourcesview.AddKind {
	declared := kind.Declared(accts)
	kinds := make([]sourcesview.AddKind, 0, len(declared))

	for i := range declared {
		kinds = append(kinds, sourcesview.AddKind{Name: declared[i].Name, Label: declared[i].Label})
	}

	return kinds
}

// radioDeps returns what the Radio view lists from and changes. That is the stations, favorites,
// and directory, and what decodes each station's stream, which follows its codec and whether ffmpeg
// is installed.
//
// Parameters:
//   - deps: what the views are built over.
//
// Returns:
//   - *radio.Deps: the dependencies.
func radioDeps(deps *Deps) *radio.Deps {
	opts, ff := deps.Radio, deps.FFmpeg

	// A nil library or editor must reach the view as none at all.
	var (
		favs  radio.StationFavorites
		adder browse.Adder
	)

	if deps.Favorites != nil {
		favs = deps.Favorites
	}

	if opts.Stations != nil {
		adder = opts.Stations
	}

	return radio.NewDeps(opts.Listing, favs, opts.Directory, opts.Picks, adder, func(codec string) ffmpeg.Support {
		return ffmpeg.SupportFor(codec, ff)
	})
}

// newRuntimes returns the runtimes the views run over, which play through the controller and read
// the latest playback snapshot.
//
// A TUI without favorites hands the views no lister at all.
//
// Parameters:
//   - ctx: the context the views' requests run under.
//   - deps: what the views are built over.
//
// Returns:
//   - *active.Runtimes: the runtimes.
func newRuntimes(ctx context.Context, deps *Deps) *active.Runtimes {
	var favs view.FavoriteLister

	if deps.Favorites != nil {
		favs = deps.Favorites
	}

	return active.NewRuntimes(&active.RuntimeDeps{
		Ctx: ctx, Player: deps.Player, Favorites: favs, Articles: deps.Articles, Run: deps.Run,
		Call: ask.Calling(deps.Run), State: deps.State, Gone: deps.Follower.Availability, Now: time.Now,
		Sources: deps.Sources, Log: deps.Log,
	})
}
