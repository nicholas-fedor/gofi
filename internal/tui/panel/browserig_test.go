// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package panel_test

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/library/stations/directory"
	"github.com/nicholas-fedor/gofi/internal/playback/queue/queuetest"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/store"
	"github.com/nicholas-fedor/gofi/internal/tui/assembly"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/radio"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// favBrowseRig is a 120x36 TUI showing Browse over the stations a database keeps, whose
// favorites it marks.
type favBrowseRig struct {
	*rig.Rig

	// db is the database the stations and the favorites live in.
	db *store.Store
	// favs keeps the favorites.
	favs *favorites.Library
	// found are the stations the directory finds, the Browse board's.
	found []directory.Station
}

// Browse's cells at 120 columns.
const (
	// browseMarkCol is the cell of the marker, where the board marks a favorite.
	browseMarkCol = 25
	// browseNameCells is how many cells of a station's name every row shows whole.
	browseNameCells = 20
	// browseRowCells is how many cells of a station's name tell its row apart.
	browseRowCells = 30
)

// newFavBrowseRig builds the rig with Browse open on the directory's first page.
//
// The cursor is on the first station. It is called inside a synctest bubble.
//
// Parameters:
//   - t: the test.
//   - change: changes the options the TUI is built from beside the rig's own, or nil.
//
// Returns:
//   - *favBrowseRig: the rig.
func newFavBrowseRig(t *testing.T, change func(opts *assembly.Options)) *favBrowseRig {
	t.Helper()

	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	favs := favorites.NewLibrary(db, queuetest.Empty)
	favs.UseChecker(everyFavorite{})

	found := radio.BrowseStations()
	files := rig.ListingBrowser(source.LocalKey, 0, library.AlbumsCount)
	files.Listing = library.BoardAlbums()

	srcs := rig.Over(files)
	srcs[0].Status = source.StatusConnected

	r := rig.New(t, &rig.Config{
		Sources:    srcs,
		HoldTimers: true,
		Options: func(opts *assembly.Options) {
			opts.Favorites = favs
			opts.Radio = assembly.RadioOptions{
				Stations: stations.NewLibrary(db), Listing: stations.NewLibrary(db), Directory: radio.NewDirectory(found),
				Picks: nil,
			}

			if change != nil {
				change(opts)
			}
		},
	})
	r.Size(120, 36)
	r.Press(panelview.TabRadio.Key(), keymap.Browse)
	require.Contains(t, r.Lines()[0], "gofi › Radio › Browse")
	require.Contains(t, cursorText(t, r, "Browse"), rowName(found[0].Name), "a station is under the cursor")

	return &favBrowseRig{Rig: r, db: db, favs: favs, found: found}
}

// mark returns the marker cell of Browse's row that shows a station's name.
//
// It finds the row by the first cells of the name, which the column may cut.
//
// Parameters:
//   - t: the test.
//   - name: the station's name.
//
// Returns:
//   - string: the cell.
func (r *favBrowseRig) mark(t *testing.T, name string) string {
	t.Helper()

	name = nameCells(name)

	for _, row := range r.Lines() {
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

// nameCells returns the first cells of a station's name that every row of Browse shows whole.
//
// Parameters:
//   - name: the station's name.
//
// Returns:
//   - string: up to 20 cells of the name.
func nameCells(name string) string {
	return string([]rune(name)[:min(len([]rune(name)), browseNameCells)])
}

// rowName returns the first cells of a station's name that tell its row of Browse apart from
// every other row of the Browse board, which shares the first cells of many names.
//
// Parameters:
//   - name: the station's name.
//
// Returns:
//   - string: up to 30 cells of the name.
func rowName(name string) string {
	return string([]rune(name)[:min(len([]rune(name)), browseRowCells)])
}

// browseCursor returns the row of Browse that shows its cursor, as plain text.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//
// Returns:
//   - string: the row.
func browseCursor(t *testing.T, r *rig.Rig) string {
	t.Helper()

	require.Contains(t, r.Lines()[0], "gofi › Radio › Browse", "Browse shows")

	return cursorText(t, r, "Browse")
}

// clickText clicks the first cell of a text on the frame a second after the click before it.
//
// The two clicks then never pair as a double-click.
//
// Parameters:
//   - r: the rig.
//   - text: the text.
func clickText(r *rig.Rig, text string) {
	time.Sleep(time.Second)

	col, row := r.Cell(text)
	r.Click(col, row)
}

// titleTone returns the escape sequence of a panel's title in the main panel's ground, in bold.
//
// Parameters:
//   - t: the test.
//   - fg: the title's color.
//
// Returns:
//   - string: the escape sequence.
func titleTone(t *testing.T, fg theme.Token) string {
	t.Helper()

	return designtest.StyleCode(t, designtest.Palette(t).Style(fg, theme.Background, true))
}
