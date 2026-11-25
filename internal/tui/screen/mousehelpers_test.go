// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package screen_test

import (
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/local/index"
	"github.com/nicholas-fedor/gofi/internal/tui/assembly"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
)

// mouseRig is the TUI with the mouse on, over the design albums, with the fakes that feed it.
type mouseRig struct {
	*rig.Rig

	// local is the browser of the local files, which records the queries, or nil when the test
	// hands a browser that records none.
	local *library.AlbumsBrowser
	// server is the browser of the server, the second source.
	server *library.AlbumsBrowser
	// tested is the server's searcher, which counts its tests.
	tested *accounts.TestedServer
	// admin is the Sources view's admin, which records the removals.
	admin *accounts.SourceAdmin
	// srcs are the sources the TUI was built over, the local files first.
	srcs []source.Connection
	// accts hands the sign-ins to the fakes of Subsonic, Jellyfin and Plex.
	//
	// The fakes of SoundCloud and YouTube serve their sign-ins over the network, which keeps a
	// synctest bubble's clock from moving, so a test that signs in to them builds its own outside
	// the bubble.
	accts *accounts.Accounts
}

// tabTitles are the names of the views, as the header and the tab strip name them.
var tabTitles = map[panelview.TabNumber]string{
	panelview.TabArtists: "Artists", panelview.TabAlbums: "Albums", panelview.TabTracks: "Tracks",
	panelview.TabPlaylists: "Playlists", panelview.TabQueue: "Queue", panelview.TabRadio: "Radio",
	panelview.TabSources: "Sources",
}

// Mouse test timing.
const (
	// clickApart is how long the rig waits before a click, so two clicks never pair by chance.
	clickApart = time.Second
	// clickQuick is the time between the two clicks of a double-click in the tests.
	clickQuick = 100 * time.Millisecond
)

// crumb returns the path to the open view the header shows, such as Albums, Search or
// Settings › Appearance, or "" in the mini layout, which draws no header.
//
// Parameters:
//   - r: the rig.
//
// Returns:
//   - string: the path.
func crumb(r *rig.Rig) string {
	_, path, ok := strings.Cut(r.Lines()[0], "gofi › ")
	if !ok {
		return ""
	}

	path, _, _ = strings.Cut(path, "  ")

	return path
}

// titleOf returns a view's name, as the header and the tab strip name it.
//
// Parameters:
//   - open: the view.
//
// Returns:
//   - string: the name.
func titleOf(open panelview.TabNumber) string {
	return tabTitles[open]
}

// searchTyping reports whether the open search box takes the keys.
//
// The box's right edge then shows in the accent, as its left edge always does, and in the muted
// text while the results have the focus.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//
// Returns:
//   - bool: whether the box takes the keys.
func searchTyping(t *testing.T, r *rig.Rig) bool {
	t.Helper()

	header := r.Rows()[0]

	return strings.Contains(r.Lines()[0], "▎/") &&
		designtest.StyleAt(t, header, "▏") == designtest.StyleAt(t, header, "▎")
}

// helpShows reports whether the help overlay shows.
//
// Parameters:
//   - r: the rig.
//
// Returns:
//   - bool: whether it shows.
func helpShows(r *rig.Rig) bool {
	return strings.Contains(r.Frame(), "Keyboard shortcuts")
}

// menuShows reports whether a source menu or the Albums view's sort menu shows, by the entry of the
// server or of the first order inside a menu's box.
//
// Parameters:
//   - r: the rig.
//
// Returns:
//   - bool: whether a menu shows.
func menuShows(r *rig.Rig) bool {
	return strings.Contains(r.Frame(), "│ ● server 1") || strings.Contains(r.Frame(), "│ Recently added │")
}

// gridOn reports whether the Albums view shows its grid, which draws no column titles.
//
// Parameters:
//   - r: the rig.
//
// Returns:
//   - bool: whether the grid shows.
func gridOn(r *rig.Rig) bool {
	return !strings.Contains(r.Frame(), "Length")
}

// selected reports whether the first place text shows on the frame is drawn bold in the selection
// colors, as the title of the row under a list's cursor is.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//   - text: the text.
//
// Returns:
//   - bool: whether it shows under the cursor.
func selected(t *testing.T, r *rig.Rig, text string) bool {
	t.Helper()

	_, row := r.Cell(text)
	cursor := designtest.Palette(t).Style(theme.SelectionFg, theme.SelectionBg, true)

	return designtest.StyleAt(t, r.Rows()[row], text) == designtest.StyleCode(t, cursor)
}

// newMouseRig builds the TUI with the mouse on over two sources.
//
// The local files list the design albums in the four local orders and hold the album detail's
// tracks. The server holds thirty albums. It sizes the TUI to a window and lands the pages the
// first frame asks for. Then it plays the design state. It is called inside a synctest bubble.
//
// Parameters:
//   - t: the test.
//   - width: the window width.
//   - height: the window height.
//
// Returns:
//   - *mouseRig: the rig.
func newMouseRig(t *testing.T, width, height int) *mouseRig {
	t.Helper()

	files := designAlbums()

	return rigOver(t, width, height, files, files, nil)
}

// designAlbums returns a browser of the local files that lists the design albums and holds the
// album detail's tracks.
//
// Returns:
//   - *library.AlbumsBrowser: the browser, which records the queries.
func designAlbums() *library.AlbumsBrowser {
	return &library.AlbumsBrowser{
		Err: nil, ByArtist: nil, Listing: library.BoardAlbums(), Tracks: library.DetailTracks(), Queries: nil,
		AlbumCtxErrs: nil, Refs: nil, TrackCtxErrs: nil, Total: library.AlbumsCount, FailFrom: 0, Counted: false,
	}
}

