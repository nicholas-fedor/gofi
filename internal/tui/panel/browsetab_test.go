// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package panel_test

import (
	"testing"
	"testing/synctest"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/library/stations/directory"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/assembly"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/radio"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// TestBrowseFavorite covers the favorite key in Browse.
//
// On a station that is not among gofi's stations, it adds the station to them and marks it in one
// step with one toast. Pressed again, it unmarks the station and keeps it. The mark follows each
// press.
func TestBrowseFavorite(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newFavBrowseRig(t, nil)
		first := r.found[0]

		r.Press("*")

		kept, err := stations.FindURL(t.Context(), r.db, first.StreamURL())
		require.NoError(t, err)
		assert.Equal(t, first.Name, kept.Name)
		assert.True(t, r.isFavorite(t, first.Name))
		assert.Equal(t, []rig.Toast{{Title: toastFavoredTitle, Body: first.Name}}, r.Toasts())
		assert.Equal(t, style.GlyphFavorite, r.mark(t, first.Name))

		// The first esc dismisses the toast, and the second goes back to the Radio list.
		r.Press(keymap.Esc, keymap.Esc)
		assert.Contains(t, r.Frame(), "Radio 1 station", "the Radio list holds the station")
		r.Press(keymap.Browse)

		r.Press("*")

		all, err := stations.List(t.Context(), r.db)
		require.NoError(t, err)
		assert.Len(t, all, 1, "the station stays")
		assert.False(t, r.isFavorite(t, first.Name))
		assert.Contains(t, r.Toasts(), rig.Toast{Title: toastUnfavoredTitle, Body: first.Name})
		assert.Equal(t, " ", r.mark(t, first.Name))
	})
}

// TestBrowseFavoriteKept covers the favorite key on a station the user added already, found by its
// stream address.
//
// The key marks that station and adds no other. On a name another station has, the key says so as
// a does. It marks nothing then.
func TestBrowseFavoriteKept(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newFavBrowseRig(t, nil)
		first, second := r.found[0], r.found[1]

		_, err := stations.NewLibrary(r.db).AddStation(t.Context(), "Paradise", first.StreamURL(), stations.Details{})
		require.NoError(t, err)

		_, err = stations.NewLibrary(r.db).AddStation(t.Context(), second.Name, "https://other.example/stream", stations.Details{})
		require.NoError(t, err)

		r.Press("*")
		assert.True(t, r.isFavorite(t, "Paradise"))
		assert.Contains(t, r.Toasts(), rig.Toast{Title: toastFavoredTitle, Body: "Paradise"})

		r.Press(keymap.Down, "*")
		assert.Contains(t, r.Toasts(), rig.Toast{Title: caption.StationKept, Body: second.Name})
		assert.False(t, r.isFavorite(t, second.Name))

		all, err := stations.List(t.Context(), r.db)
		require.NoError(t, err)
		assert.Len(t, all, 2, "no station is added")
	})
}

// TestBrowseFavoriteIgnored covers the keys that leave the favorites alone in Browse.
//
// The add to playlist key opens nothing. The favorite key types itself while the search field has
// focus. It waits for the menu while a picker's menu is open.
func TestBrowseFavoriteIgnored(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newFavBrowseRig(t, func(opts *assembly.Options) {
			dir := radio.NewDirectory(radio.BrowseStations())
			dir.TagList = []directory.Count{{Name: "eclectic", Code: "", Stations: 1523}}
			opts.Radio.Directory = dir
		})
		before := r.Frame()

		r.Press(keymap.AddTo)
		assert.Equal(t, before, r.Frame(), "the add to playlist key opens nothing")
		assert.Empty(t, r.Toasts())

		r.Press(keymap.Search, "*")
		assert.Contains(t, r.Frame(), "/ *", "the field types the favorite key")

		r.Press(keymap.Esc)
		require.NotContains(t, r.Frame(), "│ eclectic")

		r.Press(keymap.Filter)
		require.Contains(t, r.Frame(), "│ eclectic", "the tag picker's menu opens")
		r.Press("*")

		all, err := stations.List(t.Context(), r.db)
		require.NoError(t, err)
		assert.Empty(t, all)
		assert.Empty(t, r.Toasts())
	})
}

