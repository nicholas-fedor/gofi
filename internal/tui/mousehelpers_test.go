// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/local/index"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/mocks"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
)

// testClock is a clock the tests move by hand, so double-clicks are timed exactly.
type testClock struct {
	// now is the time the clock reads.
	now time.Time
}

// mouseRig is a model with the mouse on, over the design albums, with what drives and feeds it.
type mouseRig struct {
	// m is the model.
	m *Model
	// ctrl is the controller mock, for setting expectations.
	ctrl *mocks.MockControls
	// local is the browser of the local files, which records the queries.
	local *fakeBrowser
	// server is the browser of the server, the second source.
	server *fakeBrowser
	// tested is the server's searcher, which counts its tests.
	tested *accounts.TestedServer
	// admin is the Sources view's admin, which records the removals.
	admin *accounts.SourceAdmin
	// clock is the clock double-clicks are timed with.
	clock *testClock
}

// Mouse test timing.
const (
	// clickApart is how long the rig waits before a click, so two clicks never pair by chance.
	clickApart = time.Second
	// clickQuick is the time between the two clicks of a double-click in the tests.
	clickQuick = 100 * time.Millisecond
)

// read returns the time the clock reads.
func (c *testClock) read() time.Time {
	return c.now
}

// newMouseRig builds a model with the mouse on over two sources. The local files list the design
// albums in the four local orders and hold the album detail's tracks. The server holds thirty
// albums. It sizes the model to a window and lands the pages the first frame asks for. Then it
// plays the design state.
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

	files := &fakeBrowser{
		err: nil, listing: library.BoardAlbums(), byArtist: nil, tracks: library.DetailTracks(), queries: nil,
		albumCtxErrs: nil, refs: nil, trackCtxErrs: nil, total: library.AlbumsCount,
	}

	return rigOver(t, width, height, files, files)
}

// rigOver builds a model with the mouse on over two sources: the local files, listed by browser,
// and a server that holds thirty albums. Its sign-ins go to the design fakes of each kind, which
// declare the labels the add source menu shows. It sizes the model to a window and lands the
// pages the first frame asks for. Then it plays the design state.
//
// Parameters:
//   - t: the test.
//   - width: the window width.
//   - height: the window height.
//   - browser: the local files' browser.
//   - files: the fake that records the local albums' queries, or nil when browser has none.
//
// Returns:
//   - *mouseRig: the rig.
func rigOver(t *testing.T, width, height int, browser source.Browser, files *fakeBrowser) *mouseRig {
	t.Helper()

	themes, err := theme.Builtin()
	require.NoError(t, err)

	server := listingBrowser("server:1", 30, 30)
	tested := &accounts.TestedServer{Err: nil, Tests: 0}
	admin := accounts.NewSourceAdmin()

	ctrl := mocks.NewMockControls(t)
	m := newModel(t.Context(), ctrl, &modelOptions{
		Listed: []source.Connection{
			withCapabilities(source.Connection{
				Browser: browser, Searcher: nil, Err: nil, Key: source.LocalKey, Name: localName, Kind: source.LocalKey,
				Sorts: index.AlbumSorts(), Status: source.StatusConnected, InSearch: true,
			}),
			withCapabilities(source.Connection{
				Browser: server, Searcher: tested, Test: tested.Test, Err: nil, Key: "server:1", Name: "server 1", Kind: "subsonic", Label: "Subsonic",
				Sorts: nil, Status: source.StatusConnected, InSearch: true,
			}),
		},
		Themes: themes, Theme: "gofi", Appearance: "dark", Log: zerolog.Nop(), Admin: admin, Mouse: true,
		SignIn: accounts.NewAccounts(t),
	})

	clock := &testClock{now: time.Date(2026, time.October, 9, 12, 0, 0, 0, time.UTC)}
	m.pointer.clock = clock.read
	m.view.now = library.BoardNow

	drain(t, m, send(m, tea.WindowSizeMsg{Width: width, Height: height}))

	st := designtest.State()
	drain(t, m, send(m, live.StateMsg(st)))

	return &mouseRig{m: m, ctrl: ctrl, local: files, server: server, tested: tested, admin: admin, clock: clock}
}

// rows returns the rows of the frame the model draws, as its view shows them.
func (r *mouseRig) rows() []string {
	return strings.Split(r.m.frame().Plain(), "\n")
}

// cellOf returns the first cell of the first place text shows on the frame, from row from down,
// failing the test when it does not show.
func (r *mouseRig) cellOf(t *testing.T, text string, from int) (int, int) {
	t.Helper()

	rows := r.rows()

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
func (r *mouseRig) cellIn(t *testing.T, text string, row, from int) (int, int) {
	t.Helper()

	runes := []rune(r.rows()[row])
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

// clickMsg clicks a cell a second after the last click and returns the message the click's
// command delivers, without handing it to the model.
func (r *mouseRig) clickMsg(t *testing.T, col, row int) tea.Msg {
	t.Helper()

	r.clock.now = r.clock.now.Add(clickApart)

	cmd := send(r.m, tea.MouseClickMsg{X: col, Y: row, Button: tea.MouseLeft, Mod: 0})
	require.NotNil(t, cmd, "the click at %d,%d starts a command", col, row)

	return cmd()
}

// cellOfTag returns the top left cell of the zone with a tag, failing the test when the frame
// has none.
func (r *mouseRig) cellOfTag(t *testing.T, tag any) (int, int) {
	t.Helper()

	for _, zone := range r.m.pointer.zones {
		if zone.Tag == tag {
			return zone.Col, zone.Row
		}
	}

	require.Failf(t, "no zone", "%#v", tag)

	return 0, 0
}

// tagAt returns the tag of the zone at a cell, or nil.
func (r *mouseRig) tagAt(col, row int) any {
	zone, _ := r.m.pointer.zones.At(col, row)

	return zone.Tag
}

// click presses and releases the left button at a cell, a second after the last click, and runs
// every command the click starts.
func (r *mouseRig) click(t *testing.T, col, row int) {
	t.Helper()

	r.clock.now = r.clock.now.Add(clickApart)
	r.press(t, col, row)
}

// clickText clicks the first cell of the first place text shows, from row from down.
func (r *mouseRig) clickText(t *testing.T, text string, from int) {
	t.Helper()

	col, row := r.cellOf(t, text, from)
	r.click(t, col, row)
}

// doubleClick clicks a cell twice, 100 ms apart.
func (r *mouseRig) doubleClick(t *testing.T, col, row int) {
	t.Helper()

	r.click(t, col, row)
	r.clock.now = r.clock.now.Add(clickQuick)
	r.press(t, col, row)
}

// press presses and releases the left button at a cell now, and runs every command the press and
// the release start.
func (r *mouseRig) press(t *testing.T, col, row int) {
	t.Helper()

	drain(t, r.m, send(r.m, tea.MouseClickMsg{X: col, Y: row, Button: tea.MouseLeft, Mod: 0}))
	drain(t, r.m, send(r.m, tea.MouseReleaseMsg{X: col, Y: row, Button: tea.MouseLeft, Mod: 0}))
}

// wheel turns the wheel a step over a cell, up or down, and runs every command it starts.
func (r *mouseRig) wheel(t *testing.T, col, row int, button tea.MouseButton) {
	t.Helper()

	drain(t, r.m, send(r.m, tea.MouseWheelMsg{X: col, Y: row, Button: button, Mod: 0}))
}
