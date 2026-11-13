// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/library/stations/directory"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/store"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/radio"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/mocks"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/radio/browse"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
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
	found []directory.Station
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

	found := radio.BrowseStations()
	dir := radio.NewDirectory(found)

	m := newModel(t.Context(), mocks.NewMockControls(t), &modelOptions{
		Listed: []source.Connection{{
			Browser: &fakeBrowser{listing: library.BoardAlbums(), total: library.AlbumsCount}, Key: source.LocalKey,
			Name: localName, Kind: source.LocalKey, Status: source.StatusConnected, InSearch: true,
		}},
		Favorites: favs, Themes: themes, Theme: "gofi", Appearance: "dark", Log: zerolog.Nop(),
		Radio: RadioOptions{
			Stations: stations.NewLibrary(db), Listing: stations.NewLibrary(db), Directory: dir, Picks: nil,
		},
	})

	r := &favBrowseRig{m: m, db: db, favs: favs, found: found}

	settled(t, m, send(m, tea.WindowSizeMsg{Width: 120, Height: 36}))
	r.key(t, panelview.TabRadio.Key())
	r.key(t, keymap.Browse)
	require.True(t, m.view.radio.Browsing())

	_, ok := m.view.radio.Focused()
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

// mark returns the marker cell of Browse's row that shows a station's name. It finds the row by the
// first cells of the name, which the column may cut.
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

// TestBrowseFavorite covers the favorite key in Browse. On a station the stations do not hold, it
// adds the station to them and marks it in one step with one toast. Pressed again, it unmarks the
// station and keeps it. The mark follows each press.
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
	assert.Len(t, r.m.view.radio.Stations(), 1, "the Radio list holds the station")

	r.key(t, "*")

	all, err := stations.List(t.Context(), r.db)
	require.NoError(t, err)
	assert.Len(t, all, 1, "the station stays")
	assert.False(t, r.isFavorite(t, first.Name))
	assert.Contains(t, toastTitles(r.m), toastUnfavoredTitle+" | "+first.Name)
	assert.Equal(t, " ", r.mark(t, first.Name))
}

// TestBrowseFavoriteKept covers the favorite key on a station the user added already, found by its
// stream address. The key marks that station and adds no other. On a name another station has, the
// key says so, as a does, and marks nothing.
func TestBrowseFavoriteKept(t *testing.T) {
	t.Parallel()

	r := newFavBrowseRig(t)
	first, second := r.found[0], r.found[1]

	_, err := stations.NewLibrary(r.db).AddStation(t.Context(), "Paradise", first.StreamURL(), stations.Details{})
	require.NoError(t, err)

	_, err = stations.NewLibrary(r.db).AddStation(t.Context(), second.Name, "https://other.example/stream", stations.Details{})
	require.NoError(t, err)

	r.key(t, "*")
	assert.True(t, r.isFavorite(t, "Paradise"))
	assert.Contains(t, toastTitles(r.m), toastFavoredTitle+" | Paradise")

	r.key(t, keymap.Down)
	r.key(t, "*")
	assert.Contains(t, toastTitles(r.m), caption.StationKept+" | "+second.Name)
	assert.False(t, r.isFavorite(t, second.Name))

	all, err := stations.List(t.Context(), r.db)
	require.NoError(t, err)
	assert.Len(t, all, 2, "no station is added")
}

// TestBrowseFavoriteIgnored covers the keys that leave the favorites alone in Browse. The add to
// playlist key opens nothing. The favorite key types itself while the search field has focus. It
// waits for the menu while a picker's menu is open.
func TestBrowseFavoriteIgnored(t *testing.T) {
	t.Parallel()

	r := newFavBrowseRig(t)

	r.key(t, keymap.AddTo)
	assert.False(t, r.m.view.addTo.Showing())
	assert.Empty(t, toastTitles(r.m))

	r.key(t, keymap.Search)
	r.key(t, "*")
	assert.Contains(t, r.m.frame().Plain(), "/ *", "the field types the favorite key")

	r.key(t, keymap.Esc)
	r.key(t, keymap.Filter)
	require.True(t, r.m.view.radio.Menu())
	r.key(t, "*")

	all, err := stations.List(t.Context(), r.db)
	require.NoError(t, err)
	assert.Empty(t, all)
	assert.Empty(t, toastTitles(r.m))
}

// TestBrowseFavoriteWithout covers a model whose gofi keeps no favorites, where the favorite key
// does nothing. It also covers a station that nothing adds, which the favorites cannot keep.
func TestBrowseFavoriteWithout(t *testing.T) {
	t.Parallel()

	r := newFavBrowseRig(t)
	r.m.opts.Radio.Stations = nil

	r.key(t, "*")
	assert.Contains(t, toastTitles(r.m), toastFavoriteFailedTitle+" | "+ask.LogBody)

	r.m.opts.Favorites = nil
	assert.Nil(t, r.m.toggleFavorite())
}

