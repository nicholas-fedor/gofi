// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package panel_test

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/changes"
	"github.com/nicholas-fedor/gofi/internal/library/availability"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/history"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/playback/queue/queuetest"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/store"
	"github.com/nicholas-fedor/gofi/internal/tui/assembly"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	accountstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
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
	// own keeps gofi's own playlists, which tell their entries apart as refChecker does.
	own *playlists.Library
	// favs keeps the favorites, every one of which can play.
	favs *favorites.Library
	// plays keeps the plays.
	plays *history.Log
	// files is the local files' browser.
	files *library.AlbumsBrowser
}

// everyFavorite is a check that finds every favorite available, so the tests do not depend
// on the disk.
type everyFavorite struct{}

// refChecker is a check that tells the entries of gofi's own playlists apart by their refs.
type refChecker struct{}

// The checks serve the favorites and gofi's own playlists.
var (
	_ favorites.Checker = everyFavorite{}
	_ playlists.Checker = refChecker{}
)

// fullTop is the top row of the panels at 120x36, below the header.
const fullTop = 1

// Check marks every favorite available.
//
// Parameters:
//   - _: unused.
//   - favs: the favorites.
//
// Returns:
//   - []availability.Availability: [availability.Available] for each.
//   - error: nil.
func (everyFavorite) Check(_ context.Context, favs []favorites.Favorite) ([]availability.Availability, error) {
	found := make([]availability.Availability, 0, len(favs))
	for range favs {
		found = append(found, availability.Available)
	}

	return found, nil
}

// Check returns each item's availability by how its ref starts:
//   - gone: the item's source is not listed.
//   - missing: the item is gone from its source.
//   - anything else: the item is available.
//
// Parameters:
//   - _: unused.
//   - items: the entries.
//
// Returns:
//   - []availability.Availability: the availability of each.
//   - error: nil.
func (refChecker) Check(_ context.Context, items []queue.Item) ([]availability.Availability, error) {
	found := make([]availability.Availability, 0, len(items))

	for i := range items {
		switch {
		case strings.HasPrefix(items[i].Ref, "gone"):
			found = append(found, availability.SourceGone)
		case strings.HasPrefix(items[i].Ref, "missing"):
			found = append(found, availability.Missing)
		default:
			found = append(found, availability.Available)
		}
	}

	return found, nil
}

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

	own := playlists.NewLibrary(db, queuetest.Empty)
	own.UseChecker(refChecker{})

	favs := favorites.NewLibrary(db, queuetest.Empty)
	favs.UseChecker(everyFavorite{})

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
// The clock moves a second first, so the favorites keep the order they are marked in.
//
// Parameters:
//   - t: the test.
//   - fav: the favorite.
func (r *listsRig) favor(t *testing.T, fav favorites.Favorite) {
	t.Helper()

	time.Sleep(time.Second)

	_, err := r.favs.Add(t.Context(), &fav)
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

// openOwnLists opens the Playlists view on gofi's own lists and lands them.
//
// Parameters:
//   - t: the test.
func (r *listsRig) openOwnLists(t *testing.T) {
	t.Helper()

	r.Press(panelview.TabPlaylists.Key())
	require.Contains(t, r.Lines()[0], "gofi › Playlists")
	require.Contains(t, r.Frame(), "Favorites", "gofi's own lists show")
}

// localTrack returns a local track of the tests, whose ref is its title's path.
//
// Parameters:
//   - title: the track's title.
//
// Returns:
//   - catalog.Track: the track.
func localTrack(title string) catalog.Track {
	return catalog.Track{
		Source: source.LocalKey, Ref: "/music/" + title + ".flac", Title: title, Artist: "Massive Attack",
		Album: "Mezzanine", AlbumRef: "Massive Attack\x1fMezzanine", Duration: designtest.MinSec(5, 0),
	}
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

	item := queue.ItemOf(localTrack("Angel"))
	track, err := favorites.FromItem(&item, favorites.KindTrack)
	require.NoError(t, err)

	for _, fav := range []favorites.Favorite{
		track, favorites.FromStation(&station), favorites.FromAlbum(&r.files.Listing[1]),
		favorites.FromArtist(&catalog.Artist{Source: source.LocalKey, Ref: "Air", Name: "Air", Albums: 1}),
	} {
		r.favor(t, fav)
	}

	r.openOwnLists(t)
	r.Press(keymap.Enter)
	require.Contains(t, r.Lines()[0], "gofi › Playlists › Favorites")
	require.Contains(t, r.Frame(), "1–4 of 4", "Favorites lists the four")

	return r, station
}