// rigOver builds the TUI with the mouse on over the local files and a server.
//
// The local files are listed by browser, and the server holds thirty albums.
// Its sign-ins go to the design fakes, which declare the labels of every kind the add source menu
// shows and sign in to Subsonic, Jellyfin and Plex. The clock reads the time the design boards
// count the albums' ages from. It sizes the TUI to a window and lands the pages the first frame
// asks for. Then it plays the design state. It is called inside a synctest bubble.
//
// Parameters:
//   - t: the test.
//   - width: the window width.
//   - height: the window height.
//   - browser: the local files' browser.
//   - files: the fake that records the local albums' queries, or nil when browser has none.
//   - extra: settings stored over the rig's own and a change to the options made after the
//     rig's own, such as to hand the TUI a fake YouTube, or nil for none.
//
// Returns:
//   - *mouseRig: the rig.
func rigOver(
	t *testing.T, width, height int, browser source.Browser, files *library.AlbumsBrowser, extra *rig.Config,
) *mouseRig {
	t.Helper()

	time.Sleep(time.Until(library.BoardNow()))

	built := &mouseRig{
		Rig: nil, srcs: nil, local: files, server: rig.ListingBrowser("server:1", 30, 30),
		tested: &accounts.TestedServer{Err: nil, Tests: 0}, admin: accounts.NewSourceAdmin(),
		accts: &accounts.Accounts{
			Subsonic: accounts.NewSubsonic(), Jellyfin: accounts.NewJellyfin(t), Plex: accounts.NewPlex(t),
			SoundCloud: nil, YouTube: nil,
		},
	}

	srcs := rig.Over(browser, built.server)
	srcs[0].Sorts, srcs[0].Status = index.AlbumSorts(), source.StatusConnected
	srcs[1].Searcher, srcs[1].Test, srcs[1].Kind = built.tested, built.tested.Test, "subsonic"
	srcs[1].Label, srcs[1].Status = "Subsonic", source.StatusConnected
	built.srcs = srcs

	stored := map[string]string{settings.MouseKey: "true"}
	if extra != nil {
		maps.Copy(stored, extra.Settings)
	}

	built.Rig = rig.New(t, &rig.Config{
		Settings: stored,
		Options: func(opts *assembly.Options) {
			opts.Accounts, opts.Backend, opts.SignIn = built.admin, built.admin, built.accts

			if extra != nil && extra.Options != nil {
				extra.Options(opts)
			}
		},
		Sources: srcs,
	})

	built.Size(width, height)
	built.Send(live.StateMsg(designtest.State()))

	return built
}

// sources returns a copy of the sources the TUI was built over, the local files first, for a test
// that changes one and puts it in the registry.
//
// Returns:
//   - []source.Connection: the sources.
func (r *mouseRig) sources() []source.Connection {
	return slices.Clone(r.srcs)
}

// cellOf returns the first cell of the first place text shows on the frame, from row from down,
// failing the test when it does not show.
//
// Parameters:
//   - t: the test.
//   - text: the text.
//   - from: the first row to look on.
//
// Returns:
//   - int: the column of the text's first cell.
//   - int: its row.
func (r *mouseRig) cellOf(t *testing.T, text string, from int) (int, int) {
	t.Helper()

	rows := r.Lines()

	for row := from; row < len(rows); row++ {
		if at := strings.Index(rows[row], text); at >= 0 {
			return canvas.Width(rows[row][:at]), row
		}
	}

	require.Failf(t, "text not on the frame", "%q from row %d in\n%s", text, from, strings.Join(rows, "\n"))

	return 0, 0
}

// cellIn returns the cell where text first shows on a row, from column from on, failing the test
// when it does not show there.
//
// Parameters:
//   - t: the test.
//   - text: the text.
//   - row: the row.
//   - from: the first column to look from.
//
// Returns:
//   - int: the column of the text's first cell.
//   - int: the row.
func (r *mouseRig) cellIn(t *testing.T, text string, row, from int) (int, int) {
	t.Helper()

	runes := []rune(r.Lines()[row])
	col := 0

	for i := range runes {
		if col >= from && strings.HasPrefix(string(runes[i:]), text) {
			return col, row
		}

		col += canvas.Width(string(runes[i]))
	}

	require.Failf(t, "text not on the row", "%q from column %d in %q", text, from, string(runes))

	return 0, 0
}

// click presses and releases the left button at a cell, a second after the last click, and runs
// every command the click starts.
//
// Parameters:
//   - t: the test.
//   - col: the cell's column.
//   - row: the cell's row.
func (r *mouseRig) click(t *testing.T, col, row int) {
	t.Helper()

	time.Sleep(clickApart)
	r.Click(col, row)
}

// clickText clicks the first cell of the first place text shows, from row from down.
//
// Parameters:
//   - t: the test.
//   - text: the text.
//   - from: the first row to look on.
func (r *mouseRig) clickText(t *testing.T, text string, from int) {
	t.Helper()

	col, row := r.cellOf(t, text, from)
	r.click(t, col, row)
}

// doubleClick clicks a cell twice, 100 ms apart.
//
// Parameters:
//   - t: the test.
//   - col: the cell's column.
//   - row: the cell's row.
func (r *mouseRig) doubleClick(t *testing.T, col, row int) {
	t.Helper()

	r.click(t, col, row)
	time.Sleep(clickQuick)
	r.Click(col, row)
}

// wheel turns the wheel a step over a cell and runs every command it starts.
//
// Parameters:
//   - t: the test.
//   - col: the cell's column.
//   - row: the cell's row.
//   - button: the wheel's way, up or down.
func (r *mouseRig) wheel(t *testing.T, col, row int, button tea.MouseButton) {
	t.Helper()

	r.Send(tea.MouseWheelMsg{X: col, Y: row, Button: button, Mod: 0})
}