// browseCursor returns the name of the station under Browse's cursor.
//
// Parameters:
//   - t: the test.
//   - m: the model.
//
// Returns:
//   - string: the station's name.
func browseCursor(t *testing.T, m *Model) string {
	t.Helper()

	row, ok := m.view.radio.Focused()
	require.True(t, ok, "a station is under the cursor")
	require.NotNil(t, row.Found, "Browse shows")

	return row.Found.Name
}

// TestBrowseClicks covers the mouse over Browse. A click on a station selects it, and the wheel
// moves the cursor. A double-click plays the station. A click on the search field puts the focus in
// it. A click on a picker opens its menu, and a click on an entry picks it. A click on the back
// hint goes back to the Radio list.
func TestBrowseClicks(t *testing.T) {
	t.Parallel()

	r := newRadioRig(t)
	found := radio.BrowseStations()
	r.key(t, keymap.Browse)

	clickRadio(t, r, browse.FoundZone{Index: 3})
	assert.Equal(t, found[3].Name, browseCursor(t, r.m))

	col, row := zoneCell(t, r.m, browse.FoundZone{Index: 3})
	drain(t, r.m, send(r.m, tea.MouseWheelMsg{X: col, Y: row, Button: tea.MouseWheelDown}))
	assert.Equal(t, found[4].Name, browseCursor(t, r.m))

	r.ctrl.EXPECT().Play(mock.Anything, mock.MatchedBy(func(items []queue.Item) bool {
		return len(items) == 1 && items[0].Title == "Ellinikos 93.2"
	}), 0).Return(nil).Once()

	col, row = zoneCell(t, r.m, browse.FoundZone{Index: 4})
	r.m.pointer.at = r.m.pointer.at.Add(-time.Hour)
	drain(t, r.m, send(r.m, tea.MouseClickMsg{X: col, Y: row, Button: tea.MouseLeft, Mod: 0}))
	drain(t, r.m, send(r.m, tea.MouseClickMsg{X: col, Y: row, Button: tea.MouseLeft, Mod: 0}))
	assert.Len(t, r.noter.Notes(), 1, "the play is noted for its click")

	r.m.view.focus = focusSidebar
	clickRadio(t, r, browse.SearchZone{})
	assert.True(t, r.m.view.radio.Typing())
	assert.Equal(t, focusMain, r.m.view.focus, "the field takes the focus")
	r.key(t, keymap.Esc)

	clickRadio(t, r, browse.FilterZone{Picker: browse.PickTag})
	require.True(t, r.m.view.radio.Menu())
	assert.True(t, r.m.view.menuOpen())

	clickRadio(t, r, browse.ChoiceZone{Index: 1})
	asked := r.dir.Asked()
	assert.Equal(t, "eclectic", asked[len(asked)-1].Tag)
	assert.False(t, r.m.view.radio.Menu())

	clickRadio(t, r, browse.FilterZone{Picker: browse.PickSort})
	require.True(t, r.m.view.radio.Menu())

	// A click outside the open menu closes it, as it closes the other menus.
	clickRadio(t, r, browse.FoundZone{Index: 0})
	assert.False(t, r.m.view.radio.Menu())

	clickRadio(t, r, browse.BackZone{})
	assert.False(t, r.m.view.radio.Browsing())
}

// TestBrowseZonesClosed covers Browse's zones doing nothing once Browse has closed, as a click that
// arrives late does. It also covers a model without a directory leaving them to no one.
func TestBrowseZonesClosed(t *testing.T) {
	t.Parallel()

	r := newRadioRig(t)
	rs := r.m.view.radio

	for _, tag := range []any{browse.FoundZone{Index: 0}, browse.FilterZone{Picker: browse.PickTag}} {
		cmd, ok := rs.Click(tag)
		assert.True(t, ok)
		assert.Nil(t, cmd)
	}

	cmd, _ := rs.DoubleClick(browse.FoundZone{Index: 0})
	assert.Nil(t, cmd)

	cmd, _ = rs.Scroll(browse.FoundZone{Index: 0}, keymap.Down)
	assert.Nil(t, cmd)
	assert.False(t, rs.Browsing())

	m, _, _ := radioRigModel(t, RadioOptions{Stations: nil, Listing: nil, Directory: nil, Picks: nil})

	for _, forward := range []func(tag any) (tea.Cmd, bool){m.view.radio.Click, m.view.radio.DoubleClick} {
		_, ok := forward(browse.FoundZone{Index: 0})
		assert.False(t, ok, "a model without a directory has no Browse")
	}

	_, ok := m.view.radio.Scroll(browse.FoundZone{Index: 0}, keymap.Down)
	assert.False(t, ok)
}
