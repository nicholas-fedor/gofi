// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/radio/browser"
	"github.com/nicholas-fedor/gofi/internal/store"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/mocks"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/toast"
)

// Browse's cells at 120 columns.
const (
	// browseMarkCol is the cell of the marker, where the board marks a favorite.
	browseMarkCol = 25
	// browseNameCells is how many cells of a station's name every row shows whole.
	browseNameCells = 20
)

// favBrowseRig is a 120x36 model showing Browse over the stations a database keeps, whose
// favorites it marks.
type favBrowseRig struct {
	// m is the model.
	m *Model
	// db is the database the stations and the favorites live in.
	db *store.Store
	// favs keeps the favorites.
	favs *favorites.Library
	// found are the stations the directory finds, the Browse board's.
	found []browser.Station
}

// newFavBrowseRig builds the rig with Browse open on the directory's first page, the cursor on
// its first station.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *favBrowseRig: the rig.
func newFavBrowseRig(t *testing.T) *favBrowseRig {
	t.Helper()

	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	themes, err := theme.Builtin()
	require.NoError(t, err)

	favs := favorites.NewLibrary(db)
	favs.UseChecker(everyFavorite{})

	found := browseBoardStations()
	dir := &fakeDirectory{found: found}

	m := NewModel(t.Context(), mocks.NewMockControls(t), &Options{
		Sources: []Source{{
			Browser: &fakeBrowser{listing: designAlbums(), total: designAlbumCount}, Key: sources.LocalKey,
			Name: localName, Kind: sources.LocalKey, Status: StatusConnected, InSearch: true,
		}},
		Favorites: favs, Store: db, Themes: themes, Theme: "gofi", Appearance: "dark", Log: zerolog.Nop(),
		Radio: RadioOptions{
			Stations: newLibraryAdmin(db, settings.New(db, settings.Builtin()), nil), Directory: dir, Picks: nil,
		},
	})

	r := &favBrowseRig{m: m, db: db, favs: favs, found: found}

	settled(t, m, send(m, tea.WindowSizeMsg{Width: 120, Height: 36}))
	r.key(t, tabRadio.key())
	r.key(t, radioBrowseKey)
	require.True(t, m.view.radio.browsing())

	_, ok := m.view.radio.browse.station()
	require.True(t, ok)

	return r
}

// key presses a key by name and settles what it starts.
//
// Parameters:
//   - t: the test.
//   - key: the key's name.
func (r *favBrowseRig) key(t *testing.T, key string) {
	t.Helper()

	settled(t, r.m, send(r.m, namedKey(key)))
}

// mark returns the marker cell of Browse's row that shows a station's name, by the first cells
// of the name, which the column may cut.
//
// Parameters:
//   - t: the test.
//   - name: the station's name.
//
// Returns:
//   - string: the cell.
func (r *favBrowseRig) mark(t *testing.T, name string) string {
	t.Helper()

	name = string([]rune(name)[:min(len([]rune(name)), browseNameCells)])

	for _, row := range splitFrame(r.m) {
		if cells := []rune(row); len(cells) > browseMarkCol+2 && strings.HasPrefix(string(cells[browseMarkCol+2:]), name) {
			return string(cells[browseMarkCol])
		}
	}

	require.Failf(t, "no row", "Browse shows no row of %s", name)

	return ""
}

// isFavorite reports whether the station the user added with a name is a favorite.
//
// Parameters:
//   - t: the test.
//   - name: the station's name.
//
// Returns:
//   - bool: whether it is.
func (r *favBrowseRig) isFavorite(t *testing.T, name string) bool {
	t.Helper()

	fav, err := r.favs.Station(t.Context(), name)
	require.NoError(t, err)

	found, err := r.favs.Is(t.Context(), []favorites.Key{fav.Key()})
	require.NoError(t, err)

	return found[fav.Key()]
}

