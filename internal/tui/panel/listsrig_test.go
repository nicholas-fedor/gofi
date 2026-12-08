// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package panel_test

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/changes"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/history"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/playback/queue/queuetest"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/store"
	"github.com/nicholas-fedor/gofi/internal/tui/assembly"
	accountstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	playliststest "github.com/nicholas-fedor/gofi/internal/tui/designtest/playlists"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// listsRig is a 120x36 TUI over a database of its own.
//
// The database keeps gofi's own playlists, the favorites and the plays. The local files list the
// design albums and tracks.
type listsRig struct {
	*rig.Rig

	// db is the database.
	db *store.Store
	// own keeps gofi's own playlists, which tell their entries apart as [playliststest.RefChecker] does.
	own *playlists.Library
	// favs keeps the favorites, every one of which can play.
	favs *favorites.Library
	// plays keeps the plays.
	plays *history.Log
	// files is the local files' browser.
	files *library.AlbumsBrowser
}

// fullTop is the top row of the panels at 120x36, below the header.
const fullTop = 1

// newListsRig builds the rig with nothing kept yet and sizes it to the 120x36 board.
//
// A fake admin serves the Sources view. It is called inside a synctest bubble.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *listsRig: the rig.
func newListsRig(t *testing.T) *listsRig {
	t.Helper()

	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	own := playlists.NewLibrary(db, queuetest.Empty, playliststest.RefChecker{})

	favs := favorites.NewLibrary(db, queuetest.Empty, playliststest.FavoriteChecker{Gone: nil, Missing: nil})

	files := rig.ListingBrowser(source.LocalKey, 0, library.AlbumsCount)
	files.Listing = library.BoardAlbums()

	srcs := rig.Over(files)
	srcs[0].Searcher = &library.Searcher{Reply: library.AnswerWith(0, catalog.Results{}, nil)}
	srcs[0].Status = source.StatusConnected

	plays, kept, admin := history.NewLog(db), stations.NewLibrary(db), accountstest.NewSourceAdmin()

	r := rig.New(t, &rig.Config{
		Sources:    srcs,
		HoldTimers: true,
		Options: func(opts *assembly.Options) {
			opts.Playlists, opts.Favorites, opts.History = own, favs, plays
			opts.Radio.Stations, opts.Radio.Listing = kept, kept
			opts.Accounts, opts.Backend = admin, admin
		},
	})
	r.Size(120, 36)

	return &listsRig{Rig: r, db: db, own: own, favs: favs, plays: plays, files: files}
}

// favor marks a favorite and tells the TUI, as a command does.
//
// The clock moves a second first, which keeps the favorites in the order they are marked in.
//
// Parameters:
//   - t: the test.
//   - fav: the favorite.
func (r *listsRig) favor(t *testing.T, fav favorites.Favorite) {
	t.Helper()

	time.Sleep(time.Second)

	_, err := r.favs.Toggle(t.Context(), []favorites.Favorite{fav})
	require.NoError(t, err)

	r.Send(ask.ChangedMsg{Kind: changes.KindFavorites})
}

// played records a play of an item that started ago before now.
//
// Parameters:
//   - t: the test.
//   - item: what played.
//   - ago: how long ago the play started.
func (r *listsRig) played(t *testing.T, item *queue.Item, ago time.Duration) {
	t.Helper()

	require.NoError(t, r.plays.Record(t.Context(), &history.Heard{
		Started: time.Now().Add(-ago), StreamTitle: "", Item: *item, Heard: 30 * time.Second,
	}))
}

// openOwnLists opens the Playlists view on gofi's own lists and loads them.
//
// Parameters:
//   - t: the test.
func (r *listsRig) openOwnLists(t *testing.T) {
	t.Helper()

	r.Press(panelview.TabPlaylists.Key())
	require.Contains(t, r.Lines()[0], "gofi › Playlists")
	require.Contains(t, r.Frame(), "Favorites", "gofi's own lists show")
}

// noFavorites builds a TUI whose gofi keeps no favorites.
//
// It shows the mini player over no sources, with no playback state yet. It is called inside a
// synctest bubble.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *rig.Rig: the rig.
func noFavorites(t *testing.T) *rig.Rig {
	t.Helper()

	r := rig.New(t, &rig.Config{Sources: []source.Connection{}, HoldTimers: true})
	r.Size(37, 12)

	return r
}

// favoritesRig returns a rig with Favorites' detail open from the Playlists view.
//
// Newest first, its favorites are an artist, an album, a station and a track. It is called inside
// a synctest bubble.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *listsRig: the rig.
//   - stations.Station: the favorite station.
func favoritesRig(t *testing.T) (*listsRig, stations.Station) {
	t.Helper()

	r := newListsRig(t)

	station, err := stations.NewLibrary(r.db).AddStation(t.Context(), "Groove Salad", "https://groove.example/stream", stations.Details{})
	require.NoError(t, err)

	item := queue.ItemOf(library.LocalTrack("Angel"))
	track, err := favorites.Resolve(t.Context(), nil, nil, &favorites.Subject{Play: &item})
	require.NoError(t, err)

	air, err := favorites.Resolve(t.Context(), nil, nil, &favorites.Subject{
		Artist: catalog.Artist{Source: source.LocalKey, Ref: "Air", Name: "Air", Albums: 1}, Kind: favorites.KindArtist,
	})
	require.NoError(t, err)

	for _, fav := range []favorites.Favorite{
		track, favorites.FromStation(&station), favorites.FromAlbum(&r.files.Listing[1]), air,
	} {
		r.favor(t, fav)
	}

	r.openOwnLists(t)
	r.Press(keymap.Enter)
	require.Contains(t, r.Lines()[0], "gofi › Playlists › Favorites")
	require.Contains(t, r.Frame(), "1–4 of 4", "Favorites lists the four")

	return r, station
}