// TestBrowseFavoriteWithout covers a TUI with no station editor, where a station that nothing adds
// cannot become a favorite.
//
// It also covers a TUI whose gofi keeps no favorites, where the favorite key does nothing.
func TestBrowseFavoriteWithout(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := newFavBrowseRig(t, func(opts *assembly.Options) { opts.Radio.Stations = nil })

		r.Press("*")
		assert.Contains(t, r.Toasts(), rig.Toast{Title: toastFavoriteFailedTitle, Body: ask.FailureBody(nil)})

		bare := newFavBrowseRig(t, func(opts *assembly.Options) { opts.Favorites = nil })
		before := bare.Frame()

		bare.Press("*")
		assert.Equal(t, before, bare.Frame(), "gofi keeps no favorites")
		assert.Empty(t, bare.Toasts())
	})
}

// TestBrowseClicks covers the mouse over Browse.
//
// A click on a station selects it, and the wheel leaves the cursor on it. A double-click plays the
// station. A click on the search field puts the focus in it. A click on a picker opens its menu,
// and a click on an entry picks it. A click on the back hint goes back to the Radio list.
func TestBrowseClicks(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		dir := radio.NewDirectory(radio.BrowseStations())
		dir.TagList = []directory.Count{{Name: "eclectic", Code: "", Stations: 1523}, {Name: "jazz", Code: "", Stations: 900}}
		dir.CountryList = []directory.Count{
			{Name: "The United Kingdom Of Great Britain And Northern Ireland", Code: "GB", Stations: 4000},
			{Name: "Nowhere", Code: "", Stations: 3},
		}
		dir.LanguageList = []directory.Count{{Name: "english", Code: "en", Stations: 20000}}
		noter := radio.NewNoter()

		files := rig.ListingBrowser(source.LocalKey, 0, library.AlbumsCount)
		files.Listing = library.BoardAlbums()

		r := rig.New(t, &rig.Config{
			Sources: rig.Over(files),
			Options: func(opts *assembly.Options) {
				opts.Radio.Stations, opts.Radio.Directory, opts.Radio.Picks = radio.NewStations(), dir, noter
			},
		})
		r.Size(120, 36)

		found := radio.BrowseStations()
		r.Press(panelview.TabRadio.Key(), keymap.Browse)

		r.ClickText(rowName(found[3].Name))
		assert.Contains(t, browseCursor(t, r), rowName(found[3].Name))

		col, row := r.Cell(rowName(found[3].Name))
		r.Send(tea.MouseWheelMsg{X: col, Y: row, Button: tea.MouseWheelDown, Mod: 0})
		assert.Contains(t, browseCursor(t, r), rowName(found[3].Name), "the wheel leaves the cursor on its station")

		r.Ctrl.EXPECT().Play(mock.Anything, mock.MatchedBy(func(items []queue.Item) bool {
			return len(items) == 1 && items[0].Title == "Ellinikos 93.2"
		}), 0).Return(nil).Once()

		col, row = r.Cell(rowName(found[4].Name))
		r.ClickAlone(col, row)
		r.Click(col, row)
		assert.Len(t, noter.Notes(), 1, "the play is noted for its click")

		r.Press(keymap.NextFocus)
		require.Equal(t, titleTone(t, theme.TextMuted), designtest.StyleAt(t, r.Rows()[fullTop], "Browse"))

		r.ClickText("/ Search stations")
		assert.Contains(t, r.CaretFrame(), "/ ▏", "the field takes the keys")
		assert.Equal(t, titleTone(t, theme.Accent), designtest.StyleAt(t, r.Rows()[fullTop], "Browse"), "the field takes the focus")
		r.Press(keymap.Esc)

		r.ClickText("tag any ▾")
		require.Contains(t, r.Frame(), "│ eclectic", "the tag picker's menu opens")

		// The entry's text starts two cells right of the menu's border.
		col, row = r.Cell("│ eclectic")
		r.ClickAlone(col+2, row)

		asked := dir.Asked()
		require.NotEmpty(t, asked)
		assert.Equal(t, "eclectic", asked[len(asked)-1].Tag)
		assert.NotContains(t, r.Frame(), "│ eclectic", "the menu closes")

		r.ClickText("sort Popular ▾")
		require.Contains(t, r.Frame(), "│ Most clicked", "the sort picker's menu opens")

		// A click outside the open menu closes it, as it closes the other menus.
		r.ClickText(rowName(found[10].Name))
		assert.NotContains(t, r.Frame(), "│ Most clicked", "the menu closes")

		r.ClickText("esc back")
		assert.NotContains(t, r.Lines()[0], "Browse", "Browse goes back to the Radio list")
	})
}