// TestBrowseFavorite covers the favorite key in Browse: on a station the stations do not hold,
// which adds it to them and marks it in one step with one toast, and again, which unmarks it and
// keeps the station, with its mark following each press.
func TestBrowseFavorite(t *testing.T) {
	t.Parallel()

	r := newFavBrowseRig(t)
	first := r.found[0]

	r.key(t, "*")

	kept, err := stations.FindURL(t.Context(), r.db, first.StreamURL())
	require.NoError(t, err)
	assert.Equal(t, first.Name, kept.Name)
	assert.True(t, r.isFavorite(t, first.Name))
	assert.Equal(t, []string{toastFavoredTitle + " | " + first.Name}, toastTitles(r.m))
	assert.Equal(t, style.GlyphFavorite, r.mark(t, first.Name))
	assert.Len(t, r.m.view.radio.stations, 1, "the Radio list holds the station")

	r.key(t, "*")

	all, err := stations.List(t.Context(), r.db)
	require.NoError(t, err)
	assert.Len(t, all, 1, "the station stays")
	assert.False(t, r.isFavorite(t, first.Name))
	assert.Contains(t, toastTitles(r.m), toastUnfavoredTitle+" | "+first.Name)
	assert.Equal(t, " ", r.mark(t, first.Name))
}

// TestBrowseFavoriteKept covers the favorite key on a station the user added already, by its
// stream address, which marks that station and adds no other, and a name another station has,
// which says so, as a does, and marks nothing.
func TestBrowseFavoriteKept(t *testing.T) {
	t.Parallel()

	r := newFavBrowseRig(t)
	first, second := r.found[0], r.found[1]

	_, err := stations.Add(t.Context(), r.db, "Paradise", first.StreamURL())
	require.NoError(t, err)

	_, err = stations.Add(t.Context(), r.db, second.Name, "https://other.example/stream")
	require.NoError(t, err)

	r.key(t, "*")
	assert.True(t, r.isFavorite(t, "Paradise"))
	assert.Contains(t, toastTitles(r.m), toastFavoredTitle+" | Paradise")

	r.key(t, keymap.Down)
	r.key(t, "*")
	assert.Contains(t, toastTitles(r.m), toastStationKnownTitle+" | "+second.Name)
	assert.False(t, r.isFavorite(t, second.Name))

	all, err := stations.List(t.Context(), r.db)
	require.NoError(t, err)
	assert.Len(t, all, 2, "no station is added")
}

// TestBrowseFavoriteIgnored covers the keys that leave the favorites alone in Browse: the add to
// playlist key, which opens nothing, the favorite key while the search field has focus, which
// types it, and while a picker's menu is open, which waits for the menu.
func TestBrowseFavoriteIgnored(t *testing.T) {
	t.Parallel()

	r := newFavBrowseRig(t)

	r.key(t, keymap.AddTo)
	assert.False(t, r.m.view.addTo.open)
	assert.Empty(t, toastTitles(r.m))

	r.key(t, browseSearchKey)
	r.key(t, "*")
	assert.Equal(t, "*", r.m.view.radio.browse.query.Text())

	r.key(t, keymap.Esc)
	r.key(t, browseFilterKey)
	require.True(t, r.m.view.radio.picking())
	r.key(t, "*")

	all, err := stations.List(t.Context(), r.db)
	require.NoError(t, err)
	assert.Empty(t, all)
	assert.Empty(t, toastTitles(r.m))
}

// TestBrowseFavoriteWithout covers a model whose gofi keeps no favorites, where the favorite key
// does nothing, and a station that nothing adds, which the favorites cannot keep.
func TestBrowseFavoriteWithout(t *testing.T) {
	t.Parallel()

	r := newFavBrowseRig(t)
	r.m.view.radio.browse.finder.adder = nil

	r.key(t, "*")
	assert.Contains(t, toastTitles(r.m), toastFavoriteFailedTitle+" | "+toast.LogBody)

	r.m.opts.Favorites = nil
	assert.Nil(t, r.m.favoriteFound())

	streams := favoriteStreams([]radioStation{{url: "https://a.example/", favorite: true}, {url: "https://b.example/"}})
	assert.Equal(t, map[string]bool{"https://a.example/": true}, streams)
	assert.True(t, browseFavorite(&browser.Station{URL: "https://a.example/"}, streams))
}
