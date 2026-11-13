// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/nicholas-fedor/gofi/internal/changes"
	"github.com/nicholas-fedor/gofi/internal/library/availability"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/history"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/store"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/mocks"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// listsRig is a model over a database of its own that keeps gofi's own playlists, the favorites
// and the plays, with the local files' design albums and tracks, at 120x36.
type listsRig struct {
	// m is the model.
	m *Model
	// ctrl is the controller mock.
	ctrl *mocks.MockControls
	// db is the database.
	db *store.Store
	// own keeps gofi's own playlists, which tell their entries apart as refChecker does.
	own *playlists.Library
	// favs keeps the favorites, every one of which can play.
	favs *favorites.Library
	// plays keeps the plays.
	plays *history.Log
	// files is the local files' browser.
	files *fakeBrowser
}

// everyFavorite is a check that finds every favorite available, so the tests do not depend
// on the disk.
type everyFavorite struct{}

// Every favorite of the tests can play.
var _ favorites.Checker = everyFavorite{}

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

// settleWait is how long settled waits for a command, longer than any command of the tests but
// a toast's timer, which it leaves out.
const settleWait = 500 * time.Millisecond

// settled runs a command and every command its messages start, as drain does. It leaves out each
// command that does not answer within 500 ms, such as a toast's timer, so the toasts the commands
// raise still show.
//
// Parameters:
//   - t: the test.
//   - m: the model the messages go to.
//   - cmd: the command.
func settled(t *testing.T, m *Model, cmd tea.Cmd) {
	t.Helper()

	queued := []tea.Cmd{cmd}

	for len(queued) > 0 {
		next := queued[0]
		queued = queued[1:]

		if next == nil {
			continue
		}

		answer := make(chan tea.Msg, 1)

		go func() { answer <- next() }()

		select {
		case msg := <-answer:
			if batch, ok := msg.(tea.BatchMsg); ok {
				queued = append(queued, batch...)

				continue
			}

			if msg != nil {
				_, follow := m.Update(msg)
				queued = append(queued, follow)
			}
		case <-time.After(settleWait):
			// A timer, such as a toast's, is left to run out on its own.
		}
	}
}

// key presses a key, as [tea.KeyPressMsg.String] names it, and settles what it starts.
//
// Parameters:
//   - t: the test.
//   - key: the key, such as enter, esc or *.
func (r *listsRig) key(t *testing.T, key string) {
	t.Helper()

	settled(t, r.m, send(r.m, namedKey(key)))
}

// newListsRig builds the rig, with nothing kept yet, and sizes it to the 120x36 board.
func newListsRig(t *testing.T) *listsRig {
	t.Helper()

	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	own := playlists.NewLibrary(db)
	own.UseChecker(refChecker{})

	favs := favorites.NewLibrary(db)
	favs.UseChecker(everyFavorite{})

	themes, err := theme.Builtin()
	require.NoError(t, err)

	files := listingBrowser(source.LocalKey, 0, library.AlbumsCount)
	files.listing = library.BoardAlbums()

	ctrl := mocks.NewMockControls(t)
	plays := history.NewLog(db)
	kept := stations.NewLibrary(db)
	m := newModel(t.Context(), ctrl, &modelOptions{
		Listed: []source.Connection{{
			Browser: files, Searcher: &library.Searcher{Reply: library.AnswerWith(0, catalog.Results{}, nil)}, Key: source.LocalKey,
			Name: localName, Kind: source.LocalKey, Status: source.StatusConnected, InSearch: true,
		}},
		Playlists: own, Favorites: favs, History: plays, Themes: themes, Theme: "gofi",
		Appearance: "dark", Log: zerolog.Nop(),
		Radio: RadioOptions{Stations: kept, Listing: kept, Directory: nil, Picks: nil},
	})
	drain(t, m, send(m, tea.WindowSizeMsg{Width: 120, Height: 36}))

	return &listsRig{m: m, ctrl: ctrl, db: db, own: own, favs: favs, plays: plays, files: files}
}

// favor marks a favorite, as a command does, which tells the model.
//
// Parameters:
//   - t: the test.
//   - fav: the favorite.
func (r *listsRig) favor(t *testing.T, fav favorites.Favorite) {
	t.Helper()

	_, err := r.favs.Add(t.Context(), &fav)
	require.NoError(t, err)

	drain(t, r.m, send(r.m, ask.ChangedMsg{Kind: changes.KindFavorites}))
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

// playlist creates one of gofi's own playlists holding items.
//
// Parameters:
//   - t: the test.
//   - name: the playlist's name.
//   - items: its entries.
func (r *listsRig) playlist(t *testing.T, name string, items ...queue.Item) {
	t.Helper()

	_, err := r.own.Create(t.Context(), name)
	require.NoError(t, err)

	if len(items) > 0 {
		_, err = r.own.Add(t.Context(), name, items)
		require.NoError(t, err)
	}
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

// openOwnLists opens the Playlists view on gofi's own lists and lands them.
//
// Parameters:
//   - t: the test.
func (r *listsRig) openOwnLists(t *testing.T) {
	t.Helper()

	pressAndLoad(t, r.m, tabPress(panelview.TabPlaylists))
	require.Equal(t, panelview.TabPlaylists, r.m.view.tab)
	require.Equal(t, source.PlaylistsKey, r.m.view.lists.SourceKey())
}

// favoriteTrackOf returns the favorite of an item as a track.
func favoriteTrackOf(t *testing.T, item *queue.Item) favorites.Favorite {
	t.Helper()

	fav, err := favorites.FromItem(item, favorites.KindTrack)
	require.NoError(t, err)

	return fav
}
